package site

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/reidransom/jigyll/internal/themearchive"
)

type resolvedTheme struct {
	dir string
	// Hosted URLs keyed by site path, before site overrides or baseurl.
	assets map[string]string
}

func (r *remoteThemeResolver) resolve(ctx context.Context, spec remoteThemeSpec) (resolvedTheme, error) {
	cacheRoot, err := r.themeCacheRoot()
	if err != nil {
		return resolvedTheme{}, err
	}
	if err := os.MkdirAll(cacheRoot, 0o755); err != nil {
		return resolvedTheme{}, fmt.Errorf("create remote theme cache: %w", err)
	}

	key := remoteThemeCacheKey(spec)
	cachePath := filepath.Join(cacheRoot, key)
	var theme resolvedTheme
	err = withRemoteThemeLock(cachePath+".lock", func() error {
		cached, err := r.loadTheme(cachePath, spec)
		if err == nil {
			theme = cached
			return nil
		}
		if err := os.RemoveAll(cachePath); err != nil {
			return err
		}
		theme, err = r.materializeRemoteTheme(ctx, spec, cacheRoot, cachePath)
		return err
	})
	if err != nil {
		return resolvedTheme{}, fmt.Errorf("materialize remote theme cache: %w", err)
	}
	return theme, nil
}

func (r *remoteThemeResolver) loadTheme(dir string, spec remoteThemeSpec) (resolvedTheme, error) {
	if !validRemoteThemeCache(dir) {
		return resolvedTheme{}, fmt.Errorf("remote theme requires a regular _layouts/default.html")
	}
	theme := resolvedTheme{dir: dir}
	if spec.ReleaseURL != "" {
		assets, err := readHostedAssets(dir, spec.ReleaseURL, r.limits.FileBytes)
		if err != nil {
			return resolvedTheme{}, fmt.Errorf("invalid theme.json: %w", err)
		}
		theme.assets = assets
	}
	return theme, nil
}

func (r *remoteThemeResolver) themeCacheRoot() (string, error) {
	if r.cacheRoot != "" {
		return r.cacheRoot, nil
	}
	root, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("locate remote theme cache: %w", err)
	}
	return filepath.Join(root, "jigyll", "themes"), nil
}

func remoteThemeCacheKey(spec remoteThemeSpec) string {
	normalized := spec.ReleaseURL
	if normalized == "" {
		normalized = strings.ToLower(spec.Owner) + "/" + strings.ToLower(spec.Repo) + "@" + strings.ToLower(spec.Ref)
	}
	digest := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(digest[:])
}

func validRemoteThemeCache(cachePath string) bool {
	info, err := os.Lstat(cachePath)
	if err != nil || !info.IsDir() {
		return false
	}
	layoutDir, err := os.Lstat(filepath.Join(cachePath, "_layouts"))
	if err != nil || !layoutDir.IsDir() {
		return false
	}
	layout, err := os.Lstat(filepath.Join(cachePath, "_layouts", "default.html"))
	return err == nil && layout.Mode().IsRegular()
}

func (r *remoteThemeResolver) materializeRemoteTheme(ctx context.Context, spec remoteThemeSpec, cacheRoot, cachePath string) (resolvedTheme, error) {
	work, err := os.MkdirTemp(cacheRoot, ".remote-theme-*")
	if err != nil {
		return resolvedTheme{}, fmt.Errorf("create temporary theme workspace: %w", err)
	}
	defer os.RemoveAll(work)
	archivePath := filepath.Join(work, "archive.tar.gz")
	if _, err := themearchive.Download(ctx, r.downloadClient(spec), r.archiveURL(spec), archivePath, r.limits); err != nil {
		return resolvedTheme{}, fmt.Errorf("download remote theme: %w", err)
	}
	temporaryTheme := filepath.Join(work, "theme")
	if err := themearchive.Extract(archivePath, temporaryTheme, r.limits); err != nil {
		return resolvedTheme{}, fmt.Errorf("extract remote theme: %w", err)
	}
	theme, err := r.loadTheme(temporaryTheme, spec)
	if err != nil {
		return resolvedTheme{}, err
	}
	if err := os.Rename(temporaryTheme, cachePath); err != nil {
		return resolvedTheme{}, fmt.Errorf("publish remote theme cache: %w", err)
	}
	theme.dir = cachePath
	return theme, nil
}
