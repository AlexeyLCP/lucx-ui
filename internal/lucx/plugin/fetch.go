// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package plugin

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Install-by-link fetches a public GitHub repository and runs it through the
// same manifest validation and extraction contract as a ZIP upload. The link
// shape and flow (preview the manifest, then install on confirm) follow the
// community plugin system by AllIsA1 <https://github.com/AllIsA1/lucx-plugins>.

var (
	rawManifestURL = func(owner, repo, ref string) string {
		return "https://raw.githubusercontent.com/" + owner + "/" + repo + "/" + ref + "/manifest.json"
	}
	archiveByRefURL = func(owner, repo, ref string) string {
		return "https://github.com/" + owner + "/" + repo + "/archive/" + ref + ".tar.gz"
	}
)

var linkSegment = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// parseRepoLink accepts https://github.com/<owner>/<repo>[/tree/<ref>].
// A bare link resolves to repository HEAD (the default branch); the ref may
// hold slashes (a feature branch name). Only github.com is accepted.
func parseRepoLink(link string) (string, string, string, error) {
	trimmed := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(link), ".git"))
	if trimmed == "" {
		return "", "", "", errors.New("plugin link is empty")
	}
	trimmed = strings.TrimPrefix(trimmed, "https://")
	trimmed = strings.TrimPrefix(trimmed, "http://")
	trimmed = strings.TrimPrefix(trimmed, "www.")
	ref := "HEAD"
	if i := strings.Index(trimmed, "/tree/"); i > 0 {
		trimmed, ref = trimmed[:i], trimmed[i+len("/tree/"):]
	} else if i := strings.Index(trimmed, "/blob/"); i > 0 {
		trimmed, ref = trimmed[:i], trimmed[i+len("/blob/"):]
	}
	trimmed = strings.TrimSuffix(trimmed, "/")
	if !strings.HasPrefix(trimmed, "github.com/") {
		return "", "", "", errors.New("plugin link must point at a public GitHub repository")
	}
	parts := strings.Split(strings.TrimPrefix(trimmed, "github.com/"), "/")
	if len(parts) != 2 || !linkSegment.MatchString(parts[0]) || !linkSegment.MatchString(parts[1]) {
		return "", "", "", errors.New("plugin link owner/repo is malformed")
	}
	if ref != "HEAD" {
		segs := strings.Split(ref, "/")
		if len(segs) == 0 {
			return "", "", "", errors.New("plugin link ref is malformed")
		}
		for _, seg := range segs {
			if seg == "" || seg == "." || seg == ".." || !linkSegment.MatchString(seg) {
				return "", "", "", errors.New("plugin link ref is malformed")
			}
		}
	}
	return parts[0], parts[1], ref, nil
}

func fetchURL(limit int64, timeout time.Duration, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errors.New("not found at GitHub (wrong repository or ref)")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub returned status %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("download exceeds maximum size (%d bytes)", limit)
	}
	return b, nil
}

func manifestAt(owner, repo, ref string) (Manifest, error) {
	var m Manifest
	b, err := fetchURL(1<<20, 15*time.Second, rawManifestURL(owner, repo, ref))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, errors.New("manifest.json at the link is not valid JSON")
	}
	if m.ID == "" {
		return m, errors.New("manifest.json at the link has no id")
	}
	return m, validateManifest(m)
}

// PreviewFromLink validates the manifest of the linked repository without
// installing anything (a raw.githubusercontent.com fetch only).
func PreviewFromLink(link string) (Manifest, error) {
	owner, repo, ref, err := parseRepoLink(link)
	if err != nil {
		return Manifest{}, err
	}
	return manifestAt(owner, repo, ref)
}

