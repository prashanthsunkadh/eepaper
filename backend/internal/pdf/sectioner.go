package pdf

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"
	"strings"

	"eepaper/internal/models"
)

type textLine struct {
	Text     string
	X        float64
	Y        float64
	Width    float64
	Height   float64
	FontSize float64
}

type colBand struct {
	X0 float64
	X1 float64
}

type headTerritory struct {
	x0, x1 float64
}

// AutoSectionPage partitions a newspaper or magazine page into clean, non-overlapping news sections
// when vector layout hints are not supplied.
func AutoSectionPage(pageID string, pageNumber int, glyphs []models.GlyphItem, pageImg image.Image, legacyIndic bool) []models.Section {
	return AutoSectionPageWithLayout(pageID, pageNumber, glyphs, models.PageLayoutHints{}, pageImg, legacyIndic)
}

// AutoSectionPageWithLayout executes the 5-stage Layout-Aware Newspaper Sectioning Pipeline:
//  1. Dynamic Masthead / Running Dateline & Bottom Imprint Strip exclusion (preserving Y=0.020+ top headlines on interior pages).
//  2. Coalesced Photo XObject reconstruction & Self-Contained Enclosed Box (Callouts / Public Notices) isolation.
//  3. Barrier-aware Glyph -> Line & Multi-Deck Headline assembly (never fusing adjacent headlines across column gutters or VRules).
//  4. Local Y-Band Column Gutter detection & HRule/VRule/Obstacle territory partitioning (handles mid-page 4-col <-> 6-col grid shifts).
//  5. Photo-safe territory expansion so embedded photographs & captions are cleanly enclosed inside their parent story.
func AutoSectionPageWithLayout(
	pageID string,
	pageNumber int,
	glyphs []models.GlyphItem,
	layout models.PageLayoutHints,
	pageImg image.Image,
	legacyIndic bool,
) []models.Section {
	cleaned := sanitizeGlyphs(glyphs)
	if len(cleaned) < 4 {
		if pageImg != nil {
			return segmentImageFallback(pageID, pageNumber, pageImg)
		}
		return nil
	}

	photos := coalescePhotos(layout.Photos)
	hRules := sanitizeRects(layout.HRules)
	vRules := sanitizeRects(layout.VRules)
	rawBoxes := sanitizeRects(layout.Boxes)

	// Stage 1: Dynamic Top Masthead / Running Header & Bottom Imprint Removal
	minBodyY, maxBodyY, storyPhotos := detectVerticalContentBounds(pageNumber, cleaned, photos, hRules)

	var activeGlyphs []models.GlyphItem
	for _, g := range cleaned {
		if g.Y+g.Height*0.35 < minBodyY {
			continue
		}
		if g.Y > maxBodyY {
			continue
		}
		if g.Y > 0.968 && len(strings.TrimSpace(g.Text)) <= 36 {
			continue
		}
		activeGlyphs = append(activeGlyphs, g)
	}
	// Strip single-line full-width running dateline/folio/masthead metadata rows right below masthead or top margin.
	// Page 1 often stacks 2 metadata rows (publisher/editor line + vol/issue/price line) beneath the masthead banner.
	stripPasses := 1
	if pageNumber == 1 {
		stripPasses = 4
	}
	for pass := 0; pass < stripPasses; pass++ {
		before := len(activeGlyphs)
		activeGlyphs = stripTopDatelineStrip(activeGlyphs, minBodyY)
		if len(activeGlyphs) == before {
			break
		}
	}
	if len(activeGlyphs) < 4 {
		activeGlyphs = cleaned
	}

	medianFont := computeGlyphMedianFont(activeGlyphs)

	// Stage 2: Extract Self-Contained Enclosed Story / Notice Boxes (excluding photo frame borders)
	containerBoxes := extractStoryContainerBoxes(rawBoxes, storyPhotos, activeGlyphs, minBodyY, maxBodyY)

	var sections []models.Section
	secCounter := 1

	remainingGlyphs := activeGlyphs
	remainingPhotos := storyPhotos

	if len(containerBoxes) > 0 {
		usedGlyph := make([]bool, len(remainingGlyphs))
		usedPhoto := make([]bool, len(remainingPhotos))

		for _, cb := range containerBoxes {
			var boxGlyphs []models.GlyphItem
			for gi, g := range remainingGlyphs {
				cx := g.X + g.Width/2
				cy := g.Y + g.Height/2
				if cx >= cb.X-0.005 && cx <= cb.X+cb.Width+0.005 && cy >= cb.Y && cy <= cb.Y+cb.Height+0.004 {
					boxGlyphs = append(boxGlyphs, g)
					usedGlyph[gi] = true
				}
			}
			for pi, ph := range remainingPhotos {
				cx := ph.X + ph.Width/2
				cy := ph.Y + ph.Height/2
				if cx >= cb.X-0.01 && cx <= cb.X+cb.Width+0.01 && cy >= cb.Y-0.01 && cy <= cb.Y+cb.Height+0.01 {
					usedPhoto[pi] = true
				}
			}
			if len(boxGlyphs) < 2 {
				continue
			}
			if sec, ok := buildEnclosedBoxSection(pageID, pageNumber, secCounter, cb, boxGlyphs, medianFont, legacyIndic); ok {
				sections = append(sections, sec)
				secCounter++
			}
		}

		var nextGlyphs []models.GlyphItem
		for gi, g := range remainingGlyphs {
			if !usedGlyph[gi] {
				nextGlyphs = append(nextGlyphs, g)
			}
		}
		remainingGlyphs = nextGlyphs

		var nextPhotos []models.NormalizedRect
		for pi, ph := range remainingPhotos {
			if !usedPhoto[pi] {
				nextPhotos = append(nextPhotos, ph)
			}
		}
		remainingPhotos = nextPhotos
	}

	if len(remainingGlyphs) == 0 {
		sortSectionsVisualOrder(sections)
		return sections
	}

	// Stage 3: Barrier-Respecting Line & Headline Assembly on Open Page Pool
	globalGutters := detectVerticalColumnGuttersInBand(remainingGlyphs, medianFont, 0.0, 1.0)
	lines := mergeIntoLinesWithBarriers(remainingGlyphs, medianFont, globalGutters, vRules, containerBoxes)
	if len(lines) == 0 {
		sortSectionsVisualOrder(sections)
		return sections
	}

	headRatio := 1.22
	var rawHeadLines []textLine
	var bodyLines []textLine
	for _, ln := range lines {
		txt := strings.TrimSpace(ln.Text)
		if txt == "" {
			continue
		}
		if ln.FontSize >= medianFont*headRatio &&
			len([]rune(txt)) <= 240 &&
			!isBylineOrContinuation(txt) &&
			!isPhotoCaptionLine(ln, remainingPhotos, hRules, medianFont) {
			rawHeadLines = append(rawHeadLines, ln)
		} else {
			bodyLines = append(bodyLines, ln)
		}
	}

	if len(rawHeadLines) == 0 {
		blocks := groupBodyLines(bodyLines)
		xySecs := buildSectionsFromXYCut(pageID, pageNumber, blocks, legacyIndic)
		sections = append(sections, xySecs...)
		sortSectionsVisualOrder(sections)
		return sections
	}

	headlines := mergeStackedHeadlinesWithBarriers(rawHeadLines, hRules, vRules, containerBoxes)
	absorbEyebrowKickers(&headlines, &bodyLines, hRules)

	sort.Slice(headlines, func(i, j int) bool {
		if math.Abs(headlines[i].Y-headlines[j].Y) > 0.018 {
			return headlines[i].Y < headlines[j].Y
		}
		return headlines[i].X < headlines[j].X
	})

	// Compute page content bottom from remaining body lines & photos
	pageMaxBottom := math.Min(maxBodyY, 0.94)
	for _, bl := range bodyLines {
		if bl.Y+bl.Height > pageMaxBottom {
			pageMaxBottom = math.Min(maxBodyY, bl.Y+bl.Height)
		}
	}
	for _, ph := range remainingPhotos {
		if ph.Y+ph.Height > pageMaxBottom {
			pageMaxBottom = math.Min(maxBodyY, ph.Y+ph.Height)
		}
	}

	// Stage 4: Determine each headline's horizontal territory [terrX0 .. terrX1]
	// Uses local Y-band column detection [h.Y .. h.Y+0.24], bounded outward snapping, VRules,
	// ContainerBoxes, peer headlines, and active upper-story column guards so mid-page grid shifts
	// never cause a story to bleed horizontally into an adjacent column!
	territories := make([]headTerritory, len(headlines))

	for i, h := range headlines {
		tx0 := h.X
		tx1 := h.X + h.Width

		bandY1 := math.Min(maxBodyY, h.Y+0.24)
		bandGutters := detectVerticalColumnGuttersInBand(remainingGlyphs, medianFont, h.Y, bandY1)
		if len(bandGutters) == 0 {
			bandGutters = globalGutters
		}
		localBandCols := buildColumnBandsInYBand(remainingGlyphs, bandGutters, h.Y, bandY1)

		// Wide headlines (>=20% page width) are already set flush to their spanned columns;
		// narrow centered 1-column headlines (<20% width) may have up to ~6.5% centering margin per side.
		maxSnap := 0.042
		if h.Width < 0.20 {
			maxSnap = 0.065
		}

		for _, c := range localBandCols {
			overlap := math.Min(tx1, c.X1) - math.Max(tx0, c.X0)
			colW := math.Max(0.01, c.X1-c.X0)
			hCenter := h.X + h.Width/2
			if overlap >= math.Min(h.Width, colW)*0.22 || (hCenter >= c.X0 && hCenter <= c.X1) {
				if c.X0 < tx0 && tx0-c.X0 <= maxSnap {
					candX0 := c.X0
					if !crossesVRuleX(candX0, tx0, h.Y, h.Y+0.12, vRules) &&
						!overlapsPeerHeadline(i, candX0, tx1, h.Y, headlines) &&
						!overlapsObstacleAtY(candX0, tx0, h.Y, h.Y+h.Height, containerBoxes) &&
						!invadesActiveUpperColumn(i, candX0, h.X, h.Y, headlines, territories[:i], bodyLines, hRules) {
						tx0 = candX0
					}
				}
				if c.X1 > tx1 && c.X1-tx1 <= maxSnap {
					candX1 := c.X1
					if !crossesVRuleX(tx1, candX1, h.Y, h.Y+0.12, vRules) &&
						!overlapsPeerHeadline(i, tx0, candX1, h.Y, headlines) &&
						!overlapsObstacleAtY(tx1, candX1, h.Y, h.Y+h.Height, containerBoxes) &&
						!invadesActiveUpperColumn(i, h.X+h.Width, candX1, h.Y, headlines, territories[:i], bodyLines, hRules) {
						tx1 = candX1
					}
				}
			}
		}

		// Clamp strictly against VRules active around headline's top region
		for _, vr := range vRules {
			if vr.Y <= h.Y+0.08 && vr.Y+vr.Height >= h.Y+0.02 {
				vx := vr.X + vr.Width/2
				if vx <= h.X+0.006 && vx > tx0-0.02 {
					tx0 = math.Max(tx0, vx+0.004)
				}
				if vx >= h.X+h.Width-0.006 && vx < tx1+0.02 {
					tx1 = math.Min(tx1, vx-0.004)
				}
			}
		}
		territories[i] = headTerritory{x0: tx0, x1: tx1}
	}

	// Stage 5: Partition each headline's territory into local sub-columns so L-shaped wraparounds,
	// partial-width HRules, ContainerBoxes, and mid-page grid shifts are respected cleanly!
	claimedBody := make([]bool, len(bodyLines))
	claimedPhoto := make([]bool, len(remainingPhotos))

	for i, h := range headlines {
		headTxt := NormalizeArticleText(h.Text, legacyIndic)
		headTxt = strings.TrimSpace(strings.ReplaceAll(headTxt, "\n\n", " "))
		if len([]rune(headTxt)) < 2 {
			continue
		}

		terr := territories[i]
		yStart := h.Y

		// Estimate preliminary bottom Y across whole territory to discover local sub-columns
		prelimMaxY := pageMaxBottom
		for _, hr := range hRules {
			if hr.Y > h.Y+h.Height*0.55 && rectHorizontalOverlapRatio(terr.x0, terr.x1, hr.X, hr.X+hr.Width) >= 0.82 {
				if hr.Y-0.004 < prelimMaxY {
					prelimMaxY = hr.Y - 0.004
				}
			}
		}
		for k, other := range headlines {
			if k == i || other.Y <= h.Y+h.Height*0.5 {
				continue
			}
			ot := territories[k]
			if rectHorizontalOverlapRatio(terr.x0, terr.x1, ot.x0, ot.x1) >= 0.82 && other.Y-0.005 < prelimMaxY {
				prelimMaxY = other.Y - 0.005
			}
		}

		// Detect local sub-column bands strictly inside [terr.x0..terr.x1, yStart..prelimMaxY]
		localCols := detectLocalColumnsForTerritory(remainingGlyphs, medianFont, terr.x0, terr.x1, yStart, prelimMaxY, vRules, globalGutters)

		type colSpan struct {
			x0, x1 float64
			y0, y1 float64
		}
		var spans []colSpan

		for _, lc := range localCols {
			yEnd := prelimMaxY

			// Stop before any lower headline overlapping this specific sub-column
			for k, other := range headlines {
				if k == i || other.Y <= h.Y+h.Height*0.5 {
					continue
				}
				ot := territories[k]
				if horizOverlap(lc.X0, lc.X1, ot.x0, ot.x1) >= (lc.X1-lc.X0)*0.22 ||
					horizOverlap(lc.X0, lc.X1, other.X, other.X+other.Width) >= 0.015 {
					if other.Y-0.004 < yEnd {
						yEnd = other.Y - 0.004
					}
				}
			}

			// Stop before any horizontal divider rule (HRule) crossing this sub-column
			for _, hr := range hRules {
				if hr.Y <= h.Y+h.Height*0.5 {
					continue
				}
				if horizOverlap(lc.X0, lc.X1, hr.X, hr.X+hr.Width) >= (lc.X1-lc.X0)*0.35 {
					if hr.Y-0.004 < yEnd {
						yEnd = hr.Y - 0.004
					}
				}
			}

			// Stop before any Enclosed ContainerBox below h in this sub-column
			for _, cb := range containerBoxes {
				if cb.Y <= h.Y+h.Height*0.35 {
					continue
				}
				if horizOverlap(lc.X0, lc.X1, cb.X, cb.X+cb.Width) >= (lc.X1-lc.X0)*0.25 {
					if cb.Y-0.005 < yEnd {
						yEnd = cb.Y - 0.005
					}
				}
			}

			// Measure actual content extent (body lines + embedded photos!) in this sub-column
			lastContentBottom := h.Y + h.Height + 0.015
			hasContentInCol := false

			for bi, bl := range bodyLines {
				if claimedBody[bi] {
					continue
				}
				blCenter := bl.X + bl.Width/2
				if blCenter >= lc.X0-0.012 && blCenter <= lc.X1+0.012 && bl.Y >= yStart-0.005 && bl.Y < yEnd {
					hasContentInCol = true
					if bl.Y+bl.Height > lastContentBottom {
						lastContentBottom = bl.Y + bl.Height
					}
				}
			}
			for pi, ph := range remainingPhotos {
				if claimedPhoto[pi] {
					continue
				}
				if horizOverlap(lc.X0, lc.X1, ph.X, ph.X+ph.Width) >= math.Min(lc.X1-lc.X0, ph.Width)*0.35 &&
					ph.Y >= yStart-0.01 && ph.Y < yEnd-0.01 {
					hasContentInCol = true
					// Never slice an embedded photo in half: if photo extends slightly past a soft boundary without hitting a headline, enclose it
					phBottom := math.Min(maxBodyY, ph.Y+ph.Height+0.006)
					if phBottom > lastContentBottom {
						lastContentBottom = phBottom
					}
				}
			}

			if hasContentInCol && yEnd-lastContentBottom > 0.08 && yEnd >= pageMaxBottom-0.015 {
				yEnd = lastContentBottom + 0.008
			}
			if !hasContentInCol && len(localCols) > 1 {
				// Pure whitespace below spanning headline in an outer sub-column occupied earlier by another story
				continue
			}
			if yEnd <= yStart+0.018 {
				yEnd = math.Min(maxBodyY, yStart+h.Height+0.045)
			}

			spans = append(spans, colSpan{
				x0: lc.X0,
				x1: lc.X1,
				y0: yStart,
				y1: yEnd,
			})
		}

		if len(spans) == 0 {
			spans = append(spans, colSpan{
				x0: terr.x0,
				x1: terr.x1,
				y0: yStart,
				y1: math.Min(maxBodyY, math.Max(yStart+h.Height+0.05, prelimMaxY)),
			})
		}

		// Ensure outer spans cover full headline width
		spans[0].x0 = math.Min(spans[0].x0, h.X)
		lastIdx := len(spans) - 1
		spans[lastIdx].x1 = math.Max(spans[lastIdx].x1, h.X+h.Width)

		// Also expand span X slightly if an enclosed photo in this story extends marginally to the column edge
		for pi, ph := range remainingPhotos {
			if claimedPhoto[pi] {
				continue
			}
			for si := range spans {
				sp := &spans[si]
				if ph.Y >= sp.y0-0.01 && ph.Y+ph.Height*0.65 <= sp.y1 && ph.Y+ph.Height <= sp.y1+0.025 &&
					horizOverlap(sp.x0, sp.x1, ph.X, ph.X+ph.Width) >= ph.Width*0.60 {
					if sp.x0-ph.X <= 0.025 {
						sp.x0 = math.Min(sp.x0, ph.X)
					}
					if (ph.X+ph.Width)-sp.x1 <= 0.025 {
						sp.x1 = math.Max(sp.x1, ph.X+ph.Width)
					}
					sp.y1 = math.Max(sp.y1, math.Min(maxBodyY, ph.Y+ph.Height+0.003))
					claimedPhoto[pi] = true
				}
			}
		}

		// Collect body text strictly sub-column by sub-column (left-to-right, top-to-bottom)
		var storyBodyParts []string
		for _, sp := range spans {
			var colLines []textLine
			for bi, bl := range bodyLines {
				if claimedBody[bi] {
					continue
				}
				blCenter := bl.X + bl.Width/2
				if blCenter >= sp.x0-0.012 && blCenter <= sp.x1+0.012 && bl.Y >= sp.y0-0.005 && bl.Y < sp.y1+0.004 {
					colLines = append(colLines, bl)
					claimedBody[bi] = true
				}
			}
			sort.Slice(colLines, func(a, b int) bool { return colLines[a].Y < colLines[b].Y })
			if colTxt := assembleColumnParagraphs(colLines, legacyIndic); colTxt != "" {
				storyBodyParts = append(storyBodyParts, colTxt)
			}
		}

		// Coalesce adjacent column spans with matching top & bottom into 1 crisp rectangle!
		// Only emits >1 box when a story genuinely forms an L-shape around another story!
		var mergedBoxes []models.SectionBox
		for _, sp := range spans {
			if len(mergedBoxes) > 0 {
				prev := &mergedBoxes[len(mergedBoxes)-1]
				prevRight := prev.X + prev.Width
				sameTop := math.Abs(prev.Y-sp.y0) < 0.022
				sameBottom := math.Abs((prev.Y+prev.Height)-sp.y1) < 0.048
				adjacentX := sp.x0-prevRight < 0.038
				if sameTop && sameBottom && adjacentX {
					newRight := math.Max(prevRight, sp.x1)
					newBottom := math.Max(prev.Y+prev.Height, sp.y1)
					prev.Width = newRight - prev.X
					prev.Height = newBottom - prev.Y
					continue
				}
			}
			mergedBoxes = append(mergedBoxes, models.SectionBox{
				PageID:       pageID,
				PageNumber:   pageNumber,
				X:            sp.x0,
				Y:            sp.y0,
				Width:        sp.x1 - sp.x0,
				Height:       sp.y1 - sp.y0,
				BoxRole:      "article",
				ReadingOrder: len(mergedBoxes) + 1,
			})
		}

		for bi := range mergedBoxes {
			mergedBoxes[bi] = padBox(mergedBoxes[bi], 0.002)
		}

		bodyUnicode := strings.Join(storyBodyParts, "\n\n")
		if bodyUnicode == "" {
			bodyUnicode = headTxt
		}
		fallbackSlug := fmt.Sprintf("p%d-story-%d", pageNumber, secCounter)
		sections = append(sections, models.Section{
			PrimaryPageID: pageID,
			PageNumber:    pageNumber,
			Slug:          fmt.Sprintf("p%d-%s", pageNumber, MakeSlug(headTxt, fallbackSlug)),
			Headline:      headTxt,
			Category:      InferCategory(headTxt, bodyUnicode),
			BodyUnicode:   bodyUnicode,
			Summary:       Summarize(bodyUnicode, 210),
			Boxes:         mergedBoxes,
		})
		secCounter++
	}

	coalesceNonOverlappingMultiBoxSections(sections)
	sections = mergeOrphanedHeadlineSections(sections, legacyIndic)
	coalesceNonOverlappingMultiBoxSections(sections)
	deconflictSectionBoxes(sections)
	sections = filterJunkMetadataSections(sections)
	sortSectionsVisualOrder(sections)
	return sections
}

