import React, { useEffect, useRef, useState } from 'react';
import {
  ChevronLeft,
  ChevronRight,
  ChevronsLeft,
  ChevronsRight,
  Download,
  Maximize,
  Maximize2,
  Minimize,
  Scissors,
  Share2,
  Sparkles,
  X,
  ZoomIn,
  ZoomOut,
} from 'lucide-react';
import type { Page, Section } from '../lib/api';
import { trackReaderEvent } from '../lib/telemetry';

interface ReplicaCanvasProps {
  page: Page;
  totalPages: number;
  sections: Section[];
  onSelectPage: (pageNo: number) => void;
  onSelectSection: (sec: Section) => void;
  primaryColor?: string;
  editionId?: string;
  editionSlug?: string;
  editionTitle?: string;
  editionDate?: string;
  whatsappShareEnabled?: boolean;
  activeTenantQ?: string;
  modalOpen?: boolean;
}

interface CropRect {
  x: number;
  y: number;
  width: number;
  height: number;
}

/**
 * Resolves a normalized (0..1) page coordinate to AT MOST ONE single story section.
 * If manual boxes ever overlap, prefers the smallest-area containing box so nested callouts
 * and adjacent stories never highlight simultaneously.
 */
function pickSingleSectionAtPoint(
  pageSections: Section[],
  page: Page,
  relX: number,
  relY: number,
): Section | null {
  let bestSec: Section | null = null;
  let bestArea = Infinity;

  for (const sec of pageSections) {
    for (const bx of sec.boxes || []) {
      if (bx.page_id !== page.id && bx.page_number !== page.page_number) continue;
      if (relX >= bx.x && relX <= bx.x + bx.width && relY >= bx.y && relY <= bx.y + bx.height) {
        const area = bx.width * bx.height;
        if (area < bestArea) {
          bestArea = area;
          bestSec = sec;
        }
      }
    }
  }
  return bestSec;
}

