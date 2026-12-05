package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"eepaper/internal/db"
	"eepaper/internal/models"
	"eepaper/internal/pdf"
	"eepaper/internal/security"

	"github.com/go-chi/chi/v5"
	_ "golang.org/x/image/webp"
)

func (a *App) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	a.store.FlushCounters()
	now := time.Now()
	pubs, _ := a.store.ListPublications(r.Context(), tenant.ID)
	editions, _ := a.store.ListEditions(r.Context(), tenant.ID, "", "", true)
	for i := range editions {
		tenant.AnnotateEditionSchedule(&editions[i], now)
	}
	ads, _ := a.store.ListAds(r.Context(), tenant.ID, false)
	invoices, _ := a.store.ListInvoices(r.Context(), tenant.ID)
	users, _ := a.store.ListTenantUsers(r.Context(), tenant.ID)
	comments, _ := a.store.ListComments(r.Context(), tenant.ID, "", true)
	waSenders, _ := a.store.ListWhatsAppSenders(r.Context(), tenant.ID)
	waLogs, _ := a.store.ListWhatsAppIngestLogs(r.Context(), tenant.ID)
	traffic, _ := a.store.GetTenantTrafficOverview(r.Context(), tenant.ID, now.In(tenant.LoadPublishLocation()))

	writeJSON(w, http.StatusOK, map[string]any{
		"tenant":           tenant,
		"publications":     pubs,
		"editions":         editions,
		"ads":              ads,
		"invoices":         invoices,
		"users":            users,
		"comments":         comments,
		"whatsapp_senders": waSenders,
		"whatsapp_logs":    waLogs,
		"traffic":          traffic,
		"whatsapp_config": map[string]any{
			"meta_webhook_url":     a.cfg.PublicBaseURL + "/api/v1/webhooks/whatsapp",
			"bridge_ingest_url":    a.cfg.PublicBaseURL + "/api/v1/webhooks/whatsapp/ingest",
			"verify_token":         a.cfg.WhatsAppVerifyToken,
			"cloud_api_configured": a.cfg.WhatsAppAccessToken != "" && a.cfg.WhatsAppPhoneNumberID != "",
			"default_timezone":     a.cfg.DefaultTimezone,
		},
	})
}

func (a *App) handleAdminEditionDetail(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	id := chi.URLParam(r, "id")
	ed, pages, sections, err := a.store.GetEditionWithDetails(r.Context(), tenant.ID, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "edition not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"edition":  ed,
		"pages":    pages,
		"sections": sections,
	})
}

