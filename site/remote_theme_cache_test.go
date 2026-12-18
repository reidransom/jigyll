package site

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/reidransom/jigyll/internal/themearchive"
	"github.com/stretchr/testify/require"
)

func TestRemoteThemeCacheKey(t *testing.T) {
	lower := remoteThemeSpec{Owner: "owner", Repo: "repo", Ref: "0123456789012345678901234567890123456789"}
	upper := remoteThemeSpec{Owner: "OWNER", Repo: "REPO", Ref: "0123456789012345678901234567890123456789"}
	require.Equal(t, remoteThemeCacheKey(lower), remoteThemeCacheKey(upper))
	require.Len(t, remoteThemeCacheKey(lower), 64)
}

func TestRemoteThemeResolverCache(t *testing.T) {
	archive := remoteThemeArchiveBytes(t)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write(archive)
	}))
	defer server.Close()

	resolver := testRemoteThemeResolver(t, server.URL)
	spec := remoteThemeSpec{Owner: "owner", Repo: "repo", Ref: "0123456789012345678901234567890123456789"}
	first, err := resolver.resolve(context.Background(), spec)
	require.NoError(t, err)
	second, err := resolver.resolve(context.Background(), spec)
	require.NoError(t, err)
	require.Equal(t, first, second)
	require.EqualValues(t, 1, requests.Load())
	require.True(t, validRemoteThemeCache(first.dir))
}

func TestRemoteThemeResolverCacheConcurrent(t *testing.T) {
	archive := remoteThemeArchiveBytes(t)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write(archive)
	}))
	defer server.Close()

	resolver := testRemoteThemeResolver(t, server.URL)
	spec := remoteThemeSpec{Owner: "owner", Repo: "repo", Ref: "0123456789012345678901234567890123456789"}
	paths := make([]resolvedTheme, 2)
	errs := make([]error, 2)
	var group sync.WaitGroup
	for i := range paths {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			paths[index], errs[index] = resolver.resolve(context.Background(), spec)
		}(i)
	}
	group.Wait()

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	require.Equal(t, paths[0], paths[1])
	require.EqualValues(t, 1, requests.Load())
}

func TestRemoteThemeResolverCacheFailuresLeaveNoEntry(t *testing.T) {
	spec := remoteThemeSpec{Owner: "owner", Repo: "repo", Ref: "0123456789012345678901234567890123456789"}
	valid := remoteThemeArchiveBytes(t)
	badTrailer := bytes.Clone(valid)
	badTrailer[len(badTrailer)-8] ^= 0xff
	for _, tc := range []struct {
		name    string
		status  int
		archive []byte
		limit   string
	}{
		{name: "failed download", status: http.StatusBadGateway},
		{name: "invalid archive", status: http.StatusOK, archive: []byte("not a gzip archive")},
		{name: "bad gzip trailer", status: http.StatusOK, archive: badTrailer},
		{name: "truncated archive", status: http.StatusOK, archive: valid[:len(valid)-1]},
		{name: "compressed limit", status: http.StatusOK, archive: valid, limit: "compressed"},
		{name: "extracted limit", status: http.StatusOK, archive: valid, limit: "extracted"},
		{name: "file limit", status: http.StatusOK, archive: valid, limit: "file"},
		{name: "entry limit", status: http.StatusOK, archive: valid, limit: "entries"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write(tc.archive)
			}))
			defer server.Close()
			resolver := testRemoteThemeResolver(t, server.URL)
			switch tc.limit {
			case "compressed":
				resolver.limits.CompressedBytes = int64(len(valid) - 1)
			case "extracted":
				resolver.limits.ExtractedBytes = 5
			case "file":
				resolver.limits.FileBytes = 5
			case "entries":
				resolver.limits.Entries = 1
			}

			_, err := resolver.resolve(context.Background(), spec)
			require.Error(t, err)
			_, statErr := os.Stat(filepath.Join(resolver.cacheRoot, remoteThemeCacheKey(spec)))
			require.True(t, os.IsNotExist(statErr))
			entries, err := os.ReadDir(resolver.cacheRoot)
			require.NoError(t, err)
			require.Len(t, entries, 1)
			require.Equal(t, remoteThemeCacheKey(spec)+".lock", entries[0].Name())
		})
	}
}

func TestRemoteThemeResolverReplacesCorruptCache(t *testing.T) {
	archive := remoteThemeArchiveBytes(t)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write(archive)
	}))
	defer server.Close()

	resolver := testRemoteThemeResolver(t, server.URL)
	spec := remoteThemeSpec{Owner: "owner", Repo: "repo", Ref: "0123456789012345678901234567890123456789"}
	cachePath := filepath.Join(resolver.cacheRoot, remoteThemeCacheKey(spec))
	require.NoError(t, os.MkdirAll(cachePath, 0o755))

	resolved, err := resolver.resolve(context.Background(), spec)
	require.NoError(t, err)
	require.Equal(t, cachePath, resolved.dir)
	require.EqualValues(t, 1, requests.Load())
	require.True(t, validRemoteThemeCache(cachePath))
}

