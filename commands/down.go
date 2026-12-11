package commands

import (
	"fmt"

	"github.com/reidransom/jigyll/internal/previewcontrol"
)

var downCmd = app.Command("down", "Stop this site's background preview")

func downCommand() error {
	target, err := previewTarget()
	if err != nil {
		return err
	}
	stopped, err := previewcontrol.Stop(target.ControlKey())
	if err != nil {
		return fmt.Errorf("stopping preview at %s/: %w", target.Origin, err)
	}
	if jsonOutput {
		return writePreviewJSON(commandStdout, downJSON{URL: target.Origin + "/", Stopped: stopped})
	}
	if stopped {
		_, err = fmt.Fprintf(commandStdout, "Stopped preview at %s/\n", target.Origin)
	} else {
		_, err = fmt.Fprintf(commandStdout, "No managed preview at %s/\n", target.Origin)
	}
	return err
}
