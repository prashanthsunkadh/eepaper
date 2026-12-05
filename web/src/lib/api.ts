export interface ClientFeatures {
  epaper_replica: boolean;
  magazine_flipbook: boolean;
  smart_text_view: boolean;
  archive_search: boolean;
  multi_publications: boolean;
  whatsapp_share: boolean;
  clip_qr_code: boolean;
  page_pdf_download: boolean;
  anti_piracy_watermark: boolean;
  auto_sectioning: boolean;
  legacy_indic_converter: boolean;
  whatsapp_auto_publish: boolean;
  direct_ads: boolean;
  google_adsense: boolean;
  adsense_client_id?: string;
  ebilling: boolean;
  keep_raw_pdf: boolean;
  retention_days: number;
  public_visitor_counter: boolean;
  read_aloud_enabled: boolean;
  comments_enabled: boolean;
  comment_moderation_mode: 'pre_approve' | 'auto_publish';
  reader_paywall_enabled: boolean;
}

export interface Tenant {
  id: string;
  slug: string;
  name: string;
  domain: string;
  tagline: string;
  logo_url: string;
  primary_color: string;
  masthead_bg: string;
  footer_text: string;
  whatsapp_channel_url?: string;
  default_lang: string;
  status: string;
  plan_name: string;
  publish_cutoff_time: string;
  publish_timezone: string;
  ceiling_features: ClientFeatures;
  chosen_features: ClientFeatures;
  features: ClientFeatures;
}

export interface Publication {
  id: string;
  tenant_id: string;
  slug: string;
  name: string;
  pub_type: 'newspaper' | 'magazine';
  language: string;
  description: string;
  is_default: boolean;
}

export interface Edition {
  id: string;
  tenant_id: string;
  publication_id: string;
  publication_name?: string;
  publication_type?: 'newspaper' | 'magazine';
  slug: string;
  title: string;
  edition_date: string;
  status: 'draft' | 'published';
  is_important: boolean;
  bypass_cutoff?: boolean;
  is_scheduled?: boolean;
  scheduled_release_at?: string;
  page_count: number;
  cover_url: string;
  pdf_url?: string;
  views: number;
}

export interface Page {
  id: string;
  edition_id: string;
  page_number: number;
  width: number;
  height: number;
  image_url: string;
  thumb_url: string;
}

export interface SectionBox {
  id?: string;
  section_id?: string;
  page_id: string;
  page_number: number;
  x: number;
  y: number;
  width: number;
  height: number;
  box_role: string;
  reading_order: number;
}

export interface Section {
  id: string;
  tenant_id: string;
  edition_id: string;
  edition_slug?: string;
  edition_title?: string;
  edition_date?: string;
  primary_page_id: string;
  page_number: number;
  slug: string;
  headline: string;
  subheadline?: string;
  category: string;
  body_unicode: string;
  summary: string;
  views: number;
  shares: number;
  boxes: SectionBox[];
}

export interface AdBanner {
  id: string;
  title: string;
  placement: 'top_banner' | 'sidebar' | 'article_footer';
  image_url: string;
  target_url: string;
  sponsor_name: string;
  is_active: boolean;
  impressions: number;
  clicks: number;
}

export interface InvoiceItem {
  description: string;
  quantity: number;
  unit_price: number;
  amount?: number;
}

export interface Invoice {
  id: string;
  invoice_number: string;
  client_name: string;
  client_address: string;
  client_tax_id: string;
  issue_date: string;
  due_date: string;
  currency: string;
  tax_percent: number;
  subtotal: number;
  tax_amount: number;
  total_amount: number;
  notes: string;
  status: string;
  items: InvoiceItem[];
}

export interface SectionComment {
  id: string;
  section_id: string;
  author_name: string;
  content: string;
  status: 'pending' | 'approved' | 'rejected';
  created_at: string;
}

export interface SearchResult {
  section_id: string;
  section_slug: string;
  edition_slug: string;
  edition_title: string;
  edition_date: string;
  page_number: number;
  headline: string;
  category: string;
  snippet: string;
}

export interface WhatsAppSender {
  id: string;
  tenant_id: string;
  phone_e164: string;
  label: string;
  publication_id: string;
  publication_name?: string;
  default_status: 'published' | 'draft';
  replace_same_date: boolean;
  is_active: boolean;
  created_at: string;
}

export interface WhatsAppIngestLog {
  id: string;
  tenant_id: string;
  provider_msg_id: string;
  sender_phone: string;
  caption: string;
  filename: string;
  edition_date: string;
  edition_id?: string;
  edition_slug?: string;
  pages_count: number;
  sections_count: number;
  status: string;
  error_msg?: string;
  created_at: string;
}

export interface WhatsAppConfigInfo {
  meta_webhook_url: string;
  bridge_ingest_url: string;
  verify_token: string;
  cloud_api_configured: boolean;
  default_timezone: string;
}

export interface ActivityEvent {
  id: string;
  tenant_id: string;
  event_type: string;
  edition_id?: string;
  section_id?: string;
  page_number?: number;
  meta_label?: string;
  device_type: string;
  traffic_source: string;
  visitor_hash: string;
  duration_sec?: number;
  created_at: string;
}

