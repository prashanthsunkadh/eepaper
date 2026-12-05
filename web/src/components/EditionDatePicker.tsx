import React, { useEffect, useId, useMemo, useRef, useState } from 'react';
import { Calendar, ChevronDown, ChevronLeft, ChevronRight } from 'lucide-react';
import { apiFetch, type Edition } from '../lib/api';

interface PlainDateTuple {
  year: number;
  month: number; // 1-12
  day: number; // 1-31
}

const WEEKDAYS = ['Su', 'Mo', 'Tu', 'We', 'Th', 'Fr', 'Sa'] as const;
const MONTHS_SHORT = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'] as const;
const MONTHS_LONG = [
  'January',
  'February',
  'March',
  'April',
  'May',
  'June',
  'July',
  'August',
  'September',
  'October',
  'November',
  'December',
] as const;

type TemporalPlainDateLike = {
  year: number;
  month: number;
  day: number;
  dayOfWeek: number; // 1 (Mon) .. 7 (Sun)
  daysInMonth: number;
};

type TemporalGlobalLike = {
  PlainDate?: {
    from: (iso: string) => TemporalPlainDateLike;
  };
};

/** Parse an ISO YYYY-MM-DD calendar date without time-zone shift. */
function parsePlainDate(iso: string): PlainDateTuple | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec((iso || '').trim());
  if (!m) return null;
  const year = Number(m[1]);
  const month = Number(m[2]);
  const day = Number(m[3]);
  if (month < 1 || month > 12 || day < 1 || day > 31) return null;
  return { year, month, day };
}

function toISODate(year: number, month: number, day: number): string {
  return `${String(year).padStart(4, '0')}-${String(month).padStart(2, '0')}-${String(day).padStart(2, '0')}`;
}

function getMonthMetrics(year: number, month: number): { firstWeekday: number; daysInMonth: number } {
  const TemporalAPI = (globalThis as unknown as { Temporal?: TemporalGlobalLike }).Temporal;
  if (TemporalAPI?.PlainDate) {
    try {
      const pd = TemporalAPI.PlainDate.from(toISODate(year, month, 1));
      return {
        firstWeekday: pd.dayOfWeek % 7, // Convert 7 (Sun) -> 0, 1..6 -> 1..6
        daysInMonth: pd.daysInMonth,
      };
    } catch {
      // Fall back to pure UTC calendar math
    }
  }
  const first = new Date(Date.UTC(year, month - 1, 1));
  const last = new Date(Date.UTC(year, month, 0));
  return {
    firstWeekday: first.getUTCDay(),
    daysInMonth: last.getUTCDate(),
  };
}

function formatTriggerDate(iso: string): string {
  const parsed = parsePlainDate(iso);
  if (!parsed) return iso;
  const TemporalAPI = (globalThis as unknown as { Temporal?: TemporalGlobalLike }).Temporal;
  let weekdayIdx: number;
  if (TemporalAPI?.PlainDate) {
    try {
      weekdayIdx = TemporalAPI.PlainDate.from(toISODate(parsed.year, parsed.month, parsed.day)).dayOfWeek % 7;
    } catch {
      weekdayIdx = new Date(Date.UTC(parsed.year, parsed.month - 1, parsed.day)).getUTCDay();
    }
  } else {
    weekdayIdx = new Date(Date.UTC(parsed.year, parsed.month - 1, parsed.day)).getUTCDay();
  }
  const dayNames = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'] as const;
  return `${dayNames[weekdayIdx]}, ${String(parsed.day).padStart(2, '0')} ${MONTHS_SHORT[parsed.month - 1]} ${parsed.year}`;
}

interface EditionDatePickerProps {
  editions: Edition[];
  activeEdition?: Edition | null;
  pubSlug?: string;
  onSelectEdition: (editionId: string) => void;
}

