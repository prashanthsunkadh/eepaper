# REST API, Environment Variables & Feature Entitlements Reference

All JSON API endpoints live under `/api/v1`. Tenant resolution inspects `?tenant=<slug>`, `X-Tenant-Slug` header, or the HTTP `Host` domain. Authenticated endpoints expect `Authorization: Bearer <jwt>`.

---

## 1. Public & Reader Endpoints

| Method | Path | Description |
| :--- | :--- | :--- |
| `GET` | `/robots.txt` | Per-domain crawler rules pointing to `/sitemap.xml` and disallowing `/admin` & `/superadmin`. |
| `GET` | `/sitemap.xml` | Dynamic XML sitemap of publicly live editions and article URLs for Google Search / Google News. |
| `GET` | `/manifest.webmanifest` | Dynamic per-tenant PWA Web App Manifest (`name`, `lang`, `theme_color`, `icons`). |
| `GET` | `/icon.svg` | Dynamic publisher monogram SVG icon fallback. |
| `GET` | `/api/v1/health` | Process health, `alloc_mb`, `sys_mb`, goroutine count, and `mem_limit_mb`. |
| `POST` | `/api/v1/auth/login` | Authenticates `reader`, `editor`, `tenant_admin`, or `superadmin`; returns 72h JWT + `HttpOnly` session cookie (rate-limited per IP). |
| `POST` | `/api/v1/auth/logout` | Clears the `HttpOnly` `eepaper_session` cookie. |
| `POST` | `/api/v1/auth/register-reader` | Registers a reader account (when `comments_enabled` is active). |
| `GET` | `/api/v1/auth/me` | Returns active JWT claims and resolved tenant profile. |
| `GET` | `/api/v1/public/bootstrap` | Single-call Reader bootstrap (`tenant`, `available_pubs`, live `editions`, `active_edition`, `pages`, `sections`, `ads`). Enforces daily release cut-off time. |
| `GET` | `/api/v1/public/editions/{editionSlug}` | Fetches pages and sections for a publicly live edition by slug or ID. |
| `GET` | `/api/v1/public/editions/{editionSlug}/sections/{sectionSlug}` | Fetches a single story section, parent page, and edition metadata. |
| `GET` | `/api/v1/public/search?q=<query>` | SQLite `FTS5` full-archive search across publicly live editions (`<5 ms`). |
| `GET` | `/api/v1/public/share/clip/{sectionID}.png` | Lazily renders & caches the branded newspaper clipping PNG + QR code (`?download=1` triggers attachment download). |
| `GET` | `/api/v1/public/share/og/{sectionID}.jpg` | Lazily renders & caches the `1200x630` social preview card for WhatsApp/X/Facebook. |
| `POST` | `/api/v1/public/ads/{adID}/click` | Records an asynchronous sponsor ad click. |
| `POST` | `/api/v1/public/telemetry` | Records anonymized reader interactions (`visit`, `page_turn`, `story_open`, `story_read_time`, `whatsapp_share`, `clip_download`, `pdf_download`, `read_aloud`). |
| `GET` | `/api/v1/public/sections/{sectionID}/comments` | Lists approved reader comments for a story (gated by `comments_enabled`). |
| `POST` | `/api/v1/public/sections/{sectionID}/comments` | Posts a signed-in reader comment (`pre_approve` or `auto_publish`). |

---

## 2. WhatsApp Webhook Endpoints

