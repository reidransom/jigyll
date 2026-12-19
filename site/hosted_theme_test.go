package site

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/reidransom/jigyll/internal/themearchive"
	"github.com/stretchr/testify/require"
)

func hostedSpec(t *testing.T, raw string) remoteThemeSpec {
	t.Helper()
	spec, err := parseRemoteTheme(raw)
	require.NoError(t, err)
	require.NotEmpty(t, spec.ReleaseURL)
	return spec
}

func hostedResolver(t *testing.T, server *httptest.Server) *remoteThemeResolver {
	t.Helper()
	r := newRemoteThemeResolver()
	r.client.Transport = server.Client().Transport
	r.cacheRoot = t.TempDir()
	return r
}

func TestHostedThemeDirectory(t *testing.T) {
	const base = "https://cdn.example:8443/releases/Spring"
	spec := hostedSpec(t, base)
	require.Equal(t, spec, hostedSpec(t, base+"/"))
	require.Equal(t, base+"/theme.tar.gz", remoteThemeArchiveURL(spec))
	require.Equal(t, "https://cdn.example/theme.tar.gz", remoteThemeArchiveURL(hostedSpec(t, "https://cdn.example")))
	for _, other := range []string{
		"https://cdn.example:8443/releases/spring", "https://other.example:8443/releases/Spring",
		"https://cdn.example/releases/Spring", "https://cdn.example:8443/Spring",
	} {
		require.NotEqual(t, remoteThemeCacheKey(spec), remoteThemeCacheKey(hostedSpec(t, other)))
	}
	for _, raw := range []string{
		"http://cdn.example/a", "//cdn.example/a", "https:///no-host", "https://:443/a", "https://cdn.example:99999/",
		"https://secret@cdn.example/", "https://name:secret@cdn.example:bad/",
		base + "?secret", base + "#", base + "?", base + "#secret", base + "/..", base + "/%2E%2e/",
		base + "/a%2fb", base + "/%5c", base + "/a\\b", base + "/%00", base + "/%zz",
	} {
		_, err := parseRemoteTheme(raw)
		require.Error(t, err, raw)
		require.NotContains(t, err.Error(), "secret")
	}
}

func TestHostedThemeRedirects(t *testing.T) {
	request := func(raw string) *http.Request {
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		require.NoError(t, err)
		return req
	}
	via := []*http.Request{request("https://cdn.example/start"), request("https://cdn.example/next")}
	require.NoError(t, checkReleaseRedirect(request("https://CDN.example:443/end"), via))
	for _, raw := range []string{"https://cdn.example:444/end", "https://cdn.example.other/end", "https://user@cdn.example/end", "http://cdn.example/end"} {
		require.Error(t, checkReleaseRedirect(request(raw), via))
	}

	var hits atomic.Int32
	other := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer other.Close()
	archive := remoteThemeArchiveWithFiles(t, map[string]string{
		"theme.json":            `{"assets":["assets/style.css"]}`,
		"_layouts/default.html": "layout",
	})
	log := make(chan string, 32)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log <- r.Method + " " + r.URL.Path
		switch r.URL.Path {
		case "/A/theme.tar.gz":
			http.Redirect(w, r, "/archive", http.StatusFound)
		case "/archive":
			_, _ = w.Write(archive)
		case "/B/theme.tar.gz":
			http.Redirect(w, r, "/next", http.StatusFound)
		case "/next":
			http.Redirect(w, r, other.URL, http.StatusFound)
		case "/loop/theme.tar.gz":
			http.Redirect(w, r, r.URL.Path, http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	resolver := hostedResolver(t, server)
	fetch := func(dir string) ([]byte, error) {
		spec := hostedSpec(t, server.URL+dir)
		path := filepath.Join(t.TempDir(), "archive")
		_, err := themearchive.Download(context.Background(), resolver.downloadClient(spec), remoteThemeArchiveURL(spec), path, resolver.limits)
		if err != nil {
			return nil, err
		}
		require.Equal(t, server.URL+dir+"/", spec.ReleaseURL)
		return os.ReadFile(path)
	}
	data, err := fetch("/A")
	require.NoError(t, err)
	require.Equal(t, archive, data)
	require.Equal(t, "GET /A/theme.tar.gz", <-log)
	require.Equal(t, "GET /archive", <-log)
	theme, err := resolver.resolve(t.Context(), hostedSpec(t, server.URL+"/A"))
	require.NoError(t, err)
	require.Equal(t, server.URL+"/A/assets/style.css", theme.assets["/assets/style.css"])
	_, err = fetch("/B")
	require.ErrorContains(t, err, "must remain")
	require.Zero(t, hits.Load())
	_, err = fetch("/loop")
	require.ErrorContains(t, err, "too many")
}

func TestHostedThemePackRoundTrip(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	files := map[string]string{
		"_layouts/default.html":      "<!doctype html>{{ content }}",
		"_includes/head.html":        "<link rel=\"stylesheet\" href=\"{{ '/assets/style.css' | relative_url }}\">",
		"assets/style.css":           "body { color: navy; }",
		"assets/themes/index.json":   `[{"name":"pfly"}]`,
		"assets/other/index.json":    `{"nested":true}`,
		"assets/file-tree-icons.svg": "<svg/>",
	}
	for rel, content := range files {
		p := filepath.Join(src, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
	}

	outRoot := t.TempDir()
	first := filepath.Join(outRoot, "v1")
	second := filepath.Join(outRoot, "v2")
	res1, err := themearchive.Pack(themearchive.PackOptions{
		Source:      src,
		Destination: first,
		LocalAssets: []string{"assets/file-tree-icons.svg"},
	})
	require.NoError(t, err)
	res2, err := themearchive.Pack(themearchive.PackOptions{
		Source:      src,
		Destination: second,
		LocalAssets: []string{"assets/file-tree-icons.svg"},
	})
	require.NoError(t, err)
	require.Equal(t, res1.Checksums, res2.Checksums)

	extracted := filepath.Join(t.TempDir(), "extracted")
	require.NoError(t, themearchive.Extract(filepath.Join(first, "theme.tar.gz"), extracted, themearchive.DefaultLimits()))
	assets, err := readHostedAssets(extracted, "https://cdn.example/pfly-theme/v1/", themearchive.DefaultLimits().FileBytes)
	require.NoError(t, err)
	require.Equal(t, map[string]string{
		"/assets/other/index.json":  "https://cdn.example/pfly-theme/v1/assets/other/index.json",
		"/assets/style.css":         "https://cdn.example/pfly-theme/v1/assets/style.css",
		"/assets/themes/index.json": "https://cdn.example/pfly-theme/v1/assets/themes/index.json",
	}, assets)
	for _, rel := range []string{"assets/other/index.json", "assets/style.css", "assets/themes/index.json"} {
		got, err := os.ReadFile(filepath.Join(first, filepath.FromSlash(rel)))
		require.NoError(t, err)
		require.Equal(t, files[rel], string(got))
	}
	gotLocal, err := os.ReadFile(filepath.Join(extracted, "assets", "file-tree-icons.svg"))
	require.NoError(t, err)
	require.Equal(t, files["assets/file-tree-icons.svg"], string(gotLocal))
}