// detectVerticalContentBounds dynamically finds the Page 1 masthead banner, interior-page running folio header,
// and bottom printer imprint line without ever clipping interior-page headlines at Y=0.020+.
func detectVerticalContentBounds(
	pageNumber int,
	glyphs []models.GlyphItem,
	photos []models.NormalizedRect,
	hRules []models.NormalizedRect,
) (minY float64, maxY float64, storyPhotos []models.NormalizedRect) {
	minY = 0.0195 // On interior pages, running folio sits in Y=0.006..0.019; headlines start at Y=0.020!
	if pageNumber == 1 {
		minY = 0.055
	}
	maxY = 0.985

	for _, ph := range photos {
		// Full-width front-page masthead banner image (e.g. Kolara Patrike [x=0.018, y=0.009, w=0.962, h=0.113])
		if ph.Y < 0.06 && ph.Width >= 0.70 && ph.Y+ph.Height <= 0.28 {
			if ph.Y+ph.Height+0.001 > minY {
				minY = ph.Y + ph.Height + 0.001
			}
			continue
		}
		storyPhotos = append(storyPhotos, ph)
	}

	// Bottom full-width horizontal rule above legal printer/editor imprint (e.g. Page 4 y=0.979)
	for _, hr := range hRules {
		if hr.Y >= 0.952 && hr.Width >= 0.72 {
			if hr.Y-0.002 < maxY {
				maxY = hr.Y - 0.002
			}
		}
		// Top full-width dateline underline rule on Page 1..N
		if hr.Y > 0.012 && hr.Y <= 0.24 && hr.Width >= 0.72 {
			// Only use as top cutoff if on Page 1 (<0.22) or very thin top running header (<0.032)
			if (pageNumber == 1 && hr.Y <= 0.22 && !hasNonMastheadLargeHeadlineAbove(pageNumber, glyphs, minY, hr.Y)) || hr.Y <= 0.026 {
				if hr.Y+0.001 > minY {
					minY = hr.Y + 0.001
				}
			}
		}
	}
	return minY, maxY, storyPhotos
}

