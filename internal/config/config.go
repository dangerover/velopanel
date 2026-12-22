package config

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

type Config struct {
	Addr           string
	TLSAddr        string
	HostingAddr    string
	HostingTLSAddr string
	Mode           string // "linux" or "mock"
	DataDir        string
	WWWRoot        string
	AdminUser      string
	AdminPassword  string
	SessionSecret  string
	Version        string
}

func PortFromAddr(addr string, fallback int) int {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return fallback
	}
	if _, portStr, err := net.SplitHostPort(addr); err == nil {
		if p, err := strconv.Atoi(portStr); err == nil && p > 0 {
			return p
		}
	}
	if strings.HasPrefix(addr, ":") {
		if p, err := strconv.Atoi(strings.TrimPrefix(addr, ":")); err == nil && p > 0 {
			return p
		}
	}
	return fallback
}

func Load() *Config {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("VELOPANEL_MODE")))
	if mode == "" {
		if runtime.GOOS == "linux" && os.Geteuid() == 0 {
			mode = "linux"
		} else {
			mode = "mock"
		}
	}

	dataDir := strings.TrimSpace(os.Getenv("VELOPANEL_DATA_DIR"))
	if dataDir == "" {
		if mode == "linux" {
			dataDir = "/var/lib/velopanel"
		} else {
			dataDir = "./data"
		}
	}

	wwwRoot := strings.TrimSpace(os.Getenv("VELOPANEL_WWW_ROOT"))
	if wwwRoot == "" {
		if mode == "linux" {
			wwwRoot = "/var/www"
		} else {
			wwwRoot = filepath.Join(dataDir, "www")
		}
	}

	addr := strings.TrimSpace(os.Getenv("VELOPANEL_ADDR"))
	if addr == "" {
		addr = ":8080"
	}

	tlsAddr := strings.TrimSpace(os.Getenv("VELOPANEL_TLS_ADDR"))
	if tlsAddr == "" {
		tlsAddr = ":8443"
	}

	hostingAddr := strings.TrimSpace(os.Getenv("VELOPANEL_HOSTING_ADDR"))
	if hostingAddr == "" {
		hostingAddr = ":2082"
	}

	hostingTLSAddr := strings.TrimSpace(os.Getenv("VELOPANEL_HOSTING_TLS_ADDR"))
	if hostingTLSAddr == "" {
		hostingTLSAddr = ":2083"
	}

	adminUser := strings.TrimSpace(os.Getenv("VELOPANEL_ADMIN_USER"))
	if adminUser == "" {
		adminUser = "admin"
	}

	adminPass := strings.TrimSpace(os.Getenv("VELOPANEL_ADMIN_PASS"))
	secret := strings.TrimSpace(os.Getenv("VELOPANEL_SECRET"))
	if secret == "" {
		secret = loadOrCreateSecret(filepath.Join(dataDir, "session.secret"))
	}

	return &Config{
		Addr:           addr,
		TLSAddr:        tlsAddr,
		HostingAddr:    hostingAddr,
		HostingTLSAddr: hostingTLSAddr,
		Mode:           mode,
		DataDir:        dataDir,
		WWWRoot:        wwwRoot,
		AdminUser:      adminUser,
		AdminPassword:  adminPass,
		SessionSecret:  secret,
		Version:        "1.1.0-beta.1",
	}
}

func loadOrCreateSecret(path string) string {
	if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) >= 32 {
		return strings.TrimSpace(string(b))
	}
	_ = os.MkdirAll(filepath.Dir(path), 0700)
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	sec := hex.EncodeToString(buf)
	_ = os.WriteFile(path, []byte(sec), 0600)
	return sec
}
