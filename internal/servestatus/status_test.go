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
	}), source)
	require.NoError(t, err)
	preview := httptest.NewServer(handler)
	defer preview.Close()

	alias := filepath.Join(t.TempDir(), "alias")
	require.NoError(t, os.Symlink(source, alias))

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	serving, err := Probe(ctx, preview.URL, alias)
	require.NoError(t, err)
	require.True(t, serving)

	serving, err = Probe(ctx, preview.URL, t.TempDir())
	require.ErrorContains(t, err, "cannot verify this site's Jigyll")
	require.False(t, serving)

	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, preview.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	serving, err = Probe(ctx, redirect.URL, source)
	require.ErrorContains(t, err, "cannot verify this site's Jigyll")
	require.False(t, serving)
}

func TestProbeTimesOutWhenListenerDoesNotRespond(t *testing.T) {
	preview := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer preview.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	serving, err := Probe(ctx, preview.URL, t.TempDir())
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.False(t, serving)
}
