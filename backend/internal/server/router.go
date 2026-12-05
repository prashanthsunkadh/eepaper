package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"eepaper/internal/clipper"
	"eepaper/internal/config"
	"eepaper/internal/db"
	"eepaper/internal/models"
	"eepaper/internal/pdf"
	"eepaper/internal/security"
	"eepaper/internal/whatsapp"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// App wires together the single-binary monolith services.
type App struct {
	cfg          config.Config
	store        *db.Store
	clipper      *clipper.Service
	wa           *whatsapp.Service
	uiFS         fs.FS
	authLimiter  *security.RateLimiter
	writeLimiter *security.RateLimiter
}

func NewApp(cfg config.Config, store *db.Store, clipSvc *clipper.Service, uiFS fs.FS) *App {
	return &App{
		cfg:          cfg,
		store:        store,
		clipper:      clipSvc,
		wa:           whatsapp.NewService(cfg, store, clipSvc),
		uiFS:         uiFS,
		authLimiter:  security.NewRateLimiter(12, 10),
		writeLimiter: security.NewRateLimiter(25, 30),
	}
}

func (a *App) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.Compress(5))
	r.Use(a.securityHeaders)
	r.Use(a.resolveTenantMiddleware)
	r.Use(a.optionalAuthMiddleware)

	// Web Standards, Search Engine Discovery & PWA Endpoints
	r.Get("/robots.txt", a.handleRobotsTxt)
	r.Get("/sitemap.xml", a.handleSitemapXML)
	r.Get("/manifest.webmanifest", a.handleWebManifest)
	r.Get("/icon.svg", a.handleDynamicIconSVG)

	// Static media files (/media/pages/*, /media/ads/*, /media/clips/*) with embargo & draft enforcement
	mediaServer := http.StripPrefix("/media/", http.FileServer(http.Dir(a.cfg.StorageDir)))
	r.Get("/media/*", func(w http.ResponseWriter, req *http.Request) {
		if strings.Contains(req.URL.Path, "..") {
			http.NotFound(w, req)
			return
		}
		trimmed := strings.TrimPrefix(req.URL.Path, "/media/")
		cleanRel := filepath.Clean(filepath.FromSlash(trimmed))
		if cleanRel == "." || strings.HasPrefix(cleanRel, "..") {
			http.NotFound(w, req)
			return
		}
		diskPath := filepath.Join(a.cfg.StorageDir, cleanRel)
		if info, err := os.Stat(diskPath); err != nil || info.IsDir() {
			http.NotFound(w, req)
			return
		}
		privatePreview := false
		parts := strings.Split(trimmed, "/")
		if len(parts) >= 2 && parts[0] == "pages" {
			maybeEdID := parts[1]
			if ed, err := a.store.GetEditionBasicByID(req.Context(), maybeEdID); err == nil {
				edTenant, tErr := a.store.GetTenantByID(req.Context(), ed.TenantID)
				if tErr != nil || edTenant.Status == "suspended" {
					http.NotFound(w, req)
					return
				}
				if !edTenant.IsEditionPubliclyLive(ed, time.Now()) {
					if !isAdminPreviewAllowed(req, ed.TenantID) {
						w.Header().Set("Cache-Control", "no-store")
						http.NotFound(w, req)
						return
					}
					privatePreview = true
				} else if strings.HasSuffix(strings.ToLower(req.URL.Path), ".pdf") && !edTenant.Effective.PagePDFDownload && !isAdminPreviewAllowed(req, ed.TenantID) {
					writeErr(w, http.StatusForbidden, "PDF download is disabled for this publication")
					return
				}
			}
		}
		if privatePreview {
			w.Header().Set("Cache-Control", "private, no-store")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		mediaServer.ServeHTTP(w, req)
	})

	authRL := a.authLimiter.Middleware(a.cfg.TrustProxyHeaders)
	writeRL := a.writeLimiter.Middleware(a.cfg.TrustProxyHeaders)

	r.Route("/api/v1", func(api chi.Router) {
		api.Get("/health", a.handleHealth)
		api.With(authRL).Post("/auth/login", a.handleLogin)
		api.Post("/auth/logout", a.handleLogout)
		api.With(authRL).Post("/auth/register-reader", a.handleRegisterReader)
		api.With(a.requireAuth).Get("/auth/me", a.handleMe)

		// WhatsApp-to-ePaper Zero-Touch Publishing Webhooks (Official Meta Cloud API + Generic Bridge)
		api.Get("/webhooks/whatsapp", a.handleWhatsAppVerifyChallenge)
		api.Post("/webhooks/whatsapp", a.handleWhatsAppCloudWebhook)
		api.With(writeRL).Post("/webhooks/whatsapp/ingest", a.handleWhatsAppBridgeIngest)

		// Public Reader & WhatsApp Sharing APIs
		api.Route("/public", func(pub chi.Router) {
			pub.Get("/bootstrap", a.handlePublicBootstrap)
			pub.Get("/editions", a.handleListEditionsPublic)
			pub.Get("/editions/{editionSlug}", a.handleGetEditionPublic)
			pub.Get("/editions/{editionSlug}/sections/{sectionSlug}", a.handleGetSectionPublic)
			pub.Get("/search", a.handleSearchArchive)
			pub.Get("/share/clip/{sectionFile}", a.handleShareClip)
			pub.Get("/share/crop", a.handleShareCustomCrop)
			pub.Get("/share/og/{sectionFile}", a.handleShareOG)
			pub.Post("/ads/{adID}/click", a.handleAdClick)
			pub.With(writeRL).Post("/telemetry", a.handlePublicTelemetry)

			// Stage-2 Ready Comments APIs (Strictly gated by per-client CommentsEnabled toggle)
			pub.Get("/sections/{sectionID}/comments", a.handleListPublicComments)
			pub.With(writeRL, a.requireAuth).Post("/sections/{sectionID}/comments", a.handlePostComment)
		})

		// Client / Publisher Admin Studio APIs
		api.Route("/admin", func(adm chi.Router) {
			adm.Use(a.requireAdmin)
			adm.Get("/overview", a.handleAdminOverview)
			adm.Get("/analytics", a.handleAdminTrafficAnalytics)
			adm.Get("/editions/{id}", a.handleAdminEditionDetail)
			adm.Post("/editions/upload", a.handleAdminUploadEdition)
			adm.Patch("/editions/{id}", a.handleAdminPatchEdition)
			adm.Delete("/editions/{id}", a.handleAdminDeleteEdition)

			adm.Post("/sections", a.handleAdminSaveSection)
			adm.Put("/sections/{id}", a.handleAdminSaveSection)
			adm.Post("/sections/merge", a.handleAdminMergeSections)
			adm.Delete("/sections/{id}", a.handleAdminDeleteSection)

			adm.Put("/settings", a.handleAdminUpdateSettings)
			adm.Post("/publications", a.handleAdminCreatePublication)
			adm.Post("/ads", a.handleAdminCreateAd)
			adm.Delete("/ads/{id}", a.handleAdminDeleteAd)
			adm.Post("/invoices", a.handleAdminCreateInvoice)
			adm.Post("/users", a.handleAdminCreateStaff)
			adm.Patch("/comments/{id}", a.handleAdminModerateComment)

			// WhatsApp Authorized Senders, Audit Logs & 1-Click Local Simulator
			adm.Get("/whatsapp/senders", a.handleAdminListWhatsAppSenders)
			adm.Post("/whatsapp/senders", a.handleAdminCreateWhatsAppSender)
			adm.Delete("/whatsapp/senders/{id}", a.handleAdminDeleteWhatsAppSender)
			adm.Get("/whatsapp/logs", a.handleAdminListWhatsAppLogs)
			adm.Post("/whatsapp/simulate", a.handleAdminSimulateWhatsAppUpload)
		})

		// Platform Super-Admin Console APIs
		api.Route("/superadmin", func(sa chi.Router) {
			sa.Use(a.requireSuperAdmin)
			sa.Get("/dashboard", a.handleSuperAdminDashboard)
			sa.Get("/traffic", a.handleSuperAdminTraffic)
			sa.Get("/export", a.handleSuperAdminExport)
			sa.Post("/tenants", a.handleSuperAdminCreateTenant)
			sa.Put("/tenants/{id}", a.handleSuperAdminUpdateTenant)
		})
	})

	// All frontend routes fall through to the OpenGraph Dynamic Meta Injector + Embedded React SPA
	r.NotFound(a.serveSPAWithOpenGraph)
	return r
}

