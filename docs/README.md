# ee-paper Documentation Hub

Welcome to the official documentation for **ee-paper** — the lightweight, single-binary Digital Newspaper & Magazine SaaS Monolith engineered to run within `<150 MB` RAM on **1 GB RAM / 30 GB Disk Cloud Free-Tier VMs** with zero Docker and zero external database servers.

---

## Documentation Sitemap

| Document | Audience | What You Will Learn |
| :--- | :--- | :--- |
| **[Getting Started & Quickstart](./getting-started.md)** | Developers, Evaluators | Prerequisites, local startup in 10 seconds, default demo accounts, building cross-platform binaries, and `.env` setup. |
| **[How to Use Guide (Complete User Manual)](./how-to-use.md)** | Readers, Newspaper Editors, Platform Owners | Step-by-step walkthrough of the **Public Reader Portal**, **Publisher Admin Studio (`/admin`)**, and **Platform Super-Admin Console (`/superadmin`)**. |
| **[WhatsApp-to-ePaper Auto-Publish Guide](./whatsapp-auto-publish.md)** | Publishers, DevOps | Zero-touch daily publishing by sending a dated PDF on WhatsApp (Official Meta Cloud API, Waha/Evolution/n8n Bridges, date parsing, and simulator). |
| **[Custom Domains & Cloud VM Deployment](./custom-domains-and-deployment.md)** | DevOps, SaaS Operators | White-label custom client domains (`A`/`CNAME` DNS + automatic Let's Encrypt HTTPS), `systemd` setup on GCP/AWS/Oracle Free-Tier VMs, and hot SQLite backups. |
| **[System Architecture & Auto-Sectioner v3](./architecture-and-sectioner.md)** | Engineers, Architects | Modular Go monolith internals, `1-Writer / 16-Reader` SQLite `WAL` + `FTS5`, 5-stage zero-overlap newspaper sectioner, and Nudi/Baraha -> Unicode Kannada engine. |
| **[REST API, Env & Feature Flags Reference](./api-and-configuration.md)** | Integrators, Frontend/Backend Devs | Complete endpoint reference (`/api/v1/*`), environment variables, and the 21-flag 3-tier `ClientFeatures` entitlement matrix. |
| **[Troubleshooting & FAQ](./troubleshooting-and-faq.md)** | Everyone | Solutions for Windows binary locks, night-before cut-off embargoes, Nudi font conversion, WhatsApp webhook errors, and TLS port permissions. |

---

## AI Agent Skills Included in This Repository

This repository also ships with workspace-native **Antigravity Agent Rules & Skills** under `../AGENTS.md` and `../.agents/skills/`:

- `eepaper-build-test` — Safe test execution, Windows binary lock checks, and cross-OS monolith compilation.
- `eepaper-pdf-sectioner-indic` — 5-stage zero-overlap newspaper sectioning, headless `mupdf` WASM worker, and Nudi/Baraha Kannada conversion.
- `eepaper-whatsapp-autopublish` — Meta Cloud API & generic bridge webhook ingestion, E.164 sender whitelists, and smart date parsing.
- `eepaper-multitenant-domains` — Client onboarding, white-label domain routing, `AUTO_TLS`, 3-tier feature flags, and daily release cut-off times.
- `eepaper-sharing-monetization` — Lazy branded newspaper clippings + QR codes, `<1 ms` OpenGraph cards, sponsor ads, and GST eBilling.
- `eepaper-cloud-deploy-ops` — 1 GB RAM Free-Tier Linux/Windows VM deployment, `systemd` tuning, and SQLite `WAL` hot backups.