func isMastheadMetadataText(raw string) bool {
	joined := strings.ToLower(raw)
	uniJoined := strings.ToLower(ConvertNudiToUnicode(raw))
	return containsAny(joined,
		"rni", "reg.no", "e-mail", "@gmail", "kannada daily", "vol.", "issue", "kolarapatrike", "editor", "price",
		"¸ÀA¥ÀÄl", "¸ÀAaPÉ", "¥ÀÄlUÀ¼ÀÄ", "¢éwÃAiÀÄ ¥ÀÄl", "vÀÈwÃAiÀÄ ¥ÀÄl", "¥ÀÄl-", "¸ÀA¥ÁzÀPÀ", "¥ÀæPÀnvÀ", "¨É¯É", "¸ÀÄºÁ¸ï",
	) || containsAny(uniJoined,
		"rni", "reg.no", "e-mail", "@gmail", "kolarapatrike", "ರಿ.ನಂ",
		"ಸಂಪಾದಕ", "ಸಂಪುಟ", "ಸಂಚಿಕೆ", "ಬೆಲೆ", "ಪ್ರಕಟಿತ", "ಪುಟಗಳು", "ದಿನಪತ್ರಿಕೆ", "ಜಿಲ್ಲೆಗಳಿಂದ",
		"ದ್ವಿತೀಯ ಪುಟ", "ತೃತೀಯ ಪುಟ", "ಚತುರ್ಥ ಪುಟ", "ಪುಟ-", "ಸುಹಾಸ್", "ಕೋಲಾರ ಮತ್ತು ಚಿಕ್ಕಬಳ್ಳಾಪುರ",
	)
}

func hasNonMastheadLargeHeadlineAbove(pageNumber int, glyphs []models.GlyphItem, y0, y1 float64) bool {
	med := computeGlyphMedianFont(glyphs)
	for _, g := range glyphs {
		if g.Y >= y0 && g.Y+g.Height <= y1 && g.FontSize >= med*1.55 {
			if pageNumber == 1 && g.Y <= 0.155 && isMastheadMetadataText(g.Text) {
				continue
			}
			return true
		}
	}
	return false
}

// stripTopDatelineStrip removes a single-row full-width dateline/registration strip (RNI, Reg.No, e-mail, Vol/Issue, Date)
// immediately below the masthead or top margin without touching multi-column story headlines.
func stripTopDatelineStrip(glyphs []models.GlyphItem, minBodyY float64) []models.GlyphItem {
	if len(glyphs) < 6 {
		return glyphs
	}
	topY := 1.0
	for _, g := range glyphs {
		if g.Y < topY {
			topY = g.Y
		}
	}
	if topY > minBodyY+0.07 {
		return glyphs
	}

	var bandText strings.Builder
	minX, maxX := 1.0, 0.0
	maxFS := 0.0
	bandBottom := topY
	med := computeGlyphMedianFont(glyphs)

	for _, g := range glyphs {
		if math.Abs(g.Y-topY) <= 0.008 {
			bandText.WriteString(" ")
			bandText.WriteString(g.Text)
			if g.X < minX {
				minX = g.X
			}
			if g.X+g.Width > maxX {
				maxX = g.X + g.Width
			}
			if g.FontSize > maxFS {
				maxFS = g.FontSize
			}
			if g.Y+g.Height > bandBottom {
				bandBottom = g.Y + g.Height
			}
		}
	}

	rawBand := bandText.String()
	isDateline := (maxX-minX >= 0.40 && maxFS <= med*1.75) && isMastheadMetadataText(rawBand)

	if !isDateline {
		return glyphs
	}

	out := make([]models.GlyphItem, 0, len(glyphs))
	for _, g := range glyphs {
		if math.Abs(g.Y-topY) <= 0.008 || g.Y+g.Height <= bandBottom+0.001 {
			continue
		}
		out = append(out, g)
	}
	return out
}

// coalescePhotos merges tiled raster scanline strips (e.g. CorelDRAW/PageMaker 50-strip image exports)
// into single unified photograph bounding boxes.
func coalescePhotos(in []models.NormalizedRect) []models.NormalizedRect {
	rects := sanitizeRects(in)
	if len(rects) == 0 {
		return nil
	}
	sort.Slice(rects, func(i, j int) bool {
		if math.Abs(rects[i].X-rects[j].X) > 0.01 {
			return rects[i].X < rects[j].X
		}
		return rects[i].Y < rects[j].Y
	})

	used := make([]bool, len(rects))
	var merged []models.NormalizedRect
	for i := 0; i < len(rects); i++ {
		if used[i] {
			continue
		}
		cur := rects[i]
		used[i] = true
		changed := true
		for changed {
			changed = false
			for j := i + 1; j < len(rects); j++ {
				if used[j] {
					continue
				}
				r := rects[j]
				// Vertically touching scanline strips with matching X & Width
				sameX := math.Abs(cur.X-r.X) <= 0.008 && math.Abs(cur.Width-r.Width) <= 0.012
				vTouch := r.Y <= cur.Y+cur.Height+0.006 && r.Y+r.Height >= cur.Y-0.006
				// Horizontally touching tiles with matching Y & Height
				sameY := math.Abs(cur.Y-r.Y) <= 0.008 && math.Abs(cur.Height-r.Height) <= 0.012
				hTouch := r.X <= cur.X+cur.Width+0.006 && r.X+r.Width >= cur.X-0.006

				if (sameX && vTouch) || (sameY && hTouch) {
					nx0 := math.Min(cur.X, r.X)
					ny0 := math.Min(cur.Y, r.Y)
					nx1 := math.Max(cur.X+cur.Width, r.X+r.Width)
					ny1 := math.Max(cur.Y+cur.Height, r.Y+r.Height)
					cur = models.NormalizedRect{X: nx0, Y: ny0, Width: nx1 - nx0, Height: ny1 - ny0}
					used[j] = true
					changed = true
				}
			}
		}
		if cur.Width >= 0.035 && cur.Height >= 0.035 {
			merged = append(merged, cur)
		}
	}
	return merged
}

// extractStoryContainerBoxes distinguishes true enclosed story/notice boxes (such as "ಇಂದಿನ ಒಳ್ನುಡಿ",
// "ಇಂದಿನ ವಚನ", boxed agricultural features, and court public notices) from photo frame borders.
func extractStoryContainerBoxes(
	rawBoxes []models.NormalizedRect,
	photos []models.NormalizedRect,
	glyphs []models.GlyphItem,
	minBodyY, maxBodyY float64,
) []models.NormalizedRect {
	var candidates []models.NormalizedRect
	for _, b := range rawBoxes {
		if b.Width < 0.14 || b.Height < 0.038 || b.Width > 0.94 || b.Height > 0.88 {
			continue
		}
		if b.Width*b.Height > 0.42 {
			continue
		}
		if b.Y+b.Height < minBodyY || b.Y > maxBodyY {
			continue
		}
		// Reject if this box is merely a border/backdrop for a raster photo
		isPhotoFrame := false
		for _, ph := range photos {
			if rectIoU(b, ph) >= 0.55 ||
				(math.Abs(b.X-ph.X) < 0.015 && math.Abs(b.Y-ph.Y) < 0.015 &&
					math.Abs(b.Width-ph.Width) < 0.02 && math.Abs(b.Height-ph.Height) < 0.02) {
				isPhotoFrame = true
				break
			}
		}
		if isPhotoFrame {
			continue
		}

		// Must enclose actual article/callout text (at least 3 glyph spans covering >= 2 distinct Y lines)
		var ys []float64
		for _, g := range glyphs {
			cx := g.X + g.Width/2
			cy := g.Y + g.Height/2
			if cx >= b.X && cx <= b.X+b.Width && cy >= b.Y && cy <= b.Y+b.Height {
				ys = append(ys, g.Y)
			}
		}
		if len(ys) < 3 {
			continue
		}
		sort.Float64s(ys)
		if ys[len(ys)-1]-ys[0] < 0.012 {
			continue // Single-line title banner bar only, not an enclosed story box
		}
		candidates = append(candidates, b)
	}

	// Deduplicate nested/nearly-identical container boxes (keep outer box)
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Width*candidates[i].Height > candidates[j].Width*candidates[j].Height
	})
	var out []models.NormalizedRect
	for _, c := range candidates {
		nested := false
		for _, kept := range out {
			if c.X >= kept.X-0.008 && c.Y >= kept.Y-0.008 &&
				c.X+c.Width <= kept.X+kept.Width+0.008 && c.Y+c.Height <= kept.Y+kept.Height+0.008 {
				nested = true
				break
			}
		}
		if !nested {
			out = append(out, c)
		}
	}
	return out
}

