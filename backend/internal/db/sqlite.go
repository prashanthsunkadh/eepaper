package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"eepaper/internal/models"
	"eepaper/internal/pdf"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

// NewID generates a time-ordered UUIDv7 string (SQLite & PostgreSQL portable).
func NewID() string {
	if id, err := uuid.NewV7(); err == nil {
		return id.String()
	}
	return uuid.NewString()
}

// Store manages split SQLite WAL connection pools (1 Writer + 16 Readers), FTS5 search,
// and in-memory batched counters for viral traffic spikes.
type Store struct {
	writeDB *sql.DB
	readDB  *sql.DB
	hasFTS5 bool

	counterMu      sync.Mutex
	editionViews   map[string]int64
	sectionViews   map[string]int64
	sectionShares  map[string]int64
	adImpressions  map[string]int64
	adClicks       map[string]int64
	pendingEvents  []models.ActivityEvent
	liveVisitors   map[string]map[string]time.Time
	storageDirRef  string
	stopBackground chan struct{}
}

// Open initializes the SQLite WAL database, runs migrations, and starts background flushers.
func Open(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}

	dsn := filepath.ToSlash(dbPath) + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)&_pragma=temp_store(MEMORY)&_pragma=cache_size(-20000)"

	writeDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open write db: %w", err)
	}
	writeDB.SetMaxOpenConns(1) // Eliminates SQLITE_BUSY write contention
	writeDB.SetMaxIdleConns(1)

	readDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		_ = writeDB.Close()
		return nil, fmt.Errorf("open read db: %w", err)
	}
	readDB.SetMaxOpenConns(16)
	readDB.SetMaxIdleConns(8)

	s := &Store{
		writeDB:        writeDB,
		readDB:         readDB,
		editionViews:   make(map[string]int64),
		sectionViews:   make(map[string]int64),
		sectionShares:  make(map[string]int64),
		adImpressions:  make(map[string]int64),
		adClicks:       make(map[string]int64),
		liveVisitors:   make(map[string]map[string]time.Time),
		storageDirRef:  filepath.Join(filepath.Dir(dbPath), "storage"),
		stopBackground: make(chan struct{}),
	}

	if err := s.migrate(); err != nil {
		_ = s.Close()
		return nil, err
	}

	go s.counterFlushLoop()
	go s.retentionReaperLoop()
	return s, nil
}

func (s *Store) Ping(ctx context.Context) error {
	return s.readDB.PingContext(ctx)
}

func (s *Store) Close() error {
	select {
	case <-s.stopBackground:
	default:
		close(s.stopBackground)
	}
	s.FlushCounters()
	err1 := s.readDB.Close()
	err2 := s.writeDB.Close()
	if err1 != nil {
		return err1
	}
	return err2
}

func (s *Store) migrate() error {
	if _, err := s.writeDB.Exec(`PRAGMA journal_mode = WAL;`); err != nil {
		return fmt.Errorf("enable WAL: %w", err)
	}

	schema := `
CREATE TABLE IF NOT EXISTS tenants (
	id TEXT PRIMARY KEY,
	slug TEXT NOT NULL UNIQUE,
	name TEXT NOT NULL,
	domain TEXT NOT NULL DEFAULT '',
	tagline TEXT NOT NULL DEFAULT '',
	logo_url TEXT NOT NULL DEFAULT '',
	primary_color TEXT NOT NULL DEFAULT '#b91c1c',
	masthead_bg TEXT NOT NULL DEFAULT '#111827',
	footer_text TEXT NOT NULL DEFAULT '',
	default_lang TEXT NOT NULL DEFAULT 'en',
	status TEXT NOT NULL DEFAULT 'active',
	plan_name TEXT NOT NULL DEFAULT 'Standard',
	publish_cutoff_time TEXT NOT NULL DEFAULT '',
	publish_timezone TEXT NOT NULL DEFAULT 'Asia/Kolkata',
	ceiling_features TEXT NOT NULL DEFAULT '{}',
	chosen_features TEXT NOT NULL DEFAULT '{}',
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tenants_domain ON tenants(domain);

CREATE TABLE IF NOT EXISTS users (
	id TEXT PRIMARY KEY,
	tenant_id TEXT NOT NULL DEFAULT '',
	username TEXT NOT NULL,
	email TEXT NOT NULL,
	full_name TEXT NOT NULL DEFAULT '',
	role TEXT NOT NULL,
	password_hash TEXT NOT NULL,
	created_at TEXT NOT NULL,
	UNIQUE(tenant_id, username)
);

CREATE TABLE IF NOT EXISTS publications (
	id TEXT PRIMARY KEY,
	tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	slug TEXT NOT NULL,
	name TEXT NOT NULL,
	pub_type TEXT NOT NULL DEFAULT 'newspaper',
	language TEXT NOT NULL DEFAULT 'en',
	description TEXT NOT NULL DEFAULT '',
	is_default INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	UNIQUE(tenant_id, slug)
);

CREATE TABLE IF NOT EXISTS editions (
	id TEXT PRIMARY KEY,
	tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	publication_id TEXT NOT NULL REFERENCES publications(id) ON DELETE CASCADE,
	slug TEXT NOT NULL,
	title TEXT NOT NULL,
	edition_date TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'published',
	is_important INTEGER NOT NULL DEFAULT 0,
	bypass_cutoff INTEGER NOT NULL DEFAULT 0,
	page_count INTEGER NOT NULL DEFAULT 0,
	cover_url TEXT NOT NULL DEFAULT '',
	pdf_url TEXT NOT NULL DEFAULT '',
	views INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	UNIQUE(tenant_id, slug)
);
CREATE INDEX IF NOT EXISTS idx_editions_tenant_date ON editions(tenant_id, edition_date DESC);

CREATE TABLE IF NOT EXISTS pages (
	id TEXT PRIMARY KEY,
	tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	edition_id TEXT NOT NULL REFERENCES editions(id) ON DELETE CASCADE,
	page_number INTEGER NOT NULL,
	width INTEGER NOT NULL DEFAULT 1200,
	height INTEGER NOT NULL DEFAULT 1700,
	image_url TEXT NOT NULL,
	thumb_url TEXT NOT NULL,
	UNIQUE(edition_id, page_number)
);

CREATE TABLE IF NOT EXISTS sections (
	id TEXT PRIMARY KEY,
	tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	edition_id TEXT NOT NULL REFERENCES editions(id) ON DELETE CASCADE,
	primary_page_id TEXT NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
	page_number INTEGER NOT NULL,
	slug TEXT NOT NULL,
	headline TEXT NOT NULL,
	subheadline TEXT NOT NULL DEFAULT '',
	category TEXT NOT NULL DEFAULT 'Top News',
	body_unicode TEXT NOT NULL DEFAULT '',
	summary TEXT NOT NULL DEFAULT '',
	views INTEGER NOT NULL DEFAULT 0,
	shares INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	UNIQUE(edition_id, slug)
);
CREATE INDEX IF NOT EXISTS idx_sections_edition_page ON sections(edition_id, page_number);

CREATE TABLE IF NOT EXISTS section_boxes (
	id TEXT PRIMARY KEY,
	section_id TEXT NOT NULL REFERENCES sections(id) ON DELETE CASCADE,
	page_id TEXT NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
	page_number INTEGER NOT NULL,
	x REAL NOT NULL,
	y REAL NOT NULL,
	width REAL NOT NULL,
	height REAL NOT NULL,
	box_role TEXT NOT NULL DEFAULT 'article',
	reading_order INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS idx_boxes_section ON section_boxes(section_id, reading_order);

CREATE TABLE IF NOT EXISTS ad_banners (
	id TEXT PRIMARY KEY,
	tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	placement TEXT NOT NULL DEFAULT 'top_banner',
	image_url TEXT NOT NULL,
	target_url TEXT NOT NULL DEFAULT '',
	sponsor_name TEXT NOT NULL DEFAULT '',
	is_active INTEGER NOT NULL DEFAULT 1,
	impressions INTEGER NOT NULL DEFAULT 0,
	clicks INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS invoices (
	id TEXT PRIMARY KEY,
	tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	invoice_number TEXT NOT NULL,
	client_name TEXT NOT NULL,
	client_address TEXT NOT NULL DEFAULT '',
	client_tax_id TEXT NOT NULL DEFAULT '',
	issue_date TEXT NOT NULL,
	due_date TEXT NOT NULL DEFAULT '',
	currency TEXT NOT NULL DEFAULT 'INR',
	tax_percent REAL NOT NULL DEFAULT 18,
	subtotal REAL NOT NULL DEFAULT 0,
	tax_amount REAL NOT NULL DEFAULT 0,
	total_amount REAL NOT NULL DEFAULT 0,
	notes TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'issued',
	items_json TEXT NOT NULL DEFAULT '[]',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS section_comments (
	id TEXT PRIMARY KEY,
	tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	section_id TEXT NOT NULL REFERENCES sections(id) ON DELETE CASCADE,
	user_id TEXT NOT NULL DEFAULT '',
	author_name TEXT NOT NULL,
	content TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'pending',
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_comments_section ON section_comments(section_id, status);

CREATE TABLE IF NOT EXISTS whatsapp_senders (
	id TEXT PRIMARY KEY,
	tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	phone_e164 TEXT NOT NULL UNIQUE,
	label TEXT NOT NULL DEFAULT '',
	publication_id TEXT NOT NULL DEFAULT '',
	default_status TEXT NOT NULL DEFAULT 'published',
	replace_same_date INTEGER NOT NULL DEFAULT 1,
	is_active INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_wa_senders_tenant ON whatsapp_senders(tenant_id);

CREATE TABLE IF NOT EXISTS whatsapp_ingest_logs (
	id TEXT PRIMARY KEY,
	tenant_id TEXT NOT NULL DEFAULT '',
	provider_msg_id TEXT NOT NULL DEFAULT '',
	sender_phone TEXT NOT NULL,
	caption TEXT NOT NULL DEFAULT '',
	filename TEXT NOT NULL DEFAULT '',
	edition_date TEXT NOT NULL DEFAULT '',
	edition_id TEXT NOT NULL DEFAULT '',
	edition_slug TEXT NOT NULL DEFAULT '',
	pages_count INTEGER NOT NULL DEFAULT 0,
	sections_count INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'published',
	error_msg TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_wa_logs_tenant ON whatsapp_ingest_logs(tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_wa_logs_msgid ON whatsapp_ingest_logs(provider_msg_id);

CREATE TABLE IF NOT EXISTS analytics_daily (
	tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	day_date TEXT NOT NULL,
	unique_visitors INTEGER NOT NULL DEFAULT 0,
	page_views INTEGER NOT NULL DEFAULT 0,
	story_reads INTEGER NOT NULL DEFAULT 0,
	whatsapp_shares INTEGER NOT NULL DEFAULT 0,
	pdf_downloads INTEGER NOT NULL DEFAULT 0,
	search_queries INTEGER NOT NULL DEFAULT 0,
	ad_clicks INTEGER NOT NULL DEFAULT 0,
	mobile_views INTEGER NOT NULL DEFAULT 0,
	desktop_views INTEGER NOT NULL DEFAULT 0,
	tablet_views INTEGER NOT NULL DEFAULT 0,
	source_direct INTEGER NOT NULL DEFAULT 0,
	source_whatsapp INTEGER NOT NULL DEFAULT 0,
	source_search INTEGER NOT NULL DEFAULT 0,
	source_social INTEGER NOT NULL DEFAULT 0,
	source_referral INTEGER NOT NULL DEFAULT 0,
	total_read_seconds INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (tenant_id, day_date)
);

CREATE TABLE IF NOT EXISTS analytics_visitors (
	tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	day_date TEXT NOT NULL,
	visitor_hash TEXT NOT NULL,
	PRIMARY KEY (tenant_id, day_date, visitor_hash)
);

CREATE TABLE IF NOT EXISTS analytics_events (
	id TEXT PRIMARY KEY,
	tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	event_type TEXT NOT NULL,
	edition_id TEXT NOT NULL DEFAULT '',
	section_id TEXT NOT NULL DEFAULT '',
	page_number INTEGER NOT NULL DEFAULT 0,
	meta_label TEXT NOT NULL DEFAULT '',
	device_type TEXT NOT NULL DEFAULT 'desktop',
	traffic_source TEXT NOT NULL DEFAULT 'direct',
	visitor_hash TEXT NOT NULL DEFAULT '',
	duration_sec INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_analytics_events_tenant ON analytics_events(tenant_id, created_at DESC);
`
	if _, err := s.writeDB.Exec(schema); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}

	// Idempotent column migrations for pre-existing SQLite databases
	_, _ = s.writeDB.Exec(`ALTER TABLE tenants ADD COLUMN publish_cutoff_time TEXT NOT NULL DEFAULT '';`)
	_, _ = s.writeDB.Exec(`ALTER TABLE tenants ADD COLUMN publish_timezone TEXT NOT NULL DEFAULT 'Asia/Kolkata';`)
	_, _ = s.writeDB.Exec(`ALTER TABLE tenants ADD COLUMN whatsapp_channel_url TEXT NOT NULL DEFAULT '';`)
	_, _ = s.writeDB.Exec(`ALTER TABLE editions ADD COLUMN bypass_cutoff INTEGER NOT NULL DEFAULT 0;`)

	// Setup FTS5 Full-Archive Search Index & automatic sync triggers
	ftsSQL := `
CREATE VIRTUAL TABLE IF NOT EXISTS sections_fts USING fts5(
	section_id UNINDEXED,
	tenant_id UNINDEXED,
	headline,
	body_unicode,
	category,
	tokenize = 'unicode61'
);
CREATE TRIGGER IF NOT EXISTS sections_ai AFTER INSERT ON sections BEGIN
	INSERT INTO sections_fts(section_id, tenant_id, headline, body_unicode, category)
	VALUES (new.id, new.tenant_id, new.headline, new.body_unicode, new.category);
END;
CREATE TRIGGER IF NOT EXISTS sections_ad AFTER DELETE ON sections BEGIN
	DELETE FROM sections_fts WHERE section_id = old.id;
END;
CREATE TRIGGER IF NOT EXISTS sections_au AFTER UPDATE OF headline, body_unicode, category ON sections BEGIN
	DELETE FROM sections_fts WHERE section_id = old.id;
	INSERT INTO sections_fts(section_id, tenant_id, headline, body_unicode, category)
	VALUES (new.id, new.tenant_id, new.headline, new.body_unicode, new.category);
END;
`
	if _, err := s.writeDB.Exec(ftsSQL); err == nil {
		s.hasFTS5 = true
	}
	return nil
}

