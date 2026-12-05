package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"eepaper/internal/models"
	"eepaper/internal/security"

	"github.com/go-chi/chi/v5"
)

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := a.store.Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status":  "degraded",
			"service": "ee-paper",
			"db":      "unavailable",
		})
		return
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":       "ok",
		"service":      "ee-paper",
		"db":           "ok",
		"alloc_mb":     float64(mem.Alloc) / (1024 * 1024),
		"sys_mb":       float64(mem.Sys) / (1024 * 1024),
		"goroutines":   runtime.NumGoroutine(),
		"server_time":  time.Now().UTC().Format(time.RFC3339),
		"mem_limit_mb": a.cfg.MemLimitMB,
	})
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request payload")
		return
	}
	tenant := TenantFromCtx(r.Context())
	user, err := a.store.FindUserForLogin(r.Context(), tenant.ID, req.Username)
	if err != nil || !security.VerifyPassword(req.Password, user.PasswordHash) {
		writeErr(w, http.StatusUnauthorized, "invalid username or password")
		return
	}

	tok, err := security.IssueToken(a.cfg.JWTSecret, user.ID, user.TenantID, user.Username, user.FullName, user.Role, 72*time.Hour)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to sign session token")
		return
	}
	a.setSessionCookie(w, r, tok, int((72 * time.Hour).Seconds()))
	writeJSON(w, http.StatusOK, map[string]any{
		"token": tok,
		"user":  user,
	})
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	a.setSessionCookie(w, r, "", -1)
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

