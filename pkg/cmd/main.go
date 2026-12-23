package main

import (
	"os"

	"github.com/praserx/messmaid/pkg/logger"
	"github.com/praserx/messmaid/pkg/version"

	"github.com/urfave/cli/v2"
)

// setupApp initializes the CLI application.
func setupApp() *cli.App {
	return &cli.App{
		Name:    "messmaid",
		Usage:   "Your personal maid, to keep the chaos under control.",
		Version: version.Version,
		Authors: []*cli.Author{
			{
				Name:  "Praser",
				Email: "praserx@gmail.com",
			},
		},
		Flags: []cli.Flag{
			flagIndexFile,
		},
		Commands: []*cli.Command{
			&commandVersion,
			&commandScan,
			&commandExplore,
			&commandScans,
			&commandDiff,
			&commandFlush,
		},
		Action: func(c *cli.Context) error {
			cli.ShowAppHelp(c)
			return nil
		},
	}
}

func main() {
	app := setupApp()
	if err := app.Run(os.Args); err != nil {
		logger.Errorf("fatal error: %s", err.Error())
		os.Exit(1)
	}
}
