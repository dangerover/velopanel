package driver

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const HtpasswdDir = "/etc/velopanel/htpasswd"

var (
	htUserRe      = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._\-]{1,31}$`)
	safeIDRe      = regexp.MustCompile(`^[a-zA-Z0-9_\-]{3,64}$`)
	redirectPathRe = regexp.MustCompile(`^/[a-zA-Z0-9._/\-]*$`)
)

func ValidateRedirectPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if len(p) > 256 || strings.Contains(p, "..") || strings.ContainsAny(p, " \t\r\n;\"'{}()\\") || !redirectPathRe.MatchString(p) {
		return "", errors.New("gecersiz kaynak yolu (ornek: /eski-sayfa)")
	}
	return p, nil
}

func ValidateRedirectTarget(u string) (string, error) {
	u = strings.TrimSpace(u)
	if len(u) < 1 || len(u) > 1024 || strings.ContainsAny(u, " \t\r\n;\"'{}()\\") {
		return "", errors.New("gecersiz hedef URL (bosluk veya gecersiz karakter iceremez)")
	}
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "/") {
		return "", errors.New("hedef URL http://, https:// veya / ile baslamalidir")
	}
	return u, nil
}

func ValidateProtectedPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if len(p) > 256 || strings.Contains(p, "..") || strings.ContainsAny(p, " \t\r\n;\"'{}()\\") || !redirectPathRe.MatchString(p) {
		return "", errors.New("gecersiz dizin yolu (ornek: /admin veya /panel)")
	}
	return p, nil
}

func ValidateHtpasswdUser(u string) error {
	if !htUserRe.MatchString(strings.TrimSpace(u)) {
		return errors.New("kullanici adi 2-32 karakter olmali (a-z, 0-9, ., _, -)")
	}
	return nil
}

func HtpasswdFilePath(siteID, dirID string) string {
	return filepath.Join(HtpasswdDir, siteID+"_"+dirID+".htpasswd")
}

func bcryptHtpasswdHash(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	// Apache/Nginx/LiteSpeed expect $2y$ prefix for bcrypt htpasswd hashes
	s := string(b)
	if strings.HasPrefix(s, "$2a$") {
		s = "$2y$" + s[4:]
	}
	return s, nil
}

func (d *LinuxDriver) SyncProtectedDirPassword(siteID, dirID, username, password string) error {
	if !safeIDRe.MatchString(siteID) || !safeIDRe.MatchString(dirID) {
		return errors.New("invalid site or directory id")
	}
	username = strings.TrimSpace(username)
	if err := ValidateHtpasswdUser(username); err != nil {
		return err
	}
	if len(password) < 4 {
		return errors.New("sifre en az 4 karakter olmalidir")
	}
	if err := os.MkdirAll(HtpasswdDir, 0750); err != nil {
		return err
	}
	_, _ = runCmd(5*time.Second, "chgrp", "www-data", HtpasswdDir)

	hash, err := bcryptHtpasswdHash(password)
	if err != nil {
		return err
	}
	path := HtpasswdFilePath(siteID, dirID)
	entries := map[string]string{}
	if b, err := os.ReadFile(path); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if idx := strings.IndexByte(line, ':'); idx > 0 {
				entries[line[:idx]] = line[idx+1:]
			}
		}
	}
	entries[username] = hash
	var out strings.Builder
	for k, v := range entries {
		out.WriteString(k + ":" + v + "\n")
	}
	if err := os.WriteFile(path, []byte(out.String()), 0640); err != nil {
		return err
	}
	_, _ = runCmd(5*time.Second, "chgrp", "www-data", path)
	return nil
}

func (d *LinuxDriver) RemoveProtectedDirUser(siteID, dirID, username string) error {
	if !safeIDRe.MatchString(siteID) || !safeIDRe.MatchString(dirID) {
		return errors.New("invalid site or directory id")
	}
	path := HtpasswdFilePath(siteID, dirID)
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var out strings.Builder
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.IndexByte(line, ':'); idx > 0 && line[:idx] == username {
			continue
		}
		out.WriteString(line + "\n")
	}
	if err := os.WriteFile(path, []byte(out.String()), 0640); err != nil {
		return err
	}
	_, _ = runCmd(5*time.Second, "chgrp", "www-data", path)
	return nil
}

func (d *LinuxDriver) DeleteProtectedDirFile(siteID, dirID string) error {
	if !safeIDRe.MatchString(siteID) || !safeIDRe.MatchString(dirID) {
		return errors.New("invalid site or directory id")
	}
	err := os.Remove(HtpasswdFilePath(siteID, dirID))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func sanitizeRealmLabel(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' || r == '\r' || r == '\n' || r == ';' || r == '{' || r == '}' {
			return ' '
		}
		return r
	}, s)
	if s == "" {
		return "Restricted Area"
	}
	if len(s) > 64 {
		s = s[:64]
	}
	return s
}