func buildEnclosedBoxSection(
	pageID string,
	pageNumber int,
	secCounter int,
	cb models.NormalizedRect,
	boxGlyphs []models.GlyphItem,
	pageMedianFont float64,
	legacyIndic bool,
) (models.Section, bool) {
	localGutters := detectVerticalColumnGuttersInBand(boxGlyphs, pageMedianFont, cb.Y, cb.Y+cb.Height)
	lines := mergeIntoLinesWithBarriers(boxGlyphs, pageMedianFont, localGutters, nil, nil)
	if len(lines) == 0 {
		return models.Section{}, false
	}

	// Find headline inside the box: either explicitly larger lines near the top OR the topmost centered/bold header line (e.g. 12pt Court Notice header)
	var headParts []string
	var bodyLines []textLine
	var headBottomY float64

	var rawHeads []textLine
	for _, ln := range lines {
		if ln.Y <= cb.Y+cb.Height*0.35 && ln.FontSize >= pageMedianFont*1.20 {
			rawHeads = append(rawHeads, ln)
		}
	}
	if len(rawHeads) > 0 {
		mergedH := mergeStackedHeadlinesWithBarriers(rawHeads, nil, nil, nil)
		topH := mergedH[0]
		headParts = append(headParts, topH.Text)
		headBottomY = topH.Y + topH.Height
		for _, ln := range lines {
			if ln.Y+ln.Height*0.5 > headBottomY {
				bodyLines = append(bodyLines, ln)
			}
		}
	} else {
		// Boxed notice with body-sized inverted header (e.g. Page 4 Court Notice)
		sort.Slice(lines, func(i, j int) bool { return lines[i].Y < lines[j].Y })
		headParts = append(headParts, lines[0].Text)
		startIdx := 1
		if len(lines) > 2 && lines[1].Y-(lines[0].Y+lines[0].Height) < 0.012 && lines[1].Width < cb.Width*0.88 {
			headParts = append(headParts, lines[1].Text)
			startIdx = 2
		}
		bodyLines = lines[startIdx:]
	}

	headTxt := strings.TrimSpace(strings.ReplaceAll(NormalizeArticleText(strings.Join(headParts, " "), legacyIndic), "\n\n", " "))
	if headTxt == "" {
		return models.Section{}, false
	}

	// Read internal columns left-to-right, top-to-bottom
	cols := buildColumnBands(boxGlyphs, localGutters)
	var bodyParts []string
	for _, c := range cols {
		var cl []textLine
		for _, bl := range bodyLines {
			cx := bl.X + bl.Width/2
			if cx >= c.X0-0.012 && cx <= c.X1+0.012 {
				cl = append(cl, bl)
			}
		}
		sort.Slice(cl, func(a, b int) bool { return cl[a].Y < cl[b].Y })
		if txt := assembleColumnParagraphs(cl, legacyIndic); txt != "" {
			bodyParts = append(bodyParts, txt)
		}
	}

	bodyUnicode := strings.Join(bodyParts, "\n\n")
	if bodyUnicode == "" {
		bodyUnicode = headTxt
	}

	// Expand box top slightly if headline sat just above the shaded body rect (e.g. Page 2 "ಜಿಲ್ಲೆಯಲ್ಲಿ ಸತತ ಮಳೆ" y=0.020 above box y=0.024)
	minY := cb.Y
	maxB := cb.Y + cb.Height
	for _, g := range boxGlyphs {
		if g.Y < minY {
			minY = g.Y
		}
		if g.Y+g.Height > maxB {
			maxB = g.Y + g.Height
		}
	}

	fallbackSlug := fmt.Sprintf("p%d-box-%d", pageNumber, secCounter)
	sec := models.Section{
		PrimaryPageID: pageID,
		PageNumber:    pageNumber,
		Slug:          fmt.Sprintf("p%d-%s", pageNumber, MakeSlug(headTxt, fallbackSlug)),
		Headline:      headTxt,
		Category:      InferCategory(headTxt, bodyUnicode),
		BodyUnicode:   bodyUnicode,
		Summary:       Summarize(bodyUnicode, 210),
		Boxes: []models.SectionBox{
			padBox(models.SectionBox{
				PageID:       pageID,
				PageNumber:   pageNumber,
				X:            cb.X,
				Y:            minY,
				Width:        cb.Width,
				Height:       maxB - minY,
				BoxRole:      "article",
				ReadingOrder: 1,
			}, 0.003),
		},
	}
	return sec, true
}

func isBylineOrContinuation(txt string) bool {
	trimmed := strings.TrimSpace(txt)
	if strings.HasPrefix(trimmed, "(") && strings.HasSuffix(trimmed, ")") && len([]rune(trimmed)) < 45 {
		return true
	}
	return false
}

// detectLocalColumnsForTerritory detects local vertical sub-columns strictly inside a single story's
// [x0..x1, y0..y1] band so mid-page 4-col <-> 6-col shifts never confuse column boundaries.
func detectLocalColumnsForTerritory(
	glyphs []models.GlyphItem,
	medianFont float64,
	x0, x1, y0, y1 float64,
	vRules []models.NormalizedRect,
	globalGutters []float64,
) []colBand {
	if x1-x0 < 0.175 {
		return []colBand{{X0: x0, X1: x1}}
	}
	var sub []models.GlyphItem
	for _, g := range glyphs {
		if g.X >= x0-0.01 && g.X+g.Width <= x1+0.01 && g.Y >= y0 && g.Y+g.Height <= y1+0.01 {
			sub = append(sub, g)
		}
	}
	gutters := detectVerticalColumnGuttersInBand(sub, medianFont, y0, y1)
	if len(gutters) == 0 && len(sub) < 24 {
		for _, gg := range globalGutters {
			if gg > x0+0.072 && gg < x1-0.072 {
				gutters = append(gutters, gg)
			}
		}
	}
	for _, vr := range vRules {
		vx := vr.X + vr.Width/2
		if vx > x0+0.072 && vx < x1-0.072 && vr.Y < y1-0.03 && vr.Y+vr.Height > y0+0.03 {
			gutters = append(gutters, vx)
		}
	}
	sort.Float64s(gutters)

	// Deduplicate nearby gutters
	var cleanGutters []float64
	for _, g := range gutters {
		if g <= x0+0.072 || g >= x1-0.072 {
			continue
		}
		if len(cleanGutters) == 0 || g-cleanGutters[len(cleanGutters)-1] >= 0.078 {
			cleanGutters = append(cleanGutters, g)
		}
	}
	if len(cleanGutters) == 0 {
		return []colBand{{X0: x0, X1: x1}}
	}

	bands := make([]colBand, 0, len(cleanGutters)+1)
	cur := x0
	for _, g := range cleanGutters {
		bands = append(bands, colBand{X0: cur, X1: g - 0.003})
		cur = g + 0.003
	}
	bands = append(bands, colBand{X0: cur, X1: x1})
	return bands
}

// detectVerticalColumnGuttersInBand projects body-sized glyphs within [y0..y1] onto 500 horizontal bins
// to locate vertical whitespace gutters separating newspaper columns.
func detectVerticalColumnGuttersInBand(glyphs []models.GlyphItem, medianFont, y0, y1 float64) []float64 {
	const bins = 500
	counts := make([]int, bins)
	bodyCount := 0
	for _, g := range glyphs {
		if g.Y+g.Height < y0 || g.Y > y1 {
			continue
		}
		if g.FontSize >= medianFont*1.22 || g.Width > 0.30 {
			continue
		}
		bodyCount++
		b0 := int(math.Max(0, math.Floor(g.X*bins)))
		b1 := int(math.Min(bins-1, math.Ceil((g.X+g.Width)*bins)))
		for b := b0; b <= b1; b++ {
			counts[b]++
		}
	}
	if bodyCount < 4 {
		return nil
	}

	leftBin, rightBin := 0, bins-1
	for leftBin < bins && counts[leftBin] == 0 {
		leftBin++
	}
	for rightBin > leftBin && counts[rightBin] == 0 {
		rightBin--
	}
	if rightBin-leftBin < 80 {
		return nil
	}

	var gutters []float64
	inGap := false
	gapStart := 0
	for b := leftBin + 28; b <= rightBin-28; b++ {
		isGapBin := counts[b] == 0 || (bodyCount >= 10 && counts[b] <= 1)
		if isGapBin {
			if !inGap {
				inGap = true
				gapStart = b
			}
		} else if inGap {
			gapWidth := b - gapStart
			if gapWidth >= 2 && gapWidth <= 20 {
				center := (float64(gapStart+b) / 2.0) / float64(bins)
				if len(gutters) == 0 || center-gutters[len(gutters)-1] >= 0.078 {
					gutters = append(gutters, center)
				}
			}
			inGap = false
		}
	}
	return gutters
}

func buildColumnBands(glyphs []models.GlyphItem, gutters []float64) []colBand {
	return buildColumnBandsInYBand(glyphs, gutters, 0.0, 1.0)
}

