package servestatus

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestProbeIdentifiesSiteWithoutRendering(t *testing.T) {
	source := t.TempDir()
	handler, err := Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "render failed", http.StatusInternalServerError)
	}), source, "")
	require.NoError(t, err)
	preview := httptest.NewServer(handler)
	defer preview.Close()

	alias := filepath.Join(t.TempDir(), "alias")
	require.NoError(t, os.Symlink(source, alias))

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	target, err := NewTarget(preview.URL, alias)
	require.NoError(t, err)
	serving, err := target.Probe(ctx, "")
	require.NoError(t, err)
	require.True(t, serving)

	target, err = NewTarget(preview.URL, t.TempDir())
	require.NoError(t, err)
	serving, err = target.Probe(ctx, "")
	require.ErrorContains(t, err, "cannot verify this site's Jigyll")
	require.False(t, serving)

	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, preview.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	target, err = NewTarget(redirect.URL, source)
	require.NoError(t, err)
	serving, err = target.Probe(ctx, "")
	require.ErrorContains(t, err, "cannot verify this site's Jigyll")
	require.False(t, serving)
}

func TestProbeRequiresMatchingLaunch(t *testing.T) {
	source := t.TempDir()
	handler, err := Wrap(http.NotFoundHandler(), source, "launch-A")
	require.NoError(t, err)
	preview := httptest.NewServer(handler)
	defer preview.Close()
	target, err := NewTarget(preview.URL, source)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	for _, launchID := range []string{"", "launch-A"} {
		serving, err := target.Probe(ctx, launchID)
		require.NoError(t, err)
		require.True(t, serving)
	}
	serving, err := target.Probe(ctx, "launch-B")
	require.ErrorContains(t, err, "cannot verify this site's Jigyll")
	require.False(t, serving)
}

func TestProbeTimesOutWhenListenerDoesNotRespond(t *testing.T) {
	preview := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer preview.Close()
	target, err := NewTarget(preview.URL, t.TempDir())
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	serving, err := target.Probe(ctx, "")
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.False(t, serving)
}
