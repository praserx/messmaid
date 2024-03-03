package scanner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/praserx/librarian/pkg/console/progressbar"
	"github.com/praserx/librarian/pkg/index"
	"github.com/praserx/librarian/pkg/logger"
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

func GetCurrentPath() string {
	status.Mutex.RLock()
	defer status.Mutex.RUnlock()
	return status.File
}

func GetProccessedCnt() int64 {
	status.Mutex.RLock()
	defer status.Mutex.RUnlock()
	return status.Total
}

// Index walks recursively through specified paths
func Scan(indx *index.Index, wg *sync.WaitGroup, paths []string) error {
	defer wg.Done()

	idx = indx

	for _, path := range paths {
		if err := filepath.Walk(path, walk); err != nil {
			logger.Error(fmt.Sprintf("walk: %v", err.Error()))
			return err
		}
	}

	return nil
}

func walk(path string, info os.FileInfo, err error) error {
	status.Mutex.Lock()
	status.File = path
	status.Total++
	status.Mutex.Unlock()

	if err != nil || idx == nil {
		return err
	} else if idx.RecordExists(path) {
		return nil
	}

	ext := filepath.Ext(path)
	if ext != "" && slices.Contains(mediaExt, ext) {
		record := index.Record{
			ID:   index.GetFileID(path),
			Path: path,
		}

		if err := idx.AddRecord(record); err != nil {
			logger.Error(fmt.Sprintf("walk: add: %v, path: %s, id: %s", err.Error(), path, index.GetFileID(path)))
		}
	}

	return nil
}
