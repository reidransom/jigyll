package site

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

func readHostedAssets(dir, release string, maxBytes int64) (map[string]string, error) {
	filename := filepath.Join(dir, "theme.json")
	info, err := os.Lstat(filename)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxBytes {
		return nil, fmt.Errorf("expected a regular file of at most %d bytes", maxBytes)
	}
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	names, err := manifestAssetPaths(data)
	if err != nil {
		return nil, err
	}
	assets := make(map[string]string, len(names))
	for _, name := range names {
		if !strings.HasPrefix(name, "assets/") || !fs.ValidPath(name) ||
			strings.ContainsAny(name, "?#") || !safeThemePath(name) {
			return nil, fmt.Errorf("unsafe asset path %q", name)
		}
		path, _ := url.PathUnescape(name) // escapes checked by safeThemePath
		if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(path))); err == nil {
			return nil, fmt.Errorf("%q is both hosted and shipped in the archive", name)
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		assets["/"+name] = release + (&url.URL{Path: path, RawPath: name}).EscapedPath()
	}
	return assets, nil
}

// Look up the exact field name. Decoding into a struct would also match
// unknown fields like "Assets" and allow them to replace the published list.
func manifestAssetPaths(data []byte) ([]string, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	var paths []string
	if err := json.Unmarshal(fields["assets"], &paths); err != nil || paths == nil {
		return nil, fmt.Errorf("expected an assets array of strings")
	}
	return paths, nil
}

// applyAssetOverrides runs after post-read generators and before rendering.
// Locale sites publish to one destination, including static files read only
// by the first locale. Each renderer already holds its site's own map.
func applyAssetOverrides(sites ...*Site) {
	if len(sites) == 0 || sites[0].startupTheme != nil || len(sites[0].hostedAssets) == 0 {
		return
	}
	local := make(map[string]bool)
	for _, s := range sites {
		for _, d := range s.Routes {
			path := filepath.ToSlash(destinationRelativePath(d))
			if strings.HasPrefix(path, "/assets/") {
				local[path] = true
			}
		}
	}
	for _, s := range sites {
		for name := range s.hostedAssets {
			path, _ := url.PathUnescape(name)
			if local[path] {
				delete(s.hostedAssets, name)
			}
		}
	}
}
