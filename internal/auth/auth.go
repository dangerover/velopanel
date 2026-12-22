package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const CookieName = "velopanel_session"

// Precomputed dummy bcrypt hash used to equalize timing when a username does not exist.
var dummyBcryptHash = []byte("$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy")

type Manager struct {
	secret   []byte
	mu       sync.Mutex
	attempts map[string][]time.Time
	locked   map[string]time.Time
}

func NewManager(secret string) *Manager {
	return &Manager{
		secret:   []byte(secret),
		attempts: make(map[string][]time.Time),
		locked:   make(map[string]time.Time),
	}
}

func EqualUsername(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func DummyCheckPassword(plain string) {
	_ = bcrypt.CompareHashAndPassword(dummyBcryptHash, []byte(plain))
}

func HashPassword(plain string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func CheckPassword(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

func GenerateRandomPassword(length int) string {
	const chars = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buf := make([]byte, length)
	_, _ = rand.Read(buf)
	out := make([]byte, length)
	for i := range buf {
		out[i] = chars[int(buf[i])%len(chars)]
	}
	return string(out)
}

func (m *Manager) CheckRateLimit(ip string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if until, ok := m.locked[ip]; ok {
		if now.Before(until) {
			return false
		}
		delete(m.locked, ip)
	}
	cutoff := now.Add(-10 * time.Minute)
	var valid []time.Time
	for _, t := range m.attempts[ip] {
		if t.After(cutoff) {
			valid = append(valid, t)
		}
	}
	m.attempts[ip] = valid
	if len(valid) >= 8 {
		m.locked[ip] = now.Add(15 * time.Minute)
		return false
	}
	return true
}

func (m *Manager) RecordFailure(ip string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	m.attempts[ip] = append(m.attempts[ip], now)
	if len(m.attempts[ip]) >= 8 {
		m.locked[ip] = now.Add(15 * time.Minute)
	}
}

func (m *Manager) ClearFailures(ip string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.attempts, ip)
	delete(m.locked, ip)
}

type RateLimitStats struct {
	LockedIPs      []string `json:"locked_ips"`
	TrackedIPs     int      `json:"tracked_ips"`
	MaxAttempts    int      `json:"max_attempts"`
	WindowMinutes  int      `json:"window_minutes"`
	LockoutMinutes int      `json:"lockout_minutes"`
}

func (m *Manager) GetRateLimitStats() RateLimitStats {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	locked := make([]string, 0)
	for ip, until := range m.locked {
		if now.Before(until) {
			locked = append(locked, ip)
		} else {
			delete(m.locked, ip)
		}
	}
	return RateLimitStats{
		LockedIPs:      locked,
		TrackedIPs:     len(m.attempts),
		MaxAttempts:    8,
		WindowMinutes:  10,
		LockoutMinutes: 15,
	}
}

type SessionClaims struct {
	Username string
	Role     string // "admin" or "site"
	SiteID   string
	IssuedAt int64
}

func (m *Manager) CreateToken(username, role, siteID string, ttl time.Duration) string {
	now := time.Now().Unix()
	exp := now + int64(ttl.Seconds())
	nonce := make([]byte, 12)
	_, _ = rand.Read(nonce)
	payload := fmt.Sprintf("%s|%s|%s|%d|%s|%d", username, role, siteID, exp, hex.EncodeToString(nonce), now)
	encoded := base64.RawURLEncoding.EncodeToString([]byte(payload))
	sig := m.sign(encoded)
	return encoded + "." + sig
}

func (m *Manager) VerifyToken(token string) (*SessionClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return nil, errors.New("invalid token format")
	}
	expected := m.sign(parts[0])
	if !hmac.Equal([]byte(parts[1]), []byte(expected)) {
		return nil, errors.New("invalid signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, err
	}
	fields := strings.Split(string(raw), "|")
	// Backward compatibility with legacy 3-field admin tokens
	if len(fields) == 3 {
		exp, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || time.Now().Unix() > exp {
			return nil, errors.New("session expired")
		}
		return &SessionClaims{Username: fields[0], Role: "admin"}, nil
	}
	if len(fields) != 5 && len(fields) != 6 {
		return nil, errors.New("malformed payload")
	}
	exp, err := strconv.ParseInt(fields[3], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return nil, errors.New("session expired")
	}
	var iat int64
	if len(fields) == 6 {
		iat, _ = strconv.ParseInt(fields[5], 10, 64)
	}
	return &SessionClaims{
		Username: fields[0],
		Role:     fields[1],
		SiteID:   fields[2],
		IssuedAt: iat,
	}, nil
}

func isHTTPSRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (m *Manager) SetSessionCookie(w http.ResponseWriter, r *http.Request, username, role, siteID string) string {
	token := m.CreateToken(username, role, siteID, 24*time.Hour)
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPSRequest(r),
		MaxAge:   86400,
	})
	return token
}

func (m *Manager) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (m *Manager) AuthenticateRequest(r *http.Request) (*SessionClaims, bool) {
	c, err := r.Cookie(CookieName)
	if err != nil || c.Value == "" {
		return nil, false
	}
	claims, err := m.VerifyToken(c.Value)
	if err != nil {
		return nil, false
	}
	return claims, true
}

func (m *Manager) sign(data string) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(data))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
