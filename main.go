package main

import (
	"context"
	"crypto/tls"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"velopanel/internal/api"
	"velopanel/internal/auth"
	"velopanel/internal/autossl"
	"velopanel/internal/backup"
	"velopanel/internal/config"
	"velopanel/internal/driver"
	"velopanel/internal/store"
)

//go:embed all:web/dist
var embeddedUI embed.FS

func main() {
	cfg := config.Load()

	st, err := store.Open(cfg.DataDir)
	if err != nil {
		log.Fatalf("store open error: %v", err)
	}

	// Bootstrap admin account on first launch
	if !st.HasAdmin() {
		pass := cfg.AdminPassword
		if pass == "" {
			pass = auth.GenerateRandomPassword(14)
		}
		hash, err := auth.HashPassword(pass)
		if err != nil {
			log.Fatalf("password hash error: %v", err)
		}
		if err := st.SetAdmin(cfg.AdminUser, hash); err != nil {
			log.Fatalf("admin init error: %v", err)
		}
		credFile := filepath.Join(cfg.DataDir, "initial-credentials.txt")
		_ = os.WriteFile(credFile, []byte(fmt.Sprintf("username=%s\npassword=%s\n", cfg.AdminUser, pass)), 0600)
		log.Printf("==============================================")
		log.Printf("VeloPanel Ilk Yonetici Hesabi Olusturuldu:")
		log.Printf("  Kullanici : %s", cfg.AdminUser)
		log.Printf("  Sifre     : %s", pass)
		log.Printf("  Kayit     : %s", credFile)
		log.Printf("==============================================")
	}

	var drv driver.Driver
	if cfg.Mode == "linux" {
		drv = driver.NewLinuxDriver(cfg.WWWRoot)
	} else {
		drv = driver.NewMockDriver(cfg.WWWRoot)
	}
	drv.SetActiveEngine(st.GetWebEngine())
	drv.SetHostnameConfig(st.GetHostnameConfig())
	_ = drv.EnsureDefaultVHost(st.ListSites())
	_ = drv.SyncCronJobs(st.ListCronJobs(""))

	uiFS, err := fs.Sub(embeddedUI, "web/dist")
	if err != nil {
		log.Fatalf("embedded UI error: %v", err)
	}

	autoSSL := autossl.New(st, drv)
	backupSched := backup.New(st, drv, cfg.DataDir)
	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()
	autoSSL.Start(bgCtx)
	backupSched.Start(bgCtx)

	authMgr := auth.NewManager(cfg.SessionSecret)
	srv := api.NewServer(cfg, st, authMgr, drv, autoSSL, backupSched, uiFS)

	handler := srv.Routes()
	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 15 * time.Second,
	}

	// Companion Direct HTTPS Server (:8443) with zero-downtime Let's Encrypt cert hot-reload
	var certMu sync.RWMutex
	var cachedDomain string
	var cachedModTime time.Time
	var cachedCert *tls.Certificate

	getHostnameCert := func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		hCfg := st.GetHostnameConfig()
		if hCfg.Domain == "" || !hCfg.SSLEnabled {
			return nil, errors.New("hostname SSL is not configured")
		}
		certPath := fmt.Sprintf("/etc/letsencrypt/live/%s/fullchain.pem", hCfg.Domain)
		keyPath := fmt.Sprintf("/etc/letsencrypt/live/%s/privkey.pem", hCfg.Domain)
		fi, err := os.Stat(certPath)
		if err != nil {
			return nil, err
		}
		certMu.RLock()
		if cachedCert != nil && cachedDomain == hCfg.Domain && fi.ModTime().Equal(cachedModTime) {
			c := cachedCert
			certMu.RUnlock()
			return c, nil
		}
		certMu.RUnlock()

		pair, err := tls.LoadX509KeyPair(certPath, keyPath)
		if err != nil {
			return nil, err
		}
		certMu.Lock()
		cachedDomain = hCfg.Domain
		cachedModTime = fi.ModTime()
		cachedCert = &pair
		certMu.Unlock()
		return &pair, nil
	}

	httpsSrv := &http.Server{
		Addr:              cfg.TLSAddr,
		Handler:           handler,
		ReadHeaderTimeout: 15 * time.Second,
		TLSConfig: &tls.Config{
			MinVersion:     tls.VersionTLS12,
			GetCertificate: getHostnameCert,
		},
	}

	go func() {
		log.Printf("VeloPanel v%s started | mode=%s | http=%s | https=%s", cfg.Version, cfg.Mode, cfg.Addr, cfg.TLSAddr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen error: %v", err)
		}
	}()

	if cfg.Mode == "linux" && cfg.TLSAddr != "" {
		go func() {
			ln, err := tls.Listen("tcp", cfg.TLSAddr, httpsSrv.TLSConfig)
			if err != nil {
				log.Printf("Direct HTTPS listener (%s) skipped: %v", cfg.TLSAddr, err)
				return
			}
			if err := httpsSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
				log.Printf("Direct HTTPS server error: %v", err)
			}
		}()
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	_ = httpsSrv.Shutdown(ctx)
	log.Println("VeloPanel stopped.")
}
