# MessMaid

## Overview

MessMaid is a tool for searching for duplicate media files. It can scan specified directories, index files, and look for media file similarities.

## Features

- Scan directories for media files
- Index media files
- Detect duplicate media files based on similarities

## Installation

To install MessMaid, you need to have Go installed on your machine. You can download and install Go from [here](https://golang.org/dl/).

Once you have Go installed, you can install MessMaid using the following command:

```sh
go get github.com/messmaid
```

## Usage

### Basic Usage

To use MessMaid, you need to specify the directory you want to scan. Here is an example:

```go
package main

import (
    "log"
    "github.com/praserx/messmaid/pkg/index"
)

func main() {
    directory := "/path/to/your/media/files"
    err := index.Scan(directory)
    if err != nil {
        log.Fatal(err)
    }
}
```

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

### Advanced Usage

#### Using the Scanner Package

You can use the `scanner` package to perform more advanced scanning operations. Here is an example:

```go
package main

import (
    "log"
    "github.com/praserx/messmaid/pkg/processor/scanner"
)

func main() {
    directory := "/path/to/your/media/files"
    s := scanner.NewScanner()
    err := s.Scan(directory)
    if err != nil {
        log.Fatal(err)
    }
}
```

#### Using the Comparator Package

You can use the `comparator` package to compare media files and detect duplicates. Here is an example:

```go
package main

import (
    "log"
    "github.com/praserx/messmaid/pkg/processor/comparator"
)

func main() {
    file1 := "/path/to/your/media/file1"
    file2 := "/path/to/your/media/file2"
    c := comparator.NewComparator()
    isDuplicate, err := c.Compare(file1, file2)
    if err != nil {
        log.Fatal(err)
    }
    if isDuplicate {
        log.Println("The files are duplicates.")
    } else {
        log.Println("The files are not duplicates.")
    }
}
```

## Contributing

We welcome contributions to MessMaid. If you would like to contribute, please fork the repository and submit a pull request.

## License

This project is licensed under the MIT License. See the [LICENSE](LICENSE) file for details.