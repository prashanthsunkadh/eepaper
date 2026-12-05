package pdf_test

import (
	"image"
	"image/color"
	"os"
	"strings"
	"testing"

	"eepaper/internal/models"
	"eepaper/internal/pdf"
)

func TestAutoSectionPageMultiColumnAndFallback(t *testing.T) {
	// Simulate 3-column broadsheet grid (Col1: 0.06..0.33, Col2: 0.36..0.63, Col3: 0.68..0.94)
	glyphs := []models.GlyphItem{
		{Text: "Quantum Metro Signalling Cuts Delays by Half", X: 0.06, Y: 0.14, Width: 0.57, Height: 0.04, FontSize: 26},
		{Text: "Engineers completed overnight trials across twelve stations-", X: 0.06, Y: 0.20, Width: 0.27, Height: 0.018, FontSize: 11},
		{Text: "operating trains ninety seconds apart.", X: 0.06, Y: 0.23, Width: 0.27, Height: 0.018, FontSize: 11},
		{Text: "Trackside sensors performed with zero faults.", X: 0.06, Y: 0.26, Width: 0.27, Height: 0.018, FontSize: 11},
		{Text: "System rollout finishes before monsoon.", X: 0.06, Y: 0.29, Width: 0.27, Height: 0.018, FontSize: 11},
		// Photo hole in Col 1 between Y=0.31 and Y=0.50, followed by caption at Y=0.52!
		{Text: "Caption below embedded photo in Column 1.", X: 0.06, Y: 0.52, Width: 0.27, Height: 0.018, FontSize: 11},

		{Text: "Commuters praised smoother platform boarding", X: 0.36, Y: 0.20, Width: 0.27, Height: 0.018, FontSize: 11},
		{Text: "during morning rush hour.", X: 0.36, Y: 0.23, Width: 0.27, Height: 0.018, FontSize: 11},
		{Text: "Suburban rail links also join next phase.", X: 0.36, Y: 0.26, Width: 0.27, Height: 0.018, FontSize: 11},
		{Text: "Fares remain unchanged across all zones.", X: 0.36, Y: 0.52, Width: 0.27, Height: 0.018, FontSize: 11},

		{Text: "Gold Reserves Climb in Q3", X: 0.68, Y: 0.14, Width: 0.26, Height: 0.035, FontSize: 22},
		{Text: "Central bank data showed strong inflows.", X: 0.68, Y: 0.20, Width: 0.26, Height: 0.018, FontSize: 11},
		{Text: "Analysts expect steady currency support.", X: 0.68, Y: 0.23, Width: 0.26, Height: 0.018, FontSize: 11},
		{Text: "Exports rose nine percent in October.", X: 0.68, Y: 0.26, Width: 0.26, Height: 0.018, FontSize: 11},
		{Text: "Manufacturing PMI hit an eight-month high.", X: 0.68, Y: 0.29, Width: 0.26, Height: 0.018, FontSize: 11},
		{Text: "Rural demand supported quarterly growth.", X: 0.68, Y: 0.32, Width: 0.26, Height: 0.018, FontSize: 11},
		{Text: "Treasury yields eased six basis points.", X: 0.68, Y: 0.35, Width: 0.26, Height: 0.018, FontSize: 11},
	}

	secs := pdf.AutoSectionPage("page-1", 1, glyphs, nil, true)
	if len(secs) != 2 {
		t.Fatalf("expected 2 distinct stories (2-col lead + right sidebar), got %d", len(secs))
	}
	if len(secs[0].Boxes) != 1 {
		t.Fatalf("expected 2-column rectangular story + photo to coalesce into 1 clean box, got %d", len(secs[0].Boxes))
	}
	if secs[0].Boxes[0].X+secs[0].Boxes[0].Width > 0.66 {
		t.Fatalf("expected Story 1 box not to bleed into Col 3 (0.68), got right edge %.3f", secs[0].Boxes[0].X+secs[0].Boxes[0].Width)
	}
	if !strings.Contains(secs[0].BodyUnicode, "stationsoperating") {
		t.Fatalf("expected hyphenation cleanup across line breaks, got: %s", secs[0].BodyUnicode)
	}

	// Test scanned/curved-font image fallback (zero glyphs)
	scanImg := image.NewRGBA(image.Rect(0, 0, 600, 800))
	for y := 0; y < 800; y++ {
		for x := 0; x < 600; x++ {
			scanImg.Set(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	for y := 120; y < 340; y++ {
		for x := 40; x < 560; x++ {
			scanImg.Set(x, y, color.RGBA{20, 20, 20, 255})
		}
	}
	for y := 440; y < 700; y++ {
		for x := 40; x < 560; x++ {
			scanImg.Set(x, y, color.RGBA{20, 20, 20, 255})
		}
	}

	fallbackSecs := pdf.AutoSectionPage("page-scan", 1, nil, scanImg, true)
	if len(fallbackSecs) < 2 {
		t.Fatalf("expected pixel-projection fallback to segment >=2 visual blocks on scanned page, got %d", len(fallbackSecs))
	}
}

func TestNudiToUnicodeKolaraPathrikeAndKerningRepairs(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{
			in:   "ªÀÄ£ÉUÀ½UÉ £ÀÄVÎzÀ ªÀÄ¼É ¤ÃgÀÄ",
			want: "ಮನೆಗಳಿಗೆ ನುಗ್ಗಿದ ಮಳೆ ನೀರು",
		},
		{
			// Subscript 'ø' Ru-matra from Page 2 ("ಪರಿಷ್ಕೃತ ಆಯ್ಕೆ ಪಟ್ಟಿ ಪ್ರಕಟ")
			in:   "¥ÀjμÀÌøvÀ DAiÉÄÌ ¥ÀnÖ ¥ÀæPÀl",
			want: "ಪರಿಷ್ಕೃತ ಆಯ್ಕೆ ಪಟ್ಟಿ ಪ್ರಕಟ",
		},
		{
			// Arkavattu 'ð' on halant 'ï' ("ಕೋರ್ಟ್", "ಮಾರ್ಚ್")
			in:   "ªÀiÁZïð-2025gÉÆ¼ÀUÉ PÉÆÃmïð",
			want: "ಮಾರ್ಚ್-2025ರೊಳಗೆ ಕೋರ್ಟ್",
		},
		{
			// Justified PDF kerning spaces before dependent markers & reversed aspirate/matra pairs (Page 2)
			in:   "EA¢£ À M¼ÀÄßr ¥ÄÀl ¨ÀUsªÀ AÀv£À ÉÆq£À É",
			want: "ಇಂದಿನ ಒಳ್ನುಡಿ ಪುಟ ಭಗವಂತನೊಡನೆ",
		},
		{
			// Line-wrapped vattakshara ("ಸೂಕ್ಷ್ಮ")
			in:   "¸ÀÆPÀ\nëä ¥ÉÇÃμÀPÁA±ÀUÀ¼À «vÀgÀuÉ",
			want: "ಸೂಕ್ಷ್ಮ ಪೋಷಕಾಂಶಗಳ ವಿತರಣೆ",
		},
		{
			in:   "¥ÀÄl-4 Kolara PatriKe, Kannada Daily",
			want: "ಪುಟ-4 Kolara PatriKe, Kannada Daily",
		},
	}

	for _, tc := range cases {
		got := pdf.NormalizeArticleText(tc.in, true)
		if got != tc.want {
			t.Errorf("Nudi conversion mismatch:\n  in:   %q\n  got:  %q\n  want: %q", tc.in, got, tc.want)
		}
	}

	// Verify false-positive "[Technology]" match from "ai" inside "rain"/"said"/Kannada story is eliminated
	cat := pdf.InferCategory("ಕಟ್ಟಡ ಕುಸಿದ ಸ್ಥಳಕ್ಕೆ ಸಿದ್ದರಾಮಯ್ಯ ಭೇಟಿ", "ಮೃತರ ಕುಟುಂಬಕ್ಕೆ ತಲಾ 5 ಲಕ್ಷ ಪರಿಹಾರ ಘೋಷಣೆ ಮುಖ್ಯಮಂತ್ರಿ")
	if cat == "Technology" {
		t.Fatalf("expected building-collapse CM visit story NOT to be classified as Technology, got %s", cat)
	}
}

func TestKolaraPatrikePage4EmpiricalLayout(t *testing.T) {
	// Reproduces the exact empirical geometry of Kolara Patrike Page 4:
	// - Running header at Y=0.011 ("¥ÀÄl-4 Kolara Patrike, RNI 27430/75...")
	// - Two side-by-side top headlines at Y=0.027..0.028 separated by a 1.5% column gutter (0.246 -> 0.261)
	// - Mid-page 2-col story ("ಕಟ್ಟಡ ಕುಸಿದ ಸ್ಥಳಕ್ಕೆ ಸಿದ್ದರಾಮಯ್ಯ ಭೇಟಿ") at X=0.261..0.730, Y=0.187 with photo at [0.262, 0.249, 0.232, 0.089]
	// - Col 4 story ("ಬೀದಿ ನಾಯಿಗಳ ಬಾಲಕ") at X=0.757..0.982, Y=0.193 above a boxed Court Notice FillBox [0.755, 0.656, 0.230, 0.321]
	// - Bottom imprint below full-width HRule at Y=0.979
	glyphs := []models.GlyphItem{
		// Running header at Y=0.011 (must be stripped)
		{Text: "¥ÀÄl-4 Kolara Patrike, Kannada Daily, Kolar RNI 27430/75 Reg.No.KA/SK/KLR-388/2024-26", X: 0.026, Y: 0.011, Width: 0.93, Height: 0.012, FontSize: 15.6},

		// Top-Left Col 1 Headline at Y=0.027 (was previously wiped out by 0.058 cutoff!)
		{Text: "£ÀUÀgÀ¸À¨sÉ ªÁå¦ÛAiÀÄ°è ªÀÄvÉÛ", X: 0.015, Y: 0.027, Width: 0.231, Height: 0.018, FontSize: 25.7},
		{Text: "§ÄV¯ÉzÀÝ PÀ¸ÀzÀ gÁ²UÀ¼ÀÄ", X: 0.023, Y: 0.048, Width: 0.216, Height: 0.018, FontSize: 25.7},

		// Top-Right Cols 2-4 Headline at Y=0.028 across 1.5% gutter (must NOT merge with Col 1!)
		{Text: "UÁæªÀÄ DqÀ½vÀ C¢üPÁj ºÀÄzÉÝAiÀÄ ¸ÀàzsÁðvÀäPÀ ¥ÀjÃPÉë ªÀåªÀ¹ÜvÀªÁV £ÀqÉ¸À®Ä PÀæªÀÄ ªÀ»¹-ªÀÄAUÀ¼Á", X: 0.261, Y: 0.028, Width: 0.724, Height: 0.019, FontSize: 27.1},

		// Body lines establishing the 4-column grid: [0.015..0.245], [0.261..0.491], [0.507..0.731], [0.755..0.985]
		{Text: "aAvÁªÀÄtÂ £ÀUÀgÀzÀ°è ªÀÄ£ÉªÀÄ£É PÀ¸À", X: 0.015, Y: 0.08, Width: 0.230, Height: 0.01, FontSize: 12},
		{Text: "¸ÀAUÀæºÀuÉ ªÀiÁr «¯ÉÃªÁj ªÀiÁqÀÄªÀ°è", X: 0.015, Y: 0.12, Width: 0.230, Height: 0.01, FontSize: 12},
		{Text: "CªÀgÀ ¸ÁÜ£ÀPÉÌ ªÀUÁðªÀuÉAiÀiÁV §AzÀ", X: 0.015, Y: 0.19, Width: 0.230, Height: 0.01, FontSize: 12}, // Same Y as Siddaramaiah headline!
		{Text: "£ÀUÀgÀ¸À¨sÉAiÀÄ°è ¥Àj¸ÀgÀ C©üAiÀÄAvÀgÀgÁV", X: 0.015, Y: 0.30, Width: 0.230, Height: 0.01, FontSize: 12},
		{Text: "¸ÀÄzsÁPÀgï gÀªÀgÀÄ £ÀUÀgÀ¸À¨sÉAiÀÄ", X: 0.015, Y: 0.45, Width: 0.230, Height: 0.01, FontSize: 12},

		{Text: "PÉÆÃ¯ÁgÀ PÀ£ÁðlPÀ ¥ÀjÃPÁë", X: 0.261, Y: 0.07, Width: 0.175, Height: 0.01, FontSize: 12},
		{Text: "¥Áæ¢üPÁgÀ¢AzÀ PÀAzÁAiÀÄ E¯ÁSÉAiÀÄ°è", X: 0.261, Y: 0.11, Width: 0.175, Height: 0.01, FontSize: 12},
		{Text: "¥ÀjÃPÁëyðUÀ¼À §zÀ®Ä ¨ÉÃgÉAiÀÄªÀgÀÄ", X: 0.448, Y: 0.13, Width: 0.280, Height: 0.01, FontSize: 12},
		{Text: "¥ÀjÃPÉëUÀ¼ÀÄ ¸ÀÄUÀªÀÄªÁV dgÀÄUÀ®Ä", X: 0.755, Y: 0.08, Width: 0.230, Height: 0.01, FontSize: 12},
		{Text: "««zsÀ E¯ÁSÉAiÀÄ C¢üPÁjUÀ¼ÀÄ ºÁdjzÀÝgÀÄ.", X: 0.755, Y: 0.16, Width: 0.230, Height: 0.01, FontSize: 12},

		// Mid-Page Cols 2-3 Story ("ಕಟ್ಟಡ ಕುಸಿದ ಸ್ಥಳಕ್ಕೆ ಸಿದ್ದರಾಮಯ್ಯ ಭೇಟಿ")
		{Text: "PÀlÖqÀ PÀÄ¹zÀ ¸ÀÜ¼ÀPÉÌ ¹zÀÝgÁªÀÄAiÀÄå ¨sÉÃn", X: 0.261, Y: 0.187, Width: 0.469, Height: 0.025, FontSize: 37.1},
		{Text: "ªÀÄÈvÀgÀ PÀÄlÄA§PÉÌ vÀ¯Á 5 ®PÀë ¥ÀjºÁgÀ WÉÆÃμÀuÉ", X: 0.261, Y: 0.219, Width: 0.470, Height: 0.019, FontSize: 27.8},
		{Text: "¨ÉAUÀ¼ÀÆgÀÄ- ¨Á§Ä ¸Á¥Á¼ÀåzÀ°è PÀÄ¹zÀ", X: 0.261, Y: 0.35, Width: 0.230, Height: 0.01, FontSize: 12},
		{Text: "CªÀjUÉ ¸ÀÆa¹zÀgÀÄ PÁ«ÄðPÀ E¯ÁSÉ¬ÄAzÀ", X: 0.507, Y: 0.26, Width: 0.224, Height: 0.01, FontSize: 12},
		{Text: "¤ÃqÀÄªÀAvÉ ¸ÀÆZÀ£É ¤ÃrzÀgÀÄ.", X: 0.507, Y: 0.39, Width: 0.224, Height: 0.01, FontSize: 12},

		// Col 4 Story ("ಬೀದಿ ನಾಯಿಗಳ ಬಾಲಕ")
		{Text: "©Ã¢ £Á¬ÄUÀ¼À ¨Á®PÀ", X: 0.765, Y: 0.193, Width: 0.208, Height: 0.018, FontSize: 26.0},
		{Text: "¥ÁæuÁ¥ÁAiÀÄ¢AzÀ ¥ÁgÀÄ", X: 0.757, Y: 0.210, Width: 0.225, Height: 0.018, FontSize: 26.0},
		{Text: "ªÀiÁ®ÆgÀÄ C24: ¥ÀlÖtzÀ ªÀÄÄRå gÀ¸ÉÛUÀ¼ÀÄ", X: 0.755, Y: 0.33, Width: 0.230, Height: 0.01, FontSize: 12},
		{Text: "C£ÀÄPÀÆ® PÀ°à¹PÉÆqÀÄªÀgÉÃ JAzÀÄ PÁzÀÄ.", X: 0.755, Y: 0.62, Width: 0.230, Height: 0.01, FontSize: 12},

		// Court Public Notice inside FillBox [0.755, 0.656, 0.230, 0.321] with 12pt header
		{Text: "ªÀiÁ£Àå 1£ÉÃ C¥ÀgÀ ¹«¯ï £ÁåAiÀiÁ¢üÃ±ÀgÀ", X: 0.765, Y: 0.665, Width: 0.210, Height: 0.011, FontSize: 12},
		{Text: "£ÁåAiÀiÁ®AiÀÄ, PÉÆÃ¯ÁgÀ", X: 0.785, Y: 0.680, Width: 0.170, Height: 0.011, FontSize: 12},
		{Text: "¸ÁªÀðd¤PÀ ¥ÀæPÀluÉ", X: 0.818, Y: 0.772, Width: 0.104, Height: 0.012, FontSize: 14.9},
		{Text: "CfðzÁgÀgÀÄ UËgÀªÀÄä PÉÆÃA ¯ÉÃmï PÀÈµÀÚ¥Àà", X: 0.762, Y: 0.820, Width: 0.215, Height: 0.01, FontSize: 11},

		// Bottom legal imprint below HRule y=0.979 (must be excluded)
		{Text: "¸ÀA¥ÁzÀPÀ: ¸ÀÄºÁ¸ï ¥ÀæºÁèzï gÁªï, ¥ÀæPÁ±ÀPÀ, ªÀÄÄzÀæPÀ: PÉÆÃ¯ÁgÀ", X: 0.04, Y: 0.983, Width: 0.90, Height: 0.01, FontSize: 11},
	}

	// Simulate scanline-tiled photo strips for Siddaramaiah photo [0.262, 0.249, 0.232, 0.089]
	layout := models.PageLayoutHints{
		Photos: []models.NormalizedRect{
			{X: 0.262, Y: 0.249, Width: 0.232, Height: 0.045},
			{X: 0.262, Y: 0.294, Width: 0.232, Height: 0.044},
			{X: 0.753, Y: 0.238, Width: 0.233, Height: 0.077},
		},
		Boxes: []models.NormalizedRect{
			{X: 0.755, Y: 0.656, Width: 0.230, Height: 0.321}, // Court notice container box
			{X: 0.262, Y: 0.249, Width: 0.230, Height: 0.089}, // Photo frame border (must NOT become a separate section!)
		},
		HRules: []models.NormalizedRect{
			{X: 0.030, Y: 0.979, Width: 0.940, Height: 0.002},
		},
	}

	secs := pdf.AutoSectionPageWithLayout("p4", 4, glyphs, layout, nil, true)
	if len(secs) != 5 {
		var heads []string
		for _, s := range secs {
			heads = append(heads, s.Headline)
		}
		t.Fatalf("expected 5 clean sections on Page 4 (Col1 top, Col2-4 top, Siddaramaiah, Stray Dogs, Court Notice), got %d: %v", len(secs), heads)
	}

	// Verify Siddaramaiah story stayed strictly inside Cols 2-3 (0.25..0.74) with 1 crisp box enclosing its photo!
	var sidda *models.Section
	var dogStory *models.Section
	for i := range secs {
		if strings.Contains(secs[i].Headline, "ಸಿದ್ದರಾಮಯ್ಯ") {
			sidda = &secs[i]
		}
		if strings.Contains(secs[i].Headline, "ಬೀದಿ ನಾಯಿಗಳ") {
			dogStory = &secs[i]
		}
		if strings.Contains(secs[i].BodyUnicode, "ಸುಹಾಸ್ ಪ್ರಹ್ಲಾದ್") {
			t.Fatalf("expected bottom imprint below HRule y=0.979 to be excluded, but found in %q", secs[i].Headline)
		}
	}
	if sidda == nil {
		t.Fatal("missing Siddaramaiah section")
	}
	if len(sidda.Boxes) != 1 {
		t.Fatalf("expected Siddaramaiah story + photo to have 1 crisp box (not 14 fragmented boxes!), got %d", len(sidda.Boxes))
	}
	if sidda.Boxes[0].X < 0.24 || sidda.Boxes[0].X+sidda.Boxes[0].Width > 0.75 {
		t.Fatalf("expected Siddaramaiah box X within Cols 2-3 [0.24..0.75], got [%.3f..%.3f]", sidda.Boxes[0].X, sidda.Boxes[0].X+sidda.Boxes[0].Width)
	}
	if dogStory == nil {
		t.Fatal("missing Col 4 stray dogs story")
	}
	if dogStory.Boxes[0].Y+dogStory.Boxes[0].Height > 0.66 {
		t.Fatalf("expected Col 4 story to stop cleanly above Court Notice box (0.656), got bottom %.3f", dogStory.Boxes[0].Y+dogStory.Boxes[0].Height)
	}
}

func TestRealKolaraPatrikeSamplePDFEndToEnd(t *testing.T) {
	samplePDF := strings.TrimSpace(os.Getenv("EEPAPER_SAMPLE_PDF"))
	if samplePDF == "" {
		t.Skip("set EEPAPER_SAMPLE_PDF=/path/to/sample.pdf to run real PDF end-to-end test")
	}
	if _, err := os.Stat(samplePDF); err != nil {
		t.Skip("sample PDF not present in test environment")
	}

	outDir := t.TempDir()
	pages, err := pdf.ProcessPDFFileHeadless(t.Context(), samplePDF, outDir)
	if err != nil {
		t.Fatalf("ProcessPDFFileHeadless failed on Kolara Patrike PDF: %v", err)
	}
	if len(pages) != 4 {
		t.Fatalf("expected 4 pages in Kolara Patrike sample PDF, got %d", len(pages))
	}

	totalSecs := 0
	for _, p := range pages {
		if p.ImageFile == "" || p.ThumbFile == "" {
			t.Fatalf("page %d missing rendered image or thumb", p.PageNumber)
		}
		secs := pdf.AutoSectionPageWithLayout("real-p", p.PageNumber, p.Glyphs, p.Layout, nil, true)
		if len(secs) < 5 {
			t.Fatalf("expected >=5 stories on Page %d of Kolara Patrike, got %d", p.PageNumber, len(secs))
		}
		totalSecs += len(secs)
		for si, s := range secs {
			t.Logf("Pg %d [%s] (%d box): %s", p.PageNumber, s.Category, len(s.Boxes), s.Headline)
			if pdf.IsLikelyNudi(s.Headline) {
				t.Errorf("Pg %d headline still contains unconverted Nudi ASCII: %s", p.PageNumber, s.Headline)
			}
			if len(s.Boxes) > 2 {
				t.Errorf("Pg %d story %q fragmented into %d boxes (expected <=2 crisp boxes)", p.PageNumber, s.Headline, len(s.Boxes))
			}

			// Verify key empirical column territories don't bleed into adjacent stories
			if p.PageNumber == 1 && strings.Contains(s.Headline, "ತೆರೆದ ಮನೆ") {
				if s.Boxes[0].X < 0.72 {
					t.Errorf("Pg 1 'ತೆರೆದ ಮನೆ' bled left into Cols 2-3: got X=%.4f (want >=0.72)", s.Boxes[0].X)
				}
			}
			if p.PageNumber == 2 && strings.Contains(s.Headline, "ಬಿಸಿಯೂಟ ನೌಕರರ") {
				right := s.Boxes[0].X + s.Boxes[0].Width
				if right > 0.868 {
					t.Errorf("Pg 2 'ಬಿಸಿಯೂಟ ನೌಕರರ' bled right into Col 6: got X1=%.4f (want <=0.868)", right)
				}
			}
			if p.PageNumber == 4 && strings.Contains(s.Headline, "ಬ್ರ್ಯಾಂಡ್ ಬೆಂಗಳೂರು") {
				right := s.Boxes[0].X + s.Boxes[0].Width
				if right > 0.75 {
					t.Errorf("Pg 4 'ಬ್ರ್ಯಾಂಡ್ ಬೆಂಗಳೂರು' bled right into Col 4: got X1=%.4f (want <=0.75)", right)
				}
			}
			if p.PageNumber == 4 && strings.Contains(s.Headline, "ಬೀದಿ ನಾಯಿಗಳ") {
				bottom := s.Boxes[0].Y + s.Boxes[0].Height
				if bottom < 0.60 {
					t.Errorf("Pg 4 'ಬೀದಿ ನಾಯಿಗಳ' prematurely truncated at Y1=%.4f (want >=0.60)", bottom)
				}
			}

			// Strictly assert ZERO pairwise box overlap with every other story on the same page
			for sj := si + 1; sj < len(secs); sj++ {
				for _, ba := range s.Boxes {
					for _, bb := range secs[sj].Boxes {
						ox := min(ba.X+ba.Width, bb.X+bb.Width) - max(ba.X, bb.X)
						oy := min(ba.Y+ba.Height, bb.Y+bb.Height) - max(ba.Y, bb.Y)
						if ox > 0.0002 && oy > 0.0002 {
							t.Errorf("Pg %d overlap (%.4f x %.4f) between %q [%.3f..%.3f, %.3f..%.3f] and %q [%.3f..%.3f, %.3f..%.3f]",
								p.PageNumber, ox, oy,
								s.Headline, ba.X, ba.X+ba.Width, ba.Y, ba.Y+ba.Height,
								secs[sj].Headline, bb.X, bb.X+bb.Width, bb.Y, bb.Y+bb.Height)
						}
					}
				}
			}
		}
	}
	t.Logf("Kolara Patrike 4-page sample produced %d clean Unicode Kannada sections!", totalSecs)
}

func TestKolaraPatrikeDecEditionsRegressions(t *testing.T) {
	// 1. Page 1 two-row masthead metadata strip (ಸಂಪಾದಕ / ಸಂಪುಟ / ಸಂಚಿಕೆ / ಬೆಲೆ) must be excluded,
	//    and centered kicker + large headline + byline must merge while a photo caption stays body text.
	glyphs := []models.GlyphItem{
		// Row 1 & Row 2 Page 1 masthead metadata in Y=0.065..0.095
		{Text: "ಕೋಲಾರ ಮತ್ತು ಚಿಕ್ಕಬಳ್ಳಾಪುರ ಜಿಲ್ಲೆಗಳಿಂದ ಪ್ರಕಟಿತ", X: 0.04, Y: 0.068, Width: 0.40, Height: 0.012, FontSize: 10.5},
		{Text: "ಸಂಪಾದಕ: ಸುಹಾಸ್ ಪ್ರಹ್ಲಾದರಾವ್", X: 0.56, Y: 0.068, Width: 0.36, Height: 0.012, FontSize: 10.5},
		{Text: "ಸಂಪುಟ: 14", X: 0.04, Y: 0.086, Width: 0.14, Height: 0.011, FontSize: 10.0},
		{Text: "ಸಂಚಿಕೆ: 120", X: 0.36, Y: 0.086, Width: 0.14, Height: 0.011, FontSize: 10.0},
		{Text: "ಬೆಲೆ: ರೂ. 2", X: 0.78, Y: 0.086, Width: 0.14, Height: 0.011, FontSize: 10.0},

		// Story with eyebrow kicker + main headline + centered byline
		{Text: "ಸಂತೆಕಲ್ಲಹಳ್ಳಿ ಶಾಲೆಯಲ್ಲಿ", X: 0.12, Y: 0.160, Width: 0.30, Height: 0.015, FontSize: 14.0},
		{Text: "ಅಕ್ಷರ ಕಲಿಸಿದ ಶಿಕ್ಷಕರಿಗೆ ಸನ್ಮಾನ", X: 0.06, Y: 0.180, Width: 0.44, Height: 0.026, FontSize: 28.0},
		{Text: "ರಂಗಸ್ವಾಮಿ ಮೂಕನಹಳ್ಳಿ", X: 0.16, Y: 0.212, Width: 0.22, Height: 0.014, FontSize: 13.0},

		// Body column with soft-wrapped lines & sentence paragraph break
		{Text: "ಈ ಕಾರ್ಯಕ್ರಮವು", X: 0.06, Y: 0.250, Width: 0.16, Height: 0.011, FontSize: 10.0},
		{Text: "ಯಶಸ್ವಿಯಾಗಿ ನೆರವೇರಿತು", X: 0.06, Y: 0.270, Width: 0.17, Height: 0.011, FontSize: 10.0},
		{Text: "ಎಂದು ಆಯೋಜಕರು ತಿಳಿಸಿದರು.", X: 0.06, Y: 0.290, Width: 0.12, Height: 0.011, FontSize: 10.0},
		{Text: "ಗ್ರಾಮದ ಹಿರಿಯರು ಪಾಲ್ಗೊಂಡಿದ್ದರು.", X: 0.06, Y: 0.312, Width: 0.16, Height: 0.011, FontSize: 10.0},

		// Bold photo caption directly under the story photo (must stay body, not start a new story)
		{Text: "ಚೇಳೂರು ಗ್ರಾಮದಲ್ಲಿ ನಡೆದ ಸಮಾರಂಭದ ದೃಶ್ಯ", X: 0.27, Y: 0.398, Width: 0.20, Height: 0.014, FontSize: 13.5},
	}

	layout := models.PageLayoutHints{
		Photos: []models.NormalizedRect{
			{X: 0.26, Y: 0.245, Width: 0.22, Height: 0.145},
		},
	}

	secs := pdf.AutoSectionPageWithLayout("p1-reg", 1, glyphs, layout, nil, true)
	if len(secs) != 1 {
		for i, s := range secs {
			t.Logf("sec[%d]: %q (boxes=%v)", i, s.Headline, s.Boxes)
		}
		t.Fatalf("expected exactly 1 merged story (masthead stripped, kicker+headline+byline merged, caption kept in body), got %d", len(secs))
	}
	if !strings.Contains(secs[0].Headline, "ಸಂತೆಕಲ್ಲಹಳ್ಳಿ") || !strings.Contains(secs[0].Headline, "ಅಕ್ಷರ ಕಲಿಸಿದ") {
		t.Fatalf("expected kicker and headline merged, got %q", secs[0].Headline)
	}
	if !strings.Contains(secs[0].BodyUnicode, "ಈ ಕಾರ್ಯಕ್ರಮವು ಯಶಸ್ವಿಯಾಗಿ ನೆರವೇರಿತು ಎಂದು ಆಯೋಜಕರು ತಿಳಿಸಿದರು.") {
		t.Fatalf("expected wrapped print lines joined into full paragraph, got %q", secs[0].BodyUnicode)
	}
	if !strings.Contains(secs[0].BodyUnicode, "\n\nಗ್ರಾಮದ ಹಿರಿಯರು") {
		t.Fatalf("expected sentence-ending short line to preserve paragraph break, got %q", secs[0].BodyUnicode)
	}

	// 2. Mixed English+Kannada tokens and Kannada syllable kerning collapse in NormalizeArticleText / ConvertNudiToUnicode
	mixed := pdf.NormalizeArticleText("ಬಹುಧ್ರುವೀಯ (Multipolar) ಸ್ವ ರೂ ಪ ವ ನ್ನು ಪಡೆದಿತ್ತು. (Bipolar)ವಿಭಜನೆಯಾಗಿತ್ತು. (Unipolar)ವಿಶ್ವ ಕ್ರಮ ಬದಲಾಗಿದೆ.", true)
	if !strings.Contains(mixed, "(Bipolar)ವಿಭಜನೆಯಾಗಿತ್ತು.") || !strings.Contains(mixed, "(Unipolar)ವಿಶ್ವ") {
		t.Fatalf("mixed English+Kannada token corrupted by Nudi converter: %q", mixed)
	}
	if !strings.Contains(mixed, "ಸ್ವರೂಪವನ್ನು") {
		t.Fatalf("expected Kannada syllable kerning to collapse into ಸ್ವರೂಪವನ್ನು, got %q", mixed)
	}

	// 3. InferCategory must not misclassify geopolitics or general health stories as Agriculture
	if cat := pdf.InferCategory("ಹೊಸ ವಿಶ್ವ ವ್ಯವಸ್ಥೆಯ Fourth Pole", mixed); cat == "Agriculture" {
		t.Fatalf("expected geopolitical Fourth Pole story not to be Agriculture, got %q", cat)
	}
	if cat := pdf.InferCategory("ಮಕ್ಕಳಲ್ಲಿ ಕಣ್ಣಿನ ರೋಗ ತಪಾಸಣೆ", "ಶಾಲಾ ವಿದ್ಯಾರ್ಥಿಗಳಿಗೆ ಉಚಿತ ಆರೋಗ್ಯ ಶಿಬಿರ ನಡೆಯಿತು."); cat == "Agriculture" {
		t.Fatalf("expected human health story with 'ರೋಗ' not to be Agriculture, got %q", cat)
	}
	if cat := pdf.InferCategory("ಮಹಿಳಾ ಮೀಸಲಾತಿ ಮಸೂದೆ ಐತಿಹಾಸಿಕ ನಿರ್ಣಯ: ಸುರೇಶ್ ರಾಜು", "ಲೋಕಸಭೆ ಮತ್ತು ವಿಧಾನಸಭೆಗಳಲ್ಲಿ ಶೇ.33ರಷ್ಟು ಮಹಿಳಾ ಮೀಸಲಾತಿ ಎಂದು ಬಿಜೆಪಿ ರೈತ ಮೋರ್ಚಾ ಅಧ್ಯಕ್ಷರು ತಿಳಿಸಿದರು."); cat != "Politics" {
		t.Fatalf("expected parliamentary bill story mentioning 'ರೈತ ಮೋರ್ಚಾ' to be Politics, got %q", cat)
	}

	// 4. Dec 5 Page 1 partial-width masthead metadata rows (maxX-minX=0.525, large editor name above HRule) must be excluded
	p1Glyphs := []models.GlyphItem{
		{Text: "ಕೋಲಾರ ಮತ್ತು ಚಿಕ್ಕಬಳ್ಳಾಪುರ ಜಿಲ್ಲೆಗಳಿಂದ ಪ್ರಕಟಿತ", X: 0.105, Y: 0.105, Width: 0.255, Height: 0.012, FontSize: 11.5},
		{Text: "ಸಂಪಾದಕ: ಸುಹಾಸ್ ಪ್ರಹ್ಲಾದರಾವ್", X: 0.406, Y: 0.105, Width: 0.224, Height: 0.014, FontSize: 14.5},
		{Text: "ಪುಟಗಳು-4 RNI 27430/75 e-mail: kolarapatrike@gmail.com ಸಂಪುಟ: 52 ಸಂಚಿಕೆ: 206 ಶನಿವಾರ 05-12-2026 ಬೆಲೆ: 2-00", X: 0.105, Y: 0.123, Width: 0.785, Height: 0.011, FontSize: 10.0},
		{Text: "ಹೆಲ್ಮೆಟ್ ದಂಡ ಪ್ರಶ್ನಿಸಿದ ವಿದ್ಯಾರ್ಥಿಗೆ", X: 0.110, Y: 0.150, Width: 0.280, Height: 0.022, FontSize: 22.0},
		{Text: "ಮುಳಬಾಗಿಲು, ಡಿ. 4: ದಂಡ ವಿಧಿಸಿದ", X: 0.110, Y: 0.190, Width: 0.280, Height: 0.010, FontSize: 9.5},
		{Text: "ಕ್ರಮವನ್ನು ವಿದ್ಯಾರ್ಥಿ ಪ್ರಶ್ನಿಸಿದರು.", X: 0.110, Y: 0.205, Width: 0.280, Height: 0.010, FontSize: 9.5},
		{Text: "ಪೊಲೀಸರು ಕ್ರಮ ಕೈಗೊಂಡರು.", X: 0.110, Y: 0.220, Width: 0.280, Height: 0.010, FontSize: 9.5},
		{Text: "ಉದ್ಯಮಿಗಳ ತಾಳ್ಮೆ ಪರೀಕ್ಷಿಸಬೇಡಿ; ಡಿಸಿ ಎಚ್ಚರಿಕೆ", X: 0.410, Y: 0.150, Width: 0.470, Height: 0.024, FontSize: 24.0},
		{Text: "ವೇಮಗಲ್, ಡಿ. 4: ಕೈಗಾರಿಕಾ ಪ್ರದೇಶಗಳ", X: 0.410, Y: 0.195, Width: 0.470, Height: 0.010, FontSize: 9.5},
		{Text: "ಸಮಸ್ಯೆ ಬಗೆಹರಿಸಲು ಸೂಚನೆ ನೀಡಿದರು.", X: 0.410, Y: 0.210, Width: 0.470, Height: 0.010, FontSize: 9.5},
		{Text: "ಗುತ್ತಿಗೆದಾರರಿಗೆ ಎಚ್ಚರಿಕೆ ನೀಡಲಾಗಿದೆ.", X: 0.410, Y: 0.225, Width: 0.470, Height: 0.010, FontSize: 9.5},
	}
	p1Layout := models.PageLayoutHints{
		Photos: []models.NormalizedRect{{X: 0.02, Y: 0.01, Width: 0.96, Height: 0.092}},
		HRules: []models.NormalizedRect{{X: 0.105, Y: 0.140, Width: 0.79, Height: 0.002}},
	}
	p1Secs := pdf.AutoSectionPageWithLayout("p1-dec5", 1, p1Glyphs, p1Layout, nil, false)
	if len(p1Secs) != 2 {
		t.Fatalf("expected 2 stories on Dec 5 Page 1, got %d", len(p1Secs))
	}
	for _, s := range p1Secs {
		if strings.Contains(s.Headline, "ಸಂಪಾದಕ") || strings.Contains(s.Headline, "ಪ್ರಕಟಿತ") || strings.Contains(s.Headline, "ಸಂಚಿಕೆ") || strings.Contains(s.Headline, "ಶನಿವಾರ") {
			t.Fatalf("Page 1 masthead metadata leaked into story headline: %q", s.Headline)
		}
	}

	// 5. Dec 5 Page 2 8-column narrow gap isolation & 2-col (width 0.22) L-shaped story split
	p2Glyphs := []models.GlyphItem{
		// Cols 3-4 top story (x=0.405..0.625, width=0.220) with 2-line headline & longer left Col 3
		{Text: "ಡಿಸೆಂಬರ್ 12ರಂದು ರಾಷ್ಟ್ರೀಯ ಲೋಕ ಅದಾಲತ್:", X: 0.406, Y: 0.032, Width: 0.219, Height: 0.014, FontSize: 14.5},
		{Text: "ರಾಜಿಯ ಮೂಲಕ ಪ್ರಕರಣ ಇತ್ಯರ್ಥಕ್ಕೆ ಅವಕಾಶ", X: 0.406, Y: 0.052, Width: 0.219, Height: 0.015, FontSize: 15.5},
		{Text: "ವ್ಯಾಜ್ಯಪೂರ್ವ ಹಾಗೂ ನ್ಯಾಯಾಲಯದಲ್ಲಿ ಬಾಕಿ", X: 0.406, Y: 0.080, Width: 0.094, Height: 0.010, FontSize: 9.5},
		{Text: "ಸೆಪ್ಟೆಂಬರ್ 19ರಂದು ನಡೆದ ಅದಾಲತ್", X: 0.506, Y: 0.080, Width: 0.118, Height: 0.010, FontSize: 9.5},
		{Text: "ಇರುವ ಪ್ರಕರಣಗಳನ್ನು ರಾಜಿ ಮೂಲಕ", X: 0.406, Y: 0.230, Width: 0.094, Height: 0.010, FontSize: 9.5},
		{Text: "ಶೀಘ್ರವಾಗಿ ಇತ್ಯರ್ಥ ಪಡಿಸಬಹುದು.", X: 0.406, Y: 0.340, Width: 0.094, Height: 0.010, FontSize: 9.5},

		// Adjacent Col 5 (x=0.635..0.760) & Col 6 (x=0.770..0.895) separated by 0.010 gap (no cross-column bleed!)
		{Text: "ಮಹಿಳಾ ಜ್ಞಾನವಿಕಾಸ ಗೋಷ್ಠಿ", X: 0.635, Y: 0.034, Width: 0.125, Height: 0.014, FontSize: 15.0},
		{Text: "ಧರ್ಮಸ್ಥಳ ಗ್ರಾಮಾಭಿವೃದ್ದಿ ಯೋಜನೆ", X: 0.635, Y: 0.080, Width: 0.125, Height: 0.010, FontSize: 9.5},
		{Text: "ಬೆಂಗಳೂರು ಆಕಾಶವಾಣಿ", X: 0.770, Y: 0.034, Width: 0.125, Height: 0.014, FontSize: 15.0},
		{Text: "ಬೆಳಿಗ್ಗೆ 6-05 ಶುಭೋದಯ ಕಾರ್ಯಕ್ರಮ", X: 0.770, Y: 0.080, Width: 0.125, Height: 0.010, FontSize: 9.5},

		// Lower Cols 4-5 story starting at Y=0.208
		{Text: "ದಿವ್ಯಾಂಗರಿಗೆ ಸಮಾನ ಅವಕಾಶ", X: 0.506, Y: 0.208, Width: 0.254, Height: 0.018, FontSize: 18.0},
		{Text: "ಚಿಕ್ಕಬಳ್ಳಾಪುರ ಡಿ 4 ಸಮಾವೇಶ ನಡೆಯಿತು.", X: 0.506, Y: 0.250, Width: 0.254, Height: 0.010, FontSize: 9.5},
	}
	p2Secs := pdf.AutoSectionPageWithLayout("p2-dec5", 2, p2Glyphs, models.PageLayoutHints{}, nil, false)
	for _, s := range p2Secs {
		if strings.Contains(s.Headline, "ಮಹಿಳಾ ಜ್ಞಾನವಿಕಾಸ") && strings.Contains(s.BodyUnicode, "ಶುಭೋದಯ") {
			t.Fatalf("Col 5 story bled horizontally across narrow gutter into Col 6 radio schedule: %q", s.BodyUnicode)
		}
		if strings.Contains(s.Headline, "ಡಿಸೆಂಬರ್ 12") && strings.Contains(s.BodyUnicode, "ಗ್ರಾಮಾಭಿವೃದ್ದಿ") {
			t.Fatalf("Col 3-4 story bled horizontally into Col 5: %q", s.BodyUnicode)
		}
	}
}
