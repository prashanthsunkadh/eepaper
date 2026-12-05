import React, { useEffect, useState } from 'react';
import {
  Shield,
  Plus,
  Save,
  ExternalLink,
  LogOut,
  CheckCircle2,
  Clock,
  Users,
  BarChart3,
  Download,
  Building2,
  Search,
} from 'lucide-react';
import {
  ApiError,
  AUTH_EXPIRED_EVENT,
  apiFetch,
  downloadAuthorizedFile,
  getAuthToken,
  setAuthToken,
  type ClientFeatures,
  type DailyTrafficRow,
  type RegisteredUserRecord,
  type Tenant,
  type TenantTrafficOverview,
} from '../lib/api';
import { TrafficAnalyticsPanel } from '../components/TrafficAnalyticsPanel';

type SuperTab = 'clients' | 'users' | 'traffic';

const CEILING_KEYS: { key: keyof ClientFeatures; label: string }[] = [
  { key: 'epaper_replica', label: 'Broadsheet Replica' },
  { key: 'magazine_flipbook', label: 'Magazine Flipbook' },
  { key: 'smart_text_view', label: 'Smart Mobile Text' },
  { key: 'archive_search', label: 'FTS5 Archive Search' },
  { key: 'multi_publications', label: 'Multi-Publications' },
  { key: 'whatsapp_share', label: 'WhatsApp Clipping' },
  { key: 'clip_qr_code', label: 'Clip QR Code' },
  { key: 'anti_piracy_watermark', label: 'Anti-Piracy Watermark' },
  { key: 'auto_sectioning', label: 'Auto XY-Cut Sectioning' },
  { key: 'legacy_indic_converter', label: 'Indic Font Normalizer' },
  { key: 'whatsapp_auto_publish', label: 'WhatsApp Auto-Publish' },
  { key: 'direct_ads', label: 'Direct Sponsor Ads' },
  { key: 'ebilling', label: 'Publisher eBilling' },
  { key: 'keep_raw_pdf', label: 'Allow Raw PDF Storage' },
  { key: 'public_visitor_counter', label: 'Public Visitor Counter' },
  { key: 'comments_enabled', label: 'Reader Comments (Stage 2)' },
  { key: 'read_aloud_enabled', label: 'Voice Read-Aloud (Phase 2)' },
];

const DEFAULT_CEILING_FEATURES: ClientFeatures = {
  epaper_replica: true,
  magazine_flipbook: true,
  smart_text_view: true,
  archive_search: true,
  multi_publications: true,
  whatsapp_share: true,
  clip_qr_code: true,
  page_pdf_download: true,
  anti_piracy_watermark: true,
  auto_sectioning: true,
  legacy_indic_converter: true,
  whatsapp_auto_publish: true,
  direct_ads: true,
  google_adsense: true,
  ebilling: true,
  keep_raw_pdf: false,
  retention_days: 0,
  public_visitor_counter: true,
  read_aloud_enabled: false,
  comments_enabled: false,
  comment_moderation_mode: 'pre_approve',
  reader_paywall_enabled: false,
};

const ROLE_BADGES: Record<string, string> = {
  superadmin: 'bg-emerald-100 text-emerald-800',
  tenant_admin: 'bg-red-100 text-red-800',
  editor: 'bg-amber-100 text-amber-800',
  reader: 'bg-blue-100 text-blue-800',
};

