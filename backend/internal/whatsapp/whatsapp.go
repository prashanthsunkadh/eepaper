package whatsapp

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"eepaper/internal/clipper"
	"eepaper/internal/config"
	"eepaper/internal/db"
	"eepaper/internal/models"
	"eepaper/internal/pdf"
	"eepaper/internal/security"

	_ "golang.org/x/image/webp"
)

var (
	ErrUnauthorizedSender = errors.New("sender phone number is not authorized for WhatsApp publishing")
	ErrFeatureDisabled    = errors.New("WhatsApp auto-publishing is disabled for this client")
	ErrDuplicateMessage   = errors.New("duplicate WhatsApp message already processed")
)

type IngestJob struct {
	ProviderMsgID string
	SenderPhone   string
	Caption       string
	Filename      string
	PDFPath       string // local temp file on disk
	CleanupTemp   bool
	ReplyPhone    string
}

type IngestResult struct {
	Edition       *models.Edition `json:"edition"`
	PagesCount    int             `json:"pages_count"`
	SectionsCount int             `json:"sections_count"`
	LiveURL       string          `json:"live_url"`
	StudioURL     string          `json:"studio_url"`
	ReplacedOld   bool            `json:"replaced_old"`
}

// Service manages authorized WhatsApp PDF ingestion, bounded 1-worker background queue,
// Meta Cloud API media fetching, and automatic WhatsApp live-link replies.
type Service struct {
	cfg     config.Config
	store   *db.Store
	clipper *clipper.Service
	queue   chan IngestJob
	httpCli *http.Client
	tz      *time.Location
}

func NewService(cfg config.Config, store *db.Store, clipSvc *clipper.Service) *Service {
	tz, err := time.LoadLocation(cfg.DefaultTimezone)
	if err != nil {
		// Default IST (+05:30) fallback on minimal Free-Tier containers without tzdata
		tz = time.FixedZone("IST", 5*3600+30*60)
	}
	s := &Service{
		cfg:     cfg,
		store:   store,
		clipper: clipSvc,
		queue:   make(chan IngestJob, 12),
		httpCli: security.NewSSRFSafeHTTPClient(60*time.Second, cfg.IsProd()),
		tz:      tz,
	}
	go s.workerLoop()
	return s
}

// VerifyMetaSignature validates Meta WhatsApp Cloud API `X-Hub-Signature-256: sha256=<hex>`.
func VerifyMetaSignature(rawBody []byte, sigHeader, appSecret string) bool {
	if appSecret == "" {
		return true
	}
	sigHeader = strings.TrimSpace(sigHeader)
	if !strings.HasPrefix(sigHeader, "sha256=") {
		return false
	}
	gotSig, err := hex.DecodeString(strings.TrimPrefix(sigHeader, "sha256="))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write(rawBody)
	expected := mac.Sum(nil)
	return hmac.Equal(gotSig, expected)
}

func (s *Service) workerLoop() {
	for job := range s.queue {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		res, err := s.ProcessIngestJob(ctx, job)
		cancel()
		if err != nil && !errors.Is(err, ErrDuplicateMessage) {
			log.Printf("[whatsapp] ingest error from %s (%s): %v", job.SenderPhone, job.Filename, err)
			if job.ReplyPhone != "" && !errors.Is(err, ErrUnauthorizedSender) {
				_ = s.sendWhatsAppTextReply(context.Background(), job.ReplyPhone,
					fmt.Sprintf("⚠️ Could not publish %q: %v", job.Filename, err))
			}
		} else if res != nil && job.ReplyPhone != "" {
			statusLabel := "Published Live"
			extraLine := fmt.Sprintf("🌐 Read: %s", res.LiveURL)
			if res.Edition.Status == "draft" {
				statusLabel = "Saved as Draft"
			} else if res.Edition.IsScheduled {
				statusLabel = "Scheduled for Release"
				extraLine = fmt.Sprintf("⏰ Releases At: %s\n🔗 URL (active after cut-off): %s", res.Edition.ScheduledReleaseAt, res.LiveURL)
			}
			msg := fmt.Sprintf(
				"✅ *%s*: %s (%s)\n📄 %d Pages • %d Interactive Stories\n%s\n🛠️ Studio: %s",
				statusLabel, res.Edition.Title, res.Edition.EditionDate,
				res.PagesCount, res.SectionsCount, extraLine, res.StudioURL,
			)
			_ = s.sendWhatsAppTextReply(context.Background(), job.ReplyPhone, msg)
		}
	}
}

