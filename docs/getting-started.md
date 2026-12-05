# Getting Started & Quickstart

**ee-paper** compiles the entire Go REST backend, SQLite `WAL` + `FTS5` search engine, OpenGraph social injector, and code-split React 19 UI into **one standalone executable** (`~17 MB`).

---

## 1. Prerequisites

| Tool | Required For | Version |
| :--- | :--- | :--- |
| **Go** | Compiling the Go monolith (`CGO_ENABLED=0`) & running backend tests | `1.24+` |
| **Node.js & npm** | Building React frontend (`web/`) & running headless WASM `mupdf` worker for WhatsApp PDF auto-publishing | `20+ LTS` |

> [!NOTE]
> Browser-based PDF uploads via `/admin` rasterize pages directly inside the publisher's browser (`PDF.js`) and require **zero** external tools on the server. Node.js (`mupdf` WASM + `pdfjs-dist` in `web/node_modules`) is only invoked on the server when ingesting raw PDFs sent over **WhatsApp**.

### Installing Prerequisites on Linux (Ubuntu / Debian)
```bash
# 1. Install Node.js 22 LTS + SQLite CLI
curl -fsSL https://deb.nodesource.com/setup_22.x | sudo -E bash -
sudo apt-get update && sudo apt-get install -y nodejs sqlite3 curl ca-certificates

# 2. Install Go 1.24+ (use linux-arm64 tarball on ARM64 / Oracle Ampere VMs)
ARCH=$(dpkg --print-architecture) # amd64 or arm64
curl -fsSLO "https://go.dev/dl/go1.24.1.linux-${ARCH}.tar.gz"
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf "go1.24.1.linux-${ARCH}.tar.gz"
export PATH="/usr/local/go/bin:$PATH"
echo 'export PATH="/usr/local/go/bin:$PATH"' >> ~/.bashrc
```

---

## 2. Build & Run on Linux (`amd64` or `arm64`)

### Option A — Automated Build Script (`build.sh`)
```bash
cd /path/to/ee-paper
chmod +x ./build.sh
./build.sh
```
`./build.sh` installs `web/node_modules` (if absent), bundles the React 19 UI into `backend/cmd/eepaper/dist/`, and compiles static zero-CGO Linux binaries:
- `ee-paper-linux-amd64` (`x86_64` servers, GCP `e2-micro`, AWS `t3.micro`)
- `ee-paper-linux-arm64` (`aarch64` servers, Oracle Always-Free Ampere, AWS `t4g.micro`)
- *(Pass `./build.sh --all` to also cross-compile `ee-paper.exe` for Windows.)*

### Option B — Step-by-Step Manual Build on Linux
```bash
# 1. Build frontend assets into ../backend/cmd/eepaper/dist
cd /path/to/ee-paper/web
npm install
npm run build

# 2. Run Go unit & end-to-end tests
cd ../backend
go test -v ./...

# 3. Compile native Linux single-binary monolith (auto-detects amd64 or arm64)
CGO_ENABLED=0 go build -ldflags="-s -w" -o ../ee-paper ./cmd/eepaper
chmod +x ../ee-paper
```

### Run Locally or on a Linux Server
```bash
cd /path/to/ee-paper
cp -n .env.example .env

# Run x86_64 binary:
./ee-paper-linux-amd64

# Or on ARM64 (Oracle Ampere / Raspberry Pi / Graviton):
./ee-paper-linux-arm64
```

Verify health in another terminal:
```bash
curl -s http://localhost:8080/api/v1/health
```

*(For running permanently in the background under `systemd` with automatic restarts and `MemoryMax=550M`, see **[Custom Domains & Cloud VM Deployment](./custom-domains-and-deployment.md)**.)*

---

## 3. Build & Run on Windows (PowerShell)

> [!IMPORTANT]
> On Windows, stop any running `ee-paper.exe` process first so the OS unlocks the executable file before overwriting it.

```powershell
Set-Location c:\table\ee-paper

# 1. Build frontend + Windows (ee-paper.exe) + Linux (amd64 & arm64) binaries
powershell -ExecutionPolicy Bypass -File .\build.ps1

# 2. Start locally on http://localhost:8080
.\ee-paper.exe
```

### Run Automated Tests (Windows or Linux)
```bash
cd backend
go test -v ./...
```

---

## 4. First-Launch Behavior & Default Demo Credentials

On first launch (Linux or Windows), `ee-paper` automatically:
1. Creates `./data/ee-paper.db` (`WAL` mode + `FTS5` search index) and `./data/storage/`.
2. Seeds the **Kolara Patrike** demo tenant (`kolara-patrike`) so you can explore immediately.
3. Listens on **`http://localhost:8080`** (or `:80`/`:443` when `AUTO_TLS=true`).

| Portal | URL | Default Login (`Username` / `Password`) | Purpose |
| :--- | :--- | :--- | :--- |
| **Public Reader (Kolara Patrike)** | `http://localhost:8080` | *No login required* | Interactive newspaper replica, magazine flipbook, smart mobile text, search, and WhatsApp QR clipping share. |
| **Publisher Admin Studio** | `http://localhost:8080/admin` | `admin` / `Admin@123` | Upload PDFs, edit story boxes, manage WhatsApp Auto-Publish, customize branding/features, ads, and GST invoices. |
| **Platform Super-Admin Console** | `http://localhost:8080/superadmin` | `superadmin` / `SuperAdmin@123` | Provision new newspaper clients, bind custom domains, set daily release cut-off times, and control plan feature ceilings. |

> [!CAUTION]
> Before exposing `ee-paper` to the public internet, set a strong random `JWT_SECRET` in `.env` and rotate all default demo passwords.

---

## 5. Environment Configuration (`.env`)

Copy `.env.example` to `.env` in `c:\table\ee-paper` to customize runtime settings:

```powershell
Copy-Item .env.example .env
```

```ini
PORT=8080
DATA_DIR=./data
MEM_LIMIT_MB=450
JWT_SECRET=replace-with-a-64-char-random-secret
DEFAULT_TIMEZONE=Asia/Kolkata
PUBLIC_BASE_URL=http://localhost:8080

# Built-in Let's Encrypt HTTPS for Custom Client Domains
AUTO_TLS=false
ACME_EMAIL=admin@yourdomain.com

# WhatsApp-to-ePaper Zero-Touch Publishing
WHATSAPP_VERIFY_TOKEN=eepaper-wa-verify-2026
WHATSAPP_APP_SECRET=
WHATSAPP_ACCESS_TOKEN=
WHATSAPP_PHONE_NUMBER_ID=
WHATSAPP_WEBHOOK_TOKEN=eepaper-bridge-secret-2026
```

Next, read the **[How to Use Guide](./how-to-use.md)** for a complete tour of every feature.
