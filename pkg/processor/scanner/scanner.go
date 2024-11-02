package scanner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/praserx/messmaid/pkg/console/progressbar"
	"github.com/praserx/messmaid/pkg/index"
	"github.com/praserx/messmaid/pkg/logger"
)

var idx *index.Index

// Global progress status
var status progressbar.ProgressStatus

// Allowed media file
var mediaExt = []string{".mkv", ".flv", ".avi", ".mov", ".wmv", ".mp4", ".mpg", ".mpeg"}

// Error messages definiton
var (
	ErrorNoIndexFound = errors.New("missing index: set up index first")
)

func init() {
	status = progressbar.ProgressStatus{
		Mutex: sync.RWMutex{},
		File:  "",
		Total: 0,
	}
}

// GetCurrentPath returns the current file path stored in the status.
// It acquires a read lock on the status mutex to ensure thread-safe access
// to the status.File variable and releases the lock after reading.
func GetCurrentPath() string {
	status.Mutex.RLock()
	defer status.Mutex.RUnlock()
	return status.File
}

// GetProccessedCnt returns the total number of processed items.
// It acquires a read lock on the status mutex to ensure thread-safe access
// to the status.Total variable.
func GetProccessedCnt() int64 {
	status.Mutex.RLock()
	defer status.Mutex.RUnlock()
	return status.Total
}

// Scan traverses the file paths provided in the paths slice and processes each file using the walk function.
// It uses the provided index.Index and sync.WaitGroup to manage concurrent processing.
//
// Parameters:
//   - indx: A pointer to an index.Index that will be used during the file processing.
//   - wg: A pointer to a sync.WaitGroup to signal the completion of the scan operation.
//   - paths: A slice of strings representing the file paths to be scanned.
//
// Returns:
//   - error: An error if any occurs during the file traversal, otherwise nil.
//
// returns without further processing. If the file has a recognized media extension, it is added
// to the index. Any errors encountered while adding the file to the index are logged and returned.
func Scan(indx *index.Index, wg *sync.WaitGroup, paths []string) error {
	defer wg.Done()

	idx = indx

	for _, path := range paths {
		if err := filepath.Walk(path, walk); err != nil {
			logger.Errorf(fmt.Sprintf("scan: %v", err.Error()))
			return err
		}
	}

	return nil
}

// walk is a helper function that processes each file in the directory tree.
// It updates the status, checks if the file exists in the index, and adds
// new media files to the index.
//
// Parameters:
// - path: The path of the file or directory.
// - info: The FileInfo structure describing the file.
// - err: An error that occurred while walking the directory tree.
//
// Returns:
// - error: An error if any occurs during the processing of the file.
func walk(path string, info os.FileInfo, err error) error {
	status.Mutex.Lock()
	status.File = path
	status.Total++
	status.Mutex.Unlock()

	if err != nil {
		return err
	}
	if idx == nil {
		return errors.New("index is nil")
	}
	if idx.DoesFileExistByPath(path) {
		return nil
	}

	ext := filepath.Ext(path)
	if ext != "" && slices.Contains(mediaExt, ext) {
		record := index.FileMetadata{
			ID:   index.GetFileID(path),
			Path: path,
		}

		if err := idx.AddFile(record); err != nil {
			logger.Errorf(fmt.Sprintf("walk: add: %v, path: %s, id: %s", err.Error(), path, index.GetFileID(path)))
			return fmt.Errorf("walk: add: %v, path: %s, id: %s", err.Error(), path, index.GetFileID(path))
		}
	}

	return nil
}
