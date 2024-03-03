package comparator

import (
	"errors"
	"math"
	"sync"

	"github.com/praserx/librarian/pkg/console/progressbar"
	"github.com/praserx/librarian/pkg/index"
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
func Compare(idx *index.Index, wg *sync.WaitGroup) error {
	defer wg.Done()

	records, err := idx.GetAllRecords()
	if err != nil {
		return err
	}

	for _, rx := range records {
		status.Mutex.Lock()
		status.File = rx.Path
		status.Total++
		status.Mutex.Unlock()
		for _, ry := range records {
			if !idx.SimilarityIndexExists(rx.ID, ry.ID) && rx.ID != ry.ID {
				nameMatch := computeNameMatch(rx.Name, ry.Name)
				sizeMatch := computeSizeMatch(rx.Size, ry.Size)
				durationMatch := computeDurationMatch(rx.Duration, ry.Duration)
				hashMatch := computeHashMatch(rx.Hash, ry.Hash)
				total := nameMatch + sizeMatch + durationMatch + hashMatch
				si := index.SimilarityIndex{
					IDx:           rx.ID,
					IDy:           ry.ID,
					NameMatch:     nameMatch,
					SizeMatch:     sizeMatch,
					DurationMatch: durationMatch,
					HashMatch:     hashMatch,
					Rate:          total,
				}
				idx.AddSimilarityIndex(si)
			}
		}
	}

	return nil
}

func computeNameMatch(nx, ny string) int {
	if nx == ny {
		return index.RATEEXACT
	}

	return index.RATENONE
}

func computeSizeMatch(sx, sy int64) int {
	const (
		EXACT = 0
		HIGH  = 10
		LOW   = 100
	)

	diff := math.Abs(float64(sx) - float64(sy))

	if sx == sy {
		return index.RATEEXACT
	} else if diff > EXACT && diff < HIGH {
		return index.RATEHIGH
	} else if diff > HIGH && diff < LOW {
		return index.RATELOW
	}

	return index.RATENONE
}

func computeDurationMatch(dx, dy float64) int {
	const (
		EXACT = 0
		HIGH  = 0.5
		LOW   = 3
	)

	diff := math.Abs(dx - dy)

	if dx == dy {
		return index.RATEEXACT
	} else if diff > EXACT && diff < HIGH {
		return index.RATEHIGH
	} else if diff > HIGH && diff < LOW {
		return index.RATELOW
	}

	return index.RATENONE
}

func computeHashMatch(hx, hy string) int {
	if hx == hy {
		return index.RATEEXACT
	}

	return index.RATENONE
}
