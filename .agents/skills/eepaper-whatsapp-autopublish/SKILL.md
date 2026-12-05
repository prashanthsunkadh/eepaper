---
name: eepaper-whatsapp-autopublish
description: >-
  Configures, extends, and debugs the WhatsApp-to-ePaper zero-touch publishing
  pipeline. Use this skill when working on Meta WhatsApp Cloud API webhooks, generic
  WhatsApp bridge webhooks (Waha/Evolution/Twilio/n8n), E.164 sender whitelists,
  caption/filename edition date parsing, or the Admin Studio WhatsApp simulator.
---

# WhatsApp-to-ePaper Zero-Touch Publishing

## Key Source Files

- `backend/internal/whatsapp/whatsapp.go` — Sequential 1-worker ingestion queue, Meta Cloud API media downloader, HMAC-SHA256 verifier, same-date edition replacement, and 24h reply sender.
- `backend/internal/whatsapp/dateparser.go` — `NormalizePhoneE164` and `ParseEditionDateAndTitle` (caption -> filename -> tenant timezone fallback).
- `backend/internal/server/handlers_whatsapp.go` — Webhook & Studio management endpoints.
- `web/src/pages/AdminPage.tsx` — **WhatsApp Auto-Publish** tab (authorized senders, webhook URLs, 1-click simulator, and audit log table).

## Endpoints & Security Gates

1. **Official Meta WhatsApp Cloud API**:
   - `GET /api/v1/webhooks/whatsapp` — Verifies `hub.verify_token` (`WHATSAPP_VERIFY_TOKEN`).
   - `POST /api/v1/webhooks/whatsapp` — Validates `X-Hub-Signature-256` when `WHATSAPP_APP_SECRET` is set, enqueues document messages, downloads PDF via `WHATSAPP_ACCESS_TOKEN`, and replies via `WHATSAPP_PHONE_NUMBER_ID`.
2. **Provider-Agnostic Bridge Webhook (Waha / Evolution API / Twilio / n8n / curl)**:
   - `POST /api/v1/webhooks/whatsapp/ingest` — Requires `X-Webhook-Token` header (or `?token=`) matching `WHATSAPP_WEBHOOK_TOKEN`.
   - Accepts either `multipart/form-data` (`sender_phone`, `caption`, `file`) or JSON (`sender_phone`, `caption`, `filename`, `pdf_url`).
3. **Authenticated Admin Simulator**:
   - `POST /api/v1/admin/whatsapp/simulate` — Runs the exact server-side pipeline from `/admin` using `Bearer` JWT auth.

## Date Parsing Priority (`ParseEditionDateAndTitle`)

Always preserve explicit date precedence ahead of relative keywords:
1. Explicit ISO `YYYY-MM-DD` / `YYYY/MM/DD` in caption, then filename.
2. Explicit `DD-MM-YYYY` / `DD/MM/YYYY` / `DD.MM.YYYY` in caption, then filename (e.g. `24-10-2024_KOLARA_PATHRIKE.pdf` -> `2024-10-24`).
3. Explicit month-name dates (`24 Oct 2024`, `October 24, 2024`) in caption, then filename.
4. Relative keywords (`tomorrow` / `ನಾಳೆ`, `today` / `ಇಂದು`) in caption using the tenant's `PublishTimezone`.
5. Fallback to current date in tenant's `PublishTimezone`.

## Validation

Run `go test -v ./internal/server -run TestEndToEndMonolithFlows` to verify unauthorized-sender rejection (`403`), authorized E.164 ingestion (`201`), idempotency (`provider_msg_id`), and cut-off schedule integration.