// EnqueueMetaCloudWebhook parses an Official Meta WhatsApp Cloud API webhook payload,
// downloads any PDF document sent by an authorized sender, and queues it for 1-at-a-time processing.
func (s *Service) EnqueueMetaCloudWebhook(ctx context.Context, payload []byte) (int, error) {
	var body struct {
		Entry []struct {
			Changes []struct {
				Value struct {
					Messages []struct {
						ID       string `json:"id"`
						From     string `json:"from"`
						Type     string `json:"type"`
						Document struct {
							ID       string `json:"id"`
							Filename string `json:"filename"`
							Caption  string `json:"caption"`
							MimeType string `json:"mime_type"`
						} `json:"document"`
					} `json:"messages"`
				} `json:"value"`
			} `json:"changes"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return 0, err
	}

	queued := 0
	for _, ent := range body.Entry {
		for _, ch := range ent.Changes {
			for _, msg := range ch.Value.Messages {
				if msg.Type != "document" {
					continue
				}
				if msg.Document.MimeType != "" && !strings.Contains(strings.ToLower(msg.Document.MimeType), "pdf") &&
					!strings.HasSuffix(strings.ToLower(msg.Document.Filename), ".pdf") {
					continue
				}

				normPhone := NormalizePhoneE164(msg.From)
				if _, err := s.store.FindActiveWhatsAppSenderByPhone(ctx, normPhone); err != nil {
					_ = s.store.CreateWhatsAppIngestLog(ctx, &models.WhatsAppIngestLog{
						ProviderMsgID: msg.ID,
						SenderPhone:   normPhone,
						Caption:       msg.Document.Caption,
						Filename:      msg.Document.Filename,
						Status:        "rejected",
						ErrorMsg:      "unauthorized sender phone",
					})
					continue
				}

				if msg.ID != "" && s.store.HasProcessedWhatsAppMsg(ctx, msg.ID) {
					continue
				}

				// Download media in background so webhook responds 200 OK in <5 ms
				docCopy := msg
				queued++
				go func() {
					dlCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
					defer cancel()
					tmpPDF, err := s.downloadMetaMediaToTemp(dlCtx, docCopy.Document.ID)
					if err != nil {
						log.Printf("[whatsapp] failed downloading Meta media %s: %v", docCopy.Document.ID, err)
						return
					}
					fname := docCopy.Document.Filename
					if fname == "" {
						fname = "whatsapp_edition.pdf"
					}
					s.queue <- IngestJob{
						ProviderMsgID: docCopy.ID,
						SenderPhone:   normPhone,
						Caption:       docCopy.Document.Caption,
						Filename:      fname,
						PDFPath:       tmpPDF,
						CleanupTemp:   true,
						ReplyPhone:    normPhone,
					}
				}()
			}
		}
	}
	return queued, nil
}

// ProcessIngestJob executes synchronous validation, date parsing, headless PDF rendering,
// layout-aware auto-sectioning, same-date edition replacement, and audit logging.
func (s *Service) ProcessIngestJob(ctx context.Context, job IngestJob) (*IngestResult, error) {
	if job.CleanupTemp && job.PDFPath != "" {
		defer os.Remove(job.PDFPath)
	}

	normPhone := NormalizePhoneE164(job.SenderPhone)
	if job.ProviderMsgID != "" && s.store.HasProcessedWhatsAppMsg(ctx, job.ProviderMsgID) {
		return nil, ErrDuplicateMessage
	}

	sender, err := s.store.FindActiveWhatsAppSenderByPhone(ctx, normPhone)
	if err != nil {
		_ = s.store.CreateWhatsAppIngestLog(ctx, &models.WhatsAppIngestLog{
			ProviderMsgID: job.ProviderMsgID,
			SenderPhone:   normPhone,
			Caption:       job.Caption,
			Filename:      job.Filename,
			Status:        "rejected",
			ErrorMsg:      ErrUnauthorizedSender.Error(),
		})
		return nil, ErrUnauthorizedSender
	}

	tenant, err := s.store.GetTenantByID(ctx, sender.TenantID)
	if err != nil {
		return nil, fmt.Errorf("tenant not found: %w", err)
	}
	if !tenant.Effective.WhatsAppAutoPublish {
		_ = s.store.CreateWhatsAppIngestLog(ctx, &models.WhatsAppIngestLog{
			TenantID:      tenant.ID,
			ProviderMsgID: job.ProviderMsgID,
			SenderPhone:   normPhone,
			Caption:       job.Caption,
			Filename:      job.Filename,
			Status:        "rejected",
			ErrorMsg:      ErrFeatureDisabled.Error(),
		})
		return nil, ErrFeatureDisabled
	}

	nowLocal := time.Now().In(tenant.LoadPublishLocation())
	edDate, title, pubHint := ParseEditionDateAndTitle(job.Caption, job.Filename, nowLocal)

	// Resolve target publication (pubHint override -> sender's default -> tenant's default)
	pubID := sender.PublicationID
	pubs, _ := s.store.ListPublications(ctx, tenant.ID)
	if len(pubs) == 0 {
		return nil, errors.New("tenant has no publications configured")
	}
	if pubHint != "" {
		for _, p := range pubs {
			if strings.EqualFold(p.Slug, pubHint) {
				pubID = p.ID
				break
			}
		}
	}
	validPub := false
	for _, p := range pubs {
		if p.ID == pubID {
			validPub = true
			break
		}
	}
	if !validPub {
		pubID = pubs[0].ID
	}

	editionID := db.NewID()
	edDir := filepath.Join(s.cfg.StorageDir, "pages", editionID)
	if err := os.MkdirAll(edDir, 0o755); err != nil {
		return nil, fmt.Errorf("create edition storage dir: %w", err)
	}

	var pdfURL string
	if tenant.Effective.KeepRawPDF {
		rawDest := filepath.Join(edDir, "original.pdf")
		if srcBytes, err := os.ReadFile(job.PDFPath); err == nil {
			if os.WriteFile(rawDest, srcBytes, 0o644) == nil {
				pdfURL = fmt.Sprintf("/media/pages/%s/original.pdf", editionID)
			}
		}
	}

	headlessPages, err := pdf.ProcessPDFFileHeadless(ctx, job.PDFPath, edDir)
	if err != nil {
		_ = os.RemoveAll(edDir)
		_ = s.store.CreateWhatsAppIngestLog(ctx, &models.WhatsAppIngestLog{
			TenantID:      tenant.ID,
			ProviderMsgID: job.ProviderMsgID,
			SenderPhone:   normPhone,
			Caption:       job.Caption,
			Filename:      job.Filename,
			EditionDate:   edDate,
			Status:        "failed",
			ErrorMsg:      err.Error(),
		})
		return nil, err
	}

	var pages []models.Page
	var allSections []models.Section

	for _, hp := range headlessPages {
		pageID := db.NewID()
		imgURL := fmt.Sprintf("/media/pages/%s/%s", editionID, hp.ImageFile)
		thumbURL := imgURL
		if hp.ThumbFile != "" {
			thumbURL = fmt.Sprintf("/media/pages/%s/%s", editionID, hp.ThumbFile)
		}
		pages = append(pages, models.Page{
			ID:         pageID,
			TenantID:   tenant.ID,
			EditionID:  editionID,
			PageNumber: hp.PageNumber,
			Width:      hp.Width,
			Height:     hp.Height,
			ImageURL:   imgURL,
			ThumbURL:   thumbURL,
		})

		if tenant.Effective.AutoSectioning {
			var decodedImg image.Image
			if len(hp.Glyphs) < 4 && hp.ImageFile != "" {
				if f, err := os.Open(filepath.Join(edDir, hp.ImageFile)); err == nil {
					decodedImg, _, _ = image.Decode(f)
					_ = f.Close()
				}
			}
			secs := pdf.AutoSectionPageWithLayout(pageID, hp.PageNumber, hp.Glyphs, hp.Layout, decodedImg, tenant.Effective.LegacyIndicConverter)
			allSections = append(allSections, secs...)
		}
	}

	// Replace existing same-date edition for this publication if configured on the sender
	replacedOld := false
	if sender.ReplaceSameDate {
		existing, _ := s.store.ListEditions(ctx, tenant.ID, pubID, edDate, true)
		for _, old := range existing {
			_ = s.store.DeleteEdition(ctx, tenant.ID, old.ID)
			_ = os.RemoveAll(filepath.Join(s.cfg.StorageDir, "pages", old.ID))
			replacedOld = true
		}
	}

	status := sender.DefaultStatus
	if status != "draft" {
		status = "published"
	}
	slug := fmt.Sprintf("%s-%s-%s", pdf.MakeSlug(title, "edition"), edDate, editionID[:6])
	ed := &models.Edition{
		ID:            editionID,
		TenantID:      tenant.ID,
		PublicationID: pubID,
		Slug:          slug,
		Title:         title,
		EditionDate:   edDate,
		Status:        status,
		PageCount:     len(pages),
		CoverURL:      pages[0].ThumbURL,
		PDFURL:        pdfURL,
	}

	if err := s.store.CreateEditionTx(ctx, ed, pages, allSections); err != nil {
		_ = os.RemoveAll(edDir)
		return nil, err
	}

	tenant.AnnotateEditionSchedule(ed, time.Now())
	logStatus := status
	if ed.IsScheduled {
		logStatus = "scheduled"
	}

	_ = s.store.CreateWhatsAppIngestLog(ctx, &models.WhatsAppIngestLog{
		TenantID:      tenant.ID,
		ProviderMsgID: job.ProviderMsgID,
		SenderPhone:   normPhone,
		Caption:       job.Caption,
		Filename:      job.Filename,
		EditionDate:   edDate,
		EditionID:     ed.ID,
		EditionSlug:   ed.Slug,
		PagesCount:    len(pages),
		SectionsCount: len(allSections),
		Status:        logStatus,
	})

	baseURL := s.cfg.PublicBaseURL
	tenantQuery := ""
	if tenant.Domain != "" {
		baseURL = "https://" + tenant.Domain
	} else if tenant.Slug != "" {
		tenantQuery = "?tenant=" + tenant.Slug
	}
	liveURL := fmt.Sprintf("%s/e/%s%s", baseURL, ed.Slug, tenantQuery)
	studioURL := fmt.Sprintf("%s/admin%s", baseURL, tenantQuery)

	return &IngestResult{
		Edition:       ed,
		PagesCount:    len(pages),
		SectionsCount: len(allSections),
		LiveURL:       liveURL,
		StudioURL:     studioURL,
		ReplacedOld:   replacedOld,
	}, nil
}

func (s *Service) downloadMetaMediaToTemp(ctx context.Context, mediaID string) (string, error) {
	if s.cfg.WhatsAppAccessToken == "" {
		return "", errors.New("WHATSAPP_ACCESS_TOKEN is not configured")
	}
	metaURL := fmt.Sprintf("https://graph.facebook.com/v21.0/%s", mediaID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metaURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+s.cfg.WhatsAppAccessToken)
	resp, err := s.httpCli.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return "", fmt.Errorf("meta media lookup HTTP %d: %s", resp.StatusCode, string(b))
	}
	var info struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil || info.URL == "" {
		return "", errors.New("invalid meta media response")
	}
	return s.DownloadPDFURLToTemp(ctx, info.URL, "Bearer "+s.cfg.WhatsAppAccessToken)
}

func (s *Service) DownloadPDFURLToTemp(ctx context.Context, fileURL, authHeader string) (string, error) {
	if err := security.ValidateSafeExternalFetchURL(fileURL, s.cfg.IsProd()); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fileURL, nil)
	if err != nil {
		return "", err
	}
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	resp, err := s.httpCli.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("download pdf HTTP %d", resp.StatusCode)
	}

	tmpDir := filepath.Join(s.cfg.DataDir, "tmp")
	_ = os.MkdirAll(tmpDir, 0o755)
	f, err := os.CreateTemp(tmpDir, "wa_pdf_*.pdf")
	if err != nil {
		return "", err
	}
	// Cap PDF size at 64 MiB to protect disk/RAM on 1GB Free-Tier VMs
	n, err := io.Copy(f, io.LimitReader(resp.Body, 64<<20))
	_ = f.Close()
	if err != nil || n < 16 {
		_ = os.Remove(f.Name())
		return "", fmt.Errorf("invalid downloaded pdf (%d bytes): %v", n, err)
	}
	return f.Name(), nil
}

func (s *Service) sendWhatsAppTextReply(ctx context.Context, toPhoneE164, text string) error {
	if s.cfg.WhatsAppAccessToken == "" || s.cfg.WhatsAppPhoneNumberID == "" {
		return nil
	}
	apiURL := fmt.Sprintf("https://graph.facebook.com/v21.0/%s/messages", s.cfg.WhatsAppPhoneNumberID)
	payload, _ := json.Marshal(map[string]any{
		"messaging_product": "whatsapp",
		"to":                toPhoneE164,
		"type":              "text",
		"text": map[string]any{
			"preview_url": true,
			"body":        text,
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.cfg.WhatsAppAccessToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.httpCli.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}
