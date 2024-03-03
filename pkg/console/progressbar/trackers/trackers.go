package trackers

import (
	"fmt"
	"sync"
	"time"

	"github.com/jedib0t/go-pretty/v6/progress"
	"github.com/jedib0t/go-pretty/v6/text"
	"github.com/praserx/librarian/pkg/processor/comparator"
	"github.com/praserx/librarian/pkg/processor/indexer"
	"github.com/praserx/librarian/pkg/processor/scanner"
)

func TrackScannerProgress(pw progress.Writer, wg *sync.WaitGroup) {
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	units := &progress.UnitsDefault
	tracker := progress.Tracker{Message: "Scanning directories", Total: 0, Units: *units}

	pw.AppendTracker(&tracker)

	tracker.Start()
	tracker.SetValue(0)

	ticker := time.Tick(time.Millisecond * 500)
	updateTicker := time.Tick(time.Millisecond * 250)
	for !tracker.IsDone() {
		select {
		case <-ticker:
			tracker.SetValue(scanner.GetProccessedCnt())
			select {
			case <-done:
				pw.SetPinnedMessages()
				tracker.MarkAsDone()
			default:
				pw.SetPinnedMessages(
					fmt.Sprintf(">> %s", scanner.GetCurrentPath()),
				)
			}
		case <-updateTicker:
			tracker.UpdateMessage(text.FgWhite.Sprint("Scanning directories"))
		}
	}
}

func TrackIndexerProgress(pw progress.Writer, total int64, wg *sync.WaitGroup) {
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	units := &progress.UnitsDefault
	tracker := progress.Tracker{Message: "Creating index", Total: total, Units: *units}

	pw.AppendTracker(&tracker)

	tracker.Start()
	tracker.SetValue(0)

	ticker := time.Tick(time.Millisecond * 500)
	updateTicker := time.Tick(time.Millisecond * 250)
	for !tracker.IsDone() {
		select {
		case <-ticker:
			tracker.SetValue(indexer.GetProccessedCnt())
			select {
			case <-done:
				pw.SetPinnedMessages()
				tracker.MarkAsDone()
			default:
				pw.SetPinnedMessages(
					fmt.Sprintf(">> %s", indexer.GetCurrentPath()),
				)
			}
		case <-updateTicker:
			tracker.UpdateMessage(text.FgWhite.Sprint("Creating index"))
		}
	}
}

func TrackComparatorProgress(pw progress.Writer, total int64, wg *sync.WaitGroup) {
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	units := &progress.UnitsDefault
	tracker := progress.Tracker{Message: "Comparing records", Total: total, Units: *units}

	pw.AppendTracker(&tracker)

	tracker.Start()
	tracker.SetValue(0)

	ticker := time.Tick(time.Millisecond * 500)
	updateTicker := time.Tick(time.Millisecond * 250)
	for !tracker.IsDone() {
		select {
		case <-ticker:
			tracker.SetValue(comparator.GetProccessedCnt())
			select {
			case <-done:
				pw.SetPinnedMessages()
				tracker.MarkAsDone()
			default:
				pw.SetPinnedMessages(
					fmt.Sprintf(">> %s", comparator.GetCurrentPath()),
				)
			}
		case <-updateTicker:
			tracker.UpdateMessage(text.FgWhite.Sprint("Comparing records"))
		}
	}
}
