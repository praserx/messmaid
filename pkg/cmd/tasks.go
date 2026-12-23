package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/jedib0t/go-pretty/v6/progress"
	"github.com/praserx/messmaid/pkg/console/progressbar"
	"github.com/praserx/messmaid/pkg/index"
	"github.com/praserx/messmaid/pkg/processor/comparator"
	"github.com/praserx/messmaid/pkg/processor/indexer"
	"github.com/praserx/messmaid/pkg/processor/scanner"
)

// Scan walks the requested roots, indexes and compares their media files, and
// records per-stage timings for the completed scan.
func Scan(idx *index.Index, paths []string) (uint, error) {
	return ScanContext(context.Background(), idx, paths)
}

// ScanContext records one run and propagates cancellation through all stages.
// A scan is failed, never completed, when traversal or processing is canceled.
func ScanContext(ctx context.Context, idx *index.Index, paths []string) (uint, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	run, err := idx.StartScan(paths)
	if err != nil {
		return 0, err
	}
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	heartbeatStop := make(chan struct{})
	heartbeatDone := make(chan struct{})
	heartbeatErr := make(chan error, 1)
	go func() {
		defer close(heartbeatDone)
		ticker := time.NewTicker(index.ScanHeartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-heartbeatStop:
				return
			case <-ticker.C:
				if err := idx.HeartbeatScan(run.ID); err != nil {
					heartbeatErr <- err
					cancelRun()
					return
				}
			}
		}
	}()
	heartbeatStopped := false
	stopHeartbeat := func() {
		if heartbeatStopped {
			return
		}
		close(heartbeatStop)
		<-heartbeatDone
		heartbeatStopped = true
	}
	fail := func(cause error) (uint, error) {
		stopHeartbeat()
		select {
		case heartbeatFailure := <-heartbeatErr:
			cause = fmt.Errorf("scan heartbeat failed: %w", heartbeatFailure)
		default:
		}
		if err := idx.FailScan(run.ID, cause); err != nil {
			return run.ID, fmt.Errorf("%w; also failed to mark scan %d as failed: %v", cause, run.ID, err)
		}
		return run.ID, cause
	}

	started := time.Now()
	if err := scanDirectories(runCtx, idx, run.ID, paths); err != nil {
		return fail(err)
	}
	walkDuration := time.Since(started)

	started = time.Now()
	if err := IndexContext(runCtx, idx, run.ID); err != nil {
		return fail(err)
	}
	indexDuration := time.Since(started)

	started = time.Now()
	if err := AnalyzeContext(runCtx, idx, run.ID); err != nil {
		return fail(err)
	}
	compareDuration := time.Since(started)
	stopHeartbeat()
	select {
	case heartbeatFailure := <-heartbeatErr:
		return fail(fmt.Errorf("scan heartbeat failed: %w", heartbeatFailure))
	default:
	}
	if err := runCtx.Err(); err != nil {
		return fail(err)
	}
	if err := idx.CompleteScan(run.ID); err != nil {
		return fail(err)
	}
	fmt.Printf(
		"Scan %d timings: walk=%s index=%s compare=%s files=%d candidate-checks=%d\n",
		run.ID,
		walkDuration.Round(time.Millisecond),
		indexDuration.Round(time.Millisecond),
		compareDuration.Round(time.Millisecond),
		indexer.GetProccessedCnt(),
		comparator.GetProccessedCnt(),
	)
	return run.ID, nil
}

func scanDirectories(ctx context.Context, idx *index.Index, scanID uint, paths []string) error {
	return runProgressStage(
		"Scanning directories",
		0,
		scanner.GetProccessedCnt,
		scanner.GetCurrentPath,
		func() error {
			if err := scanner.ScanContext(ctx, idx, nil, scanID, paths); err != nil {
				return fmt.Errorf("failed to scan: %w", err)
			}
			return nil
		},
	)
}