// --- Batched Counter Operations (Lock-Free Viral Spike Handling) ---

func (s *Store) RecordEditionView(id string) {
	s.counterMu.Lock()
	s.editionViews[id]++
	s.counterMu.Unlock()
}

func (s *Store) RecordSectionView(id string) {
	s.counterMu.Lock()
	s.sectionViews[id]++
	s.counterMu.Unlock()
}

func (s *Store) RecordSectionShare(id string) {
	s.counterMu.Lock()
	s.sectionShares[id]++
	s.counterMu.Unlock()
}

func (s *Store) RecordAdImpression(id string) {
	s.counterMu.Lock()
	s.adImpressions[id]++
	s.counterMu.Unlock()
}

func (s *Store) RecordAdClick(id string) {
	s.counterMu.Lock()
	s.adClicks[id]++
	s.counterMu.Unlock()
}

// RecordActivity buffers an anonymized visitor or reader engagement event in memory (flushed every 8s).
func (s *Store) RecordActivity(ev models.ActivityEvent) {
	if ev.TenantID == "" {
		return
	}
	if ev.ID == "" {
		ev.ID = NewID()
	}
	if ev.CreatedAt.IsZero() {
		ev.CreatedAt = time.Now().UTC()
	}
	if ev.DayDate == "" {
		ev.DayDate = ev.CreatedAt.Format("2006-01-02")
	}
	s.counterMu.Lock()
	if s.liveVisitors != nil && ev.VisitorHash != "" {
		tm := s.liveVisitors[ev.TenantID]
		if tm == nil {
			tm = make(map[string]time.Time)
			s.liveVisitors[ev.TenantID] = tm
		}
		tm[ev.VisitorHash] = time.Now().UTC()
	}
	if len(s.pendingEvents) < 1200 {
		s.pendingEvents = append(s.pendingEvents, ev)
	}
	s.counterMu.Unlock()
}

// TouchLiveVisitor records a reader presence ping in memory (5-minute rolling live window, zero SQLite writes).
func (s *Store) TouchLiveVisitor(tenantID, visitorHash string) {
	if tenantID == "" || visitorHash == "" {
		return
	}
	s.counterMu.Lock()
	if s.liveVisitors == nil {
		s.liveVisitors = make(map[string]map[string]time.Time)
	}
	tm := s.liveVisitors[tenantID]
	if tm == nil {
		tm = make(map[string]time.Time)
		s.liveVisitors[tenantID] = tm
	}
	tm[visitorHash] = time.Now().UTC()
	s.counterMu.Unlock()
}

func (s *Store) countLiveVisitorsMemory(tenantID string) int64 {
	cutoff := time.Now().UTC().Add(-5 * time.Minute)
	s.counterMu.Lock()
	defer s.counterMu.Unlock()
	if tenantID != "" {
		tm := s.liveVisitors[tenantID]
		for vh, seen := range tm {
			if seen.Before(cutoff) {
				delete(tm, vh)
			}
		}
		return int64(len(tm))
	}
	uniqueGlobal := make(map[string]struct{})
	for tid, tm := range s.liveVisitors {
		for vh, seen := range tm {
			if seen.Before(cutoff) {
				delete(tm, vh)
				continue
			}
			uniqueGlobal[tid+":"+vh] = struct{}{}
		}
	}
	return int64(len(uniqueGlobal))
}

func (s *Store) counterFlushLoop() {
	ticker := time.NewTicker(8 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopBackground:
			return
		case <-ticker.C:
			s.FlushCounters()
		}
	}
}

