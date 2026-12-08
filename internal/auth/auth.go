package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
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

type Manager struct {
	secret   []byte
	mu       sync.Mutex
	attempts map[string][]time.Time
}

func NewManager(secret string) *Manager {
	return &Manager{
		secret:   []byte(secret),
		attempts: make(map[string][]time.Time),
	}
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
	cutoff := now.Add(-5 * time.Minute)
	var valid []time.Time
	for _, t := range m.attempts[ip] {
		if t.After(cutoff) {
			valid = append(valid, t)
		}
	}
	m.attempts[ip] = valid
	return len(valid) < 15
}

func (m *Manager) RecordFailure(ip string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.attempts[ip] = append(m.attempts[ip], time.Now())
}

func (m *Manager) ClearFailures(ip string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.attempts, ip)
}

type SessionClaims struct {
	Username string
	Role     string // "admin" or "site"
	SiteID   string
}

func (m *Manager) CreateToken(username, role, siteID string, ttl time.Duration) string {
	exp := time.Now().Add(ttl).Unix()
	nonce := make([]byte, 8)
	_, _ = rand.Read(nonce)
	payload := fmt.Sprintf("%s|%s|%s|%d|%s", username, role, siteID, exp, hex.EncodeToString(nonce))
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
	if len(fields) != 5 {
		return nil, errors.New("malformed payload")
	}
	exp, err := strconv.ParseInt(fields[3], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return nil, errors.New("session expired")
	}
	return &SessionClaims{
		Username: fields[0],
		Role:     fields[1],
		SiteID:   fields[2],
	}, nil
}

func (m *Manager) SetSessionCookie(w http.ResponseWriter, r *http.Request, username, role, siteID string) {
	token := m.CreateToken(username, role, siteID, 24*time.Hour)
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil,
		MaxAge:   86400,
	})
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
