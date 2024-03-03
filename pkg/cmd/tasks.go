package main

import (
	"sync"
	"time"

	"github.com/praserx/librarian/pkg/console/progressbar"
	"github.com/praserx/librarian/pkg/console/progressbar/trackers"
	"github.com/praserx/librarian/pkg/index"
	"github.com/praserx/librarian/pkg/processor/comparator"
	"github.com/praserx/librarian/pkg/processor/indexer"
	"github.com/praserx/librarian/pkg/processor/scanner"
)

func Scan(idx *index.Index, paths []string) {
	var wg sync.WaitGroup
	wg.Add(1)

	spw := progressbar.NewProgressWriter()

	go spw.Render()
	go trackers.TrackScannerProgress(spw, &wg)
	go scanner.Scan(idx, &wg, paths)

	time.Sleep(time.Second)
	for spw.IsRenderInProgress() {
		if spw.LengthActive() == 0 {
			spw.Stop()
		}
		time.Sleep(time.Millisecond * 100)
	}
}

func Index(idx *index.Index) {
	var wg sync.WaitGroup
	wg.Add(1)

	ipw := progressbar.NewProgressWriter()

	go ipw.Render()
	go trackers.TrackIndexerProgress(ipw, idx.GetRecordsCount(), &wg)
	go indexer.Index(idx, &wg)

	time.Sleep(time.Second)
	for ipw.IsRenderInProgress() {
		if ipw.LengthActive() == 0 {
			ipw.Stop()
		}
		time.Sleep(time.Millisecond * 100)
	}
}

func Analyze(idx *index.Index) {
	var wg sync.WaitGroup
	wg.Add(1)

	apw := progressbar.NewProgressWriter()

	go apw.Render()
	go trackers.TrackComparatorProgress(apw, idx.GetRecordsCount(), &wg)
	go comparator.Compare(idx, &wg)

	time.Sleep(time.Second)
	for apw.IsRenderInProgress() {
		if apw.LengthActive() == 0 {
			apw.Stop()
		}
		time.Sleep(time.Millisecond * 100)
	}
}