// handleAdminUploadEdition ingests compact WebP/JPEG page renders + PDF.js glyph coordinates,
// automatically clusters multi-column news sections via XY-Cut (or pixel fallback), and saves the edition.
func (a *App) handleAdminUploadEdition(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 128<<20)
	// Bounded upload memory (32 MiB multipart buffer) safe for 1GB RAM Free-Tier VMs
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid multipart upload: "+err.Error())
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()

	tenant := TenantFromCtx(r.Context())
	title := strings.TrimSpace(r.FormValue("title"))
	pubID := strings.TrimSpace(r.FormValue("publication_id"))
	edDate := strings.TrimSpace(r.FormValue("edition_date"))
	status := strings.TrimSpace(r.FormValue("status"))
	isImp := r.FormValue("is_important") == "true"

	if title == "" {
		title = "Daily Edition"
	}
	if edDate == "" {
		edDate = time.Now().Format("2006-01-02")
	}
	if status != "draft" {
		status = "published"
	}

	if pubID == "" {
		pubs, _ := a.store.ListPublications(r.Context(), tenant.ID)
		if len(pubs) == 0 {
			writeErr(w, http.StatusBadRequest, "create a publication first")
			return
		}
		pubID = pubs[0].ID
	}

	pageCount, _ := strconv.Atoi(r.FormValue("page_count"))
	if pageCount <= 0 || pageCount > 120 {
		writeErr(w, http.StatusBadRequest, "page_count must be between 1 and 120")
		return
	}

	editionID := db.NewID()
	edDir := filepath.Join(a.cfg.StorageDir, "pages", editionID)
	if err := os.MkdirAll(edDir, 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, "storage directory error")
		return
	}
	uploadSaved := false
	defer func() {
		if !uploadSaved {
			_ = os.RemoveAll(edDir)
		}
	}()

	// Optionally archive raw PDF only when enabled per client
	var pdfURL string
	if tenant.Effective.KeepRawPDF {
		if rawFile, hdr, err := r.FormFile("raw_pdf"); err == nil {
			defer rawFile.Close()
			ext := filepath.Ext(hdr.Filename)
			if ext == "" {
				ext = ".pdf"
			}
			rawPath := filepath.Join(edDir, "original"+ext)
			if out, err := os.Create(rawPath); err == nil {
				_, _ = io.Copy(out, rawFile)
				_ = out.Close()
				pdfURL = fmt.Sprintf("/media/pages/%s/original%s", editionID, ext)
			}
		}
	}

	var pages []models.Page
	var allSections []models.Section

	for pNo := 1; pNo <= pageCount; pNo++ {
		imgFile, imgHdr, err := r.FormFile(fmt.Sprintf("page_%d_image", pNo))
		if err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("missing page_%d_image", pNo))
			return
		}
		imgBytes, err := io.ReadAll(imgFile)
		_ = imgFile.Close()
		if err != nil {
			writeErr(w, http.StatusBadRequest, "failed reading page image")
			return
		}

		ext := strings.ToLower(filepath.Ext(imgHdr.Filename))
		if ext != ".webp" && ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
			ext = ".webp"
		}
		imgName := fmt.Sprintf("p%d%s", pNo, ext)
		imgPath := filepath.Join(edDir, imgName)
		if err := os.WriteFile(imgPath, imgBytes, 0o644); err != nil {
			writeErr(w, http.StatusInternalServerError, "failed saving page image")
			return
		}
		imgURL := fmt.Sprintf("/media/pages/%s/%s", editionID, imgName)

		thumbURL := imgURL
		if thFile, thHdr, err := r.FormFile(fmt.Sprintf("page_%d_thumb", pNo)); err == nil {
			thExt := strings.ToLower(filepath.Ext(thHdr.Filename))
			if thExt == "" {
				thExt = ext
			}
			thName := fmt.Sprintf("p%d_thumb%s", pNo, thExt)
			thPath := filepath.Join(edDir, thName)
			if out, err := os.Create(thPath); err == nil {
				_, _ = io.Copy(out, thFile)
				_ = out.Close()
				thumbURL = fmt.Sprintf("/media/pages/%s/%s", editionID, thName)
			}
			_ = thFile.Close()
		}

		decodedImg, _, _ := image.Decode(bytes.NewReader(imgBytes))
		pw, ph := 1200, 1700
		if decodedImg != nil {
			pw = decodedImg.Bounds().Dx()
			ph = decodedImg.Bounds().Dy()
		}

		pageID := db.NewID()
		pages = append(pages, models.Page{
			ID:         pageID,
			TenantID:   tenant.ID,
			EditionID:  editionID,
			PageNumber: pNo,
			Width:      pw,
			Height:     ph,
			ImageURL:   imgURL,
			ThumbURL:   thumbURL,
		})

		if tenant.Effective.AutoSectioning {
			var glyphs []models.GlyphItem
			if gStr := r.FormValue(fmt.Sprintf("page_%d_glyphs", pNo)); gStr != "" {
				_ = json.Unmarshal([]byte(gStr), &glyphs)
			}
			var layout models.PageLayoutHints
			if lStr := r.FormValue(fmt.Sprintf("page_%d_layout", pNo)); lStr != "" {
				_ = json.Unmarshal([]byte(lStr), &layout)
			}
			secs := pdf.AutoSectionPageWithLayout(pageID, pNo, glyphs, layout, decodedImg, tenant.Effective.LegacyIndicConverter)
			allSections = append(allSections, secs...)
		}
	}

	slug := fmt.Sprintf("%s-%s-%s", pdf.MakeSlug(title, "edition"), edDate, editionID[:6])
	ed := &models.Edition{
		ID:            editionID,
		TenantID:      tenant.ID,
		PublicationID: pubID,
		Slug:          slug,
		Title:         title,
		EditionDate:   edDate,
		Status:        status,
		IsImportant:   isImp,
		PageCount:     len(pages),
		CoverURL:      pages[0].ThumbURL,
		PDFURL:        pdfURL,
	}

	if err := a.store.CreateEditionTx(r.Context(), ed, pages, allSections); err != nil {
		writeErr(w, http.StatusInternalServerError, "failed saving edition: "+err.Error())
		return
	}
	uploadSaved = true

	// Cleanly replace any older edition for the same (publication_id, edition_date) when requested by Studio UI
	if r.FormValue("replace_same_date") == "true" {
		if existing, err := a.store.ListEditions(r.Context(), tenant.ID, "", edDate, true); err == nil {
			for _, old := range existing {
				if old.ID != ed.ID && old.PublicationID == pubID && old.EditionDate == edDate {
					_ = a.store.DeleteEdition(r.Context(), tenant.ID, old.ID)
					if strings.Contains(old.CoverURL, "/media/pages/"+old.ID+"/") {
						_ = os.RemoveAll(filepath.Join(a.cfg.StorageDir, "pages", old.ID))
					}
				}
			}
		}
	}

	tenant.AnnotateEditionSchedule(ed, time.Now())

	writeJSON(w, http.StatusCreated, map[string]any{
		"edition":        ed,
		"pages_count":    len(pages),
		"sections_count": len(allSections),
	})
}

