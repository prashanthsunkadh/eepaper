import React, { Suspense, lazy, useEffect, useRef, useState } from 'react';
import {
  Upload,
  Layers,
  Sliders,
  Megaphone,
  Receipt,
  BookCopy,
  BookOpen,
  MessageSquare,
  Trash2,
  Plus,
  Merge,
  Save,
  ExternalLink,
  LogOut,
  Star,
  CheckCircle2,
  Printer,
  Smartphone,
  Send,
  BarChart3,
} from 'lucide-react';
import {
  ApiError,
  AUTH_EXPIRED_EVENT,
  apiFetch,
  getActiveTenantQuery,
  getAuthToken,
  setAuthToken,
  type AdBanner,
  type ClientFeatures,
  type Edition,
  type Invoice,
  type Page,
  type Publication,
  type Section,
  type SectionBox,
  type SectionComment,
  type Tenant,
  type TenantTrafficOverview,
  type WhatsAppConfigInfo,
  type WhatsAppIngestLog,
  type WhatsAppSender,
} from '../lib/api';
import { parseDateAndTitleFromFilename, processPDFInBrowser } from '../lib/pdfProcessor';
import { TrafficAnalyticsPanel } from '../components/TrafficAnalyticsPanel';

const AdminHowToUseGuide = lazy(() => import('../components/AdminHowToUseGuide'));

type AdminTab = 'editions' | 'editor' | 'traffic' | 'whatsapp' | 'features' | 'publications' | 'ads' | 'billing' | 'comments' | 'guide';

const FEATURE_META: {
  key: keyof ClientFeatures;
  label: string;
  desc: string;
  phase2?: boolean;
}[] = [
  { key: 'epaper_replica', label: 'Interactive Broadsheet Replica', desc: 'Zoomable page canvas with linked multi-column highlights.' },
  { key: 'magazine_flipbook', label: 'Magazine 2-Page Flipbook', desc: 'Side-by-side glossy spread mode with page-flip transitions.' },
  { key: 'smart_text_view', label: 'Smart Mobile Text View', desc: 'Clean extracted mobile typography with Paper/Sepia/Dark themes.' },
  { key: 'archive_search', label: 'Full-Archive Instant Search (FTS5)', desc: 'Keyword search across all published editions and headlines.' },
  { key: 'multi_publications', label: 'Multiple Sub-Publications', desc: 'Publish regional editions and magazines under one client.' },
  { key: 'whatsapp_share', label: 'WhatsApp & Social Clipping Bar', desc: 'One-tap WhatsApp sharing with server-side OpenGraph cards.' },
  { key: 'clip_qr_code', label: 'Scannable QR Code on Clippings', desc: 'Embeds dynamic QR code linking back to the live digital story.' },
  { key: 'anti_piracy_watermark', label: 'Anti-Piracy Clipping Watermark', desc: 'Stamps subtle copyright & date watermark onto shared clips.' },
  { key: 'page_pdf_download', label: 'Allow Full PDF Download', desc: 'Shows Download PDF link when raw PDF archiving is enabled.' },
  { key: 'auto_sectioning', label: 'Automatic XY-Cut News Sectioning', desc: 'Automatically clusters headlines & columns when uploading a PDF.' },
  { key: 'legacy_indic_converter', label: 'Legacy Indic Font Cleanup', desc: 'Normalizes Nudi/KrutiDev print spacing & ligature artifacts.' },
  { key: 'whatsapp_auto_publish', label: 'WhatsApp Zero-Touch Auto-Publishing', desc: 'Authorized sender phones can WhatsApp the daily PDF + date for automatic hosting.' },
  { key: 'keep_raw_pdf', label: 'Archive Original Raw PDF on Disk', desc: 'Disable on 30GB Free-Tier VMs to save ~70% disk space.' },
  { key: 'public_visitor_counter', label: 'Public Live & Total Visitor Counter', desc: 'Displays Live Now & All-Time Total Visitors badge on the public Reader footer.' },
  { key: 'direct_ads', label: 'Direct Local Sponsor Ad Banners', desc: 'Serve self-managed local advertiser banners with click tracking.' },
  { key: 'ebilling', label: 'Publisher Ad eBilling & Invoices', desc: 'Generate commercial ad invoices with tax calculation & print view.' },
  { key: 'comments_enabled', label: 'Signed-In Reader Comments (Later-Stage Ready)', desc: 'Allows registered readers to comment on individual news sections.', phase2: true },
  { key: 'read_aloud_enabled', label: 'Voice / Read-Aloud Audio (Deferred Phase 2)', desc: 'Reserved toggle for neural voice synthesis in Phase 2.', phase2: true },
];

