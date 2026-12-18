package server

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reidransom/jigyll/config"
	"github.com/reidransom/jigyll/site"
	"github.com/stretchr/testify/require"
)

func TestHostedThemeReload(t *testing.T) {
	cache := t.TempDir()
	for _, key := range []string{"XDG_CACHE_HOME", "HOME", "LocalAppData"} {
		t.Setenv(key, cache)
	}
	dir, err := os.UserCacheDir()
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(dir, cache))
	// Seed two validated releases so the server can be restarted offline.
	const origin = "https://127.0.0.1:1/"
	for _, release := range []string{"A", "B"} {
		key := fmt.Sprintf("%x", sha256.Sum256([]byte(origin+release+"/")))
		theme := filepath.Join(dir, "jigyll", "themes", key)
		writeLocalizedServerFile(t, theme, "theme.json", `{"assets":["assets/style.css"]}`)
		writeLocalizedServerFile(t, theme, "_layouts/default.html", release+`|{{ site.remote_theme }}|{{ 'assets/style.css' | relative_url }}|{{ site.title }}|{{ content }}`)
	}
	for _, incremental := range []bool{false, true} {
		t.Run(fmt.Sprintf("incremental=%t", incremental), func(t *testing.T) {
			root := t.TempDir()
			write := func(name, body string) { writeLocalizedServerFile(t, root, name, body) }
			configure := func(release, title string) {
				write("_config.yml", "baseurl: /cli\nremote_theme: "+origin+release+"\ntitle: "+title+"\n")
			}
			page := func(body string) { write("index.html", "---\nlayout: default\n---\n"+body) }
			start := func() *Server {
				s, err := site.FromDirectory(root, config.Flags{Incremental: &incremental})
				require.NoError(t, err)
				require.NoError(t, s.Read())
				return &Server{Site: s}
			}
			configure("A", "one")
			page("initial")
			server := start()
			fetch := func() string {
				recorder := httptest.NewRecorder()
				server.handler(recorder, httptest.NewRequest(http.MethodGet, "/cli/", nil))
				return recorder.Body.String()
			}
			const a = "A|" + origin + "A|" + origin + "A/assets/style.css|"
			const b = "B|" + origin + "B|" + origin + "B/assets/style.css|"
			const local = "B|" + origin + "B|/cli/assets/style.css|"
			require.Contains(t, fetch(), a+"one|initial")
			configure("B", "two")
			require.True(t, server.reload(site.FilesEvent{Paths: []string{"_config.yml"}}))
			page("edited")
			require.True(t, server.reload(site.FilesEvent{Paths: []string{"index.html"}}))
			require.Contains(t, fetch(), a+"two|edited")
			server = start()
			require.Contains(t, fetch(), b+"two|edited")

			write("assets/style.css", "local")
			readers := make(chan string, 8)
			for range cap(readers) {
				go func() { readers <- fetch() }()
			}
			ok := server.reload(site.FilesEvent{Paths: []string{"assets/style.css"}, Topology: true})
			for range cap(readers) {
				require.Contains(t, <-readers, b+"two|edited")
			}
			require.True(t, ok)
			require.Contains(t, fetch(), b+"two|edited")
			server = start()
			require.Contains(t, fetch(), local+"two|edited")
			require.NoError(t, os.Remove(filepath.Join(root, "assets/style.css")))
			require.True(t, server.reload(site.FilesEvent{Paths: []string{"assets/style.css"}}))
			require.Contains(t, fetch(), local+"two|edited")
			server = start()
			require.Contains(t, fetch(), b+"two|edited")

			write("_config.yml", "theme: local\nbaseurl: /cli\ntitle: three\n")
			require.True(t, server.reload(site.FilesEvent{Paths: []string{"_config.yml"}}))
			require.Contains(t, fetch(), b+"three|edited")
		})
	}
}
