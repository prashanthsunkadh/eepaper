import fs from 'fs';
import path from 'path';
import { pathToFileURL } from 'url';

// Usage: node pdf_worker.mjs <pdfPath> <outDir> <nodeModulesDir>
const [, , pdfPath, outDir, nodeModulesDir] = process.argv;
if (!pdfPath || !outDir || !nodeModulesDir) {
  console.error('Usage: node pdf_worker.mjs <pdfPath> <outDir> <nodeModulesDir>');
  process.exit(2);
}

const pdfjsUrl = pathToFileURL(path.join(nodeModulesDir, 'pdfjs-dist', 'legacy', 'build', 'pdf.mjs')).href;
const standardFontDataUrl =
  pathToFileURL(path.join(nodeModulesDir, 'pdfjs-dist', 'standard_fonts')).href + '/';

function mul(m1, m2) {
  return [
    m1[0] * m2[0] + m1[2] * m2[1],
    m1[1] * m2[0] + m1[3] * m2[1],
    m1[0] * m2[2] + m1[2] * m2[3],
    m1[1] * m2[2] + m1[3] * m2[3],
    m1[0] * m2[4] + m1[2] * m2[5] + m1[4],
    m1[1] * m2[4] + m1[3] * m2[5] + m1[5],
  ];
}

function apply(m, x, y) {
  return [m[0] * x + m[2] * y + m[4], m[1] * x + m[3] * y + m[5]];
}

