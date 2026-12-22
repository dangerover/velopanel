package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"
	"velopanel/internal/driver"
	"velopanel/internal/store"
)

var importName = regexp.MustCompile("^[a-zA-Z0-9_]{1,32}$")

func (s *Server) importSQL(ctx context.Context, st store.Site, in ToolRequest) (string, error) {
	if !st.Isolated || !importName.MatchString(in.Database) {
		return "", errors.New("choose an isolated target and a database name without an extension")
	}
	var source io.Reader
	var dump *exec.Cmd
	if in.Action == "cpanel-sql" {
		if !importName.MatchString(in.Value) {
			return "", errors.New("invalid import account")
		}
		file := filepath.Join(importBase, in.Value, "mysql", in.Database+".sql")
		resolved, e := filepath.EvalSymlinks(file)
		if e != nil || resolved != file {
			return "", errors.New("expected mysql/NAME.sql under the import directory")
		}
		info, e := os.Stat(file)
		if e != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return "", errors.New("invalid dump")
		}
		f, e := os.Open(file)
		if e != nil {
			return "", e
		}
		defer f.Close()
		source = f
	} else {
		orig, ok := s.store.GetSite(in.Value)
		if !ok || orig.ID == st.ID || !orig.Isolated {
			return "", errors.New("choose a different isolated source")
		}
		found := false
		for _, db := range s.store.ListDatabases() {
			if db.SiteID == orig.ID && db.Name == in.Database {
				found = true
			}
		}
		if !found || driver.ValidateDBIdent(in.Database) != nil {
			return "", errors.New("database not assigned to source")
		}
		dump = exec.CommandContext(ctx, "mariadb-dump", "--single-transaction", "--skip-lock-tables", "--skip-triggers", "--no-tablespaces", in.Database)
		pipe, e := dump.StdoutPipe()
		if e != nil {
			return "", e
		}
		defer pipe.Close()
		source = pipe
	}
	if _, err := exec.LookPath("mariadb"); err != nil {
		return "", err
	}
	secret := make([]byte, 32)
	if _, e := rand.Read(secret); e != nil {
		return "", e
	}
	name := "vp" + hex.EncodeToString(secret[:10])
	password := hex.EncodeToString(secret[10:])
	s.hosting.mu.Lock()
	defer s.hosting.mu.Unlock()
	h, e := s.plans()
	if e != nil {
		return "", e
	}
	if n := h.plan(st.ID).Databases; n > 0 && s.resourceCounts(st).Databases >= n {
		return "", errors.New("database quota reached")
	}
	if err := s.driver.CreateDatabase(name, name, password); err != nil {
		return "", errors.New("cannot create destination database")
	}
	stored := false
	defer func() {
		if !stored {
			_ = s.driver.DeleteDatabase(name, name)
		}
	}()
	if dump != nil {
		if e = dump.Start(); e != nil {
			return "", e
		}
	}
	// Limit the SQL client to a new database and run it as the destination's OS identity.
	cmd := exec.CommandContext(ctx, "runuser", "-u", driver.RuntimeUser(&st), "--", "mariadb", "--no-defaults", "--binary-mode", "--local-infile=0", "--batch", "--user="+name, "--database="+name)
	cmd.Stdin = source
	cmd.Env = []string{"PATH=/usr/bin:/bin", "MYSQL_PWD=" + password}
	err := cmd.Run()
	if dump != nil {
		if err != nil {
			_ = dump.Process.Kill()
		}
		if e = dump.Wait(); e != nil {
			return "", errors.New("incomplete source export")
		}
	}
	if err != nil {
		return "", errors.New("SQL import failed; use a single-database SQL export without CREATE DATABASE or USE directives")
	}
	if e = s.store.AddDatabase(store.Database{ID: fmt.Sprintf("db_%d", time.Now().UnixNano()), Name: name, Username: name, SiteID: st.ID, CreatedAt: time.Now()}); e != nil {
		return "", e
	}
	stored = true
	return fmt.Sprintf("Database / user: %s\nHost: localhost\nPassword (shown once): %s\nConfigure the destination application separately.", name, password), nil
}
