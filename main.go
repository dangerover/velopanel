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
	"strings"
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
		// Read the bootstrap password from the protected credentials file.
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

	go srv.MonitorHosting(bgCtx)
	baseHandler := srv.Routes()
	adminHandler := api.WithPanelMode("admin", baseHandler)
	hostingHandler := api.WithPanelMode("hosting", baseHandler)

	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           adminHandler,
		ReadHeaderTimeout: 15 * time.Second,
	}

	hostingHTTPSrv := &http.Server{
		Addr:              cfg.HostingAddr,
		Handler:           hostingHandler,
		ReadHeaderTimeout: 15 * time.Second,
	}

	// SNI-aware Direct HTTPS Certificate Resolver (supports per-domain Let's Encrypt on :2083/:8443,
	// server Hostname Let's Encrypt cert, and fallback self-signed /etc/velopanel/ssl/default.crt)
	type cachedCertEntry struct {
		modTime time.Time
		cert    *tls.Certificate
	}
	var certMu sync.RWMutex
	certCache := map[string]cachedCertEntry{}

	loadCachedCert := func(certPath, keyPath string) (*tls.Certificate, error) {
		fi, err := os.Stat(certPath)
		if err != nil {
			return nil, err
		}
		certMu.RLock()
		if entry, ok := certCache[certPath]; ok && fi.ModTime().Equal(entry.modTime) && entry.cert != nil {
			c := entry.cert
			certMu.RUnlock()
			return c, nil
		}
		certMu.RUnlock()

		pair, err := tls.LoadX509KeyPair(certPath, keyPath)
		if err != nil {
			return nil, err
		}
		certMu.Lock()
		certCache[certPath] = cachedCertEntry{modTime: fi.ModTime(), cert: &pair}
		certMu.Unlock()
		return &pair, nil
	}

	getTLSCert := func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		// 1. Per-domain SNI Let's Encrypt cert (e.g. https://customerdomain.com:2083)
		if hello != nil {
			sni := strings.ToLower(strings.TrimSpace(hello.ServerName))
			sni = strings.TrimPrefix(sni, "www.")
			if sni != "" && !strings.Contains(sni, "..") && !strings.ContainsAny(sni, "/\\") {
				leCert := fmt.Sprintf("/etc/letsencrypt/live/%s/fullchain.pem", sni)
				leKey := fmt.Sprintf("/etc/letsencrypt/live/%s/privkey.pem", sni)
				if c, err := loadCachedCert(leCert, leKey); err == nil {
					return c, nil
				}
			}
		}
		// 2. Server Hostname Let's Encrypt cert
		hCfg := st.GetHostnameConfig()
		if hCfg.Domain != "" && hCfg.SSLEnabled {
			certPath := fmt.Sprintf("/etc/letsencrypt/live/%s/fullchain.pem", hCfg.Domain)
			keyPath := fmt.Sprintf("/etc/letsencrypt/live/%s/privkey.pem", hCfg.Domain)
			if c, err := loadCachedCert(certPath, keyPath); err == nil {
				return c, nil
			}
		}
		// 3. Fallback default self-signed certificate so IP-based HTTPS (:2083/:8443) always works
		if c, err := loadCachedCert("/etc/velopanel/ssl/default.crt", "/etc/velopanel/ssl/default.key"); err == nil {
			return c, nil
		}
		return nil, errors.New("no TLS certificate available")
	}

	tlsCfg := &tls.Config{
		MinVersion:     tls.VersionTLS12,
		GetCertificate: getTLSCert,
	}

	httpsSrv := &http.Server{
		Addr:              cfg.TLSAddr,
		Handler:           adminHandler,
		ReadHeaderTimeout: 15 * time.Second,
		TLSConfig:         tlsCfg,
	}

	hostingHTTPSSrv := &http.Server{
		Addr:              cfg.HostingTLSAddr,
		Handler:           hostingHandler,
		ReadHeaderTimeout: 15 * time.Second,
		TLSConfig:         tlsCfg,
	}

	go func() {
		log.Printf("VeloPanel v%s started | mode=%s | admin=%s/%s | hosting=%s/%s",
			cfg.Version, cfg.Mode, cfg.Addr, cfg.TLSAddr, cfg.HostingAddr, cfg.HostingTLSAddr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("admin listen error: %v", err)
		}
	}()

	if cfg.HostingAddr != "" && cfg.HostingAddr != cfg.Addr {
		go func() {
			if err := hostingHTTPSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Printf("Hosting Panel HTTP listener (%s) error: %v", cfg.HostingAddr, err)
			}
		}()
	}

	if cfg.Mode == "linux" && cfg.TLSAddr != "" {
		go func() {
			ln, err := tls.Listen("tcp", cfg.TLSAddr, httpsSrv.TLSConfig)
			if err != nil {
				log.Printf("Admin Direct HTTPS listener (%s) skipped: %v", cfg.TLSAddr, err)
				return
			}
			if err := httpsSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
				log.Printf("Admin Direct HTTPS server error: %v", err)
			}
		}()
	}

	if cfg.Mode == "linux" && cfg.HostingTLSAddr != "" && cfg.HostingTLSAddr != cfg.TLSAddr {
		go func() {
			ln, err := tls.Listen("tcp", cfg.HostingTLSAddr, hostingHTTPSSrv.TLSConfig)
			if err != nil {
				log.Printf("Hosting Panel HTTPS listener (%s) skipped: %v", cfg.HostingTLSAddr, err)
				return
			}
			if err := hostingHTTPSSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
				log.Printf("Hosting Panel HTTPS server error: %v", err)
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
	_ = hostingHTTPSrv.Shutdown(ctx)
	_ = hostingHTTPSSrv.Shutdown(ctx)
	log.Println("VeloPanel stopped.")
}
