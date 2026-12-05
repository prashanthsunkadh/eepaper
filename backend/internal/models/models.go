package models

import (
	"fmt"
	"strings"
	"time"
)

// ClientFeatures defines per-client customizable capabilities.
// Effective features = SuperAdmin Ceiling (AllowedFeatures) AND Client Preference (EnabledFeatures).
type ClientFeatures struct {
	EPaperReplica        bool   `json:"epaper_replica"`
	MagazineFlipbook     bool   `json:"magazine_flipbook"`
	SmartTextView        bool   `json:"smart_text_view"`
	ArchiveSearch        bool   `json:"archive_search"`
	MultiPublications    bool   `json:"multi_publications"`
	WhatsAppShare        bool   `json:"whatsapp_share"`
	ClipQRCode           bool   `json:"clip_qr_code"`
	PagePDFDownload      bool   `json:"page_pdf_download"`
	AntiPiracyWatermark  bool   `json:"anti_piracy_watermark"`
	AutoSectioning        bool   `json:"auto_sectioning"`
	LegacyIndicConverter  bool   `json:"legacy_indic_converter"`
	WhatsAppAutoPublish   bool   `json:"whatsapp_auto_publish"`
	DirectAds             bool   `json:"direct_ads"`
	GoogleAdSense        bool   `json:"google_adsense"`
	AdSenseClientID      string `json:"adsense_client_id,omitempty"`
	EBilling             bool   `json:"ebilling"`
	KeepRawPDF           bool   `json:"keep_raw_pdf"`
	RetentionDays        int    `json:"retention_days"` // 0 = keep forever
	PublicVisitorCounter bool   `json:"public_visitor_counter"`

	// Phase-2 Deferred Capabilities (Pre-wired for zero-migration future activation)
	ReadAloudEnabled      bool   `json:"read_aloud_enabled"`
	CommentsEnabled       bool   `json:"comments_enabled"`
	CommentModerationMode string `json:"comment_moderation_mode"` // "pre_approve" | "auto_publish"
	ReaderPaywallEnabled  bool   `json:"reader_paywall_enabled"`
}

// DefaultCeilingFeatures returns the default Super-Admin ceiling for a standard client.
func DefaultCeilingFeatures() ClientFeatures {
	return ClientFeatures{
		EPaperReplica:         true,
		MagazineFlipbook:      true,
		SmartTextView:         true,
		ArchiveSearch:         true,
		MultiPublications:     true,
		WhatsAppShare:         true,
		ClipQRCode:            true,
		PagePDFDownload:       true,
		AntiPiracyWatermark:   true,
		AutoSectioning:        true,
		LegacyIndicConverter:  true,
		WhatsAppAutoPublish:   true,
		DirectAds:             true,
		GoogleAdSense:         true,
		EBilling:              true,
		KeepRawPDF:            false,
		RetentionDays:         0,
		PublicVisitorCounter:  true,
		ReadAloudEnabled:      false, // Deferred to Phase 2
		CommentsEnabled:       false, // Deferred to later stage (toggleable)
		CommentModerationMode: "pre_approve",
		ReaderPaywallEnabled:  false,
	}
}

