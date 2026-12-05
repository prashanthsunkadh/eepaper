---
name: eepaper-cloud-deploy-ops
description: >-
  Deploys, operates, backs up, and troubleshoots ee-paper on 1 GB RAM / 30 GB Disk
  Cloud Free-Tier Linux or Windows VMs. Use this skill when setting up systemd
  services, configuring swap/memory limits, running zero-downtime upgrades,
  performing hot SQLite WAL backups, or diagnosing production VM issues.
---

# Cloud Free-Tier Deployment & Operations (`ee-paper`)

## Target Infrastructure Profile

- **Supported VMs**: GCP `e2-micro` (`amd64`), AWS `t3.micro` / `t4g.micro` (`amd64` / `arm64`), Oracle Cloud Always-Free Ampere (`arm64`), or any Windows/Linux VPS with `>= 1 GB` RAM and `30 GB` SSD.
- **Service File**: `deploy/ee-paper.service` (`GOMEMLIMIT=450MiB`, `MemoryMax=550M`, `Restart=always`).
- **Headless WhatsApp Requirement**: Install Node.js 20+ LTS on the VM alongside `web/node_modules` (`mupdf` WASM + `pdfjs-dist`) if `whatsapp_auto_publish` is enabled; browser `/admin` uploads require **zero** server-side Node/PDF tools.

## Standard Production Deployment Steps (Ubuntu / Debian)

1. **Create `/opt/ee-paper` & Upload Artifacts**:
   - Copy `ee-paper-linux-amd64` (or `ee-paper-linux-arm64`), `.env` (from `.env.example` with strong `JWT_SECRET`), and `deploy/ee-paper.service`.
   - If using WhatsApp Auto-Publish, copy `backend/internal/pdf/scripts/pdf_worker.mjs` (or keep inside `/opt/ee-paper/scripts/pdf_worker.mjs`) and run `npm install --omit=dev mupdf pdfjs-dist` in `/opt/ee-paper/web`.
2. **Configure 1 GB Swap File (Recommended Safety Net on 1 GB VMs)**:
   - Allocate a `1G` `/swapfile` (`swappiness=10`) so OS kernel updates alongside `MemoryMax=550M` never trigger OOM kills.
3. **Enable `systemd` Unit**:
   - Copy `deploy/ee-paper.service` to `/etc/systemd/system/ee-paper.service`.
   - If `AUTO_TLS=true` (binding `:80` and `:443` as `www-data`), add `AmbientCapabilities=CAP_NET_BIND_SERVICE` to `[Service]`.
   - Run `sudo systemctl daemon-reload && sudo systemctl enable --now ee-paper`.
4. **Health & Memory Verification**:
   - Probe `curl -s http://127.0.0.1:8080/api/v1/health` and confirm `"status":"ok"` and `"alloc_mb"` well below `150`.
5. **Hot SQLite `WAL` Backup**:
   - Use `sqlite3 /opt/ee-paper/data/ee-paper.db ".backup '/backups/ee-paper-$(date +%F).db'"` + `rsync` `/opt/ee-paper/data/storage/` — never copy raw `.db` without `.db-wal` while writes are active.
