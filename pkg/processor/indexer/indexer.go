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

	"github.com/praserx/librarian/pkg/console/progressbar"
	"github.com/praserx/librarian/pkg/index"
	"github.com/praserx/librarian/pkg/logger"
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
func Index(idx *index.Index, wg *sync.WaitGroup) error {
	defer wg.Done()

	records, err := idx.GetAllRecords()
	if err != nil {
		return err
	}

	for _, record := range records {
		updateRecord(idx, record)
	}

	return nil
}

func updateRecord(idx *index.Index, record index.Record) {
	status.Mutex.Lock()
	status.File = record.Path
	status.Total++
	status.Mutex.Unlock()

	fd, err := os.Open(record.Path)
	if err != nil {
		logger.Fatal(fmt.Sprintf("cannot open file: %v", err.Error()))
	}
	defer fd.Close()

	info, err := fd.Stat()
	if err != nil {
		logger.Error(fmt.Sprintf("unexpected failure during file processing: %v", err.Error()))
	} else {
		record.Name = info.Name()
		record.Size = info.Size()
	}

	record.Extension = filepath.Ext(record.Path)

	var fileStart128 [128]byte
	_, err = fd.ReadAt(fileStart128[:], 0)
	if err != nil {
		logger.Error(fmt.Sprintf("unexpected failure when reading last 128 bytes: %v", err.Error()))
	}

	var fileEnd128 [128]byte
	_, err = fd.ReadAt(fileEnd128[:], info.Size()-129)
	if err != nil {
		logger.Error(fmt.Sprintf("unexpected failure when reading first 128 bytes: %v", err.Error()))
	}

	var fileSignatureData []byte
	fileSignatureData = append(fileSignatureData, fileStart128[:]...)
	fileSignatureData = append(fileSignatureData, fileEnd128[:]...)

	hash := md5.Sum(fileSignatureData)
	if hex.EncodeToString(hash[:]) != record.Hash {
		meta, err := ffprobe.GetProbeDataContext(context.Background(), record.Path)
		if err != nil {
			logger.Fatal(fmt.Sprintf("cannot read file meta data: %v", err.Error()))
		} else {
			record.Duration = meta.Format.DurationSeconds
		}

		record.Hash = hex.EncodeToString(hash[:])

		idx.UpdateRecord(record)
	}
}