// ResolveEffective computes the active feature flags for a tenant by intersecting
// the Super-Admin ceiling with the Tenant Admin's chosen settings.
func ResolveEffective(ceiling, chosen ClientFeatures) ClientFeatures {
	mode := chosen.CommentModerationMode
	if mode != "auto_publish" {
		mode = "pre_approve"
	}
	retention := chosen.RetentionDays
	if ceiling.RetentionDays > 0 && (retention == 0 || retention > ceiling.RetentionDays) {
		retention = ceiling.RetentionDays
	}
	return ClientFeatures{
		EPaperReplica:         ceiling.EPaperReplica && chosen.EPaperReplica,
		MagazineFlipbook:      ceiling.MagazineFlipbook && chosen.MagazineFlipbook,
		SmartTextView:         ceiling.SmartTextView && chosen.SmartTextView,
		ArchiveSearch:         ceiling.ArchiveSearch && chosen.ArchiveSearch,
		MultiPublications:     ceiling.MultiPublications && chosen.MultiPublications,
		WhatsAppShare:         ceiling.WhatsAppShare && chosen.WhatsAppShare,
		ClipQRCode:            ceiling.ClipQRCode && chosen.ClipQRCode,
		PagePDFDownload:       ceiling.PagePDFDownload && chosen.PagePDFDownload,
		AntiPiracyWatermark:   ceiling.AntiPiracyWatermark && chosen.AntiPiracyWatermark,
		AutoSectioning:        ceiling.AutoSectioning && chosen.AutoSectioning,
		LegacyIndicConverter:  ceiling.LegacyIndicConverter && chosen.LegacyIndicConverter,
		WhatsAppAutoPublish:   ceiling.WhatsAppAutoPublish && chosen.WhatsAppAutoPublish,
		DirectAds:             ceiling.DirectAds && chosen.DirectAds,
		GoogleAdSense:         ceiling.GoogleAdSense && chosen.GoogleAdSense,
		AdSenseClientID:       chosen.AdSenseClientID,
		EBilling:              ceiling.EBilling && chosen.EBilling,
		KeepRawPDF:            ceiling.KeepRawPDF && chosen.KeepRawPDF,
		RetentionDays:         retention,
		PublicVisitorCounter:  ceiling.PublicVisitorCounter && chosen.PublicVisitorCounter,
		ReadAloudEnabled:      ceiling.ReadAloudEnabled && chosen.ReadAloudEnabled,
		CommentsEnabled:       ceiling.CommentsEnabled && chosen.CommentsEnabled,
		CommentModerationMode: mode,
		ReaderPaywallEnabled:  ceiling.ReaderPaywallEnabled && chosen.ReaderPaywallEnabled,
	}
}

type Tenant struct {
	ID                string         `json:"id"`
	Slug              string         `json:"slug"`
	Name              string         `json:"name"`
	Domain            string         `json:"domain"`
	Tagline           string         `json:"tagline"`
	LogoURL           string         `json:"logo_url"`
	PrimaryColor      string         `json:"primary_color"`
	MastheadBg        string         `json:"masthead_bg"`
	FooterText         string         `json:"footer_text"`
	WhatsAppChannelURL string         `json:"whatsapp_channel_url"`
	DefaultLang        string         `json:"default_lang"`
	Status            string         `json:"status"`              // "active" | "suspended"
	PlanName          string         `json:"plan_name"`
	PublishCutoffTime string         `json:"publish_cutoff_time"` // "" = immediate, or "HH:MM" (e.g. "00:00", "05:00")
	PublishTimezone   string         `json:"publish_timezone"`    // IANA timezone, e.g. "Asia/Kolkata"
	CeilingFeatures   ClientFeatures `json:"ceiling_features"`
	ChosenFeatures    ClientFeatures `json:"chosen_features"`
	Effective         ClientFeatures `json:"features"`
	CreatedAt         time.Time      `json:"created_at"`
}

// NormalizeCutoffHHMM validates and normalizes a 24-hour "HH:MM" release cut-off string.
// Returns "" when immediate publishing (no daily cut-off gate) is desired.
func NormalizeCutoffHHMM(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "immediate") || strings.EqualFold(s, "none") {
		return ""
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 {
		return ""
	}
	var hh, mm int
	if _, err := fmt.Sscanf(parts[0], "%d", &hh); err != nil || hh < 0 || hh > 23 {
		return ""
	}
	if _, err := fmt.Sscanf(parts[1], "%d", &mm); err != nil || mm < 0 || mm > 59 {
		return ""
	}
	return fmt.Sprintf("%02d:%02d", hh, mm)
}