func buildColumnBandsInYBand(glyphs []models.GlyphItem, gutters []float64, y0, y1 float64) []colBand {
	minX, maxX := 0.96, 0.04
	matched := 0
	for _, g := range glyphs {
		if g.Y+g.Height < y0 || g.Y > y1 {
			continue
		}
		matched++
		if g.X < minX {
			minX = g.X
		}
		if g.X+g.Width > maxX {
			maxX = g.X + g.Width
		}
	}
	if matched == 0 || maxX <= minX {
		minX, maxX = 0.04, 0.96
	}
	if len(gutters) == 0 {
		return []colBand{{X0: minX, X1: maxX}}
	}
	bands := make([]colBand, 0, len(gutters)+1)
	cur := minX
	for _, g := range gutters {
		if g > cur+0.075 && g < maxX-0.075 {
			bands = append(bands, colBand{X0: cur, X1: g - 0.003})
			cur = g + 0.003
		}
	}
	bands = append(bands, colBand{X0: cur, X1: maxX})
	return bands
}

// invadesActiveUpperColumn prevents a lower headline from snapping outward into an adjacent column
// where an earlier upper story is actively flowing both above and below y without an intervening HRule.
func invadesActiveUpperColumn(
	selfIdx int,
	x0, x1, y float64,
	headlines []textLine,
	upperTerrs []headTerritory,
	bodyLines []textLine,
	hRules []models.NormalizedRect,
) bool {
	if x1-x0 <= 0.008 {
		return false
	}
	for k := 0; k < len(upperTerrs) && k < selfIdx; k++ {
		uh := headlines[k]
		if uh.Y+uh.Height >= y-0.012 {
			continue
		}
		ut := upperTerrs[k]
		if horizOverlap(x0, x1, ut.x0, ut.x1) < (x1-x0)*0.50 {
			continue
		}
		// Check if an HRule already terminated the upper story in [x0..x1] above y
		terminatedByRule := false
		for _, hr := range hRules {
			if hr.Y > uh.Y+uh.Height*0.5 && hr.Y <= y+0.005 && horizOverlap(x0, x1, hr.X, hr.X+hr.Width) >= (x1-x0)*0.55 {
				terminatedByRule = true
				break
			}
		}
		if terminatedByRule {
			continue
		}
		hasAbove, hasBelow := false, false
		for _, bl := range bodyLines {
			cx := bl.X + bl.Width/2
			if cx < x0-0.005 || cx > x1+0.005 {
				continue
			}
			if bl.Y >= math.Max(uh.Y, y-0.09) && bl.Y <= y+0.002 {
				hasAbove = true
			}
			if bl.Y > y+0.006 && bl.Y <= y+0.11 {
				hasBelow = true
			}
			if hasAbove && hasBelow {
				return true
			}
		}
	}
	return false
}

func mergeIntoLinesWithBarriers(
	glyphs []models.GlyphItem,
	medianFont float64,
	gutters []float64,
	vRules []models.NormalizedRect,
	obstacles []models.NormalizedRect,
) []textLine {
	// Combine explicit VRules with left/right vertical walls of enclosed container boxes,
	// and detect local Y-band column gutters so mid-page grid changes still block cross-column line fusion.
	effectiveVRules := make([]models.NormalizedRect, 0, len(vRules)+len(obstacles)*2)
	effectiveVRules = append(effectiveVRules, vRules...)
	for _, ob := range obstacles {
		if ob.Height >= 0.04 {
			effectiveVRules = append(effectiveVRules,
				models.NormalizedRect{X: ob.X, Y: ob.Y, Width: 0.002, Height: ob.Height},
				models.NormalizedRect{X: ob.X + ob.Width, Y: ob.Y, Width: 0.002, Height: ob.Height},
			)
		}
	}
	bandSlices := [][2]float64{
		{0.00, 0.18}, {0.14, 0.32}, {0.28, 0.46}, {0.42, 0.60},
		{0.56, 0.74}, {0.70, 0.88}, {0.82, 1.00},
	}
	bandGutters := make([][]float64, len(bandSlices))
	for bi, br := range bandSlices {
		bg := detectVerticalColumnGuttersInBand(glyphs, medianFont, br[0], br[1])
		if len(bg) == 0 {
			bg = gutters
		}
		bandGutters[bi] = bg
	}

	cp := append([]models.GlyphItem(nil), glyphs...)
	sort.Slice(cp, func(i, j int) bool {
		if math.Abs(cp[i].Y-cp[j].Y) > math.Min(cp[i].Height, cp[j].Height)*0.52 {
			return cp[i].Y < cp[j].Y
		}
		return cp[i].X < cp[j].X
	})

	var lines []textLine
	for _, g := range cp {
		if len(lines) == 0 {
			lines = append(lines, textLine{
				Text: g.Text, X: g.X, Y: g.Y, Width: g.Width, Height: g.Height, FontSize: g.FontSize,
			})
			continue
		}
		last := &lines[len(lines)-1]
		sameBaseline := math.Abs(g.Y-last.Y) <= math.Max(g.Height, last.Height)*0.55
		fontRatio := math.Max(g.FontSize, last.FontSize) / math.Max(1.0, math.Min(g.FontSize, last.FontSize))
		// Prevent a large headline from fusing horizontally with a 12pt body line at the same Y in the neighboring column!
		compatibleFont := fontRatio <= 1.22

		isHead := g.FontSize >= medianFont*1.22 && last.FontSize >= medianFont*1.22
		lastRight := last.X + last.Width
		gapX := g.X - lastRight

		// Check vertical barriers (VRules, ContainerBoxes, and local Y-band Column Gutters)
		crossesBarrier := false
		if crossesVRuleX(lastRight-0.003, g.X+0.003, math.Min(last.Y, g.Y), math.Max(last.Y+last.Height, g.Y+g.Height), effectiveVRules) {
			crossesBarrier = true
		}
		if !crossesBarrier && overlapsObstacleAtY(lastRight, g.X, last.Y, last.Y+last.Height, obstacles) {
			crossesBarrier = true
		}
		if !crossesBarrier {
			leftEdge := last.X + last.Width*0.88
			rightEdge := g.X + g.Width*0.12
			activeGutters := gutters
			midY := (last.Y + g.Y) / 2
			for bi, br := range bandSlices {
				if midY >= br[0] && midY <= br[1] && len(bandGutters[bi]) > 0 {
					activeGutters = bandGutters[bi]
					break
				}
			}
			for _, gut := range activeGutters {
				if gut > leftEdge && gut < rightEdge {
					// For headlines, only merge across a column gutter when the span literally touches/continues (<0.9% gap),
					// NEVER across a >=1.1% inter-story gutter (like Page 4 Y=0.027 gap=0.015 or Page 3 Y=0.415 gap=0.017)!
					if !isHead || gapX >= 0.0085 {
						crossesBarrier = true
						break
					}
				}
			}
		}

		maxGap := math.Min(0.022, math.Max(0.014, last.Height*1.85))
		if isHead {
			maxGap = math.Min(0.022, math.Max(0.012, last.Height*0.85))
		}

		if sameBaseline && compatibleFont && !crossesBarrier && gapX >= -0.012 && gapX <= maxGap {
			sep := " "
			if gapX < 0.0020 || strings.HasSuffix(last.Text, "-") || (gapX < 0.0028 && isKannadaBoundary(last.Text, g.Text)) {
				sep = ""
			}
			last.Text += sep + g.Text
			right := math.Max(last.X+last.Width, g.X+g.Width)
			bottom := math.Max(last.Y+last.Height, g.Y+g.Height)
			last.X = math.Min(last.X, g.X)
			last.Y = math.Min(last.Y, g.Y)
			last.Width = right - last.X
			last.Height = bottom - last.Y
			if g.FontSize > last.FontSize {
				last.FontSize = g.FontSize
			}
		} else {
			lines = append(lines, textLine{
				Text: g.Text, X: g.X, Y: g.Y, Width: g.Width, Height: g.Height, FontSize: g.FontSize,
			})
		}
	}
	return lines
}

// mergeStackedHeadlinesWithBarriers combines multi-deck / 2-line headlines belonging to the same story
// while respecting horizontal/vertical divider rules and container boxes.
func mergeStackedHeadlinesWithBarriers(
	raw []textLine,
	hRules []models.NormalizedRect,
	vRules []models.NormalizedRect,
	obstacles []models.NormalizedRect,
) []textLine {
	sort.Slice(raw, func(i, j int) bool {
		if math.Abs(raw[i].Y-raw[j].Y) > 0.006 {
			return raw[i].Y < raw[j].Y
		}
		return raw[i].X < raw[j].X
	})

	used := make([]bool, len(raw))
	var out []textLine
	for i := 0; i < len(raw); i++ {
		if used[i] {
			continue
		}
		used[i] = true
		cur := raw[i]
		changed := true
		for changed {
			changed = false
			for j := i + 1; j < len(raw); j++ {
				if used[j] {
					continue
				}
				cand := raw[j]
				vGap := cand.Y - (cur.Y + cur.Height)
				if vGap < -0.005 || vGap > math.Max(cur.Height*1.25, 0.020) {
					continue
				}
				overlap := math.Min(cur.X+cur.Width, cand.X+cand.Width) - math.Max(cur.X, cand.X)
				minW := math.Min(cur.Width, cand.Width)
				fontRatio := math.Max(cur.FontSize, cand.FontSize) / math.Max(1.0, math.Min(cur.FontSize, cand.FontSize))

				maxRatio := 1.65
				if overlap >= minW*0.65 && vGap <= 0.018 {
					maxRatio = 2.60 // allow eyebrow kickers, subheads, and centered bylines attached to main headlines
				}
				if overlap < minW*0.50 || fontRatio > maxRatio {
					continue
				}
				// Never stack across a horizontal divider rule!
				crossedHRule := false
				for _, hr := range hRules {
					if hr.Y >= cur.Y+cur.Height*0.5 && hr.Y <= cand.Y+cand.Height*0.3 &&
						horizOverlap(cur.X, cur.X+cur.Width, hr.X, hr.X+hr.Width) > minW*0.3 {
						crossedHRule = true
						break
					}
				}
				if crossedHRule {
					continue
				}
				// Never merge a narrow 1-col headline deck with a wide 3-col headline deck that crosses a VRule
				nx0 := math.Min(cur.X, cand.X)
				nx1 := math.Max(cur.X+cur.Width, cand.X+cand.Width)
				if crossesVRuleX(nx0+0.01, nx1-0.01, cur.Y, cand.Y+cand.Height, vRules) &&
					math.Max(cur.Width, cand.Width)/math.Max(0.01, minW) > 2.2 {
					continue
				}
				if overlapsObstacleAtY(nx0, nx1, cur.Y+cur.Height, cand.Y, obstacles) {
					continue
				}

				used[j] = true
				cur.Text += " " + cand.Text
				bottom := math.Max(cur.Y+cur.Height, cand.Y+cand.Height)
				cur.X = nx0
				cur.Y = math.Min(cur.Y, cand.Y)
				cur.Width = nx1 - nx0
				cur.Height = bottom - cur.Y
				if cand.FontSize > cur.FontSize {
					cur.FontSize = cand.FontSize
				}
				changed = true
			}
		}
		out = append(out, cur)
	}
	return out
}

