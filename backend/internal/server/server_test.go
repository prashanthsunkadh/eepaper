package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"eepaper/internal/clipper"
	"eepaper/internal/config"
	"eepaper/internal/db"
	"eepaper/internal/models"
	"eepaper/internal/server"
)

func setupTestHandler(t *testing.T) (http.Handler, *db.Store) {
	t.Helper()
	tmp := t.TempDir()
	cfg := config.Config{
		Port:                "8080",
		DataDir:             tmp,
		StorageDir:          filepath.Join(tmp, "storage"),
		DBPath:              filepath.Join(tmp, "test.db"),
		MemLimitMB:          450,
		JWTSecret:           "test-secret-key-2026",
		PublicBaseURL:       "http://localhost:8080",
		DefaultTimezone:     "Asia/Kolkata",
		WhatsAppVerifyToken: "test-verify-token",
		WhatsAppWebhookToken: "test-bridge-token",
	}

	store, err := db.Open(cfg.DBPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := store.EnsureSeeded(context.Background(), cfg.StorageDir); err != nil {
		t.Fatalf("seed db: %v", err)
	}

	mockUI := fstest.MapFS{
		"index.html": &fstest.MapFile{
			Data: []byte("<!doctype html><html><head><title>ee-paper</title><!-- OG_META_PLACEHOLDER --></head><body><div id=\"root\"></div></body></html>"),
		},
	}

	app := server.NewApp(cfg, store, clipper.NewService(cfg.StorageDir), mockUI)
	t.Cleanup(func() {
		_ = store.Close()
	})
	return app.Router(), store
}

func doReq(t *testing.T, h http.Handler, method, target string, body io.Reader, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, body)
	req.Host = "localhost:8080"
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func loginUser(t *testing.T, h http.Handler, username, password string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": username, "password": password})
	rec := doReq(t, h, http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body), map[string]string{
		"Content-Type": "application/json",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 login, got %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&out)
	if out.Token == "" {
		t.Fatal("empty jwt token")
	}
	return out.Token
}

func TestEndToEndMonolithFlows(t *testing.T) {
	h, _ := setupTestHandler(t)

	// 1. Verify Public Bootstrap returns seeded newspaper, pages, multi-box sections & ads
	bootRec := doReq(t, h, http.MethodGet, "/api/v1/public/bootstrap", nil, nil)
	if bootRec.Code != http.StatusOK {
		t.Fatalf("bootstrap failed: status=%d body=%s", bootRec.Code, bootRec.Body.String())
	}
	var boot struct {
		Tenant        models.Tenant    `json:"tenant"`
		ActiveEdition models.Edition   `json:"active_edition"`
		Pages         []models.Page    `json:"pages"`
		Sections      []models.Section `json:"sections"`
	}
	_ = json.NewDecoder(bootRec.Body).Decode(&boot)

	if boot.Tenant.Slug != "kolara-patrike" {
		t.Fatalf("unexpected default tenant: %s", boot.Tenant.Slug)
	}
	if len(boot.Pages) < 2 || len(boot.Sections) < 5 {
		t.Fatalf("expected seeded pages & sections, got %d pages and %d sections", len(boot.Pages), len(boot.Sections))
	}

	firstSec := boot.Sections[0]

	// 2. Verify FTS5 Full-Archive Search finds story by keyword
	sRec := doReq(t, h, http.MethodGet, "/api/v1/public/search?q=Micro-Grid", nil, nil)
	if sRec.Code != http.StatusOK {
		t.Fatalf("search failed: status=%d", sRec.Code)
	}
	var searchOut struct {
		Results []models.SearchResult `json:"results"`
	}
	_ = json.NewDecoder(sRec.Body).Decode(&searchOut)
	if len(searchOut.Results) == 0 {
		t.Fatal("expected FTS5 search to match seeded 'Micro-Grid' story")
	}

	// 3. Verify Dynamic Server-Side OpenGraph Meta Injection for WhatsApp Crawlers
	ogHTMLRec := doReq(t, h, http.MethodGet, "/e/"+boot.ActiveEdition.Slug+"/s/"+firstSec.Slug, nil, nil)
	if ogHTMLRec.Code != http.StatusOK {
		t.Fatalf("spa opengraph route failed: status=%d", ogHTMLRec.Code)
	}
	htmlStr := ogHTMLRec.Body.String()
	if !strings.Contains(htmlStr, `property="og:image"`) || !strings.Contains(htmlStr, firstSec.Headline[:20]) {
		t.Fatalf("expected dynamic OpenGraph tags in HTML, got:\n%s", htmlStr)
	}

	// 4. Verify Lazy On-Demand Branded WhatsApp Clip PNG + QR Code & 1200x630 OG JPEG
	clipRec := doReq(t, h, http.MethodGet, "/api/v1/public/share/clip/"+firstSec.ID+".png", nil, nil)
	if clipRec.Code != http.StatusOK {
		t.Fatalf("branded whatsapp clip failed: status=%d body=%s", clipRec.Code, clipRec.Body.String())
	}
	clipImg, format, err := image.Decode(bytes.NewReader(clipRec.Body.Bytes()))
	if err != nil || format != "png" || clipImg.Bounds().Dx() < 700 {
		t.Fatalf("invalid rendered whatsapp clip: format=%s err=%v", format, err)
	}

	ogImgRec := doReq(t, h, http.MethodGet, "/api/v1/public/share/og/"+firstSec.ID+".jpg", nil, nil)
	if ogImgRec.Code != http.StatusOK {
		t.Fatalf("og card failed: status=%d", ogImgRec.Code)
	}
	ogCard, ogFmt, err := image.Decode(bytes.NewReader(ogImgRec.Body.Bytes()))
	if err != nil || ogFmt != "jpeg" || ogCard.Bounds().Dx() != 1200 || ogCard.Bounds().Dy() != 630 {
		t.Fatalf("expected 1200x630 jpeg og card, got fmt=%s bounds=%v err=%v", ogFmt, ogCard.Bounds(), err)
	}

	// 5. Verify Admin Upload + Automatic XY-Cut Multi-Column Sectioning
	adminToken := loginUser(t, h, "admin", "Admin@123")
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	_ = mw.WriteField("title", "Evening Special Broadsheet")
	_ = mw.WriteField("edition_date", "2026-11-27")
	_ = mw.WriteField("page_count", "1")

	testImg := image.NewRGBA(image.Rect(0, 0, 800, 1100))
	for y := 0; y < 1100; y++ {
		for x := 0; x < 800; x++ {
			testImg.Set(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	var jpgBuf bytes.Buffer
	_ = jpeg.Encode(&jpgBuf, testImg, &jpeg.Options{Quality: 80})
	fw, _ := mw.CreateFormFile("page_1_image", "p1.jpg")
	_, _ = fw.Write(jpgBuf.Bytes())

	glyphs := []models.GlyphItem{
		{Text: "City Unveils High-Speed River Ferry Network", X: 0.08, Y: 0.14, Width: 0.78, Height: 0.045, FontSize: 28},
		{Text: "Electric catamarans connect eight waterfront", X: 0.08, Y: 0.21, Width: 0.36, Height: 0.018, FontSize: 12},
		{Text: "terminals every ten minutes starting Monday.", X: 0.08, Y: 0.235, Width: 0.36, Height: 0.018, FontSize: 12},
		{Text: "Commuters can use unified metro smartcards", X: 0.48, Y: 0.21, Width: 0.38, Height: 0.018, FontSize: 12},
		{Text: "across both rail and river ferry corridors.", X: 0.48, Y: 0.235, Width: 0.38, Height: 0.018, FontSize: 12},
	}
	glyphJSON, _ := json.Marshal(glyphs)
	_ = mw.WriteField("page_1_glyphs", string(glyphJSON))
	_ = mw.Close()

	upRec := doReq(t, h, http.MethodPost, "/api/v1/admin/editions/upload", &mpBuf, map[string]string{
		"Authorization": "Bearer " + adminToken,
		"Content-Type":  mw.FormDataContentType(),
	})
	if upRec.Code != http.StatusCreated {
		t.Fatalf("upload edition failed: status=%d body=%s", upRec.Code, upRec.Body.String())
	}
	var upOut struct {
		SectionsCount int `json:"sections_count"`
	}
	_ = json.NewDecoder(upRec.Body).Decode(&upOut)
	if upOut.SectionsCount < 1 {
		t.Fatalf("expected XY-Cut auto-sectioner to detect >=1 multi-column story, got %d", upOut.SectionsCount)
	}

	// 6. Verify Per-Client Feature Customization & Stage-2 Comments Gating
	bRec := doReq(t, h, http.MethodPost, "/api/v1/public/sections/"+firstSec.ID+"/comments", strings.NewReader(`{"content":"Great report!"}`), map[string]string{
		"Authorization": "Bearer " + adminToken,
		"Content-Type":  "application/json",
	})
	if bRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when CommentsEnabled=false, got %d", bRec.Code)
	}

	enableChosen := boot.Tenant.ChosenFeatures
	enableChosen.CommentsEnabled = true
	enableChosen.CommentModerationMode = "auto_publish"
	cfgBytes, _ := json.Marshal(map[string]any{
		"name":            boot.Tenant.Name,
		"tagline":         boot.Tenant.Tagline,
		"primary_color":   boot.Tenant.PrimaryColor,
		"masthead_bg":     boot.Tenant.MastheadBg,
		"footer_text":     boot.Tenant.FooterText,
		"default_lang":    boot.Tenant.DefaultLang,
		"chosen_features": enableChosen,
	})
	setRec := doReq(t, h, http.MethodPut, "/api/v1/admin/settings", bytes.NewReader(cfgBytes), map[string]string{
		"Authorization": "Bearer " + adminToken,
		"Content-Type":  "application/json",
	})
	if setRec.Code != http.StatusOK {
		t.Fatalf("expected 200 updating client features, got %d", setRec.Code)
	}

	cRec := doReq(t, h, http.MethodPost, "/api/v1/public/sections/"+firstSec.ID+"/comments", strings.NewReader(`{"content":"Verified live after client toggle!"}`), map[string]string{
		"Authorization": "Bearer " + adminToken,
		"Content-Type":  "application/json",
	})
	if cRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 after enabling CommentsEnabled, got %d: %s", cRec.Code, cRec.Body.String())
	}

	// 7. Verify Kolara Patrike Kannada FTS5 Search & WhatsApp QR Clipping
	knSearchRec := doReq(t, h, http.MethodGet, "/api/v1/public/search?tenant=kolara-patrike&q=ಕೋಲಾರ", nil, nil)
	if knSearchRec.Code != http.StatusOK {
		t.Fatalf("kannada FTS5 search failed: %d", knSearchRec.Code)
	}
	var knSearch struct {
		Results []models.SearchResult `json:"results"`
	}
	_ = json.NewDecoder(knSearchRec.Body).Decode(&knSearch)
	if len(knSearch.Results) == 0 {
		t.Fatal("expected Kannada FTS5 search for 'ಕೋಲಾರ' to return matching stories")
	}

	knClipRec := doReq(t, h, http.MethodGet, "/api/v1/public/share/clip/"+firstSec.ID+".png?tenant=kolara-patrike", nil, nil)
	if knClipRec.Code != http.StatusOK {
		t.Fatalf("kolara patrike whatsapp QR clip failed: %d", knClipRec.Code)
	}

	// 8. SuperAdmin login & dashboard check
	superToken := loginUser(t, h, "superadmin", "SuperAdmin@123")
	saRec := doReq(t, h, http.MethodGet, "/api/v1/superadmin/dashboard", nil, map[string]string{
		"Authorization": "Bearer " + superToken,
	})
	if saRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on superadmin dashboard, got %d", saRec.Code)
	}

	// 9. Verify WhatsApp Zero-Touch PDF Publishing Automation (Challenge + Whitelist Auth + Date Parsing + Idempotency)
	verRec := doReq(t, h, http.MethodGet, "/api/v1/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=test-verify-token&hub.challenge=987654", nil, nil)
	if verRec.Code != http.StatusOK || verRec.Body.String() != "987654" {
		t.Fatalf("expected Meta webhook challenge 200 '987654', got %d %q", verRec.Code, verRec.Body.String())
	}

	minPDF := buildMinimalTestPDF()

	// 9a. Unauthorized WhatsApp phone number MUST be rejected (403)
	var unauthBuf bytes.Buffer
	unauthMW := multipart.NewWriter(&unauthBuf)
	_ = unauthMW.WriteField("sender_phone", "+91 90000 00000")
	_ = unauthMW.WriteField("caption", "24-10-2024")
	ufw, _ := unauthMW.CreateFormFile("file", "24-10-2024_KOLARA_PATHRIKE.pdf")
	_, _ = ufw.Write(minPDF)
	_ = unauthMW.Close()

	unauthRec := doReq(t, h, http.MethodPost, "/api/v1/webhooks/whatsapp/ingest", &unauthBuf, map[string]string{
		"X-Webhook-Token": "test-bridge-token",
		"Content-Type":    unauthMW.FormDataContentType(),
	})
	if unauthRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unauthorized WhatsApp sender, got %d: %s", unauthRec.Code, unauthRec.Body.String())
	}

	// 9b. Seeded authorized sender (+91 98765 43210) sends PDF -> auto-parses date 2024-10-24 & hosts live!
	var waBuf bytes.Buffer
	waMW := multipart.NewWriter(&waBuf)
	_ = waMW.WriteField("sender_phone", "+91 98765-43210")
	_ = waMW.WriteField("message_id", "wamid.test.001")
	_ = waMW.WriteField("caption", "") // Empty caption: date 24-10-2024 & title must be parsed from filename!
	wfw, _ := waMW.CreateFormFile("file", "24-10-2024_KOLARA_PATHRIKE.pdf")
	_, _ = wfw.Write(minPDF)
	_ = waMW.Close()

	waRec := doReq(t, h, http.MethodPost, "/api/v1/webhooks/whatsapp/ingest", &waBuf, map[string]string{
		"X-Webhook-Token": "test-bridge-token",
		"Content-Type":    waMW.FormDataContentType(),
	})
	if waRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on authorized WhatsApp PDF auto-publish, got %d: %s", waRec.Code, waRec.Body.String())
	}
	var waOut struct {
		Edition       models.Edition `json:"edition"`
		PagesCount    int            `json:"pages_count"`
		SectionsCount int            `json:"sections_count"`
		LiveURL       string         `json:"live_url"`
	}
	_ = json.NewDecoder(waRec.Body).Decode(&waOut)
	if waOut.Edition.EditionDate != "2024-10-24" || waOut.Edition.Status != "published" || waOut.PagesCount != 1 {
		t.Fatalf("unexpected WhatsApp hosted edition metadata: %+v", waOut)
	}

	// 9c. Duplicate webhook retry with same message_id is safely ignored (200 duplicate_ignored)
	var dupBuf bytes.Buffer
	dupMW := multipart.NewWriter(&dupBuf)
	_ = dupMW.WriteField("sender_phone", "+91 98765-43210")
	_ = dupMW.WriteField("message_id", "wamid.test.001")
	dfw, _ := dupMW.CreateFormFile("file", "24-10-2024_KOLARA_PATHRIKE.pdf")
	_, _ = dfw.Write(minPDF)
	_ = dupMW.Close()

	dupRec := doReq(t, h, http.MethodPost, "/api/v1/webhooks/whatsapp/ingest", &dupBuf, map[string]string{
		"X-Webhook-Token": "test-bridge-token",
		"Content-Type":    dupMW.FormDataContentType(),
	})
	if dupRec.Code != http.StatusOK || !strings.Contains(dupRec.Body.String(), "duplicate_ignored") {
		t.Fatalf("expected idempotent 200 duplicate_ignored on retry, got %d: %s", dupRec.Code, dupRec.Body.String())
	}

	// 10. Verify Per-Client Release Cut-Off Time from SuperAdmin Portal (Night-Before Future-Date Embargo)
	saTenantUpdate, _ := json.Marshal(map[string]any{
		"name":                boot.Tenant.Name,
		"domain":              boot.Tenant.Domain,
		"status":              "active",
		"plan_name":           boot.Tenant.PlanName,
		"publish_cutoff_time": "05:00",
		"publish_timezone":    "Asia/Kolkata",
		"ceiling_features":    boot.Tenant.CeilingFeatures,
	})
	saUpRec := doReq(t, h, http.MethodPut, "/api/v1/superadmin/tenants/"+boot.Tenant.ID, bytes.NewReader(saTenantUpdate), map[string]string{
		"Authorization": "Bearer " + superToken,
		"Content-Type":  "application/json",
	})
	if saUpRec.Code != http.StatusOK {
		t.Fatalf("expected 200 setting publish_cutoff_time in superadmin, got %d: %s", saUpRec.Code, saUpRec.Body.String())
	}

	// Authorized WhatsApp sender sends a future-dated paper (2099-12-31) -> must be saved as Scheduled & hidden from public!
	var futBuf bytes.Buffer
	futMW := multipart.NewWriter(&futBuf)
	_ = futMW.WriteField("sender_phone", "+91 98765-43210")
	_ = futMW.WriteField("message_id", "wamid.test.future001")
	_ = futMW.WriteField("caption", "31-12-2099 Future Tomorrow Paper")
	ffw, _ := futMW.CreateFormFile("file", "31-12-2099_FUTURE.pdf")
	_, _ = ffw.Write(minPDF)
	_ = futMW.Close()

	futRec := doReq(t, h, http.MethodPost, "/api/v1/webhooks/whatsapp/ingest", &futBuf, map[string]string{
		"X-Webhook-Token": "test-bridge-token",
		"Content-Type":    futMW.FormDataContentType(),
	})
	if futRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on scheduled future WhatsApp upload, got %d: %s", futRec.Code, futRec.Body.String())
	}
	var futOut struct {
		Edition models.Edition `json:"edition"`
	}
	_ = json.NewDecoder(futRec.Body).Decode(&futOut)
	if !futOut.Edition.IsScheduled || futOut.Edition.EditionDate != "2099-12-31" {
		t.Fatalf("expected future edition to be marked is_scheduled=true for 2099-12-31, got %+v", futOut.Edition)
	}

	// Public direct access MUST return 404 before 2099-12-31 05:00 IST (including raw /media/pages/{id}/* files!)
	pubFutRec := doReq(t, h, http.MethodGet, "/api/v1/public/editions/"+futOut.Edition.Slug, nil, nil)
	if pubFutRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for embargoed future edition on public endpoint, got %d", pubFutRec.Code)
	}
	mediaFutRec := doReq(t, h, http.MethodGet, futOut.Edition.CoverURL, nil, nil)
	if mediaFutRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on unauthenticated /media/pages/* for embargoed future edition, got %d", mediaFutRec.Code)
	}
	mediaAdminRec := doReq(t, h, http.MethodGet, futOut.Edition.CoverURL, nil, map[string]string{
		"Authorization": "Bearer " + adminToken,
	})
	if mediaAdminRec.Code != http.StatusOK || !strings.Contains(mediaAdminRec.Header().Get("Cache-Control"), "private") {
		t.Fatalf("expected 200 private preview on /media/pages/* for authenticated admin, got %d (%s)", mediaAdminRec.Code, mediaAdminRec.Header().Get("Cache-Control"))
	}

	// Admin clicks "Release Early" (bypass_cutoff=true) -> immediately becomes publicly accessible!
	relBytes, _ := json.Marshal(map[string]any{"status": "published", "is_important": false, "bypass_cutoff": true})
	relRec := doReq(t, h, http.MethodPatch, "/api/v1/admin/editions/"+futOut.Edition.ID, bytes.NewReader(relBytes), map[string]string{
		"Authorization": "Bearer " + adminToken,
		"Content-Type":  "application/json",
	})
	if relRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on admin early release override, got %d", relRec.Code)
	}
	pubNowRec := doReq(t, h, http.MethodGet, "/api/v1/public/editions/"+futOut.Edition.Slug, nil, nil)
	if pubNowRec.Code != http.StatusOK {
		t.Fatalf("expected 200 after bypass_cutoff early release, got %d", pubNowRec.Code)
	}
}

func TestP0SecurityAndCustomDomainIsolation(t *testing.T) {
	// 1. ValidateForStartup rejects weak/example secrets in APP_ENV=production & supports *_FILE secret mounts
	badCfg := config.Config{AppEnv: "production", JWTSecret: "short-secret"}
	if err := badCfg.ValidateForStartup(); err == nil {
		t.Fatal("expected APP_ENV=production to reject short JWT_SECRET")
	}

	secretFile := filepath.Join(t.TempDir(), "jwt.secret")
	strongSecret := "prod-random-secret-key-with-at-least-32-characters-2026-ok"
	if err := os.WriteFile(secretFile, []byte(strongSecret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("JWT_SECRET_FILE", secretFile)
	t.Setenv("WHATSAPP_WEBHOOK_TOKEN", "prod-bridge-token-9988776655443322")
	loadedCfg := config.Load()
	if err := loadedCfg.ValidateForStartup(); err != nil {
		t.Fatalf("expected JWT_SECRET_FILE to satisfy production validation, got: %v", err)
	}

	// 2. Production bootstrap creates random-password superadmin with ZERO demo tenants/weak passwords
	prodTmp := t.TempDir()
	prodCfg := config.Config{
		AppEnv:               "production",
		Port:                 "8080",
		DataDir:              prodTmp,
		StorageDir:           filepath.Join(prodTmp, "storage"),
		DBPath:               filepath.Join(prodTmp, "prod.db"),
		MemLimitMB:           450,
		JWTSecret:            strongSecret,
		PublicBaseURL:        "https://console.eepaper.io",
		PlatformDomain:       "console.eepaper.io",
		DefaultTimezone:      "Asia/Kolkata",
		WhatsAppVerifyToken:  "prod-verify",
		WhatsAppWebhookToken: "prod-bridge-token-9988776655443322",
	}
	prodStore, err := db.Open(prodCfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer prodStore.Close()

	genPass, created, err := prodStore.EnsureProductionBootstrap(context.Background(), prodCfg.StorageDir, "superadmin", "")
	if err != nil || !created || len(genPass) < 20 {
		t.Fatalf("expected one-time CSPRNG superadmin password on empty prod DB, got created=%v len=%d err=%v", created, len(genPass), err)
	}
	if n, _ := prodStore.CountTenants(context.Background()); n != 0 {
		t.Fatalf("expected 0 demo tenants in APP_ENV=production, got %d", n)
	}

	mockUI := fstest.MapFS{
		"index.html": &fstest.MapFile{
			Data: []byte("<!doctype html><html><head><title>ee-paper</title><!-- OG_META_PLACEHOLDER --></head><body></body></html>"),
		},
	}
	prodH := server.NewApp(prodCfg, prodStore, clipper.NewService(prodCfg.StorageDir), mockUI).Router()

	// Provision two client newspapers with custom domains via SuperAdmin on PLATFORM_DOMAIN
	loginBody, _ := json.Marshal(map[string]string{"username": "superadmin", "password": genPass})
	loginReq := httptest.NewRequest(http.MethodPost, "https://console.eepaper.io/api/v1/auth/login", bytes.NewReader(loginBody))
	loginReq.Host = "console.eepaper.io"
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	prodH.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("expected 200 logging into prod superadmin, got %d: %s", loginRec.Code, loginRec.Body.String())
	}
	// Verify HttpOnly session cookie + CSP + X-Frame-Options headers
	if !strings.Contains(loginRec.Header().Get("Set-Cookie"), "HttpOnly") {
		t.Fatalf("expected HttpOnly session cookie, got %q", loginRec.Header().Get("Set-Cookie"))
	}
	if loginRec.Header().Get("X-Frame-Options") != "SAMEORIGIN" || loginRec.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("missing hardened security headers (X-Frame-Options / CSP)")
	}
	var saLogin struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(loginRec.Body).Decode(&saLogin)

	createClient := func(name, slug, domain, adminUser string) {
		payload, _ := json.Marshal(map[string]any{
			"name":             name,
			"slug":             slug,
			"domain":           domain,
			"plan_name":        "Enterprise",
			"default_lang":     "kn",
			"admin_username":   adminUser,
			"admin_email":      adminUser + "@" + domain,
			"admin_password":   "StrongClientPass#2026",
			"ceiling_features": models.DefaultCeilingFeatures(),
		})
		req := httptest.NewRequest(http.MethodPost, "https://console.eepaper.io/api/v1/superadmin/tenants", bytes.NewReader(payload))
		req.Host = "console.eepaper.io"
		req.Header.Set("Authorization", "Bearer "+saLogin.Token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		prodH.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create tenant %s failed: %d %s", slug, rec.Code, rec.Body.String())
		}
	}
	createClient("Kolara Patrike", "kolara-patrike", "kolarapatrike.in", "kolara_ed")
	createClient("Paper Two Daily", "paper-two", "papertwo.com", "paper2_ed")

	// 3. Visiting www.kolarapatrike.in/?tenant=paper-two MUST lock strictly to Kolara Patrike & hide demo_tenants!
	domReq := httptest.NewRequest(http.MethodGet, "https://www.kolarapatrike.in/api/v1/public/bootstrap?tenant=paper-two", nil)
	domReq.Host = "www.kolarapatrike.in"
	domReq.Header.Set("Origin", "https://evil-attacker.example")
	domRec := httptest.NewRecorder()
	prodH.ServeHTTP(domRec, domReq)
	if domRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on www.kolarapatrike.in, got %d: %s", domRec.Code, domRec.Body.String())
	}
	if domRec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("expected untrusted CORS origin to be rejected, got %q", domRec.Header().Get("Access-Control-Allow-Origin"))
	}
	var domBoot struct {
		Tenant         models.Tenant `json:"tenant"`
		DemoTenants    []any         `json:"demo_tenants"`
		IsCustomDomain bool          `json:"is_custom_domain"`
	}
	_ = json.NewDecoder(domRec.Body).Decode(&domBoot)
	if domBoot.Tenant.Slug != "kolara-patrike" || !domBoot.IsCustomDomain || len(domBoot.DemoTenants) != 0 {
		t.Fatalf("custom domain isolation failed: got slug=%q is_custom_domain=%v demo_tenants=%d",
			domBoot.Tenant.Slug, domBoot.IsCustomDomain, len(domBoot.DemoTenants))
	}

	// 4. Unconfigured external domain in production MUST return 404 (never leak Tenant #1)
	unkReq := httptest.NewRequest(http.MethodGet, "https://unregistered-domain.org/api/v1/public/bootstrap", nil)
	unkReq.Host = "unregistered-domain.org"
	unkRec := httptest.NewRecorder()
	prodH.ServeHTTP(unkRec, unkReq)
	if unkRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on unregistered external domain in production, got %d", unkRec.Code)
	}

	// 5. SSRF protection blocks cloud metadata IP (169.254.169.254) and non-HTTPS pdf_url
	ssrfBody, _ := json.Marshal(map[string]string{
		"sender_phone": "+919876543210",
		"pdf_url":      "https://169.254.169.254/latest/meta-data/",
	})
	ssrfReq := httptest.NewRequest(http.MethodPost, "https://console.eepaper.io/api/v1/webhooks/whatsapp/ingest", bytes.NewReader(ssrfBody))
	ssrfReq.Host = "console.eepaper.io"
	ssrfReq.Header.Set("X-Webhook-Token", "prod-bridge-token-9988776655443322")
	ssrfReq.Header.Set("Content-Type", "application/json")
	ssrfRec := httptest.NewRecorder()
	prodH.ServeHTTP(ssrfRec, ssrfReq)
	if ssrfRec.Code != http.StatusBadGateway || !strings.Contains(ssrfRec.Body.String(), "disallowed") {
		t.Fatalf("expected SSRF guard to block 169.254.169.254, got %d: %s", ssrfRec.Code, ssrfRec.Body.String())
	}

	// 6. URI scheme sanitizer blocks javascript: target_url on Sponsor Ads
	cLoginBody, _ := json.Marshal(map[string]string{"username": "kolara_ed", "password": "StrongClientPass#2026"})
	cLoginReq := httptest.NewRequest(http.MethodPost, "https://kolarapatrike.in/api/v1/auth/login", bytes.NewReader(cLoginBody))
	cLoginReq.Host = "kolarapatrike.in"
	cLoginReq.Header.Set("Content-Type", "application/json")
	cLoginRec := httptest.NewRecorder()
	prodH.ServeHTTP(cLoginRec, cLoginReq)
	var cAuth struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(cLoginRec.Body).Decode(&cAuth)

	xssAd, _ := json.Marshal(map[string]string{
		"title":      "Bad Ad",
		"placement":  "top_banner",
		"image_url":  "https://kolarapatrike.in/banner.jpg",
		"target_url": "javascript:alert(document.cookie)",
	})
	xssReq := httptest.NewRequest(http.MethodPost, "https://kolarapatrike.in/api/v1/admin/ads", bytes.NewReader(xssAd))
	xssReq.Host = "kolarapatrike.in"
	xssReq.Header.Set("Authorization", "Bearer "+cAuth.Token)
	xssReq.Header.Set("Content-Type", "application/json")
	xssRec := httptest.NewRecorder()
	prodH.ServeHTTP(xssRec, xssReq)
	if xssRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting javascript: target_url, got %d: %s", xssRec.Code, xssRec.Body.String())
	}

	// 7. Per-IP login rate limiter blocks brute-force storms with 429 Too Many Requests
	got429 := false
	for attempt := 0; attempt < 16; attempt++ {
		badLogin, _ := json.Marshal(map[string]string{"username": "kolara_ed", "password": "wrong"})
		r := httptest.NewRequest(http.MethodPost, "https://kolarapatrike.in/api/v1/auth/login", bytes.NewReader(badLogin))
		r.Host = "kolarapatrike.in"
		r.RemoteAddr = "203.0.113.77:54321"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		prodH.ServeHTTP(w, r)
		if w.Code == http.StatusTooManyRequests {
			got429 = true
			break
		}
	}
	if !got429 {
		t.Fatal("expected per-IP login rate limiter to trigger HTTP 429 under rapid brute-force attempts")
	}

	// 8. Production health check verifies SQLite DB readiness, /media/ directory listing is blocked,
	// and Meta WhatsApp webhook rejects unsigned requests when WHATSAPP_APP_SECRET is unset
	healthReq := httptest.NewRequest(http.MethodGet, "https://console.eepaper.io/api/v1/health", nil)
	healthReq.Host = "console.eepaper.io"
	healthRec := httptest.NewRecorder()
	prodH.ServeHTTP(healthRec, healthReq)
	if healthRec.Code != http.StatusOK || !strings.Contains(healthRec.Body.String(), `"db":"ok"`) {
		t.Fatalf("expected 200 health with db=ok, got %d: %s", healthRec.Code, healthRec.Body.String())
	}

	dirReq := httptest.NewRequest(http.MethodGet, "https://console.eepaper.io/media/", nil)
	dirReq.Host = "console.eepaper.io"
	dirRec := httptest.NewRecorder()
	prodH.ServeHTTP(dirRec, dirReq)
	if dirRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 blocking /media/ directory listing, got %d", dirRec.Code)
	}

	waProdReq := httptest.NewRequest(http.MethodPost, "https://console.eepaper.io/api/v1/webhooks/whatsapp", strings.NewReader(`{}`))
	waProdReq.Host = "console.eepaper.io"
	waProdRec := httptest.NewRecorder()
	prodH.ServeHTTP(waProdRec, waProdReq)
	if waProdRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when WHATSAPP_APP_SECRET is unset in production, got %d: %s", waProdRec.Code, waProdRec.Body.String())
	}
}

func TestP1WebStandardsSEOAndTrafficAnalytics(t *testing.T) {
	h, _ := setupTestHandler(t)

	// 1. Verify /robots.txt, /sitemap.xml, /manifest.webmanifest & /icon.svg
	robRec := doReq(t, h, http.MethodGet, "/robots.txt", nil, nil)
	if robRec.Code != http.StatusOK || !strings.Contains(robRec.Body.String(), "Sitemap:") {
		t.Fatalf("expected valid /robots.txt with Sitemap directive, got %d: %s", robRec.Code, robRec.Body.String())
	}

	smRec := doReq(t, h, http.MethodGet, "/sitemap.xml?tenant=kolara-patrike", nil, nil)
	if smRec.Code != http.StatusOK || !strings.Contains(smRec.Body.String(), "<urlset") || !strings.Contains(smRec.Body.String(), "/e/") {
		t.Fatalf("expected valid XML sitemap with edition URLs, got %d: %s", smRec.Code, smRec.Body.String())
	}

	manRec := doReq(t, h, http.MethodGet, "/manifest.webmanifest?tenant=kolara-patrike", nil, nil)
	if manRec.Code != http.StatusOK || !strings.Contains(manRec.Body.String(), `"lang":"kn"`) {
		t.Fatalf("expected Kolara Patrike PWA webmanifest (lang=kn), got %d: %s", manRec.Code, manRec.Body.String())
	}

	icoRec := doReq(t, h, http.MethodGet, "/icon.svg?tenant=kolara-patrike", nil, nil)
	if icoRec.Code != http.StatusOK || !strings.Contains(icoRec.Body.String(), "<svg") {
		t.Fatalf("expected dynamic SVG publisher icon, got %d", icoRec.Code)
	}

	// 2. Verify Dynamic <html lang="kn">, Canonical, NewsArticle JSON-LD & <noscript> Article Fallback on Story URL
	bootRec := doReq(t, h, http.MethodGet, "/api/v1/public/bootstrap?tenant=kolara-patrike", nil, map[string]string{
		"User-Agent": "Mozilla/5.0 (Linux; Android 14; Pixel 8) Mobile Safari/537.36",
		"Referer":    "https://wa.me/",
	})
	var boot struct {
		ActiveEdition models.Edition   `json:"active_edition"`
		Sections      []models.Section `json:"sections"`
	}
	_ = json.NewDecoder(bootRec.Body).Decode(&boot)
	firstSec := boot.Sections[0]

	storyHTMLRec := doReq(t, h, http.MethodGet, "/e/"+boot.ActiveEdition.Slug+"/s/"+firstSec.Slug+"?tenant=kolara-patrike", nil, nil)
	htmlBody := storyHTMLRec.Body.String()
	if storyHTMLRec.Code != http.StatusOK ||
		!strings.Contains(htmlBody, `<html lang="kn">`) ||
		!strings.Contains(htmlBody, `"@type":"NewsArticle"`) ||
		!strings.Contains(htmlBody, `<link rel="canonical"`) ||
		!strings.Contains(htmlBody, `<noscript><article`) {
		t.Fatalf("expected <html lang=kn>, canonical, NewsArticle JSON-LD, and <noscript> article fallback, got:\n%s", htmlBody)
	}

	// 3. Emit client telemetry events (story_open, story_read_time, whatsapp_share) & verify /api/v1/admin/analytics
	for _, ev := range []map[string]any{
		{
			"event_type":  "story_open",
			"edition_id":  boot.ActiveEdition.ID,
			"section_id":  firstSec.ID,
			"page_number": firstSec.PageNumber,
			"meta_label":  firstSec.Headline,
			"referrer":    "https://l.whatsapp.com/",
		},
		{
			"event_type":   "story_read_time",
			"edition_id":   boot.ActiveEdition.ID,
			"section_id":   firstSec.ID,
			"page_number":  firstSec.PageNumber,
			"meta_label":   firstSec.Headline,
			"duration_sec": 48,
		},
		{
			"event_type":  "whatsapp_share",
			"edition_id":  boot.ActiveEdition.ID,
			"section_id":  firstSec.ID,
			"page_number": firstSec.PageNumber,
			"meta_label":  firstSec.Headline,
		},
	} {
		raw, _ := json.Marshal(ev)
		telRec := doReq(t, h, http.MethodPost, "/api/v1/public/telemetry?tenant=kolara-patrike", bytes.NewReader(raw), map[string]string{
			"Content-Type": "application/json",
			"User-Agent":   "Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) Mobile",
		})
		if telRec.Code != http.StatusNoContent {
			t.Fatalf("expected 204 from /api/v1/public/telemetry, got %d", telRec.Code)
		}
	}

	vBody, _ := json.Marshal(map[string]string{"username": "admin", "password": "Admin@123"})
	vLoginRec := doReq(t, h, http.MethodPost, "/api/v1/auth/login?tenant=kolara-patrike", bytes.NewReader(vBody), map[string]string{
		"Content-Type": "application/json",
	})
	if vLoginRec.Code != http.StatusOK {
		t.Fatalf("expected 200 login for admin, got %d: %s", vLoginRec.Code, vLoginRec.Body.String())
	}
	var vAuth struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(vLoginRec.Body).Decode(&vAuth)
	adminToken := vAuth.Token
	anRec := doReq(t, h, http.MethodGet, "/api/v1/admin/analytics?tenant=kolara-patrike", nil, map[string]string{
		"Authorization": "Bearer " + adminToken,
	})
	if anRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/v1/admin/analytics, got %d: %s", anRec.Code, anRec.Body.String())
	}
	var an models.TenantTrafficOverview
	_ = json.NewDecoder(anRec.Body).Decode(&an)
	if an.Today.UniqueVisitors < 1 ||
		an.Today.PageViews < 1 ||
		an.Today.StoryReads < 1 ||
		an.Today.WhatsAppShares < 1 ||
		an.Today.MobileViews < 1 ||
		an.Today.SourceWhatsApp < 1 ||
		an.Today.TotalReadSeconds < 48 ||
		len(an.RecentEvents) < 3 {
		t.Fatalf("unexpected traffic analytics metrics: today=%+v recent_events=%d", an.Today, len(an.RecentEvents))
	}

	// 4. Verify SuperAdmin Registered Users, Full Traffic Visibility & Local CSV/JSON Exports (with strict RBAC)
	forbidRec := doReq(t, h, http.MethodGet, "/api/v1/superadmin/export?format=csv&dataset=users", nil, map[string]string{
		"Authorization": "Bearer " + adminToken,
	})
	if forbidRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for tenant_admin accessing superadmin export, got %d", forbidRec.Code)
	}

	superToken := loginUser(t, h, "superadmin", "SuperAdmin@123")
	saDashRec := doReq(t, h, http.MethodGet, "/api/v1/superadmin/dashboard", nil, map[string]string{
		"Authorization": "Bearer " + superToken,
	})
	if saDashRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on superadmin dashboard, got %d", saDashRec.Code)
	}
	var saDash struct {
		Users           []models.RegisteredUserRecord `json:"users"`
		PlatformTraffic models.TenantTrafficOverview  `json:"platform_traffic"`
	}
	_ = json.NewDecoder(saDashRec.Body).Decode(&saDash)
	if len(saDash.Users) < 2 || saDash.PlatformTraffic.Today.PageViews < 1 {
		t.Fatalf("expected registered users (>=2) and platform traffic in superadmin dashboard, got users=%d pv=%d", len(saDash.Users), saDash.PlatformTraffic.Today.PageViews)
	}

	saTrafRec := doReq(t, h, http.MethodGet, "/api/v1/superadmin/traffic", nil, map[string]string{
		"Authorization": "Bearer " + superToken,
	})
	if saTrafRec.Code != http.StatusOK || !strings.Contains(saTrafRec.Body.String(), `"recent_events"`) {
		t.Fatalf("expected 200 on /api/v1/superadmin/traffic, got %d", saTrafRec.Code)
	}

	csvUsersRec := doReq(t, h, http.MethodGet, "/api/v1/superadmin/export?format=csv&dataset=users", nil, map[string]string{
		"Authorization": "Bearer " + superToken,
	})
	if csvUsersRec.Code != http.StatusOK ||
		!strings.Contains(csvUsersRec.Header().Get("Content-Disposition"), ".csv") ||
		!strings.Contains(csvUsersRec.Body.String(), "superadmin") ||
		strings.Contains(csvUsersRec.Body.String(), "$argon2id$") {
		t.Fatalf("unexpected CSV users export: code=%d disp=%q", csvUsersRec.Code, csvUsersRec.Header().Get("Content-Disposition"))
	}

	csvDailyRec := doReq(t, h, http.MethodGet, "/api/v1/superadmin/export?format=csv&dataset=traffic_daily", nil, map[string]string{
		"Authorization": "Bearer " + superToken,
	})
	if csvDailyRec.Code != http.StatusOK || !strings.Contains(csvDailyRec.Body.String(), "kolara-patrike") {
		t.Fatalf("unexpected CSV traffic_daily export: code=%d body=%s", csvDailyRec.Code, csvDailyRec.Body.String())
	}

	csvEvRec := doReq(t, h, http.MethodGet, "/api/v1/superadmin/export?format=csv&dataset=activity_events", nil, map[string]string{
		"Authorization": "Bearer " + superToken,
	})
	if csvEvRec.Code != http.StatusOK || !strings.Contains(csvEvRec.Body.String(), "story_open") {
		t.Fatalf("unexpected CSV activity_events export: code=%d", csvEvRec.Code)
	}

	jsonAllRec := doReq(t, h, http.MethodGet, "/api/v1/superadmin/export?format=json&dataset=all", nil, map[string]string{
		"Authorization": "Bearer " + superToken,
	})
	if jsonAllRec.Code != http.StatusOK ||
		!strings.Contains(jsonAllRec.Header().Get("Content-Disposition"), ".json") ||
		!strings.Contains(jsonAllRec.Body.String(), `"daily_traffic"`) {
		t.Fatalf("unexpected JSON full export: code=%d", jsonAllRec.Code)
	}

	// 5. Verify Live Visitors, All-Time Totals, Heartbeat, Monthly Archive Endpoint, Custom Crop PNG & WhatsApp Channel URL
	if an.LiveVisitors < 1 || an.AllTime.UniqueVisitors < 1 || an.AllTime.PageViews < 1 {
		t.Fatalf("expected live_visitors>=1 and all_time counters>=1, got live=%d allTime=%+v", an.LiveVisitors, an.AllTime)
	}

	hbRaw, _ := json.Marshal(map[string]any{"event_type": "heartbeat", "edition_id": boot.ActiveEdition.ID, "page_number": 1})
	hbRec := doReq(t, h, http.MethodPost, "/api/v1/public/telemetry?tenant=kolara-patrike", bytes.NewReader(hbRaw), map[string]string{
		"Content-Type": "application/json",
		"User-Agent":   "Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) Mobile",
	})
	if hbRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for heartbeat telemetry, got %d", hbRec.Code)
	}

	anAfterHBRec := doReq(t, h, http.MethodGet, "/api/v1/admin/analytics?tenant=kolara-patrike", nil, map[string]string{
		"Authorization": "Bearer " + adminToken,
	})
	var anAfterHB models.TenantTrafficOverview
	_ = json.NewDecoder(anAfterHBRec.Body).Decode(&anAfterHB)
	if anAfterHB.AllTime.PageViews != an.AllTime.PageViews {
		t.Fatalf("heartbeat should not inflate page_views: before=%d after=%d", an.AllTime.PageViews, anAfterHB.AllTime.PageViews)
	}

	monthStr := boot.ActiveEdition.EditionDate[:7]
	edMonthRec := doReq(t, h, http.MethodGet, "/api/v1/public/editions?tenant=kolara-patrike&month="+monthStr, nil, nil)
	if edMonthRec.Code != http.StatusOK || !strings.Contains(edMonthRec.Body.String(), boot.ActiveEdition.Slug) {
		t.Fatalf("expected active edition in /public/editions?month=%s, got %d: %s", monthStr, edMonthRec.Code, edMonthRec.Body.String())
	}
	edBadMonthRec := doReq(t, h, http.MethodGet, "/api/v1/public/editions?tenant=kolara-patrike&month=bad", nil, nil)
	if edBadMonthRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid month query, got %d", edBadMonthRec.Code)
	}

	cropRec := doReq(t, h, http.MethodGet, "/api/v1/public/share/crop?tenant=kolara-patrike&edition="+boot.ActiveEdition.ID+"&page=1&x=0.10&y=0.10&w=0.40&h=0.40", nil, nil)
	if cropRec.Code != http.StatusOK || cropRec.Header().Get("Content-Type") != "image/png" || !strings.HasPrefix(cropRec.Body.String(), "\x89PNG") {
		t.Fatalf("expected valid PNG from /public/share/crop, got code=%d ct=%q len=%d", cropRec.Code, cropRec.Header().Get("Content-Type"), cropRec.Body.Len())
	}

	updBody, _ := json.Marshal(map[string]any{
		"name":                 "Kolara Patrike",
		"whatsapp_channel_url": "https://whatsapp.com/channel/0029VaExample",
		"chosen_features":      models.DefaultCeilingFeatures(),
	})
	updRec := doReq(t, h, http.MethodPut, "/api/v1/admin/settings?tenant=kolara-patrike", bytes.NewReader(updBody), map[string]string{
		"Authorization": "Bearer " + adminToken,
		"Content-Type":  "application/json",
	})
	if updRec.Code != http.StatusOK {
		t.Fatalf("expected 200 saving whatsapp_channel_url, got %d: %s", updRec.Code, updRec.Body.String())
	}

	statsBootRec := doReq(t, h, http.MethodGet, "/api/v1/public/bootstrap?tenant=kolara-patrike", nil, map[string]string{
		"User-Agent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
	})
	var statsBoot struct {
		Tenant struct {
			WhatsAppChannelURL string `json:"whatsapp_channel_url"`
		} `json:"tenant"`
		ReaderStats *models.ReaderStats `json:"reader_stats"`
	}
	_ = json.NewDecoder(statsBootRec.Body).Decode(&statsBoot)
	if statsBoot.Tenant.WhatsAppChannelURL != "https://whatsapp.com/channel/0029VaExample" || statsBoot.ReaderStats == nil || statsBoot.ReaderStats.LiveVisitors < 1 || statsBoot.ReaderStats.TotalVisitors < 1 {
		t.Fatalf("expected saved whatsapp_channel_url and reader_stats in bootstrap, got %+v", statsBoot)
	}
}

func buildMinimalTestPDF() []byte {
	stream := "BT\n/F1 26 Tf\n1 0 0 1 50 720 Tm\n(WhatsApp Automated Morning Headline) Tj\n/F1 12 Tf\n1 0 0 1 50 680 Tm\n(Authorized publisher sent this PDF directly via WhatsApp.) Tj\n1 0 0 1 50 660 Tm\n(Hosted automatically for the target edition date.) Tj\nET"
	return []byte("%PDF-1.4\n" +
		"1 0 obj << /Type /Catalog /Pages 2 0 R >> endobj\n" +
		"2 0 obj << /Type /Pages /Kids [3 0 R] /Count 1 >> endobj\n" +
		"3 0 obj << /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >> endobj\n" +
		"4 0 obj << /Length 240 >>\nstream\n" + stream + "\nendstream\nendobj\n" +
		"5 0 obj << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> endobj\n" +
		"xref\n0 6\n0000000000 65535 f \n0000000009 00000 n \n0000000058 00000 n \n0000000115 00000 n \n0000000241 00000 n \n0000000533 00000 n \n" +
		"trailer << /Size 6 /Root 1 0 R >>\nstartxref\n601\n%%EOF\n")
}
