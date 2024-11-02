package main

import (
	"fmt"
	"sync"
	"time"

	"github.com/praserx/messmaid/pkg/console/progressbar"
	"github.com/praserx/messmaid/pkg/console/progressbar/trackers"
	"github.com/praserx/messmaid/pkg/index"
	"github.com/praserx/messmaid/pkg/processor/comparator"
	"github.com/praserx/messmaid/pkg/processor/indexer"
	"github.com/praserx/messmaid/pkg/processor/scanner"
)

// Scan walks recursively through specified paths, updates the index, and tracks
// progress. It initializes a progress bar and starts concurrent goroutines
// to handle scanning and progress tracking. Errors from the goroutines
// are collected through an error channel and returned if any occur.
//
// Parameters:
// - idx: A pointer to the Index instance to be updated.
// - paths: A slice of strings representing the paths to be scanned.
//
// Returns:
// - error: An error if any of the goroutines fail, otherwise nil.
func Scan(idx *index.Index, paths []string) error {
	var wg sync.WaitGroup

	// Create a channel to receive errors
	errCh := make(chan error, 1)

	// Create a progress bar
	spw := progressbar.NewProgressWriter()

	// Cleanup function
	defer func() {
		wg.Wait()
		spw.Stop()
		close(errCh)
	}()

	// Start the progress bar
	go spw.Render()

	// Add one to the wait group
	wg.Add(1)

	// Start the progress tracker
	go trackers.TrackScannerProgress(spw, &wg)

	// Start the scanner
	go func() {
		if err := scanner.Scan(idx, &wg, paths); err != nil {
			errCh <- fmt.Errorf("failed to scan: %w", err)
		}
	}()

	time.Sleep(time.Second)

	// Stop the progress bar if it's not rendering anymore
	for spw.IsRenderInProgress() {
		if spw.LengthActive() == 0 {
			spw.Stop()
		}
		time.Sleep(time.Millisecond * 100)
	}

	return collectErrors(errCh)
}

// Index walks recursively through specified paths, updates the index, and tracks progress.
// It initializes a progress bar and starts concurrent goroutines to handle indexing and progress tracking.
// Errors from the goroutines are collected through an error channel and returned if any occur.
//
// Parameters:
// - idx: A pointer to the Index instance to be updated.
//
// Returns:
// - error: An error if any of the goroutines fail, otherwise nil.
func Index(idx *index.Index) error {
	var wg sync.WaitGroup

	// Create a channel to receive errors
	errCh := make(chan error, 1)

	// Create a progress bar
	ipw := progressbar.NewProgressWriter()

	// Cleanup function
	defer func() {
		wg.Wait()
		ipw.Stop()
		close(errCh)
	}()

	// Get the files count
	fc, err := idx.GetFilesCount()
	if err == nil {
		// Start the progress bar
		go ipw.Render()

		// Add one to the wait group
		wg.Add(1)

		// Start the progress tracker
		go trackers.TrackIndexerProgress(ipw, fc, &wg)

		go func() {
			if err := indexer.ProcessIndex(idx, &wg); err != nil {
				errCh <- fmt.Errorf("failed to index: %w", err)
			}
		}()

		time.Sleep(time.Second)

		// Stop the progress bar if it's not rendering anymore
		for ipw.IsRenderInProgress() {
			if ipw.LengthActive() == 0 {
				ipw.Stop()
			}
			time.Sleep(time.Millisecond * 100)
		}
	} else {
		errCh <- fmt.Errorf("failed to get files count: %w", err)
	}

	return collectErrors(errCh)
}

func Analyze(idx *index.Index) error {
	var wg sync.WaitGroup

	// Create a channel to receive errors
	errCh := make(chan error, 1)

	// Create a progress bar
	apw := progressbar.NewProgressWriter()

	// Cleanup function
	defer func() {
		wg.Wait()
		apw.Stop()
		close(errCh)
	}()

	// Get the files count
	fc, err := idx.GetFilesCount()
	if err == nil {
		// Start the progress bar
		go apw.Render()

		// Add one to the wait group
		wg.Add(1)

		// Start the progress tracker
		go trackers.TrackComparatorProgress(apw, fc, &wg)

		go func() {
			if err := comparator.Compare(idx, &wg); err != nil {
				errCh <- fmt.Errorf("failed to compare: %w", err)
			}
		}()

		time.Sleep(time.Second)

		// Stop the progress bar if it's not rendering anymore
		for apw.IsRenderInProgress() {
			if apw.LengthActive() == 0 {
				apw.Stop()
			}
			time.Sleep(time.Millisecond * 100)
		}
	} else {
		errCh <- fmt.Errorf("failed to get files count: %w", err)
	}

	return collectErrors(errCh)
}

// Collect errors from the error channel
func collectErrors(errCh chan error) error {
	select {
	case err := <-errCh:
		return err
	default:
		return nil
	}
}
