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

// flagSimilarityScore filters explore output by the inclusive minimum score.
var flagSimilarityScore = &cli.IntFlag{
	Name:    "similarity-score",
	Usage:   "only show matches scoring at least this value (0-12)",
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

var flagKeepScans = &cli.IntFlag{
	Name:  "keep-scans",
	Usage: "keep this many most recent completed scan snapshots (0 removes all completed snapshots)",
	Value: 10,
}
