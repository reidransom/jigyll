package commands

import (
	"github.com/reidransom/jigyll/server"
	"github.com/reidransom/jigyll/site"
)

var (
	serve = app.Command("serve", "Serve your site locally").Alias("server").Alias("s")
	open  = serve.Flag("open-url", "Launch your site in a browser").Short('o').Bool()
)

func serveCommand(site *site.Site) error {
	server := server.Server{Site: site}
	return server.Run(*open, func(label, value string) {
		logger.label(label, "%s", value)
	})
}
