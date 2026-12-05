import React, { useMemo, useState } from 'react';
import {
  BarChart3,
  BookCopy,
  BookOpen,
  ChevronDown,
  Clock,
  Layers,
  Megaphone,
  MessageSquare,
  Receipt,
  Search,
  ShieldCheck,
  Sliders,
  Smartphone,
  Upload,
} from 'lucide-react';
import type { Tenant } from '../lib/api';

export type StudioTabTarget =
  | 'editions'
  | 'editor'
  | 'traffic'
  | 'whatsapp'
  | 'features'
  | 'publications'
  | 'ads'
  | 'billing'
  | 'comments'
  | 'guide';

interface GuideSection {
  id: string;
  title: string;
  badge: string;
  keywords: string;
  actionTab?: StudioTabTarget;
  actionLabel?: string;
  summary: string;
  steps: { heading: string; detail: string }[];
  tip?: string;
}

interface AdminHowToUseGuideProps {
  tenant: Tenant | null;
  onNavigateTab: (tab: StudioTabTarget) => void;
}

/**
 * Interactive publisher operations manual mounted exclusively inside the authenticated Admin Studio.
 */
export const AdminHowToUseGuide: React.FC<AdminHowToUseGuideProps> = ({ tenant, onNavigateTab }) => {
  const [query, setQuery] = useState('');
  const [openIds, setOpenIds] = useState<Record<string, boolean>>({
    editions: true,
    editor: true,
    whatsapp: false,
    traffic: false,
    features: false,
    publications_ads: false,
    troubleshooting: false,
  });

  const sections: GuideSection[] = useMemo(
    () => [
      {
        id: 'editions',
        title: '1. Editions & PDF Upload (Daily Publishing)',
        badge: 'Start Here',
        keywords: 'upload pdf date filename replace scheduled release early archival delete edition',
        actionTab: 'editions',
        actionLabel: 'Open Editions & PDF Upload',
        summary:
          'Upload a daily broadsheet or magazine PDF straight from your browser. Pages convert into lightweight WebP images client-side (zero server RAM spike) and automatically slice into clickable stories.',
        steps: [
          {
            heading: 'Select Publication & Edition Date',
            detail:
              'Choose the target publication (e.g., Main Edition or Supplement) and verify the Edition Date. Tip: naming your file like "05-12-2026_KOLARA_PATRIKE.pdf" or "2026-12-05_Morning.pdf" automatically fills in the date and edition title when you pick the PDF.',
          },
          {
            heading: 'Replace Corrected Editions Cleanly',
            detail:
              'Re-uploading a fixed PDF for the exact same Publication and Edition Date automatically replaces the previous upload for that date so readers never see duplicate broken issues.',
          },
          {
            heading: 'Special / Archival Edition Toggle',
            detail:
              'Check "Mark as Special / Archival Edition" for anniversary issues or annual magazines so they remain exempt from any automated archive retention cleanup.',
          },
          {
            heading: 'Night-Before Uploads & "Release Early"',
            detail:
              'If your account has a Daily Release Cut-Off Time (for example 05:00 AM IST), editions uploaded the night before display an amber Scheduled badge and stay hidden from public readers until release time. Click "Release Early" next to any scheduled edition to publish it immediately.',
          },
        ],
        tip: 'After upload finishes, Studio automatically opens Visual Section Editor so you can spot-check front-page boxes right away.',
      },
      {
        id: 'editor',
        title: '2. Visual Section Editor (Adjusting Stories, Photos & Headlines)',
        badge: 'Precision Control',
        keywords:
          'visual editor box resize corner drag draw new story add column collapse merge headline category unicode qr clip preview',
        actionTab: 'editor',
        actionLabel: 'Open Visual Section Editor',
        summary:
          'Review and fine-tune every clickable story region on each page so mobile readers get accurate cropped clippings, clean Kannada/English text, and zero overlapping boxes.',
        steps: [
          {
            heading: 'Move or Resize Any Story Box',
            detail:
              'Click a story rectangle on the page canvas to select it (highlighted in red). Drag inside the box to reposition it, or drag any of its 4 white corner handles (NW, NE, SW, SE) to tighten boundaries around headlines, photos, or neighbouring columns.',
          },
          {
            heading: 'Draw a Missing Story or Banner Box',
            detail:
              'Click "Draw New Story" in the top bar (turns green "Drag on Page..."), drag a rectangle across any missed news item, graphic, or display notice, fill in its Headline and Category on the right panel, and save.',
          },
          {
            heading: 'Link L-Shaped or Split Multi-Column Stories',
            detail:
              'Select the main story box first, click "+ Add Column Box", and drag across the continuation column or photo inset. Both rectangles link to the same article! You can also click "×" to remove an extra box or "Collapse to 1 Box" to unify boxes into one rectangle.',
          },
          {
            heading: 'Merge Two Detected Stories',
            detail:
              'If auto-sectioning split one long article into two boxes, select the primary story, pick the second fragment in "Merge Another Story Into This Story", and click "Merge".',
          },
          {
            heading: 'Edit Unicode Text & Preview WhatsApp QR Clip',
            detail:
              'Review or refine Headline, Category, and Smart Mobile Text (Unicode) on the right inspector, click "Preview WhatsApp QR Clip ↗" to verify the downloadable PNG clipping card, then click "Save Section Changes".',
          },
        ],
      },
      {
        id: 'whatsapp',
        title: '3. WhatsApp Auto-Publish (Zero-Touch Desk Publishing)',
        badge: 'Automation',
        keywords: 'whatsapp whitelist sender phone e164 draft auto publish simulator ingest log webhook',
        actionTab: 'whatsapp',
        actionLabel: 'Open WhatsApp Auto-Publish',
        summary:
          'Allow authorized editors or DTP operators to publish the daily paper simply by sending the PDF over WhatsApp—no admin browser login required during busy print nights.',
        steps: [
          {
            heading: 'Whitelist Editor Numbers (+Country Code)',
            detail:
              'Under Authorized WhatsApp Publisher Numbers, add each desk member’s phone in international format (e.g., +91 98765 43210), assign a Staff/Editor Label and Target Publication, choose "Publish Live Immediately" or "Save as Draft", and click "Authorize WhatsApp Sender".',
          },
          {
            heading: 'Include Date in Filename or Caption',
            detail:
              'Ask operators to send the PDF with a dated filename (such as "05-12-2026_PAPER.pdf") or caption ("05-12-2026 Morning Edition") so the parser assigns the exact edition date.',
          },
          {
            heading: 'Test Anytime with the Server Simulator',
            detail:
              'Use "Test Server-Side WhatsApp PDF Ingest" on the right card to upload a sample PDF from an authorized number and verify headless rendering, Kannada Nudi conversion, and section slicing end-to-end.',
          },
          {
            heading: 'Review Audit Logs & Revoke Old Numbers',
            detail:
              'Every inbound WhatsApp attempt—accepted, rejected (non-whitelisted number), or replaced—is recorded in the WhatsApp Ingestion Audit Log. Use the trash button anytime to revoke a former staff member.',
          },
        ],
      },
      {
        id: 'traffic',
        title: '4. Traffic & Activity Analytics',
        badge: 'Insights',
        keywords: 'analytics visitors live counter views stories shared read time devices channels leaderboard',
        actionTab: 'traffic',
        actionLabel: 'Open Traffic & Activity',
        summary:
          'Monitor real-time reader engagement across Broadsheet Replica, Smart Text Mode, and WhatsApp clippings with zero external cookie trackers.',
        steps: [
          {
            heading: 'Switch Reporting Windows',
            detail:
              'Use Today, Last 7 Days, or Last 30 Days to inspect readership KPIs: Unique Visitors, Page Views, Stories Read, WhatsApp & Clip Shares, Average Read Time, and Archive Searches.',
          },
          {
            heading: 'Track Growth & Traffic Channels',
            detail:
              'Inspect the 14-Day Readership Trend alongside Mobile vs Desktop split and referrer channels (WhatsApp shares, Direct, Google Search, Social) to see which stories drive readers.',
          },
          {
            heading: 'Watch Top Stories & Live Feed',
            detail:
              'Review the Top Stories Leaderboard and Live Activity Stream to see which front-page headlines readers are actively opening and clipping right now.',
          },
        ],
      },
      {
        id: 'features',
        title: '5. Client Features & Masthead Branding',
        badge: 'Customization',
        keywords:
          'branding tagline footer logo masthead color accent whatsapp channel switchboard lock live visitor counter watermark qr code',
        actionTab: 'features',
        actionLabel: 'Open Features & Branding',
        summary:
          'Customize your digital masthead look, clipping footer, WhatsApp Channel invite link, and active reader capabilities allowed under your plan.',
        steps: [
          {
            heading: 'Update Masthead, Footer & Channel Link',
            detail:
              'Set your Publication Name, Tagline, Clipping Footer Text (stamped onto exported PNG clips), WhatsApp Channel / Daily Alerts URL, Masthead Background Hex, and Accent Ribbon Hex colors.',
          },
          {
            heading: 'Toggle Active Plan Capabilities',
            detail:
              'Enable or disable reader tools in the Feature Switchboard: Interactive Broadsheet Replica, Magazine 2-Page Flipbook, Smart Mobile Text View, Full-Archive Search (FTS5), WhatsApp & Social Clipping Bar, Scannable QR Code on Clippings, Anti-Piracy Watermark, Legacy Indic Font Cleanup, and Public Live & Total Visitor Counter.',
          },
          {
            heading: 'Plan Ceiling Badges',
            detail:
              'Options marked "Locked by SuperAdmin" are controlled at the subscription tier level. Always click "Save All Preferences" after changing branding or checkboxes.',
          },
        ],
      },
      {
        id: 'publications_ads',
        title: '6. Publications, Direct Sponsor Ads, Ad eBilling & Comments',
        badge: 'Growth & Revenue',
        keywords: 'sub-edition magazine supplement banner ad impression click invoice gst print comments moderation',
        actionTab: 'publications',
        actionLabel: 'Open Publications',
        summary:
          'Manage regional sub-editions or magazines alongside self-hosted local sponsor banners, GST tax invoicing, and moderated reader comments.',
        steps: [
          {
            heading: 'Publications (Regional Supplements & Magazines)',
            detail:
              'In the Publications tab, create separate Newspaper Broadsheet or Magazine (2-Page Flipbook default) editions so readers can switch cleanly between City, District, and Sunday supplements.',
          },
          {
            heading: 'Direct Sponsor Ad Banners (when enabled)',
            detail:
              'In the Sponsor Ads tab, add Campaign Title, Banner Image URL, and Target Click URL. Each banner automatically tracks Impressions and Clicks without third-party ad network delays.',
          },
          {
            heading: 'Publisher Ad eBilling (when enabled)',
            detail:
              'In Ad eBilling, enter Advertiser/Agency Name, placement description, and base amount—GST (18%) is automatically totaled. Click "View / Print" then "Print / Save PDF" for clean advertiser billing.',
          },
          {
            heading: 'Reader Comments Moderation',
            detail:
              'When Comments are turned on in Client Features, use the Comments tab to Approve or Reject pending reader submissions under pre-approval moderation.',
          },
        ],
      },
      {
        id: 'troubleshooting',
        title: '7. Newsroom Tips & Troubleshooting',
        badge: 'Reference',
        keywords: 'kannada nudi baraha font cutoff timezone scheduled logout expired session black preview',
        summary:
          'Quick answers for everyday newsroom questions, Kannada font conversion, scheduled releases, and desk security.',
        steps: [
          {
            heading: 'Kannada Nudi / Baraha Text Cleanup',
            detail:
              'Keep "Legacy Indic Font Cleanup" enabled in Client Features & Branding so legacy ASCII Nudi/Baraha print PDFs automatically convert to clean Unicode Kannada in Smart Mobile Text View and Full-Archive Search.',
          },
          {
            heading: 'Edition Uploaded but Missing on Public Site',
            detail:
              'Check whether the edition has an amber "Scheduled" badge on the Editions tab (meaning it is held until your configured Daily Release Cut-Off Time). Click "Release Early" to publish it immediately, or verify the Edition Date is not in the future.',
          },
          {
            heading: 'Why Re-Uploading Fixes Cropping or Layout Issues',
            detail:
              'Uploading the updated PDF with the same Publication and Edition Date cleanly overwrites the page images and sections in place. Always use the current Studio session after any update—if your token expires after inactivity, Studio automatically returns to the Sign In screen.',
          },
          {
            heading: 'Shared Newsroom Computer Safety',
            detail:
              'Click "Sign Out" in the top right Studio bar when finishing your shift on shared desktop workstations.',
          },
        ],
      },
    ],
    [],
  );

  const normalizedQuery = query.trim().toLowerCase();
  const filteredSections = useMemo(() => {
    if (!normalizedQuery) return sections;
    return sections.filter(
      (s) =>
        s.title.toLowerCase().includes(normalizedQuery) ||
        s.summary.toLowerCase().includes(normalizedQuery) ||
        s.keywords.toLowerCase().includes(normalizedQuery) ||
        s.steps.some(
          (st) =>
            st.heading.toLowerCase().includes(normalizedQuery) || st.detail.toLowerCase().includes(normalizedQuery),
        ),
    );
  }, [sections, normalizedQuery]);

  const allExpanded = filteredSections.length > 0 && filteredSections.every((s) => Boolean(openIds[s.id]));

  const toggleAll = () => {
    const nextState = !allExpanded;
    const next: Record<string, boolean> = { ...openIds };
    for (const s of filteredSections) {
      next[s.id] = nextState;
    }
    setOpenIds(next);
  };

  return (
    <div className="space-y-6">
      {/* Studio Guide Hero + Personalized Environment Summary */}
      <div className="rounded-2xl bg-gradient-to-br from-slate-950 via-slate-900 to-slate-800 p-6 text-white shadow-sm">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="space-y-2 max-w-2xl">
            <div className="inline-flex items-center gap-1.5 rounded-full bg-red-600/20 border border-red-400/30 px-3 py-1 text-[11px] font-bold text-red-200 uppercase tracking-wider">
              <ShieldCheck className="h-3.5 w-3.5" /> Authenticated Admin Manual
            </div>
            <h2 className="text-xl sm:text-2xl font-black tracking-tight">
              How to Use {tenant?.name ? `${tenant.name} Studio` : 'Publisher Admin Studio'}
            </h2>
            <p className="text-xs sm:text-sm text-slate-300 leading-relaxed">
              Step-by-step operations manual for uploading daily PDFs, fixing story cutouts, configuring WhatsApp
              zero-touch publishing, tracking live readership, and managing branding.
            </p>
          </div>

          <div className="rounded-xl bg-white/10 border border-white/15 px-4 py-3 text-xs space-y-1.5 min-w-[230px]">
            <div className="flex items-center justify-between gap-3">
              <span className="text-slate-300">Active Plan</span>
              <span className="font-bold text-white uppercase">{tenant?.plan_name || 'Standard'}</span>
            </div>
            <div className="flex items-center justify-between gap-3">
              <span className="text-slate-300">Release Schedule</span>
              <span className="inline-flex items-center gap-1 font-bold text-amber-300">
                <Clock className="h-3.5 w-3.5" />
                {tenant?.publish_cutoff_time
                  ? `${tenant.publish_cutoff_time} (${tenant.publish_timezone || 'Asia/Kolkata'})`
                  : 'Immediate'}
              </span>
            </div>
            <div className="flex items-center justify-between gap-3">
              <span className="text-slate-300">Monetization</span>
              <span className="font-semibold text-emerald-300">
                {[
                  tenant?.features.direct_ads ? 'Sponsor Ads' : null,
                  tenant?.features.ebilling ? 'Ad eBilling' : null,
                ]
                  .filter(Boolean)
                  .join(' + ') || 'Reader Core'}
              </span>
            </div>
          </div>
        </div>

        {/* Daily 3-Step Quick Routine */}
        <div className="mt-5 grid grid-cols-1 md:grid-cols-3 gap-3">
          <button
            type="button"
            onClick={() => onNavigateTab('editions')}
            className="text-left rounded-xl bg-white/10 hover:bg-white/15 border border-white/15 p-3.5 transition cursor-pointer"
          >
            <div className="flex items-center gap-2 text-xs font-bold text-amber-300">
              <Upload className="h-4 w-4" /> Step 1 · Upload PDF
            </div>
            <p className="mt-1 text-[11px] text-slate-200 leading-relaxed">
              Pick today’s dated PDF in Editions & PDF Upload (or send via an authorized WhatsApp number).
            </p>
          </button>

          <button
            type="button"
            onClick={() => onNavigateTab('editor')}
            className="text-left rounded-xl bg-white/10 hover:bg-white/15 border border-white/15 p-3.5 transition cursor-pointer"
          >
            <div className="flex items-center gap-2 text-xs font-bold text-sky-300">
              <Layers className="h-4 w-4" /> Step 2 · Spot-Check Boxes
            </div>
            <p className="mt-1 text-[11px] text-slate-200 leading-relaxed">
              Resize corner handles, merge split columns, or draw missed stories in Visual Section Editor.
            </p>
          </button>

          <button
            type="button"
            onClick={() => onNavigateTab('traffic')}
            className="text-left rounded-xl bg-white/10 hover:bg-white/15 border border-white/15 p-3.5 transition cursor-pointer"
          >
            <div className="flex items-center gap-2 text-xs font-bold text-emerald-300">
              <BarChart3 className="h-4 w-4" /> Step 3 · Monitor Readership
            </div>
            <p className="mt-1 text-[11px] text-slate-200 leading-relaxed">
              Track live visitors, top clicked stories, and WhatsApp clip shares in Traffic & Activity.
            </p>
          </button>
        </div>
      </div>

      {/* Filter & Expand/Collapse Controls */}
      <div className="rounded-2xl bg-white p-4 shadow-xs border border-slate-200 flex flex-wrap items-center justify-between gap-3">
        <div className="relative flex-1 min-w-[220px] max-w-md">
          <Search className="h-4 w-4 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Filter guide (e.g. resize box, WhatsApp, GST invoice, Kannada)..."
            aria-label="Filter Admin How to Use topics"
            className="w-full rounded-lg border border-slate-300 pl-9 pr-3 py-2 text-xs text-slate-800 focus:border-red-600 focus:outline-none"
          />
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            aria-expanded={allExpanded}
            onClick={toggleAll}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-slate-50 px-3.5 py-2 text-xs font-bold text-slate-700 hover:bg-slate-100 cursor-pointer"
          >
            <BookOpen className="h-3.5 w-3.5" />
            {allExpanded ? 'Collapse All Sections' : 'Expand All Sections'}
          </button>
        </div>
      </div>

      {/* Accordion Handbook Sections (no headings inside <summary> per accessibility guidelines) */}
      <section aria-label="Publisher Admin Studio Step-by-Step Guide" className="space-y-3">
        {filteredSections.length === 0 ? (
          <div className="rounded-2xl bg-white p-8 text-center border border-slate-200 text-xs text-slate-500">
            No guide topics matched "{query}". Try clearing the search box.
          </div>
        ) : (
          filteredSections.map((sec) => {
            const isOpen = Boolean(openIds[sec.id]) || normalizedQuery.length > 0;
            return (
              <details
                key={sec.id}
                open={isOpen}
                onToggle={(e) => {
                  const opened = (e.currentTarget as HTMLDetailsElement).open;
                  setOpenIds((prev) => ({ ...prev, [sec.id]: opened }));
                }}
                className="group rounded-2xl bg-white border border-slate-200 shadow-xs overflow-hidden"
              >
                <summary className="list-none flex flex-wrap items-center justify-between gap-3 px-5 py-4 cursor-pointer hover:bg-slate-50 select-none">
                  <div className="flex items-center gap-3 min-w-0">
                    <ChevronDown
                      className={`h-4 w-4 text-slate-500 shrink-0 transition-transform duration-150 ${
                        isOpen ? 'rotate-0' : '-rotate-90'
                      }`}
                    />
                    <span className="font-bold text-sm text-slate-900">{sec.title}</span>
                    <span className="rounded-full bg-slate-100 px-2.5 py-0.5 text-[10px] font-bold text-slate-600 uppercase">
                      {sec.badge}
                    </span>
                  </div>
                </summary>

                <div className="border-t border-slate-100 px-5 py-4 space-y-4">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <p className="text-xs text-slate-600 leading-relaxed max-w-3xl">{sec.summary}</p>
                    {sec.actionTab && sec.actionLabel && (
                      <button
                        type="button"
                        onClick={() => onNavigateTab(sec.actionTab!)}
                        className="shrink-0 rounded-lg bg-slate-900 px-3.5 py-1.5 text-xs font-bold text-white hover:bg-slate-800 cursor-pointer"
                      >
                        {sec.actionLabel} →
                      </button>
                    )}
                  </div>

                  <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                    {sec.steps.map((step, idx) => (
                      <div key={idx} className="rounded-xl border border-slate-200 bg-slate-50/70 p-3.5 space-y-1">
                        <div className="font-bold text-xs text-slate-900">{step.heading}</div>
                        <p className="text-xs text-slate-600 leading-relaxed">{step.detail}</p>
                      </div>
                    ))}
                  </div>

                  {sec.tip && (
                    <div className="rounded-xl border border-amber-200 bg-amber-50 px-3.5 py-2.5 text-xs text-amber-950">
                      <strong>Desk Tip:</strong> {sec.tip}
                    </div>
                  )}
                </div>
              </details>
            );
          })
        )}
      </section>

      {/* Quick Feature-Tab Map */}
      <div className="rounded-2xl bg-white p-5 border border-slate-200">
        <div className="text-xs font-bold text-slate-800 uppercase tracking-wider mb-3">
          Quick Studio Tab Directory
        </div>
        <div className="grid grid-cols-2 sm:grid-cols-4 lg:grid-cols-5 gap-2 text-xs">
          {[
            { id: 'editions' as const, label: 'Editions & PDF Upload', icon: Upload },
            { id: 'editor' as const, label: 'Visual Section Editor', icon: Layers },
            { id: 'traffic' as const, label: 'Traffic & Activity', icon: BarChart3 },
            { id: 'whatsapp' as const, label: 'WhatsApp Auto-Publish', icon: Smartphone },
            { id: 'features' as const, label: 'Features & Branding', icon: Sliders },
            { id: 'publications' as const, label: 'Publications', icon: BookCopy },
            ...(tenant?.features.direct_ads
              ? [{ id: 'ads' as const, label: 'Sponsor Ads', icon: Megaphone }]
              : []),
            ...(tenant?.features.ebilling
              ? [{ id: 'billing' as const, label: 'Ad eBilling', icon: Receipt }]
              : []),
            { id: 'comments' as const, label: 'Comments Queue', icon: MessageSquare },
          ].map((item) => {
            const Icon = item.icon;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => onNavigateTab(item.id)}
                className="flex items-center gap-2 rounded-lg border border-slate-200 px-3 py-2 font-semibold text-slate-700 hover:border-red-500 hover:text-red-700 transition cursor-pointer text-left"
              >
                <Icon className="h-3.5 w-3.5 shrink-0" />
                <span className="truncate">{item.label}</span>
              </button>
            );
          })}
        </div>
      </div>
    </div>
  );
};

export default AdminHowToUseGuide;
