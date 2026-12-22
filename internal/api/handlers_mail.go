package api

import (
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"velopanel/internal/driver"
	"velopanel/internal/store"
)

var mailLocalRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._\-]{0,62}$`)
var emailSimpleRe = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

func (s *Server) allowedMailDomainForSession(r *http.Request) (isAdmin bool, fixedDomain string) {
	su := getSession(r)
	if su == nil {
		return false, ""
	}
	if su.IsAdmin() {
		return true, ""
	}
	return false, strings.ToLower(strings.TrimSpace(su.SiteDomain))
}

func (s *Server) collectAdminMailDomains(accs []store.MailAccount, aliases []store.MailAlias) []string {
	set := map[string]bool{}
	for _, st := range s.store.ListSites() {
		if d := strings.ToLower(strings.TrimSpace(st.Domain)); d != "" {
			set[d] = true
		}
	}
	for _, z := range s.store.ListDNSZones("") {
		if d := strings.ToLower(strings.TrimSpace(z.Domain)); d != "" {
			set[d] = true
		}
	}
	for _, a := range accs {
		if d := strings.ToLower(strings.TrimSpace(a.Domain)); d != "" {
			set[d] = true
		}
	}
	for _, al := range aliases {
		if d := strings.ToLower(strings.TrimSpace(al.Domain)); d != "" {
			set[d] = true
		}
	}
	out := make([]string, 0, len(set))
	for d := range set {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

func (s *Server) handleMailStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.driver.GetMailStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Hide admin install log from site users
	if isAdmin, _ := s.allowedMailDomainForSession(r); !isAdmin {
		cp := *st
		cp.InstallLog = ""
		st = &cp
	}
	writeJSON(w, http.StatusOK, map[string]any{"mail": st})
}

func (s *Server) handleMailInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Hostname string `json:"hostname"`
	}
	_ = decodeJSON(r, &req)
	if err := s.driver.InstallMailServer(strings.TrimSpace(req.Hostname)); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("mail_install", "Postfix/Dovecot", "ok", "Email sunucusu kurulumu baslatildi")
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"message": "Email sunucusu (Postfix + Dovecot + OpenDKIM) kurulumu baslatildi",
	})
}

func (s *Server) handleMailControl(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	act := strings.ToLower(strings.TrimSpace(req.Action))
	if err := s.driver.ControlMailServer(act); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("mail_control", "Email", "ok", "Email -> "+act)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleListMailAccounts(w http.ResponseWriter, r *http.Request) {
	isAdmin, fixedDomain := s.allowedMailDomainForSession(r)
	filterDomain := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("domain")))
	if !isAdmin {
		if fixedDomain == "" {
			writeError(w, http.StatusForbidden, "Domain yetkiniz bulunamadi")
			return
		}
		filterDomain = fixedDomain
	}

	allAccs := s.store.ListMailAccounts()
	allAliases := s.store.ListMailAliases()

	sanitized := make([]store.MailAccount, 0, len(allAccs))
	for _, a := range allAccs {
		if filterDomain != "" && !strings.EqualFold(a.Domain, filterDomain) {
			continue
		}
		a.PasswordHash = ""
		sanitized = append(sanitized, a)
	}

	filteredAliases := make([]store.MailAlias, 0, len(allAliases))
	for _, al := range allAliases {
		if filterDomain != "" && !strings.EqualFold(al.Domain, filterDomain) {
			continue
		}
		filteredAliases = append(filteredAliases, al)
	}

	var domains []string
	if isAdmin {
		domains = s.collectAdminMailDomains(allAccs, allAliases)
	} else {
		domains = []string{fixedDomain}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"accounts": sanitized,
		"aliases":  filteredAliases,
		"domains":  domains,
	})
}

func (s *Server) handleCreateMailAccount(w http.ResponseWriter, r *http.Request) {
	isAdmin, fixedDomain := s.allowedMailDomainForSession(r)
	var req struct {
		LocalPart string `json:"local_part"`
		Domain    string `json:"domain"`
		Password  string `json:"password"`
		QuotaMB   int    `json:"quota_mb"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	local := strings.ToLower(strings.TrimSpace(req.LocalPart))
	domain := strings.ToLower(strings.TrimSpace(req.Domain))
	if !isAdmin {
		if fixedDomain == "" {
			writeError(w, http.StatusForbidden, "Domain yetkiniz yok")
			return
		}
		domain = fixedDomain
	}
	if !mailLocalRe.MatchString(local) {
		writeError(w, http.StatusBadRequest, "Gecersiz e-posta kullanici adi (sadece harf, rakam, nokta, tire, alt cizgi)")
		return
	}
	if err := driver.ValidateDomain(domain); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.hosting.mu.Lock()
	defer s.hosting.mu.Unlock()
	if !s.quota(w, domain, "mail", 1) {
		return
	}
	hash, err := s.driver.HashDovecotPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	quota := req.QuotaMB
	if quota <= 0 {
		quota = 1024
	}
	acc := store.MailAccount{
		ID:           fmt.Sprintf("mail_%d", time.Now().UnixNano()),
		Email:        local + "@" + domain,
		Domain:       domain,
		LocalPart:    local,
		PasswordHash: hash,
		QuotaMB:      quota,
		Active:       true,
		CreatedAt:    time.Now(),
	}
	if err := s.store.UpsertMailAccount(acc); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err := s.driver.SyncMailConfig(s.store.ListMailAccounts(), s.store.ListMailAliases()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("mail_create", acc.Email, "ok", "E-posta hesabi olusturuldu")
	acc.PasswordHash = ""
	writeJSON(w, http.StatusCreated, map[string]any{"account": acc})
}