func (a *App) handleAdminPatchEdition(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	id := chi.URLParam(r, "id")
	var req struct {
		Status       string `json:"status"`
		IsImportant  bool   `json:"is_important"`
		BypassCutoff bool   `json:"bypass_cutoff"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.Status != "draft" {
		req.Status = "published"
	}
	if err := a.store.UpdateEditionMeta(r.Context(), tenant.ID, id, req.Status, req.IsImportant, req.BypassCutoff); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (a *App) handleAdminDeleteEdition(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	id := chi.URLParam(r, "id")
	if err := a.store.DeleteEdition(r.Context(), tenant.ID, id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = os.RemoveAll(filepath.Join(a.cfg.StorageDir, "pages", id))
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (a *App) handleAdminSaveSection(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	var sec models.Section
	if err := json.NewDecoder(r.Body).Decode(&sec); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid section payload")
		return
	}
	if idParam := chi.URLParam(r, "id"); idParam != "" {
		sec.ID = idParam
	}
	sec.TenantID = tenant.ID
	if sec.Headline == "" {
		sec.Headline = "Untitled Story"
	}
	sec.BodyUnicode = pdf.NormalizeArticleText(sec.BodyUnicode, tenant.Effective.LegacyIndicConverter)
	if sec.Summary == "" {
		sec.Summary = pdf.Summarize(sec.BodyUnicode, 200)
	}
	if sec.Category == "" {
		sec.Category = pdf.InferCategory(sec.Headline, sec.BodyUnicode)
	}
	if sec.Slug == "" {
		sec.Slug = fmt.Sprintf("p%d-%s-%d", sec.PageNumber, pdf.MakeSlug(sec.Headline, "story"), time.Now().Unix()%10000)
	}

	if err := a.store.UpsertSection(r.Context(), &sec); err != nil {
		writeErr(w, http.StatusInternalServerError, "failed saving section: "+err.Error())
		return
	}
	a.clipper.InvalidateSection(sec.ID)
	writeJSON(w, http.StatusOK, sec)
}

func (a *App) handleAdminMergeSections(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	var req struct {
		PrimaryID   string `json:"primary_id"`
		SecondaryID string `json:"secondary_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid payload")
		return
	}
	if err := a.store.MergeSections(r.Context(), tenant.ID, req.PrimaryID, req.SecondaryID); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.clipper.InvalidateSection(req.PrimaryID)
	a.clipper.InvalidateSection(req.SecondaryID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "merged"})
}

