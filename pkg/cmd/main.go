package main

import (
	"fmt"
	"os"

	"github.com/praserx/librarian/pkg/logger"
	"github.com/praserx/librarian/pkg/version"

	"github.com/urfave/cli/v2"
)

func main() {
	var err error

	app := &cli.App{
		Name:      "Librarian",
		Usage:     "Your personal librarian, to keep the chaos under control.",
		ArgsUsage: "[config]",
		Version:   version.VERSION,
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
			&commandFlush,
		},
		Action: func(c *cli.Context) error {
			cli.ShowAppHelp(c)
			return nil
		},
	}

	if err = app.Run(os.Args); err != nil {
		logger.Fatal(fmt.Sprintf("something goes wrong: %s", err.Error()))
	}
}
