package main

import (
	"context"
	"crypto/tls"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"eepaper/internal/clipper"
	"eepaper/internal/config"
	"eepaper/internal/db"
	"eepaper/internal/server"

	"golang.org/x/crypto/acme/autocert"
)

//go:embed all:dist
var embeddedDist embed.FS

func main() {
	cfg := config.Load()
	if err := cfg.ValidateForStartup(); err != nil {
		log.Fatalf("startup security check failed: %v", err)
	}

	// Enforce soft memory ceiling so Free-Tier 1GB RAM VMs (GCP e2-micro / AWS t3.micro) never OOM
	debug.SetMemoryLimit(cfg.MemLimitMB * 1024 * 1024)

	if err := os.MkdirAll(cfg.StorageDir, 0o755); err != nil {
		log.Fatalf("failed to create storage directory: %v", err)
	}

	store, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("failed to open sqlite store: %v", err)
	}
	defer store.Close()

	if cfg.IsProd() {
		genPass, created, err := store.EnsureProductionBootstrap(context.Background(), cfg.StorageDir, cfg.SuperAdminUser, cfg.SuperAdminPassword)
		if err != nil {
			log.Fatalf("failed production bootstrap: %v", err)
		}
		if created && genPass != "" {
			log.Printf("==================================================================")
			log.Printf("INITIAL SUPERADMIN CREATED -> user: %s | one-time password: %s", cfg.SuperAdminUser, genPass)
			log.Printf("Store this password immediately; it will never be printed again.")
			log.Printf("==================================================================")
		}
	} else {
		if err := store.EnsureSeeded(context.Background(), cfg.StorageDir); err != nil {
			log.Printf("warning: initial demo seed skipped or partial: %v", err)
		}
	}
	if converted := store.ConvertExistingNudiSections(context.Background()); converted > 0 {
		log.Printf("converted %d legacy Nudi/Baraha sections to clean Unicode Kannada", converted)
	}

	uiSubFS, err := fs.Sub(embeddedDist, "dist")
	if err != nil {
		log.Fatalf("failed to mount embedded UI assets: %v", err)
	}

	clipSvc := clipper.NewService(cfg.StorageDir)
	app := server.NewApp(cfg, store, clipSvc, uiSubFS)
	handler := app.Router()

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       120 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	var acmeHTTPSrv *http.Server
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		if cfg.AutoTLS {
			certMgr := &autocert.Manager{
				Prompt: autocert.AcceptTOS,
				Email:  cfg.ACMEEmail,
				Cache:  autocert.DirCache(filepath.Join(cfg.DataDir, "certs")),
				HostPolicy: func(ctx context.Context, host string) error {
					if cfg.PlatformDomain != "" && strings.EqualFold(db.NormalizeDomainHost(host), cfg.PlatformDomain) {
						return nil
					}
					t, matched, err := store.ResolveTenantByCustomDomain(ctx, host)
					if err != nil || !matched || t.Status == "suspended" {
						return fmt.Errorf("host %q not registered as active client domain", host)
					}
					return nil
				},
			}
			srv.Addr = ":443"
			srv.TLSConfig = &tls.Config{GetCertificate: certMgr.GetCertificate, MinVersion: tls.VersionTLS12}
			acmeHTTPSrv = &http.Server{
				Addr:              ":80",
				Handler:           certMgr.HTTPHandler(nil),
				ReadHeaderTimeout: 10 * time.Second,
			}
			go func() {
				if err := acmeHTTPSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
					log.Printf("ACME HTTP-01 (:80) listener error: %v", err)
				}
			}()
			log.Printf("ee-paper monolith listening on https://0.0.0.0:443 (Auto-TLS enabled, GOMEMLIMIT=%dMiB)", cfg.MemLimitMB)
			if err := srv.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
				log.Fatalf("HTTPS server error: %v", err)
			}
			return
		}

		if cfg.IsProd() {
			log.Printf("ee-paper monolith running in PRODUCTION mode at http://0.0.0.0:%s (SQLite WAL: %s, GOMEMLIMIT=%dMiB)", cfg.Port, cfg.DBPath, cfg.MemLimitMB)
		} else {
			log.Printf("ee-paper monolith running at http://localhost:%s (SQLite WAL: %s, GOMEMLIMIT=%dMiB)", cfg.Port, cfg.DBPath, cfg.MemLimitMB)
			log.Printf("  -> Reader Portal:       http://localhost:%s", cfg.Port)
			log.Printf("  -> Client Admin Studio: http://localhost:%s/admin       (admin / Admin@123)", cfg.Port)
			log.Printf("  -> Platform SuperAdmin: http://localhost:%s/superadmin  (superadmin / SuperAdmin@123)", cfg.Port)
		}
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	<-stop
	log.Println("shutting down ee-paper gracefully...")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if acmeHTTPSrv != nil {
		_ = acmeHTTPSrv.Shutdown(ctx)
	}
	_ = srv.Shutdown(ctx)
}
