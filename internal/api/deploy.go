package api

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"velopanel/internal/driver"
	"velopanel/internal/store"
)

type Deployment struct {
	URL, Branch, Revision string
	Auto                  bool
}

var repoRE = regexp.MustCompile(`^https://(github\.com|gitlab\.com)/[a-zA-Z0-9_-]+/[a-zA-Z0-9_.-]+$`)
var refRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_./-]{0,99}$`)

func (s *Server) configureDeploy(ctx context.Context, st store.Site, in ToolRequest) (string, error) {
	s.deployMu.Lock()
	defer s.deployMu.Unlock()
	name := "git-" + digest(st.ID)
	if in.Action == "stop-deploy" {
		return "", s.savePrivate(name, Deployment{})
	}
	return s.deploy(ctx, st, Deployment{URL: in.Value, Branch: in.Branch, Auto: in.Action == "auto-deploy"})
}
func (s *Server) deploy(ctx context.Context, st store.Site, d Deployment) (string, error) {
	if !st.Isolated || !repoRE.MatchString(d.URL) || !refRE.MatchString(d.Branch) || strings.Contains(d.Branch, "..") || strings.Contains(d.URL, "..") {
		return "", errors.New("use an isolated site and a public GitHub/GitLab HTTPS repository and valid branch")
	}
	ref, err := siteCommand(ctx, st, st.RootDir, "git", "ls-remote", "--exit-code", "--heads", d.URL, "refs/heads/"+d.Branch)
	if err != nil || len(strings.Fields(ref)) < 2 {
		return "", errors.New("cannot resolve branch")
	}
	sha := strings.Fields(ref)[0]
	if sha == d.Revision {
		return sha, nil
	}
	dir, e := os.MkdirTemp("", "vpdeploy-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(dir)
	if e = exec.CommandContext(ctx, "chown", driver.RuntimeUser(&st), dir).Run(); e != nil {
		return "", e
	}
	out, e := siteCommand(ctx, st, dir, "git", "clone", "--single-branch", "--depth=1", "--branch", d.Branch, "--", d.URL, "src")
	if e != nil {
		return out, e
	}
	src := filepath.Join(dir, "src")
	rev, e := siteCommand(ctx, st, src, "git", "rev-parse", "HEAD")
	if e != nil || strings.TrimSpace(rev) != sha {
		return "", errors.New("branch changed; retry deployment")
	}
	dest := filepath.Join(st.RootDir, st.PublicSubdir)
	if st.Preset == "laravel" || st.Preset == "nodejs" {
		dest = st.RootDir
	}
	out, e = siteCommand(ctx, st, src, "rsync", "-rt", "--no-links", "--exclude=.git", "--exclude=.env*", "--exclude=wp-config.php", "--", "./", dest+"/")
	if e != nil {
		return out, e
	}
	d.Revision = sha
	return sha, s.savePrivate("git-"+digest(st.ID), d)
}
func (s *Server) pollDeploy(ctx context.Context) {
	for _, st := range s.store.ListSites() {
		if ctx.Err() != nil {
			return
		}
		s.deployMu.Lock()
		var d Deployment
		if s.readPrivate("git-"+digest(st.ID), &d) == nil && d.Auto {
			c, cancel := context.WithTimeout(ctx, 2*time.Minute)
			sha, e := s.deploy(c, st, d)
			cancel()
			if e != nil {
				s.store.LogActivity("git", st.Domain, "error", "Deployment failed")
			} else if sha != d.Revision {
				s.store.LogActivity("git", st.Domain, "ok", sha)
			}
		}
		s.deployMu.Unlock()
	}
}
