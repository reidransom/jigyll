package previewcontrol

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLogPathSelectsPreviewWithoutStoppingIt(t *testing.T) {
	// Keep the temporary path short enough for Unix-domain socket addresses.
	root, err := os.MkdirTemp("", "jgc-")
	require.NoError(t, err)
	defer os.RemoveAll(root)
	t.Setenv("TMPDIR", root)
	t.Setenv("LOCALAPPDATA", root)

	path, err := LogPath("one")
	require.NoError(t, err)
	require.Empty(t, path)

	var stopped atomic.Bool
	for _, key := range []string{"one", "two"} {
		control, err := Listen(key, filepath.Join(root, key+" launch.log"), func() { stopped.Store(true) })
		require.NoError(t, err)
		defer control.Finish(nil)
	}
	for _, key := range []string{"one", "two"} {
		path, err := LogPath(key)
		require.NoError(t, err)
		require.Equal(t, filepath.Join(root, key+" launch.log"), path)
	}
	require.False(t, stopped.Load())
}
