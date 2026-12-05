import React, { useEffect, useState } from 'react';
import {
  Search,
  BookOpen,
  Newspaper,
  Shield,
  LayoutGrid,
  Sparkles,
  ExternalLink,
  MessageCircle,
  Users,
  Eye,
  X,
} from 'lucide-react';
import {
  apiFetch,
  getActiveTenantQuery,
  type BootstrapPayload,
  type SearchResult,
  type Section,
} from '../lib/api';
import { ReplicaCanvas } from '../components/ReplicaCanvas';
import { FlipbookSpread } from '../components/FlipbookSpread';
import { SectionArticleModal } from '../components/SectionArticleModal';
import { EditionDatePicker } from '../components/EditionDatePicker';
import { trackReaderEvent } from '../lib/telemetry';

function renderHighlightedSnippet(snippet: string): React.ReactNode {
  if (!snippet) return null;
  const parts = snippet.split(/(<mark>.*?<\/mark>)/gi);
  return parts.map((part, i) => {
    if (part.toLowerCase().startsWith('<mark>') && part.toLowerCase().endsWith('</mark>')) {
      return (
        <mark key={i} className="bg-amber-200 text-slate-950 rounded-xs px-0.5 font-semibold">
          {part.slice(6, -7)}
        </mark>
      );
    }
    return <React.Fragment key={i}>{part}</React.Fragment>;
  });
}

