package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/praserx/messmaid/pkg/index"
	"github.com/urfave/cli/v2"
	"gorm.io/gorm"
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
		defer idx.Close()

		for i := 0; i < c.Args().Len(); i++ {
			paths = append(paths, c.Args().Get(i))
		}

		scanID, err := ScanContext(c.Context, idx, paths)
		if err != nil {
			return err
		}
		fmt.Printf("Completed scan %d\n", scanID)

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
		flagMinimumSize,
	},
	Action: func(c *cli.Context) error {
		var err error
		var idx *index.Index
		var bytesTotal int64
		minSize, err := parseMinimumSize(c.String("min-size"))
		if err != nil {
			return fmt.Errorf("invalid --min-size: %w", err)
		}
		minScore := c.Int("similarity-score")
		if err := validateSimilarityScore(minScore); err != nil {
			return err
		}

		idx, err = index.New(c.String("index"))
		if err != nil {
			return fmt.Errorf("cannot open or create index file: %w", err)
		}
		defer idx.Close()

		t := table.NewWriter()
		t.SetOutputMirror(os.Stdout)
		t.AppendHeader(table.Row{"Rate", "ID", "Size", "Path"})

		runs, err := idx.ListScans()
		if err != nil {
			return err
		}
		latest, err := idx.GetLatestCompletedScan()
		if err == nil {
			findings, err := idx.ListScanFindings(latest.ID)
			if err != nil {
				return err
			}
			for _, finding := range findings {
				if !scoreMeetsMinimum(finding.Score, minScore) {
					continue
				}
				x, err := idx.GetScanFileByID(latest.ID, finding.IDx)
				if err != nil {
					return err
				}
				y, err := idx.GetScanFileByID(latest.ID, finding.IDy)
				if err != nil {
					return err
				}
				if !matchMeetsMinimumSize(x.Size, y.Size, minSize) {
					continue
				}
				appendSimilarityRows(t, finding.Score, x.FileID, x.Size, x.Path, y.FileID, y.Size, y.Path)
				bytesTotal += x.Size
			}
		} else if errors.Is(err, gorm.ErrRecordNotFound) && len(runs) == 0 {
			// Preserve access to similarity results from databases created before
			// scan snapshots were introduced.
			sims, err := idx.ListAllSimilarities()
			if err != nil {
				return err
			}
			for _, sim := range sims {
				if !scoreMeetsMinimum(sim.Score, minScore) {
					continue
				}
				rx, err := idx.GetFileByID(sim.IDx)
				if err != nil {
					return err
				}
				ry, err := idx.GetFileByID(sim.IDy)
				if err != nil {
					return err
				}
				if !matchMeetsMinimumSize(rx.Size, ry.Size, minSize) {
					continue
				}
				appendSimilarityRows(t, sim.Score, sim.IDx, rx.Size, rx.Path, sim.IDy, ry.Size, ry.Path)
				bytesTotal += rx.Size
			}
		} else if errors.Is(err, gorm.ErrRecordNotFound) {
			// There are scan records, but none has a completed snapshot to explore.
		} else {
			return err
		}

		t.AppendFooter(table.Row{"", "", "Total bytes", fmt.Sprintf("%.2f GB", float64(bytesTotal)*0.000000001)})
		t.Render()

		return nil
	},
}

func validateSimilarityScore(minimum int) error {
	if minimum < 0 || minimum > 12 {
		return fmt.Errorf("similarity score must be between 0 and 12")
	}
	return nil
}

func scoreMeetsMinimum(score, minimum int) bool {
	return score >= minimum
}

func appendSimilarityRows(t table.Writer, score int, idX string, sizeX int64, pathX string, idY string, sizeY int64, pathY string) {
	t.AppendRows([]table.Row{
		{score, idX, fmt.Sprintf("%.2f MB", float64(sizeX)*0.000001), pathX},
		{score, idY, fmt.Sprintf("%.2f MB", float64(sizeY)*0.000001), pathY},
	})
	t.AppendSeparator()
}

var commandScans = cli.Command{
	Name:  "scans",
	Usage: "list saved scan snapshots",
	Flags: []cli.Flag{flagIndexFile},
	Action: func(c *cli.Context) error {
		idx, err := index.New(c.String("index"))
		if err != nil {
			return fmt.Errorf("cannot open index file: %w", err)
		}
		defer idx.Close()
		runs, err := idx.ListScans()
		if err != nil {
			return err
		}
		t := table.NewWriter()
		t.SetOutputMirror(os.Stdout)
		t.AppendHeader(table.Row{"ID", "Status", "Files", "Roots", "Started", "Finished", "Error"})
		for _, run := range runs {
			roots, err := idx.GetScanRoots(run.ID)
			if err != nil {
				return err
			}
			rootPaths := make([]string, 0, len(roots))
			for _, root := range roots {
				rootPaths = append(rootPaths, root.Path)
			}
			fileCount, err := idx.GetScanFilesCount(run.ID)
			if err != nil {
				return err
			}
			finished := ""
			if run.CompletedAt != nil {
				finished = run.CompletedAt.Format("2006-01-02 15:04:05")
			}
			t.AppendRow(table.Row{run.ID, run.Status, fileCount, strings.Join(rootPaths, ", "), run.StartedAt.Format("2006-01-02 15:04:05"), finished, run.Error})
		}
		t.Render()
		return nil
	},
}