// --- Super-Admin Handlers ---

func (a *App) handleSuperAdminDashboard(w http.ResponseWriter, r *http.Request) {
	a.store.FlushCounters()
	tenants, err := a.store.ListTenants(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	stats, _ := a.store.GetPlatformStats(r.Context())
	users, _ := a.store.ListAllRegisteredUsers(r.Context(), "")
	nowLoc := a.loadDefaultLocation()
	since7d := time.Now().In(nowLoc).AddDate(0, 0, -6).Format("2006-01-02")
	tenantTraffic := a.store.GetPlatformTrafficByTenant7d(r.Context(), since7d)
	platformTraffic, _ := a.store.GetPlatformTrafficOverview(r.Context(), time.Now().In(nowLoc))
	writeJSON(w, http.StatusOK, map[string]any{
		"tenants":          tenants,
		"stats":            stats,
		"users":            users,
		"tenant_traffic":   tenantTraffic,
		"platform_traffic": platformTraffic,
	})
}

func (a *App) handleSuperAdminCreateTenant(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name              string                `json:"name"`
		Slug              string                `json:"slug"`
		Domain            string                `json:"domain"`
		PlanName          string                `json:"plan_name"`
		DefaultLang       string                `json:"default_lang"`
		PublishCutoffTime string                `json:"publish_cutoff_time"`
		PublishTimezone   string                `json:"publish_timezone"`
		AdminUsername     string                `json:"admin_username"`
		AdminEmail        string                `json:"admin_email"`
		AdminPassword     string                `json:"admin_password"`
		CeilingFeatures   models.ClientFeatures `json:"ceiling_features"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid payload")
		return
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.AdminUsername) == "" || len(req.AdminPassword) < 6 {
		writeErr(w, http.StatusBadRequest, "client name, admin username, and password (>=6 chars) required")
		return
	}
	slug := pdf.MakeSlug(req.Slug, pdf.MakeSlug(req.Name, "client-"+db.NewID()[:6]))
	if req.PlanName == "" {
		req.PlanName = "Standard"
	}
	if req.DefaultLang == "" {
		req.DefaultLang = "en"
	}
	if strings.TrimSpace(req.PublishTimezone) == "" {
		req.PublishTimezone = "Asia/Kolkata"
	}

	t := models.Tenant{
		Slug:              slug,
		Name:              strings.TrimSpace(req.Name),
		Domain:            db.NormalizeDomainHost(req.Domain),
		Tagline:           "Digital Newspaper Edition",
		PrimaryColor:      "#b91c1c",
		MastheadBg:        "#0f172a",
		FooterText:        req.Name + " • Digital ePaper",
		DefaultLang:       req.DefaultLang,
		Status:            "active",
		PlanName:          req.PlanName,
		PublishCutoffTime: models.NormalizeCutoffHHMM(req.PublishCutoffTime),
		PublishTimezone:   strings.TrimSpace(req.PublishTimezone),
		CeilingFeatures:   req.CeilingFeatures,
		ChosenFeatures:    req.CeilingFeatures,
	}
	if err := a.store.CreateTenant(r.Context(), &t); err != nil {
		writeErr(w, http.StatusConflict, "tenant slug or domain conflict: "+err.Error())
		return
	}

	// Provision default publication + client admin user
	_ = a.store.CreatePublication(r.Context(), &models.Publication{
		TenantID:  t.ID,
		Slug:      "main-edition",
		Name:      t.Name + " Main Edition",
		PubType:   "newspaper",
		Language:  t.DefaultLang,
		IsDefault: true,
	})

	hash, _ := security.HashPassword(req.AdminPassword)
	_ = a.store.CreateUser(r.Context(), &models.User{
		TenantID:     t.ID,
		Username:     req.AdminUsername,
		Email:        req.AdminEmail,
		FullName:     t.Name + " Admin",
		Role:         "tenant_admin",
		PasswordHash: hash,
	})

	t.Effective = models.ResolveEffective(t.CeilingFeatures, t.ChosenFeatures)
	writeJSON(w, http.StatusCreated, t)
}

func (a *App) handleSuperAdminUpdateTenant(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Name              string                `json:"name"`
		Domain            string                `json:"domain"`
		Status            string                `json:"status"`
		PlanName          string                `json:"plan_name"`
		PublishCutoffTime string                `json:"publish_cutoff_time"`
		PublishTimezone   string                `json:"publish_timezone"`
		CeilingFeatures   models.ClientFeatures `json:"ceiling_features"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid payload")
		return
	}
	if req.Status != "suspended" {
		req.Status = "active"
	}
	if err := a.store.UpdateTenantSuperAdmin(
		r.Context(), id, req.Name, db.NormalizeDomainHost(req.Domain), req.Status, req.PlanName,
		req.PublishCutoffTime, req.PublishTimezone, req.CeilingFeatures,
	); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	updated, _ := a.store.GetTenantByID(r.Context(), id)
	writeJSON(w, http.StatusOK, updated)
}

