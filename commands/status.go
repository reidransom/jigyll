package commands

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"time"

	"github.com/reidransom/jigyll/config"
	"github.com/reidransom/jigyll/internal/servestatus"
)

var statusCmd = app.Command("status", "Check whether this site's preview is serving")

const previewProbeTimeout = time.Second

func previewTarget() (*servestatus.Target, error) {
	cfg := config.Default()
	if err := cfg.FromDirectory(*source, options.ConfigFiles); err != nil {
		return nil, err
	}
	cfg.ApplyFlags(options)
	return targetFromConfig(&cfg)
}

func targetFromConfig(cfg *config.Config) (*servestatus.Target, error) {
	if cfg.Port < 1 || cfg.Port > 65535 {
		return nil, errors.New("preview port must be between 1 and 65535")
	}

	host := cfg.Host
	switch host {
	case "", "0.0.0.0":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	}
	address := url.URL{Scheme: "http", Host: net.JoinHostPort(host, strconv.Itoa(cfg.Port))}
	return servestatus.NewTarget(address.String(), cfg.Source)
}

func statusCommand() error {
	target, err := previewTarget()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), previewProbeTimeout)
	defer cancel()
	serving, err := target.Probe(ctx, "")
	if err != nil {
		return err
	}
	if jsonOutput {
		result := statusJSON{URL: target.Origin + "/", Running: serving}
		if serving {
			result.Log = managedLogPath(target)
		}
		return writePreviewJSON(commandStdout, result)
	}
	if serving {
		_, err = fmt.Fprintf(commandStdout, "Serving at %s/\n", target.Origin)
	} else {
		_, err = fmt.Fprintf(commandStdout, "Not listening at %s/\n", target.Origin)
	}
	return err
}