// LoadPublishLocation resolves the client's configured IANA timezone, falling back to Asia/Kolkata (+05:30).
func (t Tenant) LoadPublishLocation() *time.Location {
	tz := strings.TrimSpace(t.PublishTimezone)
	if tz == "" {
		tz = "Asia/Kolkata"
	}
	if loc, err := time.LoadLocation(tz); err == nil {
		return loc
	}
	if strings.EqualFold(tz, "UTC") {
		return time.UTC
	}
	return time.FixedZone("IST", 5*3600+30*60)
}

// MaxVisibleEditionDate returns the maximum YYYY-MM-DD edition_date currently visible to public readers.
//   - If PublishCutoffTime is "" (Immediate Mode), returns "9999-12-31".
//   - If PublishCutoffTime is "HH:MM" (e.g. "00:00" midnight or "05:00" morning):
//     * Before HH:MM local time today -> returns yesterday's YYYY-MM-DD (today's edition waits until HH:MM).
//     * At or after HH:MM local time today -> returns today's YYYY-MM-DD (future dates wait until their date's HH:MM).
func (t Tenant) MaxVisibleEditionDate(now time.Time) string {
	cutoff := NormalizeCutoffHHMM(t.PublishCutoffTime)
	if cutoff == "" {
		return "9999-12-31"
	}
	localNow := now.In(t.LoadPublishLocation())
	if localNow.Format("15:04") < cutoff {
		return localNow.AddDate(0, 0, -1).Format("2006-01-02")
	}
	return localNow.Format("2006-01-02")
}

// IsEditionPubliclyLive returns true when an edition is published AND has passed the client's release cut-off (or has BypassCutoff).
func (t Tenant) IsEditionPubliclyLive(ed Edition, now time.Time) bool {
	if ed.Status != "published" {
		return false
	}
	if ed.BypassCutoff {
		return true
	}
	return ed.EditionDate <= t.MaxVisibleEditionDate(now)
}

// AnnotateEditionSchedule populates IsScheduled and ScheduledReleaseAt for Studio UI display.
func (t Tenant) AnnotateEditionSchedule(ed *Edition, now time.Time) {
	cutoff := NormalizeCutoffHHMM(t.PublishCutoffTime)
	if ed.Status == "published" && !ed.BypassCutoff && cutoff != "" && ed.EditionDate > t.MaxVisibleEditionDate(now) {
		ed.IsScheduled = true
		tz := strings.TrimSpace(t.PublishTimezone)
		if tz == "" {
			tz = "Asia/Kolkata"
		}
		ed.ScheduledReleaseAt = fmt.Sprintf("%s %s (%s)", ed.EditionDate, cutoff, tz)
	} else {
		ed.IsScheduled = false
		ed.ScheduledReleaseAt = ""
	}
}

type User struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenant_id,omitempty"` // empty for superadmin
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	FullName     string    `json:"full_name"`
	Role         string    `json:"role"` // "superadmin" | "tenant_admin" | "editor" | "reader"
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

type Publication struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	PubType     string    `json:"pub_type"` // "newspaper" | "magazine"
	Language    string    `json:"language"`
	Description string    `json:"description"`
	IsDefault   bool      `json:"is_default"`
	CreatedAt   time.Time `json:"created_at"`
}

type Edition struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"tenant_id"`
	PublicationID   string    `json:"publication_id"`
	PublicationName string    `json:"publication_name,omitempty"`
	PublicationType string    `json:"publication_type,omitempty"`
	Slug            string    `json:"slug"`
	Title           string    `json:"title"`
	EditionDate        string    `json:"edition_date"` // YYYY-MM-DD
	Status             string    `json:"status"`       // "draft" | "published"
	IsImportant        bool      `json:"is_important"` // Exempts from retention cleanup
	BypassCutoff       bool      `json:"bypass_cutoff"`
	IsScheduled        bool      `json:"is_scheduled,omitempty"`
	ScheduledReleaseAt string    `json:"scheduled_release_at,omitempty"`
	PageCount          int       `json:"page_count"`
	CoverURL        string    `json:"cover_url"`
	PDFURL          string    `json:"pdf_url,omitempty"`
	Views           int64     `json:"views"`
	CreatedAt       time.Time `json:"created_at"`
}

type Page struct {
	ID           string `json:"id"`
	TenantID     string `json:"tenant_id"`
	EditionID    string `json:"edition_id"`
	PageNumber   int    `json:"page_number"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	ImageURL     string `json:"image_url"`
	ThumbURL     string `json:"thumb_url"`
	SectionCount int    `json:"section_count,omitempty"`
}

