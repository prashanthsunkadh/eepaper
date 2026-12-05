package clipper

import (
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"eepaper/internal/models"

	qrcode "github.com/skip2/go-qrcode"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	_ "golang.org/x/image/webp"
)

var (
	fontOnce sync.Once
	ttBold   *opentype.Font
	ttReg    *opentype.Font
)

func initFonts() {
	fontOnce.Do(func() {
		ttBold, _ = opentype.Parse(gobold.TTF)
		ttReg, _ = opentype.Parse(goregular.TTF)
	})
}

func makeFace(bold bool, size float64) font.Face {
	initFonts()
	src := ttReg
	if bold {
		src = ttBold
	}
	face, _ := opentype.NewFace(src, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	return face
}

// Service generates and caches Branded WhatsApp Clippings and 1200x630 OpenGraph preview cards lazily on demand.
type Service struct {
	storageDir string
	mu         sync.Mutex
}

func NewService(storageDir string) *Service {
	_ = os.MkdirAll(filepath.Join(storageDir, "clips"), 0o755)
	return &Service{storageDir: storageDir}
}

func (s *Service) InvalidateSection(sectionID string) {
	_ = os.Remove(filepath.Join(s.storageDir, "clips", "clip_"+sectionID+".png"))
	_ = os.Remove(filepath.Join(s.storageDir, "clips", "og_"+sectionID+".jpg"))
}

// EnsureBrandedClip lazily renders and caches the high-res WhatsApp newspaper clipping PNG.
func (s *Service) EnsureBrandedClip(
	tenant models.Tenant,
	edition models.Edition,
	sec models.Section,
	pageDiskPath string,
	shareURL string,
) (string, error) {
	outPath := filepath.Join(s.storageDir, "clips", "clip_"+sec.ID+".png")
	if info, err := os.Stat(outPath); err == nil && info.Size() > 0 {
		return outPath, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if info, err := os.Stat(outPath); err == nil && info.Size() > 0 {
		return outPath, nil
	}

	cropped, err := cropSectionRegion(pageDiskPath, sec.Boxes, sec.PrimaryPageID)
	if err != nil {
		return "", err
	}

	canvas := composeBrandedClipImage(tenant, edition, sec.PageNumber, sec.Headline, sec.Category, shareURL, cropped)

	tmpPath := outPath + ".tmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		return "", err
	}
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(f, canvas); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	_ = f.Close()
	if err := os.Rename(tmpPath, outPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return outPath, nil
}

// RenderCustomCropPNG encodes a branded newspaper clipping + QR footer for any freehand page selection
// directly into dst without caching unbounded arbitrary rectangles on disk.
func (s *Service) RenderCustomCropPNG(
	dst io.Writer,
	tenant models.Tenant,
	edition models.Edition,
	pageNo int,
	pageDiskPath string,
	shareURL string,
	box models.SectionBox,
) error {
	cropped, err := cropSectionRegion(pageDiskPath, []models.SectionBox{box}, box.PageID)
	if err != nil {
		return err
	}
	headline := fmt.Sprintf("%s — Page %d Clipping", tenant.Name, pageNo)
	canvas := composeBrandedClipImage(tenant, edition, pageNo, headline, "Edition Clipping", shareURL, cropped)
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	return enc.Encode(dst, canvas)
}

func composeBrandedClipImage(
	tenant models.Tenant,
	edition models.Edition,
	pageNo int,
	headline, category, shareURL string,
	cropped image.Image,
) *image.RGBA {
	const targetMinW = 900
	cropBounds := cropped.Bounds()
	cw, ch := cropBounds.Dx(), cropBounds.Dy()
	if cw < targetMinW && cw > 0 {
		scale := float64(targetMinW) / float64(cw)
		if scale > 2.2 {
			scale = 2.2
		}
		nw, nh := int(float64(cw)*scale), int(float64(ch)*scale)
		scaled := image.NewRGBA(image.Rect(0, 0, nw, nh))
		draw.CatmullRom.Scale(scaled, scaled.Bounds(), cropped, cropBounds, draw.Over, nil)
		cropped = scaled
		cw, ch = nw, nh
	}
	if cw < 720 {
		cw = 720
	}

	headerH := 98
	footerH := 112
	if !tenant.Effective.ClipQRCode {
		footerH = 56
	}
	pad := 24
	totalW := cw + pad*2
	totalH := headerH + pad + ch + pad + footerH

	canvas := image.NewRGBA(image.Rect(0, 0, totalW, totalH))
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{color.RGBA{250, 249, 246, 255}}, image.Point{}, draw.Src)

	// 1. Masthead Header Banner
	brandCol := parseHexColor(tenant.MastheadBg, color.RGBA{17, 24, 39, 255})
	accentCol := parseHexColor(tenant.PrimaryColor, color.RGBA{185, 28, 28, 255})
	if tenant.Effective.WhatsAppShare {
		draw.Draw(canvas, image.Rect(0, 0, totalW, headerH-6), &image.Uniform{brandCol}, image.Point{}, draw.Src)
		draw.Draw(canvas, image.Rect(0, headerH-6, totalW, headerH), &image.Uniform{accentCol}, image.Point{}, draw.Src)

		titleFace := makeFace(true, 30)
		defer titleFace.Close()
		metaFace := makeFace(false, 15)
		defer metaFace.Close()

		drawText(canvas, strings.ToUpper(tenant.Name), pad, 44, titleFace, color.White)
		metaLine := fmt.Sprintf("%s  •  %s  •  Page %d", edition.Title, edition.EditionDate, pageNo)
		drawText(canvas, metaLine, pad, 74, metaFace, color.RGBA{209, 213, 219, 255})
	}

	// 2. Newspaper Clipping Body with Subtle Paper Shadow Border
	imgX := (totalW - cropped.Bounds().Dx()) / 2
	imgY := headerH + pad
	borderRect := image.Rect(imgX-2, imgY-2, imgX+cropped.Bounds().Dx()+2, imgY+cropped.Bounds().Dy()+2)
	draw.Draw(canvas, borderRect, &image.Uniform{color.RGBA{209, 213, 219, 255}}, image.Point{}, draw.Src)
	draw.Draw(canvas, image.Rect(imgX, imgY, imgX+cropped.Bounds().Dx(), imgY+cropped.Bounds().Dy()), cropped, cropped.Bounds().Min, draw.Src)

	// Optional Anti-Piracy Subtle Watermark (non-premultiplied NRGBA)
	if tenant.Effective.AntiPiracyWatermark {
		wmFace := makeFace(true, 18)
		defer wmFace.Close()
		wmText := fmt.Sprintf("© %s • %s", tenant.Name, edition.EditionDate)
		drawText(canvas, wmText, imgX+18, imgY+cropped.Bounds().Dy()-16, wmFace, color.NRGBA{100, 116, 139, 130})
	}

	// 3. Footer + Dynamic Scannable QR Code
	footerY := totalH - footerH
	draw.Draw(canvas, image.Rect(0, footerY, totalW, totalH), &image.Uniform{color.RGBA{243, 244, 246, 255}}, image.Point{}, draw.Src)
	draw.Draw(canvas, image.Rect(0, footerY, totalW, footerY+2), &image.Uniform{color.RGBA{229, 231, 235, 255}}, image.Point{}, draw.Src)

	footBold := makeFace(true, 16)
	defer footBold.Close()
	footSub := makeFace(false, 13)
	defer footSub.Close()

	footHeadline := asciiPrintableFallback(truncateRunes(headline, 62))
	if footHeadline == "Regional Edition Clipping" {
		footHeadline = fmt.Sprintf("%s • %s (Page %d)", tenant.Name, asciiPrintableFallback(category), pageNo)
	}
	drawText(canvas, footHeadline, pad, footerY+34, footBold, color.RGBA{17, 24, 39, 255})
	cta := "Scan QR or tap link to read full interactive edition online"
	if !tenant.Effective.ClipQRCode {
		cta = fmt.Sprintf("Published on %s • %s", tenant.Name, shareURL)
	}
	drawText(canvas, cta, pad, footerY+60, footSub, color.RGBA{75, 85, 99, 255})
	if tenant.FooterText != "" {
		drawText(canvas, truncateRunes(tenant.FooterText, 75), pad, footerY+84, footSub, color.RGBA{107, 114, 128, 255})
	}

	if tenant.Effective.ClipQRCode && shareURL != "" {
		if qr, err := qrcode.New(shareURL, qrcode.Medium); err == nil {
			qr.DisableBorder = false
			qrImg := qr.Image(92)
			qx := totalW - pad - 92
			qy := footerY + (footerH-92)/2
			draw.Draw(canvas, image.Rect(qx, qy, qx+92, qy+92), qrImg, qrImg.Bounds().Min, draw.Src)
		}
	}
	return canvas
}

// EnsureOpenGraphCard renders and caches a 1200x630 social preview card for WhatsApp/Telegram/X link previews.
func (s *Service) EnsureOpenGraphCard(
	tenant models.Tenant,
	edition models.Edition,
	sec models.Section,
	pageDiskPath string,
) (string, error) {
	outPath := filepath.Join(s.storageDir, "clips", "og_"+sec.ID+".jpg")
	if info, err := os.Stat(outPath); err == nil && info.Size() > 0 {
		return outPath, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if info, err := os.Stat(outPath); err == nil && info.Size() > 0 {
		return outPath, nil
	}

	cropped, err := cropSectionRegion(pageDiskPath, sec.Boxes, sec.PrimaryPageID)
	if err != nil {
		return "", err
	}

	const ogW, ogH = 1200, 630
	card := image.NewRGBA(image.Rect(0, 0, ogW, ogH))
	brandCol := parseHexColor(tenant.MastheadBg, color.RGBA{15, 23, 42, 255})
	accentCol := parseHexColor(tenant.PrimaryColor, color.RGBA{185, 28, 28, 255})

	// Left dark editorial panel (520px), right cropped newspaper preview (680px)
	draw.Draw(card, image.Rect(0, 0, 520, ogH), &image.Uniform{brandCol}, image.Point{}, draw.Src)
	draw.Draw(card, image.Rect(520, 0, ogW, ogH), &image.Uniform{color.RGBA{243, 244, 246, 255}}, image.Point{}, draw.Src)
	draw.Draw(card, image.Rect(0, 0, 12, ogH), &image.Uniform{accentCol}, image.Point{}, draw.Src)

	// Fit cropped clip cleanly into right panel (640 x 580)
	cb := cropped.Bounds()
	scale := math.Min(640.0/float64(cb.Dx()), 580.0/float64(cb.Dy()))
	dw, dh := int(float64(cb.Dx())*scale), int(float64(cb.Dy())*scale)
	dx := 520 + (680-dw)/2
	dy := (ogH - dh) / 2
	draw.CatmullRom.Scale(card, image.Rect(dx, dy, dx+dw, dy+dh), cropped, cb, draw.Over, nil)

	pubFace := makeFace(true, 24)
	defer pubFace.Close()
	headFace := makeFace(true, 30)
	defer headFace.Close()
	metaFace := makeFace(false, 18)
	defer metaFace.Close()

	drawText(card, strings.ToUpper(tenant.Name), 42, 68, pubFace, color.RGBA{248, 113, 113, 255})
	ogHeadline := asciiPrintableFallback(sec.Headline)
	if ogHeadline == "Regional Edition Clipping" {
		ogHeadline = fmt.Sprintf("%s — Interactive Regional Digital Newspaper Story", edition.Title)
	}
	drawWrappedText(card, ogHeadline, 42, 138, 445, 40, 6, headFace, color.White)
	drawText(card, fmt.Sprintf("%s • Page %d", edition.EditionDate, sec.PageNumber), 42, ogH-78, metaFace, color.RGBA{203, 213, 225, 255})
	drawText(card, "Tap to read full interactive edition", 42, ogH-44, metaFace, color.RGBA{148, 163, 184, 255})

	f, err := os.Create(outPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err := jpeg.Encode(f, card, &jpeg.Options{Quality: 86}); err != nil {
		return "", err
	}
	return outPath, nil
}

func cropSectionRegion(pageDiskPath string, boxes []models.SectionBox, primaryPageID string) (image.Image, error) {
	f, err := os.Open(pageDiskPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode page image: %w", err)
	}
	b := src.Bounds()
	pw, ph := float64(b.Dx()), float64(b.Dy())

	// Compute bounding union of all boxes belonging to the primary page
	minX, minY, maxX, maxY := 1.0, 1.0, 0.0, 0.0
	found := false
	for _, bx := range boxes {
		if primaryPageID != "" && bx.PageID != "" && bx.PageID != primaryPageID {
			continue
		}
		found = true
		minX = math.Min(minX, bx.X)
		minY = math.Min(minY, bx.Y)
		maxX = math.Max(maxX, bx.X+bx.Width)
		maxY = math.Max(maxY, bx.Y+bx.Height)
	}
	if !found {
		minX, minY, maxX, maxY = 0.05, 0.05, 0.95, 0.95
	}

	x0 := b.Min.X + int(math.Max(0, minX*pw))
	y0 := b.Min.Y + int(math.Max(0, minY*ph))
	x1 := b.Min.X + int(math.Min(pw, maxX*pw))
	y1 := b.Min.Y + int(math.Min(ph, maxY*ph))
	if x1-x0 < 20 {
		x1 = minInt(b.Max.X, x0+100)
	}
	if y1-y0 < 20 {
		y1 = minInt(b.Max.Y, y0+100)
	}

	cropRect := image.Rect(x0, y0, x1, y1)
	out := image.NewRGBA(image.Rect(0, 0, cropRect.Dx(), cropRect.Dy()))
	draw.Draw(out, out.Bounds(), src, cropRect.Min, draw.Src)
	return out, nil
}

func drawText(dst *image.RGBA, s string, x, y int, face font.Face, col color.Color) {
	if face == nil || s == "" {
		return
	}
	// Replace non-Latin glyphs that Go's built-in GoRegular font doesn't include with safe ASCII label
	safe := asciiPrintableFallback(s)
	d := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(col),
		Face: face,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(safe)
}

func drawWrappedText(dst *image.RGBA, s string, x, y, maxWidth, lineHeight, maxLines int, face font.Face, col color.Color) {
	if face == nil {
		return
	}
	words := strings.Fields(asciiPrintableFallback(s))
	if len(words) == 0 {
		words = []string{"Featured Newspaper Story"}
	}
	line := ""
	drawn := 0
	for _, w := range words {
		cand := w
		if line != "" {
			cand = line + " " + w
		}
		adv := font.MeasureString(face, cand).Ceil()
		if adv > maxWidth && line != "" {
			drawText(dst, line, x, y+drawn*lineHeight, face, col)
			drawn++
			if drawn >= maxLines {
				return
			}
			line = w
		} else {
			line = cand
		}
	}
	if line != "" && drawn < maxLines {
		drawText(dst, line, x, y+drawn*lineHeight, face, col)
	}
}

func asciiPrintableFallback(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r <= 0x024F || r == '•' || r == '©' || r == '—' || r == '–' {
			b.WriteRune(r)
		}
	}
	res := strings.TrimSpace(b.String())
	if res == "" {
		return "Regional Edition Clipping"
	}
	return res
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return strings.TrimSpace(string(r[:max-3])) + "..."
}

func parseHexColor(hex string, fallback color.RGBA) color.RGBA {
	h := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(h) != 6 {
		return fallback
	}
	rv, err1 := strconv.ParseUint(h[0:2], 16, 8)
	gv, err2 := strconv.ParseUint(h[2:4], 16, 8)
	bv, err3 := strconv.ParseUint(h[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return fallback
	}
	return color.RGBA{uint8(rv), uint8(gv), uint8(bv), 255}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
