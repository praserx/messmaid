package comparator

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/praserx/messmaid/pkg/index"
)

func TestCompareStoresFindingsForOneScan(t *testing.T) {
	idx, err := index.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	run, err := idx.StartScan(nil)
	if err != nil {
		t.Fatal(err)
	}
	files := []index.ScanFile{
		{ScanID: run.ID, FileID: "first", Path: "/library/a.mp3", Name: "same.mp3", Size: 100, MediaType: "audio", Duration: 12, Hash: "sample"},
		{ScanID: run.ID, FileID: "second", Path: "/library/b.mp3", Name: "same.mp3", Size: 100, MediaType: "audio", Duration: 12, Hash: "sample"},
	}
	for _, file := range files {
		if err := idx.SaveScanFile(file); err != nil {
			t.Fatal(err)
		}
	}

	if err := Compare(idx, run.ID, nil); err != nil {
		t.Fatal(err)
	}
	findings, err := idx.ListScanFindings(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 {
		t.Fatalf("got %d findings, want 1", len(findings))
	}
	if findings[0].IDx != "first" || findings[0].IDy != "second" || findings[0].Score != 12 {
		t.Fatalf("unexpected finding: %+v", findings[0])
	}
}

func TestCompareMatchesBruteForceNonzeroFindings(t *testing.T) {
	idx, err := index.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	run, err := idx.StartScan(nil)
	if err != nil {
		t.Fatal(err)
	}
	files := []index.ScanFile{
		{ScanID: run.ID, FileID: "image-01", Path: "/library/image-01", Name: "same-name.jpg", Size: 100, MediaType: "image", Hash: "hash-01"},
		{ScanID: run.ID, FileID: "image-02", Path: "/library/image-02", Name: "same-name.jpg", Size: 500, MediaType: "image", Hash: "hash-02"},
		{ScanID: run.ID, FileID: "image-03", Path: "/library/image-03", Name: "same-size.jpg", Size: 100, MediaType: "image", Hash: "hash-03"},
		{ScanID: run.ID, FileID: "image-04", Path: "/library/image-04", Name: "same-hash.jpg", Size: 500, MediaType: "image", Hash: "hash-03"},
		{ScanID: run.ID, FileID: "image-05", Path: "/library/image-05", Name: "size-near.jpg", Size: 105, MediaType: "image", Hash: "hash-05"},
		{ScanID: run.ID, FileID: "image-06", Path: "/library/image-06", Name: "size-far.jpg", Size: 150, MediaType: "image", Hash: "hash-06"},
		{ScanID: run.ID, FileID: "image-07", Path: "/library/image-07", Name: "size-boundary-a.jpg", Size: 900, MediaType: "image", Hash: "hash-07"},
		{ScanID: run.ID, FileID: "image-08", Path: "/library/image-08", Name: "size-boundary-b.jpg", Size: 910, MediaType: "image", Hash: "hash-08"},
		{ScanID: run.ID, FileID: "audio-01", Path: "/library/audio-01", Name: "track-01.mp3", Size: 1000, MediaType: "audio", Duration: 10, Hash: "audio-hash-01"},
		{ScanID: run.ID, FileID: "audio-02", Path: "/library/audio-02", Name: "track-02.mp3", Size: 2000, MediaType: "audio", Duration: 10.25, Hash: "audio-hash-02"},
		{ScanID: run.ID, FileID: "audio-03", Path: "/library/audio-03", Name: "track-03.mp3", Size: 3000, MediaType: "audio", Duration: 10.5, Hash: "audio-hash-03"},
		{ScanID: run.ID, FileID: "audio-04", Path: "/library/audio-04", Name: "track-04.mp3", Size: 5000, MediaType: "audio", Duration: 13, Hash: "audio-hash-04"},
		{ScanID: run.ID, FileID: "video-01", Path: "/library/video-01", Name: "same-name.jpg", Size: 100, MediaType: "video", Duration: 10, Hash: "video-hash"},
	}
	for _, file := range files {
		if err := idx.SaveScanFile(file); err != nil {
			t.Fatal(err)
		}
	}

	if err := Compare(idx, run.ID, nil); err != nil {
		t.Fatal(err)
	}
	actual, err := idx.ListScanFindings(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	actualByPair := make(map[[2]string]index.ScanFinding, len(actual))
	for _, finding := range actual {
		actualByPair[[2]string{finding.IDx, finding.IDy}] = finding
		if finding.Score == 0 {
			t.Fatalf("stored zero-score finding: %+v", finding)
		}
	}

	expected := make(map[[2]string]index.ScanFinding)
	for first := range files {
		for second := first + 1; second < len(files); second++ {
			if files[first].MediaType != files[second].MediaType {
				continue
			}
			finding := compareFiles(run.ID, files[first], files[second])
			if finding.Score > 0 {
				expected[[2]string{finding.IDx, finding.IDy}] = finding
			}
		}
	}
	if len(actualByPair) != len(expected) {
		t.Fatalf("got %d findings, want %d", len(actualByPair), len(expected))
	}
	for pair, want := range expected {
		got, exists := actualByPair[pair]
		if !exists {
			t.Errorf("missing nonzero finding for pair %v", pair)
			continue
		}
		if got != want {
			t.Errorf("finding for pair %v = %+v, want %+v", pair, got, want)
		}
	}
	if finding, exists := actualByPair[[2]string{"image-07", "image-08"}]; !exists || finding.SizeMatchScore != index.MatchHigh {
		t.Fatalf("files exactly 10 bytes apart should receive the high size score: %+v, exists=%t", finding, exists)
	}
	if finding, exists := actualByPair[[2]string{"audio-01", "audio-03"}]; !exists || finding.DurationMatchScore != index.MatchHigh {
		t.Fatalf("files exactly 0.5 seconds apart should receive the high duration score: %+v, exists=%t", finding, exists)
	}
}

func TestCompareSkipsMixedTypesAndDoesNotScoreImageDuration(t *testing.T) {
	idx, err := index.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	run, err := idx.StartScan(nil)
	if err != nil {
		t.Fatal(err)
	}
	files := []index.ScanFile{
		{ScanID: run.ID, FileID: "image-a", Path: "/library/a.jpg", Name: "same.jpg", Size: 100, MediaType: "image", Hash: "same"},
		{ScanID: run.ID, FileID: "image-b", Path: "/library/b.jpg", Name: "same.jpg", Size: 100, MediaType: "image", Hash: "same"},
		{ScanID: run.ID, FileID: "audio", Path: "/library/a.mp3", Name: "same.jpg", Size: 100, MediaType: "audio", Hash: "same"},
	}
	for _, file := range files {
		if err := idx.SaveScanFile(file); err != nil {
			t.Fatal(err)
		}
	}
	if err := Compare(idx, run.ID, nil); err != nil {
		t.Fatal(err)
	}
	findings, err := idx.ListScanFindings(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 {
		t.Fatalf("got %d findings, want 1 same-type image pair", len(findings))
	}
	if findings[0].DurationMatchScore != index.MatchNone {
		t.Fatalf("image duration score = %d, want MatchNone", findings[0].DurationMatchScore)
	}
}

func TestCompareDoesNotTreatMissingFingerprintsAsEqual(t *testing.T) {
	idx, err := index.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	run, err := idx.StartScan(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []index.ScanFile{
		{ScanID: run.ID, FileID: "image-a", Path: "/library/a.jpg", Name: "a.jpg", Size: 100, MediaType: "image"},
		{ScanID: run.ID, FileID: "image-b", Path: "/library/b.jpg", Name: "b.jpg", Size: 100, MediaType: "image"},
	} {
		if err := idx.SaveScanFile(file); err != nil {
			t.Fatal(err)
		}
	}
	if err := Compare(idx, run.ID, nil); err != nil {
		t.Fatal(err)
	}
	findings, err := idx.ListScanFindings(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 {
		t.Fatalf("got %d findings for equal-sized files, want one size-only finding", len(findings))
	}
	if findings[0].HashMatchScore != index.MatchNone || findings[0].Score != index.MatchExact {
		t.Fatalf("missing fingerprints should not match; got %+v", findings[0])
	}
}

func TestCompareDoesNotMatchMissingNamesOrDurations(t *testing.T) {
	left := index.ScanFile{FileID: "left", MediaType: "audio", Size: 100}
	right := index.ScanFile{FileID: "right", MediaType: "audio", Size: 500}
	finding := compareFiles(1, left, right)
	if finding.NameMatchScore != index.MatchNone || finding.DurationMatchScore != index.MatchNone || finding.HashMatchScore != index.MatchNone || finding.Score != 0 {
		t.Fatalf("missing attributes should not score as matches: %+v", finding)
	}
}

func TestCandidatePairsContextReturnsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := forEachCandidatePair(ctx, []index.ScanFile{{FileID: "one"}}, func(filePair) error {
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("forEachCandidatePair() error = %v, want context.Canceled", err)
	}
}

func TestCandidatePairsAreBoundedForDenseGroups(t *testing.T) {
	const fileCount = 5000
	files := make([]index.ScanFile, fileCount)
	for i := range files {
		files[i] = index.ScanFile{
			FileID:    fmt.Sprintf("file-%05d", i),
			Name:      "same-name.jpg",
			Hash:      "same-fingerprint",
			Size:      1024,
			MediaType: "image",
		}
	}
	pairCount := 0
	if err := forEachCandidatePair(context.Background(), files, func(filePair) error {
		pairCount++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	maxPairs := fileCount * candidateWindowSize * 3
	if pairCount == 0 || pairCount > maxPairs {
		t.Fatalf("generated %d candidates, want 1..%d for a dense group", pairCount, maxPairs)
	}
	if pairCount >= fileCount*(fileCount-1)/2 {
		t.Fatalf("generated %d candidates, want sub-quadratic work", pairCount)
	}
}

func BenchmarkCandidateGenerationSparse(b *testing.B) {
	files := makeSparseComparisonFiles(3000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pairCount := 0
		if err := forEachCandidatePair(context.Background(), files, func(filePair) error {
			pairCount++
			return nil
		}); err != nil {
			b.Fatal(err)
		}
		if pairCount != 0 {
			b.Fatalf("got %d candidates for a sparse fixture, want 0", pairCount)
		}
	}
}

func BenchmarkBruteForceComparisonSparse(b *testing.B) {
	files := makeSparseComparisonFiles(3000)
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		matches := 0
		for first := range files {
			for second := first + 1; second < len(files); second++ {
				finding := compareFiles(1, files[first], files[second])
				if finding.Score > 0 {
					matches++
				}
			}
		}
		if matches != 0 {
			b.Fatalf("got %d matches for a sparse fixture, want 0", matches)
		}
	}
}

func makeSparseComparisonFiles(count int) []index.ScanFile {
	files := make([]index.ScanFile, count)
	for i := range files {
		files[i] = index.ScanFile{
			FileID:    fmt.Sprintf("file-%08d", i),
			Path:      fmt.Sprintf("/library/file-%08d.jpg", i),
			Name:      fmt.Sprintf("file-%08d.jpg", i),
			Hash:      fmt.Sprintf("fingerprint-%08d", i),
			Size:      int64(i * 1000),
			MediaType: "image",
		}
	}
	return files
}
