import React, { useState } from 'react';
import { ChevronLeft, ChevronRight, BookOpen } from 'lucide-react';
import type { Page, Section } from '../lib/api';

interface FlipbookSpreadProps {
  pages: Page[];
  sections: Section[];
  currentPageNo: number;
  onSelectPage: (pageNo: number) => void;
  onSelectSection: (sec: Section) => void;
}

/**
 * Magazine 2-Page Spread & Flipbook Mode:
 * Displays Page 1 as a centered glossy cover, then pairs subsequent pages (2-3, 4-5, ...)
 * side-by-side with central book-spine shading and interactive clickable story zones.
 */
export const FlipbookSpread: React.FC<FlipbookSpreadProps> = ({
  pages,
  sections,
  currentPageNo,
  onSelectPage,
  onSelectSection,
}) => {
  const [hoveredSec, setHoveredSec] = useState<string | null>(null);
  const [flipping, setFlipping] = useState(false);

  if (pages.length === 0) return null;

  const isCover = currentPageNo === 1;
  const leftPageNo = isCover ? 1 : currentPageNo % 2 === 0 ? currentPageNo : currentPageNo - 1;
  const rightPageNo = isCover ? null : leftPageNo + 1 <= pages.length ? leftPageNo + 1 : null;

  const leftPage = pages.find((p) => p.page_number === leftPageNo);
  const rightPage = rightPageNo ? pages.find((p) => p.page_number === rightPageNo) : undefined;

  const triggerTurn = (targetPage: number) => {
    setFlipping(true);
    setTimeout(() => {
      onSelectPage(targetPage);
      setFlipping(false);
    }, 180);
  };

  const canPrev = currentPageNo > 1;
  const canNext = isCover ? pages.length > 1 : (rightPageNo || leftPageNo) < pages.length;

  const handlePrev = () => {
    if (!canPrev) return;
    if (leftPageNo <= 2) triggerTurn(1);
    else triggerTurn(leftPageNo - 2);
  };

  const handleNext = () => {
    if (!canNext) return;
    if (isCover) triggerTurn(2);
    else triggerTurn(Math.min(pages.length, leftPageNo + 2));
  };

  const pickSpreadSectionAt = (pg: Page, pgSecs: Section[], relX: number, relY: number): Section | null => {
    let best: Section | null = null;
    let bestArea = Infinity;
    for (const sec of pgSecs) {
      for (const bx of sec.boxes || []) {
        if (bx.page_id !== pg.id && bx.page_number !== pg.page_number) continue;
        if (relX >= bx.x && relX <= bx.x + bx.width && relY >= bx.y && relY <= bx.y + bx.height) {
          const area = bx.width * bx.height;
          if (area < bestArea) {
            bestArea = area;
            best = sec;
          }
        }
      }
    }
    return best;
  };

  const renderSpreadLeaf = (pg: Page | undefined, side: 'single' | 'left' | 'right') => {
    if (!pg) return null;
    const pgSecs = sections.filter((s) =>
      s.boxes?.some((b) => b.page_id === pg.id || b.page_number === pg.page_number),
    );
    const activeSec = hoveredSec ? pgSecs.find((s) => s.id === hoveredSec) || null : null;

    return (
      <div
        onMouseMove={(e) => {
          const rect = e.currentTarget.getBoundingClientRect();
          if (rect.width <= 0 || rect.height <= 0) return;
          const hit = pickSpreadSectionAt(
            pg,
            pgSecs,
            (e.clientX - rect.left) / rect.width,
            (e.clientY - rect.top) / rect.height,
          );
          const nextId = hit ? hit.id : null;
          if (nextId !== hoveredSec) setHoveredSec(nextId);
        }}
        onMouseLeave={() => setHoveredSec(null)}
        onClick={(e) => {
          const rect = e.currentTarget.getBoundingClientRect();
          if (rect.width <= 0 || rect.height <= 0) return;
          const hit = pickSpreadSectionAt(
            pg,
            pgSecs,
            (e.clientX - rect.left) / rect.width,
            (e.clientY - rect.top) / rect.height,
          );
          if (hit) onSelectSection(hit);
        }}
        title={activeSec ? activeSec.headline : undefined}
        className={`relative bg-white shadow-2xl overflow-hidden transition-transform duration-300 ${
          activeSec ? 'cursor-pointer' : 'cursor-default'
        } ${
          side === 'single' ? 'w-full max-w-[540px] rounded-md' : 'w-full md:w-1/2'
        } ${side === 'left' ? 'rounded-l-md' : side === 'right' ? 'rounded-r-md' : ''}`}
      >
        <img src={pg.image_url} alt={`Page ${pg.page_number}`} className="block w-full h-auto select-none pointer-events-none" />

        {/* Book Spine Inner Shadow */}
        {side === 'left' && (
          <div className="pointer-events-none absolute inset-y-0 right-0 w-8 bg-gradient-to-l from-black/20 to-transparent" />
        )}
        {side === 'right' && (
          <div className="pointer-events-none absolute inset-y-0 left-0 w-8 bg-gradient-to-r from-black/20 to-transparent" />
        )}

        {/* WCAG 2.1 AA Keyboard Landmarks for Spread Pages */}
        {pgSecs.map((sec) => {
          const firstBox = sec.boxes?.find((b) => b.page_id === pg.id || b.page_number === pg.page_number);
          if (!firstBox) return null;
          return (
            <button
              key={`kbd-${sec.id}`}
              type="button"
              aria-label={`${sec.category ? `${sec.category}: ` : ''}${sec.headline}`}
              onFocus={() => setHoveredSec(sec.id)}
              onBlur={() => setHoveredSec((prev) => (prev === sec.id ? null : prev))}
              onClick={(e) => {
                e.stopPropagation();
                onSelectSection(sec);
              }}
              style={{
                left: `${firstBox.x * 100}%`,
                top: `${firstBox.y * 100}%`,
                width: `${firstBox.width * 100}%`,
                height: `${firstBox.height * 100}%`,
              }}
              className="pointer-events-none focus-visible:pointer-events-auto absolute opacity-0 focus-visible:opacity-100 border-2 border-rose-600 bg-rose-600/10 z-20 focus:outline-none"
            />
          );
        })}

        {activeSec &&
          activeSec.boxes
            .filter((b) => b.page_id === pg.id || b.page_number === pg.page_number)
            .map((bx, i) => (
              <div
                key={`${activeSec.id}-${i}`}
                style={{
                  left: `${bx.x * 100}%`,
                  top: `${bx.y * 100}%`,
                  width: `${bx.width * 100}%`,
                  height: `${bx.height * 100}%`,
                }}
                className="pointer-events-none absolute border-2 border-rose-600 bg-rose-600/[0.08] z-10"
              />
            ))}

        <div className="pointer-events-none absolute bottom-2 right-3 rounded bg-black/60 px-2 py-0.5 text-[11px] font-medium text-white">
          Pg {pg.page_number}
        </div>
      </div>
    );
  };

  return (
    <div className="flex flex-col items-center w-full py-2">
      <div className="mb-4 flex items-center gap-3 rounded-full bg-slate-900 px-5 py-2 text-xs font-medium text-white shadow-lg">
        <BookOpen className="h-4 w-4 text-rose-400" />
        <span>Magazine Flipbook Mode</span>
        <div className="h-4 w-px bg-white/20" />
        <button
          disabled={!canPrev}
          onClick={handlePrev}
          className="flex items-center gap-1 rounded-full px-2 py-0.5 hover:bg-white/15 disabled:opacity-35 cursor-pointer"
        >
          <ChevronLeft className="h-4 w-4" /> Flip Back
        </button>
        <span className="text-amber-300 font-semibold">
          {isCover ? 'Front Cover' : `Spread ${leftPageNo}${rightPageNo ? `–${rightPageNo}` : ''}`}
        </span>
        <button
          disabled={!canNext}
          onClick={handleNext}
          className="flex items-center gap-1 rounded-full px-2 py-0.5 hover:bg-white/15 disabled:opacity-35 cursor-pointer"
        >
          Flip Next <ChevronRight className="h-4 w-4" />
        </button>
      </div>

      <div
        className={`flex flex-col md:flex-row justify-center items-stretch w-full max-w-5xl px-2 transition-all duration-200 ${
          flipping ? 'scale-[0.985] opacity-75' : 'scale-100 opacity-100'
        }`}
      >
        {isCover ? (
          renderSpreadLeaf(leftPage, 'single')
        ) : (
          <>
            {renderSpreadLeaf(leftPage, 'left')}
            {renderSpreadLeaf(rightPage, 'right')}
          </>
        )}
      </div>
    </div>
  );
};