func (s *Store) FlushCounters() {
	s.counterMu.Lock()
	ev := s.editionViews
	sv := s.sectionViews
	ss := s.sectionShares
	ai := s.adImpressions
	ac := s.adClicks
	events := s.pendingEvents
	if len(ev)+len(sv)+len(ss)+len(ai)+len(ac)+len(events) == 0 {
		s.counterMu.Unlock()
		return
	}
	s.editionViews = make(map[string]int64)
	s.sectionViews = make(map[string]int64)
	s.sectionShares = make(map[string]int64)
	s.adImpressions = make(map[string]int64)
	s.adClicks = make(map[string]int64)
	s.pendingEvents = nil
	s.counterMu.Unlock()

	tx, err := s.writeDB.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()

	for id, delta := range ev {
		_, _ = tx.Exec(`UPDATE editions SET views = views + ? WHERE id = ?`, delta, id)
	}
	for id, delta := range sv {
		_, _ = tx.Exec(`UPDATE sections SET views = views + ? WHERE id = ?`, delta, id)
	}
	for id, delta := range ss {
		_, _ = tx.Exec(`UPDATE sections SET shares = shares + ? WHERE id = ?`, delta, id)
	}
	for id, delta := range ai {
		_, _ = tx.Exec(`UPDATE ad_banners SET impressions = impressions + ? WHERE id = ?`, delta, id)
	}
	for id, delta := range ac {
		_, _ = tx.Exec(`UPDATE ad_banners SET clicks = clicks + ? WHERE id = ?`, delta, id)
	}

	touchedTenants := make(map[string]bool)
	for _, aev := range events {
		touchedTenants[aev.TenantID] = true
		_, _ = tx.Exec(`INSERT OR IGNORE INTO analytics_daily (tenant_id, day_date) VALUES (?, ?)`, aev.TenantID, aev.DayDate)

		if aev.VisitorHash != "" {
			if res, err := tx.Exec(`INSERT OR IGNORE INTO analytics_visitors (tenant_id, day_date, visitor_hash) VALUES (?, ?, ?)`,
				aev.TenantID, aev.DayDate, aev.VisitorHash); err == nil {
				if n, _ := res.RowsAffected(); n > 0 {
					_, _ = tx.Exec(`UPDATE analytics_daily SET unique_visitors = unique_visitors + 1 WHERE tenant_id = ? AND day_date = ?`, aev.TenantID, aev.DayDate)
				}
			}
		}

		var pv, sr, ws, pd, sq, acDelta, mob, desk, tab, sDir, sWA, sSea, sSoc, sRef, dur int64
		switch aev.EventType {
		case "visit", "page_turn":
			pv = 1
		case "story_open":
			sr = 1
		case "whatsapp_share", "clip_download":
			ws = 1
		case "pdf_download":
			pd = 1
		case "archive_search":
			sq = 1
		case "ad_click":
			acDelta = 1
		}
		if aev.DurationSec > 0 && aev.DurationSec <= 1800 {
			dur = int64(aev.DurationSec)
		}
		if aev.EventType == "visit" {
			switch aev.DeviceType {
			case "mobile":
				mob = 1
			case "tablet":
				tab = 1
			default:
				desk = 1
			}
			switch aev.TrafficSource {
			case "whatsapp":
				sWA = 1
			case "search":
				sSea = 1
			case "social":
				sSoc = 1
			case "referral":
				sRef = 1
			default:
				sDir = 1
			}
		}

		_, _ = tx.Exec(`
			UPDATE analytics_daily SET
				page_views = page_views + ?,
				story_reads = story_reads + ?,
				whatsapp_shares = whatsapp_shares + ?,
				pdf_downloads = pdf_downloads + ?,
				search_queries = search_queries + ?,
				ad_clicks = ad_clicks + ?,
				mobile_views = mobile_views + ?,
				desktop_views = desktop_views + ?,
				tablet_views = tablet_views + ?,
				source_direct = source_direct + ?,
				source_whatsapp = source_whatsapp + ?,
				source_search = source_search + ?,
				source_social = source_social + ?,
				source_referral = source_referral + ?,
				total_read_seconds = total_read_seconds + ?
			WHERE tenant_id = ? AND day_date = ?`,
			pv, sr, ws, pd, sq, acDelta, mob, desk, tab, sDir, sWA, sSea, sSoc, sRef, dur,
			aev.TenantID, aev.DayDate,
		)

		// Persist meaningful user activity events into the bounded ring buffer
		if aev.EventType != "story_read_time" || aev.DurationSec >= 5 {
			_, _ = tx.Exec(`
				INSERT INTO analytics_events (id, tenant_id, event_type, edition_id, section_id, page_number, meta_label, device_type, traffic_source, visitor_hash, duration_sec, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				aev.ID, aev.TenantID, aev.EventType, aev.EditionID, aev.SectionID, aev.PageNumber,
				truncateStr(aev.MetaLabel, 140), aev.DeviceType, aev.TrafficSource, aev.VisitorHash, aev.DurationSec,
				aev.CreatedAt.Format(time.RFC3339),
			)
		}
	}

	// Bound analytics_events ring buffer to latest 1500 rows per touched tenant so disk stays tiny on 30GB VMs
	for tid := range touchedTenants {
		_, _ = tx.Exec(`
			DELETE FROM analytics_events
			WHERE tenant_id = ? AND id NOT IN (
				SELECT id FROM analytics_events WHERE tenant_id = ? ORDER BY created_at DESC LIMIT 1500
			)`, tid, tid)
	}

	_ = tx.Commit()
}

func truncateStr(s string, maxRunes int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxRunes {
		return string(r)
	}
	return string(r[:maxRunes])
}

// --- Tenant Operations ---

func scanTenant(scanner interface{ Scan(dest ...any) error }) (models.Tenant, error) {
	var t models.Tenant
	var ceilJSON, chosenJSON, createdStr string
	err := scanner.Scan(
		&t.ID, &t.Slug, &t.Name, &t.Domain, &t.Tagline, &t.LogoURL,
		&t.PrimaryColor, &t.MastheadBg, &t.FooterText, &t.WhatsAppChannelURL, &t.DefaultLang,
		&t.Status, &t.PlanName, &t.PublishCutoffTime, &t.PublishTimezone, &ceilJSON, &chosenJSON, &createdStr,
	)
	if err != nil {
		return t, err
	}
	if strings.TrimSpace(t.PublishTimezone) == "" {
		t.PublishTimezone = "Asia/Kolkata"
	}
	t.PublishCutoffTime = models.NormalizeCutoffHHMM(t.PublishCutoffTime)
	t.CeilingFeatures = models.DefaultCeilingFeatures()
	t.ChosenFeatures = models.DefaultCeilingFeatures()
	_ = json.Unmarshal([]byte(ceilJSON), &t.CeilingFeatures)
	_ = json.Unmarshal([]byte(chosenJSON), &t.ChosenFeatures)
	t.Effective = models.ResolveEffective(t.CeilingFeatures, t.ChosenFeatures)
	t.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
	return t, nil
}

const tenantCols = `id, slug, name, domain, tagline, logo_url, primary_color, masthead_bg, footer_text, whatsapp_channel_url, default_lang, status, plan_name, publish_cutoff_time, publish_timezone, ceiling_features, chosen_features, created_at`

func (s *Store) CountTenants(ctx context.Context) (int, error) {
	var n int
	err := s.readDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM tenants`).Scan(&n)
	return n, err
}

// NormalizeDomainHost strips port numbers, trailing dots, and upper-case letters from an HTTP Host header.
func NormalizeDomainHost(host string) string {
	h := strings.TrimSpace(strings.ToLower(host))
	if h == "" {
		return ""
	}
	if idx := strings.IndexByte(h, ':'); idx >= 0 {
		h = h[:idx]
	}
	return strings.TrimSuffix(h, ".")
}

// ResolveTenantByCustomDomain checks if host matches a registered tenant's custom domain (including www.<domain> <-> <domain>).
func (s *Store) ResolveTenantByCustomDomain(ctx context.Context, host string) (models.Tenant, bool, error) {
	cleanHost := NormalizeDomainHost(host)
	if cleanHost == "" || cleanHost == "localhost" || cleanHost == "127.0.0.1" {
		return models.Tenant{}, false, sql.ErrNoRows
	}
	bareHost := strings.TrimPrefix(cleanHost, "www.")
	withWWW := "www." + bareHost
	row := s.readDB.QueryRowContext(
		ctx,
		`SELECT `+tenantCols+` FROM tenants WHERE domain != '' AND LOWER(domain) IN (?, ?, ?) LIMIT 1`,
		cleanHost, bareHost, withWWW,
	)
	t, err := scanTenant(row)
	if err != nil {
		return models.Tenant{}, false, err
	}
	return t, true, nil
}

func (s *Store) ResolveTenant(ctx context.Context, slugOrID, host string) (models.Tenant, error) {
	// 1. Custom domain match always takes precedence so paper1.in never leaks another tenant
	if t, matched, err := s.ResolveTenantByCustomDomain(ctx, host); err == nil && matched {
		return t, nil
	}
	// 2. Explicit ?tenant= or X-Tenant-Slug selector (for localhost / platform admin host)
	if slugOrID != "" {
		row := s.readDB.QueryRowContext(ctx, `SELECT `+tenantCols+` FROM tenants WHERE slug = ? OR id = ? LIMIT 1`, slugOrID, slugOrID)
		if t, err := scanTenant(row); err == nil {
			return t, nil
		}
	}
	// 3. Default first tenant fallback
	row := s.readDB.QueryRowContext(ctx, `SELECT `+tenantCols+` FROM tenants ORDER BY created_at ASC LIMIT 1`)
	return scanTenant(row)
}

func (s *Store) GetTenantByID(ctx context.Context, id string) (models.Tenant, error) {
	row := s.readDB.QueryRowContext(ctx, `SELECT `+tenantCols+` FROM tenants WHERE id = ?`, id)
	return scanTenant(row)
}

func (s *Store) ListTenants(ctx context.Context) ([]models.Tenant, error) {
	rows, err := s.readDB.QueryContext(ctx, `SELECT `+tenantCols+` FROM tenants ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]models.Tenant, 0)
	for rows.Next() {
		t, err := scanTenant(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, nil
}

func (s *Store) CreateTenant(ctx context.Context, t *models.Tenant) error {
	if t.ID == "" {
		t.ID = NewID()
	}
	if t.CreatedAt.IsZero() {
		t.CreatedAt = time.Now().UTC()
	}
	if t.PrimaryColor == "" {
		t.PrimaryColor = "#b91c1c"
	}
	if t.MastheadBg == "" {
		t.MastheadBg = "#111827"
	}
	if t.Status == "" {
		t.Status = "active"
	}
	t.PublishCutoffTime = models.NormalizeCutoffHHMM(t.PublishCutoffTime)
	if strings.TrimSpace(t.PublishTimezone) == "" {
		t.PublishTimezone = "Asia/Kolkata"
	}
	ceilB, _ := json.Marshal(t.CeilingFeatures)
	chosenB, _ := json.Marshal(t.ChosenFeatures)
	_, err := s.writeDB.ExecContext(ctx, `
		INSERT INTO tenants (`+tenantCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.Slug, t.Name, strings.ToLower(t.Domain), t.Tagline, t.LogoURL,
		t.PrimaryColor, t.MastheadBg, t.FooterText, t.WhatsAppChannelURL, t.DefaultLang,
		t.Status, t.PlanName, t.PublishCutoffTime, t.PublishTimezone, string(ceilB), string(chosenB), t.CreatedAt.Format(time.RFC3339),
	)
	return err
}

func (s *Store) UpdateTenantBrandingAndFeatures(ctx context.Context, id string, name, tagline, logoURL, primaryColor, mastheadBg, footerText, whatsappChannelURL, defaultLang string, chosen models.ClientFeatures) error {
	chosenB, _ := json.Marshal(chosen)
	_, err := s.writeDB.ExecContext(ctx, `
		UPDATE tenants SET name=?, tagline=?, logo_url=?, primary_color=?, masthead_bg=?, footer_text=?, whatsapp_channel_url=?, default_lang=?, chosen_features=?
		WHERE id=?`,
		name, tagline, logoURL, primaryColor, mastheadBg, footerText, whatsappChannelURL, defaultLang, string(chosenB), id,
	)
	return err
}

func (s *Store) UpdateTenantSuperAdmin(ctx context.Context, id, name, domain, status, planName, publishCutoffTime, publishTimezone string, ceiling models.ClientFeatures) error {
	ceilB, _ := json.Marshal(ceiling)
	cutoff := models.NormalizeCutoffHHMM(publishCutoffTime)
	tz := strings.TrimSpace(publishTimezone)
	if tz == "" {
		tz = "Asia/Kolkata"
	}
	_, err := s.writeDB.ExecContext(ctx, `
		UPDATE tenants SET name=?, domain=?, status=?, plan_name=?, publish_cutoff_time=?, publish_timezone=?, ceiling_features=? WHERE id=?`,
		name, strings.ToLower(domain), status, planName, cutoff, tz, string(ceilB), id,
	)
	return err
}

// --- User Operations ---

func (s *Store) CreateUser(ctx context.Context, u *models.User) error {
	if u.ID == "" {
		u.ID = NewID()
	}
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now().UTC()
	}
	_, err := s.writeDB.ExecContext(ctx, `
		INSERT INTO users (id, tenant_id, username, email, full_name, role, password_hash, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		u.ID, u.TenantID, strings.ToLower(u.Username), strings.ToLower(u.Email), u.FullName, u.Role, u.PasswordHash, u.CreatedAt.Format(time.RFC3339),
	)
	return err
}

func (s *Store) FindUserForLogin(ctx context.Context, tenantID, usernameOrEmail string) (models.User, error) {
	ident := strings.ToLower(strings.TrimSpace(usernameOrEmail))
	var u models.User
	var createdStr string
	// Try tenant-scoped user first, then superadmin
	err := s.readDB.QueryRowContext(ctx, `
		SELECT id, tenant_id, username, email, full_name, role, password_hash, created_at
		FROM users
		WHERE (LOWER(username) = ? OR LOWER(email) = ?) AND (tenant_id = ? OR role = 'superadmin')
		ORDER BY CASE WHEN tenant_id = ? THEN 0 ELSE 1 END
		LIMIT 1`, ident, ident, tenantID, tenantID,
	).Scan(&u.ID, &u.TenantID, &u.Username, &u.Email, &u.FullName, &u.Role, &u.PasswordHash, &createdStr)
	u.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
	return u, err
}

func (s *Store) ListTenantUsers(ctx context.Context, tenantID string) ([]models.User, error) {
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT id, tenant_id, username, email, full_name, role, created_at
		FROM users WHERE tenant_id = ? ORDER BY created_at ASC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.User
	for rows.Next() {
		var u models.User
		var cs string
		if err := rows.Scan(&u.ID, &u.TenantID, &u.Username, &u.Email, &u.FullName, &u.Role, &cs); err != nil {
			return nil, err
		}
		u.CreatedAt, _ = time.Parse(time.RFC3339, cs)
		out = append(out, u)
	}
	return out, nil
}

// --- Publications & Editions ---

func (s *Store) CreatePublication(ctx context.Context, p *models.Publication) error {
	if p.ID == "" {
		p.ID = NewID()
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC()
	}
	def := 0
	if p.IsDefault {
		def = 1
	}
	_, err := s.writeDB.ExecContext(ctx, `
		INSERT INTO publications (id, tenant_id, slug, name, pub_type, language, description, is_default, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.TenantID, p.Slug, p.Name, p.PubType, p.Language, p.Description, def, p.CreatedAt.Format(time.RFC3339),
	)
	return err
}

func (s *Store) ListPublications(ctx context.Context, tenantID string) ([]models.Publication, error) {
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT id, tenant_id, slug, name, pub_type, language, description, is_default, created_at
		FROM publications WHERE tenant_id = ? ORDER BY is_default DESC, name ASC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.Publication, 0)
	for rows.Next() {
		var p models.Publication
		var def int
		var cs string
		if err := rows.Scan(&p.ID, &p.TenantID, &p.Slug, &p.Name, &p.PubType, &p.Language, &p.Description, &def, &cs); err != nil {
			return nil, err
		}
		p.IsDefault = def == 1
		p.CreatedAt, _ = time.Parse(time.RFC3339, cs)
		out = append(out, p)
	}
	return out, nil
}

func (s *Store) CreateEditionTx(ctx context.Context, ed *models.Edition, pages []models.Page, sections []models.Section) error {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if ed.ID == "" {
		ed.ID = NewID()
	}
	if ed.CreatedAt.IsZero() {
		ed.CreatedAt = time.Now().UTC()
	}
	imp := 0
	if ed.IsImportant {
		imp = 1
	}
	byp := 0
	if ed.BypassCutoff {
		byp = 1
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO editions (id, tenant_id, publication_id, slug, title, edition_date, status, is_important, bypass_cutoff, page_count, cover_url, pdf_url, views, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?)`,
		ed.ID, ed.TenantID, ed.PublicationID, ed.Slug, ed.Title, ed.EditionDate, ed.Status, imp, byp, len(pages), ed.CoverURL, ed.PDFURL, ed.CreatedAt.Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("insert edition: %w", err)
	}

	for i := range pages {
		if pages[i].ID == "" {
			pages[i].ID = NewID()
		}
		pages[i].EditionID = ed.ID
		pages[i].TenantID = ed.TenantID
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO pages (id, tenant_id, edition_id, page_number, width, height, image_url, thumb_url)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			pages[i].ID, pages[i].TenantID, pages[i].EditionID, pages[i].PageNumber, pages[i].Width, pages[i].Height, pages[i].ImageURL, pages[i].ThumbURL,
		); err != nil {
			return fmt.Errorf("insert page %d: %w", pages[i].PageNumber, err)
		}
	}

	usedSlugs := make(map[string]int)
	for i := range sections {
		sec := &sections[i]
		if sec.ID == "" {
			sec.ID = NewID()
		}
		sec.TenantID = ed.TenantID
		sec.EditionID = ed.ID
		if sec.CreatedAt.IsZero() {
			sec.CreatedAt = time.Now().UTC()
		}
		baseSlug := sec.Slug
		if baseSlug == "" {
			baseSlug = fmt.Sprintf("p%d-sec-%d", sec.PageNumber, i+1)
		}
		if n := usedSlugs[baseSlug]; n > 0 {
			sec.Slug = fmt.Sprintf("%s-%d", baseSlug, n+1)
		}
		usedSlugs[baseSlug]++

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sections (id, tenant_id, edition_id, primary_page_id, page_number, slug, headline, subheadline, category, body_unicode, summary, views, shares, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?)`,
			sec.ID, sec.TenantID, sec.EditionID, sec.PrimaryPageID, sec.PageNumber, sec.Slug, sec.Headline, sec.Subheadline, sec.Category, sec.BodyUnicode, sec.Summary, sec.CreatedAt.Format(time.RFC3339),
		); err != nil {
			return fmt.Errorf("insert section: %w", err)
		}

		for j := range sec.Boxes {
			bx := &sec.Boxes[j]
			if bx.ID == "" {
				bx.ID = NewID()
			}
			bx.SectionID = sec.ID
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO section_boxes (id, section_id, page_id, page_number, x, y, width, height, box_role, reading_order)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				bx.ID, bx.SectionID, bx.PageID, bx.PageNumber, bx.X, bx.Y, bx.Width, bx.Height, bx.BoxRole, bx.ReadingOrder,
			); err != nil {
				return fmt.Errorf("insert box: %w", err)
			}
		}
	}

	return tx.Commit()
}

func (s *Store) ListEditions(ctx context.Context, tenantID, pubSlug, dateFilter string, includeDrafts bool, maxVisibleDate ...string) ([]models.Edition, error) {
	query := `
		SELECT e.id, e.tenant_id, e.publication_id, p.name, p.pub_type, e.slug, e.title, e.edition_date, e.status, e.is_important, e.bypass_cutoff, e.page_count, e.cover_url, e.pdf_url, e.views, e.created_at
		FROM editions e
		JOIN publications p ON p.id = e.publication_id
		WHERE e.tenant_id = ?`
	args := []any{tenantID}
	if !includeDrafts {
		query += ` AND e.status = 'published'`
		if len(maxVisibleDate) > 0 && maxVisibleDate[0] != "" && maxVisibleDate[0] != "9999-12-31" {
			query += ` AND (e.bypass_cutoff = 1 OR e.edition_date <= ?)`
			args = append(args, maxVisibleDate[0])
		}
	}
	if pubSlug != "" {
		query += ` AND (p.slug = ? OR p.id = ?)`
		args = append(args, pubSlug, pubSlug)
	}
	if dateFilter != "" {
		query += ` AND e.edition_date = ?`
		args = append(args, dateFilter)
	}
	query += ` ORDER BY e.edition_date DESC, p.is_default DESC, e.created_at DESC LIMIT 60`

	rows, err := s.readDB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]models.Edition, 0)
	for rows.Next() {
		var ed models.Edition
		var imp, byp int
		var cs string
		if err := rows.Scan(&ed.ID, &ed.TenantID, &ed.PublicationID, &ed.PublicationName, &ed.PublicationType, &ed.Slug, &ed.Title, &ed.EditionDate, &ed.Status, &imp, &byp, &ed.PageCount, &ed.CoverURL, &ed.PDFURL, &ed.Views, &cs); err != nil {
			return nil, err
		}
		ed.IsImportant = imp == 1
		ed.BypassCutoff = byp == 1
		ed.CreatedAt, _ = time.Parse(time.RFC3339, cs)
		list = append(list, ed)
	}
	return list, nil
}

func (s *Store) ListEditionsByMonth(ctx context.Context, tenantID, pubSlug, monthYYYYMM string, maxVisibleDate string) ([]models.Edition, error) {
	query := `
		SELECT e.id, e.tenant_id, e.publication_id, p.name, p.pub_type, e.slug, e.title, e.edition_date, e.status, e.is_important, e.bypass_cutoff, e.page_count, e.cover_url, e.pdf_url, e.views, e.created_at
		FROM editions e
		JOIN publications p ON p.id = e.publication_id
		WHERE e.tenant_id = ? AND e.status = 'published'`
	args := []any{tenantID}
	if maxVisibleDate != "" && maxVisibleDate != "9999-12-31" {
		query += ` AND (e.bypass_cutoff = 1 OR e.edition_date <= ?)`
		args = append(args, maxVisibleDate)
	}
	if pubSlug != "" {
		query += ` AND (p.slug = ? OR p.id = ?)`
		args = append(args, pubSlug, pubSlug)
	}
	if monthYYYYMM != "" {
		query += ` AND e.edition_date LIKE ?`
		args = append(args, monthYYYYMM+"-%")
	}
	query += ` ORDER BY e.edition_date DESC, p.is_default DESC, e.created_at DESC LIMIT 120`

	rows, err := s.readDB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]models.Edition, 0)
	for rows.Next() {
		var ed models.Edition
		var imp, byp int
		var cs string
		if err := rows.Scan(&ed.ID, &ed.TenantID, &ed.PublicationID, &ed.PublicationName, &ed.PublicationType, &ed.Slug, &ed.Title, &ed.EditionDate, &ed.Status, &imp, &byp, &ed.PageCount, &ed.CoverURL, &ed.PDFURL, &ed.Views, &cs); err != nil {
			return nil, err
		}
		ed.IsImportant = imp == 1
		ed.BypassCutoff = byp == 1
		ed.CreatedAt, _ = time.Parse(time.RFC3339, cs)
		list = append(list, ed)
	}
	return list, nil
}

func (s *Store) GetEditionBasicByID(ctx context.Context, editionID string) (models.Edition, error) {
	var ed models.Edition
	var imp, byp int
	err := s.readDB.QueryRowContext(ctx, `
		SELECT id, tenant_id, publication_id, slug, title, edition_date, status, is_important, bypass_cutoff, page_count, cover_url, pdf_url
		FROM editions WHERE id = ? LIMIT 1`, editionID,
	).Scan(&ed.ID, &ed.TenantID, &ed.PublicationID, &ed.Slug, &ed.Title, &ed.EditionDate, &ed.Status, &imp, &byp, &ed.PageCount, &ed.CoverURL, &ed.PDFURL)
	ed.IsImportant = imp == 1
	ed.BypassCutoff = byp == 1
	return ed, err
}

func (s *Store) GetEditionWithDetails(ctx context.Context, tenantID, slugOrID string, maxVisibleDate ...string) (models.Edition, []models.Page, []models.Section, error) {
	var ed models.Edition
	var imp, byp int
	var cs string
	var err error

	baseSQL := `
		SELECT e.id, e.tenant_id, e.publication_id, p.name, p.pub_type, e.slug, e.title, e.edition_date, e.status, e.is_important, e.bypass_cutoff, e.page_count, e.cover_url, e.pdf_url, e.views, e.created_at
		FROM editions e
		JOIN publications p ON p.id = e.publication_id
		WHERE e.tenant_id = ? `

	if slugOrID != "" {
		err = s.readDB.QueryRowContext(ctx, baseSQL+`AND (e.slug = ? OR e.id = ?) LIMIT 1`, tenantID, slugOrID, slugOrID).
			Scan(&ed.ID, &ed.TenantID, &ed.PublicationID, &ed.PublicationName, &ed.PublicationType, &ed.Slug, &ed.Title, &ed.EditionDate, &ed.Status, &imp, &byp, &ed.PageCount, &ed.CoverURL, &ed.PDFURL, &ed.Views, &cs)
	} else {
		extra := `AND e.status = 'published' `
		qArgs := []any{tenantID}
		if len(maxVisibleDate) > 0 && maxVisibleDate[0] != "" && maxVisibleDate[0] != "9999-12-31" {
			extra += `AND (e.bypass_cutoff = 1 OR e.edition_date <= ?) `
			qArgs = append(qArgs, maxVisibleDate[0])
		}
		err = s.readDB.QueryRowContext(ctx, baseSQL+extra+`ORDER BY p.is_default DESC, e.edition_date DESC, e.created_at DESC LIMIT 1`, qArgs...).
			Scan(&ed.ID, &ed.TenantID, &ed.PublicationID, &ed.PublicationName, &ed.PublicationType, &ed.Slug, &ed.Title, &ed.EditionDate, &ed.Status, &imp, &byp, &ed.PageCount, &ed.CoverURL, &ed.PDFURL, &ed.Views, &cs)
	}
	if err != nil {
		return ed, nil, nil, err
	}
	ed.IsImportant = imp == 1
	ed.BypassCutoff = byp == 1
	ed.CreatedAt, _ = time.Parse(time.RFC3339, cs)

	pRows, err := s.readDB.QueryContext(ctx, `
		SELECT id, tenant_id, edition_id, page_number, width, height, image_url, thumb_url
		FROM pages WHERE edition_id = ? ORDER BY page_number ASC`, ed.ID)
	if err != nil {
		return ed, nil, nil, err
	}
	defer pRows.Close()
	pages := make([]models.Page, 0)
	for pRows.Next() {
		var pg models.Page
		if err := pRows.Scan(&pg.ID, &pg.TenantID, &pg.EditionID, &pg.PageNumber, &pg.Width, &pg.Height, &pg.ImageURL, &pg.ThumbURL); err != nil {
			return ed, nil, nil, err
		}
		pages = append(pages, pg)
	}

	sections, err := s.ListEditionSections(ctx, ed.ID)
	return ed, pages, sections, err
}

func (s *Store) ListEditionSections(ctx context.Context, editionID string) ([]models.Section, error) {
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT s.id, s.tenant_id, s.edition_id, e.slug, e.title, e.edition_date, s.primary_page_id, s.page_number, s.slug, s.headline, s.subheadline, s.category, s.body_unicode, s.summary, s.views, s.shares, s.created_at
		FROM sections s
		JOIN editions e ON e.id = s.edition_id
		WHERE s.edition_id = ?
		ORDER BY s.page_number ASC, s.created_at ASC`, editionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]models.Section, 0)
	secIndex := make(map[string]int)
	for rows.Next() {
		var sec models.Section
		var cs string
		if err := rows.Scan(&sec.ID, &sec.TenantID, &sec.EditionID, &sec.EditionSlug, &sec.EditionTitle, &sec.EditionDate, &sec.PrimaryPageID, &sec.PageNumber, &sec.Slug, &sec.Headline, &sec.Subheadline, &sec.Category, &sec.BodyUnicode, &sec.Summary, &sec.Views, &sec.Shares, &cs); err != nil {
			return nil, err
		}
		sec.Boxes = make([]models.SectionBox, 0)
		sec.CreatedAt, _ = time.Parse(time.RFC3339, cs)
		secIndex[sec.ID] = len(list)
		list = append(list, sec)
	}

	bRows, err := s.readDB.QueryContext(ctx, `
		SELECT b.id, b.section_id, b.page_id, b.page_number, b.x, b.y, b.width, b.height, b.box_role, b.reading_order
		FROM section_boxes b
		JOIN sections s ON s.id = b.section_id
		WHERE s.edition_id = ?
		ORDER BY b.reading_order ASC`, editionID)
	if err != nil {
		return list, nil
	}
	defer bRows.Close()
	for bRows.Next() {
		var bx models.SectionBox
		if err := bRows.Scan(&bx.ID, &bx.SectionID, &bx.PageID, &bx.PageNumber, &bx.X, &bx.Y, &bx.Width, &bx.Height, &bx.BoxRole, &bx.ReadingOrder); err == nil {
			if idx, ok := secIndex[bx.SectionID]; ok {
				list[idx].Boxes = append(list[idx].Boxes, bx)
			}
		}
	}
	return list, nil
}

func (s *Store) GetSectionBySlugOrID(ctx context.Context, tenantID, editionSlugOrID, sectionSlugOrID string) (models.Section, models.Edition, models.Page, error) {
	var sec models.Section
	var ed models.Edition
	var pg models.Page
	var cs, ecs string
	var imp, byp int

	query := `
		SELECT s.id, s.tenant_id, s.edition_id, e.slug, e.title, e.edition_date, s.primary_page_id, s.page_number, s.slug, s.headline, s.subheadline, s.category, s.body_unicode, s.summary, s.views, s.shares, s.created_at,
		       e.id, e.publication_id, e.status, e.is_important, e.bypass_cutoff, e.page_count, e.cover_url, e.created_at,
		       p.id, p.width, p.height, p.image_url, p.thumb_url
		FROM sections s
		JOIN editions e ON e.id = s.edition_id
		JOIN pages p ON p.id = s.primary_page_id
		WHERE s.tenant_id = ? AND (s.slug = ? OR s.id = ?)`
	args := []any{tenantID, sectionSlugOrID, sectionSlugOrID}
	if editionSlugOrID != "" {
		query += ` AND (e.slug = ? OR e.id = ?)`
		args = append(args, editionSlugOrID, editionSlugOrID)
	}
	query += ` LIMIT 1`

	err := s.readDB.QueryRowContext(ctx, query, args...).Scan(
		&sec.ID, &sec.TenantID, &sec.EditionID, &sec.EditionSlug, &sec.EditionTitle, &sec.EditionDate,
		&sec.PrimaryPageID, &sec.PageNumber, &sec.Slug, &sec.Headline, &sec.Subheadline, &sec.Category,
		&sec.BodyUnicode, &sec.Summary, &sec.Views, &sec.Shares, &cs,
		&ed.ID, &ed.PublicationID, &ed.Status, &imp, &byp, &ed.PageCount, &ed.CoverURL, &ecs,
		&pg.ID, &pg.Width, &pg.Height, &pg.ImageURL, &pg.ThumbURL,
	)
	if err != nil {
		return sec, ed, pg, err
	}
	sec.CreatedAt, _ = time.Parse(time.RFC3339, cs)
	ed.TenantID = tenantID
	ed.Slug = sec.EditionSlug
	ed.Title = sec.EditionTitle
	ed.EditionDate = sec.EditionDate
	ed.IsImportant = imp == 1
	ed.BypassCutoff = byp == 1
	ed.CreatedAt, _ = time.Parse(time.RFC3339, ecs)
	pg.TenantID = tenantID
	pg.EditionID = ed.ID
	pg.PageNumber = sec.PageNumber

	bRows, err := s.readDB.QueryContext(ctx, `
		SELECT id, section_id, page_id, page_number, x, y, width, height, box_role, reading_order
		FROM section_boxes WHERE section_id = ? ORDER BY reading_order ASC`, sec.ID)
	if err == nil {
		defer bRows.Close()
		for bRows.Next() {
			var bx models.SectionBox
			if err := bRows.Scan(&bx.ID, &bx.SectionID, &bx.PageID, &bx.PageNumber, &bx.X, &bx.Y, &bx.Width, &bx.Height, &bx.BoxRole, &bx.ReadingOrder); err == nil {
				sec.Boxes = append(sec.Boxes, bx)
			}
		}
	}
	return sec, ed, pg, nil
}

func (s *Store) UpsertSection(ctx context.Context, sec *models.Section) error {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if sec.ID == "" {
		sec.ID = NewID()
		if sec.CreatedAt.IsZero() {
			sec.CreatedAt = time.Now().UTC()
		}
		if sec.Slug == "" {
			sec.Slug = fmt.Sprintf("p%d-%s", sec.PageNumber, sec.ID[:8])
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sections (id, tenant_id, edition_id, primary_page_id, page_number, slug, headline, subheadline, category, body_unicode, summary, views, shares, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?)`,
			sec.ID, sec.TenantID, sec.EditionID, sec.PrimaryPageID, sec.PageNumber, sec.Slug, sec.Headline, sec.Subheadline, sec.Category, sec.BodyUnicode, sec.Summary, sec.CreatedAt.Format(time.RFC3339),
		); err != nil {
			return err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `
			UPDATE sections SET headline=?, subheadline=?, category=?, body_unicode=?, summary=?
			WHERE id=? AND tenant_id=?`,
			sec.Headline, sec.Subheadline, sec.Category, sec.BodyUnicode, sec.Summary, sec.ID, sec.TenantID,
		); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM section_boxes WHERE section_id=?`, sec.ID); err != nil {
			return err
		}
	}

	for i := range sec.Boxes {
		bx := &sec.Boxes[i]
		if bx.ID == "" {
			bx.ID = NewID()
		}
		bx.SectionID = sec.ID
		if bx.ReadingOrder <= 0 {
			bx.ReadingOrder = i + 1
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO section_boxes (id, section_id, page_id, page_number, x, y, width, height, box_role, reading_order)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			bx.ID, bx.SectionID, bx.PageID, bx.PageNumber, bx.X, bx.Y, bx.Width, bx.Height, bx.BoxRole, bx.ReadingOrder,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *Store) MergeSections(ctx context.Context, tenantID, primaryID, secondaryID string) error {
	if primaryID == secondaryID {
		return errors.New("cannot merge section with itself")
	}
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var sec2Body string
	if err := tx.QueryRowContext(ctx, `SELECT body_unicode FROM sections WHERE id=? AND tenant_id=?`, secondaryID, tenantID).Scan(&sec2Body); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE sections SET body_unicode = TRIM(body_unicode || char(10) || char(10) || ?)
		WHERE id = ? AND tenant_id = ?`, sec2Body, primaryID, tenantID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE section_boxes SET section_id = ?, reading_order = reading_order + 50
		WHERE section_id = ?`, primaryID, secondaryID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sections WHERE id = ? AND tenant_id = ?`, secondaryID, tenantID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteSection(ctx context.Context, tenantID, id string) error {
	_, err := s.writeDB.ExecContext(ctx, `DELETE FROM sections WHERE id=? AND tenant_id=?`, id, tenantID)
	return err
}

func (s *Store) UpdateEditionMeta(ctx context.Context, tenantID, id, status string, isImportant, bypassCutoff bool) error {
	imp := 0
	if isImportant {
		imp = 1
	}
	byp := 0
	if bypassCutoff {
		byp = 1
	}
	_, err := s.writeDB.ExecContext(ctx, `UPDATE editions SET status=?, is_important=?, bypass_cutoff=? WHERE id=? AND tenant_id=?`, status, imp, byp, id, tenantID)
	return err
}

func (s *Store) DeleteEdition(ctx context.Context, tenantID, id string) error {
	_, err := s.writeDB.ExecContext(ctx, `DELETE FROM editions WHERE id=? AND tenant_id=?`, id, tenantID)
	return err
}

// --- Full-Archive Search (FTS5 with Safe Query Sanitizer) ---

func (s *Store) SearchArchive(ctx context.Context, tenantID, rawQuery string, maxVisibleDate ...string) ([]models.SearchResult, error) {
	q := strings.TrimSpace(rawQuery)
	if q == "" {
		return nil, nil
	}
	maxDate := "9999-12-31"
	if len(maxVisibleDate) > 0 && maxVisibleDate[0] != "" {
		maxDate = maxVisibleDate[0]
	}

	if s.hasFTS5 {
		tokens := strings.Fields(strings.NewReplacer(`"`, "", `'`, "", `*`, "", `:`, "", `(`, "", `)`, "").Replace(q))
		if len(tokens) > 0 {
			for i := range tokens {
				tokens[i] = `"` + tokens[i] + `"*`
			}
			ftsExpr := strings.Join(tokens, " AND ")
			rows, err := s.readDB.QueryContext(ctx, `
				SELECT s.id, s.slug, e.slug, e.title, e.edition_date, s.page_number, s.headline, s.category,
				       snippet(sections_fts, 3, '[[MARK]]', '[[/MARK]]', '…', 24)
				FROM sections_fts
				JOIN sections s ON s.id = sections_fts.section_id
				JOIN editions e ON e.id = s.edition_id
				WHERE sections_fts MATCH ? AND sections_fts.tenant_id = ? AND e.status = 'published' AND (e.bypass_cutoff = 1 OR e.edition_date <= ?)
				ORDER BY rank LIMIT 30`, ftsExpr, tenantID, maxDate)
			if err == nil {
				defer rows.Close()
				var out []models.SearchResult
				markReplacer := strings.NewReplacer("[[MARK]]", "<mark>", "[[/MARK]]", "</mark>")
				for rows.Next() {
					var r models.SearchResult
					if err := rows.Scan(&r.SectionID, &r.SectionSlug, &r.EditionSlug, &r.EditionTitle, &r.EditionDate, &r.PageNumber, &r.Headline, &r.Category, &r.Snippet); err == nil {
						r.Snippet = markReplacer.Replace(html.EscapeString(r.Snippet))
						out = append(out, r)
					}
				}
				return out, nil
			}
		}
	}

	// Fallback LIKE search
	like := "%" + q + "%"
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT s.id, s.slug, e.slug, e.title, e.edition_date, s.page_number, s.headline, s.category, s.summary
		FROM sections s
		JOIN editions e ON e.id = s.edition_id
		WHERE s.tenant_id = ? AND e.status = 'published' AND (e.bypass_cutoff = 1 OR e.edition_date <= ?) AND (s.headline LIKE ? OR s.body_unicode LIKE ?)
		ORDER BY e.edition_date DESC LIMIT 30`, tenantID, maxDate, like, like)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.SearchResult
	for rows.Next() {
		var r models.SearchResult
		if err := rows.Scan(&r.SectionID, &r.SectionSlug, &r.EditionSlug, &r.EditionTitle, &r.EditionDate, &r.PageNumber, &r.Headline, &r.Category, &r.Snippet); err == nil {
			out = append(out, r)
		}
	}
	return out, nil
}

// --- Direct Sponsor Ad Banners & eBilling Invoices ---

func (s *Store) ListAds(ctx context.Context, tenantID string, activeOnly bool) ([]models.AdBanner, error) {
	q := `SELECT id, tenant_id, title, placement, image_url, target_url, sponsor_name, is_active, impressions, clicks, created_at FROM ad_banners WHERE tenant_id = ?`
	if activeOnly {
		q += ` AND is_active = 1`
	}
	q += ` ORDER BY created_at DESC`
	rows, err := s.readDB.QueryContext(ctx, q, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.AdBanner
	for rows.Next() {
		var a models.AdBanner
		var act int
		var cs string
		if err := rows.Scan(&a.ID, &a.TenantID, &a.Title, &a.Placement, &a.ImageURL, &a.TargetURL, &a.SponsorName, &act, &a.Impressions, &a.Clicks, &cs); err == nil {
			a.IsActive = act == 1
			a.CreatedAt, _ = time.Parse(time.RFC3339, cs)
			out = append(out, a)
		}
	}
	return out, nil
}

func (s *Store) CreateAd(ctx context.Context, a *models.AdBanner) error {
	if a.ID == "" {
		a.ID = NewID()
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	act := 0
	if a.IsActive {
		act = 1
	}
	_, err := s.writeDB.ExecContext(ctx, `
		INSERT INTO ad_banners (id, tenant_id, title, placement, image_url, target_url, sponsor_name, is_active, impressions, clicks, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?)`,
		a.ID, a.TenantID, a.Title, a.Placement, a.ImageURL, a.TargetURL, a.SponsorName, act, a.CreatedAt.Format(time.RFC3339),
	)
	return err
}

func (s *Store) DeleteAd(ctx context.Context, tenantID, id string) error {
	_, err := s.writeDB.ExecContext(ctx, `DELETE FROM ad_banners WHERE id=? AND tenant_id=?`, id, tenantID)
	return err
}

func (s *Store) ListInvoices(ctx context.Context, tenantID string) ([]models.Invoice, error) {
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT id, tenant_id, invoice_number, client_name, client_address, client_tax_id, issue_date, due_date, currency, tax_percent, subtotal, tax_amount, total_amount, notes, status, items_json, created_at
		FROM invoices WHERE tenant_id = ? ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Invoice
	for rows.Next() {
		var inv models.Invoice
		var itemsJSON, cs string
		if err := rows.Scan(&inv.ID, &inv.TenantID, &inv.InvoiceNumber, &inv.ClientName, &inv.ClientAddress, &inv.ClientTaxID, &inv.IssueDate, &inv.DueDate, &inv.Currency, &inv.TaxPercent, &inv.Subtotal, &inv.TaxAmount, &inv.TotalAmount, &inv.Notes, &inv.Status, &itemsJSON, &cs); err == nil {
			_ = json.Unmarshal([]byte(itemsJSON), &inv.Items)
			inv.CreatedAt, _ = time.Parse(time.RFC3339, cs)
			out = append(out, inv)
		}
	}
	return out, nil
}

func (s *Store) CreateInvoice(ctx context.Context, inv *models.Invoice) error {
	if inv.ID == "" {
		inv.ID = NewID()
	}
	if inv.CreatedAt.IsZero() {
		inv.CreatedAt = time.Now().UTC()
	}
	var sub float64
	for i := range inv.Items {
		inv.Items[i].Amount = inv.Items[i].Quantity * inv.Items[i].UnitPrice
		sub += inv.Items[i].Amount
	}
	inv.Subtotal = sub
	inv.TaxAmount = (sub * inv.TaxPercent) / 100.0
	inv.TotalAmount = inv.Subtotal + inv.TaxAmount
	itemsB, _ := json.Marshal(inv.Items)

	_, err := s.writeDB.ExecContext(ctx, `
		INSERT INTO invoices (id, tenant_id, invoice_number, client_name, client_address, client_tax_id, issue_date, due_date, currency, tax_percent, subtotal, tax_amount, total_amount, notes, status, items_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		inv.ID, inv.TenantID, inv.InvoiceNumber, inv.ClientName, inv.ClientAddress, inv.ClientTaxID,
		inv.IssueDate, inv.DueDate, inv.Currency, inv.TaxPercent, inv.Subtotal, inv.TaxAmount, inv.TotalAmount,
		inv.Notes, inv.Status, string(itemsB), inv.CreatedAt.Format(time.RFC3339),
	)
	return err
}

// --- Phase-2 Pre-Wired Comments & Moderation ---

func (s *Store) ListComments(ctx context.Context, tenantID, sectionID string, includePending bool) ([]models.SectionComment, error) {
	q := `SELECT id, tenant_id, section_id, user_id, author_name, content, status, created_at FROM section_comments WHERE tenant_id = ?`
	args := []any{tenantID}
	if sectionID != "" {
		q += ` AND section_id = ?`
		args = append(args, sectionID)
	}
	if !includePending {
		q += ` AND status = 'approved'`
	}
	q += ` ORDER BY created_at DESC LIMIT 100`

	rows, err := s.readDB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.SectionComment
	for rows.Next() {
		var c models.SectionComment
		var cs string
		if err := rows.Scan(&c.ID, &c.TenantID, &c.SectionID, &c.UserID, &c.AuthorName, &c.Content, &c.Status, &cs); err == nil {
			c.CreatedAt, _ = time.Parse(time.RFC3339, cs)
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *Store) CreateComment(ctx context.Context, c *models.SectionComment) error {
	if c.ID == "" {
		c.ID = NewID()
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = time.Now().UTC()
	}
	_, err := s.writeDB.ExecContext(ctx, `
		INSERT INTO section_comments (id, tenant_id, section_id, user_id, author_name, content, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.TenantID, c.SectionID, c.UserID, c.AuthorName, c.Content, c.Status, c.CreatedAt.Format(time.RFC3339),
	)
	return err
}

func (s *Store) ModerateComment(ctx context.Context, tenantID, id, status string) error {
	_, err := s.writeDB.ExecContext(ctx, `UPDATE section_comments SET status=? WHERE id=? AND tenant_id=?`, status, id, tenantID)
	return err
}

// --- Platform Stats ---

func (s *Store) GetPlatformStats(ctx context.Context) (map[string]int64, error) {
	stats := map[string]int64{}
	queries := map[string]string{
		"tenants":  `SELECT COUNT(*) FROM tenants`,
		"users":    `SELECT COUNT(*) FROM users`,
		"editions": `SELECT COUNT(*) FROM editions`,
		"pages":    `SELECT COUNT(*) FROM pages`,
		"sections": `SELECT COUNT(*) FROM sections`,
		"views":    `SELECT COALESCE(SUM(views), 0) FROM editions`,
		"shares":   `SELECT COALESCE(SUM(shares), 0) FROM sections`,
	}
	for k, q := range queries {
		var v int64
		_ = s.readDB.QueryRowContext(ctx, q).Scan(&v)
		stats[k] = v
	}
	return stats, nil
}

// ListAllRegisteredUsers returns all registered user accounts across all tenants (never including password hashes).
func (s *Store) ListAllRegisteredUsers(ctx context.Context, tenantID string) ([]models.RegisteredUserRecord, error) {
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT u.id, u.tenant_id, COALESCE(t.name, 'Platform'), COALESCE(t.slug, ''), u.username, u.email, u.full_name, u.role, u.created_at
		FROM users u
		LEFT JOIN tenants t ON t.id = u.tenant_id
		WHERE (? = '' OR u.tenant_id = ?)
		ORDER BY u.created_at DESC`, tenantID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.RegisteredUserRecord, 0)
	for rows.Next() {
		var u models.RegisteredUserRecord
		var cs string
		if err := rows.Scan(&u.ID, &u.TenantID, &u.TenantName, &u.TenantSlug, &u.Username, &u.Email, &u.FullName, &u.Role, &cs); err != nil {
			return nil, err
		}
		u.CreatedAt, _ = time.Parse(time.RFC3339, cs)
		out = append(out, u)
	}
	return out, nil
}

// ConvertExistingNudiSections upgrades any previously uploaded Nudi/Baraha ASCII sections in the DB
// to clean Unicode Kannada and automatically refreshes the FTS5 search index via SQLite triggers.
func (s *Store) ConvertExistingNudiSections(ctx context.Context) int {
	rows, err := s.readDB.QueryContext(ctx, `SELECT id, headline, subheadline, body_unicode FROM sections`)
	if err != nil {
		return 0
	}
	type item struct {
		id, h, sh, b string
	}
	var toUpdate []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.h, &it.sh, &it.b); err == nil {
			if pdf.IsLikelyNudi(it.h) || pdf.IsLikelyNudi(it.b) {
				toUpdate = append(toUpdate, it)
			}
		}
	}
	_ = rows.Close()
	if len(toUpdate) == 0 {
		return 0
	}

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return 0
	}
	defer tx.Rollback()

	converted := 0
	for _, it := range toUpdate {
		newH := strings.ReplaceAll(pdf.NormalizeArticleText(it.h, true), "\n\n", " ")
		newSH := strings.ReplaceAll(pdf.NormalizeArticleText(it.sh, true), "\n\n", " ")
		newB := pdf.NormalizeArticleText(it.b, true)
		newSum := pdf.Summarize(newB, 210)
		newCat := pdf.InferCategory(newH, newB)
		if _, err := tx.ExecContext(ctx, `
			UPDATE sections SET headline=?, subheadline=?, body_unicode=?, summary=?, category=?
			WHERE id=?`,
			newH, newSH, newB, newSum, newCat, it.id,
		); err == nil {
			converted++
		}
	}
	_ = tx.Commit()
	return converted
}

// --- WhatsApp Authorized Senders & Ingest Audit Logs ---

func normalizeDigitsE164(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	d := strings.TrimLeft(b.String(), "0")
	if len(d) == 10 && d[0] >= '6' && d[0] <= '9' {
		return "91" + d
	}
	return d
}

func (s *Store) CreateWhatsAppSender(ctx context.Context, ws *models.WhatsAppSender) error {
	if ws.ID == "" {
		ws.ID = NewID()
	}
	if ws.CreatedAt.IsZero() {
		ws.CreatedAt = time.Now().UTC()
	}
	ws.PhoneE164 = normalizeDigitsE164(ws.PhoneE164)
	if len(ws.PhoneE164) < 7 {
		return errors.New("valid phone number with country code required (e.g. +91 9876543210)")
	}
	if ws.DefaultStatus != "draft" {
		ws.DefaultStatus = "published"
	}
	rep := 0
	if ws.ReplaceSameDate {
		rep = 1
	}
	act := 0
	if ws.IsActive {
		act = 1
	}
	_, err := s.writeDB.ExecContext(ctx, `
		INSERT INTO whatsapp_senders (id, tenant_id, phone_e164, label, publication_id, default_status, replace_same_date, is_active, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ws.ID, ws.TenantID, ws.PhoneE164, strings.TrimSpace(ws.Label), ws.PublicationID,
		ws.DefaultStatus, rep, act, ws.CreatedAt.Format(time.RFC3339),
	)
	return err
}

func (s *Store) ListWhatsAppSenders(ctx context.Context, tenantID string) ([]models.WhatsAppSender, error) {
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT ws.id, ws.tenant_id, ws.phone_e164, ws.label, ws.publication_id, COALESCE(p.name, ''), ws.default_status, ws.replace_same_date, ws.is_active, ws.created_at
		FROM whatsapp_senders ws
		LEFT JOIN publications p ON p.id = ws.publication_id
		WHERE ws.tenant_id = ?
		ORDER BY ws.created_at ASC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.WhatsAppSender, 0)
	for rows.Next() {
		var ws models.WhatsAppSender
		var rep, act int
		var cs string
		if err := rows.Scan(&ws.ID, &ws.TenantID, &ws.PhoneE164, &ws.Label, &ws.PublicationID, &ws.PublicationName, &ws.DefaultStatus, &rep, &act, &cs); err == nil {
			ws.ReplaceSameDate = rep == 1
			ws.IsActive = act == 1
			ws.CreatedAt, _ = time.Parse(time.RFC3339, cs)
			out = append(out, ws)
		}
	}
	return out, nil
}

func (s *Store) FindActiveWhatsAppSenderByPhone(ctx context.Context, phoneE164 string) (models.WhatsAppSender, error) {
	norm := normalizeDigitsE164(phoneE164)
	var ws models.WhatsAppSender
	var rep, act int
	var cs string
	err := s.readDB.QueryRowContext(ctx, `
		SELECT id, tenant_id, phone_e164, label, publication_id, default_status, replace_same_date, is_active, created_at
		FROM whatsapp_senders
		WHERE phone_e164 = ? AND is_active = 1
		LIMIT 1`, norm).Scan(
		&ws.ID, &ws.TenantID, &ws.PhoneE164, &ws.Label, &ws.PublicationID, &ws.DefaultStatus, &rep, &act, &cs,
	)
	if err != nil {
		return ws, err
	}
	ws.ReplaceSameDate = rep == 1
	ws.IsActive = act == 1
	ws.CreatedAt, _ = time.Parse(time.RFC3339, cs)
	return ws, nil
}

func (s *Store) DeleteWhatsAppSender(ctx context.Context, tenantID, id string) error {
	_, err := s.writeDB.ExecContext(ctx, `DELETE FROM whatsapp_senders WHERE id = ? AND tenant_id = ?`, id, tenantID)
	return err
}

func (s *Store) HasProcessedWhatsAppMsg(ctx context.Context, providerMsgID string) bool {
	if strings.TrimSpace(providerMsgID) == "" {
		return false
	}
	var count int
	_ = s.readDB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM whatsapp_ingest_logs
		WHERE provider_msg_id = ? AND status IN ('published', 'scheduled', 'draft')`, providerMsgID).Scan(&count)
	return count > 0
}

func (s *Store) CreateWhatsAppIngestLog(ctx context.Context, entry *models.WhatsAppIngestLog) error {
	if entry.ID == "" {
		entry.ID = NewID()
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
	_, err := s.writeDB.ExecContext(ctx, `
		INSERT INTO whatsapp_ingest_logs (id, tenant_id, provider_msg_id, sender_phone, caption, filename, edition_date, edition_id, edition_slug, pages_count, sections_count, status, error_msg, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		entry.ID, entry.TenantID, entry.ProviderMsgID, entry.SenderPhone, entry.Caption, entry.Filename,
		entry.EditionDate, entry.EditionID, entry.EditionSlug, entry.PagesCount, entry.SectionsCount,
		entry.Status, entry.ErrorMsg, entry.CreatedAt.Format(time.RFC3339),
	)
	return err
}

func (s *Store) ListWhatsAppIngestLogs(ctx context.Context, tenantID string) ([]models.WhatsAppIngestLog, error) {
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT id, tenant_id, provider_msg_id, sender_phone, caption, filename, edition_date, edition_id, edition_slug, pages_count, sections_count, status, error_msg, created_at
		FROM whatsapp_ingest_logs
		WHERE tenant_id = ? OR tenant_id = ''
		ORDER BY created_at DESC LIMIT 40`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.WhatsAppIngestLog, 0)
	for rows.Next() {
		var l models.WhatsAppIngestLog
		var cs string
		if err := rows.Scan(&l.ID, &l.TenantID, &l.ProviderMsgID, &l.SenderPhone, &l.Caption, &l.Filename, &l.EditionDate, &l.EditionID, &l.EditionSlug, &l.PagesCount, &l.SectionsCount, &l.Status, &l.ErrorMsg, &cs); err == nil {
			l.CreatedAt, _ = time.Parse(time.RFC3339, cs)
			out = append(out, l)
		}
	}
	return out, nil
}

// --- Traffic & User Activity Analytics Queries + Retention Reaper ---

func (s *Store) sumTrafficWindow(ctx context.Context, tenantID, sinceDate string) models.DailyTrafficRow {
	var r models.DailyTrafficRow
	r.DayDate = sinceDate
	_ = s.readDB.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(unique_visitors), 0),
			COALESCE(SUM(page_views), 0),
			COALESCE(SUM(story_reads), 0),
			COALESCE(SUM(whatsapp_shares), 0),
			COALESCE(SUM(pdf_downloads), 0),
			COALESCE(SUM(search_queries), 0),
			COALESCE(SUM(ad_clicks), 0),
			COALESCE(SUM(mobile_views), 0),
			COALESCE(SUM(desktop_views), 0),
			COALESCE(SUM(tablet_views), 0),
			COALESCE(SUM(source_direct), 0),
			COALESCE(SUM(source_whatsapp), 0),
			COALESCE(SUM(source_search), 0),
			COALESCE(SUM(source_social), 0),
			COALESCE(SUM(source_referral), 0),
			COALESCE(SUM(total_read_seconds), 0)
		FROM analytics_daily
		WHERE (? = '' OR tenant_id = ?) AND (? = '' OR day_date >= ?)`, tenantID, tenantID, sinceDate, sinceDate).Scan(
		&r.UniqueVisitors, &r.PageViews, &r.StoryReads, &r.WhatsAppShares,
		&r.PDFDownloads, &r.SearchQueries, &r.AdClicks,
		&r.MobileViews, &r.DesktopViews, &r.TabletViews,
		&r.SourceDirect, &r.SourceWhatsApp, &r.SourceSearch, &r.SourceSocial, &r.SourceReferral,
		&r.TotalReadSeconds,
	)
	return r
}

func (s *Store) GetPlatformTrafficOverview(ctx context.Context, nowLocal time.Time) (models.TenantTrafficOverview, error) {
	return s.getTrafficOverview(ctx, "", nowLocal)
}

func (s *Store) GetTenantTrafficOverview(ctx context.Context, tenantID string, nowLocal time.Time) (models.TenantTrafficOverview, error) {
	return s.getTrafficOverview(ctx, tenantID, nowLocal)
}

func (s *Store) countLiveVisitorsDB(ctx context.Context, tenantID string) int64 {
	sinceISO := time.Now().UTC().Add(-5 * time.Minute).Format(time.RFC3339)
	var n int64
	_ = s.readDB.QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT visitor_hash)
		FROM analytics_events
		WHERE (? = '' OR tenant_id = ?) AND visitor_hash != '' AND created_at >= ?`,
		tenantID, tenantID, sinceISO,
	).Scan(&n)
	return n
}

func (s *Store) CountLiveVisitors(ctx context.Context, tenantID string) int64 {
	memN := s.countLiveVisitorsMemory(tenantID)
	dbN := s.countLiveVisitorsDB(ctx, tenantID)
	if dbN > memN {
		return dbN
	}
	return memN
}

func (s *Store) GetReaderStats(ctx context.Context, tenantID string) models.ReaderStats {
	all := s.sumTrafficWindow(ctx, tenantID, "")
	live := s.CountLiveVisitors(ctx, tenantID)
	if live < 1 && all.UniqueVisitors > 0 {
		// Fallback minimum 1 when a human reader just requested bootstrap before telemetry flush completes
		live = 1
	}
	return models.ReaderStats{
		LiveVisitors:  live,
		TotalVisitors: all.UniqueVisitors,
		TotalViews:    all.PageViews,
	}
}

func (s *Store) getTrafficOverview(ctx context.Context, tenantID string, nowLocal time.Time) (models.TenantTrafficOverview, error) {
	todayStr := nowLocal.Format("2006-01-02")
	since7 := nowLocal.AddDate(0, 0, -6).Format("2006-01-02")
	since14 := nowLocal.AddDate(0, 0, -13).Format("2006-01-02")
	since30 := nowLocal.AddDate(0, 0, -29).Format("2006-01-02")

	out := models.TenantTrafficOverview{
		LiveVisitors: s.CountLiveVisitors(ctx, tenantID),
		Today:        s.sumTrafficWindow(ctx, tenantID, todayStr),
		Last7Days:    s.sumTrafficWindow(ctx, tenantID, since7),
		Last30Days:   s.sumTrafficWindow(ctx, tenantID, since30),
		AllTime:      s.sumTrafficWindow(ctx, tenantID, ""),
		DailySeries:  make([]models.DailyTrafficRow, 0, 14),
		TopStories:   make([]models.TopStoryStat, 0, 15),
		RecentEvents: make([]models.ActivityEvent, 0, 120),
	}

	byDay := make(map[string]models.DailyTrafficRow)
	if rows, err := s.readDB.QueryContext(ctx, `
		SELECT day_date,
			COALESCE(SUM(unique_visitors), 0), COALESCE(SUM(page_views), 0), COALESCE(SUM(story_reads), 0),
			COALESCE(SUM(whatsapp_shares), 0), COALESCE(SUM(pdf_downloads), 0), COALESCE(SUM(search_queries), 0),
			COALESCE(SUM(ad_clicks), 0), COALESCE(SUM(mobile_views), 0), COALESCE(SUM(desktop_views), 0),
			COALESCE(SUM(tablet_views), 0), COALESCE(SUM(source_direct), 0), COALESCE(SUM(source_whatsapp), 0),
			COALESCE(SUM(source_search), 0), COALESCE(SUM(source_social), 0), COALESCE(SUM(source_referral), 0),
			COALESCE(SUM(total_read_seconds), 0)
		FROM analytics_daily
		WHERE (? = '' OR tenant_id = ?) AND day_date >= ?
		GROUP BY day_date
		ORDER BY day_date ASC`, tenantID, tenantID, since14); err == nil {
		for rows.Next() {
			var d models.DailyTrafficRow
			if rows.Scan(&d.DayDate, &d.UniqueVisitors, &d.PageViews, &d.StoryReads, &d.WhatsAppShares, &d.PDFDownloads, &d.SearchQueries, &d.AdClicks,
				&d.MobileViews, &d.DesktopViews, &d.TabletViews, &d.SourceDirect, &d.SourceWhatsApp, &d.SourceSearch, &d.SourceSocial, &d.SourceReferral, &d.TotalReadSeconds) == nil {
				byDay[d.DayDate] = d
			}
		}
		_ = rows.Close()
	}
	for i := 13; i >= 0; i-- {
		day := nowLocal.AddDate(0, 0, -i).Format("2006-01-02")
		if row, ok := byDay[day]; ok {
			out.DailySeries = append(out.DailySeries, row)
		} else {
			out.DailySeries = append(out.DailySeries, models.DailyTrafficRow{DayDate: day})
		}
	}

	if sRows, err := s.readDB.QueryContext(ctx, `
		SELECT s.id, s.slug, e.slug, e.edition_date, s.page_number, s.headline, s.category, s.views, s.shares
		FROM sections s
		JOIN editions e ON e.id = s.edition_id
		WHERE (? = '' OR s.tenant_id = ?) AND (s.views > 0 OR s.shares > 0)
		ORDER BY (s.views + s.shares * 3) DESC, s.created_at DESC
		LIMIT 15`, tenantID, tenantID); err == nil {
		for sRows.Next() {
			var ts models.TopStoryStat
			if sRows.Scan(&ts.SectionID, &ts.SectionSlug, &ts.EditionSlug, &ts.EditionDate, &ts.PageNumber, &ts.Headline, &ts.Category, &ts.Views, &ts.Shares) == nil {
				out.TopStories = append(out.TopStories, ts)
			}
		}
		_ = sRows.Close()
	}

	evLimit := 60
	if tenantID == "" {
		evLimit = 120
	}
	if eRows, err := s.readDB.QueryContext(ctx, `
		SELECT id, tenant_id, event_type, edition_id, section_id, page_number, meta_label, device_type, traffic_source, visitor_hash, duration_sec, created_at
		FROM analytics_events
		WHERE (? = '' OR tenant_id = ?)
		ORDER BY created_at DESC
		LIMIT ?`, tenantID, tenantID, evLimit); err == nil {
		for eRows.Next() {
			var ev models.ActivityEvent
			var cs string
			if eRows.Scan(&ev.ID, &ev.TenantID, &ev.EventType, &ev.EditionID, &ev.SectionID, &ev.PageNumber, &ev.MetaLabel, &ev.DeviceType, &ev.TrafficSource, &ev.VisitorHash, &ev.DurationSec, &cs) == nil {
				ev.CreatedAt, _ = time.Parse(time.RFC3339, cs)
				out.RecentEvents = append(out.RecentEvents, ev)
			}
		}
		_ = eRows.Close()
	}

	return out, nil
}

func (s *Store) ListDailyTrafficForExport(ctx context.Context, tenantID string) ([]models.DailyTrafficExportRow, error) {
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT d.tenant_id, COALESCE(t.name, ''), COALESCE(t.slug, ''), d.day_date,
			d.unique_visitors, d.page_views, d.story_reads, d.whatsapp_shares, d.pdf_downloads, d.search_queries, d.ad_clicks,
			d.mobile_views, d.desktop_views, d.tablet_views, d.source_direct, d.source_whatsapp, d.source_search, d.source_social, d.source_referral, d.total_read_seconds
		FROM analytics_daily d
		LEFT JOIN tenants t ON t.id = d.tenant_id
		WHERE (? = '' OR d.tenant_id = ?)
		ORDER BY d.day_date DESC, t.name ASC`, tenantID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.DailyTrafficExportRow, 0)
	for rows.Next() {
		var r models.DailyTrafficExportRow
		if err := rows.Scan(&r.TenantID, &r.TenantName, &r.TenantSlug, &r.DayDate,
			&r.UniqueVisitors, &r.PageViews, &r.StoryReads, &r.WhatsAppShares, &r.PDFDownloads, &r.SearchQueries, &r.AdClicks,
			&r.MobileViews, &r.DesktopViews, &r.TabletViews, &r.SourceDirect, &r.SourceWhatsApp, &r.SourceSearch, &r.SourceSocial, &r.SourceReferral, &r.TotalReadSeconds); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *Store) ListActivityEventsForExport(ctx context.Context, tenantID string, limit int) ([]models.ActivityEventExportRow, error) {
	if limit <= 0 || limit > 5000 {
		limit = 2000
	}
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT COALESCE(t.name, ''), COALESCE(t.slug, ''),
			e.id, e.tenant_id, e.event_type, e.edition_id, e.section_id, e.page_number, e.meta_label, e.device_type, e.traffic_source, e.visitor_hash, e.duration_sec, e.created_at
		FROM analytics_events e
		LEFT JOIN tenants t ON t.id = e.tenant_id
		WHERE (? = '' OR e.tenant_id = ?)
		ORDER BY e.created_at DESC
		LIMIT ?`, tenantID, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.ActivityEventExportRow, 0)
	for rows.Next() {
		var r models.ActivityEventExportRow
		var cs string
		if err := rows.Scan(&r.TenantName, &r.TenantSlug,
			&r.ID, &r.TenantID, &r.EventType, &r.EditionID, &r.SectionID, &r.PageNumber, &r.MetaLabel, &r.DeviceType, &r.TrafficSource, &r.VisitorHash, &r.DurationSec, &cs); err != nil {
			return nil, err
		}
		r.CreatedAt, _ = time.Parse(time.RFC3339, cs)
		out = append(out, r)
	}
	return out, nil
}

