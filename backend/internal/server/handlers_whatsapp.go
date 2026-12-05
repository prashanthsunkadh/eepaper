package server

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"eepaper/internal/models"
	"eepaper/internal/whatsapp"

	"github.com/go-chi/chi/v5"
)

// handleWhatsAppVerifyChallenge handles Official Meta WhatsApp Cloud API GET webhook verification.
func (a *App) handleWhatsAppVerifyChallenge(w http.ResponseWriter, r *http.Request) {
	mode := r.URL.Query().Get("hub.mode")
	token := r.URL.Query().Get("hub.verify_token")
	challenge := r.URL.Query().Get("hub.challenge")

	if mode == "subscribe" && subtle.ConstantTimeCompare([]byte(token), []byte(a.cfg.WhatsAppVerifyToken)) == 1 {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(challenge))
		return
	}
	writeErr(w, http.StatusForbidden, "invalid hub.verify_token")
}

// handleWhatsAppCloudWebhook handles inbound Official Meta WhatsApp Cloud API POST notifications.
func (a *App) handleWhatsAppCloudWebhook(w http.ResponseWriter, r *http.Request) {
	if a.cfg.IsProd() && strings.TrimSpace(a.cfg.WhatsAppAppSecret) == "" {
		writeErr(w, http.StatusServiceUnavailable, "Meta WhatsApp webhook disabled: WHATSAPP_APP_SECRET is required in production")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	if !whatsapp.VerifyMetaSignature(raw, r.Header.Get("X-Hub-Signature-256"), a.cfg.WhatsAppAppSecret) {
		writeErr(w, http.StatusUnauthorized, "invalid X-Hub-Signature-256")
		return
	}
	queued, err := a.wa.EnqueueMetaCloudWebhook(r.Context(), raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid webhook payload: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "accepted",
		"queued": queued,
	})
}

// handleWhatsAppBridgeIngest provides a provider-agnostic signed webhook (`POST /api/v1/webhooks/whatsapp/ingest`)
// compatible with Waha, Evolution API, Twilio, n8n, or curl automation scripts.
func (a *App) handleWhatsAppBridgeIngest(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimSpace(r.Header.Get("X-Webhook-Token"))
	if tok == "" {
		tok = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	if a.cfg.WhatsAppWebhookToken == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(a.cfg.WhatsAppWebhookToken)) != 1 {
		writeErr(w, http.StatusUnauthorized, "invalid X-Webhook-Token")
		return
	}
	a.executeMultipartOrJSONIngest(w, r)
}

// handleAdminSimulateWhatsAppUpload lets an authenticated Publisher Admin test the full server-side
// WhatsApp PDF ingestion pipeline (whitelist check + date parsing + headless rendering + auto-sectioning)
// directly from the `/admin` Studio UI.
func (a *App) handleAdminSimulateWhatsAppUpload(w http.ResponseWriter, r *http.Request) {
	a.executeMultipartOrJSONIngest(w, r)
}

