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

func statusCommand() error {
	cfg := config.Default()
	if err := cfg.FromDirectory(*source, options.ConfigFiles); err != nil {
		return err
	}
	cfg.ApplyFlags(options)
	if cfg.Port == 0 {
		return errors.New("status requires a nonzero port; pass --port with the server's bound port")
	}

	host := cfg.Host
	switch host {
	case "", "0.0.0.0":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	}
	address := url.URL{Scheme: "http", Host: net.JoinHostPort(host, strconv.Itoa(cfg.Port))}
	origin := address.String()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	serving, err := servestatus.Probe(ctx, origin, cfg.Source)
	if err != nil {
		return err
	}
	if serving {
		fmt.Printf("Serving at %s/\n", origin)
	} else {
		fmt.Printf("Not listening at %s/\n", origin)
	}
	return nil
}
