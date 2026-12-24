package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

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
			&commandReport,
			&commandScans,
			&commandDiff,
			&commandPrune,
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.RunContext(ctx, os.Args); err != nil {
		logger.Errorf("fatal error: %s", err.Error())
		os.Exit(1)
	}
}
