package server

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"
)

// handleRobotsTxt serves a per-domain robots.txt pointing search engines to /sitemap.xml
// while keeping /admin, /superadmin, and private APIs out of search crawls.
func (a *App) handleRobotsTxt(w http.ResponseWriter, r *http.Request) {
	baseURL := a.requestBaseURL(r)
	body := fmt.Sprintf(
		"User-agent: *\nAllow: /\nAllow: /e/\nAllow: /api/v1/public/share/\nDisallow: /admin\nDisallow: /superadmin\nDisallow: /api/v1/admin/\nDisallow: /api/v1/superadmin/\nSitemap: %s/sitemap.xml\n",
		baseURL,
	)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

// handleSitemapXML generates a live Google News / Search Engine XML sitemap for the active publication.
func (a *App) handleSitemapXML(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	if tenant.ID == "" || tenant.Status == "suspended" {
		http.NotFound(w, r)
		return
	}

	baseURL := a.requestBaseURL(r)
	qSuffix := ""
	if !IsCustomDomainFromCtx(r.Context()) && tenant.Slug != "" {
		qSuffix = "?tenant=" + tenant.Slug
	}

	type sitemapURL struct {
		Loc        string `xml:"loc"`
		LastMod    string `xml:"lastmod,omitempty"`
		ChangeFreq string `xml:"changefreq,omitempty"`
		Priority   string `xml:"priority,omitempty"`
	}
	type urlSet struct {
		XMLName xml.Name     `xml:"urlset"`
		Xmlns   string       `xml:"xmlns,attr"`
		URLs    []sitemapURL `xml:"url"`
	}

	now := time.Now()
	maxVisible := tenant.MaxVisibleEditionDate(now)
	editions, _ := a.store.ListEditions(r.Context(), tenant.ID, "", "", false, maxVisible)

	urls := []sitemapURL{
		{
			Loc:        baseURL + "/" + qSuffix,
			LastMod:    now.UTC().Format("2006-01-02"),
			ChangeFreq: "daily",
			Priority:   "1.0",
		},
	}

	limitEditions := len(editions)
	if limitEditions > 15 {
		limitEditions = 15
	}
	for i := 0; i < limitEditions; i++ {
		ed := editions[i]
		urls = append(urls, sitemapURL{
			Loc:        fmt.Sprintf("%s/e/%s%s", baseURL, ed.Slug, qSuffix),
			LastMod:    ed.EditionDate,
			ChangeFreq: "daily",
			Priority:   "0.9",
		})
		if i < 5 {
			if _, _, secs, err := a.store.GetEditionWithDetails(r.Context(), tenant.ID, ed.ID, maxVisible); err == nil {
				for _, sec := range secs {
					urls = append(urls, sitemapURL{
						Loc:        fmt.Sprintf("%s/e/%s/s/%s%s", baseURL, ed.Slug, sec.Slug, qSuffix),
						LastMod:    ed.EditionDate,
						ChangeFreq: "weekly",
						Priority:   "0.8",
					})
				}
			}
		}
	}

	out, _ := xml.MarshalIndent(urlSet{
		Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9",
		URLs:  urls,
	}, "", "  ")

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=900")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(xml.Header + string(out)))
}

// handleWebManifest serves a dynamic per-tenant PWA manifest so mobile readers can install the newspaper on Android/iOS.
func (a *App) handleWebManifest(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	name := tenant.Name
	if name == "" {
		name = "Kolara Patrike Digital Edition"
	}
	shortName := name
	if runes := []rune(name); len(runes) > 16 {
		shortName = string(runes[:16])
	}
	themeColor := tenant.PrimaryColor
	if themeColor == "" {
		themeColor = "#b91c1c"
	}
	bgColor := tenant.MastheadBg
	if bgColor == "" {
		bgColor = "#0f172a"
	}
	lang := tenant.DefaultLang
	if lang == "" {
		lang = "en"
	}
	qSuffix := ""
	if !IsCustomDomainFromCtx(r.Context()) && tenant.Slug != "" {
		qSuffix = "?tenant=" + tenant.Slug
	}
	iconURL := "/icon.svg" + qSuffix
	iconType := "image/svg+xml"
	if tenant.LogoURL != "" {
		iconURL = tenant.LogoURL
		iconType = "image/png"
	}

	manifest := map[string]any{
		"name":             name,
		"short_name":       shortName,
		"description":      tenant.Tagline,
		"lang":             lang,
		"start_url":        "/" + qSuffix,
		"display":          "standalone",
		"background_color": bgColor,
		"theme_color":      themeColor,
		"icons": []map[string]string{
			{"src": iconURL, "sizes": "any", "type": iconType, "purpose": "any"},
		},
	}

	w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(manifest)
}

// handleDynamicIconSVG renders a crisp publisher monogram icon when no custom raster favicon is uploaded.
func (a *App) handleDynamicIconSVG(w http.ResponseWriter, r *http.Request) {
	tenant := TenantFromCtx(r.Context())
	bg := tenant.PrimaryColor
	if !strings.HasPrefix(bg, "#") || len(bg) > 9 {
		bg = "#b91c1c"
	}
	initial := "E"
	if runes := []rune(strings.TrimSpace(tenant.Name)); len(runes) > 0 {
		initial = string(runes[0])
	}
	svg := fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128"><rect width="128" height="128" rx="24" fill="%s"/><text x="64" y="86" font-family="Georgia,serif" font-size="72" font-weight="bold" text-anchor="middle" fill="#ffffff">%s</text></svg>`,
		html.EscapeString(bg), html.EscapeString(initial),
	)
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(svg))
}
