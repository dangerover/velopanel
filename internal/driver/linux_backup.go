package driver

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"velopanel/internal/store"
)

const BackupRootDir = "/var/backups/velopanel"

type backupManifest struct {
	Version        string    `json:"version"`
	Scope          string    `json:"scope"`
	Domain         string    `json:"domain"`
	SiteID         string    `json:"site_id,omitempty"`
	PHPVersion     string    `json:"php_version,omitempty"`
	Preset         string    `json:"preset,omitempty"`
	IncludesFiles  bool      `json:"includes_files"`
	IncludesDB     bool      `json:"includes_db"`
	IncludesConfig bool      `json:"includes_config"`
	FilesSubdir    string    `json:"files_subdir,omitempty"`
	Databases      []string  `json:"databases,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

// fastGzipProgram prefers multi-core pigz -1 when available, falling back to gzip -1.
// Level 1 is 4-8x faster than default level 6 on large sites containing PDFs/images/archives.
func fastGzipProgram() string {
	if _, err := exec.LookPath("pigz"); err == nil {
		return "pigz -1"
	}
	return "gzip -1"
}

func ensureBackupDir() error {
	if err := os.MkdirAll(BackupRootDir, 0700); err != nil {
		return err
	}
	_ = os.Chmod(BackupRootDir, 0700)
	return nil
}

func dumpSingleDatabase(dbName, destFile string) error {
	if err := ValidateDBIdent(dbName); err != nil {
		return err
	}
	bin := "mariadb-dump"
	if _, err := exec.LookPath(bin); err != nil {
		bin = "mysqldump"
	}
	outFile, err := os.OpenFile(destFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer outFile.Close()

	cmd := exec.Command(bin, "--single-transaction", "--routines", "--triggers", "--quick", dbName)
	cmd.Stdout = outFile
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("database dump failed (%s): %s", dbName, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func copyFileIfExists(src, dst string) bool {
	b, err := os.ReadFile(src)
	if err != nil {
		return false
	}
	_ = os.MkdirAll(filepath.Dir(dst), 0700)
	return os.WriteFile(dst, b, 0600) == nil
}

func (d *LinuxDriver) CreateSiteBackup(site store.Site, dbNames []string, includeFiles, includeDB bool) (*BackupArchiveResult, error) {
	if err := ValidateDomain(site.Domain); err != nil {
		return nil, err
	}
	if !includeFiles && !includeDB {
		return nil, errors.New("select at least one backup item (files or databases)")
	}
	if err := ensureBackupDir(); err != nil {
		return nil, err
	}

	stamp := time.Now().Format("20060102-150405")
	filename := fmt.Sprintf("%s_%s.tar.gz", site.Domain, stamp)
	finalPath := filepath.Join(BackupRootDir, filename)

	stageDir, err := os.MkdirTemp("", "vp-bak-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stageDir)

	var dumpedDBs []string
	if includeDB && len(dbNames) > 0 {
		dbDir := filepath.Join(stageDir, "databases")
		_ = os.MkdirAll(dbDir, 0700)
		for _, dbName := range dbNames {
			if err := ValidateDBIdent(dbName); err != nil {
				continue
			}
			destSQL := filepath.Join(dbDir, dbName+".sql")
			if err := dumpSingleDatabase(dbName, destSQL); err != nil {
				return nil, err
			}
			dumpedDBs = append(dumpedDBs, dbName)
		}
	}

	filesSubdir := ""
	siteParentDir := ""
	if includeFiles {
		if st, err := os.Stat(site.RootDir); err == nil && st.IsDir() {
			cleanRoot := filepath.Clean(site.RootDir)
			siteParentDir = filepath.Dir(cleanRoot)
			filesSubdir = filepath.Base(cleanRoot)
		}
	}

	// Copy site VHost configs if present
	cfgCopied := false
	cfgDir := filepath.Join(stageDir, "config")
	if copyFileIfExists(filepath.Join("/etc/nginx/sites-available", site.Domain+".conf"), filepath.Join(cfgDir, "nginx.conf")) {
		cfgCopied = true
	}
	if copyFileIfExists(filepath.Join("/usr/local/lsws/conf/vhosts-velopanel", site.Domain+".conf"), filepath.Join(cfgDir, "litespeed.conf")) {
		cfgCopied = true
	}
	if copyFileIfExists(filepath.Join("/usr/local/ols/conf/vhosts", site.Domain, "vhconf.conf"), filepath.Join(cfgDir, "openlitespeed.conf")) {
		cfgCopied = true
	}
	if copyFileIfExists(filepath.Join(bindZonesDir, "db."+site.Domain), filepath.Join(cfgDir, "dns.zone")) {
		cfgCopied = true
	}

	manifest := backupManifest{
		Version:        "1.1",
		Scope:          "site",
		Domain:         site.Domain,
		SiteID:         site.ID,
		PHPVersion:     site.PHPVersion,
		Preset:         site.Preset,
		IncludesFiles:  filesSubdir != "",
		IncludesDB:     len(dumpedDBs) > 0,
		IncludesConfig: cfgCopied,
		FilesSubdir:    filesSubdir,
		Databases:      dumpedDBs,
		CreatedAt:      time.Now(),
	}
	mb, _ := json.MarshalIndent(manifest, "", "  ")
	_ = os.WriteFile(filepath.Join(stageDir, "manifest.json"), mb, 0600)

	// Build final .tar.gz in a SINGLE pass (no double-gzip and no multi-GB temp copy in /tmp).
	tmpFinal := finalPath + ".tmp"
	tarArgs := []string{"-I", fastGzipProgram(), "-cf", tmpFinal, "-C", stageDir, "."}
	if filesSubdir != "" && siteParentDir != "" {
		tarArgs = append(tarArgs, "-C", siteParentDir, filesSubdir)
	}
	if out, err := runCmd(60*time.Minute, "tar", tarArgs...); err != nil {
		_ = os.Remove(tmpFinal)
		return nil, fmt.Errorf("failed to build backup archive: %s", out)
	}
	_ = os.Chmod(tmpFinal, 0600)
	if err := os.Rename(tmpFinal, finalPath); err != nil {
		_ = os.Remove(tmpFinal)
		return nil, err
	}

	info, err := os.Stat(finalPath)
	if err != nil {
		return nil, err
	}
	return &BackupArchiveResult{
		Filename:       filename,
		FilePath:       finalPath,
		SizeBytes:      info.Size(),
		DatabaseNames:  dumpedDBs,
		IncludesConfig: cfgCopied,
	}, nil
}

func (d *LinuxDriver) CreateFullBackup(sites []store.Site, dbs []store.Database, dataDir string) (*BackupArchiveResult, error) {
	if err := ensureBackupDir(); err != nil {
		return nil, err
	}

	stamp := time.Now().Format("20060102-150405")
	filename := fmt.Sprintf("velopanel-full_%s.tar.gz", stamp)
	finalPath := filepath.Join(BackupRootDir, filename)

	stageDir, err := os.MkdirTemp("", "vp-fullbak-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stageDir)

	// 1. Panel state & configs
	copyFileIfExists(filepath.Join(dataDir, "state.json"), filepath.Join(stageDir, "panel", "state.json"))

	// 2. All MariaDB databases
	var dumpedDBs []string
	if len(dbs) > 0 {
		dbDir := filepath.Join(stageDir, "databases")
		_ = os.MkdirAll(dbDir, 0700)
		for _, db := range dbs {
			if err := ValidateDBIdent(db.Name); err != nil {
				continue
			}
			destSQL := filepath.Join(dbDir, db.Name+".sql")
			if err := dumpSingleDatabase(db.Name, destSQL); err == nil {
				dumpedDBs = append(dumpedDBs, db.Name)
			}
		}
	}

	// 3. Collect all site directories for single-pass archiving (no double-gzip)
	var siteTarArgs []string
	if len(sites) > 0 {
		for _, st := range sites {
			if info, err := os.Stat(st.RootDir); err == nil && info.IsDir() {
				cleanRoot := filepath.Clean(st.RootDir)
				siteTarArgs = append(siteTarArgs, "-C", filepath.Dir(cleanRoot), filepath.Base(cleanRoot))
			}
		}
	}

	// 4. BIND9 zones & web server configs
	if _, err := os.Stat(bindZonesDir); err == nil {
		_, _ = runCmd(2*time.Minute, "tar", "-cf", filepath.Join(stageDir, "bind-zones.tar"), "-C", bindZonesDir, ".")
	}
	if _, err := os.Stat("/etc/nginx/sites-available"); err == nil {
		_, _ = runCmd(2*time.Minute, "tar", "-cf", filepath.Join(stageDir, "nginx-vhosts.tar"), "-C", "/etc/nginx/sites-available", ".")
	}

	manifest := backupManifest{
		Version:        "1.1",
		Scope:          "full",
		Domain:         "full-server",
		IncludesFiles:  len(siteTarArgs) > 0,
		IncludesDB:     len(dumpedDBs) > 0,
		IncludesConfig: true,
		Databases:      dumpedDBs,
		CreatedAt:      time.Now(),
	}
	mb, _ := json.MarshalIndent(manifest, "", "  ")
	_ = os.WriteFile(filepath.Join(stageDir, "manifest.json"), mb, 0600)

	tmpFinal := finalPath + ".tmp"
	fullArgs := append([]string{"-I", fastGzipProgram(), "-cf", tmpFinal, "-C", stageDir, "."}, siteTarArgs...)
	if out, err := runCmd(120*time.Minute, "tar", fullArgs...); err != nil {
		_ = os.Remove(tmpFinal)
		return nil, fmt.Errorf("failed to create full backup archive: %s", out)
	}
	_ = os.Chmod(tmpFinal, 0600)
	if err := os.Rename(tmpFinal, finalPath); err != nil {
		_ = os.Remove(tmpFinal)
		return nil, err
	}

	info, err := os.Stat(finalPath)
	if err != nil {
		return nil, err
	}
	return &BackupArchiveResult{
		Filename:       filename,
		FilePath:       finalPath,
		SizeBytes:      info.Size(),
		DatabaseNames:  dumpedDBs,
		IncludesConfig: true,
	}, nil
}

func validateTarEntriesSafe(archivePath string) error {
	out, err := runCmd(5*time.Minute, "tar", "-tzf", archivePath)
	if err != nil {
		return fmt.Errorf("invalid archive: %s", out)
	}
	for _, line := range strings.Split(out, "\n") {
		p := strings.TrimSpace(line)
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "/") || strings.Contains(p, "..") {
			return fmt.Errorf("unsafe archive entry blocked: %s", p)
		}
	}
	return nil
}

func (d *LinuxDriver) RestoreSiteBackup(filePath string, site store.Site, restoreFiles, restoreDB bool) (string, error) {
	if !restoreFiles && !restoreDB {
		return "", errors.New("select at least files or databases to restore")
	}
	safePath, err := ResolveSafePath(BackupRootDir, filepath.Base(filePath))
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(safePath); err != nil {
		return "", errors.New("backup archive file does not exist on disk")
	}
	if err := validateTarEntriesSafe(safePath); err != nil {
		return "", err
	}

	stageDir, err := os.MkdirTemp("", "vp-restore-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stageDir)

	if out, err := runCmd(60*time.Minute, "tar", "-xzf", safePath, "--no-same-owner", "-C", stageDir); err != nil {
		return "", fmt.Errorf("failed to extract backup archive: %s", out)
	}

	var manifest backupManifest
	if mb, err := os.ReadFile(filepath.Join(stageDir, "manifest.json")); err == nil {
		_ = json.Unmarshal(mb, &manifest)
	}

	var logBuf strings.Builder

	if restoreFiles {
		filesTar := filepath.Join(stageDir, "files.tar.gz")
		subdir := strings.TrimSpace(manifest.FilesSubdir)
		if subdir == "" {
			subdir = filepath.Base(filepath.Clean(site.RootDir))
		}
		subdirPath := filepath.Join(stageDir, filepath.Base(subdir))

		if _, err := os.Stat(filesTar); err == nil {
			// Legacy nested files.tar.gz archive format (v1.0)
			if err := validateTarEntriesSafe(filesTar); err != nil {
				return "", err
			}
			_ = os.MkdirAll(site.RootDir, 0755)
			if out, err := runCmd(60*time.Minute, "tar", "-xzf", filesTar, "--no-same-owner", "-C", site.RootDir); err != nil {
				return "", fmt.Errorf("failed to restore site files: %s", out)
			}
			_, _ = runCmd(5*time.Minute, "chown", "-R", "www-data:www-data", site.RootDir)
			logBuf.WriteString(fmt.Sprintf("Restored site files into %s (www-data:www-data)\n", site.RootDir))
		} else if info, err := os.Stat(subdirPath); err == nil && info.IsDir() {
			// Single-pass archive format (v1.1)
			_ = os.MkdirAll(site.RootDir, 0755)
			if out, err := runCmd(30*time.Minute, "cp", "-a", subdirPath+"/.", site.RootDir+"/"); err != nil {
				return "", fmt.Errorf("failed to restore site files: %s", out)
			}
			_, _ = runCmd(5*time.Minute, "chown", "-R", "www-data:www-data", site.RootDir)
			logBuf.WriteString(fmt.Sprintf("Restored site files into %s (www-data:www-data)\n", site.RootDir))
		} else {
			logBuf.WriteString("No site files found inside archive; skipped files restore.\n")
		}
	}

	if restoreDB {
		dbDir := filepath.Join(stageDir, "databases")
		entries, err := os.ReadDir(dbDir)
		if err == nil && len(entries) > 0 {
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
					continue
				}
				dbName := strings.TrimSuffix(e.Name(), ".sql")
				if err := ValidateDBIdent(dbName); err != nil {
					continue
				}
				sqlFile := filepath.Join(dbDir, e.Name())
				if err := restoreSingleDatabaseFile(dbName, sqlFile); err != nil {
					return logBuf.String(), err
				}
				logBuf.WriteString(fmt.Sprintf("Restored MySQL database: %s\n", dbName))
			}
		} else {
			logBuf.WriteString("No database SQL dumps found inside archive; skipped DB restore.\n")
		}
	}

	return strings.TrimSpace(logBuf.String()), nil
}

func restoreSingleDatabaseFile(dbName, sqlFile string) error {
	if err := ValidateDBIdent(dbName); err != nil {
		return err
	}
	bin := "mariadb"
	if _, err := exec.LookPath(bin); err != nil {
		bin = "mysql"
	}
	// Ensure target database exists before importing dump
	createCmd := exec.Command(bin, "-e", fmt.Sprintf("CREATE DATABASE IF NOT EXISTS `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;", dbName))
	var cErr strings.Builder
	createCmd.Stderr = &cErr
	if err := createCmd.Run(); err != nil {
		return fmt.Errorf("failed to ensure database %s: %s", dbName, strings.TrimSpace(cErr.String()))
	}

	f, err := os.Open(sqlFile)
	if err != nil {
		return err
	}
	defer f.Close()

	cmd := exec.Command(bin, dbName)
	cmd.Stdin = f
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to restore database %s: %s", dbName, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func (d *LinuxDriver) RestoreFullBackup(filePath string, sites []store.Site, restoreFiles, restoreDB bool) (string, error) {
	if !restoreFiles && !restoreDB {
		return "", errors.New("select at least files or databases to restore")
	}
	safePath, err := ResolveSafePath(BackupRootDir, filepath.Base(filePath))
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(safePath); err != nil {
		return "", errors.New("backup archive file does not exist on disk")
	}
	if err := validateTarEntriesSafe(safePath); err != nil {
		return "", err
	}

	stageDir, err := os.MkdirTemp("", "vp-full-restore-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stageDir)

	if out, err := runCmd(90*time.Minute, "tar", "-xzf", safePath, "--no-same-owner", "-C", stageDir); err != nil {
		return "", fmt.Errorf("failed to extract full backup archive: %s", out)
	}

	var logBuf strings.Builder

	if restoreFiles {
		restoredSites := 0
		for _, st := range sites {
			base := filepath.Base(filepath.Clean(st.RootDir))
			srcDir := filepath.Join(stageDir, base)
			if info, err := os.Stat(srcDir); err == nil && info.IsDir() {
				_ = os.MkdirAll(st.RootDir, 0755)
				if out, err := runCmd(30*time.Minute, "cp", "-a", srcDir+"/.", st.RootDir+"/"); err != nil {
					return logBuf.String(), fmt.Errorf("failed to restore site %s: %s", st.Domain, out)
				}
				_, _ = runCmd(5*time.Minute, "chown", "-R", "www-data:www-data", st.RootDir)
				logBuf.WriteString(fmt.Sprintf("Restored site files: %s -> %s\n", st.Domain, st.RootDir))
				restoredSites++
			}
		}
		if restoredSites == 0 {
			logBuf.WriteString("No matching site directories found inside full archive.\n")
		}
	}

	if restoreDB {
		dbDir := filepath.Join(stageDir, "databases")
		entries, err := os.ReadDir(dbDir)
		if err == nil && len(entries) > 0 {
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
					continue
				}
				dbName := strings.TrimSuffix(e.Name(), ".sql")
				if err := ValidateDBIdent(dbName); err != nil {
					continue
				}
				sqlFile := filepath.Join(dbDir, e.Name())
				if err := restoreSingleDatabaseFile(dbName, sqlFile); err != nil {
					return logBuf.String(), err
				}
				logBuf.WriteString(fmt.Sprintf("Restored MySQL database: %s\n", dbName))
			}
		} else {
			logBuf.WriteString("No database SQL dumps found inside full archive.\n")
		}
	}

	return strings.TrimSpace(logBuf.String()), nil
}