export interface DailyTrafficRow {
  day_date: string;
  unique_visitors: number;
  page_views: number;
  story_reads: number;
  whatsapp_shares: number;
  pdf_downloads: number;
  search_queries: number;
  ad_clicks: number;
  mobile_views: number;
  desktop_views: number;
  tablet_views: number;
  source_direct: number;
  source_whatsapp: number;
  source_search: number;
  source_social: number;
  source_referral: number;
  total_read_seconds: number;
}

export interface TopStoryStat {
  section_id: string;
  section_slug: string;
  edition_slug: string;
  edition_date: string;
  page_number: number;
  headline: string;
  category: string;
  views: number;
  shares: number;
}

export interface ReaderStats {
  live_visitors: number;
  total_visitors: number;
  total_views: number;
}

export interface TenantTrafficOverview {
  live_visitors?: number;
  today: DailyTrafficRow;
  last_7d: DailyTrafficRow;
  last_30d: DailyTrafficRow;
  all_time?: DailyTrafficRow;
  daily_series: DailyTrafficRow[];
  top_stories: TopStoryStat[];
  recent_events: ActivityEvent[];
}

export interface RegisteredUserRecord {
  id: string;
  tenant_id?: string;
  tenant_name: string;
  tenant_slug: string;
  username: string;
  email: string;
  full_name: string;
  role: 'superadmin' | 'tenant_admin' | 'editor' | 'reader' | string;
  created_at: string;
}

export interface BootstrapPayload {
  tenant: Tenant;
  available_pubs: Publication[];
  editions: Edition[];
  active_edition: Edition | null;
  pages: Page[];
  sections: Section[];
  ads: AdBanner[];
  demo_tenants: { slug: string; name: string }[];
  is_custom_domain?: boolean;
  reader_stats?: ReaderStats | null;
}

const TOKEN_KEY = 'eepaper_token';
export const AUTH_EXPIRED_EVENT = 'eepaper:auth-expired';

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
  }
}

function isJwtExpired(token: string): boolean {
  const parts = token.split('.');
  if (parts.length !== 3) return false;
  try {
    const b64 = parts[1].replace(/-/g, '+').replace(/_/g, '/');
    const pad = b64 + '='.repeat((4 - (b64.length % 4)) % 4);
    const payload = JSON.parse(atob(pad)) as { exp?: unknown };
    return typeof payload.exp === 'number' && payload.exp * 1000 <= Date.now();
  } catch {
    return false;
  }
}

export function getAuthToken(): string | null {
  const tok = localStorage.getItem(TOKEN_KEY);
  if (tok && isJwtExpired(tok)) {
    localStorage.removeItem(TOKEN_KEY);
    return null;
  }
  return tok;
}

export function setAuthToken(token: string | null) {
  if (token) localStorage.setItem(TOKEN_KEY, token);
  else localStorage.removeItem(TOKEN_KEY);
}

function notifyAuthExpiredIfUnauthorized(status: number, path: string) {
  if (status === 401 && !path.startsWith('/api/v1/auth/login')) {
    setAuthToken(null);
    window.dispatchEvent(new Event(AUTH_EXPIRED_EVENT));
  }
}

export function getActiveTenantQuery(): string {
  const params = new URLSearchParams(window.location.search);
  return params.get('tenant') || '';
}

export async function apiFetch<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers || {});
  const tok = getAuthToken();
  if (tok && !headers.has('Authorization')) {
    headers.set('Authorization', `Bearer ${tok}`);
  }
  const tenantSlug = getActiveTenantQuery();
  if (tenantSlug && !headers.has('X-Tenant-Slug')) {
    headers.set('X-Tenant-Slug', tenantSlug);
  }
  if (init.body && !(init.body instanceof FormData) && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  const res = await fetch(path, { ...init, headers });
  if (!res.ok) {
    let msg = `HTTP ${res.status}`;
    try {
      const data = await res.json();
      if (data.error) msg = data.error;
    } catch {
      // ignore
    }
    notifyAuthExpiredIfUnauthorized(res.status, path);
    throw new ApiError(res.status, msg);
  }
  return res.json() as Promise<T>;
}

export async function downloadAuthorizedFile(path: string, fallbackFilename: string): Promise<void> {
  const headers = new Headers();
  const tok = getAuthToken();
  if (tok) {
    headers.set('Authorization', `Bearer ${tok}`);
  }
  const tenantSlug = getActiveTenantQuery();
  if (tenantSlug) {
    headers.set('X-Tenant-Slug', tenantSlug);
  }
  const res = await fetch(path, { headers });
  if (!res.ok) {
    let msg = `Download failed (HTTP ${res.status})`;
    try {
      const data = await res.json();
      if (data.error) msg = data.error;
    } catch {
      // ignore
    }
    notifyAuthExpiredIfUnauthorized(res.status, path);
    throw new ApiError(res.status, msg);
  }
  const disp = res.headers.get('Content-Disposition') || '';
  const match = disp.match(/filename="?([^"]+)"?/i);
  const filename = match?.[1] || fallbackFilename;
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
