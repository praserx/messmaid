package indexer

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/praserx/messmaid/pkg/index"
)

func TestProcessIndexUpdatesCurrentAndSnapshotMetadata(t *testing.T) {
	databaseIndex, err := index.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "photo.png")
	content := make([]byte, 300)
	for i := range content {
		content[i] = byte(i % 239)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	run, err := databaseIndex.StartScan([]string{filepath.Dir(path)})
	if err != nil {
		t.Fatal(err)
	}
	file := index.FileMetadata{ID: index.GetFileID(path), Path: path, MediaType: "image"}
	if err := databaseIndex.AddFile(file); err != nil {
		t.Fatal(err)
	}
	if err := databaseIndex.SaveScanFile(index.ScanFile{ScanID: run.ID, Path: path, FileID: file.ID, MediaType: "image"}); err != nil {
		t.Fatal(err)
	}

	if err := ProcessIndex(databaseIndex, run.ID, nil); err != nil {
		t.Fatal(err)
	}
	current, err := databaseIndex.GetFileByID(file.ID)
	if err != nil {
		t.Fatal(err)
	}
	observations, err := databaseIndex.GetScanFiles(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(observations) != 1 {
		t.Fatalf("got %d observations, want 1", len(observations))
	}
	if current.Hash == "" || observations[0].Hash != current.Hash {
		t.Fatalf("snapshot fingerprint %q does not match current fingerprint %q", observations[0].Hash, current.Hash)
	}
	if observations[0].Size != int64(len(content)) || observations[0].MediaType != "image" {
		t.Fatalf("unexpected snapshot metadata: %+v", observations[0])
	}
}

func TestProcessIndexUsesBoundedWorkersAndPersistsAllFiles(t *testing.T) {
	databaseIndex, err := index.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	run, err := databaseIndex.StartScan([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	const fileCount = 12
	metadata := make([]index.FileMetadata, fileCount)
	observations := make([]index.ScanFile, fileCount)
	for i := 0; i < fileCount; i++ {
		name := fmt.Sprintf("photo-%02d.png", i)
		path := filepath.Join(root, name)
		content := []byte(fmt.Sprintf("image fixture %d", i))
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		id := index.GetFileID(path)
		metadata[i] = index.FileMetadata{ID: id, Path: path, MediaType: "image"}
		observations[i] = index.ScanFile{ScanID: run.ID, Path: path, FileID: id, MediaType: "image"}
	}
	if err := databaseIndex.SaveFiles(metadata); err != nil {
		t.Fatal(err)
	}
	if err := databaseIndex.SaveScanFiles(observations); err != nil {
		t.Fatal(err)
	}

	if err := ProcessIndex(databaseIndex, run.ID, nil); err != nil {
		t.Fatal(err)
	}
	indexed, err := databaseIndex.GetFilesByIDs(func() []string {
		ids := make([]string, len(metadata))
		for i, file := range metadata {
			ids[i] = file.ID
		}
		return ids
	}())
	if err != nil {
		t.Fatal(err)
	}
	if len(indexed) != fileCount {
		t.Fatalf("got %d indexed files, want %d", len(indexed), fileCount)
	}
	for _, file := range indexed {
		if file.Hash == "" {
			t.Errorf("file %s has no sampled fingerprint", file.Path)
		}
	}
	snapshots, err := databaseIndex.GetScanFiles(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshots) != fileCount {
		t.Fatalf("got %d scan observations, want %d", len(snapshots), fileCount)
	}
	for _, snapshot := range snapshots {
		if snapshot.Hash == "" {
			t.Errorf("snapshot %s has no sampled fingerprint", snapshot.Path)
		}
	}
}

func TestIndexWorkerCountIsBoundedByFileCount(t *testing.T) {
	tests := []struct {
		fileCount int
		want      int
	}{
		{fileCount: 0, want: 0},
		{fileCount: 1, want: 1},
		{fileCount: 3, want: 3},
		{fileCount: maxIndexWorkers + 10, want: maxIndexWorkers},
	}
	for _, test := range tests {
		if got := indexWorkerCount(test.fileCount); got != test.want {
			t.Errorf("indexWorkerCount(%d) = %d, want %d", test.fileCount, got, test.want)
		}
	}
}

func TestUpdateFileMetadataKeepsSampledFingerprintBehavior(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.jpg")
	content := make([]byte, 400)
	for i := range content {
		content[i] = byte(i % 251)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}

	updated, err := updateFileMetadata(testImageFile(path))
	if err != nil {
		t.Fatal(err)
	}
	var sampled []byte
	sampled = append(sampled, content[:128]...)
	sampled = append(sampled, content[len(content)-129:len(content)-1]...)
	wantHashBytes := md5.Sum(sampled)
	wantHash := hex.EncodeToString(wantHashBytes[:])
	if updated.Hash != wantHash {
		t.Fatalf("fingerprint = %q, want %q", updated.Hash, wantHash)
	}

	oldHash := updated.Hash
	content[200] ^= 0xff
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	updated.Hash = oldHash
	updated, err = updateFileMetadata(updated)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Hash != oldHash {
		t.Fatalf("middle-only change altered sampled fingerprint: got %q, want %q", updated.Hash, oldHash)
	}

	content[0] ^= 0xff
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	updated, err = updateFileMetadata(updated)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Hash == oldHash {
		t.Fatal("change in sampled bytes did not alter fingerprint")
	}
}

func TestUpdateFileMetadataHandlesSmallFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "small.png")
	if err := os.WriteFile(path, []byte("tiny"), 0o600); err != nil {
		t.Fatal(err)
	}
	updated, err := updateFileMetadata(testImageFile(path))
	if err != nil {
		t.Fatal(err)
	}
	if updated.Hash == "" {
		t.Fatal("expected a sampled fingerprint for a small file")
	}
}

func testImageFile(path string) index.FileMetadata {
	return index.FileMetadata{ID: path, Path: path, MediaType: "image"}
}
