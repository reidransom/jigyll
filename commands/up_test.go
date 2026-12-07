package commands

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/reidransom/jigyll/internal/servestatus"
	"github.com/stretchr/testify/require"
)

func TestWaitForPreviewStopsTimedOutChild(t *testing.T) {
	const childEnv = "_JIGYLL_TEST_PREVIEW_CHILD"
	if os.Getenv(childEnv) == "1" {
		time.Sleep(time.Minute)
		return
	}

	listener := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer listener.Close()
	target, err := servestatus.NewTarget(listener.URL, t.TempDir())
	require.NoError(t, err)
	cmd := exec.Command(os.Args[0], "-test.run=^TestWaitForPreviewStopsTimedOutChild$")
	cmd.Env = append(os.Environ(), childEnv+"=1")
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	err = waitForPreview(ctx, cmd, target, "expected-launch")
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.ErrorIs(t, cmd.Process.Signal(os.Interrupt), os.ErrProcessDone)
}
