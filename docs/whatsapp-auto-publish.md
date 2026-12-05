# WhatsApp-to-ePaper Zero-Touch Publishing Guide

With **WhatsApp Auto-Publish**, authorized newspaper admins or press operators can simply forward or send the day's print-ready PDF on WhatsApp (with the publish date in the caption or filename), and `ee-paper` automatically:
1. Verifies the sender's E.164 phone number against the tenant's whitelist.
2. Extracts the target **Edition Date** and **Title** from the message caption or PDF filename.
3. Renders high-resolution pages + thumbnails headlessly via pure-WASM `mupdf` and extracts glyph/vector geometry via `pdfjs-dist` (`~2.5 seconds` for a 4-page broadsheet!).
4. Runs the **5-Stage Zero-Overlap Auto-Sectioner v3** + **Legacy Nudi/Indic -> Unicode Converter**.
5. Publishes (or schedules behind the client's morning cut-off time!) and sends back a WhatsApp confirmation reply with the live reader URL.

---

## Architecture Flow

```mermaid
sequenceDiagram
    participant Editor as "Authorized Editor (WhatsApp)"
    participant WA as "Meta Cloud API or Bridge"
    participant Monolith as "ee-paper Monolith"
    participant Worker as "1-Worker Queue (MuPDF WASM + Sectioner v3)"
    participant DB as "SQLite WAL + FTS5"

    Editor->>WA: Sends PDF + Caption "28-11-2026 Morning Edition"
    WA->>Monolith: POST /api/v1/webhooks/whatsapp (or /ingest)
    Monolith->>Monolith: Verify HMAC / Token & Authorize Sender E.164
    Monolith->>Worker: Enqueue Sequential PDF Job (1GB RAM Safe)
    Worker->>Worker: Render JPGs + Extract Vectors + Zero-Overlap Sectioning
    Worker->>DB: Save Pages, 35 Unicode Sections & FTS5 Index
    Worker-->>Editor: Reply "✅ Published! (or Scheduled for 05:00 IST) + Live Link"
```

---

## Step 1: Authorize Sender Phone Numbers in `/admin`

1. Sign in to `/admin` -> open the **WhatsApp Auto-Publish** tab.
2. Enter the sender's phone number including country code (e.g. `+919876543210` — `ee-paper` normalizes spaces, dashes, and `+` into canonical E.164 digits `919876543210`).
3. Choose which **Publication** this sender publishes into (e.g., *Main Daily* vs. *District Edition*), set default status (`published` or `draft`), and enable **Replace existing edition on same date**.
4. Click **Authorize Number**.

> [!IMPORTANT]
> Any WhatsApp message arriving from an unrecognized phone number is immediately rejected with `403 Forbidden` before touching PDF rendering. Each phone number maps uniquely to its authorized client tenant.

---

## Step 2: Connect Your WhatsApp Channel (2 Supported Options)

### Option A — Official Meta WhatsApp Cloud API (Recommended, Free Inbound Service Window)
1. Create a **Meta Business App** at `developers.facebook.com` and add the **WhatsApp** product.
2. Copy your **Phone Number ID**, **Permanent System User Access Token**, and **App Secret** into `.env`:
   ```ini
   PUBLIC_BASE_URL=https://epaper.yourdomain.com
   WHATSAPP_VERIFY_TOKEN=your-verify-secret
   WHATSAPP_APP_SECRET=your-meta-app-secret
   WHATSAPP_ACCESS_TOKEN=EAAG...
   WHATSAPP_PHONE_NUMBER_ID=109876543210
   ```
3. In Meta's **WhatsApp -> Configuration -> Webhook**:
   - **Callback URL**: `https://epaper.yourdomain.com/api/v1/webhooks/whatsapp`
   - **Verify Token**: `your-verify-secret`
   - Subscribe to the **`messages`** webhook field.

### Option B — Self-Hosted Bridge / Automation Webhook (Waha, Evolution API, Twilio, n8n, Make)
If you use a WhatsApp Web bridge container/service or workflow tool, forward incoming PDF documents to `POST /api/v1/webhooks/whatsapp/ingest` with your `WHATSAPP_WEBHOOK_TOKEN`:

**Multipart Upload Example (`curl`)**:
```bash
curl -X POST "https://epaper.yourdomain.com/api/v1/webhooks/whatsapp/ingest" \
  -H "X-Webhook-Token: eepaper-bridge-secret-2026" \
  -F "sender_phone=+919876543210" \
  -F "message_id=wamid.001" \
  -F "caption=28-11-2026 Kolara Patrike" \
  -F "file=@28-11-2026_KOLARA_PATHRIKE.pdf"
```

**JSON URL Fetch Example (n8n / Twilio / Evolution)**:
```json
POST /api/v1/webhooks/whatsapp/ingest
X-Webhook-Token: eepaper-bridge-secret-2026
Content-Type: application/json

{
  "message_id": "msg-20261128-01",
  "sender_phone": "+919876543210",
  "caption": "28-11-2026 Morning Edition",
  "filename": "kolara_patrike.pdf",
  "pdf_url": "https://media-host.example/files/daily.pdf"
}
```

---

## Smart Date & Title Parsing Rules

Editors do not need rigid command syntax. `ee-paper` checks the **message caption first**, then the **PDF filename**, then falls back to **today's date** in the client's configured timezone:

| Caption Sent on WhatsApp | Attached Filename | Resulting `edition_date` | Resulting Title |
| :--- | :--- | :--- | :--- |
| `28-11-2026 Morning Edition` | `final_print.pdf` | `2026-11-28` | `Morning Edition` |
| `2026-11-28` | `KOLARA_PATHRIKE.pdf` | `2026-11-28` | `Kolara Pathrike` |
| *(empty caption)* | `24-10-2024_KOLARA_PATHRIKE.pdf` | `2024-10-24` | `Kolara Pathrike` |
| `28 Nov 2026 Special Supplement` | `supp.pdf` | `2026-11-28` | `Special Supplement` |
| `Tomorrow Morning Edition` *(or `ನಾಳೆ`)* | `paper.pdf` | *Tomorrow in client timezone* | `Morning Edition` |
| *(empty caption)* | `morning_print.pdf` | *Today in client timezone* | `morning print` |

---

## How Night-Before Uploads Work with Daily Cut-Off Times

Presses typically finish PDF layout between **10:00 PM and 1:00 AM** the night before publication:
- If Super-Admin sets **Daily Release Cut-Off Time** = `05:00` (`Asia/Kolkata`) for a newspaper:
  - Sending `28-11-2026` at `10:45 PM` on `27-11-2026` processes and stores the entire 4-page edition immediately, replying on WhatsApp that the edition is **Scheduled for automatic public release on `2026-11-28 05:00 IST`**.
  - Public readers continue seeing `27-11-2026` until `5:00 AM` sharp, at which instant `28-11-2026` goes live automatically with **zero cron jobs or server restarts**!
