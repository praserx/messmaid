package indexer

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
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

func ProcessIndex(idx *index.Index, scanID uint, wg *sync.WaitGroup) error {
	return ProcessIndexContext(context.Background(), idx, scanID, wg)
}

// ProcessIndexContext refreshes scan metadata and stops scheduling file work
// after cancellation. A currently running ffprobe is canceled through ctx.
func ProcessIndexContext(ctx context.Context, idx *index.Index, scanID uint, wg *sync.WaitGroup) error {
	if wg != nil {
		defer wg.Done()
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	status.Mutex.Lock()
	status.File = ""
	status.Total = 0
	status.Mutex.Unlock()

	files, err := idx.GetScanFiles(scanID)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return nil
	}

	fileIDs := make([]string, 0, len(files))
	for _, observation := range files {
		fileIDs = append(fileIDs, observation.FileID)
	}
	indexedFiles, err := idx.GetFilesByIDs(fileIDs)
	if err != nil {
		return err
	}
	filesByID := make(map[string]index.FileMetadata, len(indexedFiles))
	for _, file := range indexedFiles {
		filesByID[file.ID] = file
	}
	for _, observation := range files {
		if _, exists := filesByID[observation.FileID]; !exists {
			return fmt.Errorf("indexed metadata is missing for file %s", observation.FileID)
		}
	}

	workers := indexWorkerCount(len(files))
	workerCtx, cancelWorkers := context.WithCancel(ctx)
	defer cancelWorkers()
	jobs := make(chan index.ScanFile, workers)
	results := make(chan indexResult, workers)
	var workerGroup sync.WaitGroup
	workerGroup.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func() {
			defer workerGroup.Done()
			for {
				select {
				case <-workerCtx.Done():
					return
				case observation, ok := <-jobs:
					if !ok {
						return
					}
					file, err := updateFileMetadataContext(workerCtx, filesByID[observation.FileID])
					select {
					case results <- indexResult{file: file, err: err}:
					case <-workerCtx.Done():
						return
					}
				}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, observation := range files {
			select {
			case jobs <- observation:
			case <-workerCtx.Done():
				return
			}
		}
	}()
	go func() {
		workerGroup.Wait()
		close(results)
	}()

	metadataBatch := make([]index.FileMetadata, 0, indexWriteBatchSize)
	snapshotBatch := make([]index.ScanFile, 0, indexWriteBatchSize)
	flushBatch := func() error {
		if len(metadataBatch) == 0 {
			return nil
		}
		if err := idx.SaveFiles(metadataBatch); err != nil {
			return err
		}
		if err := idx.SaveScanFiles(snapshotBatch); err != nil {
			return err
		}
		metadataBatch = metadataBatch[:0]
		snapshotBatch = snapshotBatch[:0]
		return nil
	}

	var firstErr error
	for result := range results {
		if result.err != nil {
			if firstErr == nil {
				firstErr = result.err
				cancelWorkers()
			}
			continue
		}
		if firstErr != nil {
			continue
		}
		file := result.file
		metadataBatch = append(metadataBatch, file)
		snapshotBatch = append(snapshotBatch, index.ScanFile{
			ScanID:     scanID,
			Path:       file.Path,
			FileID:     file.ID,
			Name:       file.Name,
			Hash:       file.Hash,
			Size:       file.Size,
			Extension:  file.Extension,
			MediaType:  file.MediaType,
			Duration:   file.Duration,
			ModifiedAt: file.ModifiedAt,
		})
		if len(metadataBatch) == indexWriteBatchSize {
			if err := flushBatch(); err != nil {
				firstErr = err
				cancelWorkers()
			}
		}
	}
	if firstErr != nil {
		return firstErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return flushBatch()
}

const (
	maxIndexWorkers     = 4
	indexWriteBatchSize = 75
)

type indexResult struct {
	file index.FileMetadata
	err  error
}

func indexWorkerCount(fileCount int) int {
	if fileCount > maxIndexWorkers {
		return maxIndexWorkers
	}
	if fileCount < 0 {
		return 0
	}
	return fileCount
}

// updateFileMetadata refreshes filesystem metadata and the existing sampled
// fingerprint. Audio and video duration is probed only when that fingerprint
// changes.
func updateFileMetadata(file index.FileMetadata) (index.FileMetadata, error) {
	return updateFileMetadataContext(context.Background(), file)
}

func updateFileMetadataContext(ctx context.Context, file index.FileMetadata) (index.FileMetadata, error) {
	if err := ctx.Err(); err != nil {
		return file, err
	}
	status.Mutex.Lock()
	status.File = file.Path
	status.Total++
	status.Mutex.Unlock()

	fd, err := os.Open(file.Path)
	if err != nil {
		logger.Errorf(fmt.Sprintf("cannot open file: %v", err.Error()))
		return file, fmt.Errorf("cannot open file %s: %w", file.Path, err)
	}
	defer fd.Close()
	if err := ctx.Err(); err != nil {
		return file, err
	}

	info, err := fd.Stat()
	if err != nil {
		logger.Errorf(fmt.Sprintf("unexpected failure during file processing: %v", err.Error()))
		return file, fmt.Errorf("cannot stat file %s: %w", file.Path, err)
	}

	file.Name = info.Name()
	file.Size = info.Size()
	file.Extension = filepath.Ext(file.Path)
	file.ModifiedAt = info.ModTime()

	var fileStart128 [128]byte
	_, err = fd.ReadAt(fileStart128[:], 0)
	if err != nil && !errors.Is(err, io.EOF) {
		logger.Errorf(fmt.Sprintf("unexpected failure when reading last 128 bytes: %v", err.Error()))
		return file, fmt.Errorf("cannot read file start %s: %w", file.Path, err)
	}

	var fileEnd128 [128]byte
	endOffset := info.Size() - 128
	if endOffset < 0 {
		endOffset = 0
	}
	_, err = fd.ReadAt(fileEnd128[:], endOffset)
	if err != nil && !errors.Is(err, io.EOF) {
		logger.Errorf(fmt.Sprintf("unexpected failure when reading first 128 bytes: %v", err.Error()))
		return file, fmt.Errorf("cannot read file end %s: %w", file.Path, err)
	}

	var fileSignatureData []byte
	fileSignatureData = append(fileSignatureData, fileStart128[:]...)
	fileSignatureData = append(fileSignatureData, fileEnd128[:]...)

	hash := md5.Sum(fileSignatureData)
	newHash := hex.EncodeToString(hash[:])
	if newHash != file.Hash {
		if file.MediaType == "video" || file.MediaType == "audio" {
			meta, err := ffprobe.GetProbeDataContext(ctx, file.Path)
			if err != nil {
				logger.Errorf(fmt.Sprintf("cannot read file meta data: %v", err.Error()))
				return file, fmt.Errorf("cannot probe file metadata %s: %w", file.Path, err)
			}
			file.Duration = meta.Format.DurationSeconds
		}

		file.Hash = newHash
	}
	if err := ctx.Err(); err != nil {
		return file, err
	}
	return file, nil
}
