package commands

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestThemePackCommandRunsWithoutSiteConfig(t *testing.T) {
	work := t.TempDir()
	src := filepath.Join(work, "theme-src")
	require.NoError(t, os.MkdirAll(filepath.Join(src, "_layouts"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(src, "assets", "fonts"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(src, "_layouts", "default.html"), []byte("<!doctype html>{{ content }}"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(src, "assets", "style.css"), []byte("body{}"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(src, "assets", "icons.svg"), []byte("<svg/>"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(src, "assets", "fonts", "font.woff2"), []byte("font"), 0o644))

	// Run from a directory with no _config.yml to confirm site loading is bypassed.
	emptyCwd := filepath.Join(work, "empty")
	require.NoError(t, os.MkdirAll(emptyCwd, 0o755))
	origCwd, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(emptyCwd))
	t.Cleanup(func() { _ = os.Chdir(origCwd) })

	dest := filepath.Join(work, "release")
	sums := filepath.Join(work, "release.sha256")
	err = ParseAndRun([]string{
		"-q", "theme", "pack", src, dest,
		"--local-asset", "assets/icons.svg",
		"--checksums", sums,
	})
	require.NoError(t, err)

	require.FileExists(t, filepath.Join(dest, "theme.tar.gz"))
	require.FileExists(t, filepath.Join(dest, "assets", "style.css"))
	require.FileExists(t, filepath.Join(dest, "assets", "fonts", "font.woff2"))
	require.NoFileExists(t, filepath.Join(dest, "assets", "icons.svg"))
	require.NoFileExists(t, filepath.Join(emptyCwd, "_site"))
	require.FileExists(t, sums)
}

func TestThemePackCommandRejectsIncompleteInput(t *testing.T) {
	work := t.TempDir()
	src := filepath.Join(work, "theme-src")
	require.NoError(t, os.MkdirAll(filepath.Join(src, "assets"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(src, "assets", "style.css"), []byte("body{}"), 0o644))

	dest := filepath.Join(work, "release")
	err := ParseAndRun([]string{"-q", "theme", "pack", src, dest})
	require.ErrorContains(t, err, "_layouts/default.html")
	require.NoDirExists(t, dest)
}
