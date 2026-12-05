---
name: eepaper-multitenant-domains
description: >-
  Manages multi-tenant client onboarding, custom white-label domains, Auto-TLS
  Let's Encrypt certificates, 3-tier feature entitlements, and per-client Daily
  Edition Release Cut-Off Times (night-before upload embargo). Use this skill when
  modifying tenant resolution, domain routing, SuperAdmin controls, or scheduled publishing.
---

# Multi-Tenant Onboarding, Custom Domains & Release Cut-Offs

## Key Source Files

- `backend/internal/models/models.go` — `Tenant`, `ClientFeatures`, `ResolveEffective`, `MaxVisibleEditionDate`, `IsEditionPubliclyLive`, and `AnnotateEditionSchedule`.
- `backend/internal/db/sqlite.go` — `ResolveTenant`, `CreateTenant`, `UpdateTenantSuperAdmin`, and cut-off SQL filters.
- `backend/internal/server/middleware.go` — `resolveTenantMiddleware` and `requireAdmin` tenant isolation.
- `backend/cmd/eepaper/main.go` — Built-in `autocert.Manager` (`AUTO_TLS=true`) with SQLite `HostPolicy`.
- `web/src/pages/SuperAdminPage.tsx` — Platform Super-Admin console (`/superadmin`).

## Core Mechanisms

1. **Custom Domain Routing & Auto-TLS**:
   - Each client has a `domain` field in `tenants` (managed in `/superadmin`).
   - Publishers point either a dedicated root domain (`A` record -> VM IP) or subdomain (`CNAME` `epaper.paper.com` -> platform host).
   - When `AUTO_TLS=true`, `main.go` listens on `:80` and `:443`, validates incoming SNI hosts against `store.ResolveTenant`, and caches Let's Encrypt certs in `./data/certs`.
2. **3-Tier Feature Entitlements**:
   - `CeilingFeatures` (set by Super-Admin per plan) $\cap$ `ChosenFeatures` (toggled by Client Admin in `/admin`) = `Effective` (`tenant.Effective`).
   - Never let a Client Admin enable a capability whose `CeilingFeatures` flag is `false`.
3. **Daily Edition Release Cut-Off Time (Night-Before Embargo)**:
   - Configured per client in `/superadmin` via `publish_cutoff_time` (`""` = Immediate, or `"HH:MM"` 24h such as `"00:00"` midnight or `"05:00"` morning) and `publish_timezone` (e.g. `"Asia/Kolkata"`).
   - Night-before uploads for tomorrow (`2026-11-28`) stay hidden from public readers (`is_scheduled: true`) until `2026-11-28 HH:MM` in `publish_timezone`.
   - Publisher Admins can preview scheduled editions in `/admin` and click **Release Early** (`bypass_cutoff: true`) for special supplements.