// Index refreshes filesystem metadata and sampled fingerprints for a scan's files.
func Index(idx *index.Index, scanID uint) error {
	return IndexContext(context.Background(), idx, scanID)
}

func IndexContext(ctx context.Context, idx *index.Index, scanID uint) error {
	fc, err := idx.GetScanFilesCount(scanID)
	if err != nil {
		return fmt.Errorf("failed to get files count: %w", err)
	}

	return runProgressStage(
		"Creating index",
		fc,
		indexer.GetProccessedCnt,
		indexer.GetCurrentPath,
		func() error {
			if err := indexer.ProcessIndexContext(ctx, idx, scanID, nil); err != nil {
				return fmt.Errorf("failed to index: %w", err)
			}
			return nil
		},
	)
}

func Analyze(idx *index.Index, scanID uint) error {
	return AnalyzeContext(context.Background(), idx, scanID)
}

func AnalyzeContext(ctx context.Context, idx *index.Index, scanID uint) error {
	return runProgressStage(
		"Comparing records",
		0,
		comparator.GetProccessedCnt,
		comparator.GetCurrentPath,
		func() error {
			if err := comparator.CompareContext(ctx, idx, scanID, nil); err != nil {
				return fmt.Errorf("failed to compare: %w", err)
			}
			return nil
		},
	)
}

func runProgressStage(message string, total int64, processedCount func() int64, currentPath func() string, work func() error) error {
	return runProgressStageWithWriter(progressbar.NewProgressWriter(), os.Stdout, message, total, processedCount, currentPath, work)
}

func runProgressStageWithWriter(pw progress.Writer, output io.Writer, message string, total int64, processedCount func() int64, currentPath func() string, work func() error) error {
	workDone := make(chan error, 1)
	go func() {
		workDone <- work()
	}()

	// Avoid rendering a progress bar for stages that finish quickly. This keeps
	// the common case free of UI startup and shutdown delays.
	timer := time.NewTimer(100 * time.Millisecond)
	select {
	case err := <-workDone:
		timer.Stop()
		return err
	case <-timer.C:
	}

	tracker := &progress.Tracker{Message: message, Total: total, Units: progress.UnitsDefault}
	pw.AppendTracker(tracker)
	tracker.Start()

	renderReady := make(chan struct{})
	pw.SetOutputWriter(&renderReadyWriter{writer: output, ready: renderReady})
	renderDone := make(chan struct{})
	go func() {
		defer close(renderDone)
		pw.Render()
	}()

	var workErr error
	workFinished := false
	for {
		select {
		case workErr = <-workDone:
			workFinished = true
		case <-renderReady:
			goto renderStarted
		case <-renderDone:
			if !workFinished {
				workErr = <-workDone
			}
			return workErr
		}
		if workFinished {
			select {
			case <-renderReady:
				goto renderStarted
			case <-renderDone:
				return workErr
			}
		}
	}

renderStarted:
	if workFinished {
		return finishProgressStage(pw, renderDone, tracker, processedCount(), workErr)
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-workDone:
			return finishProgressStage(pw, renderDone, tracker, processedCount(), err)
		case <-ticker.C:
			tracker.SetValue(processedCount())
			if path := currentPath(); path != "" {
				pw.SetPinnedMessages(fmt.Sprintf(">> %s", path))
			} else {
				pw.SetPinnedMessages()
			}
		}
	}
}

func finishProgressStage(pw progress.Writer, renderDone <-chan struct{}, tracker *progress.Tracker, processed int64, workErr error) error {
	tracker.SetValue(processed)
	if workErr != nil {
		tracker.MarkAsErrored()
	} else {
		tracker.MarkAsDone()
	}
	pw.SetPinnedMessages()
	pw.Stop()
	<-renderDone
	return workErr
}

type renderReadyWriter struct {
	writer io.Writer
	ready  chan struct{}
	once   sync.Once
}

func (w *renderReadyWriter) Write(data []byte) (int, error) {
	n, err := w.writer.Write(data)
	w.once.Do(func() { close(w.ready) })
	return n, err
}