func crossesVRuleX(x0, x1, y0, y1 float64, vRules []models.NormalizedRect) bool {
	if x1 <= x0 {
		return false
	}
	for _, vr := range vRules {
		vx := vr.X + vr.Width/2
		if vx > x0 && vx < x1 && vr.Y < y1 && vr.Y+vr.Height > y0 {
			return true
		}
	}
	return false
}

func overlapsPeerHeadline(selfIdx int, x0, x1, y float64, headlines []textLine) bool {
	for k, other := range headlines {
		if k == selfIdx {
			continue
		}
		if math.Abs(other.Y-y) <= 0.055 {
			if horizOverlap(x0, x1, other.X, other.X+other.Width) > 0.004 {
				return true
			}
		}
	}
	return false
}

// coalesceNonOverlappingMultiBoxSections collapses a multi-box story into 1 single crisp rectangle
// (matching reference ePaper studio behavior) whenever its outer bounding box does not intrude on
// another story's territory, keeping 2 boxes only for genuine L-shaped wraparounds.
func coalesceNonOverlappingMultiBoxSections(sections []models.Section) {
	for i := range sections {
		boxes := sections[i].Boxes
		if len(boxes) <= 1 {
			continue
		}
		minX, minY, maxR, maxB := 1.0, 1.0, 0.0, 0.0
		for _, b := range boxes {
			minX = math.Min(minX, b.X)
			minY = math.Min(minY, b.Y)
			maxR = math.Max(maxR, b.X+b.Width)
			maxB = math.Max(maxB, b.Y+b.Height)
		}
		unionIntrudes := false
		for j := range sections {
			if j == i {
				continue
			}
			for _, ob := range sections[j].Boxes {
				if ob.PageNumber != boxes[0].PageNumber {
					continue
				}
				ox := horizOverlap(minX, maxR, ob.X, ob.X+ob.Width)
				oy := horizOverlap(minY, maxB, ob.Y, ob.Y+ob.Height)
				if ox > 0.010 && oy > 0.010 {
					unionIntrudes = true
					break
				}
			}
			if unionIntrudes {
				break
			}
		}
		if !unionIntrudes {
			first := boxes[0]
			first.X = round4(minX)
			first.Y = round4(minY)
			first.Width = round4(maxR - minX)
			first.Height = round4(maxB - minY)
			first.ReadingOrder = 1
			sections[i].Boxes = []models.SectionBox{first}
		}
	}
}

// deconflictSectionBoxes resolves any shared-border padding overlaps or slight boundary intrusions
// across all sections on a page so pairwise overlap is strictly 0.0000 and hovering any point
// highlights at most ONE crisp story box.
func deconflictSectionBoxes(sections []models.Section) {
	const gap = 0.0006

	// First ensure multi-boxes belonging to the SAME L-shaped section don't overlap each other
	for i := range sections {
		bxs := sections[i].Boxes
		for a := 0; a < len(bxs); a++ {
			for b := a + 1; b < len(bxs); b++ {
				if bxs[a].PageNumber != bxs[b].PageNumber {
					continue
				}
				separateBoxPair(&bxs[a], &bxs[b], gap)
			}
		}
	}

	// Run 2 deterministic passes across inter-section box pairs
	for pass := 0; pass < 2; pass++ {
		for i := 0; i < len(sections); i++ {
			for bi := 0; bi < len(sections[i].Boxes); bi++ {
				for j := i + 1; j < len(sections); j++ {
					for bj := 0; bj < len(sections[j].Boxes); bj++ {
						if sections[i].Boxes[bi].PageNumber != sections[j].Boxes[bj].PageNumber {
							continue
						}
						separateBoxPair(&sections[i].Boxes[bi], &sections[j].Boxes[bj], gap)
					}
				}
			}
		}
	}
}

func separateBoxPair(a, b *models.SectionBox, gap float64) {
	ox := horizOverlap(a.X, a.X+a.Width, b.X, b.X+b.Width)
	oy := horizOverlap(a.Y, a.Y+a.Height, b.Y, b.Y+b.Height)
	if ox <= 0.0001 || oy <= 0.0001 {
		return
	}

	penX := ox / math.Max(0.01, math.Min(a.Width, b.Width))
	penY := oy / math.Max(0.01, math.Min(a.Height, b.Height))

	// Primarily vertical neighbors (one stacked above the other)
	if penY < penX || (math.Abs(a.Y-b.Y) > 0.018 && ox >= math.Min(a.Width, b.Width)*0.65 && penY < 0.85) {
		top, bot := a, b
		if a.Y > b.Y || (math.Abs(a.Y-b.Y) <= 0.004 && a.Y+a.Height > b.Y+b.Height) {
			top, bot = b, a
		}
		if oy <= 0.012 && bot.Y > top.Y+0.015 {
			midY := ((top.Y + top.Height) + bot.Y) / 2.0
			newTopH := math.Max(0.012, midY-gap-top.Y)
			botBottom := bot.Y + bot.Height
			newBotY := math.Min(botBottom-0.012, midY+gap)
			top.Height = round4(newTopH)
			bot.Y = round4(newBotY)
			bot.Height = round4(math.Max(0.012, botBottom-newBotY))
			return
		}
		if bot.Y > top.Y+0.015 {
			// Preserve lower story's headline top; trim upper box right above it
			top.Height = round4(math.Max(0.012, bot.Y-gap*2-top.Y))
			return
		}
	}

	// Primarily horizontal neighbors (side-by-side columns)
	if penX <= penY && math.Abs(a.X-b.X) > 0.012 && penX < 0.85 {
		left, right := a, b
		if a.X > b.X {
			left, right = b, a
		}
		if ox <= 0.015 && right.X > left.X+0.015 {
			midX := ((left.X + left.Width) + right.X) / 2.0
			newLeftW := math.Max(0.012, midX-gap-left.X)
			rightEdge := right.X + right.Width
			newRightX := math.Min(rightEdge-0.012, midX+gap)
			left.Width = round4(newLeftW)
			right.X = round4(newRightX)
			right.Width = round4(math.Max(0.012, rightEdge-newRightX))
			return
		}
		if right.X > left.X+0.015 {
			left.Width = round4(math.Max(0.012, right.X-gap*2-left.X))
			return
		}
	}

	// Fallback for corner intrusion or inset box: trim the larger box along whichever side preserves maximum area
	big, small := a, b
	if a.Width*a.Height < b.Width*b.Height {
		big, small = b, a
	}
	bx0, by0, bx1, by1 := big.X, big.Y, big.X+big.Width, big.Y+big.Height
	sx0, sy0, sx1, sy1 := small.X, small.Y, small.X+small.Width, small.Y+small.Height

	type candRect struct {
		x0, y0, x1, y1, area float64
	}
	var cands []candRect
	if sy0-gap*2-by0 >= 0.015 {
		h := sy0 - gap*2 - by0
		cands = append(cands, candRect{bx0, by0, bx1, by0 + h, (bx1 - bx0) * h})
	}
	if by1-(sy1+gap*2) >= 0.015 {
		ny := sy1 + gap*2
		cands = append(cands, candRect{bx0, ny, bx1, by1, (bx1 - bx0) * (by1 - ny)})
	}
	if sx0-gap*2-bx0 >= 0.015 {
		w := sx0 - gap*2 - bx0
		cands = append(cands, candRect{bx0, by0, bx0 + w, by1, w * (by1 - by0)})
	}
	if bx1-(sx1+gap*2) >= 0.015 {
		nx := sx1 + gap*2
		cands = append(cands, candRect{nx, by0, bx1, by1, (bx1 - nx) * (by1 - by0)})
	}
	if len(cands) > 0 {
		best := cands[0]
		for _, c := range cands[1:] {
			if c.area > best.area {
				best = c
			}
		}
		big.X = round4(best.x0)
		big.Y = round4(best.y0)
		big.Width = round4(best.x1 - best.x0)
		big.Height = round4(best.y1 - best.y0)
	}
}

func round4(v float64) float64 {
	return math.Round(clamp01(v)*10000) / 10000
}

func overlapsObstacleAtY(x0, x1, y0, y1 float64, obstacles []models.NormalizedRect) bool {
	if x1 <= x0 {
		return false
	}
	for _, ob := range obstacles {
		if horizOverlap(x0, x1, ob.X, ob.X+ob.Width) > 0.004 &&
			math.Min(y1, ob.Y+ob.Height)-math.Max(y0, ob.Y) > 0.002 {
			return true
		}
	}
	return false
}

func horizOverlap(a0, a1, b0, b1 float64) float64 {
	return math.Max(0, math.Min(a1, b1)-math.Max(a0, b0))
}

func rectHorizontalOverlapRatio(a0, a1, b0, b1 float64) float64 {
	ov := horizOverlap(a0, a1, b0, b1)
	w := math.Max(0.001, a1-a0)
	return ov / w
}

func rectIoU(a, b models.NormalizedRect) float64 {
	ix := horizOverlap(a.X, a.X+a.Width, b.X, b.X+b.Width)
	iy := horizOverlap(a.Y, a.Y+a.Height, b.Y, b.Y+b.Height)
	inter := ix * iy
	if inter <= 0 {
		return 0
	}
	union := a.Width*a.Height + b.Width*b.Height - inter
	if union <= 0 {
		return 0
	}
	return inter / union
}

