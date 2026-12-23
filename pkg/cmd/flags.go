package main

import "github.com/urfave/cli/v2"

// flagIndexFile is a string flag that specifies the path to the (current or new) index file.
// It can be set using the --index or -i command-line options. The default value is "librarian.index.sqlite".
var flagIndexFile = &cli.StringFlag{
	Name:    "index",
	Usage:   "path to the (current or new) index file",
	Aliases: []string{"i"},
	Value:   "mmi.sqlite",
}

// flagSimilarityScore is an integer flag that specifies the minimum similarity score
// required to index or print. It can be set using the --similarity-score or -s
// command-line options. The default value is 0.
var flagSimilarityScore = &cli.IntFlag{
	Name:    "similarity-score",
	Usage:   "minimum similarity score to index or print",
	Aliases: []string{"s"},
	Value:   0,
}

// flagMinimumSize limits explore results to matches where both files meet the
// requested minimum size. Values accept bytes and decimal or binary units.
var flagMinimumSize = &cli.StringFlag{
	Name:  "min-size",
	Usage: "only show matches where both files meet this minimum size (e.g. 1GB, 500MiB)",
	Value: "0B",
}
