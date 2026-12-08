package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"velopanel/internal/driver"
	"velopanel/internal/store"
)

func (s *Server) handleGetHostname(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.GetHostnameConfig()
	st, err := s.driver.GetHostnameStatus(cfg)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// List managed DNS zones so UI can offer 1-click A record creation
	zones := s.store.ListDNSZones("")
	zoneDomains := make([]string, 0, len(zones))
	for _, z := range zones {
		zoneDomains = append(zoneDomains, z.Domain)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"hostname":      st,
		"managed_zones": zoneDomains,
	})
}

func (s *Server) handleUpdateHostname(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Domain       string `json:"domain"`
		ForceHTTPS   *bool  `json:"force_https"`
		SyncPureFTPd *bool  `json:"sync_pureftpd"`
		Email        string `json:"email"`
		AutoAddDNS   bool   `json:"auto_add_dns"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request payload")
		return
	}

	cur := s.store.GetHostnameConfig()
	newDomain := strings.ToLower(strings.TrimSpace(req.Domain))
	if newDomain != "" {
		if err := driver.ValidateDomain(newDomain); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	// If domain changed, reset SSL state unless an existing cert already matches the new domain
	domainChanged := !strings.EqualFold(cur.Domain, newDomain)
	if domainChanged {
		cur.Domain = newDomain
		cur.SSLEnabled = false
		cur.ForceHTTPS = false
		cur.SSLIssuer = ""
		cur.SSLExpiresAt = ""
		if newDomain != "" {
			if info, err := s.driver.CheckSSLInfo(newDomain); err == nil && info != nil && info.Enabled {
				cur.SSLEnabled = true
				cur.ForceHTTPS = true
				cur.SSLIssuer = info.Issuer
				cur.SSLExpiresAt = info.ExpiresAt
			}
		}
	}
	if req.ForceHTTPS != nil {
		cur.ForceHTTPS = *req.ForceHTTPS
	}
	if req.SyncPureFTPd != nil {
		cur.SyncPureFTPd = *req.SyncPureFTPd
	} else if domainChanged && cur.Domain != "" {
		cur.SyncPureFTPd = true
	}
	if strings.TrimSpace(req.Email) != "" {
		cur.Email = strings.TrimSpace(req.Email)
	}

	// Optional: automatically create/update A record in managed BIND9 parent zone
	dnsAdded := ""
	if req.AutoAddDNS && cur.Domain != "" {
		serverIP := s.driver.GetServerPublicIP()
		if serverIP != "" {
			for _, z := range s.store.ListDNSZones("") {
				suffix := "." + strings.ToLower(z.Domain)
				if strings.HasSuffix(cur.Domain, suffix) {
					sub := strings.TrimSuffix(cur.Domain, suffix)
					if sub != "" {
						updated := false
						for i := range z.Records {
							if z.Records[i].Type == "A" && strings.EqualFold(z.Records[i].Name, sub) {
								z.Records[i].Value = serverIP
								updated = true
								break
							}
						}
						if !updated {
							z.Records = append(z.Records, store.DNSRecord{
								ID:    fmt.Sprintf("rec-%d", time.Now().UnixNano()),
								Type:  "A",
								Name:  sub,
								Value: serverIP,
								TTL:   300,
							})
						}
						z.Serial++
						if err := s.store.UpsertDNSZone(z); err == nil {
							_ = s.driver.SyncDNSZones(s.store.ListDNSZones(""))
							dnsAdded = fmt.Sprintf("%s.%s -> %s", sub, z.Domain, serverIP)
						}
						break
					}
				}
			}
		}
	}

	sites := s.store.ListSites()
	if err := s.driver.ConfigureHostname(cur, sites); err != nil {
		s.store.LogActivity("hostname_update", cur.Domain, "error", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.SetHostnameConfig(cur); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("hostname_update", cur.Domain, "ok", "Server hostname bound to domain")

	st, _ := s.driver.GetHostnameStatus(cur)
	writeJSON(w, http.StatusOK, map[string]any{
		"hostname":  st,
		"dns_added": dnsAdded,
	})
}

func (s *Server) handleIssueHostnameSSL(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email        string `json:"email"`
		SyncPureFTPd *bool  `json:"sync_pureftpd"`
	}
	_ = decodeJSON(r, &req)

	cfg := s.store.GetHostnameConfig()
	if strings.TrimSpace(cfg.Domain) == "" {
		writeError(w, http.StatusBadRequest, "Save a hostname domain first before issuing SSL")
		return
	}
	if req.SyncPureFTPd != nil {
		cfg.SyncPureFTPd = *req.SyncPureFTPd
	}
	email := strings.TrimSpace(req.Email)
	if email == "" {
		email = cfg.Email
	}
	if email == "" {
		email = s.store.GetAutoSSL().Email
	}

	res, err := s.driver.IssueHostnameSSL(&cfg, s.store.ListSites(), email)
	if err != nil {
		s.store.LogActivity("hostname_ssl_issue", cfg.Domain, "error", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.store.SetHostnameConfig(cfg)
	s.store.LogActivity("hostname_ssl_issue", cfg.Domain, "ok", "Let's Encrypt SSL issued for server hostname")

	st, _ := s.driver.GetHostnameStatus(cfg)
	writeJSON(w, http.StatusOK, map[string]any{
		"hostname": st,
		"ssl":      res,
	})
}

func (s *Server) handleRenewHostnameSSL(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.GetHostnameConfig()
	if strings.TrimSpace(cfg.Domain) == "" {
		writeError(w, http.StatusBadRequest, "No hostname domain configured")
		return
	}
	res, err := s.driver.RenewHostnameSSL(&cfg)
	if err != nil {
		s.store.LogActivity("hostname_ssl_renew", cfg.Domain, "error", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.store.SetHostnameConfig(cfg)
	s.store.LogActivity("hostname_ssl_renew", cfg.Domain, "ok", "Hostname SSL renewed")

	st, _ := s.driver.GetHostnameStatus(cfg)
	writeJSON(w, http.StatusOK, map[string]any{
		"hostname": st,
		"ssl":      res,
	})
}

func (s *Server) handleRemoveHostnameSSL(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.GetHostnameConfig()
	if err := s.driver.RemoveHostnameSSL(&cfg, s.store.ListSites()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.store.SetHostnameConfig(cfg)
	s.store.LogActivity("hostname_ssl_remove", cfg.Domain, "ok", "Hostname SSL disabled")

	st, _ := s.driver.GetHostnameStatus(cfg)
	writeJSON(w, http.StatusOK, map[string]any{"hostname": st})
}