// SectionBox represents one normalized rectangle (0.0..1.0) belonging to a Section.
// A multi-column newspaper story can have multiple boxes (e.g. wide headline + 3 columns + photo).
type SectionBox struct {
	ID           string  `json:"id"`
	SectionID    string  `json:"section_id"`
	PageID       string  `json:"page_id"`
	PageNumber   int     `json:"page_number"`
	X            float64 `json:"x"`
	Y            float64 `json:"y"`
	Width        float64 `json:"width"`
	Height       float64 `json:"height"`
	BoxRole      string  `json:"box_role"` // "headline" | "column" | "photo" | "article"
	ReadingOrder int     `json:"reading_order"`
}

type Section struct {
	ID            string       `json:"id"`
	TenantID      string       `json:"tenant_id"`
	EditionID     string       `json:"edition_id"`
	EditionSlug   string       `json:"edition_slug,omitempty"`
	EditionTitle  string       `json:"edition_title,omitempty"`
	EditionDate   string       `json:"edition_date,omitempty"`
	PrimaryPageID string       `json:"primary_page_id"`
	PageNumber    int          `json:"page_number"`
	Slug          string       `json:"slug"`
	Headline      string       `json:"headline"`
	Subheadline   string       `json:"subheadline,omitempty"`
	Category      string       `json:"category"`
	BodyUnicode   string       `json:"body_unicode"`
	Summary       string       `json:"summary"`
	Views         int64        `json:"views"`
	Shares        int64        `json:"shares"`
	Boxes         []SectionBox `json:"boxes"`
	CreatedAt     time.Time    `json:"created_at"`
}

// GlyphItem represents a text span extracted by PDF.js (or server fallback) with normalized page coordinates.
type GlyphItem struct {
	Text     string  `json:"text"`
	X        float64 `json:"x"`         // normalized 0..1 from left
	Y        float64 `json:"y"`         // normalized 0..1 from top
	Width    float64 `json:"width"`     // normalized 0..1
	Height   float64 `json:"height"`    // normalized 0..1
	FontSize float64 `json:"font_size"` // relative or pt height
}

// NormalizedRect represents a normalized 0..1 bounding rectangle on a page.
type NormalizedRect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// PageLayoutHints carries PDF vector & raster layout primitives extracted from the PDF operator stream
// (embedded photos, bordered story/notice boxes, horizontal story dividers, and vertical column rules).
type PageLayoutHints struct {
	Photos []NormalizedRect `json:"photos,omitempty"`
	Boxes  []NormalizedRect `json:"boxes,omitempty"`
	HRules []NormalizedRect `json:"h_rules,omitempty"`
	VRules []NormalizedRect `json:"v_rules,omitempty"`
}

