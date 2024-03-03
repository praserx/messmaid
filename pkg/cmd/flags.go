package main

import "github.com/urfave/cli/v2"

var flagIndexFile = &cli.StringFlag{
	Name:    "index",
	Usage:   "path to the (current or new) index file",
	Aliases: []string{"i"},
	Value:   "librarian.index.sqlite",
}

var flagSimRate = &cli.IntFlag{
	Name:    "srate",
	Usage:   "minimum similarity rate to index or print",
	Aliases: []string{"s"},
	Value:   0,
}