func testRemoteThemeResolver(t *testing.T, archiveURL string) *remoteThemeResolver {
	t.Helper()
	resolver := newRemoteThemeResolver()
	resolver.cacheRoot = filepath.Join(t.TempDir(), "cache")
	resolver.archiveURL = func(remoteThemeSpec) string { return archiveURL }
	resolver.limits = themearchive.Limits{CompressedBytes: 1 << 20, ExtractedBytes: 1 << 20, FileBytes: 1 << 20, Entries: 100}
	return resolver
}

func remoteThemeArchiveBytes(t *testing.T) []byte {
	t.Helper()
	return remoteThemeArchiveWithFiles(t, map[string]string{"_layouts/default.html": "layout"})
}

func remoteThemeArchiveWithFiles(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var archive bytes.Buffer
	compressed := gzip.NewWriter(&archive)
	writer := tar.NewWriter(compressed)
	require.NoError(t, writer.WriteHeader(&tar.Header{Name: "theme/", Typeflag: tar.TypeDir}))
	for name, body := range files {
		require.NoError(t, writer.WriteHeader(&tar.Header{Name: "theme/" + name, Typeflag: tar.TypeReg, Size: int64(len(body))}))
		_, err := writer.Write([]byte(body))
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	require.NoError(t, compressed.Close())
	return archive.Bytes()
}

func TestHostedManifest(t *testing.T) {
	dir := t.TempDir()
	const release = "https://cdn.example/Spring/"
	read := func(body string) (map[string]string, error) {
		if body != "" {
			writeThemeTestFile(t, dir, "theme.json", body)
		}
		return readHostedAssets(dir, release, 1<<20)
	}
	for _, body := range []string{
		"", "{", "[]", "null", "{}", `{"Assets":[]}`, `{"assets":null}`, `{"assets":"assets/a"}`,
		`{"assets":[null]}`, `{"assets":[123]}`, `{"assets":[]}{}`,
	} {
		_, err := read(body)
		require.Error(t, err, body)
	}
	for _, name := range []string{
		"", "fonts/inter.woff2", "assets-old/x", "/assets/x", "//other.example/x",
		"https://other.example/x", "assets/", "assets//a", "assets/a/", "assets/./a", "assets/../x",
		"assets/%2e%2e/x", "assets/a%2fb", "assets/a%5Cb", "assets/..\\x", "assets/%252e%252e/x",
		"assets/%00", "assets/%zz", "assets/x?v=1", "assets/x#frag",
	} {
		_, err := read(fmt.Sprintf(`{"assets":[%q]}`, name))
		require.Error(t, err, name)
	}
	assets, err := read(`{"assets":[],"Assets":"ignored"}`)
	require.NoError(t, err)
	require.Empty(t, assets)
	assets, err = read(`{"author":"theme","assets":["assets/fonts/inter.woff2","assets/my file.js"]}`)
	require.NoError(t, err)
	require.Equal(t, map[string]string{
		"/assets/fonts/inter.woff2": release + "assets/fonts/inter.woff2",
		"/assets/my file.js":        release + "assets/my%20file.js",
	}, assets)
}

func TestHostedThemeCache(t *testing.T) {
	files := map[string]string{"_layouts/default.html": "A", "theme.json": `{"assets":["assets/docside.css"]}`}
	good := remoteThemeArchiveWithFiles(t, files)
	files["assets/docside.css"] = "local"
	conflict := remoteThemeArchiveWithFiles(t, files)
	var mu sync.Mutex
	var requests []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/Spring/theme.tar.gz":
			_, _ = w.Write(good)
		case "/spring/theme.tar.gz":
			_, _ = w.Write(conflict)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	resolver := hostedResolver(t, server)
	spec := hostedSpec(t, server.URL+"/Spring")
	var first, second resolvedTheme
	var err1, err2 error
	var group sync.WaitGroup
	group.Go(func() { first, err1 = resolver.resolve(t.Context(), spec) })
	group.Go(func() { second, err2 = resolver.resolve(t.Context(), spec) })
	group.Wait()
	require.NoError(t, err1)
	require.NoError(t, err2)
	require.Equal(t, first, second)
	require.Equal(t, server.URL+"/Spring/assets/docside.css", first.assets["/assets/docside.css"])
	writeThemeTestFile(t, first.dir, "theme.json", "{}")
	restored, err := resolver.resolve(t.Context(), spec)
	require.NoError(t, err)
	require.Equal(t, first, restored)

	bad := hostedSpec(t, server.URL+"/spring/")
	_, err = resolver.resolve(t.Context(), bad)
	require.ErrorContains(t, err, "assets/docside.css")
	require.NoDirExists(t, filepath.Join(resolver.cacheRoot, remoteThemeCacheKey(bad)))
	remnants, err := filepath.Glob(filepath.Join(resolver.cacheRoot, ".remote-theme-*"))
	require.NoError(t, err)
	require.Empty(t, remnants)
	server.Close()
	require.Equal(t, []string{"GET /Spring/theme.tar.gz", "GET /Spring/theme.tar.gz", "GET /spring/theme.tar.gz"}, requests)

	offline := newRemoteThemeResolver()
	offline.cacheRoot = resolver.cacheRoot
	cached, err := offline.resolve(t.Context(), hostedSpec(t, spec.ReleaseURL))
	require.NoError(t, err)
	require.Equal(t, first, cached)
	layout, err := os.ReadFile(filepath.Join(cached.dir, "_layouts/default.html"))
	require.NoError(t, err)
	require.Equal(t, "A", string(layout))
}
