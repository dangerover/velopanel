package config

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type Config struct {
	Addr          string
	TLSAddr       string
	Mode          string // "linux" or "mock"
	DataDir       string
	WWWRoot       string
	AdminUser     string
	AdminPassword string
	SessionSecret string
	Version       string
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
		Addr:          addr,
		TLSAddr:       tlsAddr,
		Mode:          mode,
		DataDir:       dataDir,
		WWWRoot:       wwwRoot,
		AdminUser:     adminUser,
		AdminPassword: adminPass,
		SessionSecret: secret,
		Version:       "1.0.0",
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