function extractLayoutHints(opList, vp, OPS) {
  let ctm = [1, 0, 0, 1, 0, 0];
  const stack = [];
  let pendingSubpaths = [];
  const photos = [];
  const boxes = [];
  const h_rules = [];
  const v_rules = [];

  for (let i = 0; i < opList.fnArray.length; i++) {
    const fn = opList.fnArray[i];
    const opArgs = opList.argsArray[i];
    if (fn === OPS.save) {
      stack.push([...ctm]);
    } else if (fn === OPS.restore) {
      if (stack.length) ctm = stack.pop();
    } else if (fn === OPS.transform) {
      ctm = mul(ctm, opArgs);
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
        const [px, py] = apply(ctm, x, y);
        const [vx, vy] = apply(vp.transform, px, py);
        return [vx / vp.width, vy / vp.height];
      });
      const xs = corners.map((c) => c[0]);
      const ys = corners.map((c) => c[1]);
      const x = Math.max(0, Math.min(...xs));
      const y = Math.max(0, Math.min(...ys));
      const width = Math.min(1 - x, Math.max(...xs) - x);
      const height = Math.min(1 - y, Math.max(...ys) - y);
      if (width > 0.015 && height > 0.0005) {
        photos.push({ x: +x.toFixed(4), y: +y.toFixed(4), width: +width.toFixed(4), height: +height.toFixed(4) });
      }
    } else if (fn === OPS.constructPath) {
      const subOps = opArgs[0];
      const coords = opArgs[1];
      let ci = 0;
      let curPts = [];
      pendingSubpaths = [];
      const flushSub = () => {
        if (curPts.length >= 2) {
          const vpts = curPts.map(([x, y]) => {
            const [px, py] = apply(ctm, x, y);
            const [vx, vy] = apply(vp.transform, px, py);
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
          curPts.push([coords[ci++], coords[ci++]], [coords[ci++], coords[ci++]], [coords[ci++], coords[ci++]]);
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
  return { photos, boxes, h_rules, v_rules };
}

fs.mkdirSync(outDir, { recursive: true });
const fileBuf = fs.readFileSync(pdfPath);

// Optional Pure-WASM MuPDF high-speed page rasterizer (~85ms/page, zero native OS dependencies)
let mupdfDoc = null;
let mupdfMod = null;
const mupdfEntry = path.join(nodeModulesDir, 'mupdf', 'dist', 'mupdf.js');
if (fs.existsSync(mupdfEntry)) {
  try {
    mupdfMod = await import(pathToFileURL(mupdfEntry).href);
    mupdfDoc = mupdfMod.Document.openDocument(fileBuf, 'application/pdf');
  } catch {
    mupdfDoc = null;
  }
}

const pdfjs = await import(pdfjsUrl);
const doc = await pdfjs.getDocument({
  data: new Uint8Array(fileBuf),
  disableFontFace: true,
  standardFontDataUrl,
}).promise;

const pagesMeta = [];
for (let pNo = 1; pNo <= doc.numPages; pNo++) {
  const page = await doc.getPage(pNo);
  const baseVp = page.getViewport({ scale: 1.0 });
  const renderScale = Math.min(2.4, Math.max(1.2, 1480 / Math.max(1, baseVp.width)));
  const vp = page.getViewport({ scale: renderScale });
  let widthPx = Math.round(vp.width);
  let heightPx = Math.round(vp.height);

  let imageFile = '';
  let thumbFile = '';

  if (mupdfDoc && mupdfMod) {
    try {
      const mPage = mupdfDoc.loadPage(pNo - 1);
      const bounds = mPage.getBounds();
      const mScale = Math.min(2.4, Math.max(1.2, 1480 / Math.max(1, bounds[2] - bounds[0])));
      const pix = mPage.toPixmap(
        mupdfMod.Matrix.scale(mScale, mScale),
        mupdfMod.ColorSpace.DeviceRGB,
        false,
        true,
      );
      widthPx = pix.getWidth();
      heightPx = pix.getHeight();
      imageFile = `p${pNo}.jpg`;
      fs.writeFileSync(path.join(outDir, imageFile), pix.asJPEG(85, false));
      pix.destroy?.();

      const tScale = 340 / Math.max(1, bounds[2] - bounds[0]);
      const tPix = mPage.toPixmap(
        mupdfMod.Matrix.scale(tScale, tScale),
        mupdfMod.ColorSpace.DeviceRGB,
        false,
        true,
      );
      thumbFile = `p${pNo}_thumb.jpg`;
      fs.writeFileSync(path.join(outDir, thumbFile), tPix.asJPEG(78, false));
      tPix.destroy?.();
      mPage.destroy?.();
    } catch {
      imageFile = '';
      thumbFile = '';
    }
  }

  const textContent = await page.getTextContent();
  const glyphs = [];
  for (const rawItem of textContent.items) {
    if (!('str' in rawItem)) continue;
    const str = rawItem.str.trim();
    if (!str) continue;
    const tx = pdfjs.Util.transform(vp.transform, rawItem.transform);
    const fontHeightPx = Math.hypot(tx[2], tx[3]);
    const itemWidthPx = rawItem.width * renderScale;
    const xPx = tx[4];
    const yPx = tx[5] - fontHeightPx;

    glyphs.push({
      text: str,
      x: +Math.max(0, Math.min(1, xPx / vp.width)).toFixed(5),
      y: +Math.max(0, Math.min(1, yPx / vp.height)).toFixed(5),
      width: +Math.max(0.002, Math.min(1, itemWidthPx / vp.width)).toFixed(5),
      height: +Math.max(0.002, Math.min(1, (fontHeightPx * 1.18) / vp.height)).toFixed(5),
      font_size: Math.round((fontHeightPx / renderScale) * 10) / 10,
    });
  }

  const opList = await page.getOperatorList();
  const layout = extractLayoutHints(opList, baseVp, pdfjs.OPS);

  pagesMeta.push({
    page_number: pNo,
    width: widthPx,
    height: heightPx,
    image_file: imageFile,
    thumb_file: thumbFile,
    glyphs,
    layout,
  });
  page.cleanup();
}

await doc.destroy();
mupdfDoc?.destroy?.();

fs.writeFileSync(path.join(outDir, 'manifest.json'), JSON.stringify({ pages: pagesMeta }));
process.exit(0);
