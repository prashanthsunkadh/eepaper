# ee-paper — Lightweight High-Performance Digital ePaper & Magazine Monolith

**ee-paper** is a production-grade, single-binary **Modular Go Monolith** (`~17 MB` executable, `<35 MB` idle RAM) for publishing interactive digital newspapers and magazines—engineered to run effortlessly on **1 GB RAM Cloud Free-Tier VMs** (Google Cloud `e2-micro`, AWS `t3.micro`, Oracle Always-Free `amd64`/`arm64`) or any Windows/Linux server with **zero Docker, zero CGO, and zero external database servers**.

---

## Key Capabilities

- **Single-Binary Deployment (`//go:embed`)**: Serves REST API, embedded code-split React 19 UI, static media, On-Demand Let's Encrypt `AUTO_TLS`, and `<1 ms` dynamic server-side OpenGraph meta tags from one executable.
- **5-Stage Zero-Overlap Newspaper Sectioner v3**: Combines glyph baselines, coalesced scanline photos, enclosed container boxes, divider rules, local Y-band column gutters, and deterministic boundary deconfliction (`0.0000` pairwise overlap) for crisp **single-story hover**—plus automatic **Legacy Nudi / Baraha -> Unicode Kannada** conversion.
- **WhatsApp-to-ePaper Zero-Touch Publishing**: Authorized editors simply send the dated PDF on WhatsApp (via Official Meta Cloud API or Waha/Evolution/n8n bridges); `ee-paper` renders pages via pure-WASM `mupdf`, slices stories, and replies with the live edition link in `~2.5 seconds`.
- **Per-Client Daily Release Cut-Off Embargo**: Configure morning release cut-off times per client in `/superadmin` (e.g. `05:00 Asia/Kolkata`) so night-before uploads stay scheduled until morning, with 1-click **Release Early** override in `/admin`.
- **SQLite `WAL` + `FTS5` Full-Archive Search**: Split `1-Writer / 16-Reader` pools eliminate `SQLITE_BUSY` locks while delivering instant English & Kannada archive search.
- **Viral Sharing & Publisher Monetization**: Lazy on-demand **Branded Newspaper Clippings** with scannable **QR Codes**, `1200x630` OpenGraph social cards, Direct Sponsor Ad Slots, and GST Ad eBilling/Invoicing.

---

## Quick Start (Windows & Linux)

### Build & Run on Linux (`amd64` / `arm64`)
```bash
chmod +x ./build.sh && ./build.sh
./ee-paper-linux-amd64   # or ./ee-paper-linux-arm64 on ARM64
```

### Build & Run on Windows (PowerShell)
```powershell
powershell -ExecutionPolicy Bypass -File .\build.ps1
.\ee-paper.exe
```

- **Public Reader**: `http://localhost:8080` *(Kolara Patrike edition)*
- **Publisher Admin Studio**: `http://localhost:8080/admin` (`admin` / `Admin@123`)
- **Platform Super-Admin**: `http://localhost:8080/superadmin` (`superadmin` / `SuperAdmin@123`)

---

## Documentation (`./docs`)

- **[Documentation Hub](./docs/README.md)**
- **[Getting Started & Installation](./docs/getting-started.md)**
- **[How to Use Manual (Reader, Admin Studio & Super-Admin)](./docs/how-to-use.md)**
- **[WhatsApp-to-ePaper Auto-Publish Setup](./docs/whatsapp-auto-publish.md)**
- **[Custom Domains & Cloud Free-Tier Deployment](./docs/custom-domains-and-deployment.md)**
- **[System Architecture & Auto-Sectioner v3](./docs/architecture-and-sectioner.md)**
- **[REST API, Environment & Feature Flags Reference](./docs/api-and-configuration.md)**
- **[Troubleshooting & FAQ](./docs/troubleshooting-and-faq.md)**

---

## Project Agent Rules & Skills (`./AGENTS.md` & `./.agents/skills`)

- **[AGENTS.md](./AGENTS.md)** — Core project invariants and architecture rules.
- **Skills (`./.agents/skills/`)**:
  - `eepaper-build-test` — Testing, Windows binary lock safety, and cross-OS monolith compilation.
  - `eepaper-pdf-sectioner-indic` — Zero-overlap newspaper sectioner v3 & Nudi/Baraha Kannada converter.
  - `eepaper-whatsapp-autopublish` — WhatsApp Cloud API / Bridge ingestion & smart date parser.
  - `eepaper-multitenant-domains` — Client onboarding, custom domains, `AUTO_TLS`, and release cut-off times.
  - `eepaper-sharing-monetization` — Branded WhatsApp QR clippings, OpenGraph cards, ads, and GST invoicing.
  - `eepaper-cloud-deploy-ops` — 1 GB RAM Free-Tier VM deployment, `systemd`, and SQLite `WAL` hot backups.

---

## License

`ee-paper` is licensed under the **[GNU Affero General Public License v3.0 (AGPL-3.0)](./LICENSE)** (Copyright © 2026 Prashanth Sunkadh), matching its bundled `mupdf` (`AGPL-3.0-or-later`) dependency.

