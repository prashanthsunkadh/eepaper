# Troubleshooting & FAQ

## 1. Build Fails on Windows with `open ee-paper.exe: Access is denied`
- **Cause**: Windows locks running `.exe` files against overwrite while `ee-paper.exe` is serving traffic.
- **Fix**: Stop the running `ee-paper.exe` process (`Ctrl+C` or `Stop-Process -Name ee-paper -Force`) before running `.\build.ps1`, then start `.\ee-paper.exe` again.

---

## 2. Uploaded Edition Does Not Appear on the Public Reader Yet
- **Check 1 — Daily Release Cut-Off Time (Night-Before Embargo)**:
  - Open `/admin` -> **Editions & PDF Upload**. If the edition shows an amber **`Scheduled (Releases YYYY-MM-DD HH:MM)`** badge, the tenant has a `publish_cutoff_time` configured in `/superadmin` (for example `05:00` `Asia/Kolkata`), and either the edition is dated for tomorrow or the local clock has not reached `05:00` yet.
  - **Fix**: Wait until the scheduled cut-off time (it becomes public automatically with zero action required), click **Release Early** on that edition in `/admin`, or clear `publish_cutoff_time` in `/superadmin` for immediate publishing.
- **Check 2 — Draft Status**:
  - Verify the edition status is `published` rather than `draft`.

---

## 3. WhatsApp Simulator or Webhook Returns `403 sender phone number is not authorized`
- **Cause**: Either `whatsapp_auto_publish` is disabled for the client, or the sender phone number has not been added in `/admin` -> **WhatsApp Auto-Publish**.
- **Fix**:
  1. Ensure **WhatsApp Auto-Publish** is enabled in `/superadmin` (Plan Ceiling) and `/admin` (Feature Switchboard).
  2. Authorize the exact E.164 number including country code (e.g. `+919876543210`) in `/admin` -> **WhatsApp Auto-Publish**.

---

## 4. WhatsApp PDF Upload Produces Fewer Sections Than Browser `/admin` Upload
- **Cause**: Server-side WhatsApp ingestion uses `backend/internal/pdf/scripts/pdf_worker.mjs` (`mupdf` WASM + `pdfjs-dist` via Node.js). If Node.js or `web/node_modules` is missing on a fresh Linux VM, `headless.go` falls back to pure-image pixel segmentation (`segmentImageFallback`).
- **Fix**: Ensure Node.js 20+ LTS is installed on the VM and `mupdf` + `pdfjs-dist` are installed in `/opt/ee-paper/web/node_modules` (`npm install --omit=dev mupdf pdfjs-dist`).

---

## 5. Kannada / Regional Text Looks Garbled (`ªÀÄ£ÉUÀ½UÉ...`)
- **Cause**: The newspaper PDF uses legacy ASCII Nudi/Baraha fonts while `legacy_indic_converter` is turned off for that tenant.
- **Fix**: Enable **Legacy Indic -> Unicode Converter** in `/admin` -> **Client Features & Branding** (and ensure its ceiling is enabled in `/superadmin`), then re-upload the PDF. On server startup, `ConvertExistingNudiSections` also upgrades any pre-existing Nudi rows automatically.

---

## 6. `AUTO_TLS=true` Fails to Bind `:80` / `:443` on Linux
- **Cause**: Non-root Linux users (`www-data`) cannot bind ports `<1024` without `CAP_NET_BIND_SERVICE`.
- **Fix**: Uncomment `AmbientCapabilities=CAP_NET_BIND_SERVICE` in `/etc/systemd/system/ee-paper.service`, then run `sudo systemctl daemon-reload && sudo systemctl restart ee-paper`.

---

## 7. Frequently Asked Questions

**Q: How many newspapers can a single 1 GB RAM Free-Tier VM host?**
A: Comfortably **10–25 local/regional daily newspapers** on a single 1 GB RAM VM (`ee-paper` idles around `20–35 MB` RAM, reader traffic is served from `WAL` read pools + static WebP/JPEG files, and WhatsApp PDF ingestion runs sequentially 1 job at a time within `<150 MB` RAM).

**Q: Can we migrate from SQLite to PostgreSQL later if we scale to hundreds of publications?**
A: Yes — all SQL queries are isolated inside `backend/internal/db/` behind clean repository methods (`Store`), making database adapter swaps straightforward without touching HTTP handlers or the PDF sectioner.