export const EditionDatePicker: React.FC<EditionDatePickerProps> = ({
  editions,
  activeEdition,
  pubSlug = '',
  onSelectEdition,
}) => {
  const popoverId = useId();
  const popoverRef = useRef<HTMLDivElement | null>(null);
  const containerRef = useRef<HTMLDivElement | null>(null);
  const supportsPopover = useMemo(
    () => typeof HTMLElement !== 'undefined' && Object.hasOwn(HTMLElement.prototype, 'popover'),
    [],
  );

  const [fallbackOpen, setFallbackOpen] = useState(false);
  const [dateMissHint, setDateMissHint] = useState('');
  const [extraEditions, setExtraEditions] = useState<Edition[]>([]);
  const [monthLoading, setMonthLoading] = useState(false);
  const fetchedMonthsRef = useRef<Set<string>>(new Set());

  const fetchMonthEditions = (year: number, month: number) => {
    const ym = `${String(year).padStart(4, '0')}-${String(month).padStart(2, '0')}`;
    const cacheKey = `${pubSlug}|${ym}`;
    if (fetchedMonthsRef.current.has(cacheKey)) return;
    fetchedMonthsRef.current.add(cacheKey);
    const params = new URLSearchParams({ month: ym });
    if (pubSlug) params.set('pub', pubSlug);
    setMonthLoading(true);
    apiFetch<{ editions: Edition[] }>(`/api/v1/public/editions?${params.toString()}`)
      .then((res) => {
        if (res.editions?.length) {
          setExtraEditions((prev) => {
            const seen = new Set(prev.map((e) => e.id));
            const next = [...prev];
            for (const ed of res.editions) {
              if (!seen.has(ed.id)) next.push(ed);
            }
            return next;
          });
        }
      })
      .catch(() => {})
      .finally(() => setMonthLoading(false));
  };

  const mergedEditions = useMemo(() => {
    const byId = new Map<string, Edition>();
    for (const ed of editions) byId.set(ed.id, ed);
    for (const ed of extraEditions) {
      if (!byId.has(ed.id)) byId.set(ed.id, ed);
    }
    return Array.from(byId.values()).sort((a, b) => b.edition_date.localeCompare(a.edition_date));
  }, [editions, extraEditions]);

  // Group published editions by YYYY-MM-DD (editions already arrive ordered newest-first)
  const editionsByDate = useMemo(() => {
    const map = new Map<string, Edition[]>();
    for (const ed of mergedEditions) {
      const key = (ed.edition_date || '').slice(0, 10);
      if (!key) continue;
      const list = map.get(key);
      if (list) {
        list.push(ed);
      } else {
        map.set(key, [ed]);
      }
    }
    return map;
  }, [mergedEditions]);

  const activeDate = (activeEdition?.edition_date || editions[0]?.edition_date || '').slice(0, 10);
  const initialYM = useMemo(() => {
    const parsed = parsePlainDate(activeDate);
    if (parsed) return { year: parsed.year, month: parsed.month };
    const now = new Date();
    return { year: now.getUTCFullYear(), month: now.getUTCMonth() + 1 };
  }, [activeDate]);

  const [viewYM, setViewYM] = useState<{ year: number; month: number }>(initialYM);

  useEffect(() => {
    const parsed = parsePlainDate(activeDate);
    if (parsed) {
      setViewYM({ year: parsed.year, month: parsed.month });
    }
    setDateMissHint('');
  }, [activeDate]);

  // Sync native popover dismiss & reset calendar month when opened
  useEffect(() => {
    if (!supportsPopover) return;
    const el = popoverRef.current;
    if (!el) return;
    const onToggle = (evt: Event) => {
      const toggleEvt = evt as Event & { newState?: string };
      if (toggleEvt.newState === 'open') {
        const parsed = parsePlainDate(activeDate);
        if (parsed) setViewYM({ year: parsed.year, month: parsed.month });
        setDateMissHint('');
      }
    };
    el.addEventListener('toggle', onToggle);
    return () => el.removeEventListener('toggle', onToggle);
  }, [supportsPopover, activeDate]);

  // Fallback outside-click & Escape handling only when Popover API is unavailable
  useEffect(() => {
    if (supportsPopover || !fallbackOpen) return;
    const onDocClick = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setFallbackOpen(false);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setFallbackOpen(false);
    };
    document.addEventListener('mousedown', onDocClick);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onDocClick);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [supportsPopover, fallbackOpen]);

  const closePopover = () => {
    if (supportsPopover) {
      (popoverRef.current as (HTMLDivElement & { hidePopover?: () => void }) | null)?.hidePopover?.();
    } else {
      setFallbackOpen(false);
    }
  };

  const shiftMonth = (delta: number) => {
    setViewYM((prev) => {
      const m0 = prev.month - 1 + delta;
      const year = prev.year + Math.floor(m0 / 12);
      const month = (((m0 % 12) + 12) % 12) + 1;
      fetchMonthEditions(year, month);
      return { year, month };
    });
  };

  const activeIdx = activeEdition ? mergedEditions.findIndex((e) => e.id === activeEdition.id) : 0;
  const newerEdition = activeIdx > 0 ? mergedEditions[activeIdx - 1] : undefined;
  const olderEdition =
    activeIdx >= 0 && activeIdx < mergedEditions.length - 1 ? mergedEditions[activeIdx + 1] : undefined;

  const sortedDates = useMemo(() => Array.from(editionsByDate.keys()).sort(), [editionsByDate]);
  const oldestDate = sortedDates[0] || '';
  const latestDate = sortedDates[sortedDates.length - 1] || '';

  const { firstWeekday, daysInMonth } = useMemo(
    () => getMonthMetrics(viewYM.year, viewYM.month),
    [viewYM.year, viewYM.month],
  );

  const handlePickDate = (isoDate: string) => {
    const matches = editionsByDate.get(isoDate);
    if (!matches || matches.length === 0) {
      setDateMissHint(`No edition published on ${isoDate}`);
      return;
    }
    setDateMissHint('');
    onSelectEdition(matches[0].id);
    if (matches.length === 1) {
      closePopover();
    }
  };

  const activeDateEditions = editionsByDate.get(activeDate) || [];

  const panelBody = (
    <div className="w-[310px] max-w-[calc(100vw-1.5rem)] rounded-xl border border-slate-200 bg-white p-3.5 text-slate-900 shadow-2xl">
      {/* Month Navigation */}
      <div className="mb-3 flex items-center justify-between gap-2">
        <button
          type="button"
          onClick={() => shiftMonth(-1)}
          aria-label="Previous month"
          className="rounded-lg border border-slate-200 p-1.5 text-slate-600 hover:bg-slate-100 cursor-pointer"
        >
          <ChevronLeft className="h-4 w-4" />
        </button>

        <div className="text-center">
          <div className="text-sm font-bold text-slate-900">
            {MONTHS_LONG[viewYM.month - 1]} {viewYM.year}
          </div>
          {latestDate && activeDate !== latestDate && (
            <button
              type="button"
              onClick={() => handlePickDate(latestDate)}
              className="text-[11px] font-semibold text-red-700 hover:underline cursor-pointer"
            >
              Jump to Latest ({formatTriggerDate(latestDate)})
            </button>
          )}
        </div>

        <button
          type="button"
          onClick={() => shiftMonth(1)}
          aria-label="Next month"
          className="rounded-lg border border-slate-200 p-1.5 text-slate-600 hover:bg-slate-100 cursor-pointer"
        >
          <ChevronRight className="h-4 w-4" />
        </button>
      </div>

      {/* Day of Week Labels */}
      <div className="mb-1 grid grid-cols-7 text-center text-[11px] font-semibold text-slate-400">
        {WEEKDAYS.map((wd) => (
          <div key={wd} className="py-1">
            {wd}
          </div>
        ))}
      </div>

      {/* Calendar Days */}
      <div className="grid grid-cols-7 gap-1 text-center text-xs">
        {Array.from({ length: firstWeekday }).map((_, idx) => (
          <div key={`pad-${idx}`} aria-hidden="true" className="h-8" />
        ))}
        {Array.from({ length: daysInMonth }, (_, i) => i + 1).map((day) => {
          const iso = toISODate(viewYM.year, viewYM.month, day);
          const dayEditions = editionsByDate.get(iso);
          const hasEdition = Boolean(dayEditions && dayEditions.length > 0);
          const isSelected = iso === activeDate;
          return (
            <button
              key={iso}
              type="button"
              disabled={!hasEdition}
              onClick={() => handlePickDate(iso)}
              title={
                hasEdition
                  ? `${dayEditions![0].title} (${dayEditions!.length} edition${dayEditions!.length > 1 ? 's' : ''})`
                  : 'No edition published on this date'
              }
              className={`relative flex h-8 w-full flex-col items-center justify-center rounded-lg transition ${
                isSelected
                  ? 'bg-red-700 font-bold text-white shadow-sm cursor-pointer'
                  : hasEdition
                    ? 'bg-amber-50 font-bold text-slate-900 ring-1 ring-amber-300 hover:bg-amber-100 cursor-pointer'
                    : 'text-slate-300 cursor-not-allowed'
              }`}
            >
              <span>{day}</span>
              {hasEdition && !isSelected && (
                <span className="h-1 w-1 rounded-full bg-red-600" aria-hidden="true" />
              )}
            </button>
          );
        })}
      </div>

      {/* Same-Date Multiple Editions Switcher (when Supplements / Extra Editions exist on activeDate) */}
      {activeDateEditions.length > 1 && (
        <div className="mt-3 border-t border-slate-100 pt-2.5">
          <div className="mb-1.5 text-[11px] font-semibold uppercase tracking-wide text-slate-500">
            Editions on {formatTriggerDate(activeDate)}
          </div>
          <div className="flex flex-col gap-1">
            {activeDateEditions.map((ed) => {
              const selected = ed.id === activeEdition?.id;
              return (
                <button
                  key={ed.id}
                  type="button"
                  onClick={() => {
                    onSelectEdition(ed.id);
                    closePopover();
                  }}
                  className={`flex items-center justify-between rounded-md px-2.5 py-1.5 text-left text-xs transition cursor-pointer ${
                    selected
                      ? 'bg-red-50 font-bold text-red-800 ring-1 ring-red-200'
                      : 'bg-slate-50 text-slate-700 hover:bg-slate-100'
                  }`}
                >
                  <span className="truncate">{ed.title}</span>
                  <span className="ml-2 shrink-0 text-[10px] text-slate-500">{ed.page_count}p</span>
                </button>
              );
            })}
          </div>
        </div>
      )}

      {/* Quick Native Date Input Jump + Legend */}
      <div className="mt-3 border-t border-slate-100 pt-2.5 space-y-2">
        <div className="flex items-center justify-between gap-2">
          <label htmlFor={`${popoverId}-date-input`} className="text-[11px] font-medium text-slate-500">
            Go to date:
          </label>
          <input
            id={`${popoverId}-date-input`}
            type="date"
            value={activeDate}
            min={oldestDate || undefined}
            max={latestDate || undefined}
            onChange={(e) => {
              const val = e.target.value;
              if (!val) return;
              const parsed = parsePlainDate(val);
              if (parsed) setViewYM({ year: parsed.year, month: parsed.month });
              handlePickDate(val);
            }}
            className="rounded-md border border-slate-200 px-2 py-1 text-xs text-slate-800 focus:border-red-600 focus:outline-none"
          />
        </div>
        {dateMissHint && <p className="text-[11px] font-medium text-amber-700">{dateMissHint}</p>}
        <div className="flex items-center justify-between text-[11px] text-slate-400">
          <span className="inline-flex items-center gap-1.5">
            <span className="inline-block h-2 w-2 rounded-full bg-amber-400 ring-1 ring-red-500" /> Published issue
          </span>
          <span>{monthLoading ? 'Loading archive...' : `${mergedEditions.length} issue${mergedEditions.length === 1 ? '' : 's'}`}</span>
        </div>
      </div>
    </div>
  );

  const popoverProps = supportsPopover ? ({ popover: 'auto' } as React.HTMLAttributes<HTMLDivElement>) : {};
  const triggerPopoverProps = supportsPopover
    ? ({ popoverTarget: popoverId } as React.ButtonHTMLAttributes<HTMLButtonElement>)
    : {
        'aria-expanded': fallbackOpen,
        'aria-controls': popoverId,
        onClick: () => setFallbackOpen((o) => !o),
      };

  return (
    <div ref={containerRef} className="relative flex items-center rounded-lg bg-white/10 p-0.5 text-xs">
      <button
        type="button"
        disabled={!olderEdition}
        onClick={() => olderEdition && onSelectEdition(olderEdition.id)}
        title={olderEdition ? `Older issue: ${olderEdition.edition_date}` : 'No older issue'}
        aria-label="Previous edition date"
        className="rounded-md p-1.5 text-slate-200 hover:bg-white/10 disabled:opacity-30 disabled:cursor-not-allowed cursor-pointer"
      >
        <ChevronLeft className="h-3.5 w-3.5" />
      </button>

      <button
        type="button"
        {...triggerPopoverProps}
        aria-label={`Choose edition date (${activeDate ? formatTriggerDate(activeDate) : 'Select date'})`}
        className="flex items-center gap-1.5 rounded-md px-2.5 py-1 font-semibold text-white hover:bg-white/10 transition cursor-pointer"
      >
        <Calendar className="h-3.5 w-3.5 text-amber-400 shrink-0" />
        <span>{activeDate ? formatTriggerDate(activeDate) : 'Select Date'}</span>
        {activeDateEditions.length > 1 && activeEdition?.title && (
          <span className="hidden md:inline max-w-[120px] truncate rounded bg-white/15 px-1.5 py-0.5 text-[10px] font-medium text-amber-200">
            {activeEdition.title}
          </span>
        )}
        <ChevronDown className="h-3.5 w-3.5 text-slate-300 shrink-0" />
      </button>

      <button
        type="button"
        disabled={!newerEdition}
        onClick={() => newerEdition && onSelectEdition(newerEdition.id)}
        title={newerEdition ? `Newer issue: ${newerEdition.edition_date}` : 'Already on latest issue'}
        aria-label="Next edition date"
        className="rounded-md p-1.5 text-slate-200 hover:bg-white/10 disabled:opacity-30 disabled:cursor-not-allowed cursor-pointer"
      >
        <ChevronRight className="h-3.5 w-3.5" />
      </button>

      {supportsPopover ? (
        <div
          id={popoverId}
          ref={popoverRef}
          {...popoverProps}
          className="edition-picker-popover bg-transparent p-0 border-0 shadow-none"
        >
          {panelBody}
        </div>
      ) : (
        fallbackOpen && (
          <div id={popoverId} className="fixed sm:absolute right-2 sm:right-0 top-16 sm:top-full sm:mt-2 z-50">
            {panelBody}
          </div>
        )
      )}
    </div>
  );
};
