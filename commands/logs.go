package commands

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/reidransom/jigyll/internal/previewcontrol"
)

var logsCmd = app.Command("logs", "Follow this site's background preview log")

func logsCommand() error {
	target, err := previewTarget()
	if err != nil {
		return err
	}
	path, err := previewcontrol.LogPath(target.ControlKey())
	if err != nil {
		return fmt.Errorf("finding preview log at %s/: %w", target.Origin, err)
	}
	if path == "" {
		return fmt.Errorf("no managed preview at %s/", target.Origin)
	}
	log, err := os.Open(path)
	if err != nil {
		return err
	}
	defer log.Close()

	// Keep this file open across EOFs and restarts. Default interrupt handling
	// stops only the follower, even if writing to stdout is blocked.
	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	var buf [32 * 1024]byte
	for {
		n, readErr := log.Read(buf[:])
		if n > 0 {
			if _, err := os.Stdout.Write(buf[:n]); err != nil {
				return err
			}
		}
		switch readErr {
		case nil:
		case io.EOF:
			<-tick.C
		default:
			return readErr
		}
	}
}