export const AdminPage: React.FC = () => {
  const [authed, setAuthed] = useState<boolean>(!!getAuthToken());
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [loginErr, setLoginErr] = useState('');

  const [tab, setTab] = useState<AdminTab>('editions');
  const [tenant, setTenant] = useState<Tenant | null>(null);
  const [pubs, setPubs] = useState<Publication[]>([]);
  const [editions, setEditions] = useState<Edition[]>([]);
  const [ads, setAds] = useState<AdBanner[]>([]);
  const [invoices, setInvoices] = useState<Invoice[]>([]);
  const [comments, setComments] = useState<SectionComment[]>([]);
  const [waSenders, setWaSenders] = useState<WhatsAppSender[]>([]);
  const [waLogs, setWaLogs] = useState<WhatsAppIngestLog[]>([]);
  const [waConfig, setWaConfig] = useState<WhatsAppConfigInfo | null>(null);
  const [traffic, setTraffic] = useState<TenantTrafficOverview | null>(null);
  const [toast, setToast] = useState('');

  // WhatsApp Auto-Publish Form & Simulator State
  const [newWaPhone, setNewWaPhone] = useState('+91 ');
  const [newWaLabel, setNewWaLabel] = useState('');
  const [newWaPubId, setNewWaPubId] = useState('');
  const [newWaStatus, setNewWaStatus] = useState<'published' | 'draft'>('published');
  const [newWaReplace, setNewWaReplace] = useState(true);
  const [simPhone, setSimPhone] = useState('');
  const [simCaption, setSimCaption] = useState('');
  const [simBusy, setSimBusy] = useState(false);

  // Upload PDF State
  const [upTitle, setUpTitle] = useState('');
  const [upDate, setUpDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [upPubId, setUpPubId] = useState('');
  const [upImportant, setUpImportant] = useState(false);
  const [upBusy, setUpBusy] = useState(false);
  const [upStatusText, setUpStatusText] = useState('');

  // Visual Multi-Box Section Editor State
  const [editEdition, setEditEdition] = useState<Edition | null>(null);
  const [editPages, setEditPages] = useState<Page[]>([]);
  const [editSections, setEditSections] = useState<Section[]>([]);
  const [editPageNo, setEditPageNo] = useState(1);
  const [selectedSec, setSelectedSec] = useState<Section | null>(null);
  const [drawMode, setDrawMode] = useState<'new_section' | 'add_box_to_selected' | null>(null);
  const [dragStart, setDragStart] = useState<{ x: number; y: number } | null>(null);
  const [dragRect, setDragRect] = useState<{ x: number; y: number; w: number; h: number } | null>(null);
  const [boxEditOp, setBoxEditOp] = useState<{
    secId: string;
    boxIndex: number;
    mode: 'move' | 'nw' | 'ne' | 'sw' | 'se';
    startPt: { x: number; y: number };
    origBox: SectionBox;
  } | null>(null);
  const [mergeTargetId, setMergeTargetId] = useState('');
  const canvasRef = useRef<HTMLDivElement | null>(null);

  // Branding & Features Form
  const [brandName, setBrandName] = useState('');
  const [brandTagline, setBrandTagline] = useState('');
  const [brandPrimary, setBrandPrimary] = useState('#b91c1c');
  const [brandMasthead, setBrandMasthead] = useState('#0f172a');
  const [brandFooter, setBrandFooter] = useState('');
  const [brandWaChannel, setBrandWaChannel] = useState('');
  const [chosenFeat, setChosenFeat] = useState<ClientFeatures | null>(null);

  // Sub-forms (Publication, Ad, Invoice)
  const [newPubName, setNewPubName] = useState('');
  const [newPubType, setNewPubType] = useState<'newspaper' | 'magazine'>('newspaper');
  const [adTitle, setAdTitle] = useState('');
  const [adImage, setAdImage] = useState('/media/ads/demo_banner.jpg');
  const [adTarget, setAdTarget] = useState('https://example.com');
  const [invClient, setInvClient] = useState('');
  const [invDesc, setInvDesc] = useState('Full-Page Color Display Ad');
  const [invPrice, setInvPrice] = useState('25000');
  const [printInvoice, setPrintInvoice] = useState<Invoice | null>(null);

  const notify = (msg: string) => {
    setToast(msg);
    setTimeout(() => setToast(''), 3500);
  };

  const loadOverview = async () => {
    try {
      const res = await apiFetch<{
        tenant: Tenant;
        publications: Publication[];
        editions: Edition[];
        ads: AdBanner[];
        invoices: Invoice[];
        comments: SectionComment[];
        whatsapp_senders: WhatsAppSender[];
        whatsapp_logs: WhatsAppIngestLog[];
        whatsapp_config: WhatsAppConfigInfo;
        traffic: TenantTrafficOverview;
      }>('/api/v1/admin/overview');
      setTenant(res.tenant);
      setPubs(res.publications || []);
      setEditions(res.editions || []);
      setAds(res.ads || []);
      setInvoices(res.invoices || []);
      setComments(res.comments || []);
      setWaSenders(res.whatsapp_senders || []);
      setWaLogs(res.whatsapp_logs || []);
      setWaConfig(res.whatsapp_config || null);
      setTraffic(res.traffic || null);
      if (!upPubId && res.publications?.length > 0) {
        setUpPubId(res.publications[0].id);
      }
      if (!newWaPubId && res.publications?.length > 0) {
        setNewWaPubId(res.publications[0].id);
      }
      if (!simPhone && res.whatsapp_senders?.length > 0) {
        setSimPhone('+' + res.whatsapp_senders[0].phone_e164);
      }
      setBrandName(res.tenant.name);
      setBrandTagline(res.tenant.tagline);
      setBrandPrimary(res.tenant.primary_color);
      setBrandMasthead(res.tenant.masthead_bg);
      setBrandFooter(res.tenant.footer_text);
      setBrandWaChannel(res.tenant.whatsapp_channel_url || '');
      setChosenFeat(res.tenant.chosen_features);
    } catch (err: unknown) {
      const isAuthErr =
        (err instanceof ApiError && (err.status === 401 || err.status === 403)) ||
        (err instanceof Error && /unauth|expired|session|token|401|403|authentication required/i.test(err.message));
      if (isAuthErr) {
        setAuthToken(null);
        setAuthed(false);
        setLoginErr('Your session has expired. Please sign in again.');
      } else {
        notify(err instanceof Error ? err.message : 'Failed to load Studio overview');
      }
    }
  };

  useEffect(() => {
    const onAuthExpired = () => {
      setAuthed(false);
      setTenant(null);
      setLoginErr('Your session has expired. Please sign in again.');
    };
    window.addEventListener(AUTH_EXPIRED_EVENT, onAuthExpired);
    return () => window.removeEventListener(AUTH_EXPIRED_EVENT, onAuthExpired);
  }, []);

  useEffect(() => {
    if (authed) loadOverview();
  }, [authed]);

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoginErr('');
    try {
      const res = await apiFetch<{ token: string }>('/api/v1/auth/login', {
        method: 'POST',
        body: JSON.stringify({ username, password }),
      });
      setAuthToken(res.token);
      setAuthed(true);
    } catch (err: unknown) {
      setLoginErr(err instanceof Error ? err.message : 'Login failed');
    }
  };

  const openVisualEditor = async (editionId: string) => {
    const res = await apiFetch<{ edition: Edition; pages: Page[]; sections: Section[] }>(
      `/api/v1/admin/editions/${editionId}`,
    );
    setEditEdition(res.edition);
    setEditPages(res.pages || []);
    setEditSections(res.sections || []);
    setEditPageNo(1);
    setSelectedSec(res.sections?.[0] || null);
    setTab('editor');
  };

  const handlePDFFileUpload = async (file: File) => {
    setUpBusy(true);
    setUpStatusText('Opening PDF in browser...');
    try {
      const parsedMeta = parseDateAndTitleFromFilename(file.name);
      const todayISO = new Date().toISOString().slice(0, 10);
      const effectiveDate = parsedMeta.date && upDate === todayISO ? parsedMeta.date : upDate;
      if (effectiveDate !== upDate) {
        setUpDate(effectiveDate);
      }
      const effectiveTitle = upTitle.trim() || parsedMeta.title || file.name.replace(/\.pdf$/i, '');

      const processedPages = await processPDFInBrowser(file, (curr, total) => {
        setUpStatusText(`Rendering WebP & extracting layout/boxes: Page ${curr} of ${total}...`);
      });

      setUpStatusText('Uploading compact WebP pages & running Layout-Aware Auto-Sectioner v2...');
      const fd = new FormData();
      fd.append('title', effectiveTitle);
      fd.append('edition_date', effectiveDate);
      fd.append('publication_id', upPubId);
      fd.append('is_important', String(upImportant));
      fd.append('replace_same_date', 'true');
      fd.append('page_count', String(processedPages.length));
      if (tenant?.features.keep_raw_pdf) {
        fd.append('raw_pdf', file);
      }

      for (const p of processedPages) {
        fd.append(`page_${p.pageNumber}_image`, p.imageBlob, `p${p.pageNumber}${p.imageExt}`);
        fd.append(`page_${p.pageNumber}_thumb`, p.thumbBlob, `p${p.pageNumber}_thumb.webp`);
        fd.append(`page_${p.pageNumber}_glyphs`, JSON.stringify(p.glyphs));
        fd.append(`page_${p.pageNumber}_layout`, JSON.stringify(p.layout));
      }

      const created = await apiFetch<{ edition: Edition; pages_count: number; sections_count: number }>(
        '/api/v1/admin/editions/upload',
        { method: 'POST', body: fd },
      );
      setUpTitle('');
      notify(`Published ${created.pages_count} pages with ${created.sections_count} auto-detected news sections!`);
      await loadOverview();
      await openVisualEditor(created.edition.id);
    } catch (err: unknown) {
      notify(err instanceof Error ? err.message : 'PDF upload failed');
    } finally {
      setUpBusy(false);
      setUpStatusText('');
    }
  };

  // Canvas Box Drawing Handlers
  const getRelCoords = (e: React.MouseEvent) => {
    if (!canvasRef.current) return { x: 0, y: 0 };
    const r = canvasRef.current.getBoundingClientRect();
    return {
      x: Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)),
      y: Math.max(0, Math.min(1, (e.clientY - r.top) / r.height)),
    };
  };

  const handleCanvasMouseDown = (e: React.MouseEvent) => {
    if (!drawMode) return;
    const pt = getRelCoords(e);
    setDragStart(pt);
    setDragRect({ x: pt.x, y: pt.y, w: 0, h: 0 });
  };

  const handleCanvasMouseMove = (e: React.MouseEvent) => {
    const pt = getRelCoords(e);
    if (boxEditOp && selectedSec && selectedSec.id === boxEditOp.secId) {
      const dx = pt.x - boxEditOp.startPt.x;
      const dy = pt.y - boxEditOp.startPt.y;
      const ob = boxEditOp.origBox;
      let nx = ob.x;
      let ny = ob.y;
      let nw = ob.width;
      let nh = ob.height;

      if (boxEditOp.mode === 'move') {
        nx = Math.max(0, Math.min(1 - nw, ob.x + dx));
        ny = Math.max(0, Math.min(1 - nh, ob.y + dy));
      } else {
        if (boxEditOp.mode.includes('w')) {
          const right = ob.x + ob.width;
          nx = Math.max(0, Math.min(right - 0.025, ob.x + dx));
          nw = right - nx;
        }
        if (boxEditOp.mode.includes('e')) {
          nw = Math.max(0.025, Math.min(1 - ob.x, ob.width + dx));
        }
        if (boxEditOp.mode.includes('n')) {
          const bottom = ob.y + ob.height;
          ny = Math.max(0, Math.min(bottom - 0.025, ob.y + dy));
          nh = bottom - ny;
        }
        if (boxEditOp.mode.includes('s')) {
          nh = Math.max(0.025, Math.min(1 - ob.y, ob.height + dy));
        }
      }

      const nextBoxes = selectedSec.boxes.map((b, idx) =>
        idx === boxEditOp.boxIndex
          ? { ...b, x: +nx.toFixed(4), y: +ny.toFixed(4), width: +nw.toFixed(4), height: +nh.toFixed(4) }
          : b,
      );
      const updated = { ...selectedSec, boxes: nextBoxes };
      setSelectedSec(updated);
      setEditSections((prev) => prev.map((s) => (s.id === updated.id ? updated : s)));
      return;
    }

    if (!dragStart || !drawMode) return;
    setDragRect({
      x: Math.min(dragStart.x, pt.x),
      y: Math.min(dragStart.y, pt.y),
      w: Math.abs(pt.x - dragStart.x),
      h: Math.abs(pt.y - dragStart.y),
    });
  };

  const handleCanvasMouseUp = async () => {
    if (boxEditOp && selectedSec) {
      const opSec = selectedSec;
      setBoxEditOp(null);
      try {
        const saved = await apiFetch<Section>(`/api/v1/admin/sections/${opSec.id}`, {
          method: 'PUT',
          body: JSON.stringify(opSec),
        });
        setEditSections((prev) => prev.map((s) => (s.id === saved.id ? saved : s)));
        setSelectedSec(saved);
        notify('Updated box coordinates!');
      } catch {
        // ignore
      }
      return;
    }

    if (!dragStart || !dragRect || !drawMode || !editEdition) {
      setDragStart(null);
      setDragRect(null);
      return;
    }
    const activePage = editPages.find((p) => p.page_number === editPageNo);
    if (!activePage || dragRect.w < 0.03 || dragRect.h < 0.03) {
      setDragStart(null);
      setDragRect(null);
      return;
    }

    const newBox: SectionBox = {
      page_id: activePage.id,
      page_number: activePage.page_number,
      x: +dragRect.x.toFixed(4),
      y: +dragRect.y.toFixed(4),
      width: +dragRect.w.toFixed(4),
      height: +dragRect.h.toFixed(4),
      box_role: 'column',
      reading_order: 1,
    };

    if (drawMode === 'add_box_to_selected' && selectedSec) {
      const updated: Section = {
        ...selectedSec,
        boxes: [
          ...selectedSec.boxes,
          { ...newBox, reading_order: selectedSec.boxes.length + 1 },
        ],
      };
      const saved = await apiFetch<Section>(`/api/v1/admin/sections/${selectedSec.id}`, {
        method: 'PUT',
        body: JSON.stringify(updated),
      });
      setEditSections((prev) => prev.map((s) => (s.id === saved.id ? saved : s)));
      setSelectedSec(saved);
      notify('Added multi-column box to selected story!');
    } else {
      const created = await apiFetch<Section>('/api/v1/admin/sections', {
        method: 'POST',
        body: JSON.stringify({
          edition_id: editEdition.id,
          primary_page_id: activePage.id,
          page_number: activePage.page_number,
          headline: `Page ${activePage.page_number} Story #${editSections.length + 1}`,
          category: 'Top News',
          body_unicode: 'Enter or paste clean story text here...',
          boxes: [newBox],
        }),
      });
      setEditSections((prev) => [...prev, created]);
      setSelectedSec(created);
      notify('Created new clickable news section!');
    }

    setDragStart(null);
    setDragRect(null);
    setDrawMode(null);
  };

  const handleSaveSelectedSection = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedSec) return;
    const saved = await apiFetch<Section>(`/api/v1/admin/sections/${selectedSec.id}`, {
      method: 'PUT',
      body: JSON.stringify(selectedSec),
    });
    setEditSections((prev) => prev.map((s) => (s.id === saved.id ? saved : s)));
    setSelectedSec(saved);
    notify('Saved section & refreshed WhatsApp QR clip cache!');
  };

  const handleMergeStories = async () => {
    if (!selectedSec || !mergeTargetId || !editEdition) return;
    await apiFetch('/api/v1/admin/sections/merge', {
      method: 'POST',
      body: JSON.stringify({ primary_id: selectedSec.id, secondary_id: mergeTargetId }),
    });
    setMergeTargetId('');
    await openVisualEditor(editEdition.id);
    notify('Merged multi-column sections into one unified story!');
  };

  const handleDeleteSection = async (id: string) => {
    await apiFetch(`/api/v1/admin/sections/${id}`, { method: 'DELETE' });
    setEditSections((prev) => prev.filter((s) => s.id !== id));
    if (selectedSec?.id === id) setSelectedSec(null);
    notify('Deleted section.');
  };

  const handleSaveSettings = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!chosenFeat) return;
    const updated = await apiFetch<Tenant>('/api/v1/admin/settings', {
      method: 'PUT',
      body: JSON.stringify({
        name: brandName,
        tagline: brandTagline,
        logo_url: tenant?.logo_url || '',
        primary_color: brandPrimary,
        masthead_bg: brandMasthead,
        footer_text: brandFooter,
        whatsapp_channel_url: brandWaChannel,
        default_lang: tenant?.default_lang || 'en',
        chosen_features: chosenFeat,
      }),
    });
    setTenant(updated);
    setChosenFeat(updated.chosen_features);
    notify('Client branding & feature customization saved!');
  };

  const tenantQ = getActiveTenantQuery();

  if (!authed) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-slate-950 p-4">
        <form
          onSubmit={handleLogin}
          className="w-full max-w-md rounded-2xl bg-white p-8 shadow-2xl space-y-5"
        >
          <div>
            <span className="rounded bg-red-100 px-2.5 py-1 text-xs font-bold text-red-700 uppercase">
              Kolara Patrike Studio
            </span>
            <h1 className="text-2xl font-black text-slate-900 mt-2">Publisher Admin Sign In</h1>
            <p className="text-xs text-slate-500 mt-1">
              Sign in with your publisher studio account.
            </p>
          </div>

          {loginErr && (
            <div className="rounded-lg bg-red-50 border border-red-200 p-3 text-xs text-red-700 font-medium">
              {loginErr}
            </div>
          )}

          <div>
            <label className="block text-xs font-bold text-slate-700 mb-1">Username</label>
            <input
              required
              placeholder="Username or email"
              autoComplete="username"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3.5 py-2 text-sm"
            />
          </div>
          <div>
            <label className="block text-xs font-bold text-slate-700 mb-1">Password</label>
            <input
              required
              type="password"
              placeholder="Password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3.5 py-2 text-sm"
            />
          </div>

          <button
            type="submit"
            className="w-full rounded-lg bg-slate-900 py-2.5 text-sm font-bold text-white hover:bg-slate-800 cursor-pointer"
          >
            Sign In to Studio
          </button>
          <div className="text-center">
            <a href={`/${tenantQ ? `?tenant=${tenantQ}` : ''}`} className="text-xs text-slate-500 hover:underline">
              ← Back to Public ePaper Reader
            </a>
          </div>
        </form>
      </div>
    );
  }

  const activeEditorPage = editPages.find((p) => p.page_number === editPageNo);
  const currentPageSections = editSections.filter((s) =>
    s.boxes?.some((b) => b.page_number === editPageNo),
  );

  return (
    <div className="min-h-screen flex flex-col bg-slate-50">
      {/* Top Studio Bar */}
      <header className="bg-slate-950 text-white px-5 py-3 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <span className="rounded bg-red-600 px-2 py-0.5 text-xs font-black tracking-wider">STUDIO</span>
          <span className="font-bold text-sm">{tenant?.name || 'Loading...'}</span>
          <span className="text-xs text-slate-400">Plan: {tenant?.plan_name}</span>
        </div>
        <div className="flex items-center gap-3 text-xs">
          <button
            type="button"
            onClick={() => setTab('guide')}
            className={`flex items-center gap-1 rounded-lg px-3 py-1.5 font-semibold transition cursor-pointer ${
              tab === 'guide'
                ? 'bg-red-600 text-white'
                : 'bg-white/10 text-slate-100 hover:bg-white/20'
            }`}
          >
            <BookOpen className="h-3.5 w-3.5" /> How to Use
          </button>
          <a
            href={`/${tenant ? `?tenant=${tenant.slug}` : ''}`}
            target="_blank"
            rel="noreferrer"
            className="flex items-center gap-1 rounded-lg bg-white/10 px-3 py-1.5 font-semibold hover:bg-white/20"
          >
            Live Reader <ExternalLink className="h-3.5 w-3.5" />
          </a>
          <button
            type="button"
            onClick={() => {
              fetch('/api/v1/auth/logout', { method: 'POST' }).catch(() => {});
              setAuthToken(null);
              setAuthed(false);
              setTab('editions');
            }}
            className="flex items-center gap-1 text-slate-400 hover:text-white cursor-pointer"
          >
            <LogOut className="h-4 w-4" /> Sign Out
          </button>
        </div>
      </header>

      {/* Navigation Tabs */}
      <nav aria-label="Publisher Studio Sections" className="bg-white border-b border-slate-200 px-5 flex gap-1 overflow-x-auto text-xs font-semibold">
        {[
          { id: 'editions', label: 'Editions & PDF Upload', icon: Upload },
          { id: 'editor', label: 'Visual Section Editor', icon: Layers },
          { id: 'traffic', label: 'Traffic & Activity', icon: BarChart3 },
          { id: 'whatsapp', label: 'WhatsApp Auto-Publish', icon: Smartphone },
          { id: 'features', label: 'Client Features & Branding', icon: Sliders },
          { id: 'publications', label: 'Publications', icon: BookCopy },
          ...(tenant?.features.direct_ads ? [{ id: 'ads', label: 'Sponsor Ads', icon: Megaphone }] : []),
          ...(tenant?.features.ebilling ? [{ id: 'billing', label: 'Ad eBilling', icon: Receipt }] : []),
          { id: 'comments', label: `Comments (${comments.length})`, icon: MessageSquare },
          { id: 'guide', label: 'How to Use', icon: BookOpen },
        ].map((item) => {
          const Icon = item.icon;
          const active = tab === item.id;
          return (
            <button
              key={item.id}
              type="button"
              onClick={() => setTab(item.id as AdminTab)}
              className={`flex items-center gap-1.5 px-4 py-3.5 border-b-2 whitespace-nowrap transition cursor-pointer shrink-0 ${
                active ? 'border-red-600 text-red-700' : 'border-transparent text-slate-600 hover:text-slate-900'
              }`}
            >
              <Icon className="h-4 w-4" /> {item.label}
            </button>
          );
        })}
      </nav>

      {toast && (
        <div className="fixed bottom-5 right-5 z-50 flex items-center gap-2 rounded-xl bg-slate-900 px-4 py-3 text-xs font-bold text-white shadow-xl">
          <CheckCircle2 className="h-4 w-4 text-emerald-400" /> {toast}
        </div>
      )}

      <main className="flex-1 mx-auto w-full max-w-7xl p-5">
        {/* TAB 1: EDITIONS & PDF AUTO-SECTIONING UPLOADER */}
        {tab === 'editions' && (
          <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
            <div className="rounded-2xl bg-white p-6 shadow-xs border border-slate-200 space-y-4 h-fit">
              <h2 className="font-bold text-base text-slate-900">
                Upload Newspaper or Magazine PDF
              </h2>
              <p className="text-xs text-slate-500 leading-relaxed">
                Pages are converted to compact WebP right in your browser (zero VM RAM spike!) and automatically sliced into clickable multi-column news sections.
              </p>

              <div>
                <label className="block text-xs font-bold text-slate-700 mb-1">Publication</label>
                <select
                  value={upPubId}
                  onChange={(e) => setUpPubId(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                >
                  {pubs.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name} ({p.pub_type})
                    </option>
                  ))}
                </select>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-bold text-slate-700 mb-1">Edition Title</label>
                  <input
                    placeholder="Morning Edition"
                    value={upTitle}
                    onChange={(e) => setUpTitle(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label className="block text-xs font-bold text-slate-700 mb-1">Date</label>
                  <input
                    type="date"
                    value={upDate}
                    onChange={(e) => setUpDate(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                  />
                </div>
              </div>

              <label className="flex items-center gap-2 text-xs font-medium text-slate-700 cursor-pointer">
                <input
                  type="checkbox"
                  checked={upImportant}
                  onChange={(e) => setUpImportant(e.target.checked)}
                />
                Mark as Special / Archival Edition (exempt from auto-cleanup)
              </label>

              <label
                className={`flex flex-col items-center justify-center rounded-xl border-2 border-dashed p-6 text-center transition cursor-pointer ${
                  upBusy ? 'border-amber-400 bg-amber-50' : 'border-slate-300 hover:border-red-500 hover:bg-red-50/30'
                }`}
              >
                <Upload className="h-8 w-8 text-red-600 mb-2" />
                <span className="text-xs font-bold text-slate-800">
                  {upBusy ? upStatusText : 'Click to Choose PDF File (Newspaper or Magazine)'}
                </span>
                <span className="text-[11px] text-slate-400 mt-1">
                  Automatic XY-Cut Headline & Multi-Column Detection
                </span>
                <input
                  disabled={upBusy}
                  type="file"
                  accept="application/pdf"
                  className="hidden"
                  onChange={(e) => {
                    const f = e.target.files?.[0];
                    if (f) handlePDFFileUpload(f);
                    e.target.value = '';
                  }}
                />
              </label>
            </div>

            <div className="lg:col-span-2 rounded-2xl bg-white p-6 shadow-xs border border-slate-200">
              <h2 className="font-bold text-base text-slate-900 mb-4">
                Published & Draft Editions ({editions.length})
              </h2>
              <div className="divide-y divide-slate-100">
                {editions.map((ed) => (
                  <div key={ed.id} className="py-3.5 flex flex-wrap items-center justify-between gap-3">
                    <div className="flex items-center gap-3">
                      <img
                        src={ed.cover_url}
                        alt={ed.title}
                        className="h-16 w-12 object-cover rounded border border-slate-200 bg-slate-100"
                      />
                      <div>
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="font-bold text-sm text-slate-900">{ed.title}</span>
                          {ed.is_important && <Star className="h-3.5 w-3.5 fill-amber-400 text-amber-500" />}
                          <span className="rounded bg-slate-100 px-2 py-0.5 text-[11px] font-semibold text-slate-600">
                            {ed.publication_name} ({ed.publication_type})
                          </span>
                          {ed.is_scheduled && (
                            <span className="rounded bg-amber-100 px-2 py-0.5 text-[11px] font-bold text-amber-900">
                              ⏰ Scheduled: {ed.scheduled_release_at}
                            </span>
                          )}
                        </div>
                        <p className="text-xs text-slate-500 mt-0.5">
                          {ed.edition_date} • {ed.page_count} Pages • {ed.views} Views
                        </p>
                      </div>
                    </div>

                    <div className="flex items-center gap-2 text-xs">
                      {ed.is_scheduled && (
                        <button
                          onClick={async () => {
                            await apiFetch(`/api/v1/admin/editions/${ed.id}`, {
                              method: 'PATCH',
                              body: JSON.stringify({
                                status: 'published',
                                is_important: ed.is_important,
                                bypass_cutoff: true,
                              }),
                            });
                            await loadOverview();
                            notify('Edition released live immediately (cut-off bypassed)!');
                          }}
                          className="rounded-lg border border-emerald-300 bg-emerald-50 px-3 py-1.5 font-bold text-emerald-800 hover:bg-emerald-100 cursor-pointer"
                        >
                          Release Early
                        </button>
                      )}
                      <button
                        onClick={() => openVisualEditor(ed.id)}
                        className="rounded-lg bg-slate-900 px-3.5 py-1.5 font-bold text-white hover:bg-slate-800 cursor-pointer"
                      >
                        Edit Sections
                      </button>
                      <button
                        onClick={async () => {
                          await apiFetch(`/api/v1/admin/editions/${ed.id}`, { method: 'DELETE' });
                          loadOverview();
                        }}
                        className="rounded-lg border border-red-200 p-1.5 text-red-600 hover:bg-red-50 cursor-pointer"
                        title="Delete Edition"
                      >
                        <Trash2 className="h-4 w-4" />
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </div>
        )}

        {/* TAB 2: VISUAL MULTI-BOX SECTION EDITOR */}
        {tab === 'editor' && (
          <div>
            {!editEdition ? (
              <div className="rounded-2xl bg-white p-10 text-center border border-slate-200">
                <p className="text-sm text-slate-600 mb-3">
                  Select an edition from the Editions tab to edit or draw clickable news sections.
                </p>
                {editions[0] && (
                  <button
                    onClick={() => openVisualEditor(editions[0].id)}
                    className="rounded-lg bg-slate-900 px-4 py-2 text-xs font-bold text-white cursor-pointer"
                  >
                    Open Latest Edition ({editions[0].title})
                  </button>
                )}
              </div>
            ) : (
              <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
                {/* Left Canvas (7 cols) */}
                <div className="lg:col-span-7 rounded-2xl bg-white p-4 shadow-xs border border-slate-200">
                  <div className="flex flex-wrap items-center justify-between gap-2 mb-3 pb-3 border-b border-slate-100 text-xs">
                    <div className="flex items-center gap-1.5">
                      <span className="font-bold text-slate-800">{editEdition.title}:</span>
                      {editPages.map((pg) => (
                        <button
                          key={pg.id}
                          onClick={() => setEditPageNo(pg.page_number)}
                          className={`rounded px-2.5 py-1 font-bold cursor-pointer ${
                            editPageNo === pg.page_number
                              ? 'bg-red-600 text-white'
                              : 'bg-slate-100 text-slate-700 hover:bg-slate-200'
                          }`}
                        >
                          Pg {pg.page_number}
                        </button>
                      ))}
                    </div>

                    <div className="flex items-center gap-2">
                      <button
                        onClick={() => setDrawMode(drawMode === 'new_section' ? null : 'new_section')}
                        className={`flex items-center gap-1 rounded-lg px-3 py-1.5 font-bold cursor-pointer ${
                          drawMode === 'new_section'
                            ? 'bg-emerald-600 text-white'
                            : 'bg-slate-900 text-white hover:bg-slate-800'
                        }`}
                      >
                        <Plus className="h-3.5 w-3.5" />
                        {drawMode === 'new_section' ? 'Drag on Page...' : 'Draw New Story'}
                      </button>

                      {selectedSec && (
                        <button
                          onClick={() =>
                            setDrawMode(drawMode === 'add_box_to_selected' ? null : 'add_box_to_selected')
                          }
                          className={`flex items-center gap-1 rounded-lg px-3 py-1.5 font-bold border cursor-pointer ${
                            drawMode === 'add_box_to_selected'
                              ? 'bg-amber-500 text-slate-950 border-amber-500'
                              : 'border-slate-300 text-slate-700 hover:bg-slate-50'
                          }`}
                        >
                          <Plus className="h-3.5 w-3.5" /> Add Column Box
                        </button>
                      )}
                    </div>
                  </div>

                  {activeEditorPage && (
                    <div
                      ref={canvasRef}
                      onMouseDown={handleCanvasMouseDown}
                      onMouseMove={handleCanvasMouseMove}
                      onMouseUp={handleCanvasMouseUp}
                      className={`relative select-none border border-slate-300 shadow-inner ${
                        drawMode ? 'cursor-crosshair' : ''
                      }`}
                    >
                      <img
                        src={activeEditorPage.image_url}
                        alt=""
                        className="block w-full h-auto pointer-events-none"
                      />

                      {currentPageSections.map((sec) => {
                        const isSel = selectedSec?.id === sec.id;
                        return sec.boxes.map((bx, boxIdx) => {
                          if (bx.page_number !== editPageNo) return null;
                          const startBoxOp = (
                            e: React.MouseEvent,
                            mode: 'move' | 'nw' | 'ne' | 'sw' | 'se',
                          ) => {
                            if (drawMode) return;
                            e.stopPropagation();
                            setSelectedSec(sec);
                            setBoxEditOp({
                              secId: sec.id,
                              boxIndex: boxIdx,
                              mode,
                              startPt: getRelCoords(e),
                              origBox: { ...bx },
                            });
                          };

                          return (
                            <div
                              key={`${sec.id}-${boxIdx}`}
                              onMouseDown={(e) => {
                                if (drawMode) return;
                                if (isSel) startBoxOp(e, 'move');
                              }}
                              onClick={(e) => {
                                if (drawMode) return;
                                e.stopPropagation();
                                setSelectedSec(sec);
                              }}
                              style={{
                                left: `${bx.x * 100}%`,
                                top: `${bx.y * 100}%`,
                                width: `${bx.width * 100}%`,
                                height: `${bx.height * 100}%`,
                              }}
                              className={`absolute transition-colors ${
                                isSel
                                  ? 'bg-red-600/20 ring-2 ring-red-600 z-20 cursor-move'
                                  : 'bg-blue-600/10 ring-1 ring-blue-600/60 hover:bg-blue-600/20 cursor-pointer'
                              }`}
                            >
                              {boxIdx === 0 && (
                                <span
                                  className={`pointer-events-none inline-block max-w-[85%] truncate px-1.5 py-0.5 text-[10px] font-bold text-white ${
                                    isSel ? 'bg-red-600' : 'bg-blue-700'
                                  }`}
                                >
                                  {sec.headline}
                                </span>
                              )}

                              {/* Delete individual sub-box when multi-box */}
                              {isSel && sec.boxes.length > 1 && (
                                <button
                                  type="button"
                                  title="Remove this box"
                                  onMouseDown={(e) => e.stopPropagation()}
                                  onClick={async (e) => {
                                    e.stopPropagation();
                                    const remaining = sec.boxes.filter((_, k) => k !== boxIdx);
                                    const saved = await apiFetch<Section>(`/api/v1/admin/sections/${sec.id}`, {
                                      method: 'PUT',
                                      body: JSON.stringify({ ...sec, boxes: remaining }),
                                    });
                                    setEditSections((prev) => prev.map((s) => (s.id === saved.id ? saved : s)));
                                    setSelectedSec(saved);
                                    notify('Removed sub-box!');
                                  }}
                                  className="absolute top-0.5 right-0.5 h-4 w-4 rounded bg-slate-900 text-[10px] font-bold text-white flex items-center justify-center hover:bg-red-700 cursor-pointer"
                                >
                                  ×
                                </button>
                              )}

                              {/* 4-Corner Drag Resize Handles on Selected Box */}
                              {isSel && !drawMode && (
                                <>
                                  <div
                                    onMouseDown={(e) => startBoxOp(e, 'nw')}
                                    className="absolute -top-1.5 -left-1.5 h-3 w-3 rounded-xs bg-white border-2 border-red-600 cursor-nwse-resize"
                                  />
                                  <div
                                    onMouseDown={(e) => startBoxOp(e, 'ne')}
                                    className="absolute -top-1.5 -right-1.5 h-3 w-3 rounded-xs bg-white border-2 border-red-600 cursor-nesw-resize"
                                  />
                                  <div
                                    onMouseDown={(e) => startBoxOp(e, 'sw')}
                                    className="absolute -bottom-1.5 -left-1.5 h-3 w-3 rounded-xs bg-white border-2 border-red-600 cursor-nesw-resize"
                                  />
                                  <div
                                    onMouseDown={(e) => startBoxOp(e, 'se')}
                                    className="absolute -bottom-1.5 -right-1.5 h-3 w-3 rounded-xs bg-white border-2 border-red-600 cursor-nwse-resize"
                                  />
                                </>
                              )}
                            </div>
                          );
                        });
                      })}

                      {dragRect && (
                        <div
                          style={{
                            left: `${dragRect.x * 100}%`,
                            top: `${dragRect.y * 100}%`,
                            width: `${dragRect.w * 100}%`,
                            height: `${dragRect.h * 100}%`,
                          }}
                          className="absolute bg-emerald-500/25 ring-2 ring-emerald-600 pointer-events-none z-30"
                        />
                      )}
                    </div>
                  )}
                </div>

                {/* Right Story Inspector (5 cols) */}
                <div className="lg:col-span-5 space-y-4">
                  {selectedSec ? (
                    <form
                      onSubmit={handleSaveSelectedSection}
                      className="rounded-2xl bg-white p-5 shadow-xs border border-slate-200 space-y-3.5"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <h3 className="font-bold text-sm text-slate-900">
                          Selected Section ({selectedSec.boxes.length} Linked Box
                          {selectedSec.boxes.length === 1 ? '' : 'es'})
                        </h3>
                        <div className="flex items-center gap-2">
                          {selectedSec.boxes.length > 1 && (
                            <button
                              type="button"
                              onClick={async () => {
                                const pageBoxes = selectedSec.boxes.filter((b) => b.page_number === editPageNo);
                                if (pageBoxes.length < 2) return;
                                const minX = Math.min(...pageBoxes.map((b) => b.x));
                                const minY = Math.min(...pageBoxes.map((b) => b.y));
                                const maxR = Math.max(...pageBoxes.map((b) => b.x + b.width));
                                const maxB = Math.max(...pageBoxes.map((b) => b.y + b.height));
                                const otherBoxes = selectedSec.boxes.filter((b) => b.page_number !== editPageNo);
                                const collapsed: SectionBox = {
                                  page_id: pageBoxes[0].page_id,
                                  page_number: editPageNo,
                                  x: +minX.toFixed(4),
                                  y: +minY.toFixed(4),
                                  width: +(maxR - minX).toFixed(4),
                                  height: +(maxB - minY).toFixed(4),
                                  box_role: 'article',
                                  reading_order: 1,
                                };
                                const saved = await apiFetch<Section>(`/api/v1/admin/sections/${selectedSec.id}`, {
                                  method: 'PUT',
                                  body: JSON.stringify({ ...selectedSec, boxes: [collapsed, ...otherBoxes] }),
                                });
                                setEditSections((prev) => prev.map((s) => (s.id === saved.id ? saved : s)));
                                setSelectedSec(saved);
                                notify('Collapsed into 1 unified outer box!');
                              }}
                              className="rounded bg-amber-100 px-2 py-1 text-[11px] font-bold text-amber-900 hover:bg-amber-200 cursor-pointer"
                            >
                              Collapse to 1 Box
                            </button>
                          )}
                          <button
                            type="button"
                            onClick={() => handleDeleteSection(selectedSec.id)}
                            className="text-xs font-bold text-red-600 hover:underline flex items-center gap-1 cursor-pointer"
                          >
                            <Trash2 className="h-3.5 w-3.5" /> Delete
                          </button>
                        </div>
                      </div>
                      <p className="text-[11px] text-slate-500">
                        Tip: Drag inside any red box to move it, or drag its 4 white corner handles to resize around photos!
                      </p>

                      <div>
                        <label className="block text-xs font-bold text-slate-700 mb-1">Headline</label>
                        <input
                          value={selectedSec.headline}
                          onChange={(e) => setSelectedSec({ ...selectedSec, headline: e.target.value })}
                          className="w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-semibold"
                        />
                      </div>

                      <div className="grid grid-cols-2 gap-2">
                        <div>
                          <label className="block text-xs font-bold text-slate-700 mb-1">Category</label>
                          <input
                            value={selectedSec.category}
                            onChange={(e) => setSelectedSec({ ...selectedSec, category: e.target.value })}
                            className="w-full rounded-lg border border-slate-300 px-3 py-1.5 text-xs"
                          />
                        </div>
                        <div className="flex items-end">
                          <a
                            href={`/api/v1/public/share/clip/${selectedSec.id}.png${
                              tenant ? `?tenant=${tenant.slug}` : ''
                            }`}
                            target="_blank"
                            rel="noreferrer"
                            className="w-full text-center rounded-lg border border-emerald-300 bg-emerald-50 px-3 py-1.5 text-xs font-bold text-emerald-800 hover:bg-emerald-100"
                          >
                            Preview WhatsApp QR Clip ↗
                          </a>
                        </div>
                      </div>

                      <div>
                        <label className="block text-xs font-bold text-slate-700 mb-1">
                          Smart Mobile Text (Unicode)
                        </label>
                        <textarea
                          rows={7}
                          value={selectedSec.body_unicode}
                          onChange={(e) => setSelectedSec({ ...selectedSec, body_unicode: e.target.value })}
                          className="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs leading-relaxed"
                        />
                      </div>

                      <button
                        type="submit"
                        className="w-full flex items-center justify-center gap-1.5 rounded-lg bg-red-700 py-2 text-xs font-bold text-white hover:bg-red-800 cursor-pointer"
                      >
                        <Save className="h-4 w-4" /> Save Section Changes
                      </button>

                      {/* Multi-Section Merge Utility */}
                      {currentPageSections.length > 1 && (
                        <div className="pt-3 border-t border-slate-100 space-y-2">
                          <label className="block text-[11px] font-bold text-slate-500 uppercase">
                            Merge Another Story Into This Story
                          </label>
                          <div className="flex gap-2">
                            <select
                              value={mergeTargetId}
                              onChange={(e) => setMergeTargetId(e.target.value)}
                              className="flex-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs"
                            >
                              <option value="">Select section to absorb...</option>
                              {currentPageSections
                                .filter((s) => s.id !== selectedSec.id)
                                .map((s) => (
                                  <option key={s.id} value={s.id}>
                                    {s.headline}
                                  </option>
                                ))}
                            </select>
                            <button
                              type="button"
                              disabled={!mergeTargetId}
                              onClick={handleMergeStories}
                              className="flex items-center gap-1 rounded-lg bg-slate-800 px-3 py-1.5 text-xs font-bold text-white disabled:opacity-40 cursor-pointer"
                            >
                              <Merge className="h-3.5 w-3.5" /> Merge
                            </button>
                          </div>
                        </div>
                      )}
                    </form>
                  ) : (
                    <div className="rounded-2xl bg-white p-6 text-center text-xs text-slate-500 border border-slate-200">
                      Click any box on the page canvas or click "Draw New Story" to create one.
                    </div>
                  )}
                </div>
              </div>
            )}
          </div>
        )}

        {/* TAB 2.5: WHATSAPP ZERO-TOUCH PDF AUTO-PUBLISHING */}
        {tab === 'whatsapp' && (
          <div className="space-y-6">
            <div className="grid grid-cols-1 lg:grid-cols-12 gap-6">
              {/* Left: Authorized WhatsApp Senders Whitelist (7 cols) */}
              <div className="lg:col-span-7 rounded-2xl bg-white p-6 shadow-xs border border-slate-200 space-y-4">
                <div>
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <h2 className="font-bold text-base text-slate-900">
                      Authorized WhatsApp Publisher Numbers ({waSenders.length})
                    </h2>
                    <span className="rounded-lg bg-amber-50 border border-amber-200 px-2.5 py-1 text-[11px] font-bold text-amber-900">
                      {tenant?.publish_cutoff_time
                        ? `⏰ Release Cut-Off: ${tenant.publish_cutoff_time} (${tenant.publish_timezone || 'Asia/Kolkata'})`
                        : '⚡ Release Policy: Immediate (Set Cut-Off in SuperAdmin)'}
                    </span>
                  </div>
                  <p className="text-xs text-slate-500 mt-1">
                    Only whitelisted phone numbers below can send the daily newspaper PDF (with optional date in caption or filename like <code>24-10-2024_PAPER.pdf</code>) on WhatsApp to auto-host without logging in.
                  </p>
                </div>

                <form
                  onSubmit={async (e) => {
                    e.preventDefault();
                    try {
                      const created = await apiFetch<WhatsAppSender>('/api/v1/admin/whatsapp/senders', {
                        method: 'POST',
                        body: JSON.stringify({
                          phone_e164: newWaPhone,
                          label: newWaLabel || 'Authorized Editor',
                          publication_id: newWaPubId,
                          default_status: newWaStatus,
                          replace_same_date: newWaReplace,
                        }),
                      });
                      setNewWaPhone('+91 ');
                      setNewWaLabel('');
                      setSimPhone('+' + created.phone_e164);
                      await loadOverview();
                      notify(`Authorized +${created.phone_e164} for WhatsApp publishing!`);
                    } catch (err: unknown) {
                      notify(err instanceof Error ? err.message : 'Failed adding WhatsApp number');
                    }
                  }}
                  className="rounded-xl bg-slate-50 border border-slate-200 p-4 space-y-3"
                >
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                    <div>
                      <label className="block text-xs font-bold text-slate-700 mb-1">
                        WhatsApp Number (with Country Code)
                      </label>
                      <input
                        required
                        placeholder="+91 98765 43210"
                        value={newWaPhone}
                        onChange={(e) => setNewWaPhone(e.target.value)}
                        className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm"
                      />
                    </div>
                    <div>
                      <label className="block text-xs font-bold text-slate-700 mb-1">Staff / Editor Label</label>
                      <input
                        placeholder="e.g. Night Desk DTP Operator"
                        value={newWaLabel}
                        onChange={(e) => setNewWaLabel(e.target.value)}
                        className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm"
                      />
                    </div>
                    <div>
                      <label className="block text-xs font-bold text-slate-700 mb-1">Target Publication</label>
                      <select
                        value={newWaPubId}
                        onChange={(e) => setNewWaPubId(e.target.value)}
                        className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm"
                      >
                        {pubs.map((p) => (
                          <option key={p.id} value={p.id}>
                            {p.name} ({p.pub_type})
                          </option>
                        ))}
                      </select>
                    </div>
                    <div>
                      <label className="block text-xs font-bold text-slate-700 mb-1">On PDF Arrival</label>
                      <select
                        value={newWaStatus}
                        onChange={(e) => setNewWaStatus(e.target.value as 'published' | 'draft')}
                        className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm"
                      >
                        <option value="published">Publish Live Immediately & Reply with Link</option>
                        <option value="draft">Save as Draft for Studio Review</option>
                      </select>
                    </div>
                  </div>
                  <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
                    <label className="flex items-center gap-2 text-xs text-slate-700 cursor-pointer">
                      <input
                        type="checkbox"
                        checked={newWaReplace}
                        onChange={(e) => setNewWaReplace(e.target.checked)}
                      />
                      Replace existing edition if re-sent for the same date
                    </label>
                    <button
                      type="submit"
                      className="flex items-center gap-1.5 rounded-lg bg-emerald-700 px-4 py-2 text-xs font-bold text-white hover:bg-emerald-800 cursor-pointer"
                    >
                      <Plus className="h-3.5 w-3.5" /> Authorize WhatsApp Sender
                    </button>
                  </div>
                </form>

                <div className="divide-y divide-slate-100">
                  {waSenders.map((ws) => (
                    <div key={ws.id} className="py-3 flex items-center justify-between gap-3">
                      <div>
                        <div className="flex items-center gap-2">
                          <span className="font-mono font-bold text-sm text-slate-900">+{ws.phone_e164}</span>
                          <span className="rounded bg-emerald-100 px-2 py-0.5 text-[10px] font-bold text-emerald-800 uppercase">
                            {ws.default_status === 'published' ? 'Auto-Publish' : 'Draft Mode'}
                          </span>
                        </div>
                        <p className="text-xs text-slate-500 mt-0.5">
                          {ws.label || 'Authorized Sender'} • {ws.publication_name || 'Default Publication'}
                          {ws.replace_same_date ? ' • Replaces same-date re-uploads' : ''}
                        </p>
                      </div>
                      <button
                        onClick={async () => {
                          await apiFetch(`/api/v1/admin/whatsapp/senders/${ws.id}`, { method: 'DELETE' });
                          await loadOverview();
                          notify('Revoked WhatsApp sender.');
                        }}
                        className="rounded-lg border border-red-200 p-1.5 text-red-600 hover:bg-red-50 cursor-pointer"
                        title="Revoke Sender"
                      >
                        <Trash2 className="h-4 w-4" />
                      </button>
                    </div>
                  ))}
                </div>
              </div>

              {/* Right: 1-Click Server Headless WhatsApp Simulator & Webhook Setup (5 cols) */}
              <div className="lg:col-span-5 space-y-5">
                <div className="rounded-2xl bg-white p-6 shadow-xs border border-emerald-200 space-y-3.5">
                  <div className="flex items-center justify-between">
                    <h3 className="font-bold text-sm text-slate-900 flex items-center gap-1.5">
                      <Send className="h-4 w-4 text-emerald-700" /> Test Server-Side WhatsApp PDF Ingest
                    </h3>
                    <span className="rounded bg-emerald-50 px-2 py-0.5 text-[10px] font-bold text-emerald-700">
                      Zero Browser Needed
                    </span>
                  </div>
                  <p className="text-xs text-slate-500 leading-relaxed">
                    Simulate receiving a PDF message on WhatsApp right now. This runs the exact server-side phone whitelist check, date parser, headless PDF renderer, Nudi Unicode converter, and layout-aware sectioner!
                  </p>

                  <div>
                    <label className="block text-xs font-bold text-slate-700 mb-1">Simulated Sender Phone</label>
                    <input
                      value={simPhone}
                      onChange={(e) => setSimPhone(e.target.value)}
                      placeholder="+91 9876543210"
                      className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-mono"
                    />
                  </div>

                  <div>
                    <label className="block text-xs font-bold text-slate-700 mb-1">
                      WhatsApp Message Caption (Optional Date / Title)
                    </label>
                    <input
                      value={simCaption}
                      onChange={(e) => setSimCaption(e.target.value)}
                      placeholder="e.g. 24-10-2024 Kolara Patrike (or leave blank to read filename)"
                      className="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                    />
                  </div>

                  <label
                    className={`flex flex-col items-center justify-center rounded-xl border-2 border-dashed p-5 text-center transition cursor-pointer ${
                      simBusy
                        ? 'border-emerald-400 bg-emerald-50'
                        : 'border-emerald-300 hover:border-emerald-600 hover:bg-emerald-50/40'
                    }`}
                  >
                    <Smartphone className="h-7 w-7 text-emerald-700 mb-1.5" />
                    <span className="text-xs font-bold text-slate-800">
                      {simBusy
                        ? 'Server Processing PDF Headlessly & Auto-Sectioning...'
                        : 'Send PDF via WhatsApp Automation Pipeline'}
                    </span>
                    <span className="text-[11px] text-slate-400 mt-0.5">
                      Auto-extracts date from caption or filename & hosts edition live
                    </span>
                    <input
                      disabled={simBusy}
                      type="file"
                      accept="application/pdf"
                      className="hidden"
                      onChange={async (e) => {
                        const f = e.target.files?.[0];
                        e.target.value = '';
                        if (!f) return;
                        setSimBusy(true);
                        try {
                          const fd = new FormData();
                          fd.append('sender_phone', simPhone);
                          fd.append('caption', simCaption);
                          fd.append('file', f);
                          const res = await apiFetch<{
                            edition: Edition;
                            pages_count: number;
                            sections_count: number;
                          }>('/api/v1/admin/whatsapp/simulate', {
                            method: 'POST',
                            body: fd,
                          });
                          setSimCaption('');
                          notify(
                            `WhatsApp Auto-Hosted ${res.edition.edition_date}: ${res.pages_count} pages, ${res.sections_count} stories!`,
                          );
                          await loadOverview();
                          await openVisualEditor(res.edition.id);
                        } catch (err: unknown) {
                          await loadOverview();
                          notify(err instanceof Error ? err.message : 'WhatsApp ingest failed');
                        } finally {
                          setSimBusy(false);
                        }
                      }}
                    />
                  </label>
                </div>

                {waConfig && (
                  <div className="rounded-2xl bg-slate-900 text-slate-200 p-5 space-y-2.5 text-xs">
                    <div className="flex items-center justify-between">
                      <span className="font-bold text-white">Production Webhook Endpoints</span>
                      <span
                        className={`rounded px-2 py-0.5 text-[10px] font-bold ${
                          waConfig.cloud_api_configured
                            ? 'bg-emerald-500/20 text-emerald-300'
                            : 'bg-amber-500/20 text-amber-300'
                        }`}
                      >
                        {waConfig.cloud_api_configured ? 'Meta Cloud API Ready' : 'Set WHATSAPP_ACCESS_TOKEN in .env'}
                      </span>
                    </div>
                    <div>
                      <span className="text-slate-400 block text-[11px]">Meta WhatsApp Cloud API Webhook URL:</span>
                      <code className="block rounded bg-black/40 px-2.5 py-1.5 text-[11px] text-emerald-300 break-all mt-0.5">
                        {waConfig.meta_webhook_url}
                      </code>
                    </div>
                    <div>
                      <span className="text-slate-400 block text-[11px]">Verify Token:</span>
                      <code className="block rounded bg-black/40 px-2.5 py-1 text-[11px] text-slate-200 mt-0.5">
                        {waConfig.verify_token}
                      </code>
                    </div>
                    <div>
                      <span className="text-slate-400 block text-[11px]">
                        Bridge Webhook (Waha / Evolution / Twilio / n8n):
                      </span>
                      <code className="block rounded bg-black/40 px-2.5 py-1.5 text-[11px] text-sky-300 break-all mt-0.5">
                        POST {waConfig.bridge_ingest_url}
                      </code>
                    </div>
                  </div>
                )}
              </div>
            </div>

            {/* Recent WhatsApp Publishing Audit Log */}
            <div className="rounded-2xl bg-white p-6 shadow-xs border border-slate-200">
              <h3 className="font-bold text-sm text-slate-900 mb-3">
                Recent WhatsApp Ingestion Activity ({waLogs.length})
              </h3>
              {waLogs.length === 0 ? (
                <p className="text-xs text-slate-400 py-4 text-center">
                  No WhatsApp PDF uploads logged yet. Use the Simulator card above or send a PDF to your webhook!
                </p>
              ) : (
                <div className="divide-y divide-slate-100 text-xs">
                  {waLogs.map((lg) => (
                    <div key={lg.id} className="py-3 flex flex-wrap items-center justify-between gap-3">
                      <div>
                        <div className="flex items-center gap-2">
                          <span
                            className={`rounded px-2 py-0.5 text-[10px] font-bold uppercase ${
                              lg.status === 'published'
                                ? 'bg-emerald-100 text-emerald-800'
                                : lg.status === 'rejected' || lg.status === 'failed'
                                  ? 'bg-red-100 text-red-700'
                                  : 'bg-amber-100 text-amber-800'
                            }`}
                          >
                            {lg.status}
                          </span>
                          <span className="font-mono font-bold text-slate-800">+{lg.sender_phone}</span>
                          <span className="text-slate-600 font-medium">{lg.filename}</span>
                        </div>
                        <p className="text-[11px] text-slate-500 mt-0.5">
                          {lg.edition_date ? `Hosted for Date: ${lg.edition_date} • ` : ''}
                          {lg.pages_count > 0 ? `${lg.pages_count} Pages • ${lg.sections_count} Stories • ` : ''}
                          {lg.caption ? `Caption: "${lg.caption}" • ` : ''}
                          {lg.error_msg ? `Reason: ${lg.error_msg}` : ''}
                        </p>
                      </div>
                      {lg.edition_id && (
                        <button
                          onClick={() => openVisualEditor(lg.edition_id!)}
                          className="rounded-lg border border-slate-300 px-3 py-1 font-bold text-slate-700 hover:bg-slate-50 cursor-pointer"
                        >
                          Inspect Sections
                        </button>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>
        )}

        {/* TAB 3: PER-CLIENT FEATURE CUSTOMIZATION SWITCHBOARD & BRANDING */}
        {tab === 'features' && tenant && chosenFeat && (
          <form onSubmit={handleSaveSettings} className="space-y-6">
            <div className="rounded-2xl bg-white p-6 shadow-xs border border-slate-200">
              <h2 className="font-bold text-base text-slate-900 mb-4">Masthead & Publication Branding</h2>
              <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
                <div>
                  <label className="block text-xs font-bold text-slate-700 mb-1">Publication Name</label>
                  <input
                    value={brandName}
                    onChange={(e) => setBrandName(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label className="block text-xs font-bold text-slate-700 mb-1">Tagline</label>
                  <input
                    value={brandTagline}
                    onChange={(e) => setBrandTagline(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label className="block text-xs font-bold text-slate-700 mb-1">Clipping Footer Text</label>
                  <input
                    value={brandFooter}
                    onChange={(e) => setBrandFooter(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label className="block text-xs font-bold text-slate-700 mb-1">
                    WhatsApp Channel / Daily Alerts URL
                  </label>
                  <input
                    type="url"
                    placeholder="https://whatsapp.com/channel/..."
                    value={brandWaChannel}
                    onChange={(e) => setBrandWaChannel(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label className="block text-xs font-bold text-slate-700 mb-1">Masthead Background Hex</label>
                  <input
                    type="color"
                    value={brandMasthead}
                    onChange={(e) => setBrandMasthead(e.target.value)}
                    className="h-9 w-24 rounded border border-slate-300 cursor-pointer"
                  />
                </div>
                <div>
                  <label className="block text-xs font-bold text-slate-700 mb-1">Accent Ribbon Hex</label>
                  <input
                    type="color"
                    value={brandPrimary}
                    onChange={(e) => setBrandPrimary(e.target.value)}
                    className="h-9 w-24 rounded border border-slate-300 cursor-pointer"
                  />
                </div>
              </div>
            </div>

            <div className="rounded-2xl bg-white p-6 shadow-xs border border-slate-200">
              <div className="flex items-center justify-between mb-4">
                <div>
                  <h2 className="font-bold text-base text-slate-900">
                    Per-Client Feature Customization Switchboard
                  </h2>
                  <p className="text-xs text-slate-500">
                    Customize active features for this client. Items locked by Platform SuperAdmin show a plan badge.
                  </p>
                </div>
                <button
                  type="submit"
                  className="flex items-center gap-1.5 rounded-lg bg-red-700 px-5 py-2.5 text-xs font-bold text-white hover:bg-red-800 cursor-pointer"
                >
                  <Save className="h-4 w-4" /> Save All Preferences
                </button>
              </div>

              <div className="grid grid-cols-1 md:grid-cols-2 gap-3.5">
                {FEATURE_META.map((f) => {
                  const allowedByCeiling = Boolean(tenant.ceiling_features[f.key]);
                  const checked = Boolean(chosenFeat[f.key]) && allowedByCeiling;
                  return (
                    <label
                      key={f.key}
                      className={`flex items-start justify-between gap-3 rounded-xl border p-4 transition ${
                        allowedByCeiling
                          ? 'border-slate-200 bg-white cursor-pointer hover:border-slate-400'
                          : 'border-slate-100 bg-slate-50 opacity-60 cursor-not-allowed'
                      }`}
                    >
                      <div>
                        <div className="flex items-center gap-2">
                          <span className="font-bold text-xs text-slate-900">{f.label}</span>
                          {f.phase2 && (
                            <span className="rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-bold text-amber-800">
                              Stage 2
                            </span>
                          )}
                          {!allowedByCeiling && (
                            <span className="rounded bg-slate-200 px-1.5 py-0.5 text-[10px] font-bold text-slate-600">
                              Locked by SuperAdmin
                            </span>
                          )}
                        </div>
                        <p className="text-[11px] text-slate-500 mt-1">{f.desc}</p>
                      </div>
                      <input
                        type="checkbox"
                        disabled={!allowedByCeiling}
                        checked={checked}
                        onChange={(e) =>
                          setChosenFeat({
                            ...chosenFeat,
                            [f.key]: e.target.checked,
                          })
                        }
                        className="mt-1 h-4 w-4 accent-red-700"
                      />
                    </label>
                  );
                })}
              </div>

              {chosenFeat.comments_enabled && tenant.ceiling_features.comments_enabled && (
                <div className="mt-4 rounded-xl bg-amber-50 border border-amber-200 p-4 flex items-center justify-between">
                  <span className="text-xs font-bold text-amber-950">Reader Comment Moderation Policy:</span>
                  <select
                    value={chosenFeat.comment_moderation_mode}
                    onChange={(e) =>
                      setChosenFeat({
                        ...chosenFeat,
                        comment_moderation_mode: e.target.value as 'pre_approve' | 'auto_publish',
                      })
                    }
                    className="rounded-lg border border-amber-300 bg-white px-3 py-1.5 text-xs font-semibold"
                  >
                    <option value="pre_approve">Require Editor Approval Before Publishing</option>
                    <option value="auto_publish">Auto-Publish Signed-In Reader Comments</option>
                  </select>
                </div>
              )}
            </div>
          </form>
        )}

        {/* TAB 4: PUBLICATIONS */}
        {tab === 'publications' && (
          <div className="grid grid-cols-1 md:grid-cols-3 gap-6">
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                await apiFetch('/api/v1/admin/publications', {
                  method: 'POST',
                  body: JSON.stringify({ name: newPubName, pub_type: newPubType, language: 'en' }),
                });
                setNewPubName('');
                loadOverview();
                notify('Created publication!');
              }}
              className="rounded-2xl bg-white p-6 border border-slate-200 space-y-4 h-fit"
            >
              <h3 className="font-bold text-sm">Add Sub-Edition or Magazine</h3>
              <input
                required
                placeholder="e.g. Sunday Supplement or City West"
                value={newPubName}
                onChange={(e) => setNewPubName(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <select
                value={newPubType}
                onChange={(e) => setNewPubType(e.target.value as 'newspaper' | 'magazine')}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="newspaper">Newspaper Broadsheet</option>
                <option value="magazine">Magazine (2-Page Flipbook Default)</option>
              </select>
              <button type="submit" className="w-full rounded-lg bg-slate-900 py-2 text-xs font-bold text-white cursor-pointer">
                Create Publication
              </button>
            </form>

            <div className="md:col-span-2 rounded-2xl bg-white p-6 border border-slate-200 space-y-3">
              <h3 className="font-bold text-sm mb-2">Active Publications</h3>
              {pubs.map((p) => (
                <div key={p.id} className="rounded-xl border border-slate-100 p-4 flex justify-between items-center">
                  <div>
                    <span className="font-bold text-sm">{p.name}</span>
                    <span className="ml-2 rounded bg-slate-100 px-2 py-0.5 text-[11px] font-semibold uppercase">
                      {p.pub_type}
                    </span>
                  </div>
                  <span className="text-xs text-slate-400">Slug: {p.slug}</span>
                </div>
              ))}
            </div>
          </div>
        )}

        {/* TAB 5: DIRECT SPONSOR AD BANNERS */}
        {tab === 'ads' && (
          <div className="grid grid-cols-1 md:grid-cols-3 gap-6">
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                await apiFetch('/api/v1/admin/ads', {
                  method: 'POST',
                  body: JSON.stringify({
                    title: adTitle,
                    placement: 'top_banner',
                    image_url: adImage,
                    target_url: adTarget,
                  }),
                });
                setAdTitle('');
                loadOverview();
                notify('Published sponsor ad banner!');
              }}
              className="rounded-2xl bg-white p-6 border border-slate-200 space-y-3 h-fit"
            >
              <h3 className="font-bold text-sm">Create Direct Sponsor Banner</h3>
              <input
                required
                placeholder="Campaign Title"
                value={adTitle}
                onChange={(e) => setAdTitle(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                required
                placeholder="Banner Image URL"
                value={adImage}
                onChange={(e) => setAdImage(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                required
                placeholder="Target Click URL"
                value={adTarget}
                onChange={(e) => setAdTarget(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <button type="submit" className="w-full rounded-lg bg-slate-900 py-2 text-xs font-bold text-white cursor-pointer">
                Publish Ad Slot
              </button>
            </form>

            <div className="md:col-span-2 rounded-2xl bg-white p-6 border border-slate-200 space-y-3">
              <h3 className="font-bold text-sm">Active Ad Campaigns</h3>
              {ads.map((a) => (
                <div key={a.id} className="rounded-xl border border-slate-200 p-4 flex items-center justify-between gap-4">
                  <div>
                    <p className="font-bold text-sm">{a.title}</p>
                    <p className="text-xs text-slate-500">
                      Placement: {a.placement} • {a.impressions} Impressions • {a.clicks} Clicks
                    </p>
                  </div>
                  <button
                    onClick={async () => {
                      await apiFetch(`/api/v1/admin/ads/${a.id}`, { method: 'DELETE' });
                      loadOverview();
                    }}
                    className="text-red-600 p-1.5 hover:bg-red-50 rounded cursor-pointer"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              ))}
            </div>
          </div>
        )}

        {/* TAB 6: PUBLISHER AD EBILLING */}
        {tab === 'billing' && (
          <div className="grid grid-cols-1 md:grid-cols-3 gap-6">
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                await apiFetch('/api/v1/admin/invoices', {
                  method: 'POST',
                  body: JSON.stringify({
                    client_name: invClient,
                    tax_percent: 18,
                    currency: 'INR',
                    items: [{ description: invDesc, quantity: 1, unit_price: Number(invPrice) || 0 }],
                  }),
                });
                setInvClient('');
                loadOverview();
                notify('Generated commercial ad invoice!');
              }}
              className="rounded-2xl bg-white p-6 border border-slate-200 space-y-3 h-fit"
            >
              <h3 className="font-bold text-sm">Create Commercial Ad Invoice</h3>
              <input
                required
                placeholder="Advertiser / Agency Name"
                value={invClient}
                onChange={(e) => setInvClient(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                required
                placeholder="Ad Placement Description"
                value={invDesc}
                onChange={(e) => setInvDesc(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                required
                type="number"
                placeholder="Amount (Before 18% GST)"
                value={invPrice}
                onChange={(e) => setInvPrice(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <button type="submit" className="w-full rounded-lg bg-slate-900 py-2 text-xs font-bold text-white cursor-pointer">
                Generate Invoice
              </button>
            </form>

            <div className="md:col-span-2 rounded-2xl bg-white p-6 border border-slate-200 space-y-3">
              <h3 className="font-bold text-sm">Issued Invoices</h3>
              {invoices.map((inv) => (
                <div key={inv.id} className="rounded-xl border border-slate-200 p-4 flex items-center justify-between">
                  <div>
                    <p className="font-bold text-sm">
                      {inv.invoice_number} — {inv.client_name}
                    </p>
                    <p className="text-xs text-slate-500">
                      Issued {inv.issue_date} • Subtotal {inv.currency} {inv.subtotal.toLocaleString()} + GST{' '}
                      {inv.tax_amount.toLocaleString()} ={' '}
                      <strong className="text-slate-900">
                        {inv.currency} {inv.total_amount.toLocaleString()}
                      </strong>
                    </p>
                  </div>
                  <button
                    onClick={() => setPrintInvoice(inv)}
                    className="flex items-center gap-1 rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-bold hover:bg-slate-50 cursor-pointer"
                  >
                    <Printer className="h-3.5 w-3.5" /> View / Print
                  </button>
                </div>
              ))}
            </div>
          </div>
        )}

        {/* TAB 7: COMMENTS MODERATION */}
        {tab === 'comments' && (
          <div className="rounded-2xl bg-white p-6 border border-slate-200 space-y-4">
            <div className="flex items-center justify-between">
              <div>
                <h3 className="font-bold text-sm">Reader Comments Moderation Queue</h3>
                <p className="text-xs text-slate-500">
                  Status for this client:{' '}
                  <strong>{tenant?.features.comments_enabled ? 'ENABLED' : 'DISABLED (Toggle in Client Features tab)'}</strong>
                </p>
              </div>
            </div>
            {comments.length === 0 ? (
              <p className="text-xs text-slate-400 py-6 text-center">No reader comments submitted yet.</p>
            ) : (
              comments.map((c) => (
                <div key={c.id} className="rounded-xl border border-slate-200 p-4 flex items-center justify-between gap-4">
                  <div>
                    <p className="text-xs font-bold text-slate-800">
                      {c.author_name}{' '}
                      <span className="ml-2 rounded bg-slate-100 px-2 py-0.5 text-[10px] uppercase">{c.status}</span>
                    </p>
                    <p className="text-sm text-slate-700 mt-1">{c.content}</p>
                  </div>
                  <div className="flex gap-2 text-xs">
                    {c.status !== 'approved' && (
                      <button
                        onClick={async () => {
                          await apiFetch(`/api/v1/admin/comments/${c.id}`, {
                            method: 'PATCH',
                            body: JSON.stringify({ status: 'approved' }),
                          });
                          loadOverview();
                        }}
                        className="rounded bg-emerald-700 px-3 py-1 font-bold text-white cursor-pointer"
                      >
                        Approve
                      </button>
                    )}
                    {c.status !== 'rejected' && (
                      <button
                        onClick={async () => {
                          await apiFetch(`/api/v1/admin/comments/${c.id}`, {
                            method: 'PATCH',
                            body: JSON.stringify({ status: 'rejected' }),
                          });
                          loadOverview();
                        }}
                        className="rounded bg-red-100 px-3 py-1 font-bold text-red-700 cursor-pointer"
                      >
                        Reject
                      </button>
                    )}
                  </div>
                </div>
              ))
            )}
          </div>
        )}
        {/* TAB: TRAFFIC & USER ACTIVITY ANALYTICS */}
        {tab === 'traffic' && (
          <TrafficAnalyticsPanel
            traffic={traffic}
            onRefresh={async () => {
              const latest = await apiFetch<TenantTrafficOverview>('/api/v1/admin/analytics');
              setTraffic(latest);
            }}
          />
        )}

        {/* TAB: HOW TO USE GUIDE (AVAILABLE ONLY AFTER ADMIN LOGIN) */}
        {tab === 'guide' && (
          <Suspense
            fallback={
              <div className="rounded-2xl bg-white p-10 text-center text-xs font-semibold text-slate-500 border border-slate-200">
                Loading Studio Operations Guide...
              </div>
            }
          >
            <AdminHowToUseGuide tenant={tenant} onNavigateTab={(nextTab) => setTab(nextTab)} />
          </Suspense>
        )}

      </main>

      {/* Printable Invoice Preview Modal */}
      {printInvoice && tenant && (
        <div
          onClick={() => setPrintInvoice(null)}
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-xl rounded-2xl bg-white p-8 shadow-2xl space-y-5"
          >
            <div className="flex justify-between items-start border-b pb-4">
              <div>
                <h2 className="font-editorial text-2xl font-black uppercase">{tenant.name}</h2>
                <p className="text-xs text-slate-500">Commercial Advertising Tax Invoice</p>
              </div>
              <div className="text-right text-xs">
                <p className="font-bold text-sm">{printInvoice.invoice_number}</p>
                <p>Date: {printInvoice.issue_date}</p>
              </div>
            </div>
            <div className="text-xs">
              <p className="font-bold text-slate-500 uppercase">Billed To:</p>
              <p className="font-bold text-sm text-slate-900">{printInvoice.client_name}</p>
              {printInvoice.client_address && <p>{printInvoice.client_address}</p>}
            </div>
            <table className="w-full text-xs border-t border-b border-slate-200">
              <thead>
                <tr className="text-left text-slate-500 border-b">
                  <th className="py-2">Description</th>
                  <th className="py-2 text-right">Amount</th>
                </tr>
              </thead>
              <tbody>
                {printInvoice.items.map((it, idx) => (
                  <tr key={idx} className="border-b border-slate-100">
                    <td className="py-2.5 font-medium">{it.description}</td>
                    <td className="py-2.5 text-right">
                      {printInvoice.currency} {(it.quantity * it.unit_price).toLocaleString()}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            <div className="text-right text-xs space-y-1">
              <p>
                Subtotal: {printInvoice.currency} {printInvoice.subtotal.toLocaleString()}
              </p>
              <p>
                Tax ({printInvoice.tax_percent}%): {printInvoice.currency} {printInvoice.tax_amount.toLocaleString()}
              </p>
              <p className="text-base font-black text-slate-900">
                Total: {printInvoice.currency} {printInvoice.total_amount.toLocaleString()}
              </p>
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <button
                onClick={() => window.print()}
                className="rounded-lg bg-slate-900 px-4 py-2 text-xs font-bold text-white cursor-pointer"
              >
                Print / Save PDF
              </button>
              <button
                onClick={() => setPrintInvoice(null)}
                className="rounded-lg border border-slate-300 px-4 py-2 text-xs font-bold cursor-pointer"
              >
                Close
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