func (a *App) executeMultipartOrJSONIngest(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 70<<20)
	ct := strings.ToLower(r.Header.Get("Content-Type"))

	var job whatsapp.IngestJob
	if strings.Contains(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid multipart upload: "+err.Error())
			return
		}
		defer func() {
			if r.MultipartForm != nil {
				_ = r.MultipartForm.RemoveAll()
			}
		}()

		f, hdr, err := r.FormFile("file")
		if err != nil {
			writeErr(w, http.StatusBadRequest, "missing 'file' PDF attachment")
			return
		}
		defer f.Close()

		tmpDir := filepath.Join(a.cfg.DataDir, "tmp")
		_ = os.MkdirAll(tmpDir, 0o755)
		tmpFile, err := os.CreateTemp(tmpDir, "wa_upload_*.pdf")
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "temp file error")
			return
		}
		if _, err := io.Copy(tmpFile, io.LimitReader(f, 64<<20)); err != nil {
			_ = tmpFile.Close()
			_ = os.Remove(tmpFile.Name())
			writeErr(w, http.StatusBadRequest, "failed reading PDF upload")
			return
		}
		_ = tmpFile.Close()

		fname := strings.TrimSpace(r.FormValue("filename"))
		if fname == "" {
			fname = hdr.Filename
		}
		job = whatsapp.IngestJob{
			ProviderMsgID: strings.TrimSpace(r.FormValue("message_id")),
			SenderPhone:   strings.TrimSpace(r.FormValue("sender_phone")),
			Caption:       strings.TrimSpace(r.FormValue("caption")),
			Filename:      fname,
			PDFPath:       tmpFile.Name(),
			CleanupTemp:   true,
		}
	} else {
		var req struct {
			MessageID   string `json:"message_id"`
			SenderPhone string `json:"sender_phone"`
			Caption     string `json:"caption"`
			Filename    string `json:"filename"`
			PDFURL      string `json:"pdf_url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.PDFURL) == "" {
			writeErr(w, http.StatusBadRequest, "provide multipart 'file' or JSON 'pdf_url'")
			return
		}
		tmpPath, err := a.wa.DownloadPDFURLToTemp(r.Context(), req.PDFURL, "")
		if err != nil {
			writeErr(w, http.StatusBadGateway, "failed downloading pdf_url: "+err.Error())
			return
		}
		fname := strings.TrimSpace(req.Filename)
		if fname == "" {
			fname = filepath.Base(req.PDFURL)
		}
		job = whatsapp.IngestJob{
			ProviderMsgID: strings.TrimSpace(req.MessageID),
			SenderPhone:   strings.TrimSpace(req.SenderPhone),
			Caption:       strings.TrimSpace(req.Caption),
			Filename:      fname,
			PDFPath:       tmpPath,
			CleanupTemp:   true,
		}
	}

	res, err := a.wa.ProcessIngestJob(r.Context(), job)
	if err != nil {
		switch {
		case errors.Is(err, whatsapp.ErrUnauthorizedSender):
			writeErr(w, http.StatusForbidden, err.Error())
		case errors.Is(err, whatsapp.ErrFeatureDisabled):
			writeErr(w, http.StatusForbidden, err.Error())
		case errors.Is(err, whatsapp.ErrDuplicateMessage):
			writeJSON(w, http.StatusOK, map[string]string{"status": "duplicate_ignored"})
		default:
			writeErr(w, http.StatusUnprocessableEntity, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (a *App) handleAdminListWhatsAppSenders(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	list, err := a.store.ListWhatsAppSenders(r.Context(), tenant.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"senders": list})
}

func (a *App) handleAdminCreateWhatsAppSender(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	var req struct {
		PhoneE164       string `json:"phone_e164"`
		Label           string `json:"label"`
		PublicationID   string `json:"publication_id"`
		DefaultStatus   string `json:"default_status"`
		ReplaceSameDate *bool  `json:"replace_same_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid payload")
		return
	}
	rep := true
	if req.ReplaceSameDate != nil {
		rep = *req.ReplaceSameDate
	}
	if req.PublicationID == "" {
		if pubs, _ := a.store.ListPublications(r.Context(), tenant.ID); len(pubs) > 0 {
			req.PublicationID = pubs[0].ID
		}
	}
	ws := models.WhatsAppSender{
		TenantID:        tenant.ID,
		PhoneE164:       req.PhoneE164,
		Label:           req.Label,
		PublicationID:   req.PublicationID,
		DefaultStatus:   req.DefaultStatus,
		ReplaceSameDate: rep,
		IsActive:        true,
	}
	if err := a.store.CreateWhatsAppSender(r.Context(), &ws); err != nil {
		writeErr(w, http.StatusConflict, "could not authorize phone (may already exist): "+err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ws)
}

func (a *App) handleAdminDeleteWhatsAppSender(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	id := chi.URLParam(r, "id")
	if err := a.store.DeleteWhatsAppSender(r.Context(), tenant.ID, id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (a *App) handleAdminListWhatsAppLogs(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	logs, err := a.store.ListWhatsAppIngestLogs(r.Context(), tenant.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}
