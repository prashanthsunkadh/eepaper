package pdf

import (
	"bytes"
	"compress/zlib"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"time"

	"eepaper/internal/models"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	_ "golang.org/x/image/webp"
)

//go:embed scripts/pdf_worker.mjs
var embeddedPDFWorkerScript []byte

// Serializes server-side headless PDF jobs to 1-at-a-time so 1GB RAM Free-Tier VMs never OOM.
var headlessSem = make(chan struct{}, 1)

// HeadlessPageResult holds the rendered image paths + extracted glyphs & vector layout hints for one PDF page.
type HeadlessPageResult struct {
	PageNumber int                    `json:"page_number"`
	Width      int                    `json:"width"`
	Height     int                    `json:"height"`
	ImageFile  string                 `json:"image_file"`
	ThumbFile  string                 `json:"thumb_file"`
	Glyphs     []models.GlyphItem     `json:"glyphs"`
	Layout     models.PageLayoutHints `json:"layout"`
}

// ProcessPDFFileHeadless renders a raw PDF file on the server (used when an admin-authorized user sends
// a PDF via WhatsApp without opening a browser) into page images + thumbnails + structured glyphs/layout hints.
//
// Fallback chain:
//  1. Node.js + pdfjs-dist (+ @napi-rs/canvas when present) for 100% browser-identical rendering & vector hints.
//  2. Lightweight CLI rasterizer (`mutool` or `pdftoppm` on 1GB Linux VMs) if Node rendered metadata without images.
//  3. Pure-Go PDF content-stream parser + synthetic broadsheet renderer so tests & minimal environments always succeed.
func ProcessPDFFileHeadless(ctx context.Context, pdfPath, outDir string) ([]HeadlessPageResult, error) {
	select {
	case headlessSem <- struct{}{}:
		defer func() {
			<-headlessSem
			runtime.GC()
			debug.FreeOSMemory()
		}()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("create headless outDir: %w", err)
	}

	var results []HeadlessPageResult
	if nodePages, err := tryNodePDFJSWorker(ctx, pdfPath, outDir); err == nil && len(nodePages) > 0 {
		results = nodePages
	}

	// If Node was unavailable, parse PDF content streams directly in pure Go
	if len(results) == 0 {
		fallbackPages, err := parsePDFPureGoFallback(pdfPath)
		if err != nil {
			return nil, fmt.Errorf("headless pdf parse failed: %w", err)
		}
		results = fallbackPages
	}

	// Ensure every page has a rendered image & thumbnail on disk (via mutool/pdftoppm if available, else pure-Go canvas)
	for i := range results {
		p := &results[i]
		if p.ImageFile != "" {
			if _, err := os.Stat(filepath.Join(outDir, p.ImageFile)); err == nil {
				if p.ThumbFile == "" {
					p.ThumbFile = renderThumbFromMain(outDir, p.PageNumber, p.ImageFile)
				}
				continue
			}
		}

		if imgName, w, h, ok := tryCLIRasterizeSinglePage(ctx, pdfPath, outDir, p.PageNumber); ok {
			p.ImageFile = imgName
			p.Width = w
			p.Height = h
			p.ThumbFile = renderThumbFromMain(outDir, p.PageNumber, p.ImageFile)
			continue
		}

		imgName, thumbName, w, h, err := renderPureGoPagePreview(outDir, p.PageNumber, p.Glyphs, p.Layout)
		if err != nil {
			return nil, err
		}
		p.ImageFile = imgName
		p.ThumbFile = thumbName
		p.Width = w
		p.Height = h
	}

	return results, nil
}

