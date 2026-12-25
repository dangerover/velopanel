package api

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"github.com/pquerna/otp/totp"
	"image/png"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"velopanel/internal/auth"
)

type Device struct {
	ID, Agent, IP, Account string
	Since                  time.Time
}
type Factor struct {
	Secret string
	Codes  []string
	Last   int64
}
type enrollment struct {
	key   string
	until time.Time
}
type Access struct {
	mu      sync.Mutex
	loaded  bool
	devices map[string]Device
	pending map[string]enrollment
}

func (s *Server) ensureDevicesLocked() {
	if s.access.loaded {
		return
	}
	s.access.loaded = true
	if s.access.devices == nil {
		s.access.devices = map[string]Device{}
	}
	var saved map[string]Device
	if s.readPrivate("sessions", &saved) == nil && saved != nil {
		for k, d := range saved {
			if time.Since(d.Since) < 24*time.Hour {
				s.access.devices[k] = d
			}
		}
	}
}

func (s *Server) saveDevicesLocked() {
	if s.access.devices == nil {
		s.access.devices = map[string]Device{}
	}
	for k, d := range s.access.devices {
		if time.Since(d.Since) >= 24*time.Hour {
			delete(s.access.devices, k)
		}
	}
	_ = s.savePrivate("sessions", s.access.devices)
}

