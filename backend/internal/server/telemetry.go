package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"eepaper/internal/models"
	"eepaper/internal/security"
)

// ClassifyUserAgentDevice categorizes a User-Agent into bot, tablet, mobile, or desktop.
func ClassifyUserAgentDevice(ua string) string {
	l := strings.ToLower(ua)
	if strings.Contains(l, "bot") || strings.Contains(l, "spider") || strings.Contains(l, "crawler") ||
		strings.Contains(l, "facebookexternalhit") || strings.Contains(l, "whatsapp") || strings.Contains(l, "telegrambot") {
		return "bot"
	}
	if strings.Contains(l, "ipad") || strings.Contains(l, "tablet") {
		return "tablet"
	}
	if strings.Contains(l, "mobi") || strings.Contains(l, "android") || strings.Contains(l, "iphone") {
		return "mobile"
	}
	return "desktop"
}

// ClassifyTrafficSource identifies how a reader arrived at the newspaper (WhatsApp, Search, Social, Referral, or Direct).
func ClassifyTrafficSource(referer, utmSource, currentHost string) string {
	u := strings.ToLower(strings.TrimSpace(utmSource))
	if strings.Contains(u, "whatsapp") || u == "wa" || u == "qr" {
		return "whatsapp"
	}
	if strings.Contains(u, "google") || strings.Contains(u, "bing") || strings.Contains(u, "search") {
		return "search"
	}
	if strings.Contains(u, "facebook") || strings.Contains(u, "twitter") || strings.Contains(u, "telegram") || strings.Contains(u, "social") {
		return "social"
	}

	ref := strings.ToLower(strings.TrimSpace(referer))
	if ref == "" {
		return "direct"
	}
	if currentHost != "" && strings.Contains(ref, strings.ToLower(currentHost)) {
		return "direct"
	}
	if strings.Contains(ref, "whatsapp") || strings.Contains(ref, "wa.me") {
		return "whatsapp"
	}
	if strings.Contains(ref, "google.") || strings.Contains(ref, "bing.") || strings.Contains(ref, "duckduckgo.") || strings.Contains(ref, "yahoo.") {
		return "search"
	}
	if strings.Contains(ref, "facebook.") || strings.Contains(ref, "t.co") || strings.Contains(ref, "x.com") ||
		strings.Contains(ref, "twitter.") || strings.Contains(ref, "t.me") || strings.Contains(ref, "instagram.") {
		return "social"
	}
	return "referral"
}

// computeAnonymousVisitorHash creates a daily-rotating privacy-safe 16-hex visitor ID (zero IP/PII stored on disk).
func (a *App) computeAnonymousVisitorHash(r *http.Request, tenantID, dayDate string) string {
	ip := security.ClientIP(r, a.cfg.TrustProxyHeaders)
	ua := strings.TrimSpace(r.Header.Get("User-Agent"))
	sum := sha256.Sum256([]byte("eepaper-anon-v1|" + dayDate + "|" + tenantID + "|" + ip + "|" + ua + "|" + a.cfg.JWTSecret[:min(12, len(a.cfg.JWTSecret))]))
	return hex.EncodeToString(sum[:8])
}

func (a *App) recordServerActivity(
	r *http.Request,
	tenant models.Tenant,
	eventType, editionID, sectionID string,
	pageNo int,
	metaLabel string,
	durationSec int,
) {
	if tenant.ID == "" {
		return
	}
	dev := ClassifyUserAgentDevice(r.Header.Get("User-Agent"))
	if dev == "bot" {
		return // Keep automated search/social crawlers out of human readership counts
	}
	nowLocal := time.Now().In(tenant.LoadPublishLocation())
	dayDate := nowLocal.Format("2006-01-02")
	src := ClassifyTrafficSource(r.Header.Get("Referer"), r.URL.Query().Get("utm_source"), a.effectiveRequestHost(r))

	a.store.RecordActivity(models.ActivityEvent{
		TenantID:      tenant.ID,
		DayDate:       dayDate,
		EventType:     eventType,
		EditionID:     editionID,
		SectionID:     sectionID,
		PageNumber:    pageNo,
		MetaLabel:     metaLabel,
		DeviceType:    dev,
		TrafficSource: src,
		VisitorHash:   a.computeAnonymousVisitorHash(r, tenant.ID, dayDate),
		DurationSec:   durationSec,
		CreatedAt:     time.Now().UTC(),
	})
}

var allowedClientTelemetryEvents = map[string]bool{
	"visit":           true,
	"heartbeat":       true,
	"page_turn":       true,
	"story_open":      true,
	"story_read_time": true,
	"whatsapp_share":  true,
	"clip_download":   true,
	"pdf_download":    true,
	"read_aloud":      true,
}

// handlePublicTelemetry ingests lightweight reader interaction & engaged reading-time beacons (`navigator.sendBeacon` / `fetch`).
func (a *App) handlePublicTelemetry(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	if tenant.ID == "" || tenant.Status == "suspended" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var req struct {
		EventType   string `json:"event_type"`
		EditionID   string `json:"edition_id"`
		SectionID   string `json:"section_id"`
		PageNumber  int    `json:"page_number"`
		MetaLabel   string `json:"meta_label"`
		Referrer    string `json:"referrer"`
		UTMSource   string `json:"utm_source"`
		DurationSec int    `json:"duration_sec"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	evType := strings.TrimSpace(req.EventType)
	if !allowedClientTelemetryEvents[evType] {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if req.EventType == "story_open" && req.SectionID != "" {
		a.store.RecordSectionView(req.SectionID)
	}
	if req.EventType == "whatsapp_share" && req.SectionID != "" {
		a.store.RecordSectionShare(req.SectionID)
	}

	dev := ClassifyUserAgentDevice(r.Header.Get("User-Agent"))
	if dev != "bot" {
		nowLocal := time.Now().In(tenant.LoadPublishLocation())
		dayDate := nowLocal.Format("2006-01-02")
		visitorHash := a.computeAnonymousVisitorHash(r, tenant.ID, dayDate)
		if evType == "heartbeat" {
			a.store.TouchLiveVisitor(tenant.ID, visitorHash)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		ref := req.Referrer
		if ref == "" {
			ref = r.Header.Get("Referer")
		}
		src := ClassifyTrafficSource(ref, req.UTMSource, a.effectiveRequestHost(r))
		a.store.RecordActivity(models.ActivityEvent{
			TenantID:      tenant.ID,
			DayDate:       dayDate,
			EventType:     evType,
			EditionID:     strings.TrimSpace(req.EditionID),
			SectionID:     strings.TrimSpace(req.SectionID),
			PageNumber:    req.PageNumber,
			MetaLabel:     strings.TrimSpace(req.MetaLabel),
			DeviceType:    dev,
			TrafficSource: src,
			VisitorHash:   visitorHash,
			DurationSec:   req.DurationSec,
			CreatedAt:     time.Now().UTC(),
		})
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleAdminTrafficAnalytics flushes pending in-memory events and returns complete traffic & user activity metrics.
func (a *App) handleAdminTrafficAnalytics(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	a.store.FlushCounters()
	nowLocal := time.Now().In(tenant.LoadPublishLocation())
	overview, err := a.store.GetTenantTrafficOverview(r.Context(), tenant.ID, nowLocal)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, overview)
}