func (d *LinuxDriver) RestoreUploadedFile(filePath, origFilename string, site store.Site, dbName string, restoreFiles, restoreDB bool) (string, error) {
	lower := strings.ToLower(strings.TrimSpace(origFilename))
	switch {
	case strings.HasSuffix(lower, ".sql"):
		if strings.TrimSpace(dbName) == "" {
			return "", errors.New("target database name is required to restore a .sql file")
		}
		if err := restoreSingleDatabaseFile(dbName, filePath); err != nil {
			return "", err
		}
		return fmt.Sprintf("Restored SQL dump (%s) into MySQL database: %s", filepath.Base(origFilename), dbName), nil

	case strings.HasSuffix(lower, ".sql.gz"):
		if strings.TrimSpace(dbName) == "" {
			return "", errors.New("target database name is required to restore a .sql.gz file")
		}
		tmpSQL, err := os.CreateTemp("", "vp-sqlgz-*.sql")
		if err != nil {
			return "", err
		}
		tmpSQLPath := tmpSQL.Name()
		tmpSQL.Close()
		defer os.Remove(tmpSQLPath)

		cmd := exec.Command("gzip", "-dc", filePath)
		outFile, err := os.OpenFile(tmpSQLPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
		if err != nil {
			return "", err
		}
		cmd.Stdout = outFile
		var stderr strings.Builder
		cmd.Stderr = &stderr
		runErr := cmd.Run()
		outFile.Close()
		if runErr != nil {
			return "", fmt.Errorf("failed to decompress .sql.gz: %s", strings.TrimSpace(stderr.String()))
		}
		if err := restoreSingleDatabaseFile(dbName, tmpSQLPath); err != nil {
			return "", err
		}
		return fmt.Sprintf("Restored compressed SQL dump (%s) into MySQL database: %s", filepath.Base(origFilename), dbName), nil

	case strings.HasSuffix(lower, ".zip"):
		_ = os.MkdirAll(site.RootDir, 0755)
		dest := site.RootDir
		if strings.TrimSpace(site.PublicSubdir) != "" {
			dest = filepath.Join(site.RootDir, site.PublicSubdir)
			_ = os.MkdirAll(dest, 0755)
		}
		n, err := SafeUnzip(filePath, dest)
		if err != nil {
			return "", fmt.Errorf("zip restore failed: %w", err)
		}
		_, _ = runCmd(5*time.Minute, "chown", "-R", "www-data:www-data", site.RootDir)
		return fmt.Sprintf("Extracted %d files from %s into %s (www-data:www-data)", n, filepath.Base(origFilename), dest), nil

	case strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz"):
		// Check if it's a standard VeloPanel archive (manifest.json / databases/ / files.tar.gz)
		out, err := d.RestoreSiteBackup(filePath, site, restoreFiles, restoreDB)
		if err != nil {
			return out, err
		}
		// If archive had no manifest/site-folder match (generic tar.gz of website files), extract into public_subdir
		if restoreFiles && strings.Contains(out, "No site files found inside archive") {
			if err := validateTarEntriesSafe(filePath); err != nil {
				return out, err
			}
			dest := site.RootDir
			if strings.TrimSpace(site.PublicSubdir) != "" {
				dest = filepath.Join(site.RootDir, site.PublicSubdir)
			}
			_ = os.MkdirAll(dest, 0755)
			if tout, terr := runCmd(30*time.Minute, "tar", "-xzf", filePath, "--no-same-owner", "-C", dest); terr != nil {
				return out, fmt.Errorf("failed to extract generic tar.gz: %s", tout)
			}
			_, _ = runCmd(5*time.Minute, "chown", "-R", "www-data:www-data", site.RootDir)
			return fmt.Sprintf("Extracted archive %s directly into %s (www-data:www-data)", filepath.Base(origFilename), dest), nil
		}
		return out, nil

	default:
		return "", errors.New("unsupported backup format (supported: .tar.gz, .tgz, .zip, .sql, .sql.gz)")
	}
}

func (d *LinuxDriver) DeleteBackupFile(filePath string) error {
	if strings.TrimSpace(filePath) == "" {
		return nil
	}
	safePath, err := ResolveSafePath(BackupRootDir, filepath.Base(filePath))
	if err != nil {
		return err
	}
	err = os.Remove(safePath)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (d *LinuxDriver) GetBackupStorageStats() (*BackupStorageStats, error) {
	_ = ensureBackupDir()
	st := &BackupStorageStats{Dir: BackupRootDir}
	if entries, err := os.ReadDir(BackupRootDir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ln := strings.ToLower(e.Name())
			if !strings.HasSuffix(ln, ".tar.gz") && !strings.HasSuffix(ln, ".tgz") &&
				!strings.HasSuffix(ln, ".zip") && !strings.HasSuffix(ln, ".sql") && !strings.HasSuffix(ln, ".sql.gz") {
				continue
			}
			if info, err := e.Info(); err == nil {
				st.UsedBytes += info.Size()
				st.FileCount++
			}
		}
	}
	if out, err := runCmd(3*time.Second, "df", "-B1", BackupRootDir); err == nil {
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) >= 2 {
			fields := strings.Fields(lines[1])
			if len(fields) >= 4 {
				avail, _ := strconv.ParseInt(fields[3], 10, 64)
				st.FreeBytes = avail
			}
		}
	}
	return st, nil
}
