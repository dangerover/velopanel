package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"velopanel/internal/driver"
	"velopanel/internal/store"
)

func buildDefaultDNSRecords(domain, ip, ns1, ns2 string) []store.DNSRecord {
	if ip == "" || ip == "127.0.0.1" {
		ip = "127.0.0.1"
	}
	if ns1 == "" {
		ns1 = "ns1." + domain
	}
	if ns2 == "" {
		ns2 = "ns2." + domain
	}
	ts := time.Now().UnixNano()
	return []store.DNSRecord{
		{ID: fmt.Sprintf("rec-%d-1", ts), Type: "NS", Name: "@", Value: ns1 + ".", TTL: 86400},
		{ID: fmt.Sprintf("rec-%d-2", ts), Type: "NS", Name: "@", Value: ns2 + ".", TTL: 86400},
		{ID: fmt.Sprintf("rec-%d-3", ts), Type: "A", Name: "@", Value: ip, TTL: 3600},
		{ID: fmt.Sprintf("rec-%d-4", ts), Type: "A", Name: "www", Value: ip, TTL: 3600},
		{ID: fmt.Sprintf("rec-%d-5", ts), Type: "A", Name: "mail", Value: ip, TTL: 3600},
		{ID: fmt.Sprintf("rec-%d-6", ts), Type: "A", Name: "ns1", Value: ip, TTL: 86400},
		{ID: fmt.Sprintf("rec-%d-7", ts), Type: "A", Name: "ns2", Value: ip, TTL: 86400},
		{ID: fmt.Sprintf("rec-%d-8", ts), Type: "MX", Name: "@", Value: "mail." + domain + ".", TTL: 3600, Priority: 10},
		{ID: fmt.Sprintf("rec-%d-9", ts), Type: "TXT", Name: "@", Value: fmt.Sprintf("v=spf1 a mx ip4:%s ~all", ip), TTL: 3600},
		{ID: fmt.Sprintf("rec-%d-10", ts), Type: "TXT", Name: "_dmarc", Value: fmt.Sprintf("v=DMARC1; p=quarantine; rua=mailto:postmaster@%s", domain), TTL: 3600},
	}
}

func (s *Server) handleDNSStatus(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.DNS {
		writeError(w, http.StatusForbidden, "DNS permission required")
		return
	}
	st, err := s.driver.GetDNSStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	siteFilter := ""
	if !su.IsAdmin() {
		siteFilter = su.SiteID
	}
	zones := s.store.ListDNSZones(siteFilter)
	writeJSON(w, http.StatusOK, map[string]any{
		"status": st,
		"zones":  zones,
	})
}

func (s *Server) handleDNSInstall(w http.ResponseWriter, r *http.Request) {
	if err := s.driver.InstallDNSServer(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("dns_install", "bind9", "ok", "Started BIND9 DNS server installation")
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"message": "BIND9 DNS server installation started in background",
	})
}

