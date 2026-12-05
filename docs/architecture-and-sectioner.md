# System Architecture & Zero-Overlap Sectioner v3

**ee-paper** is designed from first principles around a strict engineering goal: **run a multi-tenant, high-traffic interactive newspaper SaaS inside `<150 MB` RAM on a \$0/month 1 GB RAM Cloud Free-Tier VM** without sacrificing print layout accuracy or Kannada/Indic typography.

---

## 1. High-Level Modular Monolith Architecture

```mermaid
flowchart TD
    subgraph ClientBrowser["Reader & Admin Browsers"]
        ReaderUI["Public Reader UI\n(Replica, Flipbook, Smart Text)"]
        AdminUI["Publisher Studio (/admin)\nClient-Side PDF.js WebP Rasterizer"]
        SuperUI["SuperAdmin Console (/superadmin)"]
    end

    subgraph Monolith["ee-paper Single Binary (~17 MB, GOMEMLIMIT=450MiB)"]
        Router["Chi Router + Host/Tenant Middleware + Auto-TLS"]
        OG["<1ms Dynamic OpenGraph HTML Injector"]
        Sec["5-Stage Zero-Overlap Sectioner v3\n+ Legacy Nudi/Baraha Converter"]
        Clip["Lazy Pure-Go Story Clipper + QR Compositor"]
        WA["1-Worker WhatsApp Queue\n+ Headless WASM MuPDF Worker"]
        Counters["Batched 8s View/Share/Ad Counter Flusher"]
    end

    subgraph Persistence["Local Disk (./data)"]
        SQLite["SQLite WAL + FTS5\n(1 Writer / 16 Readers)"]
        Media["Immutable Media Store\n(pages/, ads/, clips/, certs/)"]
    end

    ReaderUI --> Router
    AdminUI --> Router
    SuperUI --> Router
    Router --> OG
    Router --> Sec
    Router --> Clip
    Router --> WA
    Router --> Counters
    Sec --> SQLite
    WA --> Sec
    WA --> Media
    Clip --> Media
    Counters --> SQLite
```

---

## 2. Concurrency & Memory Engineering for 1 GB RAM VMs

1. **Split SQLite `WAL` Connection Pools (`backend/internal/db/sqlite.go`)**:
   - `writeDB` is pinned to `SetMaxOpenConns(1)` with `busy_timeout=5000` and `synchronous=NORMAL`, serializing writes cleanly with zero `SQLITE_BUSY` contention.
   - `readDB` uses `SetMaxOpenConns(16)` in `WAL` mode, allowing 16 concurrent non-blocking reader queries (`<0.3 ms` latency) even while a new edition is being written.
2. **Batched Analytics Writes**:
   - Page views, article views, WhatsApp shares, ad impressions, and ad clicks accumulate in lock-free-style in-memory maps and flush in a single transaction every **8 seconds**, keeping `GET` requests 100% read-only.
3. **Bounded Memory Ceiling (`GOMEMLIMIT=450MiB`)**:
   - Enforced in `cmd/eepaper/main.go` via `debug.SetMemoryLimit`, ensuring Go's garbage collector reclaims heap aggressively well below Linux `systemd` `MemoryMax=550M`.
4. **Lazy On-Demand Clipping & OpenGraph Rendering**:
   - Instead of pre-cropping 35+ images on every upload, story clippings (`PNG` + QR code) and `1200x630` OpenGraph cards (`JPG`) are rendered only when first shared and cached on disk.

---

## 3. 5-Stage Zero-Overlap Newspaper Sectioner v3 (`backend/internal/pdf/sectioner.go`)

Traditional XY-cut or naive PDF text-block grouping shatters Indian broadsheets into dozens of overlapping fragments whenever headlines span multiple columns, photos sit mid-story, or column grids shift mid-page (e.g., 4 columns on top, 6 columns or 2-column callouts below).

`AutoSectionPageWithLayout` solves this deterministically in `<5 ms` per page across five stages:

1. **Stage 1 — Dynamic Masthead, Running Folio & Bottom Imprint Exclusion**:
   - Automatically detects front-page masthead banners (`Y < 0.06, Width >= 0.70`), single-line RNI/registration running headers, and bottom printer/editor legal lines below full-width horizontal rules (`Y >= 0.952`), while preserving interior-page headlines starting as high as `Y = 0.020`.
2. **Stage 2 — Scanline Photo Coalescing & Enclosed Container Isolation**:
   - DTP tools (CorelDRAW, PageMaker, InDesign) often export a single newspaper photograph as 30–60 thin horizontal scanline strips. `coalescePhotos` stitches touching strips back into unified photo rectangles.
   - `extractStoryContainerBoxes` isolates true boxed features (`"ಇಂದಿನ ಒಳ್ನುಡಿ"`, `"ಇಂದಿನ ವಚನ"`, boxed court/public notices) as self-contained sections while ignoring decorative photo borders (`IoU >= 0.55`).
3. **Stage 3 — Barrier-Respecting Line & Multi-Deck Headline Assembly**:
   - Merges glyphs into lines without ever crossing vertical divider rules (`VRules`), enclosed boxes, or column gutters (`>= 1.05%`), and prevents large headlines from fusing with adjacent `12pt` body lines at the same vertical coordinate.
4. **Stage 4 — Local Y-Band Column Territory Isolation**:
   - Detects vertical column gutters inside the **local horizontal band** right below each headline (`[h.Y .. h.Y + 0.24]`), applies bounded outward margin snapping, and runs `invadesActiveUpperColumn` so mid-page stories never bleed horizontally into an upper story's continuing column.
5. **Stage 5 — 1-Box Rectangular Coalescing & Zero-Overlap Deconfliction**:
   - Partitions body text and embedded photos sub-column by sub-column in clean reading order.
   - `coalesceNonOverlappingMultiBoxSections` collapses every rectangular multi-column story into **1 single crisp `SectionBox`**, emitting `2` boxes only for genuine L-shaped wraparounds.
   - `deconflictSectionBoxes` separates all shared vertical, horizontal, and inset edges so **pairwise overlap across the entire page is `0.0000`**, paired with container-level single-story pointer hit-testing in `ReplicaCanvas.tsx`.

---

## 4. Legacy Indic (Nudi / Baraha) -> Unicode Kannada Engine (`nudi.go`, `indic.go`)

Regional Indian newspapers frequently use legacy ASCII font encodings (Nudi 01/05, Baraha, KrutiDev) where PDF glyph strings contain Latin-1 bytes (`"ªÀÄ£ÉUÀ½UÉ £ÀÄVÎzÀ ªÀÄ¼É ¤ÃgÀÄ"`) rather than Unicode codepoints:
- `IsLikelyNudi` detects Nudi/Baraha byte signatures token-by-token so mixed lines (such as `"ಪುಟ-4 Kolara Patrike, RNI 27430/75"`) convert Kannada words while keeping English words, RNI numbers, and email addresses intact.
- Repairs justified DTP kerning spaces injected before dependent matras/vattaksharas, line-wrapped subscript consonants (`ಸೂಕ್ಷ್ಮ`), arkavattu (`'ð'`) reordering (`ಕೋರ್ಟ್`, `ಮಾರ್ಚ್`), and `'ø'` (`0xF8` -> `'ೃ'`, `ಪರಿಷ್ಕೃತ`).
- Normalizes Unicode NFC + Zero-Width Joiners so `sections_fts` full-text search works seamlessly in Kannada.
