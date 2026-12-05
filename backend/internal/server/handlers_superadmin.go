package server

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (a *App) loadDefaultLocation() *time.Location {
	tz := strings.TrimSpace(a.cfg.DefaultTimezone)
	if tz == "" {
		tz = "Asia/Kolkata"
	}
	if loc, err := time.LoadLocation(tz); err == nil {
		return loc
	}
	return time.FixedZone("IST", 5*3600+30*60)
}

// handleSuperAdminTraffic returns full traffic KPIs, 14-day trend, device/channel attribution,
// top stories, and recent reader activity either platform-wide or scoped to ?tenant_id=<id>.
func (a *App) handleSuperAdminTraffic(w http.ResponseWriter, r *http.Request) {
	a.store.FlushCounters()
	tenantID := strings.TrimSpace(r.URL.Query().Get("tenant_id"))
	if tenantID == "" {
		overview, err := a.store.GetPlatformTrafficOverview(r.Context(), time.Now().In(a.loadDefaultLocation()))
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, overview)
		return
	}
	t, err := a.store.GetTenantByID(r.Context(), tenantID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "tenant not found")
		return
	}
	overview, err := a.store.GetTenantTrafficOverview(r.Context(), t.ID, time.Now().In(t.LoadPublishLocation()))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, overview)
}

// handleSuperAdminExport exports registered users, traffic metrics, activity events, or the full
// platform dataset as downloadable CSV or JSON for local offline analysis.
func (a *App) handleSuperAdminExport(w http.ResponseWriter, r *http.Request) {
	a.store.FlushCounters()
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format != "csv" {
		format = "json"
	}
	dataset := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("dataset")))
	if dataset == "" {
		if format == "csv" {
			dataset = "users"
		} else {
			dataset = "all"
		}
	}
	tenantID := strings.TrimSpace(r.URL.Query().Get("tenant_id"))
	today := time.Now().In(a.loadDefaultLocation()).Format("2006-01-02")

	if format == "csv" {
		filename := fmt.Sprintf("kolara-patrike-%s-%s.csv", dataset, today)
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte("\xEF\xBB\xBF")) // UTF-8 BOM for clean Excel Unicode/Kannada display

		cw := csv.NewWriter(w)
		switch dataset {
		case "users":
			users, err := a.store.ListAllRegisteredUsers(r.Context(), tenantID)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			_ = cw.Write([]string{"id", "tenant_name", "tenant_slug", "username", "full_name", "email", "role", "created_at"})
			for _, u := range users {
				_ = cw.Write([]string{
					u.ID,
					csvSafe(u.TenantName),
					csvSafe(u.TenantSlug),
					csvSafe(u.Username),
					csvSafe(u.FullName),
					csvSafe(u.Email),
					u.Role,
					u.CreatedAt.Format(time.RFC3339),
				})
			}
		case "traffic_daily":
			rows, err := a.store.ListDailyTrafficForExport(r.Context(), tenantID)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			_ = cw.Write([]string{
				"day_date", "tenant_name", "tenant_slug",
				"unique_visitors", "page_views", "story_reads", "whatsapp_shares", "pdf_downloads",
				"search_queries", "ad_clicks", "mobile_views", "desktop_views", "tablet_views",
				"source_direct", "source_whatsapp", "source_search", "source_social", "source_referral",
				"total_read_seconds",
			})
			for _, d := range rows {
				_ = cw.Write([]string{
					d.DayDate, csvSafe(d.TenantName), csvSafe(d.TenantSlug),
					strconv.FormatInt(d.UniqueVisitors, 10), strconv.FormatInt(d.PageViews, 10),
					strconv.FormatInt(d.StoryReads, 10), strconv.FormatInt(d.WhatsAppShares, 10),
					strconv.FormatInt(d.PDFDownloads, 10), strconv.FormatInt(d.SearchQueries, 10),
					strconv.FormatInt(d.AdClicks, 10), strconv.FormatInt(d.MobileViews, 10),
					strconv.FormatInt(d.DesktopViews, 10), strconv.FormatInt(d.TabletViews, 10),
					strconv.FormatInt(d.SourceDirect, 10), strconv.FormatInt(d.SourceWhatsApp, 10),
					strconv.FormatInt(d.SourceSearch, 10), strconv.FormatInt(d.SourceSocial, 10),
					strconv.FormatInt(d.SourceReferral, 10), strconv.FormatInt(d.TotalReadSeconds, 10),
				})
			}
		case "activity_events":
			events, err := a.store.ListActivityEventsForExport(r.Context(), tenantID, 2000)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			_ = cw.Write([]string{
				"created_at", "tenant_name", "tenant_slug", "event_type", "edition_id", "section_id",
				"page_number", "meta_label", "device_type", "traffic_source", "visitor_hash", "duration_sec",
			})
			for _, ev := range events {
				_ = cw.Write([]string{
					ev.CreatedAt.Format(time.RFC3339),
					csvSafe(ev.TenantName),
					csvSafe(ev.TenantSlug),
					ev.EventType,
					ev.EditionID,
					ev.SectionID,
					strconv.Itoa(ev.PageNumber),
					csvSafe(ev.MetaLabel),
					ev.DeviceType,
					ev.TrafficSource,
					ev.VisitorHash,
					strconv.Itoa(ev.DurationSec),
				})
			}
		default:
			writeErr(w, http.StatusBadRequest, "csv export dataset must be users, traffic_daily, or activity_events")
			return
		}
		cw.Flush()
		return
	}

	// JSON Export (supports dataset=all | users | traffic_daily | activity_events | tenants)
	filename := fmt.Sprintf("kolara-patrike-%s-%s.json", dataset, today)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")

	payload := map[string]any{
		"exported_at": time.Now().UTC().Format(time.RFC3339),
		"dataset":     dataset,
		"tenant_id":   tenantID,
	}
	switch dataset {
	case "users":
		users, _ := a.store.ListAllRegisteredUsers(r.Context(), tenantID)
		payload["users"] = users
	case "traffic_daily":
		daily, _ := a.store.ListDailyTrafficForExport(r.Context(), tenantID)
		payload["daily_traffic"] = daily
	case "activity_events":
		events, _ := a.store.ListActivityEventsForExport(r.Context(), tenantID, 2000)
		payload["activity_events"] = events
	case "tenants":
		tenants, _ := a.store.ListTenants(r.Context())
		payload["tenants"] = tenants
	default:
		stats, _ := a.store.GetPlatformStats(r.Context())
		tenants, _ := a.store.ListTenants(r.Context())
		users, _ := a.store.ListAllRegisteredUsers(r.Context(), tenantID)
		daily, _ := a.store.ListDailyTrafficForExport(r.Context(), tenantID)
		events, _ := a.store.ListActivityEventsForExport(r.Context(), tenantID, 2000)
		nowLocal := time.Now().In(a.loadDefaultLocation())
		var overview any
		if tenantID == "" {
			overview, _ = a.store.GetPlatformTrafficOverview(r.Context(), nowLocal)
		} else {
			overview, _ = a.store.GetTenantTrafficOverview(r.Context(), tenantID, nowLocal)
		}
		payload["stats"] = stats
		payload["tenants"] = tenants
		payload["users"] = users
		payload["traffic_overview"] = overview
		payload["daily_traffic"] = daily
		payload["activity_events"] = events
	}
	w.WriteHeader(http.StatusOK)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(payload)
}

// csvSafe neutralizes spreadsheet formula injection on user-supplied text fields.
func csvSafe(s string) string {
	if s == "" {
		return ""
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

