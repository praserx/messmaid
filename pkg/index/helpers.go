package index

import (
	"strconv"

	"github.com/cespare/xxhash"
)

// Returns file ID as string. File ID is hash based on file path (hashed path)
// of file.
func GetFileID(path string) string {
	return strconv.FormatUint(xxhash.Sum64String(path), 10)
}