func (s *Server) handleDNSControl(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request")
		return
	}
	if err := s.driver.ControlDNSServer(req.Action); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("dns_control", "bind9", "ok", "BIND9 action: "+req.Action)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleCreateDNSZone(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.DNS {
		writeError(w, http.StatusForbidden, "DNS permission required")
		return
	}

	var req struct {
		Domain      string `json:"domain"`
		SiteID      string `json:"site_id"`
		ServerIP    string `json:"server_ip"`
		PrimaryNS   string `json:"primary_ns"`
		SecondaryNS string `json:"secondary_ns"`
		AdminEmail  string `json:"admin_email"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request")
		return
	}

	domain := strings.ToLower(strings.TrimSpace(req.Domain))
	siteID := strings.TrimSpace(req.SiteID)

	// Site customer users can only create a zone for their own site domain
	if !su.IsAdmin() {
		st, ok := s.store.GetSite(su.SiteID)
		if !ok {
			writeError(w, http.StatusNotFound, "Site not found")
			return
		}
		domain = st.Domain
		siteID = st.ID
	} else if siteID != "" {
		if st, ok := s.store.GetSite(siteID); ok && domain == "" {
			domain = st.Domain
		}
	}

	if err := driver.ValidateDomain(domain); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, exists := s.store.GetDNSZone(domain); exists {
		writeError(w, http.StatusConflict, "DNS zone already exists for "+domain)
		return
	}

	// Auto-link to existing site if domain matches
	if siteID == "" {
		if st, ok := s.store.GetSite(domain); ok {
			siteID = st.ID
		}
	}

	ip := strings.TrimSpace(req.ServerIP)
	if ip == "" {
		ip = s.driver.GetServerPublicIP()
	}
	ns1 := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(req.PrimaryNS)), ".")
	ns2 := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(req.SecondaryNS)), ".")
	if ns1 == "" {
		ns1 = "ns1." + domain
	}
	if ns2 == "" {
		ns2 = "ns2." + domain
	}
	email := strings.TrimSpace(req.AdminEmail)
	if email == "" {
		email = "hostmaster@" + domain
	}

	zone := store.DNSZone{
		ID:          fmt.Sprintf("dns-%d", time.Now().UnixNano()),
		Domain:      domain,
		SiteID:      siteID,
		PrimaryNS:   ns1,
		SecondaryNS: ns2,
		AdminEmail:  email,
		Serial:      driver.NextDNSSerial(0),
		Records:     buildDefaultDNSRecords(domain, ip, ns1, ns2),
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if err := s.store.UpsertDNSZone(zone); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.driver.SyncDNSZones(s.store.ListDNSZones("")); err != nil {
		_ = s.store.DeleteDNSZone(zone.ID)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("dns_zone_create", domain, "ok", fmt.Sprintf("Created DNS zone (%d default records)", len(zone.Records)))
	writeJSON(w, http.StatusCreated, map[string]any{"zone": zone})
}

func (s *Server) handleDeleteDNSZone(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	id := r.PathValue("id")
	zone, ok := s.store.GetDNSZone(id)
	if !ok {
		writeError(w, http.StatusNotFound, "DNS zone not found")
		return
	}
	if !su.IsAdmin() && (!su.Permissions.DNS || zone.SiteID != su.SiteID) {
		writeError(w, http.StatusForbidden, "Access denied")
		return
	}
	if err := s.store.DeleteDNSZone(zone.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.driver.SyncDNSZones(s.store.ListDNSZones("")); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("dns_zone_delete", zone.Domain, "ok", "Deleted DNS zone")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAddDNSRecord(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	id := r.PathValue("id")
	zone, ok := s.store.GetDNSZone(id)
	if !ok {
		writeError(w, http.StatusNotFound, "DNS zone not found")
		return
	}
	if !su.IsAdmin() && (!su.Permissions.DNS || zone.SiteID != su.SiteID) {
		writeError(w, http.StatusForbidden, "Access denied")
		return
	}

	var rec store.DNSRecord
	if err := decodeJSON(r, &rec); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request")
		return
	}
	if err := driver.ValidateDNSRecord(&rec); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rec.ID = fmt.Sprintf("rec-%d", time.Now().UnixNano())

	prev := zone
	zone.Records = append(zone.Records, rec)
	zone.Serial = driver.NextDNSSerial(zone.Serial)

	if err := s.store.UpsertDNSZone(zone); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.driver.SyncDNSZones(s.store.ListDNSZones("")); err != nil {
		_ = s.store.UpsertDNSZone(prev)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("dns_record_add", zone.Domain, "ok", fmt.Sprintf("%s %s -> %s", rec.Type, rec.Name, rec.Value))
	writeJSON(w, http.StatusCreated, map[string]any{"zone": zone, "record": rec})
}

func (s *Server) handleUpdateDNSRecord(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	id := r.PathValue("id")
	recID := r.PathValue("recId")
	zone, ok := s.store.GetDNSZone(id)
	if !ok {
		writeError(w, http.StatusNotFound, "DNS zone not found")
		return
	}
	if !su.IsAdmin() && (!su.Permissions.DNS || zone.SiteID != su.SiteID) {
		writeError(w, http.StatusForbidden, "Access denied")
		return
	}

	var rec store.DNSRecord
	if err := decodeJSON(r, &rec); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request")
		return
	}
	if err := driver.ValidateDNSRecord(&rec); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rec.ID = recID

	prev := zone
	found := false
	nextRecs := make([]store.DNSRecord, len(zone.Records))
	copy(nextRecs, zone.Records)
	for i := range nextRecs {
		if nextRecs[i].ID == recID {
			nextRecs[i] = rec
			found = true
			break
		}
	}
	if !found {
		writeError(w, http.StatusNotFound, "DNS record not found")
		return
	}
	zone.Records = nextRecs
	zone.Serial = driver.NextDNSSerial(zone.Serial)

	if err := s.store.UpsertDNSZone(zone); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.driver.SyncDNSZones(s.store.ListDNSZones("")); err != nil {
		_ = s.store.UpsertDNSZone(prev)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("dns_record_update", zone.Domain, "ok", fmt.Sprintf("%s %s -> %s", rec.Type, rec.Name, rec.Value))
	writeJSON(w, http.StatusOK, map[string]any{"zone": zone, "record": rec})
}

func (s *Server) handleDeleteDNSRecord(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	id := r.PathValue("id")
	recID := r.PathValue("recId")
	zone, ok := s.store.GetDNSZone(id)
	if !ok {
		writeError(w, http.StatusNotFound, "DNS zone not found")
		return
	}
	if !su.IsAdmin() && (!su.Permissions.DNS || zone.SiteID != su.SiteID) {
		writeError(w, http.StatusForbidden, "Access denied")
		return
	}

	prev := zone
	filtered := make([]store.DNSRecord, 0, len(zone.Records))
	removed := false
	for _, rec := range zone.Records {
		if rec.ID == recID {
			removed = true
			continue
		}
		filtered = append(filtered, rec)
	}
	if !removed {
		writeError(w, http.StatusNotFound, "DNS record not found")
		return
	}
	zone.Records = filtered
	zone.Serial = driver.NextDNSSerial(zone.Serial)

	if err := s.store.UpsertDNSZone(zone); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.driver.SyncDNSZones(s.store.ListDNSZones("")); err != nil {
		_ = s.store.UpsertDNSZone(prev)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("dns_record_delete", zone.Domain, "ok", "Deleted record "+recID)
	writeJSON(w, http.StatusOK, map[string]any{"zone": zone})
}

func (s *Server) handleDNSLookup(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.DNS {
		writeError(w, http.StatusForbidden, "DNS permission required")
		return
	}
	domain := r.URL.Query().Get("domain")
	recType := r.URL.Query().Get("type")
	server := r.URL.Query().Get("server")
	out, err := s.driver.LookupDNS(domain, recType, server)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"output": out})
}
