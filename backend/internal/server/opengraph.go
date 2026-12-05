package server

import (
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// serveSPAWithOpenGraph serves static Vite assets with aggressive cache headers and injects
// dynamic server-side OpenGraph tags, Canonical links, Web App Manifest, NewsArticle JSON-LD,
// dynamic <html lang="...">, and <noscript> article content for Google News & social crawlers in <1ms.
func (a *App) serveSPAWithOpenGraph(w http.ResponseWriter, r *http.Request) {
	if a.uiFS == nil {
		writeJSON(w, http.StatusOK, map[string]string{"service": "ee-paper API", "status": "ok"})
		return
	}

	cleanPath := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if cleanPath != "" && cleanPath != "." && !strings.HasSuffix(cleanPath, ".html") {
		if f, err := a.uiFS.Open(cleanPath); err == nil {
			stat, statErr := f.Stat()
			_ = f.Close()
			if statErr == nil && !stat.IsDir() {
				if strings.HasPrefix(cleanPath, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				if strings.HasSuffix(cleanPath, ".wasm") {
					w.Header().Set("Content-Type", "application/wasm")
				}
				http.FileServer(http.FS(a.uiFS)).ServeHTTP(w, r)
				return
			}
		}
	}

	indexBytes, err := fs.ReadFile(a.uiFS, "index.html")
	if err != nil {
		http.Error(w, "UI index.html not found", http.StatusNotFound)
		return
	}

	tenant := TenantFromCtx(r.Context())
	isCustom := IsCustomDomainFromCtx(r.Context())
	baseURL := a.requestBaseURL(r)

	lang := tenant.DefaultLang
	if lang == "" {
		lang = "en"
	}
	themeColor := tenant.PrimaryColor
	if themeColor == "" {
		themeColor = "#b91c1c"
	}
	qSuffix := ""
	if !isCustom && tenant.Slug != "" {
		qSuffix = "?tenant=" + tenant.Slug
	}

	ogTitle := tenant.Name
	if ogTitle == "" {
		ogTitle = "Kolara Patrike Digital Edition"
	}
	ogDesc := tenant.Tagline
	if ogDesc == "" {
		ogDesc = "Read today's interactive digital newspaper & magazine online."
	}
	ogImage := ""
	canonicalURL := baseURL + r.URL.Path + qSuffix
	var jsonLD map[string]any
	noscriptHTML := ""

	// Match /e/{editionSlug} or /e/{editionSlug}/s/{sectionSlug}
	now := time.Now()
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) >= 4 && parts[0] == "e" && parts[2] == "s" {
		edSlug, secSlug := parts[1], parts[3]
		if sec, ed, _, err := a.store.GetSectionBySlugOrID(r.Context(), tenant.ID, edSlug, secSlug); err == nil && tenant.IsEditionPubliclyLive(ed, now) {
			ogTitle = fmt.Sprintf("%s — %s", sec.Headline, tenant.Name)
			if sec.Summary != "" {
				ogDesc = sec.Summary
			}
			ogImage = fmt.Sprintf("%s/api/v1/public/share/og/%s.jpg%s", baseURL, sec.ID, qSuffix)
			canonicalURL = fmt.Sprintf("%s/e/%s/s/%s%s", baseURL, ed.Slug, sec.Slug, qSuffix)
			jsonLD = map[string]any{
				"@context":      "https://schema.org",
				"@type":         "NewsArticle",
				"headline":      sec.Headline,
				"description":   ogDesc,
				"datePublished": ed.EditionDate,
				"inLanguage":    lang,
				"image":         []string{ogImage},
				"mainEntityOfPage": map[string]any{
					"@type": "WebPage",
					"@id":   canonicalURL,
				},
				"publisher": map[string]any{
					"@type": "NewsMediaOrganization",
					"name":  tenant.Name,
				},
			}
			noscriptHTML = fmt.Sprintf(
				`<noscript><article style="max-width:720px;margin:2rem auto;padding:1rem;font-family:serif"><h1>%s</h1><p><strong>%s</strong> (%s, Page %d)</p><p style="white-space:pre-line">%s</p></article></noscript>`,
				html.EscapeString(sec.Headline),
				html.EscapeString(tenant.Name),
				html.EscapeString(ed.EditionDate),
				sec.PageNumber,
				html.EscapeString(sec.BodyUnicode),
			)
		}
	} else if len(parts) >= 2 && parts[0] == "e" {
		edSlug := parts[1]
		if ed, _, _, err := a.store.GetEditionWithDetails(r.Context(), tenant.ID, edSlug); err == nil && tenant.IsEditionPubliclyLive(ed, now) {
			ogTitle = fmt.Sprintf("%s (%s) — %s", ed.Title, ed.EditionDate, tenant.Name)
			if ed.CoverURL != "" {
				ogImage = baseURL + ed.CoverURL
			}
			canonicalURL = fmt.Sprintf("%s/e/%s%s", baseURL, ed.Slug, qSuffix)
		}
	}

	if jsonLD == nil && tenant.Name != "" {
		jsonLD = map[string]any{
			"@context":   "https://schema.org",
			"@type":      "NewsMediaOrganization",
			"name":       tenant.Name,
			"url":        baseURL + "/" + qSuffix,
			"inLanguage": lang,
		}
	}

	metaBlock := buildOpenGraphAndSEOMetaBlock(ogTitle, ogDesc, ogImage, canonicalURL, tenant.Name, themeColor, qSuffix, jsonLD)
	htmlStr := string(indexBytes)
	if strings.Contains(htmlStr, `<html lang="en">`) {
		htmlStr = strings.Replace(htmlStr, `<html lang="en">`, `<html lang="`+html.EscapeString(lang)+`">`, 1)
	} else {
		htmlStr = strings.Replace(htmlStr, `<html>`, `<html lang="`+html.EscapeString(lang)+`">`, 1)
	}
	if strings.Contains(htmlStr, "<!-- OG_META_PLACEHOLDER -->") {
		htmlStr = strings.Replace(htmlStr, "<title>Kolara Patrike</title>", "<title>"+html.EscapeString(ogTitle)+"</title>", 1)
		htmlStr = strings.Replace(htmlStr, "<title>ee-paper</title>", "<title>"+html.EscapeString(ogTitle)+"</title>", 1)
		htmlStr = strings.Replace(htmlStr, "<!-- OG_META_PLACEHOLDER -->", metaBlock, 1)
	} else {
		htmlStr = strings.Replace(htmlStr, "</head>", metaBlock+"\n</head>", 1)
	}
	if noscriptHTML != "" {
		htmlStr = strings.Replace(htmlStr, `<div id="root"></div>`, `<div id="root"></div>`+noscriptHTML, 1)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(htmlStr))
}

func buildOpenGraphAndSEOMetaBlock(
	title, desc, imgURL, canonicalURL, siteName, themeColor, qSuffix string,
	jsonLD map[string]any,
) string {
	t := html.EscapeString(title)
	d := html.EscapeString(desc)
	u := html.EscapeString(canonicalURL)
	s := html.EscapeString(siteName)
	tc := html.EscapeString(themeColor)

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf(`<meta name="description" content="%s" />`+"\n", d))
	sb.WriteString(fmt.Sprintf(`    <meta name="theme-color" content="%s" />`+"\n", tc))
	sb.WriteString(fmt.Sprintf(`    <link rel="canonical" href="%s" />`+"\n", u))
	sb.WriteString(fmt.Sprintf(`    <link rel="icon" type="image/svg+xml" href="/icon.svg%s" />`+"\n", html.EscapeString(qSuffix)))
	sb.WriteString(fmt.Sprintf(`    <link rel="manifest" href="/manifest.webmanifest%s" />`+"\n", html.EscapeString(qSuffix)))
	sb.WriteString(`    <meta property="og:type" content="article" />` + "\n")
	sb.WriteString(fmt.Sprintf(`    <meta property="og:site_name" content="%s" />`+"\n", s))
	sb.WriteString(fmt.Sprintf(`    <meta property="og:title" content="%s" />`+"\n", t))
	sb.WriteString(fmt.Sprintf(`    <meta property="og:description" content="%s" />`+"\n", d))
	sb.WriteString(fmt.Sprintf(`    <meta property="og:url" content="%s" />`+"\n", u))
	sb.WriteString(`    <meta name="twitter:card" content="summary_large_image" />` + "\n")
	sb.WriteString(fmt.Sprintf(`    <meta name="twitter:title" content="%s" />`+"\n", t))
	sb.WriteString(fmt.Sprintf(`    <meta name="twitter:description" content="%s" />`+"\n", d))
	if imgURL != "" {
		im := html.EscapeString(imgURL)
		sb.WriteString(fmt.Sprintf(`    <meta property="og:image" content="%s" />`+"\n", im))
		sb.WriteString(`    <meta property="og:image:width" content="1200" />` + "\n")
		sb.WriteString(`    <meta property="og:image:height" content="630" />` + "\n")
		sb.WriteString(fmt.Sprintf(`    <meta name="twitter:image" content="%s" />`+"\n", im))
	}
	if jsonLD != nil {
		if raw, err := json.Marshal(jsonLD); err == nil {
			safeJSON := strings.ReplaceAll(string(raw), "</", `<\/`)
			sb.WriteString(fmt.Sprintf(`    <script type="application/ld+json">%s</script>`, safeJSON))
		}
	}
	return sb.String()
}