func sortSectionsVisualOrder(sections []models.Section) {
	sort.SliceStable(sections, func(i, j int) bool {
		var yi, xi, yj, xj float64 = 1, 1, 1, 1
		if len(sections[i].Boxes) > 0 {
			yi, xi = sections[i].Boxes[0].Y, sections[i].Boxes[0].X
		}
		if len(sections[j].Boxes) > 0 {
			yj, xj = sections[j].Boxes[0].Y, sections[j].Boxes[0].X
		}
		if math.Abs(yi-yj) > 0.035 {
			return yi < yj
		}
		return xi < xj
	})
}

func sanitizeRects(in []models.NormalizedRect) []models.NormalizedRect {
	if len(in) == 0 {
		return nil
	}
	out := make([]models.NormalizedRect, 0, len(in))
	for _, r := range in {
		if r.Width <= 0 || r.Height <= 0 {
			continue
		}
		x0 := clamp01(r.X)
		y0 := clamp01(r.Y)
		x1 := clamp01(r.X + r.Width)
		y1 := clamp01(r.Y + r.Height)
		if x1 > x0 && y1 > y0 {
			out = append(out, models.NormalizedRect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0})
		}
	}
	return out
}

func computeGlyphMedianFont(glyphs []models.GlyphItem) float64 {
	if len(glyphs) == 0 {
		return 12.0
	}
	sizes := make([]float64, len(glyphs))
	for i, g := range glyphs {
		sizes[i] = g.FontSize
	}
	sort.Float64s(sizes)
	return sizes[len(sizes)/2]
}

type textBlock struct {
	Lines  []textLine
	X      float64
	Y      float64
	Width  float64
	Height float64
}

