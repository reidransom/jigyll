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
	var manifest struct {
		Assets []string `json:"assets"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}
	if manifest.Assets == nil {
		return nil, fmt.Errorf("expected an assets array")
	}
	assets := make(map[string]string, len(manifest.Assets))
	for _, name := range manifest.Assets {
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
		assets["/"+path] = release + (&url.URL{Path: path, RawPath: name}).EscapedPath()
	}
	return assets, nil
}
