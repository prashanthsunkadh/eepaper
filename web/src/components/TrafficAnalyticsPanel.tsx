import React, { useState } from 'react';
import {
  Activity,
  BarChart3,
  Clock,
  Eye,
  Monitor,
  RefreshCw,
  Search,
  Share2,
  Smartphone,
  Tablet,
  Users,
} from 'lucide-react';
import type { DailyTrafficRow, TenantTrafficOverview } from '../lib/api';

interface TrafficAnalyticsPanelProps {
  traffic: TenantTrafficOverview | null;
  onRefresh: () => Promise<void>;
}

const EVENT_LABELS: Record<string, { label: string; color: string }> = {
  visit: { label: 'Edition Visit', color: 'bg-blue-100 text-blue-800' },
  page_turn: { label: 'Page Turn', color: 'bg-slate-100 text-slate-700' },
  story_open: { label: 'Story Opened', color: 'bg-emerald-100 text-emerald-800' },
  story_read_time: { label: 'Engaged Read', color: 'bg-indigo-100 text-indigo-800' },
  whatsapp_share: { label: 'WhatsApp Share', color: 'bg-green-100 text-green-800' },
  clip_download: { label: 'QR Clip Download', color: 'bg-amber-100 text-amber-800' },
  pdf_download: { label: 'PDF Download', color: 'bg-rose-100 text-rose-800' },
  archive_search: { label: 'Archive Search', color: 'bg-purple-100 text-purple-800' },
  ad_click: { label: 'Sponsor Ad Click', color: 'bg-orange-100 text-orange-800' },
  read_aloud: { label: 'Voice Read-Aloud', color: 'bg-teal-100 text-teal-800' },
};

function formatDuration(totalSeconds: number, visitors: number): string {
  if (!totalSeconds || totalSeconds <= 0) return '0s';
  const avg = visitors > 0 ? Math.round(totalSeconds / visitors) : totalSeconds;
  const mins = Math.floor(avg / 60);
  const secs = avg % 60;
  return mins > 0 ? `${mins}m ${secs}s` : `${secs}s`;
}