func tryNodePDFJSWorker(ctx context.Context, pdfPath, outDir string) ([]HeadlessPageResult, error) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		return nil, err
	}
	nodeModulesDir := locateNodeModulesWithPDFJS()
	if nodeModulesDir == "" {
		return nil, fmt.Errorf("pdfjs-dist node_modules not found")
	}

	absPDF, err := filepath.Abs(pdfPath)
	if err != nil {
		absPDF = pdfPath
	}
	absOut, err := filepath.Abs(outDir)
	if err != nil {
		absOut = outDir
	}

	scriptPath := filepath.Join(absOut, "_eepaper_pdf_worker.mjs")
	if err := os.WriteFile(scriptPath, embeddedPDFWorkerScript, 0o600); err != nil {
		return nil, err
	}
	defer os.Remove(scriptPath)

	wCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	cmd := exec.CommandContext(wCtx, nodeBin, "--max-old-space-size=320", scriptPath, absPDF, absOut, nodeModulesDir)
	cmd.Dir = filepath.Dir(nodeModulesDir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("node pdf worker: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}

	manifestPath := filepath.Join(absOut, "manifest.json")
	defer os.Remove(manifestPath)
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Pages []HeadlessPageResult `json:"pages"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	return parsed.Pages, nil
}

func locateNodeModulesWithPDFJS() string {
	if envDir := strings.TrimSpace(os.Getenv("EEPAPER_NODE_MODULES")); envDir != "" {
		if _, err := os.Stat(filepath.Join(envDir, "pdfjs-dist")); err == nil {
			return envDir
		}
	}
	candidates := []string{
		"web/node_modules",
		"../web/node_modules",
		"../../web/node_modules",
		"../../../web/node_modules",
		"./node_modules",
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "web", "node_modules"),
			filepath.Join(exeDir, "node_modules"),
		)
	}
	for _, c := range candidates {
		abs, err := filepath.Abs(c)
		if err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(abs, "pdfjs-dist", "legacy", "build", "pdf.mjs")); err == nil {
			return abs
		}
	}
	return ""
}

func tryCLIRasterizeSinglePage(ctx context.Context, pdfPath, outDir string, pageNo int) (string, int, int, bool) {
	outName := fmt.Sprintf("p%d.jpg", pageNo)
	outPath := filepath.Join(outDir, outName)

	// 1. Try MuPDF (`mutool draw`) — <15 MB RAM on 1GB Linux Free-Tier VMs
	if mutool, err := exec.LookPath("mutool"); err == nil {
		rCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		cmd := exec.CommandContext(rCtx, mutool, "draw", "-q", "-r", "150", "-o", outPath, pdfPath, strconv.Itoa(pageNo))
		err := cmd.Run()
		cancel()
		if err == nil {
			if w, h, ok := decodeImageDims(outPath); ok {
				return outName, w, h, true
			}
		}
	}

	// 2. Try Poppler (`pdftoppm -jpeg -singlefile`) — standard `apt install poppler-utils` on Ubuntu/Debian VMs
	if pdftoppm, err := exec.LookPath("pdftoppm"); err == nil {
		prefix := filepath.Join(outDir, fmt.Sprintf("p%d_tmp", pageNo))
		rCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		cmd := exec.CommandContext(rCtx, pdftoppm, "-jpeg", "-r", "150", "-f", strconv.Itoa(pageNo), "-l", strconv.Itoa(pageNo), "-singlefile", pdfPath, prefix)
		err := cmd.Run()
		cancel()
		genPath := prefix + ".jpg"
		if err == nil {
			_ = os.Rename(genPath, outPath)
			if w, h, ok := decodeImageDims(outPath); ok {
				return outName, w, h, true
			}
		}
	}

	return "", 0, 0, false
}

func decodeImageDims(path string) (int, int, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0, false
	}
	return cfg.Width, cfg.Height, true
}

func renderThumbFromMain(outDir string, pageNo int, mainFile string) string {
	f, err := os.Open(filepath.Join(outDir, mainFile))
	if err != nil {
		return mainFile
	}
	src, _, err := image.Decode(f)
	_ = f.Close()
	if err != nil {
		return mainFile
	}
	b := src.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return mainFile
	}
	tw := 340
	th := (b.Dy() * tw) / b.Dx()
	if th < 1 {
		th = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)

	thumbName := fmt.Sprintf("p%d_thumb.jpg", pageNo)
	if out, err := os.Create(filepath.Join(outDir, thumbName)); err == nil {
		_ = jpeg.Encode(out, dst, &jpeg.Options{Quality: 78})
		_ = out.Close()
		return thumbName
	}
	return mainFile
}

// --- Pure-Go PDF Stream Parser & Synthetic Broadsheet Renderer Fallback ---

var (
	pdfMediaBoxRe = regexp.MustCompile(`/MediaBox\s*\[\s*([0-9.\-]+)\s+([0-9.\-]+)\s+([0-9.\-]+)\s+([0-9.\-]+)\s*\]`)
	pdfPageTypeRe = regexp.MustCompile(`/Type\s*/Page\b`)
	pdfStreamRe   = regexp.MustCompile(`(?s)stream\r?\n(.*?)\r?\nendstream`)
	pdfBTBlockRe  = regexp.MustCompile(`(?s)\bBT\b(.*?)\bET\b`)
	pdfTfRe       = regexp.MustCompile(`/F\w+\s+([0-9.]+)\s+Tf`)
	pdfTmRe       = regexp.MustCompile(`([0-9.\-]+)\s+([0-9.\-]+)\s+([0-9.\-]+)\s+([0-9.\-]+)\s+([0-9.\-]+)\s+([0-9.\-]+)\s+Tm`)
	pdfTdRe       = regexp.MustCompile(`([0-9.\-]+)\s+([0-9.\-]+)\s+T[dD]`)
	pdfTjParenRe  = regexp.MustCompile(`\((?:\\.|[^\\)])*\)\s*Tj`)
	pdfTJArrayRe  = regexp.MustCompile(`\[(.*?)\]\s*TJ`)
	pdfParenStrRe = regexp.MustCompile(`\((?:\\.|[^\\)])*\)`)
)

func parsePDFPureGoFallback(pdfPath string) ([]HeadlessPageResult, error) {
	raw, err := os.ReadFile(pdfPath)
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(raw, []byte("%PDF")) {
		return nil, fmt.Errorf("not a valid PDF header")
	}

	pageW, pageH := 595.0, 842.0
	if m := pdfMediaBoxRe.FindSubmatch(raw); len(m) == 5 {
		x0, _ := strconv.ParseFloat(string(m[1]), 64)
		y0, _ := strconv.ParseFloat(string(m[2]), 64)
		x1, _ := strconv.ParseFloat(string(m[3]), 64)
		y1, _ := strconv.ParseFloat(string(m[4]), 64)
		if x1-x0 > 50 && y1-y0 > 50 {
			pageW = x1 - x0
			pageH = y1 - y0
		}
	}

	pageCount := len(pdfPageTypeRe.FindAllIndex(raw, -1))
	if pageCount <= 0 {
		pageCount = 1
	}

	// Decompress or read content streams
	matches := pdfStreamRe.FindAllSubmatch(raw, -1)
	var decodedStreams [][]byte
	for _, m := range matches {
		body := m[1]
		if zr, err := zlib.NewReader(bytes.NewReader(body)); err == nil {
			var buf bytes.Buffer
			_, _ = buf.ReadFrom(zr)
			_ = zr.Close()
			if bytes.Contains(buf.Bytes(), []byte("BT")) {
				decodedStreams = append(decodedStreams, buf.Bytes())
			}
			continue
		}
		if bytes.Contains(body, []byte("BT")) {
			decodedStreams = append(decodedStreams, body)
		}
	}

	var out []HeadlessPageResult
	for pNo := 1; pNo <= pageCount; pNo++ {
		var glyphs []models.GlyphItem
		if pNo-1 < len(decodedStreams) {
			glyphs = extractGlyphsFromStream(decodedStreams[pNo-1], pageW, pageH)
		}
		out = append(out, HeadlessPageResult{
			PageNumber: pNo,
			Width:      1200,
			Height:     int(1200.0 * (pageH / pageW)),
			Glyphs:     glyphs,
		})
	}
	return out, nil
}

func extractGlyphsFromStream(stream []byte, pageW, pageH float64) []models.GlyphItem {
	s := string(stream)
	blocks := pdfBTBlockRe.FindAllStringSubmatch(s, -1)
	var glyphs []models.GlyphItem

	for _, blk := range blocks {
		content := blk[1]
		curFS := 12.0
		curX := 40.0
		curY := pageH - 80.0
		scale := 1.0

		for _, line := range strings.Split(content, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if m := pdfTfRe.FindStringSubmatch(line); len(m) == 2 {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil && v > 0 {
					curFS = v
				}
			}
			if m := pdfTmRe.FindStringSubmatch(line); len(m) == 7 {
				a, _ := strconv.ParseFloat(m[1], 64)
				d, _ := strconv.ParseFloat(m[4], 64)
				e, _ := strconv.ParseFloat(m[5], 64)
				f, _ := strconv.ParseFloat(m[6], 64)
				if math.Abs(d) > 0.1 {
					scale = math.Abs(d)
				} else if math.Abs(a) > 0.1 {
					scale = math.Abs(a)
				}
				curX = e
				curY = f
			} else if m := pdfTdRe.FindStringSubmatch(line); len(m) == 3 {
				dx, _ := strconv.ParseFloat(m[1], 64)
				dy, _ := strconv.ParseFloat(m[2], 64)
				curX += dx * scale
				curY += dy * scale
			}

			effFS := curFS * scale
			if effFS <= 1 {
				effFS = 12
			}

			var texts []string
			for _, tm := range pdfTjParenRe.FindAllString(line, -1) {
				if p := pdfParenStrRe.FindString(tm); len(p) >= 2 {
					texts = append(texts, unescapePDFString(p[1:len(p)-1]))
				}
			}
			for _, arr := range pdfTJArrayRe.FindAllStringSubmatch(line, -1) {
				var sb strings.Builder
				for _, p := range pdfParenStrRe.FindAllString(arr[1], -1) {
					if len(p) >= 2 {
						sb.WriteString(unescapePDFString(p[1 : len(p)-1]))
					}
				}
				if sb.Len() > 0 {
					texts = append(texts, sb.String())
				}
			}

			for _, txt := range texts {
				txt = strings.TrimSpace(txt)
				if txt == "" {
					continue
				}
				topY := (pageH - curY - effFS) / pageH
				normX := curX / pageW
				estW := (float64(len([]rune(txt))) * effFS * 0.52) / pageW
				estH := (effFS * 1.18) / pageH
				glyphs = append(glyphs, models.GlyphItem{
					Text:     txt,
					X:        clamp01(normX),
					Y:        clamp01(topY),
					Width:    math.Min(1-clamp01(normX), math.Max(0.01, estW)),
					Height:   math.Min(1-clamp01(topY), math.Max(0.008, estH)),
					FontSize: effFS,
				})
			}
		}
	}
	return glyphs
}

func unescapePDFString(in string) string {
	var out []byte
	for i := 0; i < len(in); i++ {
		if in[i] == '\\' && i+1 < len(in) {
			i++
			switch in[i] {
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case '(', ')', '\\':
				out = append(out, in[i])
			default:
				if in[i] >= '0' && in[i] <= '7' {
					end := i + 1
					for end < len(in) && end < i+3 && in[end] >= '0' && in[end] <= '7' {
						end++
					}
					if v, err := strconv.ParseUint(in[i:end], 8, 8); err == nil {
						out = append(out, byte(v))
					}
					i = end - 1
				} else {
					out = append(out, in[i])
				}
			}
			continue
		}
		out = append(out, in[i])
	}
	// Convert 8-bit Latin-1 codepoints (used by Nudi fonts!) to UTF-8 runes
	runes := make([]rune, len(out))
	for i, b := range out {
		runes[i] = rune(b)
	}
	return string(runes)
}

func renderPureGoPagePreview(outDir string, pageNo int, glyphs []models.GlyphItem, layout models.PageLayoutHints) (string, string, int, int, error) {
	const w, h = 1200, 1700
	canvas := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: color.RGBA{252, 251, 247, 255}}, image.Point{}, draw.Src)

	// Draw layout boxes/photos lightly
	for _, ph := range layout.Photos {
		r := image.Rect(int(ph.X*w), int(ph.Y*h), int((ph.X+ph.Width)*w), int((ph.Y+ph.Height)*h))
		draw.Draw(canvas, r, &image.Uniform{C: color.RGBA{226, 232, 240, 255}}, image.Point{}, draw.Src)
	}

	regFont, _ := opentype.Parse(goregular.TTF)
	boldFont, _ := opentype.Parse(gobold.TTF)
	bodyFace, _ := opentype.NewFace(regFont, &opentype.FaceOptions{Size: 15, DPI: 72, Hinting: font.HintingFull})
	headFace, _ := opentype.NewFace(boldFont, &opentype.FaceOptions{Size: 24, DPI: 72, Hinting: font.HintingFull})

	cp := append([]models.GlyphItem(nil), glyphs...)
	sort.Slice(cp, func(i, j int) bool { return cp[i].Y < cp[j].Y })
	for _, g := range cp {
		px := int(g.X * w)
		py := int((g.Y + g.Height*0.82) * h)
		fc := bodyFace
		if g.FontSize >= 18 {
			fc = headFace
		}
		d := &font.Drawer{
			Dst:  canvas,
			Src:  &image.Uniform{C: color.RGBA{15, 23, 42, 255}},
			Face: fc,
			Dot:  fixed.P(px, py),
		}
		d.DrawString(g.Text)
	}

	imgName := fmt.Sprintf("p%d.jpg", pageNo)
	f, err := os.Create(filepath.Join(outDir, imgName))
	if err != nil {
		return "", "", 0, 0, err
	}
	_ = jpeg.Encode(f, canvas, &jpeg.Options{Quality: 84})
	_ = f.Close()

	thumbName := renderThumbFromMain(outDir, pageNo, imgName)
	return imgName, thumbName, w, h, nil
}
