# ee-paper — Project Agent Rules & Invariants

**ee-paper** (`c:\table\ee-paper`) is a production-grade, single-binary **Modular Go Monolith** (`~17 MB` executable, `<150 MB` working RAM) for publishing interactive digital newspapers and magazines, engineered for **1 GB RAM / 30 GB Disk Cloud Free-Tier VMs** (`e2-micro`, `t3.micro`, Oracle Always-Free `amd64`/`arm64`) with **zero CGO and zero Docker**.

## Core Architectural Invariants (Never Violate)

1. **Zero CGO & Single-Binary Packaging**:
   - Always compile Go with `CGO_ENABLED=0` using pure-Go SQLite (`modernc.org/sqlite`).
   - Frontend assets (`web/dist`) are embedded into `backend/cmd/eepaper/dist` via `//go:embed all:dist`.
2. **1 GB RAM Free-Tier Safety (`GOMEMLIMIT=450MiB`)**:
   - Keep `debug.SetMemoryLimit(cfg.MemLimitMB * 1024 * 1024)` active in `cmd/eepaper/main.go`.
   - Browser `/admin` uploads rasterize WebP and extract layout vectors client-side (`web/src/lib/pdfProcessor.ts`).
   - Headless WhatsApp PDF ingestion (`backend/internal/pdf/headless.go` + `scripts/pdf_worker.mjs`) serializes jobs through a 1-worker mutex (`headlessMu`) using pure-WASM `mupdf` + `pdfjs-dist`.
3. **SQLite `WAL` Split Pool & FTS5 Sync**:
   - Keep `writeDB` (`MaxOpenConns(1)`) separate from `readDB` (`MaxOpenConns(16)`) in `backend/internal/db/sqlite.go` to prevent `SQLITE_BUSY`.
   - Any schema change to `tenants`, `editions`, or `sections` must include an idempotent `ALTER TABLE` migration in `sqlite.go` and preserve `sections_fts` triggers.
4. **Zero-Overlap Newspaper Sectioner & Single-Story Hover**:
   - `AutoSectionPageWithLayout` (`backend/internal/pdf/sectioner.go`) must maintain **`0.0000` pairwise box overlap** across every page (`deconflictSectionBoxes`) and coalesce non-intruding multi-column stories into **1 crisp rectangle** (`coalesceNonOverlappingMultiBoxSections`).
   - Reader canvases (`web/src/components/ReplicaCanvas.tsx`, `FlipbookSpread.tsx`) must resolve pointer coordinates to **at most 1 active story** (`pickSingleSectionAtPoint`) — never attach independent CSS `:hover` rings to overlay `<div>`s.
5. **3-Tier Feature Entitlements & Cut-Off Embargo**:
   - Always evaluate client capabilities through `tenant.Effective` (`models.ResolveEffective(CeilingFeatures, ChosenFeatures)`).
   - Public endpoints (`ListEditions`, `GetEditionWithDetails`, `SearchArchive`, `handleShareClip`, `handleShareOG`, `serveSPAWithOpenGraph`) must enforce `tenant.MaxVisibleEditionDate(now)` and `tenant.IsEditionPubliclyLive(ed, now)`.
6. **Windows Build Lock Awareness**:
   - Before running `build.ps1` or `go build -o ee-paper.exe` on Windows, stop any running `ee-paper.exe` process so Windows unlocks the binary.

## Project Directory Map

- `backend/cmd/eepaper/main.go` — Entrypoint, `//go:embed`, `GOMEMLIMIT`, and On-Demand Let's Encrypt `AUTO_TLS`.
- `backend/internal/config/` — `.env` and environment loader (`config.go`).
- `backend/internal/models/` — Domain types, 3-tier `ClientFeatures`, and `PublishCutoffTime` schedule helpers.
- `backend/internal/db/` — SQLite `WAL` store, `FTS5` search, migrations (`sqlite.go`), and demo seeder (`seed.go`).
- `backend/internal/pdf/` — 5-Stage Layout-Aware Sectioner v3 (`sectioner.go`), Nudi/Baraha Kannada converter (`nudi.go`, `indic.go`), and WASM `mupdf` headless worker (`headless.go`, `scripts/pdf_worker.mjs`).
- `backend/internal/whatsapp/` — Meta Cloud API + Generic Bridge ingestion queue, E.164 phone normalizer, and smart caption/filename date parser.
- `backend/internal/clipper/` — Lazy branded WhatsApp story clipping PNG + QR compositor and `1200x630` OpenGraph card renderer.
- `backend/internal/server/` — `chi` router, tenant/auth middleware, public/admin/superadmin/webhook handlers, and dynamic OpenGraph injector.
- `web/src/` — Code-split React 19 + TypeScript + Vite + Tailwind v4 frontend (`ReaderPage.tsx`, `AdminPage.tsx`, `SuperAdminPage.tsx`).
- `docs/` — Complete user, admin, architecture, API, WhatsApp, domain, and deployment documentation.
