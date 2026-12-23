package api

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const importBase = "/var/lib/velopanel-import"

func archivePath(raw string) (string, bool) {
	raw = strings.TrimPrefix(raw, "./")
	if raw == "" || strings.ContainsAny(raw, "\\\x00\r\n") || strings.HasPrefix(raw, "/") || path.Clean(raw) != raw {
		return "", false
	}
	parts := strings.Split(raw, "/")
	if parts[0] == ".." {
		return "", false
	}
	if len(parts) > 1 && parts[0] != "homedir" && parts[0] != "mysql" {
		parts = parts[1:]
	}
	if len(parts) == 2 && parts[0] == "mysql" && strings.HasSuffix(parts[1], ".sql") && importName.MatchString(strings.TrimSuffix(parts[1], ".sql")) {
		return strings.Join(parts, "/"), true
	}
	if len(parts) < 3 || parts[0] != "homedir" || parts[1] != "public_html" {
		return "", false
	}
	for _, part := range parts {
		if excluded(part) || part == ".." || part == "." || part == "" {
			return "", false
		}
	}
	return strings.Join(parts, "/"), true
}

// Keep only regular web files and single-database SQL exports. Ignore all archive ownership and modes.
func unpackAccount(ctx context.Context, base, user string) (string, error) {
	if !importName.MatchString(user) {
		return "", errors.New("invalid account name")
	}
	dest := filepath.Join(base, user)
	if _, e := os.Lstat(dest); !os.IsNotExist(e) {
		return "", errors.New("import directory already exists")
	}
	file := dest + ".tar.gz"
	fi, e := os.Lstat(file)
	if e != nil || !fi.Mode().IsRegular() {
		return "", errors.New("place USER.tar.gz in " + base)
	}
	f, e := os.Open(file)
	if e != nil {
		return "", e
	}
	defer f.Close()
	gz, e := gzip.NewReader(f)
	if e != nil {
		return "", e
	}
	defer gz.Close()
	dir, e := os.MkdirTemp(base, ".staging-*")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(dir)
	const maxBytes = int64(8 << 30)
	limited := &io.LimitedReader{R: gz, N: maxBytes + 1}
	reader := tar.NewReader(limited)
	var files, sql int
	for n := 0; ; n++ {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if n >= 200000 {
			return "", errors.New("archive entry limit reached")
		}
		header, e := reader.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return "", e
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		rel, ok := archivePath(header.Name)
		if !ok {
			continue
		}
		if header.Size < 0 || header.Size > 1<<30 {
			return "", errors.New("file exceeds 1 GiB limit")
		}
		target := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return "", err
		}
		dst, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return "", err
		}
		_, err = io.CopyN(dst, reader, header.Size)
		closeErr := dst.Close()
		if err != nil {
			return "", err
		}
		if closeErr != nil {
			return "", closeErr
		}
		if strings.HasPrefix(rel, "mysql/") {
			sql++
			if err := os.Chmod(target, 0600); err != nil {
				return "", err
			}
		} else {
			files++
		}
	}
	if _, err := io.Copy(io.Discard, limited); err != nil {
		return "", err
	}
	if limited.N == 0 {
		return "", errors.New("archive exceeds 8 GiB")
	}
	if files+sql == 0 {
		return "", errors.New("no supported account data")
	}
	if err := os.Rename(dir, dest); err != nil {
		return "", err
	}
	return fmt.Sprintf("%d web files, %d SQL files. Review before importing.", files, sql), nil
}
