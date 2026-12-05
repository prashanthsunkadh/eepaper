---
name: eepaper-sharing-monetization
description: >-
  Works with viral WhatsApp newspaper clippings, QR code compositing, dynamic
  server-side OpenGraph cards, FTS5 archive search, Direct Sponsor Ads, and GST
  Ad eBilling invoices. Use this skill when editing story sharing cards, social
  meta tags, archive search, ad placements, or publisher invoicing.
---

# Viral Sharing, OpenGraph, Search & Monetization

## Key Source Files

- `backend/internal/clipper/` — Lazy Pure-Go image compositor for Branded Newspaper Clippings (`EnsureBrandedClip` with masthead header, date/page stamp, cropped story boxes, and scannable QR code) and `1200x630` OpenGraph cards (`EnsureOpenGraphCard`).
- `backend/internal/server/opengraph.go` — `serveSPAWithOpenGraph` (`<1 ms` dynamic `<meta property="og:*">` injection on `/e/{editionSlug}` and `/e/{editionSlug}/s/{sectionSlug}`).
- `backend/internal/server/handlers_public.go` — `/api/v1/public/share/clip/{sectionID}.png`, `/api/v1/public/share/og/{sectionID}.jpg`, `/api/v1/public/search`, and ad impression/click counters.
- `backend/internal/server/handlers_admin.go` — Sponsor ad banner uploads (`/api/v1/admin/ads`) and GST invoice generation (`/api/v1/admin/invoices`).

## Implementation Guidelines

1. **Lazy Disk Caching for Clippings & OG Cards**:
   - Never pre-render clippings for every story during PDF upload (protects 1 GB RAM & 30 GB disk on Free-Tier VMs).
   - Render on first share request and cache under `data/storage/clips/` with `Cache-Control: public, max-age=86400`.
   - Invalidate cached clip/OG files whenever a section's boxes or headline are updated in `/admin`.
2. **Batched In-Memory Analytics Counters**:
   - Record views, shares, ad impressions, and ad clicks via `Store.Record*` in-memory maps (flushed every 8 seconds in `counterFlushLoop`) — never run synchronous `UPDATE` writes inside `GET` reader endpoints.
3. **Embargo Protection on Direct Share URLs**:
   - Ensure `handleShareClip`, `handleShareOG`, and `serveSPAWithOpenGraph` check `tenant.IsEditionPubliclyLive(ed, time.Now())` (allowing authenticated admin preview via `isAdminPreviewAllowed`).