| Method | Path | Auth | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/webhooks/whatsapp` | `hub.verify_token` | Official Meta WhatsApp Cloud API challenge verification. |
| `POST` | `/api/v1/webhooks/whatsapp` | `X-Hub-Signature-256` | Inbound Meta Cloud API document webhook (queued sequentially). |
| `POST` | `/api/v1/webhooks/whatsapp/ingest` | `X-Webhook-Token` | Provider-agnostic multipart/JSON PDF ingestion webhook (Waha, Evolution, Twilio, n8n, `curl`). |

---

## 3. Publisher Admin Studio Endpoints (`/api/v1/admin/*`)

Requires `tenant_admin`, `editor`, or `superadmin` JWT:

| Method | Path | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/admin/overview` | Returns all tenant editions (with `is_scheduled` & `scheduled_release_at` annotations), publications, ads, invoices, comments, WhatsApp senders, logs, and `traffic` overview. |
| `GET` | `/api/v1/admin/analytics` | Flushes in-memory counters and returns live `TenantTrafficOverview` (`today`, `last_7d`, `last_30d`, `daily_series`, `top_stories`, `recent_events`). |
| `GET` | `/api/v1/admin/editions/{id}` | Loads full edition pages and sections for the Visual Section Editor (bypasses public release cut-off for preview). |
| `POST` | `/api/v1/admin/editions/upload` | Multipart upload of browser-rendered WebP pages + `page_N_glyphs` + `page_N_layout`; runs Auto-Sectioner v3 (`replace_same_date=true` replaces prior upload on same date). |
| `PATCH` | `/api/v1/admin/editions/{id}` | Updates `status` (`published` / `draft`), `is_important`, and `bypass_cutoff` (**Release Early** override). |
| `DELETE` | `/api/v1/admin/editions/{id}` | Deletes edition rows, FTS5 entries, and on-disk page media. |
| `POST` / `PUT` | `/api/v1/admin/sections` / `/{id}` | Creates or updates a story section's headline, category, Unicode text, and bounding boxes (invalidating cached clips). |
| `POST` | `/api/v1/admin/sections/merge` | Merges `secondary_id` boxes and body text into `primary_id`. |
| `DELETE` | `/api/v1/admin/sections/{id}` | Deletes a story section. |
| `PUT` | `/api/v1/admin/settings` | Saves client branding (colors, logo, tagline, footer) and `chosen_features`. |
| `POST` | `/api/v1/admin/publications` | Adds a sub-edition or magazine publication. |
| `POST` / `DELETE` | `/api/v1/admin/ads` / `/{id}` | Uploads or deletes direct sponsor banner ads. |
| `POST` | `/api/v1/admin/invoices` | Generates a numbered GST/tax ad invoice. |
| `POST` | `/api/v1/admin/users` | Adds `editor` or `tenant_admin` staff accounts. |
| `PATCH` | `/api/v1/admin/comments/{id}` | Approves or rejects a reader comment. |
| `GET` / `POST` / `DELETE` | `/api/v1/admin/whatsapp/senders` | Lists, authorizes (`phone_e164`), or removes whitelisted WhatsApp sender numbers. |
| `GET` | `/api/v1/admin/whatsapp/logs` | Lists WhatsApp PDF ingestion audit logs. |
| `POST` | `/api/v1/admin/whatsapp/simulate` | Runs end-to-end server-side WhatsApp PDF publishing directly from `/admin`. |

---

## 4. Platform Super-Admin Endpoints (`/api/v1/superadmin/*`)

Requires `superadmin` JWT:

| Method | Path | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/superadmin/dashboard` | Lists all client tenants and platform-wide storage/memory/edition stats. |
| `POST` | `/api/v1/superadmin/tenants` | Provisions a new client tenant, default publication, admin user, release cut-off schedule, and feature ceilings. |
| `PUT` | `/api/v1/superadmin/tenants/{id}` | Updates tenant name, custom domain, active/suspended status, plan name, `publish_cutoff_time`, `publish_timezone`, and `ceiling_features`. |

---

## 5. Environment Variables Reference (`backend/internal/config/config.go`)

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `APP_ENV` | `development` | Set to `production` to enforce `>=32`-char `JWT_SECRET`, disable demo seeding, hide `demo_tenants`, and block unknown `Host` headers. |
| `PORT` | `8080` | HTTP port when `AUTO_TLS=false`. |
| `DATA_DIR` | `./data` | Root directory for `ee-paper.db`, `storage/`, `tmp/`, and `certs/`. |
| `MEM_LIMIT_MB` | `450` | Go runtime soft memory ceiling (`GOMEMLIMIT`) in MiB (minimum `128`). |
| `JWT_SECRET` / `JWT_SECRET_FILE` | *(dev fallback)* | HMAC-SHA256 signing key (`>=32` chars required in `production`). Also supports file path via `JWT_SECRET_FILE`. |
| `SUPERADMIN_USER` / `SUPERADMIN_PASSWORD` | `superadmin` / *(auto-CSPRNG)* | Initial SuperAdmin account created on empty production DB (also supports `SUPERADMIN_PASSWORD_FILE`). |
| `PLATFORM_DOMAIN` | `""` | Central admin hostname (e.g. `console.yourdomain.com`) allowed to access `/superadmin` and `?tenant=` in production. |
| `CORS_ALLOWED_ORIGINS` | `""` | Optional comma-separated extra allowed origins (same-origin and registered tenant domains are allowed automatically). |
| `TRUST_PROXY_HEADERS` | `false` | Set `true` only when running behind a trusted reverse proxy (Caddy/Nginx/Cloudflare) to honor `X-Forwarded-Host` / `X-Forwarded-For` / `X-Forwarded-Proto`. |
| `DEFAULT_TIMEZONE` | `Asia/Kolkata` | Default IANA timezone for date parsing and morning cut-off schedules. |
| `PUBLIC_BASE_URL` | `http://localhost:8080` | Fallback base URL used in WhatsApp replies and QR codes when no request `Host` is present. |
| `AUTO_TLS` | `false` | When `true`, binds `:80` and `:443` with automatic Let's Encrypt certificates for registered tenant domains. |
| `ACME_EMAIL` | `""` | Contact email for Let's Encrypt certificate expiry notices. |
| `WHATSAPP_VERIFY_TOKEN` | `eepaper-wa-verify-2026` | Meta WhatsApp Cloud API `hub.verify_token`. |
| `WHATSAPP_APP_SECRET` | `""` | Meta App Secret used to validate `X-Hub-Signature-256` (optional in dev, recommended in prod). |
| `WHATSAPP_ACCESS_TOKEN` | `""` | Meta Cloud API bearer token for downloading PDF media and sending confirmation replies. |
| `WHATSAPP_PHONE_NUMBER_ID` | `""` | Meta Cloud API business phone number ID. |
| `WHATSAPP_WEBHOOK_TOKEN` | `eepaper-bridge-secret-2026` | Shared secret (`X-Webhook-Token`) for `/api/v1/webhooks/whatsapp/ingest`. |
| `VISION_OCR_URL` / `VISION_OCR_API_KEY` / `VISION_OCR_MODEL` | `""` / `""` / `gemini-2.5-flash` | Optional external Vision OCR hook for pure-image scanned newspapers. |

---

## 6. 3-Tier `ClientFeatures` Matrix (`Effective = Ceiling AND Chosen`)

| JSON Flag | Default Ceiling | Controls |
| :--- | :---: | :--- |
| `epaper_replica` | `true` | Interactive broadsheet replica canvas & zoom. |
| `magazine_flipbook` | `true` | 2-page spread magazine flipbook mode. |
| `smart_text_view` | `true` | Clean Unicode mobile article reader modal. |
| `archive_search` | `true` | SQLite `FTS5` full-archive search bar & API. |
| `multi_publications` | `true` | Multiple sub-editions / supplements per tenant. |
| `whatsapp_share` | `true` | Branded newspaper clipping PNG & WhatsApp share buttons. |
| `clip_qr_code` | `true` | Scannable QR code stamped on downloaded clippings. |
| `page_pdf_download` | `true` | Reader single-page / full-PDF download option. |
| `anti_piracy_watermark` | `true` | Publisher attribution masthead/footer stamp on clippings. |
| `auto_sectioning` | `true` | Automatic 5-stage PDF story sectioning on upload. |
| `legacy_indic_converter` | `true` | Automatic Nudi / Baraha ASCII -> Unicode Kannada conversion. |
| `whatsapp_auto_publish` | `true` | Zero-touch WhatsApp PDF publishing & sender management. |
| `direct_ads` | `true` | Self-sold sponsor banner ad slots (`top_banner`, `sidebar`, `article_footer`). |
| `google_adsense` / `adsense_client_id` | `true` | Google AdSense script integration per tenant. |
| `ebilling` | `true` | Built-in GST/tax ad invoicing generator in `/admin`. |
| `keep_raw_pdf` | `false` | Retains original uploaded PDF file alongside WebP/JPEG renders. |
| `retention_days` | `0` *(forever)* | Maximum archive retention ceiling (`0` = unlimited). |
| `read_aloud_enabled` | `false` | Phase-2 browser Speech Synthesis (`Listen` button in article reader). |
| `comments_enabled` | `false` | Phase-2 signed-in reader comments on stories. |
| `comment_moderation_mode` | `"pre_approve"` | `"pre_approve"` (moderated in `/admin`) vs `"auto_publish"`. |
| `reader_paywall_enabled` | `false` | Phase-2 subscriber paywall gate hook. |
