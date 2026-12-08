package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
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

	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 15 * time.Second,
	}

	go func() {
		log.Printf("VeloPanel v%s baslatildi | mod=%s | adres=%s", cfg.Version, cfg.Mode, cfg.Addr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	log.Println("VeloPanel durduruldu.")
}
