package main

import (
	"fmt"
	"os"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/praserx/librarian/pkg/index"
	"github.com/urfave/cli/v2"
)

var commandVersion = cli.Command{
	Name:  "version",
	Usage: "print program version",
	Action: func(c *cli.Context) error {
		cli.VersionPrinter(c)
		return nil
	},
}

var commandScan = cli.Command{
	Name:  "scan",
	Usage: "scan, index and analyse files",
	Flags: []cli.Flag{
		flagSimRate,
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

		Scan(idx, paths)
		Index(idx)
		Analyze(idx)

		return nil
	},
}

// var commandRescan = ""

var commandExplore = cli.Command{
	Name:  "explore",
	Usage: "get overall results",
	Flags: []cli.Flag{
		flagSimRate,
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

		sims, _ := idx.GetAllSimilarities()
		for _, sim := range sims {
			if sim.Rate > 5 {
				rx, _ := idx.GetRecordByID(sim.IDx)
				ry, _ := idx.GetRecordByID(sim.IDy)

				t.AppendRows([]table.Row{
					{sim.Rate, sim.IDx, fmt.Sprintf("%.2f MB", float64(rx.Size)*0.000001), rx.Path},
					{sim.Rate, sim.IDy, fmt.Sprintf("%.2f MB", float64(ry.Size)*0.000001), ry.Path},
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

var commandFlush = cli.Command{
	Name:  "flush",
	Usage: "flush index",
	Flags: []cli.Flag{},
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
