# MessMaid

## Overview

MessMaid is a local media catalog and duplicate-finding tool. It scans specified directories, stores a snapshot of supported media files in a SQLite index, and compares files for likely similarities.

## Features

- Scan directories for common video, audio, and image files
- Keep completed scan snapshots in a SQLite index
- Compare any two saved scans to report added, removed, and changed paths
- Detect likely duplicate media files based on similarities

## Installation

To install MessMaid, you need to have Go installed on your machine. You can download and install Go from [here](https://golang.org/dl/).

Once you have Go installed, install the command with:

```sh
go install github.com/praserx/messmaid/pkg/cmd@latest
```

Releases use semantic version tags (`vMAJOR.MINOR.PATCH`). Version `v1.0.0` is
the first stable release. Each tag creates a GitHub release with Linux amd64,
macOS arm64, and Windows amd64 archives and SHA-256 checksums. See
[CHANGELOG.md](CHANGELOG.md) for changes.

## Usage

### Command Line Interface

MessMaid also provides a command line interface for scanning directories and indexing files. Here are some examples:

#### Print Program Version

To print the program version, use the following command:

```sh
messmaid version
```

#### Scan Directories

To scan directories and index files, use the following command:

```sh
messmaid scan /path/to/your/media/files
```

Each successful scan gets an ID. List saved scans and compare any two completed snapshots with:

```sh
messmaid scans
messmaid diff 1 2
```

Diffs match files by their normalized path. A file at a new path is reported as an addition, and its old path as a removal. Additions and removals are reported only when the path was within the other scan's roots. Failed scans are kept in the history but cannot be used for diffs. A process interruption can leave a scan marked as running.

A moved file is reported as a removal at its old path and an addition at its
new path. MessMaid does not follow symbolic links; symlinked files and
directories are skipped. A traversal, file read, or media probe error fails the
whole scan, and the partial run remains in history. Pressing Ctrl-C cancels the
active scan and marks it failed. If the process is killed before it can record
failure, the next scan or `scans` command marks runs without a heartbeat for two
minutes as failed.

### Commands and options

See all available commands or the options for one command with:

```sh
messmaid --help
messmaid report --help
```

| Command | Arguments | Purpose |
| --- | --- | --- |
| `version` | none | Print the program version. |
| `scan <root>...` | One or more directory roots. | Scan all supplied roots in one snapshot and compare their files with each other. |
| `explore` | none | Show findings from the latest completed scan (or legacy findings when an older index has no scan history). |
| `report` | none | Write an HTML report for the latest completed scan. |
| `scans` | none | List saved scan snapshots and their status. |
| `diff <older-id> <newer-id>` | Two completed scan IDs. | Compare snapshots by normalized path. |
| `prune` | none | Delete completed snapshots beyond the retention count. |
| `flush` | none | Clear indexed files, findings, and scan history from the selected SQLite index. It does not prompt for confirmation. |

| Option | Commands | Default and behavior |
| --- | --- | --- |
| `--index PATH`, `-i PATH` | All database commands; may be placed before or after the command. | `mmi.sqlite` in the current working directory. |
| `--similarity-score N`, `-s N` | `explore`, `report` | `0`; inclusive minimum score from 0 to 12. |
| `--min-size SIZE` | `explore`, `report` | `0B`; both files in a match must meet the inclusive size threshold. |
| `--output FILE`, `-o FILE` | `report` | `messmaid-report.html` in the current working directory. |
| `--keep-scans N` | `prune` | `10`; `0` removes every completed snapshot. Failed and running snapshots are preserved. |
| `--help`, `-h` | All commands | Show help. |
| `--version`, `-v` | Application | Print the version. |

Examples:

```sh
# Scan multiple locations together so findings can compare across all roots.
messmaid --index /data/messmaid.sqlite scan /media/photos /backup/photos

# Show matches scoring at least 8 where both files are at least 1 GiB.
messmaid explore -i /data/messmaid.sqlite --similarity-score 8 --min-size 1GiB

# Create a report for the latest completed scan.
messmaid report -i /data/messmaid.sqlite --output ./messmaid-report.html

# Compare two saved snapshots and keep the newest 25 completed snapshots.
messmaid diff -i /data/messmaid.sqlite 12 13
messmaid prune -i /data/messmaid.sqlite --keep-scans 25
```

`--min-size` accepts bare byte counts, `B`, decimal units (`KB`, `MB`, `GB`,
`TB`), and binary units (`KiB`, `MiB`, `GiB`, `TiB`). Fractional values such as
`1.5GB` are accepted. Size filters in `explore` and the report command apply to
both files in each finding. The HTML report's browser min/max controls are
inclusive per-file filters for its review queue; they leave the group and pair
details available for context.

### Similarity scores

Similarity scores are heuristic evidence, not proof that files are duplicates.
MessMaid only compares files from the same broad media type. Each score is the
sum of these components:

| Signal | 3 points | 2 points | 1 point | 0 points |
| --- | --- | --- | --- | --- |
| File name | Exact name match (including extension and case). | — | — | Different names. |
| Sampled fingerprint | Exact match. | — | — | Different samples or missing sample. |
| File size | Equal sizes. | Difference of 1–10 bytes. | Difference of 11–99 bytes. | Difference of 100 bytes or more. |
| Duration (audio/video only) | Equal valid recorded durations. | Nonzero difference up to and including 0.5 seconds. | Difference over 0.5 and under 3 seconds. | Missing/invalid duration or difference of 3 seconds or more. |

The fingerprint is derived from the first and last 128 bytes; it is not a full
content hash. There is no perceptual image, video, or audio matching. Audio and
video can score up to 12. Images do not use duration and can score up to 9.
Score 0 findings are not stored.

For example, two audio files with the same name and sampled fingerprint, sizes
7 bytes apart, and durations 0.2 seconds apart score `3 + 3 + 2 + 2 = 10`.
`--similarity-score 10` includes that finding; `--similarity-score 11` does
not. For an image pair, an exact name, fingerprint, and size can score 9, the
maximum for images.

The comparator builds candidates from exact-name groups, exact-fingerprint
groups, close-size neighborhoods, and (for audio/video) close-duration
neighborhoods. To bound work, it checks at most 16 following entries per
group or ordered neighborhood rather than every possible pair. Dense groups
can therefore omit some pairs. `--similarity-score` filters the nonzero
findings that were found; it does not change candidate generation.

Any command error exits with status 1. Run the command-specific `--help` for
the current usage text and options.

Generate a self-contained HTML report for the latest completed scan, with
summary statistics, a score chart, connected match groups, and a file review
queue that sorts largest first by default:

```sh
messmaid report --output messmaid-report.html --similarity-score 6 --min-size 1GB
```

Open the generated file in a browser. Each copy button provides a safely quoted
POSIX shell command using `rm -i` for that single file; the report never deletes
anything itself. Similarity scores are heuristic, so review each pair before
removing a file. The potential-space estimate adds the smaller file from each
finding and can overcount when findings share files. In the file review queue,
enter inclusive minimum and maximum sizes such as `1GB` and `2GB`, choose a
different size or score sort, or clear the limits to show all candidate files.
Groups show all connected files and the exact pair matches between them. A
group can include transitive links, so not every file in it is guaranteed to
match every other file directly.

Use `prune` to keep the newest 10 completed snapshots by default. Change the
retention count with:

```sh
messmaid prune --keep-scans 25
```

`--keep-scans 0` removes every completed snapshot. Failed and running scan
records are preserved.

## SQLite index backups and upgrades

MessMaid upgrades older SQLite index schemas automatically when it opens the
database. Keep a backup before installing a newer version. The default index is
`mmi.sqlite`; use the file specified by `--index` if you changed it. For a
simple backup, stop MessMaid and copy the database file. Do not copy only the
main database file while MessMaid is writing to it; use SQLite's online backup
API or tool for a live backup.

To restore a backup, stop MessMaid and replace the active index file with the
saved copy. MessMaid does not currently provide a schema downgrade command.

The command line interface is the supported entry point. The Go packages do
not yet have a stable public API contract, so package examples are deferred
until that contract is defined.

## Contributing

We welcome contributions to MessMaid. If you would like to contribute, please fork the repository and submit a pull request.

## License

This project is licensed under the MIT License. See the [LICENSE](LICENSE) file for details.