// WhatsAppSender represents an admin-authorized phone number allowed to publish editions via WhatsApp.
type WhatsAppSender struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"tenant_id"`
	PhoneE164       string    `json:"phone_e164"`
	Label           string    `json:"label"`
	PublicationID   string    `json:"publication_id"`
	PublicationName string    `json:"publication_name,omitempty"`
	DefaultStatus   string    `json:"default_status"` // "published" | "draft"
	ReplaceSameDate bool      `json:"replace_same_date"`
	IsActive        bool      `json:"is_active"`
	CreatedAt       time.Time `json:"created_at"`
}

// WhatsAppIngestLog records every inbound WhatsApp PDF publishing event for audit & idempotency.
type WhatsAppIngestLog struct {
	ID            string    `json:"id"`
	TenantID      string    `json:"tenant_id"`
	ProviderMsgID string    `json:"provider_msg_id"`
	SenderPhone   string    `json:"sender_phone"`
	Caption       string    `json:"caption"`
	Filename      string    `json:"filename"`
	EditionDate   string    `json:"edition_date"`
	EditionID     string    `json:"edition_id,omitempty"`
	EditionSlug   string    `json:"edition_slug,omitempty"`
	PagesCount    int       `json:"pages_count"`
	SectionsCount int       `json:"sections_count"`
	Status        string    `json:"status"` // "processing" | "published" | "draft" | "rejected" | "failed"
	ErrorMsg      string    `json:"error_msg,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

type AdBanner struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	Title       string    `json:"title"`
	Placement   string    `json:"placement"` // "top_banner" | "sidebar" | "article_footer"
	ImageURL    string    `json:"image_url"`
	TargetURL   string    `json:"target_url"`
	SponsorName string    `json:"sponsor_name"`
	IsActive    bool      `json:"is_active"`
	Impressions int64     `json:"impressions"`
	Clicks      int64     `json:"clicks"`
	CreatedAt   time.Time `json:"created_at"`
}

type InvoiceItem struct {
	Description string  `json:"description"`
	Quantity    float64 `json:"quantity"`
	UnitPrice   float64 `json:"unit_price"`
	Amount      float64 `json:"amount"`
}

type Invoice struct {
	ID            string        `json:"id"`
	TenantID      string        `json:"tenant_id"`
	InvoiceNumber string        `json:"invoice_number"`
	ClientName    string        `json:"client_name"`
	ClientAddress string        `json:"client_address"`
	ClientTaxID   string        `json:"client_tax_id"`
	IssueDate     string        `json:"issue_date"`
	DueDate       string        `json:"due_date"`
	Currency      string        `json:"currency"`
	TaxPercent    float64       `json:"tax_percent"`
	Subtotal      float64       `json:"subtotal"`
	TaxAmount     float64       `json:"tax_amount"`
	TotalAmount   float64       `json:"total_amount"`
	Notes         string        `json:"notes"`
	Status        string        `json:"status"` // "draft" | "issued" | "paid"
	Items         []InvoiceItem `json:"items"`
	CreatedAt     time.Time     `json:"created_at"`
}

type SectionComment struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenant_id"`
	SectionID  string    `json:"section_id"`
	UserID     string    `json:"user_id"`
	AuthorName string    `json:"author_name"`
	Content    string    `json:"content"`
	Status     string    `json:"status"` // "pending" | "approved" | "rejected"
	CreatedAt  time.Time `json:"created_at"`
}

type SearchResult struct {
	SectionID    string `json:"section_id"`
	SectionSlug  string `json:"section_slug"`
	EditionSlug  string `json:"edition_slug"`
	EditionTitle string `json:"edition_title"`
	EditionDate  string `json:"edition_date"`
	PageNumber   int    `json:"page_number"`
	Headline     string `json:"headline"`
	Category     string `json:"category"`
	Snippet      string `json:"snippet"`
}