export const TrafficAnalyticsPanel: React.FC<TrafficAnalyticsPanelProps> = ({ traffic, onRefresh }) => {
  const [range, setRange] = useState<'today' | '7d' | '30d' | 'all'>('7d');
  const [refreshing, setRefreshing] = useState(false);

  const emptyRow: DailyTrafficRow = {
    day_date: '',
    unique_visitors: 0,
    page_views: 0,
    story_reads: 0,
    whatsapp_shares: 0,
    pdf_downloads: 0,
    search_queries: 0,
    ad_clicks: 0,
    mobile_views: 0,
    desktop_views: 0,
    tablet_views: 0,
    source_direct: 0,
    source_whatsapp: 0,
    source_search: 0,
    source_social: 0,
    source_referral: 0,
    total_read_seconds: 0,
  };

  const activeWindow =
    !traffic
      ? emptyRow
      : range === 'today'
      ? traffic.today
      : range === '7d'
      ? traffic.last_7d
      : range === '30d'
      ? traffic.last_30d
      : traffic.all_time || traffic.last_30d;

  const series = traffic?.daily_series || [];
  const maxBar = Math.max(1, ...series.map((d) => Math.max(d.page_views, d.story_reads, d.unique_visitors)));

  const totalDevice = Math.max(
    1,
    activeWindow.mobile_views + activeWindow.desktop_views + activeWindow.tablet_views,
  );
  const totalSource = Math.max(
    1,
    activeWindow.source_whatsapp +
      activeWindow.source_direct +
      activeWindow.source_search +
      activeWindow.source_social +
      activeWindow.source_referral,
  );

  const handleRefreshClick = async () => {
    setRefreshing(true);
    try {
      await onRefresh();
    } finally {
      setRefreshing(false);
    }
  };

  return (
    <div className="space-y-6">
      {/* Header & Window Selector */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl bg-white p-5 border border-slate-200 shadow-2xs">
        <div>
          <h2 className="font-bold text-base text-slate-900 flex items-center gap-2">
            <BarChart3 className="h-5 w-5 text-red-600" />
            Readership Traffic & User Activity Analytics
          </h2>
          <p className="text-xs text-slate-500 mt-0.5">
            Privacy-safe daily visitor deduplication, acquisition channels, story engagement time, and live reader activity stream.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2 text-xs">
          <div className="inline-flex items-center gap-1.5 rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-1.5 font-bold text-emerald-800">
            <span className="h-2 w-2 rounded-full bg-emerald-500 animate-pulse" />
            <span>Live Now: {(traffic?.live_visitors ?? 0).toLocaleString()}</span>
          </div>

          <div className="flex rounded-lg bg-slate-100 p-1 font-semibold">
            {(
              [
                { id: 'today', label: 'Today' },
                { id: '7d', label: 'Last 7 Days' },
                { id: '30d', label: 'Last 30 Days' },
                { id: 'all', label: 'All Time' },
              ] as const
            ).map((opt) => (
              <button
                key={opt.id}
                type="button"
                onClick={() => setRange(opt.id)}
                className={`rounded-md px-3 py-1.5 transition cursor-pointer ${
                  range === opt.id ? 'bg-slate-900 text-white shadow-2xs' : 'text-slate-600 hover:text-slate-900'
                }`}
              >
                {opt.label}
              </button>
            ))}
          </div>

          <button
            type="button"
            onClick={handleRefreshClick}
            className="flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-2 font-bold text-slate-700 hover:bg-slate-50 cursor-pointer"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${refreshing ? 'animate-spin' : ''}`} />
            Refresh
          </button>
        </div>
      </div>

      {/* 6 Primary KPI Cards */}
      <div className="grid grid-cols-2 md:grid-cols-3 lg:grid-cols-6 gap-3">
        {[
          { label: 'Unique Visitors', val: activeWindow.unique_visitors.toLocaleString(), icon: Users, accent: 'text-blue-700' },
          { label: 'Page Views', val: activeWindow.page_views.toLocaleString(), icon: Eye, accent: 'text-slate-900' },
          { label: 'Stories Read', val: activeWindow.story_reads.toLocaleString(), icon: Activity, accent: 'text-emerald-700' },
          { label: 'WhatsApp & Clips', val: activeWindow.whatsapp_shares.toLocaleString(), icon: Share2, accent: 'text-green-700' },
          {
            label: 'Avg Read Time',
            val: formatDuration(activeWindow.total_read_seconds, activeWindow.unique_visitors),
            icon: Clock,
            accent: 'text-indigo-700',
          },
          { label: 'Archive Searches', val: activeWindow.search_queries.toLocaleString(), icon: Search, accent: 'text-purple-700' },
        ].map((card) => {
          const Icon = card.icon;
          return (
            <div key={card.label} className="rounded-xl bg-white p-4 border border-slate-200 shadow-2xs">
              <div className="flex items-center justify-between text-[11px] font-bold uppercase text-slate-500">
                <span>{card.label}</span>
                <Icon className={`h-4 w-4 ${card.accent}`} />
              </div>
              <p className={`text-2xl font-black mt-1.5 ${card.accent}`}>{card.val}</p>
            </div>
          );
        })}
      </div>

      {/* 14-Day Trend + Device & Traffic Source Breakdown */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
        {/* 14-Day Daily Bar Chart */}
        <div className="lg:col-span-2 rounded-2xl bg-white p-5 border border-slate-200 space-y-4">
          <div className="flex items-center justify-between">
            <h3 className="font-bold text-sm text-slate-900">14-Day Readership Trend</h3>
            <div className="flex items-center gap-3 text-[11px] font-semibold text-slate-600">
              <span className="flex items-center gap-1">
                <span className="inline-block h-2.5 w-2.5 rounded-xs bg-slate-900" /> Page Views
              </span>
              <span className="flex items-center gap-1">
                <span className="inline-block h-2.5 w-2.5 rounded-xs bg-red-600" /> Story Reads
              </span>
            </div>
          </div>

          <div className="grid grid-cols-14 gap-1.5 items-end h-44 pt-4 border-b border-slate-200 px-1">
            {series.map((d) => {
              const pvH = Math.max(4, Math.round((d.page_views / maxBar) * 140));
              const srH = Math.max(d.story_reads > 0 ? 4 : 0, Math.round((d.story_reads / maxBar) * 140));
              const shortDay = d.day_date.slice(5);
              return (
                <div
                  key={d.day_date}
                  title={`${d.day_date}\nVisitors: ${d.unique_visitors}\nPage Views: ${d.page_views}\nStory Reads: ${d.story_reads}`}
                  className="flex flex-col items-center gap-1"
                >
                  <div className="flex items-end gap-0.5 h-36">
                    <div style={{ height: `${pvH}px` }} className="w-2 sm:w-2.5 rounded-t bg-slate-900 transition-all" />
                    <div style={{ height: `${srH}px` }} className="w-2 sm:w-2.5 rounded-t bg-red-600 transition-all" />
                  </div>
                  <span className="text-[9px] font-mono text-slate-500 rotate-[-35deg] origin-top-left mt-1">
                    {shortDay}
                  </span>
                </div>
              );
            })}
          </div>
        </div>

        {/* Device & Source Channels */}
        <div className="rounded-2xl bg-white p-5 border border-slate-200 space-y-5">
          <div>
            <h3 className="font-bold text-sm text-slate-900 mb-3">Reader Devices</h3>
            <div className="space-y-2.5 text-xs">
              {[
                { label: 'Mobile Phones', val: activeWindow.mobile_views, icon: Smartphone, bar: 'bg-red-600' },
                { label: 'Desktop / Laptop', val: activeWindow.desktop_views, icon: Monitor, bar: 'bg-slate-800' },
                { label: 'Tablets', val: activeWindow.tablet_views, icon: Tablet, bar: 'bg-amber-500' },
              ].map((dv) => {
                const pct = Math.round((dv.val / totalDevice) * 100);
                const Icon = dv.icon;
                return (
                  <div key={dv.label}>
                    <div className="flex justify-between font-semibold text-slate-700 mb-1">
                      <span className="flex items-center gap-1.5">
                        <Icon className="h-3.5 w-3.5 text-slate-500" /> {dv.label}
                      </span>
                      <span>
                        {dv.val.toLocaleString()} ({dv.val > 0 ? pct : 0}%)
                      </span>
                    </div>
                    <div className="h-2 w-full rounded-full bg-slate-100 overflow-hidden">
                      <div style={{ width: `${dv.val > 0 ? Math.max(4, pct) : 0}%` }} className={`h-full ${dv.bar}`} />
                    </div>
                  </div>
                );
              })}
            </div>
          </div>

          <div className="border-t border-slate-100 pt-4">
            <h3 className="font-bold text-sm text-slate-900 mb-2.5">Traffic Sources</h3>
            <div className="space-y-2 text-xs">
              {[
                { label: 'WhatsApp & QR Clips', val: activeWindow.source_whatsapp, color: 'bg-emerald-600' },
                { label: 'Direct / Bookmarks', val: activeWindow.source_direct, color: 'bg-slate-700' },
                { label: 'Google / Search', val: activeWindow.source_search, color: 'bg-blue-600' },
                { label: 'Social Networks', val: activeWindow.source_social, color: 'bg-purple-600' },
                { label: 'External Referrals', val: activeWindow.source_referral, color: 'bg-amber-600' },
              ].map((src) => {
                const pct = Math.round((src.val / totalSource) * 100);
                return (
                  <div key={src.label} className="flex items-center justify-between">
                    <span className="flex items-center gap-2 font-medium text-slate-700">
                      <span className={`h-2 w-2 rounded-full ${src.color}`} />
                      {src.label}
                    </span>
                    <span className="font-bold text-slate-900">
                      {src.val.toLocaleString()}{' '}
                      <span className="text-slate-400 font-normal">({src.val > 0 ? pct : 0}%)</span>
                    </span>
                  </div>
                );
              })}
            </div>
          </div>
        </div>
      </div>

      {/* Top Stories Leaderboard + Live Reader Activity Stream */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <div className="rounded-2xl bg-white p-5 border border-slate-200 space-y-3">
          <h3 className="font-bold text-sm text-slate-900">Top Read & Shared Stories</h3>
          {!traffic?.top_stories?.length ? (
            <p className="py-8 text-center text-xs text-slate-400">
              Story views and WhatsApp shares will rank here as readers open articles.
            </p>
          ) : (
            <div className="divide-y divide-slate-100 text-xs">
              {traffic.top_stories.map((st, idx) => (
                <div key={st.section_id} className="py-2.5 flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5 text-[11px] text-slate-500">
                      <span className="font-black text-red-700">#{idx + 1}</span>
                      <span className="font-semibold uppercase text-slate-700">{st.category}</span>
                      <span>• {st.edition_date} (Pg {st.page_number})</span>
                    </div>
                    <p className="font-bold text-slate-900 truncate mt-0.5">{st.headline}</p>
                  </div>
                  <div className="shrink-0 text-right font-semibold">
                    <span className="inline-block rounded bg-slate-100 px-2 py-0.5 text-slate-800 mr-1">
                      {st.views} reads
                    </span>
                    <span className="inline-block rounded bg-emerald-50 px-2 py-0.5 text-emerald-800">
                      {st.shares} shares
                    </span>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>

        <div className="rounded-2xl bg-white p-5 border border-slate-200 space-y-3">
          <h3 className="font-bold text-sm text-slate-900">Recent Reader Activity Stream</h3>
          {!traffic?.recent_events?.length ? (
            <p className="py-8 text-center text-xs text-slate-400">
              No reader events recorded yet. Open the Public Reader to generate live visit & story activity.
            </p>
          ) : (
            <div className="max-h-80 overflow-y-auto divide-y divide-slate-100 text-xs pr-1">
              {traffic.recent_events.map((ev) => {
                const meta = EVENT_LABELS[ev.event_type] || {
                  label: ev.event_type,
                  color: 'bg-slate-100 text-slate-700',
                };
                return (
                  <div key={ev.id} className="py-2.5 flex items-start justify-between gap-2">
                    <div className="min-w-0 space-y-0.5">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className={`rounded px-1.5 py-0.5 text-[10px] font-bold ${meta.color}`}>
                          {meta.label}
                        </span>
                        <span className="text-[11px] text-slate-500 capitalize">
                          {ev.device_type} • via {ev.traffic_source}
                        </span>
                        {ev.duration_sec ? (
                          <span className="text-[11px] font-semibold text-indigo-700">
                            • {ev.duration_sec}s read
                          </span>
                        ) : null}
                      </div>
                      {ev.meta_label && (
                        <p className="font-medium text-slate-800 truncate">{ev.meta_label}</p>
                      )}
                    </div>
                    <span className="shrink-0 text-[10px] font-mono text-slate-400">
                      {new Date(ev.created_at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })}
                    </span>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
