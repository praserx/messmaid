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

Releases use `v0.y.z` tags while MessMaid is before 1.0. Each tag creates a
GitHub pre-release with Linux amd64, macOS arm64, and Windows amd64 archives
and SHA-256 checksums. See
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

Explore similar-file results and filter them by minimum file size with decimal
units (`KB`, `MB`, `GB`, `TB`) or binary units (`KiB`, `MiB`, `GiB`, `TiB`):

```sh
messmaid explore --min-size 1GB
```

Both files in a similarity match must meet the inclusive size threshold. Bare
numbers are interpreted as bytes.

Similarity scores are heuristic, not proof that two files are duplicates. The
score combines basename, size, duration for audio/video, and a sampled
fingerprint made from the first and last 128 bytes. The sample is not a full
content hash, and MessMaid does not currently do perceptual image, video, or
audio matching. A matching basename and fingerprint each add 3 points. Equal
sizes add 3, differences up to 10 bytes add 2, and differences over 10 but
below 100 bytes add 1. For audio and video, equal durations add 3, differences
up to 0.5 seconds add 2, and differences over 0.5 but below 3 seconds add 1.
The maximum score is 12.
`--similarity-score` filters `explore` output inclusively from 0 through 12;
scans store every nonzero score from their bounded candidate set. For large
groups, MessMaid compares each file with up to 16 following entries in each
basename, fingerprint, size, and duration ordering instead of checking every
pair. This keeps dense groups from generating quadratic work and can omit some
pairs in unusually large groups. Use `messmaid explore --similarity-score 6`
to show matches scoring at least 6.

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

The command line interface is the supported entry point. Go package API
examples will be added once that API has a stable public contract.

## Contributing

We welcome contributions to MessMaid. If you would like to contribute, please fork the repository and submit a pull request.

## License

This project is licensed under the MIT License. See the [LICENSE](LICENSE) file for details.