// --- Stage-2 Ready Comments Handlers (Feature-Gated per Client) ---

func (a *App) handleListPublicComments(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	if !tenant.Effective.CommentsEnabled {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false, "comments": []models.SectionComment{}})
		return
	}
	secID := chi.URLParam(r, "sectionID")
	comments, _ := a.store.ListComments(r.Context(), tenant.ID, secID, false)
	writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "comments": comments})
}

func (a *App) handlePostComment(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	if !tenant.Effective.CommentsEnabled {
		writeErr(w, http.StatusForbidden, "comments are disabled for this publication")
		return
	}
	claims := ClaimsFromCtx(r.Context())
	var req struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Content) == "" {
		writeErr(w, http.StatusBadRequest, "comment content required")
		return
	}
	status := "pending"
	if tenant.Effective.CommentModerationMode == "auto_publish" {
		status = "approved"
	}
	c := models.SectionComment{
		TenantID:   tenant.ID,
		SectionID:  chi.URLParam(r, "sectionID"),
		UserID:     claims.UserID,
		AuthorName: claims.FullName,
		Content:    strings.TrimSpace(req.Content),
		Status:     status,
	}
	if c.AuthorName == "" {
		c.AuthorName = claims.Username
	}
	if err := a.store.CreateComment(r.Context(), &c); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (a *App) handleAdminModerateComment(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	id := chi.URLParam(r, "id")
	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid payload")
		return
	}
	if req.Status != "approved" && req.Status != "rejected" {
		req.Status = "pending"
	}
	if err := a.store.ModerateComment(r.Context(), tenant.ID, id, req.Status); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": req.Status})
}
