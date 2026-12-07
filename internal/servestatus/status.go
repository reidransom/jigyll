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
)

const (
	path         = "/_jigyll/status"
	siteHeader   = "X-Jigyll-Site"
	launchHeader = "X-Jigyll-Launch"
	statusHeader = "X-Jigyll-Status"
)

// Wrap adds the status endpoint without rendering a site page.
func Wrap(next http.Handler, source, launchID string) (http.Handler, error) {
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
		if launchID != "" {
			w.Header().Set(launchHeader, launchID)
		}
		w.Header().Set(statusHeader, "1")
		w.WriteHeader(http.StatusNoContent)
	}), nil
}

// Target caches the site identity and endpoint for repeated readiness probes.
type Target struct {
	Origin string
	url    string
	key    string
}

// NewTarget prepares a probe for a site's HTTP origin.
func NewTarget(origin, source string) (*Target, error) {
	key, err := sourceKey(source)
	if err != nil {
		return nil, err
	}
	return &Target{Origin: origin, url: origin + path, key: key}, nil
}

// ControlKey identifies the source and address without embedding either in a filename.
func (t *Target) ControlKey() string {
	key := sha256.Sum256([]byte(t.key + "\x00" + t.Origin))
	return hex.EncodeToString(key[:12])
}

var client = http.Client{
	// Connect directly to the configured listener, not an environment proxy.
	Transport: &http.Transport{DisableKeepAlives: true},
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// Probe reports whether the selected source is serving. A refused connection
// is stopped (false, nil); an unverified listener or failed probe is an error.
// A nonempty launchID additionally requires the freshly started instance.
func (t *Target) Probe(ctx context.Context, launchID string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.url, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set(siteHeader, t.key)
	resp, err := client.Do(req)
	if errors.Is(err, connectionRefused) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("status unknown at %s: %w", t.Origin, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent || resp.Header.Get(statusHeader) != "1" ||
		(launchID != "" && resp.Header.Get(launchHeader) != launchID) {
		return false, fmt.Errorf("address in use at %s; cannot verify this site's Jigyll", t.Origin)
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
