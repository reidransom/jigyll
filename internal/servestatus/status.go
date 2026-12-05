// Package servestatus implements the CLI preview status protocol.
package servestatus

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"syscall"
)

const (
	path         = "/_jigyll/status"
	siteHeader   = "X-Jigyll-Site"
	statusHeader = "X-Jigyll-Status"
)

// Wrap adds the status endpoint without rendering a site page.
func Wrap(next http.Handler, source string) (http.Handler, error) {
	key, err := sourceKey(source)
	if err != nil {
		return nil, err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet || r.Header.Get(siteHeader) != key {
			http.NotFound(w, r)
			return
		}
		w.Header().Set(statusHeader, "1")
		w.WriteHeader(http.StatusNoContent)
	}), nil
}

// Probe reports whether the selected source is serving. A refused connection
// is stopped (false, nil); an unverified listener or failed probe is an error.
func Probe(ctx context.Context, origin, source string) (bool, error) {
	key, err := sourceKey(source)
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+path, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set(siteHeader, key)
	client := http.Client{
		// Connect directly to the configured listener, not an environment proxy.
		Transport: &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if errors.Is(err, syscall.ECONNREFUSED) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("status unknown at %s: %w", origin, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent || resp.Header.Get(statusHeader) != "1" {
		return false, fmt.Errorf("address in use at %s; cannot verify this site's Jigyll", origin)
	}
	return true, nil
}

func sourceKey(source string) (string, error) {
	absolute, err := filepath.Abs(source)
	if err != nil {
		return "", fmt.Errorf("resolve site source: %w", err)
	}
	canonical, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", fmt.Errorf("resolve site source: %w", err)
	}
	key := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(key[:]), nil
}