export const SuperAdminPage: React.FC = () => {
  const [authed, setAuthed] = useState<boolean>(!!getAuthToken());
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [err, setErr] = useState('');

  const [tab, setTab] = useState<SuperTab>('clients');
  const [tenants, setTenants] = useState<Tenant[]>([]);
  const [users, setUsers] = useState<RegisteredUserRecord[]>([]);
  const [stats, setStats] = useState<Record<string, number>>({});
  const [tenantTraffic, setTenantTraffic] = useState<Record<string, DailyTrafficRow>>({});
  const [trafficOverview, setTrafficOverview] = useState<TenantTrafficOverview | null>(null);
  const [trafficScopeTenantId, setTrafficScopeTenantId] = useState<string>('');
  const [selected, setSelected] = useState<Tenant | null>(null);
  const [toast, setToast] = useState('');

  // Registered Users filters
  const [userSearch, setUserSearch] = useState('');
  const [userRoleFilter, setUserRoleFilter] = useState('all');
  const [userTenantFilter, setUserTenantFilter] = useState('all');

  // New Client Provisioning Modal
  const [showCreate, setShowCreate] = useState(false);
  const [newName, setNewName] = useState('');
  const [newSlug, setNewSlug] = useState('');
  const [newDomain, setNewDomain] = useState('');
  const [newPlan, setNewPlan] = useState('Regional Pro');
  const [newCutoff, setNewCutoff] = useState('');
  const [newTimezone, setNewTimezone] = useState('Asia/Kolkata');
  const [newAdminUser, setNewAdminUser] = useState('');
  const [newAdminPass, setNewAdminPass] = useState('');

  const notify = (m: string) => {
    setToast(m);
    setTimeout(() => setToast(''), 3000);
  };

  const loadDashboard = async () => {
    try {
      const res = await apiFetch<{
        tenants: Tenant[];
        stats: Record<string, number>;
        users?: RegisteredUserRecord[];
        tenant_traffic?: Record<string, DailyTrafficRow>;
        platform_traffic?: TenantTrafficOverview;
      }>('/api/v1/superadmin/dashboard');
      setTenants(res.tenants || []);
      setStats(res.stats || {});
      setUsers(res.users || []);
      setTenantTraffic(res.tenant_traffic || {});
      if (!trafficScopeTenantId && res.platform_traffic) {
        setTrafficOverview(res.platform_traffic);
      }
      if (!selected && res.tenants?.length > 0) {
        setSelected(res.tenants[0]);
      }
    } catch (e: unknown) {
      setAuthToken(null);
      setAuthed(false);
      if (e instanceof ApiError && (e.status === 401 || e.status === 403)) {
        setErr('Your session has expired. Please sign in again.');
      }
    }
  };

  const loadScopedTraffic = async (tenantId: string) => {
    const qs = tenantId ? `?tenant_id=${encodeURIComponent(tenantId)}` : '';
    const data = await apiFetch<TenantTrafficOverview>(`/api/v1/superadmin/traffic${qs}`);
    setTrafficOverview(data);
  };

  useEffect(() => {
    const onAuthExpired = () => {
      setAuthed(false);
      setErr('Your session has expired. Please sign in again.');
    };
    window.addEventListener(AUTH_EXPIRED_EVENT, onAuthExpired);
    return () => window.removeEventListener(AUTH_EXPIRED_EVENT, onAuthExpired);
  }, []);

  useEffect(() => {
    if (authed) loadDashboard();
  }, [authed]);

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setErr('');
    try {
      const res = await apiFetch<{ token: string }>('/api/v1/auth/login', {
        method: 'POST',
        body: JSON.stringify({ username, password }),
      });
      setAuthToken(res.token);
      setAuthed(true);
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : 'SuperAdmin login failed');
    }
  };

  const handleSaveClientCeiling = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selected) return;
    const updated = await apiFetch<Tenant>(`/api/v1/superadmin/tenants/${selected.id}`, {
      method: 'PUT',
      body: JSON.stringify({
        name: selected.name,
        domain: selected.domain,
        status: selected.status,
        plan_name: selected.plan_name,
        publish_cutoff_time: selected.publish_cutoff_time || '',
        publish_timezone: selected.publish_timezone || 'Asia/Kolkata',
        ceiling_features: selected.ceiling_features,
      }),
    });
    setTenants((prev) => prev.map((t) => (t.id === updated.id ? updated : t)));
    setSelected(updated);
    notify(`Updated feature entitlements for ${updated.name}!`);
  };

  const handleCreateTenant = async (e: React.FormEvent) => {
    e.preventDefault();
    const created = await apiFetch<Tenant>('/api/v1/superadmin/tenants', {
      method: 'POST',
      body: JSON.stringify({
        name: newName,
        slug: newSlug,
        domain: newDomain,
        plan_name: newPlan,
        default_lang: 'en',
        publish_cutoff_time: newCutoff,
        publish_timezone: newTimezone,
        admin_username: newAdminUser,
        admin_email: `${newAdminUser}@${newSlug || 'client'}.local`,
        admin_password: newAdminPass,
        ceiling_features: tenants[0]?.ceiling_features || DEFAULT_CEILING_FEATURES,
      }),
    });
    setShowCreate(false);
    setNewName('');
    setNewSlug('');
    setNewDomain('');
    setNewAdminUser('');
    setNewAdminPass('');
    await loadDashboard();
    setSelected(created);
    notify(`Provisioned new newspaper client: ${created.name}!`);
  };

  const triggerExport = async (format: 'csv' | 'json', dataset: string, tenantId = '') => {
    try {
      const params = new URLSearchParams({ format, dataset });
      if (tenantId) params.set('tenant_id', tenantId);
      const today = new Date().toISOString().slice(0, 10);
      await downloadAuthorizedFile(
        `/api/v1/superadmin/export?${params.toString()}`,
        `kolara-patrike-${dataset}-${today}.${format}`,
      );
      notify(`Downloaded ${dataset} (${format.toUpperCase()})`);
    } catch (e: unknown) {
      notify(e instanceof Error ? e.message : 'Export failed');
    }
  };

  const filteredUsers = users.filter((u) => {
    if (userRoleFilter !== 'all' && u.role !== userRoleFilter) return false;
    if (userTenantFilter !== 'all' && (u.tenant_id || 'platform') !== userTenantFilter) return false;
    const q = userSearch.trim().toLowerCase();
    if (!q) return true;
    return (
      u.username.toLowerCase().includes(q) ||
      u.full_name.toLowerCase().includes(q) ||
      u.email.toLowerCase().includes(q) ||
      u.tenant_name.toLowerCase().includes(q)
    );
  });

  if (!authed) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-slate-950 p-4">
        <form onSubmit={handleLogin} className="w-full max-w-md rounded-2xl bg-white p-8 shadow-2xl space-y-4">
          <div className="flex items-center gap-2 text-emerald-700 font-bold text-xs uppercase">
            <Shield className="h-4 w-4" /> Platform Operator Console
          </div>
          <h1 className="text-2xl font-black text-slate-900">SuperAdmin Sign In</h1>
          <p className="text-xs text-slate-500">
            Sign in with your platform superadmin credentials.
          </p>
          {err && <p className="text-xs text-red-600 font-semibold">{err}</p>}
          <input
            required
            placeholder="SuperAdmin username"
            autoComplete="username"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            className="w-full rounded-lg border border-slate-300 px-3.5 py-2 text-sm"
          />
          <input
            required
            type="password"
            placeholder="Password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className="w-full rounded-lg border border-slate-300 px-3.5 py-2 text-sm"
          />
          <button type="submit" className="w-full rounded-lg bg-emerald-700 py-2.5 text-sm font-bold text-white cursor-pointer">
            Enter Platform Console
          </button>
          <div className="text-center">
            <a href="/" className="text-xs text-slate-500 hover:underline">
              ← Return to Public Reader
            </a>
          </div>
        </form>
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-slate-100 flex flex-col">
      <header className="bg-slate-950 text-white px-6 py-3.5 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <Shield className="h-5 w-5 text-emerald-400" />
          <span className="font-bold text-sm">Kolara Patrike Platform Console</span>
        </div>
        <div className="flex flex-wrap items-center gap-2.5 text-xs">
          <button
            type="button"
            onClick={() => triggerExport('json', 'all')}
            className="flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 font-bold text-slate-200 hover:bg-slate-800 cursor-pointer"
          >
            <Download className="h-3.5 w-3.5 text-emerald-400" /> Export All Data (JSON)
          </button>
          <button
            onClick={() => setShowCreate(true)}
            className="flex items-center gap-1 rounded-lg bg-emerald-600 px-3.5 py-1.5 font-bold text-white hover:bg-emerald-500 cursor-pointer"
          >
            <Plus className="h-3.5 w-3.5" /> Onboard New Client
          </button>
          <button
            onClick={() => {
              fetch('/api/v1/auth/logout', { method: 'POST' }).catch(() => {});
              setAuthToken(null);
              setAuthed(false);
            }}
            className="flex items-center gap-1 text-slate-400 hover:text-white cursor-pointer ml-1"
          >
            <LogOut className="h-4 w-4" /> Sign Out
          </button>
        </div>
      </header>

      {toast && (
        <div className="fixed bottom-5 right-5 z-50 flex items-center gap-2 rounded-xl bg-slate-900 px-4 py-3 text-xs font-bold text-white shadow-xl">
          <CheckCircle2 className="h-4 w-4 text-emerald-400" /> {toast}
        </div>
      )}

      <main className="mx-auto w-full max-w-7xl p-6 space-y-6">
        {/* Platform Telemetry Strip */}
        <div className="grid grid-cols-2 sm:grid-cols-4 lg:grid-cols-7 gap-3">
          {[
            { label: 'Active Clients', val: stats.tenants || 0 },
            { label: 'Registered Users', val: stats.users || users.length },
            { label: 'Editions', val: stats.editions || 0 },
            { label: 'Pages Hosted', val: stats.pages || 0 },
            { label: 'News Sections', val: stats.sections || 0 },
            { label: 'Edition Views', val: stats.views || 0 },
            { label: 'WhatsApp Clips', val: stats.shares || 0 },
          ].map((k) => (
            <div key={k.label} className="rounded-xl bg-white p-4 border border-slate-200 shadow-2xs">
              <p className="text-[11px] font-semibold text-slate-500 uppercase">{k.label}</p>
              <p className="text-2xl font-black text-slate-900 mt-1">{k.val.toLocaleString()}</p>
            </div>
          ))}
        </div>

        {/* SuperAdmin Section Tabs */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 pb-3">
          <div className="flex flex-wrap items-center gap-2 text-xs font-bold">
            <button
              type="button"
              onClick={() => setTab('clients')}
              className={`flex items-center gap-1.5 rounded-lg px-4 py-2 cursor-pointer transition ${
                tab === 'clients'
                  ? 'bg-slate-900 text-white shadow-2xs'
                  : 'bg-white text-slate-700 border border-slate-200 hover:bg-slate-50'
              }`}
            >
              <Building2 className="h-4 w-4" /> Clients &amp; Policy ({tenants.length})
            </button>
            <button
              type="button"
              onClick={() => setTab('users')}
              className={`flex items-center gap-1.5 rounded-lg px-4 py-2 cursor-pointer transition ${
                tab === 'users'
                  ? 'bg-slate-900 text-white shadow-2xs'
                  : 'bg-white text-slate-700 border border-slate-200 hover:bg-slate-50'
              }`}
            >
              <Users className="h-4 w-4" /> Registered Users ({users.length})
            </button>
            <button
              type="button"
              onClick={() => setTab('traffic')}
              className={`flex items-center gap-1.5 rounded-lg px-4 py-2 cursor-pointer transition ${
                tab === 'traffic'
                  ? 'bg-slate-900 text-white shadow-2xs'
                  : 'bg-white text-slate-700 border border-slate-200 hover:bg-slate-50'
              }`}
            >
              <BarChart3 className="h-4 w-4" /> Traffic &amp; Activity Details
            </button>
          </div>
        </div>

        {/* TAB 1: Clients & Per-Client Entitlement Matrix */}
        {tab === 'clients' && (
          <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
            <div className="rounded-2xl bg-white p-5 border border-slate-200 space-y-2.5 h-fit">
              <h2 className="font-bold text-sm text-slate-900 mb-2">Newspaper &amp; Magazine Clients</h2>
              {tenants.map((t) => (
                <div
                  key={t.id}
                  onClick={() => setSelected(t)}
                  className={`cursor-pointer rounded-xl border p-3.5 transition ${
                    selected?.id === t.id ? 'border-emerald-600 bg-emerald-50/40' : 'border-slate-200 hover:bg-slate-50'
                  }`}
                >
                  <div className="flex items-center justify-between">
                    <span className="font-bold text-sm text-slate-900">{t.name}</span>
                    <span
                      className={`rounded px-2 py-0.5 text-[10px] font-bold uppercase ${
                        t.status === 'active' ? 'bg-emerald-100 text-emerald-800' : 'bg-red-100 text-red-700'
                      }`}
                    >
                      {t.status}
                    </span>
                  </div>
                  <div className="flex items-center justify-between text-xs text-slate-500 mt-1">
                    <span>
                      Slug: {t.slug}
                      {t.publish_cutoff_time
                        ? ` • Cut-off ${t.publish_cutoff_time}`
                        : ' • Immediate'}
                    </span>
                    <a
                      href={t.domain ? `https://${t.domain}` : `/?tenant=${t.slug}`}
                      target="_blank"
                      rel="noreferrer"
                      onClick={(e) => e.stopPropagation()}
                      className="flex items-center gap-1 text-emerald-700 font-semibold hover:underline"
                    >
                      Open Portal <ExternalLink className="h-3 w-3" />
                    </a>
                  </div>
                  <div className="mt-2 pt-2 border-t border-slate-100 flex items-center justify-between text-[11px] text-slate-600">
                    <span>
                      7d Visitors: <strong className="text-slate-900">{tenantTraffic[t.id]?.unique_visitors || 0}</strong>
                    </span>
                    <span>
                      Views: <strong className="text-slate-900">{tenantTraffic[t.id]?.page_views || 0}</strong>
                    </span>
                    <span>
                      Reads: <strong className="text-emerald-700">{tenantTraffic[t.id]?.story_reads || 0}</strong>
                    </span>
                  </div>
                </div>
              ))}
            </div>

            {selected && (
              <form
                onSubmit={handleSaveClientCeiling}
                className="lg:col-span-2 rounded-2xl bg-white p-6 border border-slate-200 space-y-5"
              >
                <div className="flex items-center justify-between border-b pb-4">
                  <div>
                    <h2 className="font-bold text-base text-slate-900">
                      Client Entitlements &amp; Custom Domain — {selected.name}
                    </h2>
                    <p className="text-xs text-slate-500">
                      Control which modules this client is permitted to enable in their Admin Studio.
                    </p>
                  </div>
                  <button
                    type="submit"
                    className="flex items-center gap-1.5 rounded-lg bg-emerald-700 px-4 py-2 text-xs font-bold text-white hover:bg-emerald-800 cursor-pointer"
                  >
                    <Save className="h-4 w-4" /> Save Client Ceilings
                  </button>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                  <div>
                    <label className="block text-xs font-bold text-slate-700 mb-1">Custom Domain</label>
                    <input
                      placeholder="epaper.clientpaper.com"
                      value={selected.domain}
                      onChange={(e) => setSelected({ ...selected, domain: e.target.value })}
                      className="w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-bold text-slate-700 mb-1">Subscription Tier</label>
                    <input
                      value={selected.plan_name}
                      onChange={(e) => setSelected({ ...selected, plan_name: e.target.value })}
                      className="w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-bold text-slate-700 mb-1">Account Status</label>
                    <select
                      value={selected.status}
                      onChange={(e) => setSelected({ ...selected, status: e.target.value })}
                      className="w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
                    >
                      <option value="active">Active</option>
                      <option value="suspended">Suspended</option>
                    </select>
                  </div>
                </div>

                {selected.domain && (
                  <div className="rounded-xl bg-slate-50 border border-slate-200 p-3.5 text-xs text-slate-700 space-y-1">
                    <p className="font-bold text-slate-900">
                      White-Label Custom Domain Active: <code>{selected.domain}</code> (and{' '}
                      <code>www.{selected.domain.replace(/^www\./i, '')}</code>)
                    </p>
                    <p className="text-[11px] text-slate-600">
                      DNS Setup: Point an <strong>A record</strong> (for apex domains) to your VM IP or a{' '}
                      <strong>CNAME record</strong> (for subdomains like <code>epaper.*</code>) to your platform hostname.
                      With <code>AUTO_TLS=true</code>, Let&apos;s Encrypt HTTPS provisions automatically and{' '}
                      <code>?tenant=</code> / cross-client UI are strictly disabled on this domain.
                    </p>
                  </div>
                )}

                {/* Per-Client Scheduled Release Cut-Off Time (Night-Before Embargo) */}
                <div className="rounded-xl bg-amber-50/70 border border-amber-200 p-4 space-y-3">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <h3 className="font-bold text-xs text-slate-900 flex items-center gap-1.5">
                        <Clock className="h-4 w-4 text-amber-700" />
                        Daily Edition Release Cut-Off Time (Night-Before Upload Embargo)
                      </h3>
                      <p className="text-[11px] text-slate-600 mt-0.5">
                        When set, future-dated or early-morning PDFs sent via WhatsApp or Studio stay hidden from public
                        readers until this exact local time on the edition date.
                      </p>
                    </div>
                    <div className="flex items-center gap-1.5 text-[11px]">
                      {[
                        { label: 'Immediate', val: '' },
                        { label: '12:00 AM', val: '00:00' },
                        { label: '05:00 AM', val: '05:00' },
                        { label: '06:00 AM', val: '06:00' },
                      ].map((preset) => (
                        <button
                          key={preset.label}
                          type="button"
                          onClick={() => setSelected({ ...selected, publish_cutoff_time: preset.val })}
                          className={`rounded-md px-2.5 py-1 font-bold border cursor-pointer ${
                            (selected.publish_cutoff_time || '') === preset.val
                              ? 'bg-amber-700 text-white border-amber-700'
                              : 'bg-white text-slate-700 border-slate-300 hover:bg-slate-50'
                          }`}
                        >
                          {preset.label}
                        </button>
                      ))}
                    </div>
                  </div>

                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <div>
                      <label className="block text-[11px] font-bold text-slate-700 mb-1">
                        Custom Daily Release Time (24h HH:MM — leave empty for Immediate)
                      </label>
                      <input
                        type="time"
                        value={selected.publish_cutoff_time || ''}
                        onChange={(e) => setSelected({ ...selected, publish_cutoff_time: e.target.value })}
                        className="w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm font-mono"
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] font-bold text-slate-700 mb-1">Publisher Timezone</label>
                      <select
                        value={selected.publish_timezone || 'Asia/Kolkata'}
                        onChange={(e) => setSelected({ ...selected, publish_timezone: e.target.value })}
                        className="w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm"
                      >
                        <option value="Asia/Kolkata">Asia/Kolkata (IST +05:30)</option>
                        <option value="UTC">UTC (+00:00)</option>
                        <option value="Asia/Dubai">Asia/Dubai (+04:00)</option>
                        <option value="Asia/Singapore">Asia/Singapore (+08:00)</option>
                        <option value="Europe/London">Europe/London (GMT/BST)</option>
                        <option value="America/New_York">America/New_York (EST/EDT)</option>
                      </select>
                    </div>
                  </div>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-3 gap-2.5 pt-2">
                  {CEILING_KEYS.map((item) => (
                    <label
                      key={item.key}
                      className="flex items-center justify-between rounded-lg border border-slate-200 px-3 py-2.5 text-xs font-semibold cursor-pointer hover:bg-slate-50"
                    >
                      <span>{item.label}</span>
                      <input
                        type="checkbox"
                        checked={Boolean(selected.ceiling_features[item.key])}
                        onChange={(e) =>
                          setSelected({
                            ...selected,
                            ceiling_features: {
                              ...selected.ceiling_features,
                              [item.key]: e.target.checked,
                            },
                          })
                        }
                        className="h-4 w-4 accent-emerald-700"
                      />
                    </label>
                  ))}
                </div>
              </form>
            )}
          </div>
        )}

        {/* TAB 2: Registered Users Directory & Export */}
        {tab === 'users' && (
          <div className="rounded-2xl bg-white p-6 border border-slate-200 space-y-4 shadow-2xs">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <h2 className="font-bold text-base text-slate-900 flex items-center gap-2">
                  <Users className="h-5 w-5 text-emerald-700" />
                  Registered Users Directory ({filteredUsers.length})
                </h2>
                <p className="text-xs text-slate-500 mt-0.5">
                  All platform superadmins, client admins, editors, and registered reader accounts across publications.
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-2 text-xs">
                <button
                  type="button"
                  onClick={() =>
                    triggerExport('csv', 'users', userTenantFilter !== 'all' && userTenantFilter !== 'platform' ? userTenantFilter : '')
                  }
                  className="flex items-center gap-1.5 rounded-lg bg-emerald-700 px-3.5 py-2 font-bold text-white hover:bg-emerald-800 cursor-pointer"
                >
                  <Download className="h-3.5 w-3.5" /> Download Users CSV
                </button>
                <button
                  type="button"
                  onClick={() =>
                    triggerExport('json', 'users', userTenantFilter !== 'all' && userTenantFilter !== 'platform' ? userTenantFilter : '')
                  }
                  className="flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3.5 py-2 font-bold text-slate-700 hover:bg-slate-50 cursor-pointer"
                >
                  <Download className="h-3.5 w-3.5" /> Download Users JSON
                </button>
              </div>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <div className="relative">
                <Search className="h-4 w-4 text-slate-400 absolute left-3 top-2.5" />
                <input
                  placeholder="Search username, full name, email..."
                  value={userSearch}
                  onChange={(e) => setUserSearch(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 pl-9 pr-3 py-2 text-xs"
                />
              </div>
              <select
                value={userRoleFilter}
                onChange={(e) => setUserRoleFilter(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-xs font-semibold"
              >
                <option value="all">All Roles</option>
                <option value="superadmin">SuperAdmin</option>
                <option value="tenant_admin">Client Admin</option>
                <option value="editor">Editor</option>
                <option value="reader">Registered Reader</option>
              </select>
              <select
                value={userTenantFilter}
                onChange={(e) => setUserTenantFilter(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-xs font-semibold"
              >
                <option value="all">All Clients &amp; Platform</option>
                <option value="platform">Platform Operators</option>
                {tenants.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.name}
                  </option>
                ))}
              </select>
            </div>

            <div className="overflow-x-auto border border-slate-200 rounded-xl">
              <table className="w-full text-left text-xs">
                <thead className="bg-slate-50 text-slate-600 uppercase text-[11px] border-b border-slate-200">
                  <tr>
                    <th className="px-4 py-3 font-bold">Full Name</th>
                    <th className="px-4 py-3 font-bold">Username</th>
                    <th className="px-4 py-3 font-bold">Email</th>
                    <th className="px-4 py-3 font-bold">Role</th>
                    <th className="px-4 py-3 font-bold">Client / Scope</th>
                    <th className="px-4 py-3 font-bold">Registered</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {filteredUsers.length === 0 ? (
                    <tr>
                      <td colSpan={6} className="px-4 py-8 text-center text-slate-400">
                        No registered users match your current filter.
                      </td>
                    </tr>
                  ) : (
                    filteredUsers.map((u) => (
                      <tr key={u.id} className="hover:bg-slate-50/70">
                        <td className="px-4 py-3 font-bold text-slate-900">{u.full_name || '—'}</td>
                        <td className="px-4 py-3 font-mono text-slate-700">{u.username}</td>
                        <td className="px-4 py-3 text-slate-600">{u.email || '—'}</td>
                        <td className="px-4 py-3">
                          <span
                            className={`rounded px-2 py-0.5 text-[10px] font-bold uppercase ${
                              ROLE_BADGES[u.role] || 'bg-slate-100 text-slate-700'
                            }`}
                          >
                            {u.role}
                          </span>
                        </td>
                        <td className="px-4 py-3 font-medium text-slate-700">{u.tenant_name || 'Platform'}</td>
                        <td className="px-4 py-3 font-mono text-[11px] text-slate-500">
                          {u.created_at ? new Date(u.created_at).toLocaleString() : '—'}
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>
        )}

        {/* TAB 3: Full Platform / Per-Client Traffic Analytics & Downloads */}
        {tab === 'traffic' && (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl bg-white p-4 border border-slate-200 shadow-2xs">
              <div className="flex flex-wrap items-center gap-2 text-xs">
                <span className="font-bold text-slate-700">Traffic Scope:</span>
                <select
                  value={trafficScopeTenantId}
                  onChange={async (e) => {
                    const nextId = e.target.value;
                    setTrafficScopeTenantId(nextId);
                    await loadScopedTraffic(nextId);
                  }}
                  className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 font-semibold text-slate-800"
                >
                  <option value="">All Clients (Platform Total)</option>
                  {tenants.map((t) => (
                    <option key={t.id} value={t.id}>
                      {t.name}
                    </option>
                  ))}
                </select>
              </div>

              <div className="flex flex-wrap items-center gap-2 text-xs">
                <button
                  type="button"
                  onClick={() => triggerExport('csv', 'traffic_daily', trafficScopeTenantId)}
                  className="flex items-center gap-1.5 rounded-lg bg-emerald-700 px-3.5 py-2 font-bold text-white hover:bg-emerald-800 cursor-pointer"
                >
                  <Download className="h-3.5 w-3.5" /> Download Daily Traffic CSV
                </button>
                <button
                  type="button"
                  onClick={() => triggerExport('csv', 'activity_events', trafficScopeTenantId)}
                  className="flex items-center gap-1.5 rounded-lg bg-slate-900 px-3.5 py-2 font-bold text-white hover:bg-slate-800 cursor-pointer"
                >
                  <Download className="h-3.5 w-3.5" /> Download Activity Log CSV
                </button>
                <button
                  type="button"
                  onClick={() => triggerExport('json', 'all', trafficScopeTenantId)}
                  className="flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3.5 py-2 font-bold text-slate-700 hover:bg-slate-50 cursor-pointer"
                >
                  <Download className="h-3.5 w-3.5" /> Download Full JSON
                </button>
              </div>
            </div>

            <TrafficAnalyticsPanel
              traffic={trafficOverview}
              onRefresh={() => loadScopedTraffic(trafficScopeTenantId)}
            />
          </div>
        )}
      </main>

      {showCreate && (
        <div
          onClick={() => setShowCreate(false)}
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4"
        >
          <form
            onClick={(e) => e.stopPropagation()}
            onSubmit={handleCreateTenant}
            className="w-full max-w-md rounded-2xl bg-white p-6 shadow-2xl space-y-3.5"
          >
            <h3 className="font-bold text-base">Provision New Publisher Client</h3>
            <input
              required
              placeholder="Newspaper / Magazine Title"
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <input
              placeholder="URL Slug (e.g. kolara-patrike)"
              value={newSlug}
              onChange={(e) => setNewSlug(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <input
              placeholder="Custom White-Label Domain (optional)"
              value={newDomain}
              onChange={(e) => setNewDomain(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <div className="grid grid-cols-2 gap-2.5">
              <div>
                <label className="block text-[11px] font-bold text-slate-600 mb-1">
                  Daily Release Cut-Off (Optional)
                </label>
                <input
                  type="time"
                  value={newCutoff}
                  onChange={(e) => setNewCutoff(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-[11px] font-bold text-slate-600 mb-1">Timezone</label>
                <select
                  value={newTimezone}
                  onChange={(e) => setNewTimezone(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs"
                >
                  <option value="Asia/Kolkata">Asia/Kolkata (IST)</option>
                  <option value="UTC">UTC</option>
                  <option value="Asia/Dubai">Asia/Dubai</option>
                  <option value="Europe/London">Europe/London</option>
                  <option value="America/New_York">America/New_York</option>
                </select>
              </div>
            </div>
            <input
              required
              placeholder="Initial Client Admin Username"
              value={newAdminUser}
              onChange={(e) => setNewAdminUser(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <input
              required
              minLength={6}
              type="password"
              placeholder="Initial Client Admin Password (min 6 chars)"
              value={newAdminPass}
              onChange={(e) => setNewAdminPass(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => setShowCreate(false)}
                className="rounded-lg border px-4 py-2 text-xs font-bold cursor-pointer"
              >
                Cancel
              </button>
              <button
                type="submit"
                className="rounded-lg bg-emerald-700 px-4 py-2 text-xs font-bold text-white cursor-pointer"
              >
                Provision Client
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
};
