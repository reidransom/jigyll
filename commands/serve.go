package commands

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/reidransom/jigyll/internal/previewcontrol"
	"github.com/reidransom/jigyll/server"
	"github.com/reidransom/jigyll/site"
)

var (
	serve = app.Command("serve", "Serve your site locally").Alias("server").Alias("s")
	open  bool
)

func serveCommand(site *site.Site, launch previewLaunch) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var control *previewcontrol.Control
	if launch.id != "" {
		target, err := targetFromConfig(site.Config())
		if err != nil {
			return err
		}
		control, err = previewcontrol.Listen(target.ControlKey(), launch.logPath, stop)
		if err != nil {
			return err
		}
	}
	server := server.Server{Site: site, PreviewLaunchID: launch.id}
	err := server.RunContext(ctx, open, func(label, value string) {
		logger.label(label, "%s", value)
	})
	if control != nil {
		control.Finish(err)
	}
	return err
}
