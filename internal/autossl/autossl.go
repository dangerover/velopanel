package autossl

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"velopanel/internal/driver"
	"velopanel/internal/store"
)

type Service struct {
	store  *store.Store
	driver driver.Driver

	mu       sync.RWMutex
	running  bool
	liveLog  strings.Builder
	lastDate string
}

func New(st *store.Store, drv driver.Driver) *Service {
	return &Service{
		store:  st,
		driver: drv,
	}
}

func (s *Service) Start(ctx context.Context) {
	_ = s.driver.EnsureAutoSSLSystemHook()
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				cfg := s.store.GetAutoSSL()
				if !cfg.Enabled {
					continue
				}
				today := now.Format("2006-01-02")
				s.mu.RLock()
				alreadyRan := s.lastDate == today
				isRunning := s.running
				s.mu.RUnlock()

				if !alreadyRan && !isRunning && now.Hour() == cfg.DailyHour && now.Minute() == cfg.DailyMinute {
					s.mu.Lock()
					s.lastDate = today
					s.mu.Unlock()
					_ = s.Trigger("Gunluk Otomatik Zamanlayici")
				}
			}
		}
	}()
}

func (s *Service) IsRunning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running
}

func (s *Service) LiveLog() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.liveLog.String()
}

func (s *Service) NextRunAt(cfg store.AutoSSLConfig) string {
	if !cfg.Enabled {
		return "Devre disi"
	}
	now := time.Now()
	next := time.Date(now.Year(), now.Month(), now.Day(), cfg.DailyHour, cfg.DailyMinute, 0, 0, now.Location())
	if !next.After(now) {
		next = next.Add(24 * time.Hour)
	}
	return next.Format("2006-01-02 15:04")
}

func (s *Service) appendLog(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.liveLog.WriteString(line)
	if !strings.HasSuffix(line, "\n") {
		s.liveLog.WriteByte('\n')
	}
}

func (s *Service) Trigger(reason string) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return errors.New("AutoSSL islemi zaten calisiyor")
	}
	s.running = true
	s.liveLog.Reset()
	s.mu.Unlock()

	go s.runSweep(reason)
	return nil
}

