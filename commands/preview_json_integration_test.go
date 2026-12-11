package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPreviewJSONIntegration(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "jigyll")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	output, err := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "..").CombinedOutput()
	require.NoError(t, err, "%s", output)

	// Keep logs and control locks out of the user's directories. Unix socket
	// paths have a small length limit, so don't use a long t.TempDir() here.
	tmpBase := "/tmp"
	if runtime.GOOS == "windows" {
		tmpBase = os.TempDir()
	}
	state, err := os.MkdirTemp(tmpBase, "jg-")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(state)) })
	for _, key := range []string{"TMPDIR", "XDG_CACHE_HOME", "HOME", "LocalAppData"} {
		t.Setenv(key, state)
	}
	site := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(site, "index.html"), []byte("---\n---\n<h1>Preview</h1>\n"), 0o600))

	newCLI := func(t *testing.T) previewCLI {
		t.Helper()
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		require.NoError(t, err)
		p := previewCLI{binary, site, listener.Addr().(*net.TCPAddr)}
		require.NoError(t, listener.Close())
		// Register before any invocation that could start a detached child.
		t.Cleanup(func() { p.success(t, "down") })
		return p
	}

	t.Run("managed lifecycle", func(t *testing.T) {
		p := newCLI(t)
		url := p.url()
		notRunning := map[string]any{"url": url, "running": false}
		require.Equal(t, notRunning, p.jsonLine(t, "status"))

		fresh := p.jsonLine(t, "up")
		log, ok := fresh["log"].(string)
		require.True(t, ok, "missing or invalid log: %v", fresh)
		require.NotEmpty(t, log)
		require.FileExists(t, log)
		require.Equal(t, map[string]any{"url": url, "running": true, "started": true, "log": log}, fresh)
		require.True(t, previewPageOK(url), "GET %s did not return 200", url)
		require.Equal(t, map[string]any{"url": url, "running": true, "started": false, "log": log}, p.jsonLine(t, "up"))
		require.Equal(t, map[string]any{"url": url, "running": true, "log": log}, p.jsonLine(t, "status"))
		require.Equal(t, map[string]any{"url": url, "stopped": true}, p.jsonLine(t, "down"))
		require.Equal(t, map[string]any{"url": url, "stopped": false}, p.jsonLine(t, "down"))
		require.Equal(t, notRunning, p.jsonLine(t, "status"))
	})

	t.Run("profile conflicts and plaintext lifecycle", func(t *testing.T) {
		p := newCLI(t)
		url := p.url()
		const conflict = "--profile cannot be combined with --json"
		p.reject(t, conflict, "--profile", "up", "--json")
		require.Equal(t, map[string]any{"url": url, "running": false}, p.jsonLine(t, "status"))
		p.reject(t, conflict, "--profile", "status", "--json")
		require.Equal(t, "Not listening at "+url+"\n", p.success(t, "status"))

		fresh := p.success(t, "up")
		p.reject(t, conflict, "--profile", "down", "--json")
		status := p.jsonLine(t, "status")
		log, ok := status["log"].(string)
		require.True(t, ok, "missing or invalid log: %v", status)
		require.FileExists(t, log)
		require.Equal(t, map[string]any{"url": url, "running": true, "log": log}, status)
		require.Equal(t, "Serving at "+url+"\nLog: "+log+"\n", fresh)
		require.Equal(t, "Serving at "+url+"\n", p.success(t, "up"))
		require.Equal(t, "Serving at "+url+"\n", p.success(t, "status"))
		require.Equal(t, "Stopped preview at "+url+"\n", p.success(t, "down"))
		require.Equal(t, "No managed preview at "+url+"\n", p.success(t, "down"))
	})

	t.Run("foreground is not managed", func(t *testing.T) {
		p := newCLI(t)
		url := p.url()
		cmd := p.command(t.Context(), site, "serve")
		// t.Context() is canceled before cleanup. Interrupt on Unix; on
		// Windows, which cannot send os.Interrupt, use CommandContext's kill.
		if runtime.GOOS != "windows" {
			cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
		}
		cmd.WaitDelay = 8 * time.Second
		var logs bytes.Buffer
		cmd.Stdout, cmd.Stderr = &logs, &logs
		require.NoError(t, cmd.Start())
		t.Cleanup(func() {
			err := cmd.Wait()
			if t.Failed() {
				t.Logf("foreground serve: %v\n%s", err, logs.String())
			}
		})
		require.Eventually(t, func() bool { return previewPageOK(url) }, 10*time.Second, 50*time.Millisecond)
		require.Equal(t, map[string]any{"url": url, "running": true, "started": false}, p.jsonLine(t, "up"))
		require.Equal(t, map[string]any{"url": url, "stopped": false}, p.jsonLine(t, "down"))
		require.Equal(t, map[string]any{"url": url, "running": true}, p.jsonLine(t, "status"))
	})

	t.Run("occupied address", func(t *testing.T) {
		foreign := httptest.NewServer(http.NotFoundHandler())
		defer foreign.Close()
		p := previewCLI{binary, site, foreign.Listener.Addr().(*net.TCPAddr)}
		for _, cmd := range []string{"up", "status"} {
			p.reject(t, "address in use at "+foreign.URL, cmd, "--json")
		}
	})
}

type previewCLI struct {
	binary, site string
	addr         *net.TCPAddr
}

func (p previewCLI) url() string { return "http://" + p.addr.String() + "/" }

func (p previewCLI) command(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, p.binary, append(args, "-s", p.site, "-H", p.addr.IP.String(), "-P", strconv.Itoa(p.addr.Port))...)
	cmd.Dir = dir
	return cmd
}

func (p previewCLI) success(t *testing.T, args ...string) string {
	t.Helper()
	// Also used for cleanup, after t.Context() has been canceled.
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd := p.command(ctx, p.site, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	require.NoError(t, err, "%v: %s", args, stderr.String())
	return string(stdout)
}

func (p previewCLI) reject(t *testing.T, diagnostic string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	dir := t.TempDir()
	stdout, err := p.command(ctx, dir, args...).Output()
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit, "%v: stdout %q", args, stdout)
	require.Equal(t, 1, exit.ExitCode())
	require.Empty(t, stdout)
	require.Contains(t, string(exit.Stderr), diagnostic)
	require.NoFileExists(t, filepath.Join(dir, "jigyll.prof"))
}

func (p previewCLI) jsonLine(t *testing.T, command string) map[string]any {
	t.Helper()
	out := []byte(p.success(t, command, "--json"))
	var compact bytes.Buffer
	require.NoError(t, json.Compact(&compact, out), "%s stdout: %q", command, out)
	compact.WriteByte('\n')
	require.Equal(t, compact.Bytes(), out, "expected one compact JSON line")
	var object map[string]any
	require.NoError(t, json.Unmarshal(out, &object))
	return object
}

func previewPageOK(url string) bool {
	client := http.Client{Timeout: time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