func (a *App) handleAdminDeleteSection(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	id := chi.URLParam(r, "id")
	if err := a.store.DeleteSection(r.Context(), tenant.ID, id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.clipper.InvalidateSection(id)
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// handleAdminUpdateSettings updates Client Branding and Per-Client Feature Switchboard preferences.
func (a *App) handleAdminUpdateSettings(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	var req struct {
		Name               string                `json:"name"`
		Tagline            string                `json:"tagline"`
		LogoURL            string                `json:"logo_url"`
		PrimaryColor       string                `json:"primary_color"`
		MastheadBg         string                `json:"masthead_bg"`
		FooterText         string                `json:"footer_text"`
		WhatsAppChannelURL string                `json:"whatsapp_channel_url"`
		DefaultLang        string                `json:"default_lang"`
		ChosenFeatures     models.ClientFeatures `json:"chosen_features"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid settings payload")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		req.Name = tenant.Name
	}
	cleanLogo, err := security.SanitizePublicWebURL(req.LogoURL, true)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid logo_url: "+err.Error())
		return
	}
	cleanChannelURL, err := security.SanitizePublicWebURL(req.WhatsAppChannelURL, false)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid whatsapp_channel_url: "+err.Error())
		return
	}
	if err := a.store.UpdateTenantBrandingAndFeatures(
		r.Context(), tenant.ID, req.Name, req.Tagline, cleanLogo,
		req.PrimaryColor, req.MastheadBg, req.FooterText, cleanChannelURL, req.DefaultLang, req.ChosenFeatures,
	); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	updated, _ := a.store.GetTenantByID(r.Context(), tenant.ID)
	writeJSON(w, http.StatusOK, updated)
}

func (a *App) handleAdminCreatePublication(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	if !tenant.Effective.MultiPublications {
		writeErr(w, http.StatusForbidden, "multi-publications feature is disabled for this client")
		return
	}
	var pub models.Publication
	if err := json.NewDecoder(r.Body).Decode(&pub); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid payload")
		return
	}
	pub.TenantID = tenant.ID
	if pub.PubType != "magazine" {
		pub.PubType = "newspaper"
	}
	if pub.Slug == "" {
		pub.Slug = pdf.MakeSlug(pub.Name, "pub-"+db.NewID()[:6])
	}
	if err := a.store.CreatePublication(r.Context(), &pub); err != nil {
		writeErr(w, http.StatusConflict, "publication slug already exists")
		return
	}
	writeJSON(w, http.StatusCreated, pub)
}

func (a *App) handleAdminCreateAd(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	if !tenant.Effective.DirectAds {
		writeErr(w, http.StatusForbidden, "direct ad banners feature is disabled")
		return
	}
	var ad models.AdBanner
	if err := json.NewDecoder(r.Body).Decode(&ad); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid payload")
		return
	}
	cleanImg, err := security.SanitizePublicWebURL(ad.ImageURL, true)
	if err != nil || cleanImg == "" {
		writeErr(w, http.StatusBadRequest, "invalid ad image_url: must be http(s):// or /media/ path")
		return
	}
	cleanTarget, err := security.SanitizePublicWebURL(ad.TargetURL, false)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid ad target_url: "+err.Error())
		return
	}
	ad.ImageURL = cleanImg
	ad.TargetURL = cleanTarget
	ad.TenantID = tenant.ID
	ad.IsActive = true
	if err := a.store.CreateAd(r.Context(), &ad); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ad)
}

func (a *App) handleAdminDeleteAd(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	id := chi.URLParam(r, "id")
	_ = a.store.DeleteAd(r.Context(), tenant.ID, id)
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (a *App) handleAdminCreateInvoice(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	if !tenant.Effective.EBilling {
		writeErr(w, http.StatusForbidden, "eBilling module is disabled for this client")
		return
	}
	var inv models.Invoice
	if err := json.NewDecoder(r.Body).Decode(&inv); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid payload")
		return
	}
	inv.TenantID = tenant.ID
	if inv.InvoiceNumber == "" {
		inv.InvoiceNumber = fmt.Sprintf("INV-%d", time.Now().Unix()%100000)
	}
	if inv.IssueDate == "" {
		inv.IssueDate = time.Now().Format("2006-01-02")
	}
	if inv.Currency == "" {
		inv.Currency = "INR"
	}
	if inv.Status == "" {
		inv.Status = "issued"
	}
	if err := a.store.CreateInvoice(r.Context(), &inv); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, inv)
}

func (a *App) handleAdminCreateStaff(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	var req struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		FullName string `json:"full_name"`
		Role     string `json:"role"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid payload")
		return
	}
	if req.Role != "tenant_admin" {
		req.Role = "editor"
	}
	hash, err := security.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "hash error")
		return
	}
	u := models.User{
		TenantID:     tenant.ID,
		Username:     req.Username,
		Email:        req.Email,
		FullName:     req.FullName,
		Role:         req.Role,
		PasswordHash: hash,
	}
	if err := a.store.CreateUser(r.Context(), &u); err != nil {
		writeErr(w, http.StatusConflict, "username already exists")
		return
	}
	writeJSON(w, http.StatusCreated, u)
}
