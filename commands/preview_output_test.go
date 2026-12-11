package commands

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/reidransom/jigyll/config"
	"github.com/reidransom/jigyll/internal/previewcontrol"
	"github.com/reidransom/jigyll/internal/servestatus"
	"github.com/stretchr/testify/require"
)

func TestPreviewCommandOutput(t *testing.T) {
	// Keep Unix socket paths short and isolate control files from real previews.
	root, err := os.MkdirTemp("", "jg-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	t.Setenv("TMPDIR", root)
	t.Setenv("LOCALAPPDATA", root)

	site := t.TempDir()
	handler, err := servestatus.Wrap(http.NotFoundHandler(), site, "")
	require.NoError(t, err)
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	addr := srv.Listener.Addr().(*net.TCPAddr)
	host := addr.IP.String()
	savedSource, savedOptions, savedOut, savedJSON := *source, options, commandStdout, jsonOutput
	t.Cleanup(func() { *source, options, commandStdout, jsonOutput = savedSource, savedOptions, savedOut, savedJSON })
	var out bytes.Buffer
	port := addr.Port
	*source, options, commandStdout = site, config.Flags{Host: &host, Port: &port}, &out
	target, err := previewTarget()
	require.NoError(t, err)
	url := srv.URL + "/"
	check := func(run func() error, want string) {
		t.Helper()
		out.Reset()
		require.NoError(t, run())
		require.Equal(t, want, out.String())
	}
	start := func() error { return reportUp(target, "preview.log") }
	reuse := func() error { return upCommand(nil) }
	jsonOutput = true
	check(start, `{"url":"`+url+`","running":true,"started":true,"log":"preview.log"}`+"\n")
	check(reuse, `{"url":"`+url+`","running":true,"started":false}`+"\n")
	check(statusCommand, `{"url":"`+url+`","running":true}`+"\n")
	check(downCommand, `{"url":"`+url+`","stopped":false}`+"\n")

	for _, jsonMode := range []bool{true, false} {
		ctx, stop := context.WithCancel(t.Context())
		control, err := previewcontrol.Listen(target.ControlKey(), "managed.log", stop)
		require.NoError(t, err)
		finished := make(chan struct{})
		go func() {
			<-ctx.Done()
			control.Finish(nil)
			close(finished)
		}()
		t.Cleanup(func() { stop(); <-finished })
		jsonOutput = jsonMode
		if jsonMode {
			check(reuse, `{"url":"`+url+`","running":true,"started":false,"log":"managed.log"}`+"\n")
			check(statusCommand, `{"url":"`+url+`","running":true,"log":"managed.log"}`+"\n")
			check(downCommand, `{"url":"`+url+`","stopped":true}`+"\n")
		} else {
			check(start, "Serving at "+url+"\nLog: preview.log\n")
			check(reuse, "Serving at "+url+"\n")
			check(statusCommand, "Serving at "+url+"\n")
			check(downCommand, "Stopped preview at "+url+"\n")
			check(downCommand, "No managed preview at "+url+"\n")
		}
	}

	srv.Close()
	check(statusCommand, "Not listening at "+url+"\n")
	jsonOutput = true
	check(statusCommand, `{"url":"`+url+`","running":false}`+"\n")
	port = 99999
	for _, run := range []func() error{reuse, statusCommand, downCommand} {
		out.Reset()
		require.Error(t, run())
		require.Empty(t, out.String())
	}
}
