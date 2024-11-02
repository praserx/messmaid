package indexer

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/praserx/messmaid/pkg/console/progressbar"
	"github.com/praserx/messmaid/pkg/index"
	"github.com/praserx/messmaid/pkg/logger"
	"github.com/vansante/go-ffprobe"
)

// Global progress status
var status progressbar.ProgressStatus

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
// It acquires a read lock on the status.Mutex to ensure thread-safe access
// to the status.File and releases the lock after reading the value.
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

func ProcessIndex(idx *index.Index, wg *sync.WaitGroup) error {
	if wg != nil {
		defer wg.Done()
	}

	files, err := idx.GetAllFiles()
	if err != nil {
		return err
	}

	for _, file := range files {
		updateFileMetadata(idx, file)
	}

	return nil
}

// updateFileMetadate updates the metadata of a given file in the index.
// It locks the status mutex, updates the status with the file path, and increments the total count.
// It then opens the file, retrieves its information, and updates the file metadata with the file's name, size, and extension.
// The function reads the first and last 128 bytes of the file to generate a signature hash.
// If the hash differs from the existing file hash, it retrieves additional metadata using ffprobe and updates the file's duration and hash.
// Finally, it saves the updated file metadata to the index.
//
// Parameters:
//   - idx: A pointer to the index.Index where the file metadata is stored.
//   - file: The index.FileMetadata object containing the file's metadata to be updated.
func updateFileMetadata(idx *index.Index, file index.FileMetadata) {
	status.Mutex.Lock()
	status.File = file.Path
	status.Total++
	status.Mutex.Unlock()

	fd, err := os.Open(file.Path)
	if err != nil {
		logger.Errorf(fmt.Sprintf("cannot open file: %v", err.Error()))
		return
	}
	defer fd.Close()

	info, err := fd.Stat()
	if err != nil {
		logger.Errorf(fmt.Sprintf("unexpected failure during file processing: %v", err.Error()))
	} else {
		file.Name = info.Name()
		file.Size = info.Size()
	}

	file.Extension = filepath.Ext(file.Path)

	var fileStart128 [128]byte
	_, err = fd.ReadAt(fileStart128[:], 0)
	if err != nil {
		logger.Errorf(fmt.Sprintf("unexpected failure when reading last 128 bytes: %v", err.Error()))
		return
	}

	var fileEnd128 [128]byte
	_, err = fd.ReadAt(fileEnd128[:], info.Size()-129)
	if err != nil {
		logger.Errorf(fmt.Sprintf("unexpected failure when reading first 128 bytes: %v", err.Error()))
		return
	}

	var fileSignatureData []byte
	fileSignatureData = append(fileSignatureData, fileStart128[:]...)
	fileSignatureData = append(fileSignatureData, fileEnd128[:]...)

	hash := md5.Sum(fileSignatureData)
	if hex.EncodeToString(hash[:]) != file.Hash {
		meta, err := ffprobe.GetProbeDataContext(context.Background(), file.Path)
		if err != nil {
			logger.Errorf(fmt.Sprintf("cannot read file meta data: %v", err.Error()))
			return
		} else {
			file.Duration = meta.Format.DurationSeconds
		}

		file.Hash = hex.EncodeToString(hash[:])
		idx.SaveFile(file)
	}
}
