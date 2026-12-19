package commands

import (
	"fmt"

	"github.com/reidransom/jigyll/internal/themearchive"
)

var (
	themeCmd           = app.Command("theme", "Work with Jigyll themes")
	themePackCmd       = themeCmd.Command("pack", "Package a hosted theme release from a source directory")
	themePackSource    = themePackCmd.Arg("source", "Theme source directory").Required().String()
	themePackDest      = themePackCmd.Arg("destination", "Output directory for the packaged release").Required().String()
	themePackLocal     = themePackCmd.Flag("local-asset", "Asset path under assets/ to keep inside theme.tar.gz (repeatable)").Strings()
	themePackChecksums = themePackCmd.Flag("checksums", "Write sorted SHA-256 checksums to a file outside the destination directory").String()
)

func themePackCommand() error {
	result, err := themearchive.Pack(themearchive.PackOptions{
		Source:      *themePackSource,
		Destination: *themePackDest,
		LocalAssets: *themePackLocal,
		Checksums:   *themePackChecksums,
	})
	if err != nil {
		return err
	}
	if !quiet {
		fmt.Printf("%s (%d files)\n", *themePackDest, len(result.Checksums))
	}
	return nil
}
