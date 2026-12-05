import React, { useEffect, useState } from 'react';
import { ArrowLeft } from 'lucide-react';
import {
  apiFetch,
  getActiveTenantQuery,
  type Edition,
  type Page,
  type Section,
  type Tenant,
} from '../lib/api';
import { SectionArticleModal } from '../components/SectionArticleModal';

export const SectionStandalonePage: React.FC<{ editionSlug: string; sectionSlug: string }> = ({
  editionSlug,
  sectionSlug,
}) => {
  const [payload, setPayload] = useState<{
    tenant: Tenant;
    edition: Edition;
    page: Page;
    section: Section;
  } | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    apiFetch<{ tenant: Tenant; edition: Edition; page: Page; section: Section }>(
      `/api/v1/public/editions/${encodeURIComponent(editionSlug)}/sections/${encodeURIComponent(sectionSlug)}`,
    )
      .then(setPayload)
      .catch((e) => setError(e instanceof Error ? e.message : 'Story not found'));
  }, [editionSlug, sectionSlug]);

  const tenantQ = getActiveTenantQuery();

  if (error) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-stone-100 p-6">
        <div className="bg-white rounded-xl p-6 shadow border text-center max-w-md">
          <p className="font-bold text-red-700 mb-2">{error}</p>
          <a href={`/${tenantQ ? `?tenant=${tenantQ}` : ''}`} className="text-xs underline text-slate-700">
            Return to Digital Edition
          </a>
        </div>
      </div>
    );
  }

  if (!payload) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-stone-100">
        <div className="h-7 w-7 animate-spin rounded-full border-4 border-slate-900 border-t-transparent" />
      </div>
    );
  }

  return (
    <div className="min-h-screen flex flex-col bg-stone-100">
      <div
        style={{ backgroundColor: payload.tenant.masthead_bg || '#0f172a' }}
        className="px-4 py-3 text-white flex items-center justify-between shadow"
      >
        <a
          href={`/e/${payload.edition.slug}${tenantQ ? `?tenant=${tenantQ}` : ''}`}
          className="flex items-center gap-2 text-xs font-semibold text-amber-300 hover:underline"
        >
          <ArrowLeft className="h-4 w-4" /> Open Full Interactive Edition ({payload.edition.edition_date})
        </a>
        <span className="font-editorial font-bold uppercase tracking-wide text-sm">
          {payload.tenant.name}
        </span>
      </div>

      <div className="flex-1">
        <SectionArticleModal
          tenant={payload.tenant}
          edition={payload.edition}
          page={payload.page}
          section={payload.section}
          isStandalonePage
        />
      </div>

      <footer className="bg-slate-900 text-slate-300 text-xs py-5 px-4 text-center border-t border-slate-800 space-y-1">
        <p className="font-medium">
          {/copyright|©/i.test(payload.tenant.footer_text || '')
            ? payload.tenant.footer_text
            : `Copyright © ${new Date().getFullYear()} ${payload.tenant.name}. All Rights Reserved.`}
        </p>
        {payload.tenant.footer_text && !/copyright|©/i.test(payload.tenant.footer_text) && (
          <p className="text-[11px] text-slate-400">{payload.tenant.footer_text}</p>
        )}
      </footer>
    </div>
  );
};