export const ReaderPage: React.FC<{ initialEditionSlug?: string }> = ({ initialEditionSlug }) => {
  const [data, setData] = useState<BootstrapPayload | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const initialPageFromQuery = Math.max(
    1,
    Number(new URLSearchParams(window.location.search).get('page')) || 1,
  );
  const [selectedPub, setSelectedPub] = useState<string>('');
  const [selectedEdition, setSelectedEdition] = useState<string>(initialEditionSlug || '');
  const [currentPageNo, setCurrentPageNo] = useState<number>(initialPageFromQuery);
  const [selectedCategory, setSelectedCategory] = useState<string>('All');
  const [viewMode, setViewMode] = useState<'replica' | 'flipbook' | 'headlines'>('replica');
  const [activeSection, setActiveSection] = useState<Section | null>(null);

  // Archive FTS5 Search Modal
  const [searchOpen, setSearchOpen] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');
  const [searchResults, setSearchResults] = useState<SearchResult[]>([]);
  const [searching, setSearching] = useState(false);

  const loadBootstrap = async (
    pubSlug = selectedPub,
    edSlug = selectedEdition,
    preservePage = false,
  ) => {
    setLoading(true);
    setError('');
    try {
      const params = new URLSearchParams();
      if (pubSlug) params.set('pub', pubSlug);
      if (edSlug) params.set('edition', edSlug);
      const payload = await apiFetch<BootstrapPayload>(`/api/v1/public/bootstrap?${params.toString()}`);
      setData(payload);
      setSelectedCategory('All');
      const totalPg = payload.pages?.length || 1;
      if (preservePage && initialPageFromQuery > 1 && initialPageFromQuery <= totalPg) {
        setCurrentPageNo(initialPageFromQuery);
      } else {
        setCurrentPageNo(1);
      }

      // Automatically switch default view mode to Flipbook when opening a Magazine publication (if enabled)
      if (
        payload.active_edition?.publication_type === 'magazine' &&
        payload.tenant.features.magazine_flipbook
      ) {
        setViewMode('flipbook');
      } else {
        setViewMode('replica');
      }
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : 'Failed to load edition');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadBootstrap('', initialEditionSlug || '', true);
  }, [initialEditionSlug]);

  // Keep Live Visitors active with lightweight 60s visibility-aware heartbeat
  useEffect(() => {
    if (!data?.tenant) return;
    const interval = window.setInterval(() => {
      if (document.visibilityState === 'visible') {
        trackReaderEvent({
          event_type: 'heartbeat',
          edition_id: data.active_edition?.id || '',
          page_number: currentPageNo,
        });
      }
    }, 60000);
    return () => window.clearInterval(interval);
  }, [data?.tenant?.id, data?.active_edition?.id, currentPageNo]);

  // Sync <html lang>, document.title, Escape key for search dialog, and mobile Back-button history (popstate)
  useEffect(() => {
    if (!data?.tenant) return;
    document.documentElement.lang = data.tenant.default_lang || 'en';
    if (activeSection) {
      document.title = `${activeSection.headline} — ${data.tenant.name}`;
    } else if (data.active_edition) {
      document.title = `${data.tenant.name} — ${data.active_edition.edition_date}`;
    } else {
      document.title = data.tenant.name;
    }
  }, [data, activeSection]);

  useEffect(() => {
    const onPopState = () => {
      if (!window.location.pathname.includes('/s/')) {
        setActiveSection(null);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && searchOpen) {
        setSearchOpen(false);
      }
    };
    window.addEventListener('popstate', onPopState);
    window.addEventListener('keydown', onKeyDown);
    return () => {
      window.removeEventListener('popstate', onPopState);
      window.removeEventListener('keydown', onKeyDown);
    };
  }, [searchOpen]);

  const handleSelectPage = (pageNo: number) => {
    setCurrentPageNo(pageNo);
    if (!window.location.pathname.includes('/s/')) {
      const url = new URL(window.location.href);
      if (pageNo <= 1) url.searchParams.delete('page');
      else url.searchParams.set('page', String(pageNo));
      window.history.replaceState(null, '', url.pathname + url.search);
    }
    if (data?.active_edition) {
      trackReaderEvent({
        event_type: 'page_turn',
        edition_id: data.active_edition.id,
        page_number: pageNo,
        meta_label: `${data.active_edition.title} • Page ${pageNo}`,
      });
    }
  };

  const handleOpenSection = (sec: Section) => {
    setActiveSection(sec);
    if (data?.active_edition) {
      const q = !data.is_custom_domain && getActiveTenantQuery() ? `?tenant=${encodeURIComponent(getActiveTenantQuery())}` : '';
      const storyPath = `/e/${data.active_edition.slug}/s/${sec.slug}${q}`;
      if (window.location.pathname !== `/e/${data.active_edition.slug}/s/${sec.slug}`) {
        window.history.pushState({ sectionId: sec.id }, '', storyPath);
      }
    }
  };

  const handleCloseSection = () => {
    setActiveSection(null);
    if (window.location.pathname.includes('/s/') && data?.active_edition) {
      const q = !data.is_custom_domain && getActiveTenantQuery() ? `?tenant=${encodeURIComponent(getActiveTenantQuery())}` : '';
      window.history.pushState(null, '', `/e/${data.active_edition.slug}${q}`);
    }
  };

  const handleSearch = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!searchQuery.trim()) return;
    setSearching(true);
    try {
      const res = await apiFetch<{ results: SearchResult[] }>(
        `/api/v1/public/search?q=${encodeURIComponent(searchQuery)}`,
      );
      setSearchResults(res.results || []);
    } catch {
      setSearchResults([]);
    } finally {
      setSearching(false);
    }
  };

  if (loading && !data) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-stone-100">
        <div className="text-center space-y-2">
          <div className="h-8 w-8 mx-auto animate-spin rounded-full border-4 border-slate-900 border-t-transparent" />
          <p className="text-sm font-medium text-slate-600">Loading Digital Edition...</p>
        </div>
      </div>
    );
  }

  if (error || !data) {
    return (
      <div className="flex min-h-screen items-center justify-center p-6">
        <div className="rounded-xl bg-white p-6 shadow border border-red-200 text-center max-w-md">
          <h2 className="font-bold text-lg text-red-700 mb-1">Publication Unavailable</h2>
          <p className="text-sm text-slate-600">{error}</p>
        </div>
      </div>
    );
  }

  const { tenant, active_edition } = data;
  const available_pubs = data.available_pubs || [];
  const editions = data.editions || [];
  const pages = data.pages || [];
  const sections = data.sections || [];
  const ads = data.ads || [];
  const demo_tenants = data.demo_tenants || [];

  const activePage = pages.find((p) => p.page_number === currentPageNo) || pages[0];
  const topBannerAd = ads.find((a) => a.placement === 'top_banner');
  const isCustomDomain = Boolean(data.is_custom_domain);
  const activeTenantQ = isCustomDomain ? '' : getActiveTenantQuery();

  return (
    <div className="min-h-screen flex flex-col bg-stone-100">
      {/* Top Utility Bar (Client Switcher Demo + Admin Links) */}
      <div className="bg-slate-950 text-slate-300 text-xs px-4 py-1.5 flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-3">
          <span className="font-semibold text-white">
            {new Date().toLocaleDateString('en-US', {
              weekday: 'long',
              year: 'numeric',
              month: 'short',
              day: 'numeric',
            })}
          </span>
          {demo_tenants && demo_tenants.length > 1 && (
            <div className="flex items-center gap-1.5 border-l border-slate-700 pl-3">
              <span className="text-slate-400">Client Demo:</span>
              {demo_tenants.map((dt) => {
                const isCurr = dt.slug === tenant.slug;
                return (
                  <a
                    key={dt.slug}
                    href={`/?tenant=${dt.slug}`}
                    className={`rounded px-2 py-0.5 font-medium transition ${isCurr ? 'bg-amber-400 text-slate-950 font-bold' : 'hover:bg-slate-800 text-slate-300'
                      }`}
                  >
                    {dt.name}
                  </a>
                );
              })}
            </div>
          )}
        </div>

        <div className="flex items-center gap-3">
          <a
            href={`/admin${activeTenantQ ? `?tenant=${activeTenantQ}` : ''}`}
            className="flex items-center gap-1 hover:text-white font-medium"
          >
            <Sparkles className="h-3.5 w-3.5 text-amber-400" /> Publisher Admin
          </a>
          {!isCustomDomain && (
            <a href="/superadmin" className="flex items-center gap-1 hover:text-white font-medium">
              <Shield className="h-3.5 w-3.5 text-emerald-400" /> SuperAdmin
            </a>
          )}
        </div>
      </div>

      {/* Newspaper Masthead */}
      <header
        style={{ backgroundColor: tenant.masthead_bg || '#0f172a' }}
        className="text-white border-b-4 shadow-md"
      >
        <div className="mx-auto max-w-7xl px-4 py-5 flex flex-col md:flex-row items-center justify-between gap-4">
          <div className="text-center md:text-left">
            <a href={`/${activeTenantQ ? `?tenant=${activeTenantQ}` : ''}`} className="inline-block">
              {tenant.logo_url ? (
                <img src={tenant.logo_url} alt={tenant.name} className="h-12 object-contain" />
              ) : (
                <h1 className="font-editorial text-3xl sm:text-4xl font-black tracking-tight uppercase">
                  {tenant.name}
                </h1>
              )}
            </a>
            {tenant.tagline && <p className="text-xs sm:text-sm text-slate-300 mt-1">{tenant.tagline}</p>}
          </div>

          {/* Edition, Publication & Mode Controls */}
          <div className="flex flex-wrap items-center justify-center gap-2">
            {tenant.features.multi_publications && available_pubs.length > 1 && (
              <div className="flex rounded-lg bg-white/10 p-1 text-xs">
                {available_pubs.map((pub) => {
                  const active = active_edition?.publication_id === pub.id;
                  return (
                    <button
                      key={pub.id}
                      onClick={() => {
                        setSelectedPub(pub.slug);
                        setSelectedEdition('');
                        loadBootstrap(pub.slug, '');
                      }}
                      className={`flex items-center gap-1.5 rounded-md px-3 py-1.5 font-semibold transition cursor-pointer ${active ? 'bg-white text-slate-950 shadow' : 'text-slate-200 hover:bg-white/10'
                        }`}
                    >
                      {pub.pub_type === 'magazine' ? (
                        <BookOpen className="h-3.5 w-3.5 text-rose-400" />
                      ) : (
                        <Newspaper className="h-3.5 w-3.5 text-amber-400" />
                      )}
                      {pub.name}
                    </button>
                  );
                })}
              </div>
            )}

            {editions.length > 0 && (
              <EditionDatePicker
                editions={editions}
                activeEdition={active_edition}
                pubSlug={selectedPub}
                onSelectEdition={(edId) => {
                  setSelectedEdition(edId);
                  loadBootstrap(selectedPub, edId);
                }}
              />
            )}

            {tenant.whatsapp_channel_url && (
              <a
                href={tenant.whatsapp_channel_url}
                target="_blank"
                rel="noopener noreferrer"
                className="flex items-center gap-1.5 rounded-lg bg-emerald-600 px-3 py-2 text-xs font-bold text-white hover:bg-emerald-500 shadow"
              >
                <MessageCircle className="h-3.5 w-3.5" /> WhatsApp Alerts
              </a>
            )}

            {tenant.features.archive_search && (
              <button
                onClick={() => setSearchOpen(true)}
                className="flex items-center gap-1.5 rounded-lg bg-red-700 px-3.5 py-2 text-xs font-bold text-white hover:bg-red-600 shadow cursor-pointer"
              >
                <Search className="h-3.5 w-3.5" /> Search Archive
              </button>
            )}
          </div>
        </div>

        {/* View Mode Sub-Navigation */}
        {active_edition && (
          <div className="bg-black/25 border-t border-white/10">
            <div className="mx-auto max-w-7xl px-4 py-2 flex flex-wrap items-center justify-between gap-2 text-xs">
              <div className="flex items-center gap-2">
                <button
                  onClick={() => setViewMode('replica')}
                  className={`flex items-center gap-1.5 rounded-md px-3 py-1 font-semibold cursor-pointer ${viewMode === 'replica' ? 'bg-amber-400 text-slate-950' : 'text-slate-200 hover:bg-white/10'
                    }`}
                >
                  <Newspaper className="h-3.5 w-3.5" /> Broadsheet Replica
                </button>

                {tenant.features.magazine_flipbook && (
                  <button
                    onClick={() => setViewMode('flipbook')}
                    className={`flex items-center gap-1.5 rounded-md px-3 py-1 font-semibold cursor-pointer ${viewMode === 'flipbook' ? 'bg-amber-400 text-slate-950' : 'text-slate-200 hover:bg-white/10'
                      }`}
                  >
                    <BookOpen className="h-3.5 w-3.5" /> 2-Page Flipbook
                  </button>
                )}

                <button
                  onClick={() => setViewMode('headlines')}
                  className={`flex items-center gap-1.5 rounded-md px-3 py-1 font-semibold cursor-pointer ${viewMode === 'headlines' ? 'bg-amber-400 text-slate-950' : 'text-slate-200 hover:bg-white/10'
                    }`}
                >
                  <LayoutGrid className="h-3.5 w-3.5" /> All Sections ({sections.length})
                </button>
              </div>

              {tenant.features.page_pdf_download && active_edition.pdf_url && (
                <a
                  href={active_edition.pdf_url}
                  download
                  onClick={() =>
                    trackReaderEvent({
                      event_type: 'pdf_download',
                      edition_id: active_edition.id,
                      meta_label: `${active_edition.title} (${active_edition.edition_date})`,
                    })
                  }
                  className="text-amber-300 hover:underline font-medium"
                >
                  Download Full PDF
                </a>
              )}
            </div>
          </div>
        )}
      </header>

      {/* Direct Local Sponsor Top Banner Slot */}
      {tenant.features.direct_ads && topBannerAd && (
        <div className="mx-auto max-w-5xl px-4 pt-4 w-full">
          <a
            href={topBannerAd.target_url || '#'}
            target="_blank"
            rel="noreferrer"
            onClick={() => apiFetch(`/api/v1/public/ads/${topBannerAd.id}/click`, { method: 'POST' }).catch(() => { })}
            className="block overflow-hidden rounded-xl shadow border border-slate-300 bg-slate-900"
          >
            <img src={topBannerAd.image_url} alt={topBannerAd.title} className="w-full h-auto object-cover max-h-28" />
          </a>
        </div>
      )}

      {/* Main Reader Content */}
      <main className="flex-1 mx-auto w-full max-w-7xl px-3 sm:px-4 py-5">
        {!active_edition || pages.length === 0 ? (
          <div className="rounded-2xl bg-white p-12 text-center shadow border border-slate-200">
            <Newspaper className="h-12 w-12 mx-auto text-slate-400 mb-3" />
            <h2 className="text-lg font-bold text-slate-800">No Published Editions Yet</h2>
            <p className="text-sm text-slate-500 mt-1 mb-4">
              Sign into the Publisher Admin Studio to upload your first Newspaper or Magazine PDF.
            </p>
            <a
              href={`/admin${activeTenantQ ? `?tenant=${activeTenantQ}` : ''}`}
              className="inline-flex items-center gap-2 rounded-lg bg-slate-900 px-5 py-2.5 text-xs font-bold text-white"
            >
              Open Publisher Studio
            </a>
          </div>
        ) : (
          <div className="flex flex-col lg:flex-row gap-5">
            {/* Left Page Thumbnail Filmstrip */}
            {viewMode === 'replica' && (
              <aside className="lg:w-36 shrink-0 order-2 lg:order-1">
                <div className="flex lg:flex-col gap-2.5 overflow-x-auto lg:overflow-y-auto lg:max-h-[82vh] pb-2 lg:pr-1">
                  {pages.map((pg) => {
                    const isCurr = pg.page_number === currentPageNo;
                    return (
                      <button
                        key={pg.id}
                        onClick={() => handleSelectPage(pg.page_number)}
                        className={`group shrink-0 w-24 lg:w-full rounded-lg overflow-hidden border-2 transition bg-white shadow-xs cursor-pointer ${isCurr ? 'border-red-600 ring-2 ring-red-600/30' : 'border-slate-200 hover:border-slate-400'
                          }`}
                      >
                        <img src={pg.thumb_url} alt={`Pg ${pg.page_number}`} className="w-full h-auto block" />
                        <div
                          className={`py-1 text-[11px] font-bold text-center ${isCurr ? 'bg-red-600 text-white' : 'bg-slate-100 text-slate-700'
                            }`}
                        >
                          Page {pg.page_number}
                        </div>
                      </button>
                    );
                  })}
                </div>
              </aside>
            )}

            {/* Center Viewport */}
            <div className="flex-1 order-1 lg:order-2 min-w-0">
              {viewMode === 'replica' && activePage && (
                <ReplicaCanvas
                  page={activePage}
                  totalPages={pages.length}
                  sections={sections}
                  onSelectPage={handleSelectPage}
                  onSelectSection={handleOpenSection}
                  primaryColor={tenant.primary_color}
                  editionId={active_edition.id}
                  editionSlug={active_edition.slug}
                  editionTitle={active_edition.title}
                  editionDate={active_edition.edition_date}
                  whatsappShareEnabled={tenant.features.whatsapp_share}
                  activeTenantQ={activeTenantQ}
                  modalOpen={Boolean(activeSection || searchOpen)}
                />
              )}

              {viewMode === 'flipbook' && (
                <FlipbookSpread
                  pages={pages}
                  sections={sections}
                  currentPageNo={currentPageNo}
                  onSelectPage={handleSelectPage}
                  onSelectSection={handleOpenSection}
                />
              )}

              {viewMode === 'headlines' && (
                <div className="space-y-4">
                  {/* Category Filter Pills */}
                  {sections.length > 0 && (
                    <div className="flex flex-wrap items-center gap-2">
                      {(() => {
                        const counts = new Map<string, number>();
                        for (const s of sections) {
                          const c = s.category || 'Top News';
                          counts.set(c, (counts.get(c) || 0) + 1);
                        }
                        const cats = ['All', ...Array.from(counts.keys()).sort()];
                        return cats.map((cat) => {
                          const active = selectedCategory === cat;
                          const cnt = cat === 'All' ? sections.length : counts.get(cat) || 0;
                          return (
                            <button
                              key={cat}
                              type="button"
                              aria-pressed={active}
                              onClick={() => setSelectedCategory(cat)}
                              className={`rounded-full px-3 py-1.5 text-xs font-bold transition cursor-pointer ${
                                active
                                  ? 'bg-slate-900 text-white shadow-xs'
                                  : 'bg-white text-slate-700 border border-slate-200 hover:border-red-400'
                              }`}
                            >
                              {cat} ({cnt})
                            </button>
                          );
                        });
                      })()}
                    </div>
                  )}

                  <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
                    {sections
                      .filter(
                        (sec) =>
                          selectedCategory === 'All' ||
                          (sec.category || 'Top News') === selectedCategory,
                      )
                      .map((sec) => (
                        <div
                          key={sec.id}
                          onClick={() => handleOpenSection(sec)}
                          className="group cursor-pointer rounded-xl bg-white p-5 shadow-xs border border-slate-200 hover:border-red-500 hover:shadow-md transition flex flex-col justify-between"
                        >
                          <div>
                            <div className="flex items-center justify-between text-xs mb-2">
                              <span className="font-bold uppercase tracking-wider text-red-700">
                                {sec.category}
                              </span>
                              <span className="text-slate-400 font-medium">Page {sec.page_number}</span>
                            </div>
                            <h3 className="font-editorial text-lg font-bold text-slate-900 group-hover:text-red-700 leading-snug mb-2">
                              {sec.headline}
                            </h3>
                            <p className="text-xs text-slate-600 line-clamp-3 leading-relaxed">
                              {sec.summary}
                            </p>
                          </div>
                          <div className="mt-4 pt-3 border-t border-slate-100 flex items-center justify-between text-xs font-semibold text-slate-700">
                            <span>Read Clip & Smart Text</span>
                            <ExternalLink className="h-3.5 w-3.5 text-red-600" />
                          </div>
                        </div>
                      ))}
                  </div>
                </div>
              )}
            </div>
          </div>
        )}
      </main>

      {/* Footer */}
      <footer className="bg-slate-900 text-slate-300 text-xs py-5 px-4 text-center border-t border-slate-800 space-y-2">
        {tenant.features.public_visitor_counter && data.reader_stats && (
          <div className="inline-flex flex-wrap items-center justify-center gap-3 rounded-full bg-white/5 border border-white/10 px-4 py-1.5 text-[11px] font-semibold text-slate-200">
            <span className="inline-flex items-center gap-1.5 text-emerald-400">
              <span className="h-2 w-2 rounded-full bg-emerald-400 animate-pulse" />
              Live Visitors: {data.reader_stats.live_visitors.toLocaleString()}
            </span>
            <span className="text-slate-600">•</span>
            <span className="inline-flex items-center gap-1.5">
              <Users className="h-3.5 w-3.5 text-amber-400" />
              Total Visitors: {data.reader_stats.total_visitors.toLocaleString()}
            </span>
            <span className="text-slate-600">•</span>
            <span className="inline-flex items-center gap-1.5">
              <Eye className="h-3.5 w-3.5 text-sky-400" />
              Total Views: {data.reader_stats.total_views.toLocaleString()}
            </span>
          </div>
        )}
        <p className="font-medium">
          {/copyright|©/i.test(tenant.footer_text || '')
            ? tenant.footer_text
            : `Copyright © ${new Date().getFullYear()} ${tenant.name}. All Rights Reserved.`}
        </p>
        {tenant.footer_text && !/copyright|©/i.test(tenant.footer_text) && (
          <p className="text-[11px] text-slate-400">{tenant.footer_text}</p>
        )}
      </footer>

      {/* Active Story Modal */}
      {activeSection && active_edition && (
        <SectionArticleModal
          tenant={tenant}
          edition={active_edition}
          page={activePage}
          section={activeSection}
          onClose={handleCloseSection}
        />
      )}

      {/* FTS5 Full-Archive Search Modal */}
      {searchOpen && (
        <div
          role="dialog"
          aria-modal="true"
          aria-label="Search Newspaper Archive"
          onClick={() => setSearchOpen(false)}
          className="fixed inset-0 z-50 flex items-start justify-center bg-black/70 p-4 pt-16 backdrop-blur-xs"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-2xl rounded-2xl bg-white shadow-2xl overflow-hidden border border-slate-200"
          >
            <form onSubmit={handleSearch} className="flex items-center border-b border-slate-200 px-4 py-3 gap-2">
              <Search className="h-5 w-5 text-slate-400" />
              <input
                autoFocus
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                placeholder="Search headlines & full newspaper archives (e.g. Metro, Semiconductor, Reservoir)..."
                className="flex-1 text-sm focus:outline-none"
              />
              <button
                type="submit"
                className="rounded-lg bg-slate-900 px-4 py-1.5 text-xs font-bold text-white cursor-pointer"
              >
                {searching ? 'Searching...' : 'Search'}
              </button>
              <button
                type="button"
                onClick={() => setSearchOpen(false)}
                className="p-1 text-slate-400 hover:text-slate-700 cursor-pointer"
              >
                <X className="h-5 w-5" />
              </button>
            </form>

            <div className="max-h-96 overflow-y-auto divide-y divide-slate-100 p-2">
              {searchResults.length === 0 ? (
                <p className="py-10 text-center text-xs text-slate-400">
                  Enter any keyword or phrase to search across all published editions via SQLite FTS5.
                </p>
              ) : (
                searchResults.map((r) => (
                  <a
                    key={r.section_id}
                    href={`/e/${r.edition_slug}/s/${r.section_slug}${activeTenantQ ? `?tenant=${activeTenantQ}` : ''}`}
                    className="block rounded-lg p-3 hover:bg-slate-50 transition"
                  >
                    <div className="flex items-center justify-between text-[11px] text-slate-500 mb-1">
                      <span className="font-bold text-red-700 uppercase">{r.category}</span>
                      <span>
                        {r.edition_title} • {r.edition_date} • Pg {r.page_number}
                      </span>
                    </div>
                    <h4 className="font-bold text-sm text-slate-900 mb-1">{r.headline}</h4>
                    <p className="text-xs text-slate-600">{renderHighlightedSnippet(r.snippet)}</p>
                  </a>
                ))
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
