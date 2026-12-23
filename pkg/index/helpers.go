package index

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/cespare/xxhash"
)

// NormalizePath returns an absolute, cleaned path used for scan roots and file
// identity. Windows paths are case-folded because their filesystems are
// normally case-insensitive.
func NormalizePath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("cannot resolve path %q: %w", path, err)
	}
	normalized := filepath.Clean(absolute)
	if runtime.GOOS == "windows" {
		normalized = strings.ToLower(normalized)
	}
	return normalized, nil
}

// GetFileID hashes the normalized path. The path remains the canonical file
// identity; callers must reject an ID that is already associated with another
// path instead of overwriting it.
func GetFileID(path string) string {
	normalized, err := NormalizePath(path)
	if err != nil {
		normalized = filepath.Clean(path)
	}
	return strconv.FormatUint(xxhash.Sum64String(normalized), 10)
}