// InstallFromLink downloads the repository tarball and installs it through
// the ZIP-install contract (dir overwrite, data/ preserved, no activation).
func InstallFromLink(link string) (Manifest, error) {
	owner, repo, ref, err := parseRepoLink(link)
	if err != nil {
		return Manifest{}, err
	}
	previewed, err := manifestAt(owner, repo, ref)
	if err != nil {
		return Manifest{}, err
	}
	b, err := fetchURL(maxPackageSize, 120*time.Second, archiveByRefURL(owner, repo, ref))
	if err != nil {
		return Manifest{}, err
	}
	if err := os.MkdirAll(root(), 0o700); err != nil {
		return Manifest{}, err
	}
	stageDir, err := os.MkdirTemp(root(), ".stage-"+previewed.ID+"-*")
	if err != nil {
		return Manifest{}, err
	}
	defer os.RemoveAll(stageDir)

	if err := extractTarTo(stageDir, b, previewed); err != nil {
		return Manifest{}, err
	}
	stagedRaw, err := os.ReadFile(filepath.Join(stageDir, "manifest.json"))
	if err != nil {
		return Manifest{}, err
	}
	var staged Manifest
	if err := json.Unmarshal(stagedRaw, &staged); err != nil {
		return Manifest{}, err
	}
	if err := validateManifest(staged); err != nil {
		return Manifest{}, err
	}
	if !sameManifest(staged, previewed) {
		return Manifest{}, errors.New("repository manifest changed between preview and install; retry from a pinned ref")
	}
	if err := syncStagedPluginDir(stageDir, dir(previewed.ID)); err != nil {
		return Manifest{}, err
	}
	return Load(previewed.ID)
}

func syncStagedPluginDir(stageDir, destDir string) error {
	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return err
	}
	return filepath.Walk(stageDir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(stageDir, path)
		if err != nil || rel == "." {
			return err
		}
		if rel == "data" || strings.HasPrefix(rel, "data"+string(os.PathSeparator)) || rel == panelTokenFile {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(destDir, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		dst, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(dst, src)
		closeErr := dst.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
}

// sameManifest guards the preview→install window: the repository content must
// still be what the operator reviewed.
func sameManifest(a, b Manifest) bool {
	return a.ID == b.ID && a.Version == b.Version && a.APIVersion == b.APIVersion &&
		a.Type == b.Type && a.Entrypoint == b.Entrypoint && a.Resources.Equal(b.Resources) &&
		a.Health.Equal(b.Health) && equalPermissions(a, b)
}

func equalManifestStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalPermissions(a, b Manifest) bool {
	if len(a.Permissions) != len(b.Permissions) {
		return false
	}
	for k, va := range a.Permissions {
		vb, ok := b.Permissions[k]
		if !ok || !equalManifestStrings(va, vb) {
			return false
		}
	}
	return true
}

// extractTar lays a .tar.gz repository over the plugin directory with the
// InstallPackage guarantees: no unsafe paths, 0700 everywhere, directories and
// regular files only, data/ never touched, and the executable entrypoint
// present afterwards.
func extractTar(body []byte, m Manifest) error {
	return extractTarTo(dir(m.ID), body, m)
}

func extractTarTo(destDir string, body []byte, m Manifest) error {
	gz, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return errors.New("repository archive is not tar.gz")
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var top string
	wroteManifest := false
	remaining := maxExtractedSize
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name, rest, cut := strings.Cut(h.Name, "/")
		if !cut && h.Typeflag != tar.TypeDir {
			return errors.New("unexpected repository archive layout")
		}
		if top == "" {
			top = name
		}
		if name != top {
			return errors.New("unexpected repository archive layout")
		}
		if !cut || rest == "" {
			continue
		}
		if rest == "data" || strings.HasPrefix(rest, "data/") {
			continue
		}
		target := filepath.Join(destDir, filepath.FromSlash(rest))
		// Same InstallPackage guarantee as the zip path in plugin.go: a "../"
		// or absolute entry name must not leave the plugin directory.
		if rel, relErr := filepath.Rel(destDir, target); relErr != nil || rel == ".." ||
			strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
			return errors.New("repository archive contains an unsafe path")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			f, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
			if err == nil {
				err = copyBounded(f, tr, &remaining)
				if cerr := f.Close(); err == nil {
					err = cerr
				}
			}
			if err != nil {
				return err
			}
			if rest == "manifest.json" {
				wroteManifest = true
			}
		default:
			return errors.New("repository archive holds a non-file entry")
		}
	}
	if !wroteManifest {
		return errors.New("repository archive misses manifest.json")
	}
	info, err := os.Stat(filepath.Join(destDir, m.Entrypoint))
	if err != nil {
		return errors.New("plugin entrypoint is missing after install")
	}
	if info.IsDir() {
		return errors.New("plugin entrypoint is a directory")
	}
	// NTFS carries no exec bit; the 0700 guarantee is Unix-only.
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		return errors.New("plugin entrypoint is not executable")
	}
	return nil
}