export const ReplicaCanvas: React.FC<ReplicaCanvasProps> = ({
  page,
  totalPages,
  sections,
  onSelectPage,
  onSelectSection,
  editionId,
  editionSlug,
  editionTitle,
  editionDate,
  whatsappShareEnabled,
  activeTenantQ,
  modalOpen,
}) => {
  const [zoom, setZoom] = useState<number>(1);
  const [hoveredSectionId, setHoveredSectionId] = useState<string | null>(null);
  const [isFullscreen, setIsFullscreen] = useState(false);

  // Freehand custom area crop-and-share state
  const [cropMode, setCropMode] = useState(false);
  const [cropDragStart, setCropDragStart] = useState<{ x: number; y: number } | null>(null);
  const [cropDraft, setCropDraft] = useState<CropRect | null>(null);
  const [cropPreview, setCropPreview] = useState<CropRect | null>(null);

  const stageRootRef = useRef<HTMLDivElement | null>(null);
  const scrollContainerRef = useRef<HTMLDivElement | null>(null);
  const pageWrapRef = useRef<HTMLDivElement | null>(null);
  const touchStartX = useRef<number | null>(null);

  // Grab-to-pan drag tracking when zoomed > 100%
  const panStateRef = useRef<{
    active: boolean;
    startX: number;
    startY: number;
    scrollLeft: number;
    scrollTop: number;
    moved: boolean;
  }>({ active: false, startX: 0, startY: 0, scrollLeft: 0, scrollTop: 0, moved: false });

  const pageSections = sections.filter((s) =>
    s.boxes?.some((b) => b.page_id === page.id || b.page_number === page.page_number),
  );

  // Keyboard ArrowLeft / ArrowRight page turning + Escape cancel crop
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement | null)?.tagName || '';
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      if (e.key === 'Escape') {
        if (cropPreview) {
          setCropPreview(null);
          return;
        }
        if (cropMode) {
          setCropMode(false);
          setCropDragStart(null);
          setCropDraft(null);
          return;
        }
      }
      if (modalOpen || cropPreview || cropMode) return;
      if (e.key === 'ArrowLeft' && page.page_number > 1) {
        e.preventDefault();
        onSelectPage(page.page_number - 1);
      } else if (e.key === 'ArrowRight' && page.page_number < totalPages) {
        e.preventDefault();
        onSelectPage(page.page_number + 1);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [page.page_number, totalPages, modalOpen, cropPreview, cropMode, onSelectPage]);

  useEffect(() => {
    const onFsChange = () => {
      setIsFullscreen(Boolean(document.fullscreenElement));
    };
    document.addEventListener('fullscreenchange', onFsChange);
    return () => document.removeEventListener('fullscreenchange', onFsChange);
  }, []);

  const toggleFullscreen = async () => {
    try {
      if (document.fullscreenElement) {
        await document.exitFullscreen();
      } else if (stageRootRef.current?.requestFullscreen) {
        await stageRootRef.current.requestFullscreen();
      } else {
        setIsFullscreen((prev) => !prev);
      }
    } catch {
      setIsFullscreen((prev) => !prev);
    }
  };

  const getRelPoint = (clientX: number, clientY: number): { x: number; y: number } | null => {
    const el = pageWrapRef.current;
    if (!el) return null;
    const rect = el.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return null;
    return {
      x: Math.max(0, Math.min(1, (clientX - rect.left) / rect.width)),
      y: Math.max(0, Math.min(1, (clientY - rect.top) / rect.height)),
    };
  };

  const handleMouseDown = (e: React.MouseEvent<HTMLDivElement>) => {
    if (cropMode) {
      const pt = getRelPoint(e.clientX, e.clientY);
      if (!pt) return;
      setCropDragStart(pt);
      setCropDraft({ x: pt.x, y: pt.y, width: 0, height: 0 });
      return;
    }
    if (zoom > 1.02 && scrollContainerRef.current) {
      panStateRef.current = {
        active: true,
        startX: e.clientX,
        startY: e.clientY,
        scrollLeft: scrollContainerRef.current.scrollLeft,
        scrollTop: scrollContainerRef.current.scrollTop,
        moved: false,
      };
    }
  };

  const handleMouseMove = (e: React.MouseEvent<HTMLDivElement>) => {
    if (cropMode && cropDragStart) {
      const pt = getRelPoint(e.clientX, e.clientY);
      if (!pt) return;
      const x = Math.min(cropDragStart.x, pt.x);
      const y = Math.min(cropDragStart.y, pt.y);
      const width = Math.abs(pt.x - cropDragStart.x);
      const height = Math.abs(pt.y - cropDragStart.y);
      setCropDraft({ x, y, width, height });
      return;
    }

    if (panStateRef.current.active && scrollContainerRef.current) {
      const dx = e.clientX - panStateRef.current.startX;
      const dy = e.clientY - panStateRef.current.startY;
      if (Math.hypot(dx, dy) > 5) {
        panStateRef.current.moved = true;
      }
      scrollContainerRef.current.scrollLeft = panStateRef.current.scrollLeft - dx;
      scrollContainerRef.current.scrollTop = panStateRef.current.scrollTop - dy;
      return;
    }

    const pt = getRelPoint(e.clientX, e.clientY);
    if (!pt) return;
    const hit = pickSingleSectionAtPoint(pageSections, page, pt.x, pt.y);
    const nextId = hit ? hit.id : null;
    if (nextId !== hoveredSectionId) {
      setHoveredSectionId(nextId);
    }
  };

  const handleMouseUp = () => {
    if (cropMode && cropDragStart) {
      const finalDraft = cropDraft;
      setCropDragStart(null);
      setCropDraft(null);
      if (finalDraft && finalDraft.width >= 0.025 && finalDraft.height >= 0.025) {
        setCropMode(false);
        setCropPreview(finalDraft);
      }
      return;
    }
    if (panStateRef.current.active) {
      panStateRef.current.active = false;
    }
  };

  const handleCanvasClick = (e: React.MouseEvent<HTMLDivElement>) => {
    if (cropMode) return;
    if (panStateRef.current.moved) {
      panStateRef.current.moved = false;
      return;
    }
    const pt = getRelPoint(e.clientX, e.clientY);
    if (!pt) return;
    const hit = pickSingleSectionAtPoint(pageSections, page, pt.x, pt.y);
    if (hit) {
      onSelectSection(hit);
    }
  };

  const handleSaveCurrentPage = () => {
    const a = document.createElement('a');
    a.href = page.image_url;
    a.download = `${editionSlug || 'epaper'}-page-${page.page_number}.webp`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    if (editionId) {
      trackReaderEvent({
        event_type: 'clip_download',
        edition_id: editionId,
        page_number: page.page_number,
        meta_label: `Full Page ${page.page_number} Image`,
      });
    }
  };

  const buildCropClipUrl = (rect: CropRect, download = false) => {
    const params = new URLSearchParams({
      edition: editionId || '',
      page: String(page.page_number),
      x: rect.x.toFixed(4),
      y: rect.y.toFixed(4),
      w: rect.width.toFixed(4),
      h: rect.height.toFixed(4),
    });
    if (activeTenantQ) params.set('tenant', activeTenantQ);
    if (download) params.set('download', '1');
    return `/api/v1/public/share/crop?${params.toString()}`;
  };

  const handleShareCropWhatsApp = (rect: CropRect) => {
    const pageUrl = `${window.location.origin}/e/${editionSlug || editionId}?page=${page.page_number}${
      activeTenantQ ? `&tenant=${encodeURIComponent(activeTenantQ)}` : ''
    }`;
    const text = encodeURIComponent(
      `*${editionTitle || 'ePaper Clipping'}* (${editionDate || ''} • Page ${page.page_number})\nRead full page: ${pageUrl}`,
    );
    window.open(`https://wa.me/?text=${text}`, '_blank', 'noopener,noreferrer');
    if (editionId) {
      trackReaderEvent({
        event_type: 'whatsapp_share',
        edition_id: editionId,
        page_number: page.page_number,
        meta_label: `Custom Crop Page ${page.page_number}`,
      });
    }
    void rect;
  };

  const hoveredSection =
    !cropMode && hoveredSectionId
      ? pageSections.find((s) => s.id === hoveredSectionId) || null
      : null;
  const activeBoxes = hoveredSection
    ? hoveredSection.boxes.filter((b) => b.page_id === page.id || b.page_number === page.page_number)
    : [];

  const handleTouchStart = (e: React.TouchEvent) => {
    if (zoom > 1.05 || cropMode) return;
    touchStartX.current = e.touches[0].clientX;
  };

  const handleTouchEnd = (e: React.TouchEvent) => {
    if (touchStartX.current === null || zoom > 1.05 || cropMode) return;
    const dx = e.changedTouches[0].clientX - touchStartX.current;
    if (dx < -65 && page.page_number < totalPages) {
      onSelectPage(page.page_number + 1);
    } else if (dx > 65 && page.page_number > 1) {
      onSelectPage(page.page_number - 1);
    }
    touchStartX.current = null;
  };

  // Compute compact window of up to 5 page pills around active page
  const pageNumbers = (() => {
    const maxPills = 5;
    if (totalPages <= maxPills) return Array.from({ length: totalPages }, (_, i) => i + 1);
    let start = Math.max(1, page.page_number - 2);
    const end = Math.min(totalPages, start + maxPills - 1);
    if (end - start < maxPills - 1) start = Math.max(1, end - maxPills + 1);
    return Array.from({ length: end - start + 1 }, (_, i) => start + i);
  })();

  return (
    <div
      ref={stageRootRef}
      className={`flex flex-col items-center w-full ${
        isFullscreen ? 'bg-slate-950 p-3 overflow-auto' : ''
      }`}
    >
      {/* Floating Reader Toolbar */}
      <div className="sticky top-2 z-20 mb-3 flex flex-wrap items-center justify-center gap-1.5 rounded-2xl sm:rounded-full bg-slate-900/95 px-3 py-2 text-xs font-medium text-white shadow-lg backdrop-blur">
        <button
          disabled={page.page_number <= 1}
          onClick={() => onSelectPage(1)}
          className="rounded-full p-1 hover:bg-white/15 disabled:opacity-35 cursor-pointer"
          title="First Page"
          aria-label="First Page"
        >
          <ChevronsLeft className="h-4 w-4" />
        </button>
        <button
          disabled={page.page_number <= 1}
          onClick={() => onSelectPage(page.page_number - 1)}
          className="flex items-center gap-0.5 rounded-full px-2 py-1 hover:bg-white/15 disabled:opacity-35 cursor-pointer"
          title="Previous Page (Left Arrow)"
        >
          <ChevronLeft className="h-4 w-4" /> Prev
        </button>

        <div className="hidden md:flex items-center gap-1 px-1">
          {pageNumbers.map((pNo) => (
            <button
              key={pNo}
              onClick={() => onSelectPage(pNo)}
              className={`min-w-[26px] rounded-full px-2 py-0.5 font-bold transition cursor-pointer ${
                pNo === page.page_number
                  ? 'bg-amber-400 text-slate-950'
                  : 'text-slate-300 hover:bg-white/15 hover:text-white'
              }`}
              title={`Go to Page ${pNo}`}
            >
              {pNo}
            </button>
          ))}
        </div>
        <span className="md:hidden px-2 font-semibold tracking-wide text-amber-300">
          Page {page.page_number} / {totalPages}
        </span>

        <button
          disabled={page.page_number >= totalPages}
          onClick={() => onSelectPage(page.page_number + 1)}
          className="flex items-center gap-0.5 rounded-full px-2 py-1 hover:bg-white/15 disabled:opacity-35 cursor-pointer"
          title="Next Page (Right Arrow)"
        >
          Next <ChevronRight className="h-4 w-4" />
        </button>
        <button
          disabled={page.page_number >= totalPages}
          onClick={() => onSelectPage(totalPages)}
          className="rounded-full p-1 hover:bg-white/15 disabled:opacity-35 cursor-pointer"
          title="Last Page"
          aria-label="Last Page"
        >
          <ChevronsRight className="h-4 w-4" />
        </button>

        <div className="mx-1 h-4 w-px bg-white/20" />

        <button
          onClick={() => setZoom((z) => Math.max(0.8, +(z - 0.25).toFixed(2)))}
          className="rounded-full p-1 hover:bg-white/15 cursor-pointer"
          title="Zoom Out"
        >
          <ZoomOut className="h-4 w-4" />
        </button>
        <span className="min-w-[40px] text-center">{Math.round(zoom * 100)}%</span>
        <button
          onClick={() => setZoom((z) => Math.min(2.25, +(z + 0.25).toFixed(2)))}
          className="rounded-full p-1 hover:bg-white/15 cursor-pointer"
          title="Zoom In"
        >
          <ZoomIn className="h-4 w-4" />
        </button>
        {zoom !== 1 && (
          <button
            onClick={() => setZoom(1)}
            className="flex items-center gap-1 rounded-full bg-white/15 px-2 py-0.5 hover:bg-white/25 cursor-pointer"
            title="Reset Zoom"
          >
            <Maximize2 className="h-3 w-3" /> Fit
          </button>
        )}

        <div className="mx-1 h-4 w-px bg-white/20" />

        {whatsappShareEnabled && editionId && (
          <button
            type="button"
            onClick={() => {
              setCropMode((m) => !m);
              setCropDragStart(null);
              setCropDraft(null);
              setHoveredSectionId(null);
            }}
            className={`flex items-center gap-1 rounded-full px-2.5 py-1 font-semibold transition cursor-pointer ${
              cropMode ? 'bg-red-600 text-white ring-2 ring-amber-300' : 'hover:bg-white/15 text-slate-200'
            }`}
            title="Drag any custom box on the page to clip & share"
          >
            <Scissors className="h-3.5 w-3.5" />
            <span>{cropMode ? 'Drag to Crop (Esc)' : 'Crop & Share'}</span>
          </button>
        )}

        <button
          type="button"
          onClick={handleSaveCurrentPage}
          className="flex items-center gap-1 rounded-full px-2 py-1 hover:bg-white/15 text-slate-200 cursor-pointer"
          title="Save Current Page Image"
        >
          <Download className="h-3.5 w-3.5" />
          <span className="hidden sm:inline">Save Page</span>
        </button>

        <button
          type="button"
          onClick={toggleFullscreen}
          className="rounded-full p-1 hover:bg-white/15 text-slate-200 cursor-pointer"
          title={isFullscreen ? 'Exit Fullscreen' : 'Fullscreen Reader'}
          aria-label="Toggle Fullscreen"
        >
          {isFullscreen ? <Minimize className="h-4 w-4" /> : <Maximize className="h-4 w-4" />}
        </button>

        <div className="hidden xl:flex items-center gap-1.5 ml-1 pl-2 border-l border-white/20 text-slate-300">
          <Sparkles className="h-3.5 w-3.5 text-amber-400" />
          <span>{pageSections.length} sections</span>
        </div>
      </div>

      {/* Interactive Broadsheet Canvas */}
      <div
        ref={scrollContainerRef}
        className={`w-full overflow-auto flex justify-center pb-6 ${isFullscreen ? 'max-h-[90vh]' : ''}`}
        onTouchStart={handleTouchStart}
        onTouchEnd={handleTouchEnd}
      >
        <div
          ref={pageWrapRef}
          onMouseDown={handleMouseDown}
          onMouseMove={handleMouseMove}
          onMouseUp={handleMouseUp}
          onMouseLeave={() => {
            setHoveredSectionId(null);
            panStateRef.current.active = false;
          }}
          onClick={handleCanvasClick}
          style={{ width: `${Math.round(zoom * 880)}px`, maxWidth: zoom === 1 ? '100%' : 'none' }}
          className={`relative bg-white shadow-2xl ring-1 ring-slate-300 transition-all duration-150 select-none ${
            cropMode
              ? 'cursor-crosshair'
              : zoom > 1.02
                ? 'cursor-grab active:cursor-grabbing'
                : hoveredSection
                  ? 'cursor-pointer'
                  : 'cursor-default'
          }`}
        >
          <img
            src={page.image_url}
            alt={`Newspaper Page ${page.page_number}`}
            draggable={false}
            className="block w-full h-auto pointer-events-none"
          />

          {/* WCAG 2.1 AA Keyboard & Screen-Reader Story Landmarks (invisible until Tab-focused) */}
          {!cropMode &&
            pageSections.map((sec) => {
              const firstBox = sec.boxes?.find(
                (b) => b.page_id === page.id || b.page_number === page.page_number,
              );
              if (!firstBox) return null;
              return (
                <button
                  key={`kbd-${sec.id}`}
                  type="button"
                  aria-label={`${sec.category ? `${sec.category}: ` : ''}${sec.headline}`}
                  onFocus={() => setHoveredSectionId(sec.id)}
                  onBlur={() => setHoveredSectionId((prev) => (prev === sec.id ? null : prev))}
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
                  className="pointer-events-none focus-visible:pointer-events-auto absolute opacity-0 focus-visible:opacity-100 border-2 border-red-600 bg-red-600/10 rounded-[2px] z-20 focus:outline-none"
                />
              );
            })}

          {/* Freehand Crop Drag Overlay */}
          {cropDraft && cropDraft.width > 0 && cropDraft.height > 0 && (
            <div
              style={{
                left: `${cropDraft.x * 100}%`,
                top: `${cropDraft.y * 100}%`,
                width: `${cropDraft.width * 100}%`,
                height: `${cropDraft.height * 100}%`,
              }}
              className="pointer-events-none absolute border-2 border-dashed border-amber-400 bg-red-600/15 z-30"
            />
          )}

          {/* Exclusive Single-Story Hover Highlight (matches source newspaper behavior) */}
          {hoveredSection &&
            activeBoxes.map((bx, idx) => (
              <div
                key={`${hoveredSection.id}-${idx}`}
                style={{
                  left: `${bx.x * 100}%`,
                  top: `${bx.y * 100}%`,
                  width: `${bx.width * 100}%`,
                  height: `${bx.height * 100}%`,
                }}
                className="pointer-events-none absolute border-2 border-red-600 bg-red-600/[0.08] rounded-[2px] z-10 transition-all duration-75"
              >
                {idx === 0 && (
                  <div
                    className={`pointer-events-none absolute z-30 max-w-xs truncate rounded bg-slate-900/95 px-2.5 py-1 text-xs font-medium text-white shadow-lg ${
                      bx.y < 0.055 ? 'top-1.5 left-1.5' : '-top-7 left-0'
                    }`}
                  >
                    <span className="mr-1.5 text-amber-400 font-semibold">
                      [{hoveredSection.category}]
                    </span>
                    {hoveredSection.headline}
                  </div>
                )}
              </div>
            ))}
        </div>
      </div>

      {/* Freehand Custom Area Clip Preview & Share Modal */}
      {cropPreview && (
        <div
          role="dialog"
          aria-modal="true"
          aria-label="Custom Newspaper Clipping Preview"
          onClick={() => setCropPreview(null)}
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4 backdrop-blur-xs"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-xl rounded-2xl bg-white shadow-2xl overflow-hidden border border-slate-200"
          >
            <div className="flex items-center justify-between bg-slate-950 px-5 py-3 text-white">
              <span className="font-bold text-sm flex items-center gap-2">
                <Scissors className="h-4 w-4 text-amber-400" />
                Branded Custom Clipping (Page {page.page_number})
              </span>
              <button
                type="button"
                onClick={() => setCropPreview(null)}
                className="rounded p-1 text-slate-400 hover:text-white cursor-pointer"
              >
                <X className="h-5 w-5" />
              </button>
            </div>
            <div className="p-4 bg-stone-100 flex justify-center max-h-[65vh] overflow-auto">
              <img
                src={buildCropClipUrl(cropPreview, false)}
                alt="Custom Newspaper Clipping"
                className="max-w-full h-auto rounded-lg shadow border border-slate-200"
              />
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2 bg-white px-5 py-3.5 border-t border-slate-200 text-xs font-bold">
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => handleShareCropWhatsApp(cropPreview)}
                  className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-600 px-3.5 py-2 text-white hover:bg-emerald-500 cursor-pointer"
                >
                  <Share2 className="h-4 w-4" /> Share on WhatsApp
                </button>
                <a
                  href={buildCropClipUrl(cropPreview, true)}
                  download={`clip-page-${page.page_number}.png`}
                  className="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3.5 py-2 text-slate-800 hover:bg-slate-50"
                >
                  <Download className="h-4 w-4" /> Download QR Clip
                </a>
              </div>
              <button
                type="button"
                onClick={() => setCropPreview(null)}
                className="rounded-lg px-3 py-2 text-slate-500 hover:bg-slate-100 cursor-pointer"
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
