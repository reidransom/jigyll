package commands

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime/pprof"
	"strings"

	kingpin "github.com/alecthomas/kingpin/v2"
	"github.com/reidransom/jigyll/config"
	"github.com/reidransom/jigyll/site"
	"github.com/reidransom/jigyll/version"
)

// ParseAndRun parses and executes the command-line arguments.
func ParseAndRun(args []string) error {
	jsonOutput = false
	profile = false
	*themePackLocal = nil
	*themePackChecksums = ""
	if reflect.DeepEqual(args, []string{"--version"}) {
		return versionCommand()
	}
	cmd := kingpin.MustParse(app.Parse(args))
	if profile && jsonOutput {
		return errors.New("--profile cannot be combined with --json")
	}
	if options.Destination != nil {
		dest, err := filepath.Abs(*options.Destination)
		app.FatalIfError(err, "")
		options.Destination = &dest
	}
	if options.DryRun {
		verbose := true
		options.Verbose = &verbose
	}
	options.ConfigFiles = configFiles
	var launch previewLaunch
	if cmd == upCmd.FullCommand() {
		value := os.Getenv(previewLaunchEnv)
		if value == "" {
			return upCommand(args)
		}
		var ok bool
		launch.id, launch.logPath, ok = strings.Cut(value, ":")
		if !ok || launch.id == "" || launch.logPath == "" {
			return errors.New("invalid preview launch metadata")
		}
		// The detached child replays the original arguments, then uses serve's
		// normal startup path without exposing the launch metadata to plugins.
		if err := os.Unsetenv(previewLaunchEnv); err != nil {
			return err
		}
		cmd = serve.FullCommand()
	}
	return run(cmd, launch)
}

func run(cmd string, launch previewLaunch) error { // nolint: gocyclo
	// dispatcher gets to ignore cyclo threshold ^
	if profile || cmd == benchmark.FullCommand() {
		defer setupProfiling()()
	}
	// These commands run *without* loading the site
	switch cmd {
	case documentationFinalize.FullCommand():
		return documentationFinalizeCommand()
	case benchmark.FullCommand():
		return benchmarkCommand()
	case new.FullCommand():
		return newCommand()
	case pluginsApp.FullCommand():
		return pluginsCommand()
	case versionCmd.FullCommand():
		return versionCommand()
	case statusCmd.FullCommand():
		return statusCommand()
	case downCmd.FullCommand():
		return downCommand()
	case logsCmd.FullCommand():
		return logsCommand()
	case themePackCmd.FullCommand():
		return themePackCommand()
	}

	site, err := loadSite(*source, options)
	// Print the version at an awkward place, so its
	// labels will line up. And print it even if
	// loading the site produced an error.
	if *versionFlag {
		logger.label("Version:", "%s", version.Version)
	}
	if err != nil {
		return err
	}

	// These commands run *after* the site is loaded
	switch cmd {
	case build.FullCommand():
		return buildCommand(site)
	case clean.FullCommand():
		return cleanCommand(site)
	case render.FullCommand():
		return renderCommand(site)
	case routes.FullCommand():
		return routesCommand(site)
	case serve.FullCommand():
		return serveCommand(site, launch)
	case variables.FullCommand():
		return variablesCommand(site)
	default:
		// kingpin should have provided help and exited before here
		panic("exhaustive switch")
	}
}

// Load the site, and print the common banner settings.
func loadSite(source string, flags config.Flags) (*site.Site, error) {
	site, err := site.FromDirectory(source, flags)
	if err != nil {
		return nil, err
	}
	const configurationFileLabel = "Configuration file:"
	if cf := site.Config().ConfigFile; cf != "" {
		logger.path(configurationFileLabel, cf)
	} else {
		logger.label(configurationFileLabel, "none")
	}
	logger.path("Source:", site.SourceDir())
	if site.Config().Enabled() {
		return site, nil
	}
	err = site.Read()
	return site, err
}

func setupProfiling() func() {
	profilePath := "jigyll.prof"
	logger.label("Profiling...", "")
	f, err := os.Create(profilePath)
	app.FatalIfError(err, "")
	err = pprof.StartCPUProfile(f)
	app.FatalIfError(err, "")
	return func() {
		pprof.StopCPUProfile()
		err = f.Close()
		app.FatalIfError(err, "")
		logger.Info("Wrote", profilePath)
	}
}
