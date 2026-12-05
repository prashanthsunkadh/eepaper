---
name: eepaper-pdf-sectioner-indic
description: >-
  Maintains and tunes the 5-stage Layout-Aware Newspaper Sectioner v3, zero-overlap
  story box geometry, headless WASM MuPDF/PDF.js ingestion, and Legacy Indic (Nudi/Baraha)
  to Unicode Kannada conversion. Use this skill when fixing story bounding boxes, hover
  regions, PDF rasterization, column gutter detection, or Kannada/Indic text encoding.
---

# PDF Auto-Sectioner v3 & Legacy Indic Conversion

Read [sectioner-geometry-reference.md](./references/sectioner-geometry-reference.md) when modifying column territory or box-merging math.

## Key Source Files

- `backend/internal/pdf/sectioner.go` — 5-stage Layout-Aware Sectioner v3 (`AutoSectionPageWithLayout`).
- `backend/internal/pdf/nudi.go` & `indic.go` — Legacy ASCII Nudi/Baraha -> Unicode Kannada converter, kerning/line-wrap vattakshara repair, and bilingual category inference (`InferCategory`).
- `backend/internal/pdf/headless.go` & `backend/internal/pdf/scripts/pdf_worker.mjs` — Server-side pure-WASM `mupdf` + `pdfjs-dist` page renderer & vector layout extractor.
- `web/src/lib/pdfProcessor.ts` — Browser-side `pdfjs-dist` WebP renderer & operator-list vector extractor (`photos`, `boxes`, `h_rules`, `v_rules`).
- `web/src/components/ReplicaCanvas.tsx` & `FlipbookSpread.tsx` — Exclusive single-story pointer hit-testing (`pickSingleSectionAtPoint`).

## Critical Rules When Modifying Sectioning or Hover

1. **Never Snap Headlines to Full-Page `globalCols`**:
   - Mid-page grid shifts (e.g. 4-col top half -> 2-col/6-col bottom half) poison full-page column projections.
   - Always detect column bands in the local Y-band `[h.Y .. min(maxBodyY, h.Y+0.24)]`, cap outward margin snapping (`<=0.042` for wide headlines, `<=0.065` for narrow 1-col headlines), and guard active upper columns via `invadesActiveUpperColumn`.
2. **Preserve 1-Box Rectangular Coalescing & `0.0000` Pairwise Overlap**:
   - Keep `coalesceNonOverlappingMultiBoxSections` + `deconflictSectionBoxes` at the end of `AutoSectionPageWithLayout`.
   - Every rectangular story must emit **1 single `SectionBox`**; emit `2` boxes only when an L-shaped story genuinely wraps around an inset story.
   - Pairwise overlap (`ox > 0.0002 && oy > 0.0002`) between any two boxes on the same page must remain **zero**.
3. **Keep Browser & Headless Vector Hints Aligned**:
   - Any change to `PageLayoutHints` (`photos`, `boxes`, `h_rules`, `v_rules`) must be updated in **both** `web/src/lib/pdfProcessor.ts` and `backend/internal/pdf/scripts/pdf_worker.mjs`.
4. **Nudi / Kannada Conversion Safety**:
   - Preserve ASCII digits, punctuation, English words/emails/RNI numbers, `'ø'` (`0xF8` -> `'ೃ'`), arkavattu `'ð'` on explicit halants (`'ïð'`), and justified PDF kerning-space repairs before dependent matras/vattaksharas.
   - Avoid short English substring matches (like `"ai"`) in `InferCategory` that cause false-positive categories on transliterated/Kannada text.

## Validation

Always run:
```powershell
Set-Location c:\table\ee-paper\backend; go test -v ./internal/pdf
```
and verify zero pairwise overlaps and zero unconverted Nudi ASCII in `TestRealKolaraPatrikeSamplePDFEndToEnd`.
