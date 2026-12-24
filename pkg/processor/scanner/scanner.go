package scanner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/praserx/messmaid/pkg/console/progressbar"
	"github.com/praserx/messmaid/pkg/index"
	"github.com/praserx/messmaid/pkg/logger"
)

var idx *index.Index
var activeScanID uint
var knownFilesByAbsPath map[string]index.FileMetadata

// Global progress status
var status progressbar.ProgressStatus

var mediaExtensions = map[string]string{
	// Video
	".mkv": "video", ".flv": "video", ".avi": "video", ".mov": "video",
	".wmv": "video", ".mp4": "video", ".mpg": "video", ".mpeg": "video",
	".m4v": "video", ".webm": "video", ".ts": "video", ".mts": "video",
	".m2ts": "video", ".3gp": "video", ".3g2": "video", ".vob": "video",
	// Audio
	".mp3": "audio", ".flac": "audio", ".wav": "audio", ".aac": "audio",
	".m4a": "audio", ".ogg": "audio", ".opus": "audio", ".wma": "audio",
	".aiff": "audio", ".aif": "audio", ".alac": "audio", ".ape": "audio",
	".amr": "audio", ".mid": "audio", ".midi": "audio", ".m4b": "audio",
	".wv": "audio", ".tta": "audio", ".dsf": "audio", ".dff": "audio",
	// Images
	".jpg": "image", ".jpeg": "image", ".png": "image", ".gif": "image",
	".webp": "image", ".bmp": "image", ".tif": "image", ".tiff": "image",
	".heic": "image", ".heif": "image", ".avif": "image", ".svg": "image",
	".jxl": "image", ".raw": "image", ".dng": "image", ".cr2": "image",
	".cr3": "image", ".nef": "image", ".arw": "image", ".orf": "image",
	".rw2": "image", ".raf": "image", ".pef": "image",
}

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
func Scan(indx *index.Index, wg *sync.WaitGroup, scanID uint, paths []string) error {
	return ScanContext(context.Background(), indx, wg, scanID, paths)
}

// ScanContext walks the requested roots and stops between paths when ctx is
// canceled. Any traversal or file metadata error fails the scan.
func ScanContext(ctx context.Context, indx *index.Index, wg *sync.WaitGroup, scanID uint, paths []string) error {
	if wg != nil {
		defer wg.Done()
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	idx = indx
	activeScanID = scanID
	knownFilesByAbsPath = make(map[string]index.FileMetadata)
	status.Mutex.Lock()
	status.File = ""
	status.Total = 0
	status.Mutex.Unlock()

	knownFiles, err := idx.GetAllFiles()
	if err != nil {
		return err
	}
	for _, file := range knownFiles {
		path, err := index.NormalizePath(file.Path)
		if err != nil {
			return fmt.Errorf("cannot resolve indexed path %q: %w", file.Path, err)
		}
		_, exists := knownFilesByAbsPath[path]
		if !exists || file.Path == path {
			knownFilesByAbsPath[path] = file
		}
	}

	for _, path := range paths {
		normalized, err := index.NormalizePath(path)
		if err != nil {
			return fmt.Errorf("cannot resolve path %q: %w", path, err)
		}
		if err := filepath.WalkDir(normalized, func(path string, entry fs.DirEntry, walkErr error) error {
			return walkDirContext(ctx, path, entry, walkErr)
		}); err != nil {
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
	updateWalkProgress(path)
	if err != nil {
		return err
	}
	if info == nil {
		return fmt.Errorf("missing file information for %s", path)
	}
	if info.IsDir() {
		return nil
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	return recordMediaFile(path, info)
}

func walkDir(path string, entry fs.DirEntry, err error) error {
	return walkDirContext(context.Background(), path, entry, err)
}

func walkDirContext(ctx context.Context, path string, entry fs.DirEntry, err error) error {
	updateWalkProgress(path)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if err != nil {
		return err
	}
	if entry == nil {
		return fmt.Errorf("missing directory entry for %s", path)
	}
	if entry.Type()&fs.ModeSymlink != 0 {
		return nil
	}
	if entry.IsDir() {
		return nil
	}
	if _, isMedia := mediaTypeForPath(path); !isMedia {
		return nil
	}
	info, err := entry.Info()
	if err != nil {
		return fmt.Errorf("cannot stat media file %s: %w", path, err)
	}
	return recordMediaFile(path, info)
}

func updateWalkProgress(path string) {
	status.Mutex.Lock()
	status.File = path
	status.Total++
	status.Mutex.Unlock()
}

func recordMediaFile(path string, info os.FileInfo) error {
	if idx == nil {
		return errors.New("index is nil")
	}
	if knownFilesByAbsPath == nil {
		knownFilesByAbsPath = make(map[string]index.FileMetadata)
	}
	normalized, err := index.NormalizePath(path)
	if err != nil {
		return err
	}
	path = normalized
	mediaType, isMedia := mediaTypeForPath(path)
	if !isMedia {
		return nil
	}

	record := index.FileMetadata{
		ID:         index.GetFileID(path),
		Path:       path,
		Name:       info.Name(),
		Size:       info.Size(),
		Extension:  filepath.Ext(path),
		MediaType:  mediaType,
		ModifiedAt: info.ModTime(),
	}
	existing, exists := knownFilesByAbsPath[path]
	if !exists && idx.DoesFileExistByPath(path) {
		var getErr error
		existing, getErr = idx.GetFileByPath(path)
		if getErr != nil {
			return getErr
		}
		exists = true
	}
	if exists {
		record.ID = existing.ID
		record.Hash = existing.Hash
		record.Duration = existing.Duration
		record.CreatedAt = existing.CreatedAt
	}

	if err := idx.SaveFile(record); err != nil {
		logger.Errorf(fmt.Sprintf("walk: save: %v, path: %s, id: %s", err.Error(), path, record.ID))
		return fmt.Errorf("walk: save: %w, path: %s, id: %s", err, path, record.ID)
	}
	knownFilesByAbsPath[path] = record

	if err := idx.SaveScanFile(index.ScanFile{
		ScanID:     activeScanID,
		Path:       record.Path,
		FileID:     record.ID,
		Name:       record.Name,
		Hash:       record.Hash,
		Size:       record.Size,
		Extension:  record.Extension,
		MediaType:  record.MediaType,
		Duration:   record.Duration,
		ModifiedAt: record.ModifiedAt,
	}); err != nil {
		return err
	}

	return nil
}

func mediaTypeForPath(path string) (string, bool) {
	mediaType, ok := mediaExtensions[strings.ToLower(filepath.Ext(path))]
	return mediaType, ok
}
