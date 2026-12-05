export interface ExtractedGlyph {
  text: string;
  x: number;
  y: number;
  width: number;
  height: number;
  font_size: number;
}

export interface NormalizedRect {
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface ExtractedPageLayout {
  photos: NormalizedRect[];
  boxes: NormalizedRect[];
  h_rules: NormalizedRect[];
  v_rules: NormalizedRect[];
}

export interface ProcessedPDFPage {
  pageNumber: number;
  imageBlob: Blob;
  imageExt: string;
  thumbBlob: Blob;
  glyphs: ExtractedGlyph[];
  layout: ExtractedPageLayout;
}

/**
 * Extracts an ISO YYYY-MM-DD date and clean title when a publisher selects a dated PDF file
 * such as "24-10-2024_KOLARA_PATHRIKE.pdf" or "2024-10-24 Morning.pdf".
 */
export function parseDateAndTitleFromFilename(filename: string): { date?: string; title?: string } {
  const base = filename.replace(/\.pdf$/i, '').trim();
  let date: string | undefined;
  let stripped = base;

  const ymd = base.match(/(?:^|[^\d])(20\d{2})[-/._](\d{1,2})[-/._](\d{1,2})(?:[^\d]|$)/);
  const dmy = base.match(/(?:^|[^\d])(\d{1,2})[-/._\s](\d{1,2})[-/._\s](20\d{2})(?:[^\d]|$)/);

  if (ymd) {
    const [, y, m, d] = ymd;
    const mm = Number(m);
    const dd = Number(d);
    if (mm >= 1 && mm <= 12 && dd >= 1 && dd <= 31) {
      date = `${y}-${String(mm).padStart(2, '0')}-${String(dd).padStart(2, '0')}`;
      stripped = base.replace(ymd[0], ' ');
    }
  } else if (dmy) {
    const [, d, m, y] = dmy;
    const dd = Number(d);
    const mm = Number(m);
    if (mm >= 1 && mm <= 12 && dd >= 1 && dd <= 31) {
      date = `${y}-${String(mm).padStart(2, '0')}-${String(dd).padStart(2, '0')}`;
      stripped = base.replace(dmy[0], ' ');
    }
  }

  const words = stripped
    .replace(/[_.-]+/g, ' ')
    .trim()
    .split(/\s+/)
    .filter(Boolean);
  let title: string | undefined;
  if (words.length > 0) {
    const joined = words.join(' ');
    const isAllCaps = joined === joined.toUpperCase() && /[A-Z]/.test(joined);
    title = isAllCaps
      ? words.map((w) => (w.length <= 3 ? w : w[0].toUpperCase() + w.slice(1).toLowerCase())).join(' ')
      : joined;
  }
  return { date, title };
}

function mulMat(m1: number[], m2: number[]): number[] {
  return [
    m1[0] * m2[0] + m1[2] * m2[1],
    m1[1] * m2[0] + m1[3] * m2[1],
    m1[0] * m2[2] + m1[2] * m2[3],
    m1[1] * m2[2] + m1[3] * m2[3],
    m1[0] * m2[4] + m1[2] * m2[5] + m1[4],
    m1[1] * m2[4] + m1[3] * m2[5] + m1[5],
  ];
}

function applyMat(m: number[], x: number, y: number): [number, number] {
  return [m[0] * x + m[2] * y + m[4], m[1] * x + m[3] * y + m[5]];
}

function extractOperatorLayoutHints(
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  opList: { fnArray: number[]; argsArray: any[] },
  vp: { width: number; height: number; transform: number[] },
  OPS: Record<string, number>,
): { layout: ExtractedPageLayout; rawImageTiles: NormalizedRect[] } {
  let ctm = [1, 0, 0, 1, 0, 0];
  const stack: number[][] = [];
  let pendingSubpaths: NormalizedRect[] = [];
  const photos: NormalizedRect[] = [];
  const rawImageTiles: NormalizedRect[] = [];
  const boxes: NormalizedRect[] = [];
  const h_rules: NormalizedRect[] = [];
  const v_rules: NormalizedRect[] = [];

  for (let i = 0; i < opList.fnArray.length; i++) {
    const fn = opList.fnArray[i];
    const args = opList.argsArray[i];
    if (fn === OPS.save) {
      stack.push([...ctm]);
    } else if (fn === OPS.restore) {
      const prev = stack.pop();
      if (prev) ctm = prev;
    } else if (fn === OPS.transform) {
      ctm = mulMat(ctm, args as number[]);
    } else if (
      fn === OPS.paintImageXObject ||
      fn === OPS.paintJpegXObject ||
      fn === OPS.paintInlineImageXObject ||
      fn === OPS.paintImageXObjectRepeat
    ) {
      const corners = [
        [0, 0],
        [1, 0],
        [0, 1],
        [1, 1],
      ].map(([x, y]) => {
        const [px, py] = applyMat(ctm, x, y);
        const [vx, vy] = applyMat(vp.transform, px, py);
        return [vx / vp.width, vy / vp.height];
      });
      const xs = corners.map((c) => c[0]);
      const ys = corners.map((c) => c[1]);
      const x = Math.max(0, Math.min(...xs));
      const y = Math.max(0, Math.min(...ys));
      const width = Math.min(1 - x, Math.max(...xs) - x);
      const height = Math.min(1 - y, Math.max(...ys) - y);
      if (width > 0.0008 && height > 0.0005) {
        rawImageTiles.push({ x, y, width, height });
      }
      if (width > 0.015 && height > 0.0005) {
        photos.push({
          x: +x.toFixed(4),
          y: +y.toFixed(4),
          width: +width.toFixed(4),
          height: +height.toFixed(4),
        });
      }
    } else if (fn === OPS.constructPath) {
      const subOps = args[0] as number[];
      const coords = args[1] as number[];
      let ci = 0;
      let curPts: [number, number][] = [];
      pendingSubpaths = [];

      const flushSub = () => {
        if (curPts.length >= 2) {
          const vpts = curPts.map(([x, y]) => {
            const [px, py] = applyMat(ctm, x, y);
            const [vx, vy] = applyMat(vp.transform, px, py);
            return [vx / vp.width, vy / vp.height];
          });
          const xs = vpts.map((c) => c[0]);
          const ys = vpts.map((c) => c[1]);
          const x = Math.max(0, Math.min(...xs));
          const y = Math.max(0, Math.min(...ys));
          pendingSubpaths.push({
            x: +x.toFixed(4),
            y: +y.toFixed(4),
            width: +Math.min(1 - x, Math.max(...xs) - x).toFixed(4),
            height: +Math.min(1 - y, Math.max(...ys) - y).toFixed(4),
          });
        }
        curPts = [];
      };

      for (const sop of subOps) {
        if (sop === OPS.moveTo) {
          flushSub();
          curPts.push([coords[ci++], coords[ci++]]);
        } else if (sop === OPS.lineTo) {
          curPts.push([coords[ci++], coords[ci++]]);
        } else if (sop === OPS.curveTo) {
          curPts.push(
            [coords[ci++], coords[ci++]],
            [coords[ci++], coords[ci++]],
            [coords[ci++], coords[ci++]],
          );
        } else if (sop === OPS.curveTo2 || sop === OPS.curveTo3) {
          curPts.push([coords[ci++], coords[ci++]], [coords[ci++], coords[ci++]]);
        } else if (sop === OPS.rectangle) {
          flushSub();
          const rx = coords[ci++];
          const ry = coords[ci++];
          const rw = coords[ci++];
          const rh = coords[ci++];
          curPts.push([rx, ry], [rx + rw, ry], [rx + rw, ry + rh], [rx, ry + rh]);
          flushSub();
        } else if (sop === OPS.closePath) {
          flushSub();
        }
      }
      flushSub();
    } else if (
      fn === OPS.stroke ||
      fn === OPS.closeStroke ||
      fn === OPS.fill ||
      fn === OPS.eoFill ||
      fn === OPS.fillStroke ||
      fn === OPS.closeFillStroke
    ) {
      for (const b of pendingSubpaths) {
        if (b.width > 0.08 && b.height < 0.0055) {
          h_rules.push({ x: b.x, y: b.y, width: b.width, height: Math.max(0.001, b.height) });
        } else if (b.height > 0.05 && b.width < 0.0055) {
          v_rules.push({ x: b.x, y: b.y, width: Math.max(0.001, b.width), height: b.height });
        } else if (b.width >= 0.1 && b.height >= 0.03 && b.width < 0.96 && b.height < 0.92) {
          boxes.push(b);
        }
      }
      pendingSubpaths = [];
    } else if (fn === OPS.endPath) {
      pendingSubpaths = [];
    }
  }

  return { layout: { photos, boxes, h_rules, v_rules }, rawImageTiles };
}

/**
 * Merges abutting/overlapping PDF raster image strips (CorelDRAW/PageMaker tiled photo exports)
 * into contiguous photo bounding rectangles so seam healing operates cleanly across strip joins.
 */
function coalesceImageRegions(tiles: NormalizedRect[]): NormalizedRect[] {
  if (tiles.length === 0) return [];
  const boxes = tiles.map((t) => ({ ...t }));
  const tol = 0.003;
  let mergedAny = true;
  while (mergedAny) {
    mergedAny = false;
    for (let i = 0; i < boxes.length; i++) {
      for (let j = i + 1; j < boxes.length; j++) {
        const a = boxes[i];
        const b = boxes[j];
        const overlapX = a.x <= b.x + b.width + tol && b.x <= a.x + a.width + tol;
        const overlapY = a.y <= b.y + b.height + tol && b.y <= a.y + a.height + tol;
        if (overlapX && overlapY) {
          const x0 = Math.min(a.x, b.x);
          const y0 = Math.min(a.y, b.y);
          const x1 = Math.max(a.x + a.width, b.x + b.width);
          const y1 = Math.max(a.y + a.height, b.y + b.height);
          boxes[i] = { x: x0, y: y0, width: x1 - x0, height: y1 - y0 };
          boxes.splice(j, 1);
          mergedAny = true;
          break;
        }
      }
      if (mergedAny) break;
    }
  }
  return boxes.filter((r) => r.width >= 0.02 && r.height >= 0.02);
}

/**
 * Eliminates Canvas 2D anti-aliased conflation seams (faint vertical/horizontal hairline stripes)
 * caused when CorelDRAW/PageMaker PDFs render contiguous photo tiles onto an offscreen transparent canvas.
 */
function healImageTileSeams(
  ctx: CanvasRenderingContext2D,
  canvasWidth: number,
  canvasHeight: number,
  imageRegions: NormalizedRect[],
): void {
  if (imageRegions.length === 0) return;
  const imgData = ctx.getImageData(0, 0, canvasWidth, canvasHeight);
  const data = imgData.data;

  for (const reg of imageRegions) {
    const rawX0 = Math.floor(reg.x * canvasWidth);
    const rawY0 = Math.floor(reg.y * canvasHeight);
    const rawX1 = Math.ceil((reg.x + reg.width) * canvasWidth);
    const rawY1 = Math.ceil((reg.y + reg.height) * canvasHeight);
    if (rawX1 - rawX0 < 12 || rawY1 - rawY0 < 12) continue;

    // Inset 2px from outer border so outer frame edges remain sharp
    const x0 = Math.max(1, rawX0 + 2);
    const y0 = Math.max(1, rawY0 + 2);
    const x1 = Math.min(canvasWidth - 1, rawX1 - 2);
    const y1 = Math.min(canvasHeight - 1, rawY1 - 2);

    for (let y = y0; y < y1; y++) {
      const rowOffset = y * canvasWidth;
      for (let x = x0; x < x1; x++) {
        const idx = (rowOffset + x) * 4;
        const a = data[idx + 3];
        if (a === 255) continue;
        if (a >= 36) {
          // Semi-transparent seam pixel between opaque tiles has clean blended RGB with zero white bleed
          data[idx + 3] = 255;
        } else {
          // Sub-pixel transparent hairline gap: sample adjacent opaque photo pixel
          const leftIdx = idx - 4;
          const upIdx = idx - canvasWidth * 4;
          if (x > x0 && data[leftIdx + 3] >= 128) {
            data[idx] = data[leftIdx];
            data[idx + 1] = data[leftIdx + 1];
            data[idx + 2] = data[leftIdx + 2];
            data[idx + 3] = 255;
          } else if (y > y0 && data[upIdx + 3] >= 128) {
            data[idx] = data[upIdx];
            data[idx + 1] = data[upIdx + 1];
            data[idx + 2] = data[upIdx + 2];
            data[idx + 3] = 255;
          }
        }
      }
    }
  }

  ctx.putImageData(imgData, 0, 0);
}

async function canvasToCompactBlob(
  canvas: HTMLCanvasElement,
  quality: number,
): Promise<{ blob: Blob; ext: string }> {
  const webp = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/webp', quality));
  if (webp && webp.type === 'image/webp') {
    return { blob: webp, ext: '.webp' };
  }
  const jpg = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/jpeg', quality));
  return { blob: jpg || new Blob(), ext: '.jpg' };
}

function mupdfPixmapToImageData(pix: {
  getWidth: () => number;
  getHeight: () => number;
  getStride: () => number;
  getNumberOfComponents: () => number;
  getPixels: () => Uint8ClampedArray;
}): ImageData {
  const pw = pix.getWidth();
  const ph = pix.getHeight();
  const stride = pix.getStride();
  const nComp = pix.getNumberOfComponents();
  const src = pix.getPixels();
  const rgba = new Uint8ClampedArray(pw * ph * 4);

  if (nComp === 3) {
    for (let y = 0; y < ph; y++) {
      let s = y * stride;
      let d = y * pw * 4;
      for (let x = 0; x < pw; x++) {
        rgba[d] = src[s];
        rgba[d + 1] = src[s + 1];
        rgba[d + 2] = src[s + 2];
        rgba[d + 3] = 255;
        s += 3;
        d += 4;
      }
    }
  } else if (nComp === 4) {
    // Composite premultiplied RGBA over opaque white paper (#FFFFFF)
    for (let y = 0; y < ph; y++) {
      let s = y * stride;
      let d = y * pw * 4;
      for (let x = 0; x < pw; x++) {
        const inv = 255 - src[s + 3];
        rgba[d] = Math.min(255, src[s] + inv);
        rgba[d + 1] = Math.min(255, src[s + 1] + inv);
        rgba[d + 2] = Math.min(255, src[s + 2] + inv);
        rgba[d + 3] = 255;
        s += 4;
        d += 4;
      }
    }
  }

  return new ImageData(rgba, pw, ph);
}

/**
 * Lazy-loads MuPDF WASM (for crisp, seam-free rasterization on CorelDRAW/PageMaker tiled PDFs)
 * alongside PDF.js (for normalized top-left glyph bounding boxes & vector rules/photo layout hints)
 * inside Admin Studio only — 0% server CPU/RAM and zero bytes loaded by public readers.
 */
export async function processPDFInBrowser(
  file: File,
  onProgress?: (currentPage: number, totalPages: number) => void,
): Promise<ProcessedPDFPage[]> {
  const buffer = await file.arrayBuffer();
  const pdfBytes = new Uint8Array(buffer);

  // Lazy-load MuPDF WASM first for seam-free broadsheet page rendering; falls back to Canvas 2D if unavailable
  let mupdfMod: typeof import('mupdf') | null = null;
  let mupdfDoc: ReturnType<typeof import('mupdf')['Document']['openDocument']> | null = null;
  try {
    mupdfMod = await import('mupdf');
    mupdfDoc = mupdfMod.Document.openDocument(pdfBytes, 'application/pdf');
  } catch {
    mupdfDoc = null;
  }

  const pdfjs = await import('pdfjs-dist');
  const workerUrl = (await import('pdfjs-dist/build/pdf.worker.min.mjs?url')).default;
  pdfjs.GlobalWorkerOptions.workerSrc = workerUrl;

  const loadingTask = pdfjs.getDocument({ data: pdfBytes.slice() });
  const doc = await loadingTask.promise;

  const totalPages = doc.numPages;
  const results: ProcessedPDFPage[] = [];

  for (let pNo = 1; pNo <= totalPages; pNo++) {
    onProgress?.(pNo, totalPages);
    const page = await doc.getPage(pNo);

    const baseVp = page.getViewport({ scale: 1.0 });
    const targetWidth = 1560;
    const renderScale = Math.min(2.4, Math.max(1.2, targetWidth / Math.max(1, baseVp.width)));
    const vp = page.getViewport({ scale: renderScale });

    // Extract PDF vector rectangles, horizontal/vertical divider rules, and embedded photo XObjects
    const opList = await page.getOperatorList();
    const { layout, rawImageTiles } = extractOperatorLayoutHints(
      opList,
      baseVp,
      pdfjs.OPS as unknown as Record<string, number>,
    );

    const canvas = document.createElement('canvas');
    let renderedWithMuPDF = false;

    if (mupdfDoc && mupdfMod) {
      let mPage: ReturnType<typeof mupdfDoc.loadPage> | null = null;
      let pix: ReturnType<ReturnType<typeof mupdfDoc.loadPage>['toPixmap']> | null = null;
      try {
        mPage = mupdfDoc.loadPage(pNo - 1);
        const bounds = mPage.getBounds();
        const mScale = Math.min(2.4, Math.max(1.2, targetWidth / Math.max(1, bounds[2] - bounds[0])));
        // alpha=false renders onto an opaque #FFFFFF paper backdrop (alpha=true starts as transparent black 0,0,0,0)
        pix = mPage.toPixmap(
          mupdfMod.Matrix.scale(mScale, mScale),
          mupdfMod.ColorSpace.DeviceRGB,
          false,
          true,
        );
        const pw = pix.getWidth();
        const ph = pix.getHeight();
        canvas.width = pw;
        canvas.height = ph;
        const mCtx = canvas.getContext('2d', { alpha: false });
        if (mCtx) {
          mCtx.putImageData(mupdfPixmapToImageData(pix), 0, 0);
          renderedWithMuPDF = true;
        }
      } catch {
        renderedWithMuPDF = false;
      } finally {
        pix?.destroy?.();
        mPage?.destroy?.();
      }
    }

    if (!renderedWithMuPDF) {
      const coalescedPhotos = coalesceImageRegions(rawImageTiles);
      canvas.width = Math.round(vp.width);
      canvas.height = Math.round(vp.height);
      const ctx = canvas.getContext('2d', { alpha: true, willReadFrequently: true });
      if (!ctx) throw new Error('Canvas 2D context unavailable');

      await page.render({ canvasContext: ctx, viewport: vp, background: 'rgba(0,0,0,0)' }).promise;
      healImageTileSeams(ctx, canvas.width, canvas.height, coalescedPhotos);
      ctx.globalCompositeOperation = 'destination-over';
      ctx.fillStyle = '#ffffff';
      ctx.fillRect(0, 0, canvas.width, canvas.height);
      ctx.globalCompositeOperation = 'source-over';
    }

    const { blob: imageBlob, ext: imageExt } = await canvasToCompactBlob(canvas, 0.86);

    // Render lightweight 340px wide thumbnail on opaque white backdrop
    const thumbW = 340;
    const thumbH = Math.round((canvas.height * thumbW) / canvas.width);
    const thumbCanvas = document.createElement('canvas');
    thumbCanvas.width = thumbW;
    thumbCanvas.height = thumbH;
    const tCtx = thumbCanvas.getContext('2d', { alpha: false });
    if (tCtx) {
      tCtx.fillStyle = '#ffffff';
      tCtx.fillRect(0, 0, thumbW, thumbH);
      tCtx.imageSmoothingQuality = 'high';
      tCtx.drawImage(canvas, 0, 0, thumbW, thumbH);
    }
    const { blob: thumbBlob } = await canvasToCompactBlob(thumbCanvas, 0.78);

    // Extract structured text spans & convert PDF bottom-left matrix into normalized 0..1 top-left boxes
    const textContent = await page.getTextContent();
    const glyphs: ExtractedGlyph[] = [];

    for (const rawItem of textContent.items) {
      if (!('str' in rawItem)) continue;
      const str = rawItem.str.trim();
      if (!str) continue;

      const tx = pdfjs.Util.transform(vp.transform, rawItem.transform);
      const fontHeightPx = Math.hypot(tx[2], tx[3]);
      const widthPx = rawItem.width * renderScale;
      const xPx = tx[4];
      const yPx = tx[5] - fontHeightPx;

      glyphs.push({
        text: str,
        x: Math.max(0, Math.min(1, xPx / vp.width)),
        y: Math.max(0, Math.min(1, yPx / vp.height)),
        width: Math.max(0.002, Math.min(1, widthPx / vp.width)),
        height: Math.max(0.002, Math.min(1, (fontHeightPx * 1.18) / vp.height)),
        font_size: Math.round((fontHeightPx / renderScale) * 10) / 10,
      });
    }

    // Release canvas memory immediately between pages
    canvas.width = 0;
    canvas.height = 0;
    thumbCanvas.width = 0;
    thumbCanvas.height = 0;

    results.push({
      pageNumber: pNo,
      imageBlob,
      imageExt,
      thumbBlob,
      glyphs,
      layout,
    });
  }

  await doc.destroy();
  mupdfDoc?.destroy?.();
  return results;
}