func (b textBlock) Text() string {
	parts := make([]string, 0, len(b.Lines))
	for _, l := range b.Lines {
		if t := strings.TrimSpace(l.Text); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n")
}

func groupBodyLines(lines []textLine) []textBlock {
	blocks := make([]textBlock, 0, len(lines))
	for _, l := range lines {
		blocks = append(blocks, textBlock{
			Lines: []textLine{l}, X: l.X, Y: l.Y, Width: l.Width, Height: l.Height,
		})
	}
	return blocks
}

func sanitizeGlyphs(in []models.GlyphItem) []models.GlyphItem {
	out := make([]models.GlyphItem, 0, len(in))
	for _, g := range in {
		t := strings.TrimSpace(g.Text)
		if t == "" || g.Width <= 0 || g.Height <= 0 {
			continue
		}
		g.X = clamp01(g.X)
		g.Y = clamp01(g.Y)
		g.Width = math.Min(1-g.X, math.Max(0.002, g.Width))
		g.Height = math.Min(1-g.Y, math.Max(0.002, g.Height))
		if g.FontSize <= 0 {
			g.FontSize = g.Height * 1000
		}
		out = append(out, g)
	}
	return out
}

func buildSectionsFromXYCut(pageID string, pageNumber int, blocks []textBlock, legacyIndic bool) []models.Section {
	clusters := recursiveXYCut(blocks, 0)
	sections := make([]models.Section, 0, len(clusters))
	for i, cl := range clusters {
		if len(cl) == 0 {
			continue
		}
		sort.Slice(cl, func(a, b int) bool {
			if math.Abs(cl[a].Y-cl[b].Y) > 0.02 {
				return cl[a].Y < cl[b].Y
			}
			return cl[a].X < cl[b].X
		})
		var full []string
		minX, minY, maxR, maxB := 1.0, 1.0, 0.0, 0.0
		for _, b := range cl {
			if t := NormalizeArticleText(b.Text(), legacyIndic); t != "" {
				full = append(full, t)
			}
			minX = math.Min(minX, b.X)
			minY = math.Min(minY, b.Y)
			maxR = math.Max(maxR, b.X+b.Width)
			maxB = math.Max(maxB, b.Y+b.Height)
		}
		joined := strings.Join(full, "\n\n")
		if joined == "" {
			continue
		}
		firstLine := strings.SplitN(joined, "\n", 2)[0]
		headline := Summarize(firstLine, 80)
		slugBase := fmt.Sprintf("p%d-section-%d", pageNumber, i+1)
		sections = append(sections, models.Section{
			PrimaryPageID: pageID,
			PageNumber:    pageNumber,
			Slug:          fmt.Sprintf("p%d-%s", pageNumber, MakeSlug(headline, slugBase)),
			Headline:      headline,
			Category:      InferCategory(headline, joined),
			BodyUnicode:   joined,
			Summary:       Summarize(joined, 200),
			Boxes: []models.SectionBox{
				padBox(models.SectionBox{
					PageID:       pageID,
					PageNumber:   pageNumber,
					X:            minX,
					Y:            minY,
					Width:        maxR - minX,
					Height:       maxB - minY,
					BoxRole:      "article",
					ReadingOrder: 1,
				}, 0.005),
			},
		})
	}
	return sections
}

func recursiveXYCut(blocks []textBlock, depth int) [][]textBlock {
	if len(blocks) <= 1 || depth >= 4 {
		return [][]textBlock{blocks}
	}
	sort.Slice(blocks, func(i, j int) bool { return blocks[i].Y < blocks[j].Y })
	maxEnd := blocks[0].Y + blocks[0].Height
	for i := 1; i < len(blocks); i++ {
		if blocks[i].Y-maxEnd > 0.028 {
			left := append([]textBlock(nil), blocks[:i]...)
			right := append([]textBlock(nil), blocks[i:]...)
			return append(recursiveXYCut(left, depth+1), recursiveXYCut(right, depth+1)...)
		}
		if blocks[i].Y+blocks[i].Height > maxEnd {
			maxEnd = blocks[i].Y + blocks[i].Height
		}
	}

	sort.Slice(blocks, func(i, j int) bool { return blocks[i].X < blocks[j].X })
	maxRight := blocks[0].X + blocks[0].Width
	for i := 1; i < len(blocks); i++ {
		if blocks[i].X-maxRight > 0.024 {
			left := append([]textBlock(nil), blocks[:i]...)
			right := append([]textBlock(nil), blocks[i:]...)
			return append(recursiveXYCut(left, depth+1), recursiveXYCut(right, depth+1)...)
		}
		if blocks[i].X+blocks[i].Width > maxRight {
			maxRight = blocks[i].X + blocks[i].Width
		}
	}
	return [][]textBlock{blocks}
}

func segmentImageFallback(pageID string, pageNumber int, img image.Image) []models.Section {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w < 100 || h < 100 {
		return nil
	}

	const gw, gh = 200, 260
	grid := make([][]bool, gh)
	for gy := 0; gy < gh; gy++ {
		grid[gy] = make([]bool, gw)
		py := bounds.Min.Y + (gy*h)/gh
		for gx := 0; gx < gw; gx++ {
			px := bounds.Min.X + (gx*w)/gw
			c := color.GrayModel.Convert(img.At(px, py)).(color.Gray)
			if c.Y < 210 {
				grid[gy][gx] = true
			}
		}
	}

	type rect struct{ x0, y0, x1, y1 int }
	startY := 0
	if pageNumber == 1 {
		startY = int(math.Round(float64(gh) * 0.09))
	}
	regions := splitInkGrid(grid, rect{4, startY, gw - 4, gh - 4}, 0)

	var sections []models.Section
	idx := 1
	for _, r := range regions {
		rw := float64(r.x1-r.x0) / float64(gw)
		rh := float64(r.y1-r.y0) / float64(gh)
		if rw < 0.12 || rh < 0.08 {
			continue
		}
		headline := fmt.Sprintf("Page %d — News Section %d", pageNumber, idx)
		sections = append(sections, models.Section{
			PrimaryPageID: pageID,
			PageNumber:    pageNumber,
			Slug:          fmt.Sprintf("p%d-section-%d", pageNumber, idx),
			Headline:      headline,
			Category:      "Top News",
			BodyUnicode:   headline + " (Visual scan clip — edit text in Studio if desired.)",
			Summary:       fmt.Sprintf("Interactive newspaper clipping from Page %d.", pageNumber),
			Boxes: []models.SectionBox{
				padBox(models.SectionBox{
					PageID:       pageID,
					PageNumber:   pageNumber,
					X:            float64(r.x0) / float64(gw),
					Y:            float64(r.y0) / float64(gh),
					Width:        rw,
					Height:       rh,
					BoxRole:      "article",
					ReadingOrder: 1,
				}, 0.005),
			},
		})
		idx++
	}
	return sections
}

func splitInkGrid(grid [][]bool, r struct{ x0, y0, x1, y1 int }, depth int) []struct{ x0, y0, x1, y1 int } {
	type rect = struct{ x0, y0, x1, y1 int }
	if depth >= 3 || (r.x1-r.x0) < 35 || (r.y1-r.y0) < 35 {
		return []rect{r}
	}
	emptyRun := 0
	for y := r.y0 + 18; y < r.y1-18; y++ {
		ink := 0
		for x := r.x0; x < r.x1; x++ {
			if grid[y][x] {
				ink++
			}
		}
		if float64(ink)/float64(r.x1-r.x0) < 0.02 {
			emptyRun++
			if emptyRun >= 5 {
				mid := y - emptyRun/2
				return append(splitInkGrid(grid, rect{r.x0, r.y0, r.x1, mid}, depth+1),
					splitInkGrid(grid, rect{r.x0, mid, r.x1, r.y1}, depth+1)...)
			}
		} else {
			emptyRun = 0
		}
	}
	emptyRun = 0
	for x := r.x0 + 25; x < r.x1-25; x++ {
		ink := 0
		for y := r.y0; y < r.y1; y++ {
			if grid[y][x] {
				ink++
			}
		}
		if float64(ink)/float64(r.y1-r.y0) < 0.025 {
			emptyRun++
			if emptyRun >= 4 {
				mid := x - emptyRun/2
				return append(splitInkGrid(grid, rect{r.x0, r.y0, mid, r.y1}, depth+1),
					splitInkGrid(grid, rect{mid, r.y0, r.x1, r.y1}, depth+1)...)
			}
		} else {
			emptyRun = 0
		}
	}
	return []rect{r}
}

func padBox(b models.SectionBox, pad float64) models.SectionBox {
	x0 := clamp01(b.X - pad)
	y0 := clamp01(b.Y - pad)
	x1 := clamp01(b.X + b.Width + pad)
	y1 := clamp01(b.Y + b.Height + pad)
	b.X = math.Round(x0*10000) / 10000
	b.Y = math.Round(y0*10000) / 10000
	b.Width = math.Round(math.Max(0.01, x1-x0)*10000) / 10000
	b.Height = math.Round(math.Max(0.01, y1-y0)*10000) / 10000
	return b
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// absorbEyebrowKickers attaches isolated 1-line kicker/eyebrow labels sitting directly above a headline
// (with blank space or rule above them, never continuing from an upper paragraph) so sub-1.22x kickers merge into their story.
func absorbEyebrowKickers(headlines *[]textLine, bodyLines *[]textLine, hRules []models.NormalizedRect) {
	if headlines == nil || bodyLines == nil || len(*headlines) == 0 || len(*bodyLines) == 0 {
		return
	}
	absorbed := make([]bool, len(*bodyLines))
	for hi := range *headlines {
		h := &(*headlines)[hi]
		for bi, bl := range *bodyLines {
			if absorbed[bi] {
				continue
			}
			txt := strings.TrimSpace(bl.Text)
			if txt == "" || len([]rune(txt)) > 90 || bl.Width > h.Width*1.15 || bl.FontSize >= h.FontSize*0.95 {
				continue
			}
			vGap := h.Y - (bl.Y + bl.Height)
			if vGap < -0.004 || vGap > 0.016 {
				continue
			}
			minW := math.Min(bl.Width, h.Width)
			if horizOverlap(bl.X, bl.X+bl.Width, h.X, h.X+h.Width) < minW*0.60 {
				continue
			}
			crossedHR := false
			for _, hr := range hRules {
				if hr.Y >= bl.Y+bl.Height*0.5 && hr.Y <= h.Y+h.Height*0.3 &&
					horizOverlap(bl.X, bl.X+bl.Width, hr.X, hr.X+hr.Width) > minW*0.3 {
					crossedHR = true
					break
				}
			}
			if crossedHR {
				continue
			}
			// Must be isolated from any body line above it (not the trailing line of an upper story)
			hasUpperBody := false
			for bj, other := range *bodyLines {
				if bj == bi || absorbed[bj] {
					continue
				}
				if horizOverlap(bl.X, bl.X+bl.Width, other.X, other.X+other.Width) < minW*0.40 {
					continue
				}
				upGap := bl.Y - (other.Y + other.Height)
				if upGap >= -0.004 && upGap <= math.Max(bl.Height*1.5, 0.022) {
					hasUpperBody = true
					break
				}
			}
			if hasUpperBody {
				continue
			}
			absorbed[bi] = true
			h.Text = txt + " " + h.Text
			nx0 := math.Min(h.X, bl.X)
			nx1 := math.Max(h.X+h.Width, bl.X+bl.Width)
			bottom := math.Max(h.Y+h.Height, bl.Y+bl.Height)
			h.X = nx0
			h.Y = math.Min(h.Y, bl.Y)
			h.Width = nx1 - nx0
			h.Height = bottom - h.Y
		}
	}
	remaining := make([]textLine, 0, len(*bodyLines))
	for bi, bl := range *bodyLines {
		if !absorbed[bi] {
			remaining = append(remaining, bl)
		}
	}
	*bodyLines = remaining
}

// isPhotoCaptionLine detects bold/callout captions or short pull-quotes directly beneath a story photograph
// so they remain body text inside the parent story instead of splitting the article into bogus sub-sections.
func isPhotoCaptionLine(ln textLine, photos []models.NormalizedRect, hRules []models.NormalizedRect, medianFont float64) bool {
	if ln.FontSize >= medianFont*1.55 || len([]rune(strings.TrimSpace(ln.Text))) > 110 {
		return false
	}
	cx := ln.X + ln.Width/2
	for _, ph := range photos {
		if ph.Width < 0.07 || ph.Height < 0.04 {
			continue
		}
		if cx < ph.X-0.02 || cx > ph.X+ph.Width+0.02 {
			continue
		}
		if horizOverlap(ln.X, ln.X+ln.Width, ph.X-0.015, ph.X+ph.Width+0.015) < ln.Width*0.60 {
			continue
		}
		if ln.Y < ph.Y+ph.Height-0.006 || ln.Y > ph.Y+ph.Height+0.070 {
			continue
		}
		// Never swallow a genuine headline that sits below a horizontal section divider beneath the photo.
		crossedHR := false
		for _, hr := range hRules {
			if hr.Y >= ph.Y+ph.Height-0.002 && hr.Y <= ln.Y+0.002 &&
				horizOverlap(ln.X, ln.X+ln.Width, hr.X, hr.X+hr.Width) > ln.Width*0.45 {
				crossedHR = true
				break
			}
		}
		if !crossedHR && ln.Width <= ph.Width*1.18 {
			return true
		}
	}
	return false
}

func isKannadaBoundary(prevText, nextText string) bool {
	prevRunes := []rune(strings.TrimSpace(prevText))
	nextRunes := []rune(strings.TrimSpace(nextText))
	if len(prevRunes) == 0 || len(nextRunes) == 0 {
		return false
	}
	p := prevRunes[len(prevRunes)-1]
	n := nextRunes[0]
	return p >= 0x0C80 && p <= 0x0CFF && n >= 0x0C80 && n <= 0x0CFF
}

// assembleColumnParagraphs preserves true paragraph boundaries (\n\n) while joining soft-wrapped narrow
// column lines (\n) so NormalizeArticleText reflows prose to full reader width without losing paragraph structure.
func assembleColumnParagraphs(colLines []textLine, legacyIndic bool) string {
	if len(colLines) == 0 {
		return ""
	}
	minX := 1.0
	maxRight := 0.0
	var steps []float64
	for i, l := range colLines {
		if l.X < minX {
			minX = l.X
		}
		if l.X+l.Width > maxRight {
			maxRight = l.X + l.Width
		}
		if i > 0 {
			step := l.Y - colLines[i-1].Y
			if step > 0.004 && step < 0.08 {
				steps = append(steps, step)
			}
		}
	}
	colWidth := math.Max(0.08, maxRight-minX)
	medStep := colLines[0].Height * 1.45
	if len(steps) > 0 {
		sort.Float64s(steps)
		medStep = steps[len(steps)/2]
	}

	var sb strings.Builder
	sb.WriteString(colLines[0].Text)
	for i := 1; i < len(colLines); i++ {
		prev := colLines[i-1]
		curr := colLines[i]
		prevTrim := strings.TrimSpace(prev.Text)
		step := curr.Y - prev.Y
		vGap := curr.Y - (prev.Y + prev.Height)

		isParaBreak := false
		if medStep > 0 && step > medStep*1.42 && vGap > prev.Height*0.45 {
			isParaBreak = true
		} else if endsSentencePunct(prevTrim) && prev.Width < colWidth*0.78 {
			isParaBreak = true
		} else if curr.X-minX > 0.012 && curr.Width > colWidth*0.45 && curr.Width < colWidth*0.92 {
			isParaBreak = true
		}

		if isParaBreak {
			sb.WriteString("\n\n")
		} else {
			sb.WriteByte('\n')
		}
		sb.WriteString(curr.Text)
	}
	return NormalizeArticleText(sb.String(), legacyIndic)
}

func endsSentencePunct(s string) bool {
	for _, suf := range []string{".", "?", "!", "।", ".”", ".\"", ".”", "?’", "!’"} {
		if strings.HasSuffix(s, suf) {
			return true
		}
	}
	return false
}

func mergeOrphanedHeadlineSections(sections []models.Section, legacyIndic bool) []models.Section {
	if len(sections) < 2 {
		return sections
	}
	drop := make([]bool, len(sections))
	for i := range sections {
		if len(sections[i].Boxes) == 0 {
			continue
		}
		head := strings.TrimSpace(sections[i].Headline)
		body := strings.TrimSpace(sections[i].BodyUnicode)
		if head == "" || body != head {
			continue
		}
		ax0, ay0, ax1, ay1 := 1.0, 1.0, 0.0, 0.0
		for _, b := range sections[i].Boxes {
			ax0 = math.Min(ax0, b.X)
			ay0 = math.Min(ay0, b.Y)
			ax1 = math.Max(ax1, b.X+b.Width)
			ay1 = math.Max(ay1, b.Y+b.Height)
		}
		bestJ := -1
		bestDist := 0.035
		for j := range sections {
			if i == j || drop[j] || len(sections[j].Boxes) == 0 {
				continue
			}
			bx0, by0, bx1 := 1.0, 1.0, 0.0
			for _, b := range sections[j].Boxes {
				bx0 = math.Min(bx0, b.X)
				by0 = math.Min(by0, b.Y)
				bx1 = math.Max(bx1, b.X+b.Width)
			}
			vDist := by0 - ay1
			if by0 >= ay0+0.005 && vDist >= -0.008 && vDist <= bestDist &&
				rectHorizontalOverlapRatio(ax0, ax1, bx0, bx1) >= 0.72 {
				bestDist = vDist
				bestJ = j
			}
		}
		if bestJ >= 0 {
			drop[i] = true
			sections[bestJ].Headline = strings.TrimSpace(head + " " + sections[bestJ].Headline)
			sections[bestJ].Category = InferCategory(sections[bestJ].Headline, sections[bestJ].BodyUnicode)
			sections[bestJ].Slug = fmt.Sprintf("p%d-%s", sections[bestJ].PageNumber, MakeSlug(sections[bestJ].Headline, fmt.Sprintf("p%d-story-%d", sections[bestJ].PageNumber, bestJ+1)))
			sections[bestJ].Boxes = append(sections[bestJ].Boxes, sections[i].Boxes...)
		}
	}
	out := make([]models.Section, 0, len(sections))
	for i, s := range sections {
		if !drop[i] {
			out = append(out, s)
		}
	}
	return out
}

func filterJunkMetadataSections(sections []models.Section) []models.Section {
	out := make([]models.Section, 0, len(sections))
	for _, sec := range sections {
		if len(sec.Boxes) == 0 {
			continue
		}
		area := 0.0
		for _, b := range sec.Boxes {
			area += b.Width * b.Height
		}
		head := strings.TrimSpace(sec.Headline)
		body := strings.TrimSpace(sec.BodyUnicode)
		if area < 0.008 && len([]rune(head)) < 12 && head == body {
			continue
		}
		out = append(out, sec)
	}
	return out
}