func (a *App) setSessionCookie(w http.ResponseWriter, r *http.Request, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   a.isRequestHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func (a *App) handleRegisterReader(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	if !tenant.Effective.CommentsEnabled {
		writeErr(w, http.StatusForbidden, "reader accounts are not enabled for this publication")
		return
	}
	var req struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		FullName string `json:"full_name"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid payload")
		return
	}
	if len(strings.TrimSpace(req.Username)) < 3 || len(req.Password) < 6 {
		writeErr(w, http.StatusBadRequest, "username (>=3 chars) and password (>=6 chars) required")
		return
	}
	hash, err := security.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "password hashing error")
		return
	}
	u := models.User{
		TenantID:     tenant.ID,
		Username:     strings.TrimSpace(req.Username),
		Email:        strings.TrimSpace(req.Email),
		FullName:     strings.TrimSpace(req.FullName),
		Role:         "reader",
		PasswordHash: hash,
	}
	if u.FullName == "" {
		u.FullName = u.Username
	}
	if err := a.store.CreateUser(r.Context(), &u); err != nil {
		writeErr(w, http.StatusConflict, "username already exists")
		return
	}
	tok, _ := security.IssueToken(a.cfg.JWTSecret, u.ID, u.TenantID, u.Username, u.FullName, u.Role, 168*time.Hour)
	a.setSessionCookie(w, r, tok, int((168 * time.Hour).Seconds()))
	writeJSON(w, http.StatusCreated, map[string]any{"token": tok, "user": u})
}

func (a *App) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"claims": ClaimsFromCtx(r.Context()),
		"tenant": TenantFromCtx(r.Context()),
	})
}

// handlePublicBootstrap delivers everything needed to paint the Reader portal in 1 HTTP call.
func (a *App) handlePublicBootstrap(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	if tenant.ID == "" {
		writeErr(w, http.StatusNotFound, "no publication configured")
		return
	}
	if tenant.Status == "suspended" {
		writeErr(w, http.StatusForbidden, "this publication is currently unavailable")
		return
	}

	pubSlug := strings.TrimSpace(r.URL.Query().Get("pub"))
	dateFilter := strings.TrimSpace(r.URL.Query().Get("date"))
	edSlug := strings.TrimSpace(r.URL.Query().Get("edition"))

	now := time.Now()
	maxVisibleDate := tenant.MaxVisibleEditionDate(now)

	pubs, _ := a.store.ListPublications(r.Context(), tenant.ID)
	if pubs == nil {
		pubs = make([]models.Publication, 0)
	}
	editions, _ := a.store.ListEditions(r.Context(), tenant.ID, pubSlug, dateFilter, false, maxVisibleDate)
	if editions == nil {
		editions = make([]models.Edition, 0)
	}

	targetEdition := edSlug
	if targetEdition == "" && len(editions) > 0 {
		targetEdition = editions[0].ID
	}

	var activeEdition *models.Edition
	pages := make([]models.Page, 0)
	sections := make([]models.Section, 0)
	if ed, pgs, secs, err := a.store.GetEditionWithDetails(r.Context(), tenant.ID, targetEdition, maxVisibleDate); err == nil && tenant.IsEditionPubliclyLive(ed, now) {
		a.store.RecordEditionView(ed.ID)
		a.recordServerActivity(r, tenant, "visit", ed.ID, "", 1, fmt.Sprintf("%s (%s)", ed.Title, ed.EditionDate), 0)
		activeEdition = &ed
		if pgs != nil {
			pages = pgs
		}
		if secs != nil {
			sections = secs
		}
	}

	ads := make([]models.AdBanner, 0)
	if tenant.Effective.DirectAds {
		if fetchedAds, err := a.store.ListAds(r.Context(), tenant.ID, true); err == nil && fetchedAds != nil {
			ads = fetchedAds
		}
		for _, ad := range ads {
			a.store.RecordAdImpression(ad.ID)
		}
	}

	isCustomDomain := IsCustomDomainFromCtx(r.Context())
	type tenantSwitchItem struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	}
	switcher := make([]tenantSwitchItem, 0)
	// Never expose cross-client demo switcher on custom client domains or in production mode
	if !isCustomDomain && !a.cfg.IsProd() {
		allTenants, _ := a.store.ListTenants(r.Context())
		for _, t := range allTenants {
			if t.Status == "active" {
				switcher = append(switcher, tenantSwitchItem{Slug: t.Slug, Name: t.Name})
			}
		}
	}

	var readerStats *models.ReaderStats
	if tenant.Effective.PublicVisitorCounter {
		rs := a.store.GetReaderStats(r.Context(), tenant.ID)
		readerStats = &rs
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"tenant":           tenant,
		"available_pubs":   pubs,
		"editions":         editions,
		"active_edition":   activeEdition,
		"pages":            pages,
		"sections":         sections,
		"ads":              ads,
		"demo_tenants":     switcher,
		"is_custom_domain": isCustomDomain,
		"reader_stats":     readerStats,
	})
}

var validMonthRe = regexp.MustCompile(`^\d{4}-\d{2}$`)

func (a *App) handleListEditionsPublic(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	if tenant.ID == "" || tenant.Status == "suspended" {
		writeErr(w, http.StatusNotFound, "publication unavailable")
		return
	}
	pubSlug := strings.TrimSpace(r.URL.Query().Get("pub"))
	month := strings.TrimSpace(r.URL.Query().Get("month"))
	if month != "" && !validMonthRe.MatchString(month) {
		writeErr(w, http.StatusBadRequest, "invalid month format (expected YYYY-MM)")
		return
	}
	maxVisibleDate := tenant.MaxVisibleEditionDate(time.Now())
	var editions []models.Edition
	if month != "" {
		editions, _ = a.store.ListEditionsByMonth(r.Context(), tenant.ID, pubSlug, month, maxVisibleDate)
	} else {
		editions, _ = a.store.ListEditions(r.Context(), tenant.ID, pubSlug, "", false, maxVisibleDate)
	}
	if editions == nil {
		editions = make([]models.Edition, 0)
	}
	writeJSON(w, http.StatusOK, map[string]any{"editions": editions})
}

func (a *App) handleGetEditionPublic(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	edSlug := chi.URLParam(r, "editionSlug")
	ed, pages, sections, err := a.store.GetEditionWithDetails(r.Context(), tenant.ID, edSlug)
	if err != nil || !tenant.IsEditionPubliclyLive(ed, time.Now()) {
		writeErr(w, http.StatusNotFound, "edition not found or scheduled for later release")
		return
	}
	a.store.RecordEditionView(ed.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"edition":  ed,
		"pages":    pages,
		"sections": sections,
	})
}

func (a *App) handleGetSectionPublic(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	edSlug := chi.URLParam(r, "editionSlug")
	secSlug := chi.URLParam(r, "sectionSlug")
	sec, ed, pg, err := a.store.GetSectionBySlugOrID(r.Context(), tenant.ID, edSlug, secSlug)
	if err != nil || !tenant.IsEditionPubliclyLive(ed, time.Now()) {
		writeErr(w, http.StatusNotFound, "news section not found or scheduled for later release")
		return
	}
	a.store.RecordSectionView(sec.ID)
	a.recordServerActivity(r, tenant, "story_open", ed.ID, sec.ID, sec.PageNumber, sec.Headline, 0)
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant":  tenant,
		"edition": ed,
		"page":    pg,
		"section": sec,
	})
}

func (a *App) handleSearchArchive(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	if !tenant.Effective.ArchiveSearch {
		writeErr(w, http.StatusForbidden, "archive search is disabled for this client")
		return
	}
	q := r.URL.Query().Get("q")
	results, err := a.store.SearchArchive(r.Context(), tenant.ID, q, tenant.MaxVisibleEditionDate(time.Now()))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "search failed")
		return
	}
	if strings.TrimSpace(q) != "" {
		a.recordServerActivity(r, tenant, "archive_search", "", "", 0, strings.TrimSpace(q), 0)
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func isAdminPreviewAllowed(r *http.Request, tenantID string) bool {
	cl := ClaimsFromCtx(r.Context())
	if cl == nil {
		return false
	}
	if cl.Role == "superadmin" {
		return true
	}
	return cl.TenantID == tenantID && (cl.Role == "tenant_admin" || cl.Role == "editor")
}

// handleShareClip lazily composites & caches the Branded WhatsApp Newspaper Clipping PNG with QR code.
func (a *App) handleShareClip(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	if !tenant.Effective.WhatsAppShare {
		writeErr(w, http.StatusForbidden, "clipping sharing is disabled for this publication")
		return
	}
	secID := strings.TrimSuffix(chi.URLParam(r, "sectionFile"), ".png")
	sec, ed, pg, err := a.store.GetSectionBySlugOrID(r.Context(), tenant.ID, "", secID)
	if err != nil || (!isAdminPreviewAllowed(r, tenant.ID) && !tenant.IsEditionPubliclyLive(ed, time.Now())) {
		writeErr(w, http.StatusNotFound, "section not found")
		return
	}

	diskImgPath := a.mediaURLToDiskPath(pg.ImageURL)
	shareURL := fmt.Sprintf("%s/e/%s/s/%s", a.requestBaseURL(r), ed.Slug, sec.Slug)
	if !IsCustomDomainFromCtx(r.Context()) && tenant.Slug != "" {
		shareURL += "?tenant=" + tenant.Slug
	}

	clipPath, err := a.clipper.EnsureBrandedClip(tenant, ed, sec, diskImgPath, shareURL)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to render branded clipping: "+err.Error())
		return
	}
	a.store.RecordSectionShare(sec.ID)
	if r.URL.Query().Get("download") == "1" {
		a.recordServerActivity(r, tenant, "clip_download", ed.ID, sec.ID, sec.PageNumber, sec.Headline, 0)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-clip.png"`, sec.Slug))
	} else {
		a.recordServerActivity(r, tenant, "whatsapp_share", ed.ID, sec.ID, sec.PageNumber, sec.Headline, 0)
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, clipPath)
}

