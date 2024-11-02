package comparator

import (
	"errors"
	"math"
	"sync"

	"github.com/praserx/messmaid/pkg/console/progressbar"
	"github.com/praserx/messmaid/pkg/index"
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
// and releases the lock once the file path is retrieved.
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

// Compare compares all files in the index and calculates similarity scores.
// It updates the index with similarity findings.
//
// Parameters:
// - idx: A pointer to the Index instance containing the files to be compared.
// - wg: A pointer to a sync.WaitGroup to signal when the comparison is done.
//
// Returns:
// - error: An error if any occurs during the comparison process.
func Compare(idx *index.Index, wg *sync.WaitGroup) error {
	defer wg.Done()

	files, err := idx.GetAllFiles()
	if err != nil {
		return err
	}

	for _, fx := range files {
		status.Mutex.Lock()
		status.File = fx.Path
		status.Total++
		status.Mutex.Unlock()
		for _, fy := range files {
			if !idx.DoesSimilarityFindingExists(fx.ID, fy.ID) && fx.ID != fy.ID {
				nameMatchScore := computeNameMatch(fx.Name, fy.Name)
				sizeMatchScore := computeSizeMatch(fx.Size, fy.Size)
				durationMatchScore := computeDurationMatch(fx.Duration, fy.Duration)
				hashMatchScore := computeHashMatch(fx.Hash, fy.Hash)
				total := nameMatchScore + sizeMatchScore + durationMatchScore + hashMatchScore
				si := index.SimilarityFinding{
					IDx:                fx.ID,
					IDy:                fy.ID,
					NameMatchScore:     nameMatchScore,
					SizeMatchScore:     sizeMatchScore,
					DurationMatchScore: durationMatchScore,
					HashMatchScore:     hashMatchScore,
					Score:              total,
				}
				idx.AddSimilarityFinding(si)
			}
		}
	}

	return nil
}

// computeNameMatch compares the names of two media files and returns an integer
// indicating the match result.
// If the names are identical, it returns index.MatchExact. Otherwise, it
// returns index.MatchNone.
//
// Parameters:
// - nx: Name of the first media file.
// - ny: Name of the second media file.
//
// Returns:
// - int: An integer indicating the match result (MatchExact, MatchNone).
func computeNameMatch(nx, ny string) int {
	if nx == ny {
		return index.MatchExact
	}

	return index.MatchNone
}

// computeSizeMatch compares the sizes of two media files and returns an integer
// indicating the match result.
// It uses predefined thresholds to determine the level of match.
//
// Parameters:
// - sx: Size of the first media file in bytes.
// - sy: Size of the second media file in bytes.
//
// Returns:
// - int: An integer indicating the match result (MatchExact, MatchHigh,
// MatchLow, MatchNone).
func computeSizeMatch(sx, sy int64) int {
	const (
		EXACT = 0
		HIGH  = 10
		LOW   = 100
	)

	diff := math.Abs(float64(sx) - float64(sy))

	if sx == sy {
		return index.MatchExact
	} else if diff > EXACT && diff < HIGH {
		return index.MatchHigh
	} else if diff > HIGH && diff < LOW {
		return index.MatchLow
	}

	return index.MatchNone
}

// computeDurationMatch compares the durations of two media files and returns
// an integer indicating the match result.
// It uses predefined thresholds to determine the level of match.
//
// Parameters:
// - dx: Duration of the first media file.
// - dy: Duration of the second media file.
//
// Returns:
// - int: An integer indicating the match result (MatchExact, MatchHigh,
// MatchLow, MatchNone).
func computeDurationMatch(dx, dy float64) int {
	const (
		EXACT = 0
		HIGH  = 0.5
		LOW   = 3
	)

	diff := math.Abs(dx - dy)

	if dx == dy {
		return index.MatchExact
	} else if diff > EXACT && diff < HIGH {
		return index.MatchHigh
	} else if diff > HIGH && diff < LOW {
		return index.MatchLow
	}

	return index.MatchNone
}

// computeHashMatch compares two hash strings and returns an integer indicating
// the match result.
// If the hashes are identical, it returns index.MatchExact.
// Otherwise, it returns index.MatchNone.
//
// Parameters:
// - hx: The first hash string to compare.
// - hy: The second hash string to compare.
//
// Returns:
// - An integer representing the match result.
func computeHashMatch(hx, hy string) int {
	if hx == hy {
		return index.MatchExact
	}
	return index.MatchNone
}
