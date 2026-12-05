# How to Use `ee-paper` — Complete User, Publisher & Super-Admin Manual

This guide walks through every workflow across all three interfaces of **ee-paper**:
1. **Public Reader Portal (`/`)** — For everyday newspaper and magazine readers.
2. **Publisher Admin Studio (`/admin`)** — For newspaper editors, designers, and ad managers.
3. **Platform Super-Admin Console (`/superadmin`)** — For the SaaS platform operator managing multiple newspaper clients.

---

## Part 1: Public Reader Portal (`/`)

Open `http://localhost:8080` (or a publisher's custom domain such as `https://kolarapatrike.in`).

### 1.1 Reading Modes
Use the view switcher bar right below the newspaper masthead:
- **Broadsheet Replica Mode**:
  - Displays the crisp high-resolution print page with a floating toolbar (`Prev / Next`, `Zoom Out / 100% / Zoom In / Fit`, and clickable section count) plus a left/bottom page thumbnail filmstrip.
  - **Single-Story Precision Hover**: Moving your cursor over the page highlights **only the single story under your pointer** with a clean red border (`2px`) and category/headline badge.
  - **Mobile Swipe**: On phones and tablets (at `100%` zoom), swipe left or right to turn pages naturally.
- **Magazine 2-Page Flipbook Mode** *(when enabled for the client)*:
  - Displays Page 1 as a centered front cover, then pairs interior spreads (`Pages 2–3`, `4–5`, ...) side-by-side with realistic book-spine shading and interactive clickable story zones.
- **Page Grid Overview**:
  - Jump directly to any page thumbnail across multi-page editions.

### 1.2 Smart Mobile Article Reader & Legacy Indic Text
Clicking any story on the newspaper page opens the **Smart Article Reader Modal**:
- Toggle seamlessly between **Clean Reader Text (Unicode)** and **Original Print Crop**.
- Adjust **Font Size** (`Small`, `Medium`, `Large`, `XL`) and **Reading Theme** (`Light`, `Sepia`, `Dark`).
- Even if the original newspaper PDF was typeset in legacy **Nudi / Baraha ASCII fonts**, `ee-paper` automatically converts the story into clean, searchable, copyable **Unicode Kannada**!
- If **Voice Read-Aloud** is enabled for the publication, click **Listen** to hear the article read via browser Speech Synthesis (`kn-IN` / `en-IN`).

### 1.3 Viral WhatsApp Clipping + QR Code Sharing
Inside any opened story modal:
- Click **Share on WhatsApp** — opens WhatsApp with the story headline and direct deep link (`/e/{editionSlug}/s/{sectionSlug}`), automatically rendering a rich `1200x630` OpenGraph preview card in chat.
- Click **Download Branded Clipping (PNG)** — generates and downloads a ready-to-forward newspaper clipping image complete with:
  - Publisher masthead banner & brand color
  - Edition date & page number stamp
  - High-resolution cropped print column(s)
  - Scannable **QR Code** linking readers back to the live interactive edition!

### 1.4 Calendar Archive, Sub-Editions & Full-Text Search
- **Publication Switcher**: Switch between a publisher's main daily broadsheet, district sub-editions, or weekly magazine supplements.
- **Date Picker**: Browse historical editions by publication date.
- **Search Archive**: Click **Search Archive** in the masthead to search headlines and article bodies across all past editions in `<5 ms` (powered by SQLite `FTS5` Unicode full-text indexing, supporting both English and Kannada keywords).

---

## Part 2: Publisher Admin Studio (`/admin`)

Sign in at `http://localhost:8080/admin` (default: `admin` / `Admin@123`).

### 2.1 Tab 1 — Editions & PDF Upload
1. Select the target **Publication** and **Edition Date** (or simply pick a dated PDF file such as `24-10-2024_KOLARA_PATHRIKE.pdf` — the Studio automatically extracts `2024-10-24` and `Kolara Pathrike` from the filename!).
2. Click **Select Newspaper/Magazine PDF**.
3. Your browser rasterizes each page into compact WebP images (`0%` server CPU spike!) and extracts glyph coordinates, photos, boxes, and divider rules, then uploads them to the **Layout-Aware Auto-Sectioner v3**.
4. Within seconds, the edition appears in the **Published & Scheduled Editions** list:
   - Re-uploading a corrected PDF for the same publication and date automatically replaces the previous upload for that date.
   - If the edition date is held behind your **Daily Release Cut-Off Time** (e.g., uploaded at `10:30 PM` for tomorrow's `05:00 AM` release), it displays an amber **`Scheduled (Releases ...)`** badge. Click **Release Early** if you ever want to make a special edition public immediately!

### 2.2 Tab 2 — Visual Section Editor
Click **Edit Sections** on any edition (or open **Visual Section Editor**):
- **Select & Inspect**: Click any story rectangle on the page canvas to inspect its **Headline**, **Category**, and **Smart Mobile Text (Unicode)** on the right panel.
- **Move & Resize**: Drag the selected red box to reposition it, or drag any of its **4 corner handles** (`NW`, `NE`, `SW`, `SE`) to fine-tune boundaries.
- **Draw New Story (`+ Drag on Page...`)**: Click `+ Drag on Page...` and drag across any region (such as a graphic or ad feature) to create a brand-new clickable section.
- **Link L-Shaped Continuation (`+ Add Column Box`)**: Select an existing story, click `+ Add Column Box`, and drag over a continuation column to link multiple boxes to one article. Click `×` on a sub-box to remove it.
- **Merge Two Stories**: Use **Merge Another Story Into This Story** in the right panel to combine two sections' boxes and text into a single unified story.
- **Preview WhatsApp QR Clip**: Click **Preview WhatsApp QR Clip** at any time to view the exact branded PNG clipping readers will download.
- Click **Save Section Changes** when finished.

### 2.3 Tab 3 — Traffic & Activity Analytics
Monitor real-time readership and visitor behavior with zero third-party cookie trackers:
- **Window Selector**: Toggle between **Today**, **Last 7 Days**, and **Last 30 Days** (plus 1-click live refresh).
- **6 Core KPIs**: **Unique Visitors** (daily privacy-safe deduplication), **Page Views**, **Stories Read**, **WhatsApp & Clip Shares**, **Average Engaged Read Time** (`mm:ss`), and **Archive Searches**.
- **14-Day Readership Trend**: Bar chart comparing daily page views and opened stories.
- **Device & Channel Attribution**: Breakdown across **Mobile / Desktop / Tablet** and **WhatsApp / Direct / Google Search / Social / Referrals**.
- **Top Stories Leaderboard & Live Activity Stream**: Real-time feed of recent anonymous reader events (page turns, stories opened, read durations, QR clip downloads, and search queries).

### 2.4 Tab 4 — WhatsApp Auto-Publish
Allows authorized editors to publish the daily newspaper simply by sending the PDF on WhatsApp without opening a browser:
1. Under **Authorized WhatsApp Senders**, enter the editor's mobile number with country code (e.g. `+91 98765 43210`), a label (`Chief Editor`), target publication, and click **Authorize Number**.
2. Test anytime right inside the Studio using the **1-Click Local Simulator**: pick a sender number, type a caption like `28-11-2026 Morning Edition`, attach a PDF, and click **Simulate WhatsApp Send**.
3. Review every inbound upload, parsed date, section count, and status in the **WhatsApp Ingestion Audit Log**.
*(See [WhatsApp-to-ePaper Auto-Publish Guide](./whatsapp-auto-publish.md) for live Meta Cloud API / Waha webhook setup.)*

### 2.4 Tab 4 — Client Features & Branding
Customize your newspaper's identity and toggle any capability allowed by your subscription plan:
- **Branding**: Update Publication Name, Tagline, Logo URL, Primary Accent Color, Masthead Background Color, and Footer Copyright text.
- **Feature Switchboard**: Toggle Replica Mode, Magazine Flipbook, Smart Mobile Text, Archive Search, WhatsApp Clipping Share, QR Code on Clips, Page PDF Download, Anti-Piracy Watermark, Auto-Sectioning, Legacy Indic/Nudi Converter, WhatsApp Auto-Publish, Voice Read-Aloud, and Reader Comments.

### 2.5 Remaining Studio Tabs
- **Publications**: Create additional regional sub-editions (e.g., *City Main*, *Rural Supplement*) or monthly magazines (`newspaper` vs. `magazine` layout mode).
- **Sponsor Ads**: Upload direct banner ads (`top_banner`, `sidebar`, `article_footer`) with target click URLs and track live impressions & clicks.
- **Ad eBilling**: Generate itemized GST/tax invoices for local advertisers and print/save clean PDF invoices directly from the browser.
- **Comments**: Approve or reject reader comments when `pre_approve` moderation is active.

---

## Part 3: Platform Super-Admin Console (`/superadmin`)

Sign in at `http://localhost:8080/superadmin` (`superadmin` / `SuperAdmin@123`).

### 3.1 Platform Telemetry
Monitor real-time VM health at the top of the console:
- Active tenants, total editions, total sliced story sections, and live Go process memory (`alloc_mb` vs. `GOMEMLIMIT`).

### 3.2 Onboarding a New Newspaper Client
Fill out **Provision New Client Tenant**:
1. **Newspaper / Magazine Name** & **Slug** (e.g. `Kolara Patrike`, `kolara-patrike`).
2. **Custom Domain** (e.g. `kolarapatrike.in` or `epaper.paper1.com`).
3. **Plan Name** & **Primary Language** (`kn`, `en`, `hi`, `ta`, `te`, `ml`, `mr`).
4. **Daily Release Cut-Off Time & Timezone**:
   - Leave blank (`Immediate`) to publish editions as soon as they are uploaded.
   - Or set e.g. **`05:00`** (`Asia/Kolkata`) so night-before uploads (sent at `11:00 PM` with tomorrow's date) remain safely scheduled and automatically go live to public readers at **5:00 AM IST** on the edition date!
5. **Initial Admin Credentials** (`Username`, `Email`, `Password`).
6. **Plan Ceiling Features**: Check which premium capabilities this client is entitled to use, then click **Create Client Tenant**.

### 3.3 Managing Existing Clients
For any onboarded client card in `/superadmin`, you can:
- Update their **Custom Domain**, **Plan Tier**, **Daily Release Cut-Off Time**, or **Timezone**.
- Grant or revoke **Feature Ceilings** (instantly taking effect across both `/admin` and the public reader).
- **Suspend** or **Reactivate** a client account with one click (suspended clients display a clean unavailable notice and block admin uploads until reactivated).