// handleShareCustomCrop renders a branded newspaper clipping PNG + QR footer for a user-selected page area.
func (a *App) handleShareCustomCrop(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	if !tenant.Effective.WhatsAppShare {
		writeErr(w, http.StatusForbidden, "clipping sharing is disabled for this publication")
		return
	}
	q := r.URL.Query()
	edID := strings.TrimSpace(q.Get("edition"))
	pageNo, _ := strconv.Atoi(strings.TrimSpace(q.Get("page")))
	x, errX := strconv.ParseFloat(q.Get("x"), 64)
	y, errY := strconv.ParseFloat(q.Get("y"), 64)
	cw, errW := strconv.ParseFloat(q.Get("w"), 64)
	ch, errH := strconv.ParseFloat(q.Get("h"), 64)
	if edID == "" || pageNo < 1 || errX != nil || errY != nil || errW != nil || errH != nil {
		writeErr(w, http.StatusBadRequest, "invalid crop parameters")
		return
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	if x > 0.98 || y > 0.98 || cw < 0.02 || ch < 0.02 {
		writeErr(w, http.StatusBadRequest, "crop selection too small")
		return
	}
	if x+cw > 1.0 {
		cw = 1.0 - x
	}
	if y+ch > 1.0 {
		ch = 1.0 - y
	}

	now := time.Now()
	ed, pages, _, err := a.store.GetEditionWithDetails(r.Context(), tenant.ID, edID, tenant.MaxVisibleEditionDate(now))
	if err != nil || (!isAdminPreviewAllowed(r, tenant.ID) && !tenant.IsEditionPubliclyLive(ed, now)) {
		writeErr(w, http.StatusNotFound, "edition not found")
		return
	}
	var targetPage *models.Page
	for i := range pages {
		if pages[i].PageNumber == pageNo {
			targetPage = &pages[i]
			break
		}
	}
	if targetPage == nil {
		writeErr(w, http.StatusNotFound, "page not found")
		return
	}

	diskImgPath := a.mediaURLToDiskPath(targetPage.ImageURL)
	shareURL := fmt.Sprintf("%s/e/%s?page=%d", a.requestBaseURL(r), ed.Slug, pageNo)
	if !IsCustomDomainFromCtx(r.Context()) && tenant.Slug != "" {
		shareURL += "&tenant=" + tenant.Slug
	}

	var buf bytes.Buffer
	box := models.SectionBox{PageID: targetPage.ID, PageNumber: pageNo, X: x, Y: y, Width: cw, Height: ch}
	if err := a.clipper.RenderCustomCropPNG(&buf, tenant, ed, pageNo, diskImgPath, shareURL, box); err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to render crop clipping: "+err.Error())
		return
	}
	a.store.RecordEditionView(ed.ID)
	label := fmt.Sprintf("%s • Page %d Custom Clip", ed.Title, pageNo)
	if q.Get("download") == "1" {
		a.recordServerActivity(r, tenant, "clip_download", ed.ID, "", pageNo, label, 0)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-p%d-clip.png"`, ed.Slug, pageNo))
	} else {
		a.recordServerActivity(r, tenant, "whatsapp_share", ed.ID, "", pageNo, label, 0)
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

// handleShareOG lazily renders & caches the 1200x630 OpenGraph preview image for WhatsApp/Social crawlers.
func (a *App) handleShareOG(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	secID := strings.TrimSuffix(chi.URLParam(r, "sectionFile"), ".jpg")
	sec, ed, pg, err := a.store.GetSectionBySlugOrID(r.Context(), tenant.ID, "", secID)
	if err != nil || (!isAdminPreviewAllowed(r, tenant.ID) && !tenant.IsEditionPubliclyLive(ed, time.Now())) {
		writeErr(w, http.StatusNotFound, "section not found")
		return
	}

	diskImgPath := a.mediaURLToDiskPath(pg.ImageURL)
	ogPath, err := a.clipper.EnsureOpenGraphCard(tenant, ed, sec, diskImgPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to render social card")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, ogPath)
}

func (a *App) handleAdClick(w http.ResponseWriter, r *http.Request) {
	adID := chi.URLParam(r, "adID")
	a.store.RecordAdClick(adID)
	tenant := TenantFromCtx(r.Context())
	a.recordServerActivity(r, tenant, "ad_click", "", "", 0, "Sponsor Banner #"+adID[:min(6, len(adID))], 0)
	writeJSON(w, http.StatusOK, map[string]string{"status": "recorded"})
}

func (a *App) mediaURLToDiskPath(mediaURL string) string {
	rel := strings.TrimPrefix(mediaURL, "/media/")
	return filepath.Join(a.cfg.StorageDir, filepath.FromSlash(rel))
}
