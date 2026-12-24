package main

import "github.com/urfave/cli/v2"

// flagIndexFile specifies the current or new SQLite index path. The default is "mmi.sqlite".
var flagIndexFile = &cli.StringFlag{
	Name:    "index",
	Usage:   "path to the (current or new) index file",
	Aliases: []string{"i"},
	Value:   "mmi.sqlite",
}

// flagSimilarityScore filters explore and report output by the inclusive minimum score.
var flagSimilarityScore = &cli.IntFlag{
	Name:    "similarity-score",
	Usage:   "only show matches scoring at least this value (0-12)",
	Aliases: []string{"s"},
	Value:   0,
}

// flagMinimumSize limits explore and report results to matches where both files
// meet the requested minimum size. Values accept bytes and decimal or binary units.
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