func digest(v string) string { d := sha256.Sum256([]byte(v)); return hex.EncodeToString(d[:]) }
func deviceID(r *http.Request) string {
	c, e := r.Cookie(auth.CookieName)
	if e != nil {
		return ""
	}
	return digest(c.Value)
}
func (su *SessionUser) account() string {
	if su.IsAdmin() {
		return "admin"
	}
	return su.UserID
}
func (s *Server) validDevice(r *http.Request, account string) bool {
	s.access.mu.Lock()
	defer s.access.mu.Unlock()
	s.ensureDevicesLocked()
	d, ok := s.access.devices[deviceID(r)]
	return ok && d.Account == account && time.Since(d.Since) < 24*time.Hour
}
func (s *Server) revoke(r *http.Request) {
	s.access.mu.Lock()
	defer s.access.mu.Unlock()
	s.ensureDevicesLocked()
	delete(s.access.devices, deviceID(r))
	s.saveDevicesLocked()
}
func (s *Server) issue(w http.ResponseWriter, r *http.Request, username, role, siteID string) {
	s.access.mu.Lock()
	defer s.access.mu.Unlock()
	s.issueLocked(w, r, username, role, siteID, true)
}
func (s *Server) issueLocked(w http.ResponseWriter, r *http.Request, username, role, siteID string, renew bool) {
	s.ensureDevicesLocked()
	account := "admin"
	if role == "site" {
		u, ok := s.store.GetPanelUserByUsername(username)
		if !ok {
			return
		}
		account = u.ID
	}
	for k, d := range s.access.devices {
		if time.Since(d.Since) >= 24*time.Hour || renew && d.Account == account || k == deviceID(r) {
			delete(s.access.devices, k)
		}
	}
	token := s.auth.SetSessionCookie(w, r, username, role, siteID)
	id := digest(token)
	agent := r.UserAgent()
	if len(agent) > 190 {
		agent = agent[:190]
	}
	s.access.devices[id] = Device{id, agent, clientIP(r), account, time.Now()}
	s.saveDevicesLocked()
}
func checkOTP(f *Factor, code string) bool {
	now := time.Now().Unix() / 30
	if len(code) == 6 {
		for _, step := range []int64{now, now - 1, now + 1} {
			if step <= f.Last {
				continue
			}
			expected, err := totp.GenerateCode(f.Secret, time.Unix(step*30, 0))
			if err == nil && code == expected {
				f.Last = step
				return true
			}
		}
	} else if len(code) == 20 {
		for i, v := range f.Codes {
			if v == digest(code) {
				f.Codes = append(f.Codes[:i], f.Codes[i+1:]...)
				return true
			}
		}
	}
	return false
}
func (s *Server) loginDevice(w http.ResponseWriter, r *http.Request, username, role, siteID, code string) bool {
	s.access.mu.Lock()
	defer s.access.mu.Unlock()
	account := "admin"
	if role == "site" {
		u, ok := s.store.GetPanelUserByUsername(username)
		if !ok {
			writeError(w, 403, "Unknown user")
			return false
		}
		account = u.ID
	}
	var f Factor
	name := "mfa-" + digest(account)
	if s.readPrivate(name, &f) != nil {
		writeError(w, 503, "MFA unavailable")
		return false
	}
	if f.Secret != "" {
		if !checkOTP(&f, strings.TrimSpace(code)) {
			if code != "" {
				s.auth.RecordFailure(clientIP(r))
			}
			writeError(w, 401, "MFA • Doğrulama kodu veya kurtarma kodu gerekli / Enter a valid verification or recovery code")
			return false
		}
		if s.savePrivate(name, f) != nil {
			writeError(w, 503, "MFA unavailable")
			return false
		}
	}
	s.issueLocked(w, r, username, role, siteID, false)
	s.auth.ClearFailures(clientIP(r))
	return true
}
func (s *Server) accountView(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	id := deviceID(r)
	account := su.account()
	s.access.mu.Lock()
	defer s.access.mu.Unlock()
	s.ensureDevicesLocked()
	var f Factor
	name := "mfa-" + digest(account)
	if s.readPrivate(name, &f) != nil {
		writeError(w, 503, "MFA unavailable")
		return
	}
	out := map[string]any{"current": id}
	if r.Method == "POST" {
		var in struct{ Action, Password, Code, ID string }
		if decodeJSON(r, &in) != nil {
			writeError(w, 400, "Invalid request")
			return
		}
		switch in.Action {
		case "revoke":
			if d, ok := s.access.devices[in.ID]; ok && d.Account == account && in.ID != id {
				delete(s.access.devices, in.ID)
				s.saveDevicesLocked()
			} else {
				writeError(w, 404, "Unknown device")
				return
			}
		case "begin", "enable", "disable":
			ip := clientIP(r)
			if !s.auth.CheckRateLimit(ip) {
				writeError(w, 429, "Try later")
				return
			}
			valid := false
			if su.IsAdmin() {
				if s.driver.Mode() == "linux" && !panelAdminOnly() && su.Username == "root" {
					valid = s.driver.VerifySystemRootPassword(in.Password)
				} else {
					valid = auth.CheckPassword(s.store.GetAdmin().PasswordHash, in.Password)
				}
			} else if u, ok := s.store.GetPanelUser(su.UserID); ok {
				valid = auth.CheckPassword(u.PasswordHash, in.Password)
			}
			if !valid {
				s.auth.RecordFailure(ip)
				writeError(w, 403, "Incorrect password")
				return
			}
			if in.Action == "begin" && f.Secret == "" {
				accountLabel := su.Username
				if h := strings.TrimSpace(s.store.GetHostnameConfig().Domain); h != "" {
					accountLabel = su.Username + "@" + h
				}
				key, e := totp.Generate(totp.GenerateOpts{Issuer: "VeloPanel", AccountName: accountLabel})
				if e != nil {
					writeError(w, 500, "MFA unavailable")
					return
				}
				if s.access.pending == nil {
					s.access.pending = map[string]enrollment{}
				}
				for k, v := range s.access.pending {
					if time.Now().After(v.until) {
						delete(s.access.pending, k)
					}
				}
				s.access.pending[id] = enrollment{key.Secret(), time.Now().Add(10 * time.Minute)}
				out["secret"] = key.Secret()
				out["otpauth_url"] = key.URL()
				if img, err := key.Image(240, 240); err == nil {
					var buf bytes.Buffer
					if err := png.Encode(&buf, img); err == nil {
						out["qr_data_url"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
					}
				}
			} else {
				if in.Action == "enable" && f.Secret == "" {
					pending := s.access.pending[id]
					f.Secret = pending.key
					if time.Now().After(pending.until) || !checkOTP(&f, in.Code) {
						s.auth.RecordFailure(ip)
						writeError(w, 400, "Invalid or expired code")
						return
					}
					codes := []string{}
					for i := 0; i < 8; i++ {
						b := make([]byte, 10)
						if _, e := rand.Read(b); e != nil {
							writeError(w, 500, "Cannot generate codes")
							return
						}
						v := hex.EncodeToString(b)
						codes = append(codes, v)
						f.Codes = append(f.Codes, digest(v))
					}
					out["codes"] = codes
				} else if in.Action == "disable" && !(su.IsAdmin() && mustEnroll()) && f.Secret != "" && checkOTP(&f, in.Code) {
					f = Factor{}
				} else {
					s.auth.RecordFailure(ip)
					writeError(w, 400, "Invalid code or action")
					return
				}
				if s.savePrivate(name, f) != nil {
					writeError(w, 500, "Cannot save MFA")
					return
				}
				for k, d := range s.access.devices {
					if k != id && d.Account == account {
						delete(s.access.devices, k)
					}
				}
				delete(s.access.pending, id)
				s.saveDevicesLocked()
			}
		default:
			writeError(w, 400, "Invalid action")
			return
		}
		s.store.LogActivity("account_"+in.Action, su.Username, "ok", "Account settings")
	}
	devices := []Device{}
	for _, d := range s.access.devices {
		if d.Account == account && time.Since(d.Since) < 24*time.Hour {
			devices = append(devices, d)
		}
	}
	out["devices"] = devices
	out["enabled"] = f.Secret != ""
	out["remaining"] = len(f.Codes)
	writeJSON(w, 200, out)
}
func mustEnroll() bool { return os.Getenv("VP_REQUIRE_ADMIN_MFA") == "1" }
func (s *Server) enrolled(account string) bool {
	var f Factor
	return s.readPrivate("mfa-"+digest(account), &f) == nil && f.Secret != ""
}
func panelAdminOnly() bool { return os.Getenv("VP_PANEL_ADMIN_ONLY") == "1" }

func (s *Server) dropDevices(account string) {
	s.access.mu.Lock()
	defer s.access.mu.Unlock()
	s.ensureDevicesLocked()
	for id, d := range s.access.devices {
		if d.Account == account {
			delete(s.access.devices, id)
			delete(s.access.pending, id)
		}
	}
	s.saveDevicesLocked()
}
