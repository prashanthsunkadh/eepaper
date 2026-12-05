# 5-Stage Layout-Aware Newspaper Sectioner v3 — Geometry Reference

## Pipeline Stages (`AutoSectionPageWithLayout` in `backend/internal/pdf/sectioner.go`)

1. **Stage 1 — Dynamic Masthead, Running Folio & Bottom Imprint Exclusion**:
   - `detectVerticalContentBounds` strips front-page masthead banners (`ph.Y < 0.06 && ph.Width >= 0.70`) and bottom legal printer imprints below full-width `HRules` (`hr.Y >= 0.952`), while keeping interior-page top headlines starting at `Y >= 0.020`.
   - `stripTopDatelineStrip` removes single-line RNI / issue / date running headers without clipping multi-column headlines.
2. **Stage 2 — Raster Strip Photo Coalescing & Enclosed Container Box Extraction**:
   - `coalescePhotos` stitches CorelDRAW / PageMaker scanline image strips into unified photo rectangles.
   - `extractStoryContainerBoxes` isolates true boxed callouts and public/court notices (e.g. `"ಇಂದಿನ ಒಳ್ನುಡಿ"`, `"ಇಂದಿನ ವಚನ"`, court notices) while rejecting photo frame borders (`rectIoU >= 0.55`).
3. **Stage 3 — Barrier-Aware Line & Multi-Deck Headline Assembly**:
   - `mergeIntoLinesWithBarriers` prevents headlines or body lines from fusing across `VRules`, `ContainerBoxes`, or `>=1.05%` column gutters, and prevents large headlines from merging with same-baseline `12pt` body text (`fontRatio <= 1.22`).
   - `mergeStackedHeadlinesWithBarriers` stacks multi-deck headlines belonging to the same story without crossing `HRules` or `VRules`.
4. **Stage 4 — Local Y-Band Territory Determination**:
   - Projects vertical whitespace gutters inside `[h.Y .. min(maxBodyY, h.Y+0.24)]`.
   - Applies bounded outward margin snapping (`0.042` for `h.Width >= 0.20`, `0.065` for narrow centered 1-col headlines) and `invadesActiveUpperColumn` so a mid-page headline never steals an active continuing column from an upper story.
5. **Stage 5 — Sub-Column Partitioning, Rectangular Coalescing & Zero-Overlap Deconfliction**:
   - Measures body + photo extent per local sub-column, stopping cleanly before lower headlines, `HRules`, and `ContainerBoxes`.
   - `coalesceNonOverlappingMultiBoxSections` collapses multi-span stories into 1 crisp rectangle unless the outer bounding box intrudes on another story (`ox > 0.010 && oy > 0.010`).
   - `deconflictSectionBoxes` enforces a `0.0006` clean gap along shared vertical, horizontal, and inset boundaries (`0.0000` overlap).