// ActivityEvent represents an anonymized reader visit or interaction event (zero PII stored).
type ActivityEvent struct {
	ID            string    `json:"id"`
	TenantID      string    `json:"tenant_id"`
	DayDate       string    `json:"day_date,omitempty"`
	EventType     string    `json:"event_type"` // visit, page_turn, story_open, story_read_time, whatsapp_share, clip_download, pdf_download, archive_search, ad_click, comment_post, read_aloud
	EditionID     string    `json:"edition_id,omitempty"`
	SectionID     string    `json:"section_id,omitempty"`
	PageNumber    int       `json:"page_number,omitempty"`
	MetaLabel     string    `json:"meta_label,omitempty"`
	DeviceType    string    `json:"device_type"`    // mobile, desktop, tablet
	TrafficSource string    `json:"traffic_source"` // direct, whatsapp, search, social, referral
	VisitorHash   string    `json:"visitor_hash"`
	DurationSec   int       `json:"duration_sec,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// DailyTrafficRow aggregates per-day traffic & engagement KPIs per newspaper tenant.
type DailyTrafficRow struct {
	DayDate          string `json:"day_date"`
	UniqueVisitors   int64  `json:"unique_visitors"`
	PageViews        int64  `json:"page_views"`
	StoryReads       int64  `json:"story_reads"`
	WhatsAppShares   int64  `json:"whatsapp_shares"`
	PDFDownloads     int64  `json:"pdf_downloads"`
	SearchQueries    int64  `json:"search_queries"`
	AdClicks         int64  `json:"ad_clicks"`
	MobileViews      int64  `json:"mobile_views"`
	DesktopViews     int64  `json:"desktop_views"`
	TabletViews      int64  `json:"tablet_views"`
	SourceDirect     int64  `json:"source_direct"`
	SourceWhatsApp   int64  `json:"source_whatsapp"`
	SourceSearch     int64  `json:"source_search"`
	SourceSocial     int64  `json:"source_social"`
	SourceReferral   int64  `json:"source_referral"`
	TotalReadSeconds int64  `json:"total_read_seconds"`
}

// TopStoryStat ranks the most read & shared stories for a publication.
type TopStoryStat struct {
	SectionID   string `json:"section_id"`
	SectionSlug string `json:"section_slug"`
	EditionSlug string `json:"edition_slug"`
	EditionDate string `json:"edition_date"`
	PageNumber  int    `json:"page_number"`
	Headline    string `json:"headline"`
	Category    string `json:"category"`
	Views       int64  `json:"views"`
	Shares      int64  `json:"shares"`
}

// ReaderStats exposes lightweight aggregate live/all-time counts for the public Reader portal.
type ReaderStats struct {
	LiveVisitors  int64 `json:"live_visitors"`
	TotalVisitors int64 `json:"total_visitors"`
	TotalViews    int64 `json:"total_views"`
}

// TenantTrafficOverview bundles summary windows, 14-day series, top stories, and live user activity stream.
type TenantTrafficOverview struct {
	LiveVisitors int64             `json:"live_visitors"`
	Today        DailyTrafficRow   `json:"today"`
	Last7Days    DailyTrafficRow   `json:"last_7d"`
	Last30Days   DailyTrafficRow   `json:"last_30d"`
	AllTime      DailyTrafficRow   `json:"all_time"`
	DailySeries  []DailyTrafficRow `json:"daily_series"`
	TopStories   []TopStoryStat    `json:"top_stories"`
	RecentEvents []ActivityEvent   `json:"recent_events"`
}

// RegisteredUserRecord represents a registered account visible in the SuperAdmin console (never includes password hash).
type RegisteredUserRecord struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenant_id,omitempty"`
	TenantName string    `json:"tenant_name"`
	TenantSlug string    `json:"tenant_slug"`
	Username   string    `json:"username"`
	Email      string    `json:"email"`
	FullName   string    `json:"full_name"`
	Role       string    `json:"role"`
	CreatedAt  time.Time `json:"created_at"`
}

// DailyTrafficExportRow pairs a daily traffic aggregate with its tenant metadata for CSV/JSON export.
type DailyTrafficExportRow struct {
	TenantID   string `json:"tenant_id"`
	TenantName string `json:"tenant_name"`
	TenantSlug string `json:"tenant_slug"`
	DailyTrafficRow
}

// ActivityEventExportRow pairs an activity event with its tenant metadata for CSV/JSON export.
type ActivityEventExportRow struct {
	TenantName string `json:"tenant_name"`
	TenantSlug string `json:"tenant_slug"`
	ActivityEvent
}