func (s *Service) runSweep(reason string) {
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()

	cfg := s.store.GetAutoSSL()
	startTime := time.Now().Format("2006-01-02 15:04:05")
	s.appendLog(fmt.Sprintf("=== AutoSSL Baslatildi (%s) [%s] ===", reason, startTime))

	if err := s.driver.EnsureAutoSSLSystemHook(); err != nil {
		s.appendLog("Uyari (Certbot hook): " + err.Error())
	}

	// 1. Renew all existing certificates
	s.appendLog("[1/2] Mevcut Let's Encrypt sertifikalari yenileniyor (certbot renew)...")
	hadError := false
	renewOut, err := s.driver.RenewAllSSL()
	if err != nil {
		hadError = true
		s.appendLog("Yenileme hatasi: " + err.Error())
	}
	if strings.TrimSpace(renewOut) != "" {
		s.appendLog(strings.TrimSpace(renewOut))
	}

	// 2. Check all sites for expiry updates or auto-issuance
	sites := s.store.ListSites()
	serverIP := s.driver.GetServerPublicIP()
	s.appendLog(fmt.Sprintf("[2/2] %d site taraniyor (Sunucu IP: %s)...", len(sites), serverIP))

	var results []store.AutoSSLSiteResult
	for i := range sites {
		site := sites[i]
		if site.SSLEnabled {
			info, _ := s.driver.CheckSSLInfo(site.Domain)
			if info != nil && info.Enabled {
				if info.ExpiresAt != "" {
					site.SSLExpiresAt = info.ExpiresAt
				}
				if info.Issuer != "" {
					site.SSLIssuer = info.Issuer
				}
				_ = s.store.UpsertSite(site)
			}
			msg := "Sertifika gecerli"
			if site.SSLExpiresAt != "" {
				msg += " (Bitis: " + site.SSLExpiresAt + ")"
			}
			s.appendLog(fmt.Sprintf("  [OK] %s: %s", site.Domain, msg))
			results = append(results, store.AutoSSLSiteResult{
				Domain:  site.Domain,
				Action:  "valid",
				Message: msg,
			})
			continue
		}

		if !cfg.AutoIssueNew {
			results = append(results, store.AutoSSLSiteResult{
				Domain:  site.Domain,
				Action:  "skipped_dns",
				Message: "Yeni SSL otomatik kurulumu kapali",
			})
			continue
		}

		// Verify DNS A record points to this server before contacting Let's Encrypt (skip in mock mode)
		if s.driver.Mode() == "linux" && serverIP != "" && !domainPointsToIP(site.Domain, serverIP) {
			msg := fmt.Sprintf("DNS A kaydi bu sunucuya (%s) yonlenmedigi icin atlandi", serverIP)
			s.appendLog(fmt.Sprintf("  [ATLANDI] %s: %s", site.Domain, msg))
			results = append(results, store.AutoSSLSiteResult{
				Domain:  site.Domain,
				Action:  "skipped_dns",
				Message: msg,
			})
			continue
		}

		s.appendLog(fmt.Sprintf("  [KURULUYOR] %s icin Let's Encrypt SSL aliniyor...", site.Domain))
		res, err := s.driver.IssueSSL(&site, cfg.Email)
		if err != nil {
			hadError = true
			s.appendLog(fmt.Sprintf("  [HATA] %s: %s", site.Domain, err.Error()))
			results = append(results, store.AutoSSLSiteResult{
				Domain:  site.Domain,
				Action:  "error",
				Message: err.Error(),
			})
			continue
		}
		site.SSLEnabled = true
		site.ForceHTTPS = cfg.ForceHTTPSNew
		site.SSLIssuer = res.Issuer
		site.SSLExpiresAt = res.ExpiresAt
		_ = s.driver.UpdateSiteConfig(&site)
		_ = s.store.UpsertSite(site)
		msg := "AutoSSL ile yeni sertifika kuruldu (Bitis: " + res.ExpiresAt + ")"
		s.appendLog(fmt.Sprintf("  [KURULDU] %s: %s", site.Domain, msg))
		results = append(results, store.AutoSSLSiteResult{
			Domain:  site.Domain,
			Action:  "issued",
			Message: msg,
		})
	}

	// Also refresh Server Hostname SSL status if configured
	hCfg := s.store.GetHostnameConfig()
	if hCfg.Domain != "" {
		if hCfg.SSLEnabled {
			if info, err := s.driver.CheckSSLInfo(hCfg.Domain); err == nil && info != nil && info.Enabled {
				if info.ExpiresAt != "" {
					hCfg.SSLExpiresAt = info.ExpiresAt
				}
				if info.Issuer != "" {
					hCfg.SSLIssuer = info.Issuer
				}
				_ = s.store.SetHostnameConfig(hCfg)
				s.appendLog(fmt.Sprintf("  [OK] Hostname (%s): Certificate valid (Expires: %s)", hCfg.Domain, hCfg.SSLExpiresAt))
			}
		} else if cfg.AutoIssueNew && (s.driver.Mode() != "linux" || (serverIP != "" && domainPointsToIP(hCfg.Domain, serverIP))) {
			s.appendLog(fmt.Sprintf("  [ISSUING] Hostname (%s): Requesting Let's Encrypt SSL...", hCfg.Domain))
			if res, err := s.driver.IssueHostnameSSL(&hCfg, sites, cfg.Email); err == nil {
				_ = s.store.SetHostnameConfig(hCfg)
				s.appendLog(fmt.Sprintf("  [ISSUED] Hostname (%s): SSL installed (Expires: %s)", hCfg.Domain, res.ExpiresAt))
			} else {
				s.appendLog(fmt.Sprintf("  [WARN] Hostname (%s): %s", hCfg.Domain, err.Error()))
			}
		}
	}

	s.appendLog("=== AutoSSL Tamamlandi ===")

	finalCfg := s.store.GetAutoSSL()
	finalCfg.LastRunAt = time.Now().Format("2006-01-02 15:04:05")
	if hadError {
		finalCfg.LastStatus = "warning"
	} else {
		finalCfg.LastStatus = "ok"
	}
	finalCfg.LastLog = s.LiveLog()
	finalCfg.LastResults = results
	_ = s.store.SetAutoSSL(finalCfg)
	s.store.LogActivity("autossl_run", "AutoSSL", finalCfg.LastStatus, fmt.Sprintf("%s — %d site kontrol edildi", reason, len(sites)))
}

func domainPointsToIP(domain, serverIP string) bool {
	ips, err := net.LookupIP(domain)
	if err != nil {
		return false
	}
	for _, ip := range ips {
		if ip.String() == serverIP {
			return true
		}
	}
	return false
}
