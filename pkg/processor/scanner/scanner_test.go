package scanner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/cespare/xxhash"
	"github.com/praserx/messmaid/pkg/console/progressbar"
	"github.com/praserx/messmaid/pkg/index"
)

func TestMediaTypeForPath(t *testing.T) {
	tests := []struct {
		path      string
		wantType  string
		wantMedia bool
	}{
		{path: "clip.MP4", wantType: "video", wantMedia: true},
		{path: "song.flac", wantType: "audio", wantMedia: true},
		{path: "photo.jpeg", wantType: "image", wantMedia: true},
		{path: "notes.txt", wantMedia: false},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			gotType, gotMedia := mediaTypeForPath(test.path)
			if gotType != test.wantType || gotMedia != test.wantMedia {
				t.Fatalf("mediaTypeForPath(%q) = (%q, %t), want (%q, %t)", test.path, gotType, gotMedia, test.wantType, test.wantMedia)
			}
		})
	}
}

func TestWalkStoresSnapshotObservation(t *testing.T) {
	databaseIndex, err := index.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	mediaPath := filepath.Join(root, "photo.JPG")
	if err := os.WriteFile(mediaPath, []byte("image fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	run, err := databaseIndex.StartScan([]string{root})
	if err != nil {
		t.Fatal(err)
	}

	previousIndex, previousScanID := idx, activeScanID
	idx, activeScanID = databaseIndex, run.ID
	previousPath, previousCount := GetCurrentPath(), GetProccessedCnt()
	status = progressbar.ProgressStatus{Mutex: sync.RWMutex{}}
	t.Cleanup(func() {
		idx, activeScanID = previousIndex, previousScanID
		status = progressbar.ProgressStatus{Mutex: sync.RWMutex{}, File: previousPath, Total: previousCount}
	})

	info, err := os.Stat(mediaPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := walk(mediaPath, info, nil); err != nil {
		t.Fatal(err)
	}

	files, err := databaseIndex.GetScanFiles(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("got %d observations, want 1", len(files))
	}
	if files[0].Path != mediaPath || files[0].MediaType != "image" || files[0].Size != int64(len("image fixture")) {
		t.Fatalf("unexpected observation: %+v", files[0])
	}
}

func TestScanWalksRootAndCapturesSupportedMedia(t *testing.T) {
	databaseIndex, err := index.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	mediaPath := filepath.Join(root, "photo.png")
	textPath := filepath.Join(root, "readme.txt")
	if err := os.WriteFile(mediaPath, []byte("image fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(textPath, []byte("not a media observation"), 0o600); err != nil {
		t.Fatal(err)
	}
	run, err := databaseIndex.StartScan([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	if err := Scan(databaseIndex, &wg, run.ID, []string{root}); err != nil {
		t.Fatal(err)
	}
	wg.Wait()

	files, err := databaseIndex.GetScanFiles(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != mediaPath {
		t.Fatalf("scan observations = %+v, want only %q", files, mediaPath)
	}
}

func TestScanSkipsSymlinkFilesAndDirectories(t *testing.T) {
	databaseIndex, err := index.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	if err := os.Mkdir(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	mediaPath := filepath.Join(realDir, "photo.jpg")
	if err := os.WriteFile(mediaPath, []byte("image fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(mediaPath, filepath.Join(root, "linked.jpg")); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if err := os.Symlink(realDir, filepath.Join(root, "linked-dir")); err != nil {
		t.Skipf("directory symlink creation unavailable: %v", err)
	}
	run, err := databaseIndex.StartScan([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	if err := Scan(databaseIndex, nil, run.ID, []string{root}); err != nil {
		t.Fatal(err)
	}
	files, err := databaseIndex.GetScanFiles(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != mediaPath {
		t.Fatalf("scan observations = %+v, want only %q", files, mediaPath)
	}
}

func TestScanContextStopsWhenCanceled(t *testing.T) {
	databaseIndex, err := index.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	run, err := databaseIndex.StartScan(nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = ScanContext(ctx, databaseIndex, nil, run.ID, []string{"/not-walked"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ScanContext() error = %v, want context.Canceled", err)
	}
}

func TestScanReusesLegacyRelativePathRecord(t *testing.T) {
	databaseIndex, err := index.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	mediaPath := filepath.Join(root, "legacy.png")
	if err := os.WriteFile(mediaPath, []byte("image fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	legacyPath, err := filepath.Rel(workingDirectory, mediaPath)
	if err != nil {
		t.Fatal(err)
	}
	legacyID := strconv.FormatUint(xxhash.Sum64String(legacyPath), 10)
	if err := databaseIndex.AddFile(index.FileMetadata{ID: legacyID, Path: legacyPath, Hash: "legacy-fingerprint"}); err != nil {
		t.Fatal(err)
	}
	run, err := databaseIndex.StartScan([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	if err := Scan(databaseIndex, nil, run.ID, []string{root}); err != nil {
		t.Fatal(err)
	}

	files, err := databaseIndex.GetScanFiles(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].FileID != legacyID {
		t.Fatalf("scan observation = %+v, want legacy ID %q", files, legacyID)
	}
	indexedFiles, err := databaseIndex.GetAllFiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(indexedFiles) != 1 || indexedFiles[0].Path != mediaPath {
		t.Fatalf("indexed files = %+v, want one absolute-path record", indexedFiles)
	}
}

func TestWalkReturnsTraversalError(t *testing.T) {
	wantErr := errors.New("walk error")
	if err := walk("ignored.mp4", nil, wantErr); !errors.Is(err, wantErr) {
		t.Fatalf("walk() error = %v, want %v", err, wantErr)
	}
}
