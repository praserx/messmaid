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
GitHub pre-release with a Linux amd64 archive and checksum. See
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

Explore similar-file results and filter them by minimum file size with decimal
units (`KB`, `MB`, `GB`, `TB`) or binary units (`KiB`, `MiB`, `GiB`, `TiB`):

```sh
messmaid explore --min-size 1GB
```

Both files in a similarity match must meet the inclusive size threshold. Bare
numbers are interpreted as bytes.

The command line interface is the supported entry point. Go package API
examples will be added once that API has a stable public contract.

## Contributing

We welcome contributions to MessMaid. If you would like to contribute, please fork the repository and submit a pull request.

## License

This project is licensed under the MIT License. See the [LICENSE](LICENSE) file for details.
