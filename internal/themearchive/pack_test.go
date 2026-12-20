package themearchive

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func writeTree(t *testing.T, root string, files map[string]string, mode os.FileMode, modTime time.Time) {
	t.Helper()
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, rel := range keys {
		p := filepath.Join(root, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(files[rel]), mode))
		if !modTime.IsZero() {
			require.NoError(t, os.Chtimes(p, modTime, modTime))
		}
	}
}

func readArchiveEntries(t *testing.T, archivePath string) map[string][]byte {
	t.Helper()
	f, err := os.Open(archivePath)
	require.NoError(t, err)
	defer f.Close()
	gz, err := gzip.NewReader(f)
	require.NoError(t, err)
	defer gz.Close()
	tr := tar.NewReader(gz)
	out := make(map[string][]byte)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		data, err := io.ReadAll(tr)
		require.NoError(t, err)
		out[hdr.Name] = data
	}
	return out
}

func TestPackDeterministicAndPartitioned(t *testing.T) {
	files := map[string]string{
		"_layouts/default.html":           "<!doctype html>{{ content }}",
		"_includes/head.html":             "<link rel=\"stylesheet\" href=\"/assets/style.css\">",
		"_sass/_vars.scss":                "$fg: #fff;",
		"assets/style.css":                "body { color: #fff; }",
		"assets/themes/index.json":        `[{"palette":"pfly.json"}]`,
		"assets/other/index.json":         `{"other":true}`,
		"assets/fonts/font.woff2":         "WOFF2DATA",
		"assets/file-tree-icons.svg":      "<svg/>",
		"assets/js/zzzz-search-data.json": "[]",
	}
	local := []string{"assets/file-tree-icons.svg", "assets/js/zzzz-search-data.json"}

	srcA := filepath.Join(t.TempDir(), "src-a")
	srcB := filepath.Join(t.TempDir(), "src-b")
	writeTree(t, srcA, files, 0o644, time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC))
	writeTree(t, srcB, files, 0o755, time.Date(2026, 6, 7, 8, 9, 10, 0, time.UTC))

	outRoot := t.TempDir()
	destA := filepath.Join(outRoot, "rel-a")
	destB := filepath.Join(outRoot, "rel-b")
	sumsA := filepath.Join(outRoot, "rel-a.sha256")
	sumsB := filepath.Join(outRoot, "rel-b.sha256")

	resA, err := Pack(PackOptions{Source: srcA, Destination: destA, LocalAssets: local, Checksums: sumsA})
	require.NoError(t, err)
	resB, err := Pack(PackOptions{Source: srcB, Destination: destB, LocalAssets: []string{local[1], local[0]}, Checksums: sumsB})
	require.NoError(t, err)

	require.Equal(t, resA.Checksums, resB.Checksums)
	require.Equal(t, resA.HostedAssets, resB.HostedAssets)

	bytesA, err := os.ReadFile(sumsA)
	require.NoError(t, err)
	bytesB, err := os.ReadFile(sumsB)
	require.NoError(t, err)
	require.Equal(t, string(bytesA), string(bytesB))

	// Verify archive partitioning and manifest exactness.
	entries := readArchiveEntries(t, filepath.Join(destA, "theme.tar.gz"))
	var manifest themeManifest
	require.NoError(t, json.Unmarshal(entries["theme/theme.json"], &manifest))
	expectedHosted := []string{
		"assets/fonts/font.woff2",
		"assets/other/index.json",
		"assets/style.css",
		"assets/themes/index.json",
	}
	require.Equal(t, expectedHosted, manifest.Assets)

	// No overlap between archive entries and hosted assets; both index.json survive.
	for _, hosted := range expectedHosted {
		_, inArchive := entries["theme/"+hosted]
		require.False(t, inArchive, "hosted asset %s should not be in archive", hosted)
		diskBytes, err := os.ReadFile(filepath.Join(destA, filepath.FromSlash(hosted)))
		require.NoError(t, err)
		require.Equal(t, files[hosted], string(diskBytes))
	}
	for _, loc := range local {
		_, inArchive := entries["theme/"+loc]
		require.True(t, inArchive, "local asset %s should be in archive", loc)
		_, err := os.Stat(filepath.Join(destA, filepath.FromSlash(loc)))
		require.True(t, os.IsNotExist(err), "local asset %s should not be written as hosted file", loc)
	}

	// Round-trip extract using the real extractor.
	extracted := filepath.Join(t.TempDir(), "extracted")
	require.NoError(t, Extract(filepath.Join(destA, "theme.tar.gz"), extracted, DefaultLimits()))
	gotLayout, err := os.ReadFile(filepath.Join(extracted, "_layouts", "default.html"))
	require.NoError(t, err)
	require.Equal(t, files["_layouts/default.html"], string(gotLayout))
}