var commandDiff = cli.Command{
	Name:      "diff",
	Usage:     "compare any two completed scan snapshots",
	ArgsUsage: "<older-scan-id> <newer-scan-id>",
	Flags:     []cli.Flag{flagIndexFile},
	Action: func(c *cli.Context) error {
		if c.Args().Len() != 2 {
			return fmt.Errorf("expected two scan IDs")
		}
		beforeID, err := strconv.ParseUint(c.Args().Get(0), 10, 64)
		if err != nil {
			return fmt.Errorf("invalid first scan ID: %w", err)
		}
		afterID, err := strconv.ParseUint(c.Args().Get(1), 10, 64)
		if err != nil {
			return fmt.Errorf("invalid second scan ID: %w", err)
		}
		idx, err := index.New(c.String("index"))
		if err != nil {
			return fmt.Errorf("cannot open index file: %w", err)
		}
		defer idx.Close()
		diffs, err := idx.DiffScans(uint(beforeID), uint(afterID))
		if err != nil {
			return err
		}
		fmt.Printf("Changes from scan %d to %d\n", beforeID, afterID)
		t := table.NewWriter()
		t.SetOutputMirror(os.Stdout)
		t.AppendHeader(table.Row{"Change", "Path", "Fields changed"})
		for _, diff := range diffs {
			t.AppendRow(table.Row{diff.Kind, diff.Path, formatDiffDetails(diff)})
		}
		if len(diffs) == 0 {
			t.AppendRow(table.Row{"No changes", "", ""})
		}
		t.Render()
		return nil
	},
}

var commandPrune = cli.Command{
	Name:  "prune",
	Usage: "remove completed scan snapshots beyond the retention count",
	Flags: []cli.Flag{flagIndexFile, flagKeepScans},
	Action: func(c *cli.Context) error {
		keep := c.Int("keep-scans")
		if keep < 0 {
			return fmt.Errorf("--keep-scans cannot be negative")
		}
		idx, err := index.New(c.String("index"))
		if err != nil {
			return fmt.Errorf("cannot open index file: %w", err)
		}
		defer idx.Close()
		pruned, err := idx.PruneCompletedScans(keep)
		if err != nil {
			return err
		}
		fmt.Printf("Pruned %d completed scan snapshots; kept %d\n", pruned, keep)
		return nil
	},
}

func formatDiffDetails(diff index.FileDiff) string {
	if diff.Before == nil && diff.After != nil {
		return fmt.Sprintf("size=%d, type=%s", diff.After.Size, diff.After.MediaType)
	}
	if diff.Before != nil && diff.After == nil {
		return fmt.Sprintf("size=%d, type=%s", diff.Before.Size, diff.Before.MediaType)
	}
	if diff.Before == nil || diff.After == nil {
		return strings.Join(diff.Changes, ", ")
	}

	before, after := diff.Before, diff.After
	values := make([]string, 0, len(diff.Changes))
	for _, field := range diff.Changes {
		switch field {
		case "name":
			values = append(values, fmt.Sprintf("name: %s -> %s", before.Name, after.Name))
		case "size":
			values = append(values, fmt.Sprintf("size: %d -> %d", before.Size, after.Size))
		case "extension":
			values = append(values, fmt.Sprintf("extension: %s -> %s", before.Extension, after.Extension))
		case "media type":
			values = append(values, fmt.Sprintf("media type: %s -> %s", before.MediaType, after.MediaType))
		case "duration":
			values = append(values, fmt.Sprintf("duration: %.3f -> %.3f", before.Duration, after.Duration))
		case "fingerprint":
			values = append(values, fmt.Sprintf("fingerprint: %s -> %s", before.Hash, after.Hash))
		case "modified time":
			values = append(values, fmt.Sprintf("modified time: %s -> %s", before.ModifiedAt.Format(time.RFC3339), after.ModifiedAt.Format(time.RFC3339)))
		default:
			values = append(values, field)
		}
	}
	return strings.Join(values, "; ")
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
		defer idx.Close()

		return idx.FlushDatabase()
	},
}