func (s *Store) GetPlatformTrafficByTenant7d(ctx context.Context, sinceDate string) map[string]models.DailyTrafficRow {
	out := make(map[string]models.DailyTrafficRow)
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT tenant_id,
			COALESCE(SUM(unique_visitors), 0),
			COALESCE(SUM(page_views), 0),
			COALESCE(SUM(story_reads), 0),
			COALESCE(SUM(whatsapp_shares), 0)
		FROM analytics_daily
		WHERE day_date >= ?
		GROUP BY tenant_id`, sinceDate)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var tid string
		var r models.DailyTrafficRow
		if rows.Scan(&tid, &r.UniqueVisitors, &r.PageViews, &r.StoryReads, &r.WhatsAppShares) == nil {
			out[tid] = r
		}
	}
	return out
}

func (s *Store) retentionReaperLoop() {
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopBackground:
			return
		case <-ticker.C:
			_ = s.PruneExpiredEditions(context.Background(), s.storageDirRef)
		}
	}
}

// PruneExpiredEditions deletes editions older than each tenant's effective RetentionDays (>0)
// and cleans old daily visitor hashes (>45 days) to keep 30GB Free-Tier disks lean.
func (s *Store) PruneExpiredEditions(ctx context.Context, storageDir string) int {
	tenants, err := s.ListTenants(ctx)
	if err != nil {
		return 0
	}
	pruned := 0
	now := time.Now()
	for _, t := range tenants {
		days := t.Effective.RetentionDays
		if days <= 0 {
			continue
		}
		cutoffDate := now.In(t.LoadPublishLocation()).AddDate(0, 0, -days).Format("2006-01-02")
		rows, err := s.readDB.QueryContext(ctx, `SELECT id FROM editions WHERE tenant_id = ? AND edition_date < ?`, t.ID, cutoffDate)
		if err != nil {
			continue
		}
		var ids []string
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		_ = rows.Close()
		for _, id := range ids {
			if s.DeleteEdition(ctx, t.ID, id) == nil {
				if storageDir != "" {
					_ = os.RemoveAll(filepath.Join(storageDir, "pages", id))
				}
				pruned++
			}
		}
	}
	oldVisitorsCutoff := now.UTC().AddDate(0, 0, -45).Format("2006-01-02")
	_, _ = s.writeDB.ExecContext(ctx, `DELETE FROM analytics_visitors WHERE day_date < ?`, oldVisitorsCutoff)
	return pruned
}