func TestPackValidationErrors(t *testing.T) {
	baseFiles := map[string]string{
		"_layouts/default.html": "ok",
		"assets/app.css":        "body{}",
	}

	t.Run("missing default layout", func(t *testing.T) {
		src := t.TempDir()
		writeTree(t, src, map[string]string{"assets/app.css": "body{}"}, 0o644, time.Time{})
		dest := filepath.Join(t.TempDir(), "out")
		_, err := Pack(PackOptions{Source: src, Destination: dest})
		require.ErrorContains(t, err, "_layouts/default.html")
		_, statErr := os.Stat(dest)
		require.True(t, os.IsNotExist(statErr))
	})

	t.Run("hidden file rejected", func(t *testing.T) {
		src := t.TempDir()
		writeTree(t, src, baseFiles, 0o644, time.Time{})
		require.NoError(t, os.WriteFile(filepath.Join(src, ".DS_Store"), []byte("x"), 0o644))
		dest := filepath.Join(t.TempDir(), "out")
		_, err := Pack(PackOptions{Source: src, Destination: dest})
		require.ErrorContains(t, err, "hidden")
		_, statErr := os.Stat(dest)
		require.True(t, os.IsNotExist(statErr))
	})

	t.Run("symlink rejected", func(t *testing.T) {
		src := t.TempDir()
		writeTree(t, src, baseFiles, 0o644, time.Time{})
		require.NoError(t, os.Symlink(filepath.Join(src, "assets", "app.css"), filepath.Join(src, "assets", "link.css")))
		dest := filepath.Join(t.TempDir(), "out")
		_, err := Pack(PackOptions{Source: src, Destination: dest})
		require.ErrorContains(t, err, "symlink")
	})

	t.Run("missing local asset rejected", func(t *testing.T) {
		src := t.TempDir()
		writeTree(t, src, baseFiles, 0o644, time.Time{})
		dest := filepath.Join(t.TempDir(), "out")
		_, err := Pack(PackOptions{Source: src, Destination: dest, LocalAssets: []string{"assets/missing.svg"}})
		require.ErrorContains(t, err, "missing local asset")
	})

	t.Run("duplicate local asset rejected", func(t *testing.T) {
		src := t.TempDir()
		writeTree(t, src, baseFiles, 0o644, time.Time{})
		dest := filepath.Join(t.TempDir(), "out")
		_, err := Pack(PackOptions{Source: src, Destination: dest, LocalAssets: []string{"assets/app.css", "assets/app.css"}})
		require.ErrorContains(t, err, "duplicate")
	})

	t.Run("local asset outside assets rejected", func(t *testing.T) {
		src := t.TempDir()
		writeTree(t, src, baseFiles, 0o644, time.Time{})
		dest := filepath.Join(t.TempDir(), "out")
		_, err := Pack(PackOptions{Source: src, Destination: dest, LocalAssets: []string{"_layouts/default.html"}})
		require.ErrorContains(t, err, "assets/")
	})

	t.Run("checksums inside destination rejected", func(t *testing.T) {
		src := t.TempDir()
		writeTree(t, src, baseFiles, 0o644, time.Time{})
		dest := filepath.Join(t.TempDir(), "out")
		_, err := Pack(PackOptions{Source: src, Destination: dest, Checksums: filepath.Join(dest, "sums.sha256")})
		require.ErrorContains(t, err, "outside destination")
	})

	t.Run("existing destination rejected", func(t *testing.T) {
		src := t.TempDir()
		writeTree(t, src, baseFiles, 0o644, time.Time{})
		dest := t.TempDir()
		_, err := Pack(PackOptions{Source: src, Destination: dest})
		require.ErrorContains(t, err, "already exists")
	})

	t.Run("source theme.json rejected", func(t *testing.T) {
		src := t.TempDir()
		writeTree(t, src, baseFiles, 0o644, time.Time{})
		require.NoError(t, os.WriteFile(filepath.Join(src, "theme.json"), []byte(`{"assets":[]}`), 0o644))
		dest := filepath.Join(t.TempDir(), "out")
		_, err := Pack(PackOptions{Source: src, Destination: dest})
		require.ErrorContains(t, err, "reserved")
	})

	t.Run("limits enforced", func(t *testing.T) {
		src := t.TempDir()
		writeTree(t, src, map[string]string{
			"_layouts/default.html": strings.Repeat("a", 64),
			"assets/app.css":        "body{}",
		}, 0o644, time.Time{})
		dest := filepath.Join(t.TempDir(), "out")
		_, err := Pack(PackOptions{
			Source:      src,
			Destination: dest,
			Limits:      Limits{CompressedBytes: 1 << 20, ExtractedBytes: 1 << 20, FileBytes: 32, Entries: 10},
		})
		require.ErrorContains(t, err, "exceeds 32 bytes")
	})
}
