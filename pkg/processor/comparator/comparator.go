package comparator

import (
	"context"
	"errors"
	"math"
	"sort"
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

// Compare scores candidate same-type file pairs and stores only non-zero
// similarity findings for the requested scan.
//
// Parameters:
// - idx: A pointer to the Index instance containing the files to be compared.
// - wg: A pointer to a sync.WaitGroup to signal when the comparison is done.
//
// Returns:
// - error: An error if any occurs during the comparison process.
func Compare(idx *index.Index, scanID uint, wg *sync.WaitGroup) error {
	return CompareContext(context.Background(), idx, scanID, wg)
}

// CompareContext compares candidate pairs until all work finishes or ctx is
// canceled.
func CompareContext(ctx context.Context, idx *index.Index, scanID uint, wg *sync.WaitGroup) error {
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

	findings := make([]index.ScanFinding, 0, findingWriteBatchSize)
	flush := func() error {
		if len(findings) == 0 {
			return nil
		}
		if err := idx.AddScanFindings(findings); err != nil {
			return err
		}
		findings = findings[:0]
		return nil
	}
	err = forEachCandidatePair(ctx, files, func(pair filePair) error {
		fx, fy := files[pair.first], files[pair.second]
		status.Mutex.Lock()
		status.File = fx.Path
		status.Total++
		status.Mutex.Unlock()
		finding := compareFiles(scanID, fx, fy)
		if finding.Score > 0 {
			findings = append(findings, finding)
			if len(findings) == findingWriteBatchSize {
				return flush()
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return flush()
}

func compareFiles(scanID uint, fx, fy index.ScanFile) index.ScanFinding {
	nameMatchScore := computeNameMatch(fx.Name, fy.Name)
	sizeMatchScore := computeSizeMatch(fx.Size, fy.Size)
	durationMatchScore := index.MatchNone
	if fx.MediaType == "audio" || fx.MediaType == "video" {
		durationMatchScore = computeDurationMatch(fx.Duration, fy.Duration)
	}
	hashMatchScore := computeHashMatch(fx.Hash, fy.Hash)
	return index.ScanFinding{
		ScanID:             scanID,
		IDx:                fx.FileID,
		IDy:                fy.FileID,
		NameMatchScore:     nameMatchScore,
		SizeMatchScore:     sizeMatchScore,
		DurationMatchScore: durationMatchScore,
		HashMatchScore:     hashMatchScore,
		Score:              nameMatchScore + sizeMatchScore + durationMatchScore + hashMatchScore,
	}
}

type filePair struct {
	first  int
	second int
}

type matchGroupKey struct {
	mediaType string
	value     string
}

const (
	candidateWindowSize   = 16
	findingWriteBatchSize = 250
)

// forEachCandidatePair emits bounded neighborhoods from each matching feature
// index. A group with k identical values produces at most k*window candidate
// edges instead of k*(k-1)/2 pairs. Pair generation is streamed to the caller,
// so the complete candidate graph is never held in memory.
func forEachCandidatePair(ctx context.Context, files []index.ScanFile, visit func(filePair) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if visit == nil {
		return errors.New("candidate pair visitor is nil")
	}
	emit := func(first, second int) error {
		if first > second {
			first, second = second, first
		}
		return visit(filePair{first: first, second: second})
	}

	byName := make(map[matchGroupKey][]int)
	byHash := make(map[matchGroupKey][]int)
	byMediaType := make(map[string][]int)
	for i, file := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		byMediaType[file.MediaType] = append(byMediaType[file.MediaType], i)
		if file.Name != "" {
			byName[matchGroupKey{mediaType: file.MediaType, value: file.Name}] = append(byName[matchGroupKey{mediaType: file.MediaType, value: file.Name}], i)
		}
		if file.Hash != "" {
			byHash[matchGroupKey{mediaType: file.MediaType, value: file.Hash}] = append(byHash[matchGroupKey{mediaType: file.MediaType, value: file.Hash}], i)
		}
	}
	for _, groups := range []map[matchGroupKey][]int{byName, byHash} {
		for _, indices := range groups {
			if err := emitGroupPairs(ctx, indices, candidateWindowSize, emit); err != nil {
				return err
			}
		}
	}

	for mediaType, indices := range byMediaType {
		if err := ctx.Err(); err != nil {
			return err
		}
		sortedBySize := append([]int(nil), indices...)
		sort.Slice(sortedBySize, func(i, j int) bool {
			left, right := files[sortedBySize[i]].Size, files[sortedBySize[j]].Size
			if left == right {
				return sortedBySize[i] < sortedBySize[j]
			}
			return left < right
		})
		for i, first := range sortedBySize {
			end := i + 1 + candidateWindowSize
			if end > len(sortedBySize) {
				end = len(sortedBySize)
			}
			for _, second := range sortedBySize[i+1 : end] {
				if err := ctx.Err(); err != nil {
					return err
				}
				diff := math.Abs(float64(files[first].Size) - float64(files[second].Size))
				if diff >= 100 {
					break
				}
				if err := emit(first, second); err != nil {
					return err
				}
			}
		}

		if mediaType != "audio" && mediaType != "video" {
			continue
		}
		sortedByDuration := make([]int, 0, len(indices))
		for _, index := range indices {
			duration := files[index].Duration
			if duration > 0 && !math.IsNaN(duration) && !math.IsInf(duration, 0) {
				sortedByDuration = append(sortedByDuration, index)
			}
		}
		sort.Slice(sortedByDuration, func(i, j int) bool {
			left, right := files[sortedByDuration[i]].Duration, files[sortedByDuration[j]].Duration
			if left == right {
				return sortedByDuration[i] < sortedByDuration[j]
			}
			return left < right
		})
		for i, first := range sortedByDuration {
			end := i + 1 + candidateWindowSize
			if end > len(sortedByDuration) {
				end = len(sortedByDuration)
			}
			for _, second := range sortedByDuration[i+1 : end] {
				if err := ctx.Err(); err != nil {
					return err
				}
				diff := files[second].Duration - files[first].Duration
				if diff >= 3 {
					break
				}
				if err := emit(first, second); err != nil {
					return err
				}
			}
		}
	}

	return ctx.Err()
}

func emitGroupPairs(ctx context.Context, indices []int, window int, emit func(int, int) error) error {
	for i, first := range indices {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := i + 1 + window
		if end > len(indices) {
			end = len(indices)
		}
		for _, second := range indices[i+1 : end] {
			if err := emit(first, second); err != nil {
				return err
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
	if nx != "" && nx == ny {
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
	} else if diff > EXACT && diff <= HIGH {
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

	if dx <= 0 || dy <= 0 || math.IsNaN(dx) || math.IsNaN(dy) || math.IsInf(dx, 0) || math.IsInf(dy, 0) {
		return index.MatchNone
	}
	diff := math.Abs(dx - dy)

	if dx == dy {
		return index.MatchExact
	} else if diff > EXACT && diff <= HIGH {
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
	if hx != "" && hx == hy {
		return index.MatchExact
	}
	return index.MatchNone
}