func (s *Server) handleUpdateMailPassword(w http.ResponseWriter, r *http.Request) {
	isAdmin, fixedDomain := s.allowedMailDomainForSession(r)
	id := r.PathValue("id")
	acc, ok := s.store.GetMailAccount(id)
	if !ok {
		writeError(w, http.StatusNotFound, "E-posta hesabi bulunamadi")
		return
	}
	if !isAdmin && !strings.EqualFold(acc.Domain, fixedDomain) {
		writeError(w, http.StatusForbidden, "Yalnizca kendi alan adiniza ait hesaplari duzenleyebilirsiniz")
		return
	}
	var req struct {
		Password string `json:"password"`
		Active   *bool  `json:"active"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	if strings.TrimSpace(req.Password) != "" {
		hash, err := s.driver.HashDovecotPassword(req.Password)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		acc.PasswordHash = hash
	}
	if req.Active != nil {
		acc.Active = *req.Active
	}
	if err := s.store.UpsertMailAccount(acc); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.driver.SyncMailConfig(s.store.ListMailAccounts(), s.store.ListMailAliases()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("mail_update", acc.Email, "ok", "E-posta hesabi guncellendi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteMailAccount(w http.ResponseWriter, r *http.Request) {
	isAdmin, fixedDomain := s.allowedMailDomainForSession(r)
	id := r.PathValue("id")
	existing, ok := s.store.GetMailAccount(id)
	if !ok {
		writeError(w, http.StatusNotFound, "E-posta hesabi bulunamadi")
		return
	}
	if !isAdmin && !strings.EqualFold(existing.Domain, fixedDomain) {
		writeError(w, http.StatusForbidden, "Yalnizca kendi alan adiniza ait hesaplari silebilirsiniz")
		return
	}
	acc, err := s.store.DeleteMailAccount(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	_ = s.driver.SyncMailConfig(s.store.ListMailAccounts(), s.store.ListMailAliases())
	s.store.LogActivity("mail_delete", acc.Email, "ok", "E-posta hesabi silindi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleCreateMailAlias(w http.ResponseWriter, r *http.Request) {
	isAdmin, fixedDomain := s.allowedMailDomainForSession(r)
	var req struct {
		Source      string `json:"source"`
		Destination string `json:"destination"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	src := strings.ToLower(strings.TrimSpace(req.Source))
	dst := strings.ToLower(strings.TrimSpace(req.Destination))
	if !emailSimpleRe.MatchString(src) || !emailSimpleRe.MatchString(dst) {
		writeError(w, http.StatusBadRequest, "Gecerli kaynak ve hedef e-posta adresi girin")
		return
	}
	parts := strings.SplitN(src, "@", 2)
	if !isAdmin && !strings.EqualFold(parts[1], fixedDomain) {
		writeError(w, http.StatusForbidden, "Yalnizca kendi alan adiniz ("+fixedDomain+") icin yonlendirme ekleyebilirsiniz")
		return
	}
	al := store.MailAlias{
		ID:          fmt.Sprintf("alias_%d", time.Now().UnixNano()),
		Source:      src,
		Domain:      parts[1],
		Destination: dst,
		CreatedAt:   time.Now(),
	}
	if err := s.store.AddMailAlias(al); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err := s.driver.SyncMailConfig(s.store.ListMailAccounts(), s.store.ListMailAliases()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("mail_alias_create", src+" -> "+dst, "ok", "E-posta yonlendirmesi eklendi")
	writeJSON(w, http.StatusCreated, map[string]any{"alias": al})
}

func (s *Server) handleDeleteMailAlias(w http.ResponseWriter, r *http.Request) {
	isAdmin, fixedDomain := s.allowedMailDomainForSession(r)
	id := r.PathValue("id")
	if !isAdmin {
		found := false
		for _, a := range s.store.ListMailAliases() {
			if a.ID == id {
				if !strings.EqualFold(a.Domain, fixedDomain) {
					writeError(w, http.StatusForbidden, "Yalnizca kendi alan adiniza ait yonlendirmeleri silebilirsiniz")
					return
				}
				found = true
				break
			}
		}
		if !found {
			writeError(w, http.StatusNotFound, "Yonlendirme bulunamadi")
			return
		}
	}
	al, err := s.store.DeleteMailAlias(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	_ = s.driver.SyncMailConfig(s.store.ListMailAccounts(), s.store.ListMailAliases())
	s.store.LogActivity("mail_alias_delete", al.Source, "ok", "E-posta yonlendirmesi silindi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMailDomainDNS(w http.ResponseWriter, r *http.Request) {
	isAdmin, fixedDomain := s.allowedMailDomainForSession(r)
	domain := strings.ToLower(strings.TrimSpace(r.PathValue("domain")))
	if !isAdmin && !strings.EqualFold(domain, fixedDomain) {
		writeError(w, http.StatusForbidden, "Yalnizca kendi alan adinizin e-posta DNS kayitlarini gorebilirsiniz")
		return
	}
	if err := driver.ValidateDomain(domain); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ip := s.driver.GetServerPublicIP()
	dkim, _ := s.driver.GetDomainDKIM(domain)
	_, hasZone := s.store.GetDNSZone(domain)

	records := []map[string]any{
		{"type": "A", "name": "mail", "value": ip, "ttl": 3600},
		{"type": "MX", "name": "@", "value": "mail." + domain + ".", "priority": 10, "ttl": 3600},
		{"type": "TXT", "name": "@", "value": fmt.Sprintf("v=spf1 a mx ip4:%s ~all", ip), "ttl": 3600},
		{"type": "TXT", "name": "_dmarc", "value": fmt.Sprintf("v=DMARC1; p=quarantine; rua=mailto:postmaster@%s", domain), "ttl": 3600},
	}
	if dkim != "" {
		records = append(records, map[string]any{
			"type": "TXT", "name": "default._domainkey", "value": dkim, "ttl": 3600,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"domain":        domain,
		"server_ip":     ip,
		"has_bind_zone": hasZone,
		"records":       records,
	})
}

func (s *Server) handleApplyMailDomainDNS(w http.ResponseWriter, r *http.Request) {
	isAdmin, fixedDomain := s.allowedMailDomainForSession(r)
	domain := strings.ToLower(strings.TrimSpace(r.PathValue("domain")))
	if !isAdmin && !strings.EqualFold(domain, fixedDomain) {
		writeError(w, http.StatusForbidden, "Yalnizca kendi alan adinizin DNS kayitlarini uygulayabilirsiniz")
		return
	}
	if err := driver.ValidateDomain(domain); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	zone, ok := s.store.GetDNSZone(domain)
	if !ok {
		writeError(w, http.StatusBadRequest, "Bu domain icin VeloPanel BIND9 DNS bolgesi bulunamadi — once DNS Yonetimi bolumunden zone olusturun veya kayitlari harici DNS saglayiciniza kopyalayin")
		return
	}
	ip := s.driver.GetServerPublicIP()
	dkim, _ := s.driver.GetDomainDKIM(domain)

	desired := []store.DNSRecord{
		{Type: "A", Name: "mail", Value: ip, TTL: 3600},
		{Type: "MX", Name: "@", Value: "mail." + domain + ".", Priority: 10, TTL: 3600},
		{Type: "TXT", Name: "@", Value: fmt.Sprintf("v=spf1 a mx ip4:%s ~all", ip), TTL: 3600},
		{Type: "TXT", Name: "_dmarc", Value: fmt.Sprintf("v=DMARC1; p=quarantine; rua=mailto:postmaster@%s", domain), TTL: 3600},
	}
	if dkim != "" {
		desired = append(desired, store.DNSRecord{
			Type: "TXT", Name: "default._domainkey", Value: dkim, TTL: 3600,
		})
	}

	for _, want := range desired {
		updated := false
		for i, cur := range zone.Records {
			if strings.EqualFold(cur.Type, want.Type) && strings.EqualFold(cur.Name, want.Name) {
				if want.Type == "TXT" && want.Name == "@" && !strings.HasPrefix(cur.Value, "v=spf1") {
					continue
				}
				want.ID = cur.ID
				zone.Records[i] = want
				updated = true
				break
			}
		}
		if !updated {
			want.ID = fmt.Sprintf("rec_%d", time.Now().UnixNano())
			time.Sleep(1 * time.Millisecond)
			zone.Records = append(zone.Records, want)
		}
	}

	if err := s.store.UpsertDNSZone(zone); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.driver.SyncDNSZones(s.store.ListDNSZones("")); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("mail_dns_apply", domain, "ok", "MX, SPF, DKIM ve DMARC kayitlari BIND9 DNS bolgesine eklendi")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "records_applied": len(desired)})
}
