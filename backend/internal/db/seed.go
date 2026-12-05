package db

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"time"

	"eepaper/internal/models"
	"eepaper/internal/security"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// EnsureProductionBootstrap initializes storage folders in APP_ENV=production WITHOUT seeding demo tenants
// or weak passwords. If no superadmin user exists yet, it provisions one using superPass or a one-time CSPRNG password.
func (s *Store) EnsureProductionBootstrap(ctx context.Context, storageDir, superUser, superPass string) (string, bool, error) {
	_ = os.MkdirAll(filepath.Join(storageDir, "pages"), 0o755)
	_ = os.MkdirAll(filepath.Join(storageDir, "ads"), 0o755)

	var superCount int
	if err := s.readDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role = 'superadmin'`).Scan(&superCount); err != nil {
		return "", false, err
	}
	if superCount > 0 {
		return "", false, nil
	}

	if strings.TrimSpace(superUser) == "" {
		superUser = "superadmin"
	}
	generated := ""
	effectivePass := strings.TrimSpace(superPass)
	if effectivePass == "" {
		raw := make([]byte, 18)
		if _, err := rand.Read(raw); err != nil {
			return "", false, err
		}
		generated = base64.RawURLEncoding.EncodeToString(raw)
		effectivePass = generated
	}
	hash, err := security.HashPassword(effectivePass)
	if err != nil {
		return "", false, err
	}
	if err := s.CreateUser(ctx, &models.User{
		Username:     superUser,
		Email:        superUser + "@platform.local",
		FullName:     "Platform Super Admin",
		Role:         "superadmin",
		PasswordHash: hash,
	}); err != nil {
		return "", false, err
	}
	return generated, true, nil
}

// EnsureSeeded populates the Kolara Patrike development/demo tenant on first boot in non-production mode.
func (s *Store) EnsureSeeded(ctx context.Context, storageDir string) error {
	_ = os.MkdirAll(filepath.Join(storageDir, "pages"), 0o755)
	_ = os.MkdirAll(filepath.Join(storageDir, "ads"), 0o755)

	today := time.Now().Format("2006-01-02")

	count, err := s.CountTenants(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		if kp, err := s.ResolveTenant(ctx, "kolara-patrike", ""); err == nil && kp.Slug == "kolara-patrike" {
			if senders, _ := s.ListWhatsAppSenders(ctx, kp.ID); len(senders) == 0 {
				pubs, _ := s.ListPublications(ctx, kp.ID)
				pubID := ""
				if len(pubs) > 0 {
					pubID = pubs[0].ID
				}
				_ = s.CreateWhatsAppSender(ctx, &models.WhatsAppSender{
					TenantID:        kp.ID,
					PhoneE164:       "919876543210",
					Label:           "Chief Editor (Authorized Demo Number)",
					PublicationID:   pubID,
					DefaultStatus:   "published",
					ReplaceSameDate: true,
					IsActive:        true,
				})
			}
		}
		return nil
	}

	// Primary Client: Kolara Patrike
	ceil := models.DefaultCeilingFeatures()
	ceil.CommentsEnabled = true
	chosen := models.DefaultCeilingFeatures()

	kolara := models.Tenant{
		ID:              NewID(),
		Slug:            "kolara-patrike",
		Name:            "Kolara Patrike",
		Domain:          "",
		Tagline:         "ಕೋಲಾರ ಪತ್ರಿಕೆ • Kolar's Trusted Daily",
		PrimaryColor:    "#b91c1c",
		MastheadBg:      "#0f172a",
		FooterText:      "Kolara Patrike Digital ePaper • Kolar",
		DefaultLang:     "kn",
		Status:          "active",
		PlanName:        "Enterprise Combo",
		CeilingFeatures: ceil,
		ChosenFeatures:  chosen,
	}
	if err := s.CreateTenant(ctx, &kolara); err != nil {
		return err
	}

	// Seed Super-Admin & Kolara Patrike Tenant Admin Users (dev/demo mode only)
	superHash, _ := security.HashPassword("SuperAdmin@123")
	adminHash, _ := security.HashPassword("Admin@123")

	_ = s.CreateUser(ctx, &models.User{
		Username:     "superadmin",
		Email:        "superadmin@kolarapatrike.local",
		FullName:     "Platform Super Admin",
		Role:         "superadmin",
		PasswordHash: superHash,
	})
	_ = s.CreateUser(ctx, &models.User{
		TenantID:     kolara.ID,
		Username:     "admin",
		Email:        "editor@kolarapatrike.local",
		FullName:     "Kolara Patrike Chief Editor",
		Role:         "tenant_admin",
		PasswordHash: adminHash,
	})

	// Publications: Daily Broadsheet + Weekend Supplement
	dailyPub := models.Publication{
		ID:          NewID(),
		TenantID:    kolara.ID,
		Slug:        "kolara-daily",
		Name:        "Kolara Patrike Daily Edition",
		PubType:     "newspaper",
		Language:    "kn",
		Description: "Flagship morning daily covering Kolar district civic news, agriculture, education, and state affairs.",
		IsDefault:   true,
	}
	weekendPub := models.Publication{
		ID:          NewID(),
		TenantID:    kolara.ID,
		Slug:        "kolara-weekend",
		Name:        "Kolara Patrike Weekend Supplement",
		PubType:     "magazine",
		Language:    "kn",
		Description: "Weekend feature supplement with 2-page spread flipbook reading.",
		IsDefault:   false,
	}
	_ = s.CreatePublication(ctx, &dailyPub)
	_ = s.CreatePublication(ctx, &weekendPub)

	// Render Crisp Synthetic Broadsheet Pages & Sections for Immediate Visual Demo
	if err := seedBroadsheetEdition(ctx, s, storageDir, kolara.ID, dailyPub.ID, today); err != nil {
		return err
	}
	if err := seedMagazineEdition(ctx, s, storageDir, kolara.ID, weekendPub.ID, today); err != nil {
		return err
	}

	// Seed default Authorized WhatsApp Publisher Number for dev/demo simulator
	_ = s.CreateWhatsAppSender(ctx, &models.WhatsAppSender{
		TenantID:        kolara.ID,
		PhoneE164:       "919876543210",
		Label:           "Chief Editor (Authorized Demo Number)",
		PublicationID:   dailyPub.ID,
		DefaultStatus:   "published",
		ReplaceSameDate: true,
		IsActive:        true,
	})

	// Seed Sponsor Ad Banner & Sample Invoice
	adPath := filepath.Join(storageDir, "ads", "demo_banner.jpg")
	renderDemoAdBanner(adPath)
	_ = s.CreateAd(ctx, &models.AdBanner{
		TenantID:    kolara.ID,
		Title:       "Kolara Patrike Display Classifieds & Festival Specials",
		Placement:   "top_banner",
		ImageURL:    "/media/ads/demo_banner.jpg",
		TargetURL:   "https://kolarapatrike.in",
		SponsorName: "Kolara Patrike Advertising",
		IsActive:    true,
	})

	_ = s.CreateInvoice(ctx, &models.Invoice{
		TenantID:      kolara.ID,
		InvoiceNumber: "INV-2026-001",
		ClientName:    "Kolar Agro & Dairy Cooperative",
		ClientAddress: "MB Road, Kolar 563101",
		ClientTaxID:   "29AABCA1234D1Z5",
		IssueDate:     today,
		DueDate:       time.Now().AddDate(0, 0, 15).Format("2006-01-02"),
		Currency:      "INR",
		TaxPercent:    18,
		Notes:         "Front-page solus display advertisement + Sunday digital replica sponsor banner.",
		Status:        "paid",
		Items: []models.InvoiceItem{
			{Description: "Front Page Display Ad (16cm x 25cm Color)", Quantity: 1, UnitPrice: 45000},
			{Description: "Digital ePaper Top Banner (7 Days)", Quantity: 1, UnitPrice: 12000},
		},
	})

	return nil
}

type mockArticleDraw struct {
	Slug        string
	Headline    string
	Subheadline string
	Category    string
	Body        string
	Boxes       []struct{ x, y, w, h float64; role string }
	AccentPhoto bool
}

func seedBroadsheetEdition(ctx context.Context, s *Store, storageDir, tenantID, pubID, today string) error {
	p1ID, p2ID := NewID(), NewID()

	p1Articles := []mockArticleDraw{
		{
			Slug:        "p1-kolar-micro-grid-corridor",
			Headline:    "Clean Micro-Grid Corridor Powers Zero-Emission Transit Across Kolar & Six Districts",
			Subheadline: "Solar-storage substations cut peak power costs by 38% in first quarter trial",
			Category:    "Top News",
			Body:        "KOLAR - Authorities commissioned a 140-megawatt distributed solar and battery micro-grid corridor on Thursday, marking a major regional electrification milestone for ಕೋಲಾರ and neighboring districts.\n\nEngineers confirmed that solar generation and battery storage banks now feed local feeders directly during evening peak hours, slashing grid draw by 38 percent.\n\nPlanners noted that six districts will benefit from steadier agricultural and transit electricity supply starting next month.",
			Boxes: []struct{ x, y, w, h float64; role string }{
				{0.05, 0.14, 0.60, 0.11, "headline"},
				{0.05, 0.26, 0.29, 0.34, "column"},
				{0.36, 0.26, 0.29, 0.34, "column"},
			},
			AccentPhoto: true,
		},
		{
			Slug:        "p1-digital-newsroom-archiving",
			Headline:    "Kolara Patrike Launches High-Speed Searchable Digital Replica Archive",
			Subheadline: "Instant Unicode story view and WhatsApp clipping QR sharing for readers",
			Category:    "Technology",
			Body:        "Kolara Patrike readers can now browse every daily broadsheet page in crisp interactive replica view, switch to mobile-friendly smart text, and share verified story clippings on WhatsApp.\n\nFull-archive search indexes both Kannada and English headlines so citizens can look up civic notices and district reports in milliseconds.",
			Boxes: []struct{ x, y, w, h float64; role string }{
				{0.68, 0.14, 0.27, 0.46, "article"},
			},
		},
		{
			Slug:        "p1-kolar-tanks-and-horticulture",
			Headline:    "Kolar Irrigation Tanks Reach 94% Capacity Ahead of Summer",
			Subheadline: "Agronomists project strong tomato, mango, and rabi output across taluks",
			Category:    "Business",
			Body:        "Steady inflows pushed major district irrigation tanks to 94 percent of full capacity this week, assuring water security across Kolar, Malur, Bangarpet, Mulbagal, and Srinivaspur.\n\nAgricultural analysts expect horticultural output to rise 11 percent year-on-year.",
			Boxes: []struct{ x, y, w, h float64; role string }{
				{0.05, 0.63, 0.43, 0.30, "article"},
			},
		},
		{
			Slug:        "p1-district-athletics-championship",
			Headline:    "Teen Sprinter Shatters 22-Year Meet Record in 200m Under Floodlights",
			Subheadline: "Clocks blistering 20.31 seconds to seal national qualification",
			Category:    "Sports",
			Body:        "Nineteen-year-old sprinter Arjun Dev brought spectators to their feet on Thursday night, storming around the final bend to clock 20.31 seconds in the men's 200-meter final.\n\nThe performance eclipses the 22-year-old championship mark and secures automatic qualification for the upcoming Games.",
			Boxes: []struct{ x, y, w, h float64; role string }{
				{0.51, 0.63, 0.44, 0.30, "article"},
			},
		},
	}

	p2Articles := []mockArticleDraw{
		{
			Slug:        "p2-editorial-preserving-civic-archives",
			Headline:    "Editorial: Why Searchable Local Newspaper Archives Matter for Every District",
			Subheadline: "Digitizing community journalism turns yesterday's print pages into living civic memory",
			Category:    "Opinion",
			Body:        "Every civic meeting, school board notice, irrigation update, and neighborhood profile recorded in Kolara Patrike forms the primary draft of the district's history.\n\nIndexing every story into fast full-text search ensures local reporting endures for students, researchers, and citizens alike.",
			Boxes: []struct{ x, y, w, h float64; role string }{
				{0.05, 0.10, 0.43, 0.42, "article"},
			},
		},
		{
			Slug:        "p2-industrial-corridor-training-hub",
			Headline:    "Precision Manufacturing & Skill Training Park Breaks Ground Near Highway",
			Subheadline: "Facility to train 4,200 diploma and graduate engineers over three years",
			Category:    "Business",
			Body:        "Industrial authorities broke ground on a 180-acre advanced electronics and precision engineering park on Friday morning.\n\nAnchor companies announced joint apprenticeship laboratories with local polytechnics and engineering colleges.",
			Boxes: []struct{ x, y, w, h float64; role string }{
				{0.51, 0.10, 0.44, 0.42, "article"},
			},
			AccentPhoto: true,
		},
		{
			Slug:        "p2-kolar-heritage-libraries-exhibit",
			Headline:    "District Heritage Libraries Open Rare Broadsheet & Letterpress Exhibit",
			Subheadline: "Free guided walks and archival demonstrations all weekend",
			Category:    "Culture",
			Body:        "Curators at the District Reference Library unveiled restored lithographic broadsheets and historic regional periodicals.\n\nVisitors this weekend can watch live printing demonstrations alongside digital archiving workshops.",
			Boxes: []struct{ x, y, w, h float64; role string }{
				{0.05, 0.56, 0.90, 0.36, "article"},
			},
		},
	}

	p1ImgURL, p1ThumbURL := renderSyntheticNewspaperPage(storageDir, "kolara_p1", "KOLARA PATRIKE", fmt.Sprintf("KOLAR DAILY EDITION  •  %s  •  PAGE 1", today), p1Articles, false)
	p2ImgURL, p2ThumbURL := renderSyntheticNewspaperPage(storageDir, "kolara_p2", "KOLARA PATRIKE", fmt.Sprintf("OPINION, BUSINESS & CULTURE  •  %s  •  PAGE 2", today), p2Articles, false)

	pages := []models.Page{
		{ID: p1ID, PageNumber: 1, Width: 1200, Height: 1700, ImageURL: p1ImgURL, ThumbURL: p1ThumbURL},
		{ID: p2ID, PageNumber: 2, Width: 1200, Height: 1700, ImageURL: p2ImgURL, ThumbURL: p2ThumbURL},
	}

	var sections []models.Section
	for _, a := range p1Articles {
		sections = append(sections, convertMockArticle(p1ID, 1, a))
	}
	for _, a := range p2Articles {
		sections = append(sections, convertMockArticle(p2ID, 2, a))
	}

	ed := &models.Edition{
		TenantID:      tenantID,
		PublicationID: pubID,
		Slug:          "kolara-patrike-" + today,
		Title:         "Kolara Patrike — Morning Edition",
		EditionDate:   today,
		Status:        "published",
		IsImportant:   true,
		CoverURL:      p1ThumbURL,
	}
	return s.CreateEditionTx(ctx, ed, pages, sections)
}

func seedMagazineEdition(ctx context.Context, s *Store, storageDir, tenantID, pubID, today string) error {
	m1ID, m2ID := NewID(), NewID()
	m1 := []mockArticleDraw{
		{
			Slug:        "m1-cover-sustainable-towns-2030",
			Headline:    "WEEKEND SPECIAL: Designing Water-Resilient Towns & Green Corridors for 2030",
			Subheadline: "Inside the planners reviving lakes, tree canopies, and walkable civic plazas",
			Category:    "Culture",
			Body:        "Across fast-growing towns, planners are replacing heat-trapping concrete channels with permeable bioswales, shaded corridors, and restored neighborhood lakes.\n\nOur weekend cover story profiles communities where ecological engineering lowered summer street temperatures by up to 4 degrees Celsius.",
			Boxes: []struct{ x, y, w, h float64; role string }{
				{0.08, 0.18, 0.84, 0.72, "article"},
			},
			AccentPhoto: true,
		},
	}
	m2 := []mockArticleDraw{
		{
			Slug:        "m2-deep-dive-agri-sensors-watershed",
			Headline:    "Student-Built Soil & Watershed Sensors Help Farmers Optimize Irrigation",
			Subheadline: "How low-cost solar nodes deliver daily moisture telemetry across dryland taluks",
			Category:    "Technology",
			Body:        "A consortium of engineering students deployed low-power solar moisture sensors across watershed farms, delivering practical morning irrigation guidance to local growers.",
			Boxes: []struct{ x, y, w, h float64; role string }{
				{0.08, 0.14, 0.84, 0.76, "article"},
			},
			AccentPhoto: true,
		},
	}

	i1, t1 := renderSyntheticNewspaperPage(storageDir, "kolara_wk_1", "KOLARA PATRIKE WEEKEND", "SUNDAY SUPPLEMENT  •  CIVIC FUTURES COVER", m1, true)
	i2, t2 := renderSyntheticNewspaperPage(storageDir, "kolara_wk_2", "KOLARA PATRIKE WEEKEND", "SCIENCE & AGRICULTURE SPREAD  •  PAGE 2", m2, true)

	pages := []models.Page{
		{ID: m1ID, PageNumber: 1, Width: 1200, Height: 1600, ImageURL: i1, ThumbURL: t1},
		{ID: m2ID, PageNumber: 2, Width: 1200, Height: 1600, ImageURL: i2, ThumbURL: t2},
	}
	sections := []models.Section{convertMockArticle(m1ID, 1, m1[0]), convertMockArticle(m2ID, 2, m2[0])}
	ed := &models.Edition{
		TenantID:      tenantID,
		PublicationID: pubID,
		Slug:          "kolara-weekend-" + today,
		Title:         "Kolara Patrike Weekend Supplement",
		EditionDate:   today,
		Status:        "published",
		IsImportant:   true,
		CoverURL:      t1,
	}
	return s.CreateEditionTx(ctx, ed, pages, sections)
}

func convertMockArticle(pageID string, pageNo int, a mockArticleDraw) models.Section {
	boxes := make([]models.SectionBox, 0, len(a.Boxes))
	for i, b := range a.Boxes {
		boxes = append(boxes, models.SectionBox{
			PageID:       pageID,
			PageNumber:   pageNo,
			X:            b.x,
			Y:            b.y,
			Width:        b.w,
			Height:       b.h,
			BoxRole:      b.role,
			ReadingOrder: i + 1,
		})
	}
	summary := a.Subheadline
	if summary == "" && len(a.Body) > 140 {
		summary = a.Body[:140] + "..."
	}
	return models.Section{
		PrimaryPageID: pageID,
		PageNumber:    pageNo,
		Slug:          a.Slug,
		Headline:      a.Headline,
		Subheadline:   a.Subheadline,
		Category:      a.Category,
		BodyUnicode:   a.Body,
		Summary:       summary,
		Boxes:         boxes,
	}
}

func renderSyntheticNewspaperPage(storageDir, filePrefix, masthead, dateline string, articles []mockArticleDraw, isMagazine bool) (string, string) {
	w, h := 1200, 1700
	if isMagazine {
		h = 1600
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := color.RGBA{252, 250, 245, 255}
	if isMagazine {
		bg = color.RGBA{248, 250, 252, 255}
	}
	draw.Draw(img, img.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)

	ttB, _ := opentype.Parse(gobold.TTF)
	ttR, _ := opentype.Parse(goregular.TTF)
	mastFace, _ := opentype.NewFace(ttB, &opentype.FaceOptions{Size: 48, DPI: 72})
	defer mastFace.Close()
	headFace, _ := opentype.NewFace(ttB, &opentype.FaceOptions{Size: 23, DPI: 72})
	defer headFace.Close()
	subFace, _ := opentype.NewFace(ttB, &opentype.FaceOptions{Size: 15, DPI: 72})
	defer subFace.Close()
	bodyFace, _ := opentype.NewFace(ttR, &opentype.FaceOptions{Size: 14, DPI: 72})
	defer bodyFace.Close()

	// Masthead Header
	if isMagazine {
		draw.Draw(img, image.Rect(0, 0, w, 175), &image.Uniform{color.RGBA{15, 23, 42, 255}}, image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(0, 175, w, 183), &image.Uniform{color.RGBA{225, 29, 72, 255}}, image.Point{}, draw.Src)
		seedDrawString(img, masthead, 84, 98, mastFace, color.White)
		seedDrawString(img, dateline, 86, 142, subFace, color.RGBA{203, 213, 225, 255})
	} else {
		draw.Draw(img, image.Rect(48, 28, w-48, 32), &image.Uniform{color.RGBA{17, 24, 39, 255}}, image.Point{}, draw.Src)
		seedDrawString(img, masthead, 300, 92, mastFace, color.RGBA{17, 24, 39, 255})
		draw.Draw(img, image.Rect(48, 112, w-48, 148), &image.Uniform{color.RGBA{185, 28, 28, 255}}, image.Point{}, draw.Src)
		seedDrawString(img, dateline, 68, 136, subFace, color.White)
	}

	// Render each article block cleanly onto the broadsheet canvas
	for _, art := range articles {
		minX, minY, maxX, maxY := 1.0, 1.0, 0.0, 0.0
		for _, b := range art.Boxes {
			if b.x < minX {
				minX = b.x
			}
			if b.y < minY {
				minY = b.y
			}
			if b.x+b.w > maxX {
				maxX = b.x + b.w
			}
			if b.y+b.h > maxY {
				maxY = b.y + b.h
			}
		}
		px0, py0 := int(minX*float64(w)), int(minY*float64(h))
		px1, py1 := int(maxX*float64(w)), int(maxY*float64(h))

		draw.Draw(img, image.Rect(px0, py0, px1, py0+2), &image.Uniform{color.RGBA{156, 163, 175, 255}}, image.Point{}, draw.Src)
		seedDrawString(img, strings.ToUpper(art.Category), px0+8, py0+24, subFace, color.RGBA{185, 28, 28, 255})

		curY := seedWrapText(img, art.Headline, px0+8, py0+56, (px1-px0)-16, 29, 3, headFace, color.RGBA{17, 24, 39, 255})
		if art.Subheadline != "" {
			curY = seedWrapText(img, art.Subheadline, px0+8, curY+8, (px1-px0)-16, 20, 2, subFace, color.RGBA{75, 85, 99, 255})
		}

		if art.AccentPhoto && (py1-curY) > 220 {
			phH := 170
			if isMagazine {
				phH = 340
			}
			phRect := image.Rect(px0+10, curY+10, px1-10, curY+10+phH)
			draw.Draw(img, phRect, &image.Uniform{color.RGBA{30, 58, 138, 255}}, image.Point{}, draw.Src)
			draw.Draw(img, image.Rect(phRect.Min.X+18, phRect.Max.Y-48, phRect.Max.X-18, phRect.Max.Y-14), &image.Uniform{color.RGBA{15, 23, 42, 210}}, image.Point{}, draw.Src)
			seedDrawString(img, "KOLARA PATRIKE PHOTO  •  SPECIAL REPORT", phRect.Min.X+28, phRect.Max.Y-25, subFace, color.White)
			curY += phH + 28
		}

		if len(art.Boxes) >= 3 {
			words := strings.Fields(art.Body)
			mid := len(words) / 2
			col1X := int(art.Boxes[1].x * float64(w))
			col1W := int(art.Boxes[1].w * float64(w))
			col2X := int(art.Boxes[2].x * float64(w))
			col2W := int(art.Boxes[2].w * float64(w))
			colY := int(art.Boxes[1].y * float64(h))
			if curY > colY {
				colY = curY + 8
			}
			maxLines := (py1 - colY) / 21
			seedWrapText(img, strings.Join(words[:mid], " "), col1X+6, colY, col1W-12, 21, maxLines, bodyFace, color.RGBA{31, 41, 55, 255})
			seedWrapText(img, strings.Join(words[mid:], " "), col2X+6, colY, col2W-12, 21, maxLines, bodyFace, color.RGBA{31, 41, 55, 255})
		} else {
			maxLines := (py1 - (curY + 14)) / 22
			if maxLines > 1 {
				seedWrapText(img, art.Body, px0+10, curY+16, (px1-px0)-20, 22, maxLines, bodyFace, color.RGBA{31, 41, 55, 255})
			}
		}
	}

	fullPath := filepath.Join(storageDir, "pages", filePrefix+".jpg")
	thumbPath := filepath.Join(storageDir, "pages", filePrefix+"_thumb.jpg")

	if f, err := os.Create(fullPath); err == nil {
		_ = jpeg.Encode(f, img, &jpeg.Options{Quality: 88})
		_ = f.Close()
	}

	thumb := image.NewRGBA(image.Rect(0, 0, 360, int(float64(h)*(360.0/float64(w)))))
	draw.CatmullRom.Scale(thumb, thumb.Bounds(), img, img.Bounds(), draw.Over, nil)
	if tf, err := os.Create(thumbPath); err == nil {
		_ = jpeg.Encode(tf, thumb, &jpeg.Options{Quality: 80})
		_ = tf.Close()
	}

	return "/media/pages/" + filePrefix + ".jpg", "/media/pages/" + filePrefix + "_thumb.jpg"
}

func renderDemoAdBanner(path string) {
	img := image.NewRGBA(image.Rect(0, 0, 960, 110))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{30, 41, 59, 255}}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 0, 14, 110), &image.Uniform{color.RGBA{245, 158, 11, 255}}, image.Point{}, draw.Src)

	ttB, _ := opentype.Parse(gobold.TTF)
	ttR, _ := opentype.Parse(goregular.TTF)
	f1, _ := opentype.NewFace(ttB, &opentype.FaceOptions{Size: 24, DPI: 72})
	defer f1.Close()
	f2, _ := opentype.NewFace(ttR, &opentype.FaceOptions{Size: 15, DPI: 72})
	defer f2.Close()

	seedDrawString(img, "KOLARA PATRIKE  •  DISPLAY & CLASSIFIED ADVERTISING", 36, 48, f1, color.RGBA{251, 191, 36, 255})
	seedDrawString(img, "Reach Readers Across Kolar District Daily  •  Digital Replica Sponsor Slot ->", 36, 80, f2, color.White)

	if f, err := os.Create(path); err == nil {
		_ = jpeg.Encode(f, img, &jpeg.Options{Quality: 86})
		_ = f.Close()
	}
}

func seedDrawString(dst *image.RGBA, text string, x, y int, face font.Face, col color.Color) {
	d := &font.Drawer{Dst: dst, Src: image.NewUniform(col), Face: face, Dot: fixed.P(x, y)}
	d.DrawString(text)
}

func seedWrapText(dst *image.RGBA, text string, x, y, maxW, lineH, maxLines int, face font.Face, col color.Color) int {
	paragraphs := strings.Split(text, "\n\n")
	drawn := 0
	for _, p := range paragraphs {
		words := strings.Fields(p)
		line := ""
		for _, w := range words {
			cand := w
			if line != "" {
				cand = line + " " + w
			}
			if font.MeasureString(face, cand).Ceil() > maxW && line != "" {
				seedDrawString(dst, line, x, y+drawn*lineH, face, col)
				drawn++
				if drawn >= maxLines {
					return y + drawn*lineH
				}
				line = w
			} else {
				line = cand
			}
		}
		if line != "" && drawn < maxLines {
			seedDrawString(dst, line, x, y+drawn*lineH, face, col)
			drawn++
			if drawn >= maxLines {
				return y + drawn*lineH
			}
		}
	}
	return y + drawn*lineH
}
