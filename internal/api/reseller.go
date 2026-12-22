package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"
	"velopanel/internal/auth"
	"velopanel/internal/store"
)

func (s *Server) clientActive(u store.PanelUser) bool {
	if u.ClientOf == "" {
		return true
	}
	parent, ok := s.store.GetPanelUser(u.ClientOf)
	h, e := s.plans()
	return ok && parent.Active && parent.ClientOf == "" && e == nil && h.Sites[u.SiteID].Reseller == parent.ID
}
func (s *Server) resellerClients(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	var in struct{ Action, Site, ID, Username, Password string }
	if decodeJSON(r, &in) != nil {
		writeError(w, 400, "Invalid request")
		return
	}
	s.hosting.mu.Lock()
	defer s.hosting.mu.Unlock()
	h, e := s.plans()
	st, ok := s.store.GetSite(in.Site)
	reseller, found := s.store.GetPanelUser(su.UserID)
	if !found || reseller.ClientOf != "" || !ok || e != nil || st.Status == "suspended" || su.UserID == "" || h.Sites[st.ID].Reseller != su.UserID {
		writeError(w, 403, "Reseller assignment required")
		return
	}
	if in.Action == "create" {
		user := strings.TrimSpace(in.Username)
		if !panelUserRe.MatchString(user) || strings.EqualFold(user, "admin") || strings.EqualFold(user, "root") || strings.EqualFold(user, s.store.GetAdmin().Username) || len(in.Password) < 12 || len(in.Password) > 72 {
			writeError(w, 400, "Invalid username or password length (12–72 bytes)")
			return
		}
		if _, exists := s.store.GetPanelUserByUsername(user); exists {
			writeError(w, 409, "Username unavailable")
			return
		}
		if len(s.store.ListPanelUsers(st.ID)) >= 50 {
			writeError(w, 409, "Site account limit reached")
			return
		}
		hash, err := auth.HashPassword(in.Password)
		if err != nil {
			writeError(w, 400, "Invalid password")
			return
		}
		now := time.Now()
		perms := reseller.Permissions
		perms.VHost = false
		u := store.PanelUser{ID: fmt.Sprintf("usr_%d", now.UnixNano()), ClientOf: su.UserID, SiteID: st.ID, SiteDomain: st.Domain, Username: user, PasswordHash: hash, Permissions: perms, Active: true, CreatedAt: now, UpdatedAt: now}
		if s.store.UpsertPanelUser(u) != nil {
			writeError(w, 500, "Cannot add customer")
			return
		}
	} else if in.Action == "disable" || in.Action == "enable" {
		u, exists := s.store.GetPanelUser(in.ID)
		if !exists || u.ClientOf != su.UserID || u.SiteID != st.ID {
			writeError(w, 403, "Invalid customer")
			return
		}
		u.Active = in.Action == "enable"
		if !u.Active {
			s.dropDevices(u.ID)
		}
		if s.store.UpsertPanelUser(u) != nil {
			writeError(w, 500, "Cannot save customer")
			return
		}
	} else if in.Action != "list" {
		writeError(w, 400, "Unsupported action")
		return
	}
	if in.Action != "list" {
		s.store.LogActivity("reseller_"+in.Action, st.Domain, "ok", su.Username)
	}
	clients := []panelUserPublic{}
	for _, u := range s.store.ListPanelUsers(st.ID) {
		if u.ClientOf == su.UserID {
			clients = append(clients, toPublicPanelUser(u))
		}
	}
	writeJSON(w, 200, clients)
}
func (s *Server) userPermissions(u store.PanelUser) store.SitePermissions {
	if u.ClientOf == "" {
		return u.Permissions
	}
	parent, _ := s.store.GetPanelUser(u.ClientOf)
	p := parent.Permissions
	v := u.Permissions
	node := (p.Node == nil && p.PHP || p.Node != nil && *p.Node) && (v.Node == nil && v.PHP || v.Node != nil && *v.Node)
	mail := (p.Mail == nil || *p.Mail) && (v.Mail == nil || *v.Mail)
	return store.SitePermissions{Node: &node, Mail: &mail, PHP: p.PHP && v.PHP, SSL: p.SSL && v.SSL, Files: p.Files && v.Files, Databases: p.Databases && v.Databases, FTP: p.FTP && v.FTP, Crons: p.Crons && v.Crons, Logs: p.Logs && v.Logs, DNS: p.DNS && v.DNS, Backups: p.Backups && v.Backups}
}
