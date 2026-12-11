package commands

import (
	"encoding/json"
	"io"
	"os"

	"github.com/reidransom/jigyll/internal/previewcontrol"
	"github.com/reidransom/jigyll/internal/servestatus"
)

var commandStdout io.Writer = os.Stdout

type upJSON struct {
	URL     string `json:"url"`
	Running bool   `json:"running"`
	Started bool   `json:"started"`
	Log     string `json:"log,omitempty"`
}

type statusJSON struct {
	URL     string `json:"url"`
	Running bool   `json:"running"`
	Log     string `json:"log,omitempty"`
}

type downJSON struct {
	URL     string `json:"url"`
	Stopped bool   `json:"stopped"`
}

func writePreviewJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func managedLogPath(target *servestatus.Target) string {
	path, err := previewcontrol.LogPath(target.ControlKey())
	if err != nil {
		return ""
	}
	return path
}
