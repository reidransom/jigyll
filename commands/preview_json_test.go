package commands

import (
	"bytes"
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWritePreviewJSON(t *testing.T) {
	var out bytes.Buffer
	err := writePreviewJSON(&out, upJSON{URL: "http://localhost/", Running: true, Log: "a<&>b"})
	require.NoError(t, err)
	require.Equal(t, "{\"url\":\"http://localhost/\",\"running\":true,\"started\":false,\"log\":\"a<&>b\"}\n", out.String())
}

func TestPreviewJSONFlags(t *testing.T) {
	// Exercise repeated invocations on one parser without sharing Kingpin's
	// package-level flag destinations with other tests.
	const child = "_JIGYLL_TEST_PREVIEW_JSON_FLAGS"
	if os.Getenv(child) != "1" {
		exe, err := os.Executable()
		require.NoError(t, err)
		cmd := exec.Command(exe, "-test.run=^TestPreviewJSONFlags$")
		cmd.Dir = t.TempDir()
		cmd.Env = append(os.Environ(), child+"=1")
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s", output)
		return
	}

	var out bytes.Buffer
	commandStdout = &out
	for _, cmd := range []string{"up", "status", "down"} {
		err := ParseAndRun([]string{cmd, "--profile", "--json"})
		require.EqualError(t, err, "--profile cannot be combined with --json")
	}
	require.Empty(t, out.String())

	args := []string{"down", "-H", "127.0.0.1", "-P", "4000"}
	require.NoError(t, ParseAndRun(args))
	require.Equal(t, "No managed preview at http://127.0.0.1:4000/\n", out.String())
	require.NoFileExists(t, "jigyll.prof")

	for _, cmd := range []string{"build", "serve", "logs"} {
		_, err := app.Parse([]string{cmd, "--json"})
		require.ErrorContains(t, err, "--json")
	}
}
