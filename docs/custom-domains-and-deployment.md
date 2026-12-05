# Custom Domains & Cloud Free-Tier VM Deployment

A single `ee-paper` binary on one **1 GB RAM Cloud Free-Tier VM** can host multiple completely independent newspapers, each on its own domain (`https://kolarapatrike.in`, `https://epaper.paper2.com`).

---

## 1. Custom Client Domain Setup (DNS + Automatic HTTPS)

### Step 1 — Register the Domain in Super-Admin
1. Sign in at `/superadmin`.
2. Set the client's **Custom Domain** field (for example, `kolarapatrike.in` or `epaper.dailynews.com`) and click **Save Tenant Policy**.

### Step 2 — Point Client DNS to Your VM
Give the newspaper publisher one of two simple DNS instructions:

| Scenario | DNS Record Type | Host / Name | Target / Value |
| :--- | :--- | :--- | :--- |
| **Dedicated ePaper Root Domain** (`kolarapatrike.in`) | `A` Record | `@` | `<Your_VM_Public_IPv4>` |
| **www Alias** (`www.kolarapatrike.in`) | `CNAME` | `www` | `kolarapatrike.in` |
| **Subdomain Alongside Main Website** (`epaper.paper1.com`) | `CNAME` | `epaper` | `domains.yourplatform.com` *(which has an `A` record to your VM IP)* |

### Step 3 — Enable Automatic Let's Encrypt SSL (`AUTO_TLS`)
`ee-paper` includes built-in On-Demand ACME / Let's Encrypt certificate provisioning (`cmd/eepaper/main.go`):
1. Open inbound TCP ports **`80`** and **`443`** in your cloud firewall / security group.
2. In `/opt/ee-paper/.env`, set:
   ```ini
   AUTO_TLS=true
   ACME_EMAIL=ops@yourplatform.com
   ```
3. When the first reader visits `https://kolarapatrike.in`, `ee-paper` verifies via SQLite `HostPolicy` that `kolarapatrike.in` belongs to an active tenant, obtains a free Let's Encrypt TLS certificate in `./data/certs`, and auto-renews it before expiry. Unregistered domains are rejected at the TLS handshake.

> [!TIP]
> **Alternative (Caddy / Nginx / Cloudflare Proxy)**: If another web server already binds `:443` on your VM, keep `AUTO_TLS=false` (`PORT=8080`) and proxy traffic to `http://127.0.0.1:8080` while preserving `Host` and `X-Forwarded-Proto: https`.

---

## 2. Deploying on a 1 GB RAM Cloud Free-Tier Linux VM

Works identically on **GCP `e2-micro`** (`amd64`), **AWS `t3.micro`** (`amd64`), and **Oracle Cloud Always-Free Ampere** (`arm64` — upload `ee-paper-linux-arm64` instead of `ee-paper-linux-amd64`).

### 2.1 Add a 1 GB Swap Safety File (One-Time Setup)
```bash
sudo fallocate -l 1G /swapfile
sudo chmod 600 /swapfile
sudo mkswap /swapfile
sudo swapon /swapfile
echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab
```

### 2.2 Install Application Directory (2 Ways: Upload Pre-Built Binary OR Build Directly on Linux)

#### Workflow A — Cross-Compile Locally & Upload Single Binary (Recommended for 1 GB VMs)
Build `ee-paper-linux-amd64` / `ee-paper-linux-arm64` on your workstation (`.\build.ps1` on Windows or `./build.sh` on Linux/macOS) and copy it to the VM:
```bash
sudo mkdir -p /opt/ee-paper/data /opt/ee-paper/scripts /opt/ee-paper/web
# Upload ee-paper-linux-amd64, .env, and (if using WhatsApp Auto-Publish) backend/internal/pdf/scripts/pdf_worker.mjs
sudo mv ee-paper-linux-amd64 /opt/ee-paper/
sudo chmod +x /opt/ee-paper/ee-paper-linux-amd64

# Optional: Only needed if WhatsApp server-side PDF ingestion is enabled
curl -fsSL https://deb.nodesource.com/setup_22.x | sudo -E bash -
sudo apt-get install -y nodejs sqlite3
cd /opt/ee-paper/web && sudo npm install --omit=dev mupdf pdfjs-dist

sudo chown -R www-data:www-data /opt/ee-paper
```

#### Workflow B — Clone & Build Directly on the Linux Machine
If building from source directly on a Linux server (ensure the `1G` swapfile from Step 2.1 is active first if the VM only has 1 GB RAM):
```bash
sudo git clone <your-repo-url> /opt/ee-paper
cd /opt/ee-paper
sudo chmod +x ./build.sh
sudo ./build.sh

sudo cp -n .env.example .env
sudo mkdir -p /opt/ee-paper/data
sudo chown -R www-data:www-data /opt/ee-paper
```

### 2.3 Install & Start `systemd` Service
Copy `deploy/ee-paper.service` to `/etc/systemd/system/ee-paper.service`:

```ini
[Unit]
Description=ee-paper Lightweight Digital Newspaper & Magazine Monolith
After=network.target

[Service]
Type=simple
User=www-data
Group=www-data
WorkingDirectory=/opt/ee-paper
ExecStart=/opt/ee-paper/ee-paper-linux-amd64
Restart=always
RestartSec=3
Environment=PORT=8080
Environment=DATA_DIR=/opt/ee-paper/data
Environment=GOMEMLIMIT=450MiB
MemoryMax=550M
LimitNOFILE=65535
# Uncomment the line below when AUTO_TLS=true so www-data can bind ports 80 & 443:
# AmbientCapabilities=CAP_NET_BIND_SERVICE

[Install]
WantedBy=multi-user.target
```

Enable and start:
```bash
sudo systemctl daemon-reload
sudo systemctl enable --now ee-paper
curl -s http://127.0.0.1:8080/api/v1/health
```

---

## 3. Backups, Disk Management & Upgrades

### Hot SQLite `WAL` Backups (Zero Downtime)
Run via daily cron:
```bash
mkdir -p /opt/backups
sqlite3 /opt/ee-paper/data/ee-paper.db ".backup '/opt/backups/ee-paper-$(date +%F).db'"
rsync -a --delete /opt/ee-paper/data/storage/ /opt/backups/storage/
```

### Controlling Disk Growth on 30 GB Free-Tier Disks
- Keep **`keep_raw_pdf = false`** (default) so only compact WebP/JPEG pages (`~150–250 KB/page`) are retained instead of `10–30 MB` print PDFs. A 4-page daily paper uses `<1 MB/day` (`~350 MB/year`!).
- Optionally set **`retention_days`** per client in `/superadmin` (e.g. `90` or `365` days) for starter plans.

### Zero-Configuration Binary Upgrade
1. Build new binaries locally via `.\build.ps1`.
2. Upload `ee-paper-linux-amd64.new` to `/opt/ee-paper/`.
3. Atomically swap and restart (`<200 ms` downtime):
   ```bash
   sudo mv /opt/ee-paper/ee-paper-linux-amd64.new /opt/ee-paper/ee-paper-linux-amd64
   sudo chmod +x /opt/ee-paper/ee-paper-linux-amd64
   sudo systemctl restart ee-paper
   ```
   Idempotent schema migrations run automatically on startup.
