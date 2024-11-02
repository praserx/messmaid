package main

import (
	"fmt"
	"os"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/praserx/messmaid/pkg/index"
	"github.com/urfave/cli/v2"
)

// commandVersion defines a CLI command that prints the program version.
// It uses the cli.Command struct to specify the command's name, usage, and action.
// The action function calls cli.VersionPrinter to display the version information.
var commandVersion = cli.Command{
	Name:  "version",
	Usage: "print program version",
	Action: func(c *cli.Context) error {
		cli.VersionPrinter(c)
		return nil
	},
}

// commandScan defines a CLI command for scanning directories, indexing files,
// and analyzing file similarities. It requires at least one directory path as
// an argument. The command performs the following steps:
// 1. Opens or creates an index file.
// 2. Scans the provided directories and indexes the files.
// 3. Analyzes the indexed files for similarities.
// The command returns an error if any of these steps fail.
var commandScan = cli.Command{
	Name:  "scan",
	Usage: "scan directories, index files, and analyze file similarities",
	Flags: []cli.Flag{
		flagIndexFile,
		flagSimilarityScore,
	},
	Action: func(c *cli.Context) error {
		var err error
		var idx *index.Index
		var paths []string

		if c.Args().Len() == 0 {
			return fmt.Errorf("missing directory to scan")
		}

		idx, err = index.New(c.String("index"))
		if err != nil {
			return fmt.Errorf("cannot open or create index file: %w", err)
		}

		for i := 0; i < c.Args().Len(); i++ {
			paths = append(paths, c.Args().Get(i))
		}

		if err := Scan(idx, paths); err != nil {
			return err
		}

		if err := Index(idx); err != nil {
			return err
		}

		if err := Analyze(idx); err != nil {
			return err
		}

		return nil
	},
}

// var commandRescan = ""

// commandExplore defines a CLI command that retrieves and displays overall results
// from an index file. It uses the provided flags to configure the command and
// performs the following actions:
// - Opens or creates an index file specified by the "index" flag.
// - Initializes a table writer to output results to the console.
// - Lists all similarities from the index and filters them based on a score threshold.
// - Retrieves file information for each similarity and appends it to the table.
// - Calculates the total size of the files and displays it in the table footer.
// - Renders the table to the console.
//
// The command returns an error if it fails to open or create the index file.
var commandExplore = cli.Command{
	Name:  "explore",
	Usage: "get overall results",
	Flags: []cli.Flag{
		flagIndexFile,
		flagSimilarityScore,
	},
	Action: func(c *cli.Context) error {
		var err error
		var idx *index.Index
		var bytesTotal int64

		idx, err = index.New(c.String("index"))
		if err != nil {
			return fmt.Errorf("cannot open or create index file: %w", err)
		}

		t := table.NewWriter()
		t.SetOutputMirror(os.Stdout)
		t.AppendHeader(table.Row{"Rate", "ID", "Size", "Path"})

		sims, _ := idx.ListAllSimilarities()
		for _, sim := range sims {
			if sim.Score > 5 {
				rx, _ := idx.GetFileByID(sim.IDx)
				ry, _ := idx.GetFileByID(sim.IDy)

				t.AppendRows([]table.Row{
					{sim.Score, sim.IDx, fmt.Sprintf("%.2f MB", float64(rx.Size)*0.000001), rx.Path},
					{sim.Score, sim.IDy, fmt.Sprintf("%.2f MB", float64(ry.Size)*0.000001), ry.Path},
				})
				t.AppendSeparator()

				bytesTotal += rx.Size
			}
		}

		t.AppendFooter(table.Row{"", "", "Total bytes", fmt.Sprintf("%.2f GB", float64(bytesTotal)*0.000000001)})
		t.Render()

		return nil
	},
}

// commandFlush is a cli.Command that defines the "flush" command.
// This command is used to flush the index. It takes no flags and
// performs the action of flushing the database associated with the
// specified index file.
//
// Usage: flush index
//
// The action function attempts to open or create the index file
// specified by the "index" flag. If successful, it calls the
// FlushDatabase method on the index. If an error occurs while
// opening or creating the index file, it returns an error indicating
// the failure.
var commandFlush = cli.Command{
	Name:  "flush",
	Usage: "flush index",
	Flags: []cli.Flag{
		flagIndexFile,
	},
	Action: func(c *cli.Context) error {
		var err error
		var idx *index.Index

		idx, err = index.New(c.String("index"))
		if err != nil {
			return fmt.Errorf("cannot open or create index file: %w", err)
		}

		idx.FlushDatabase()

		return nil
	},
}
