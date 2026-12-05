import { getActiveTenantQuery } from './api';

export interface TelemetryPayload {
  event_type:
    | 'visit'
    | 'heartbeat'
    | 'page_turn'
    | 'story_open'
    | 'story_read_time'
    | 'whatsapp_share'
    | 'clip_download'
    | 'pdf_download'
    | 'read_aloud';
  edition_id?: string;
  section_id?: string;
  page_number?: number;
  meta_label?: string;
  duration_sec?: number;
}

/**
 * Dispatches an anonymized, zero-cookie reader engagement event to `/api/v1/public/telemetry`.
 * Uses `keepalive: true` (and `navigator.sendBeacon` fallback) so reading-time beacons complete even on tab close.
 */
export function trackReaderEvent(payload: TelemetryPayload): void {
  try {
    const params = new URLSearchParams(window.location.search);
    const tenantSlug = getActiveTenantQuery();
    const q = tenantSlug ? `?tenant=${encodeURIComponent(tenantSlug)}` : '';
    const url = `/api/v1/public/telemetry${q}`;
    const body = JSON.stringify({
      ...payload,
      referrer: document.referrer || '',
      utm_source: params.get('utm_source') || '',
    });

    if (payload.event_type === 'story_read_time' && typeof navigator.sendBeacon === 'function') {
      const blob = new Blob([body], { type: 'application/json' });
      if (navigator.sendBeacon(url, blob)) {
        return;
      }
    }

    fetch(url, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        ...(tenantSlug ? { 'X-Tenant-Slug': tenantSlug } : {}),
      },
      body,
      keepalive: true,
    }).catch(() => {});
  } catch {
    // Telemetry is strictly non-blocking
  }
}
