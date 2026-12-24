package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/praserx/messmaid/pkg/index"
)

func TestShellQuoteBuildsSafePOSIXArgument(t *testing.T) {
	got := shellQuote("/media/family album/o'hare.jpg")
	want := "'/media/family album/o'\\''hare.jpg'"
	if got != want {
		t.Fatalf("shellQuote() = %q, want %q", got, want)
	}
}

func TestBuildAndWriteHTMLReport(t *testing.T) {
	idx, err := index.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = idx.Close() })

	run, err := idx.StartScan([]string{t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	first := index.ScanFile{ScanID: run.ID, FileID: "first", Path: "/photos/<img src=x onerror=alert(1)>'one.jpg", Size: 1_000_000}
	second := index.ScanFile{ScanID: run.ID, FileID: "second", Path: "/photos/second.jpg", Size: 900_000}
	third := index.ScanFile{ScanID: run.ID, FileID: "third", Path: "/photos/third.jpg", Size: 4_000}
	fourth := index.ScanFile{ScanID: run.ID, FileID: "fourth", Path: "/photos/largest.jpg", Size: 3_000_000}
	fifth := index.ScanFile{ScanID: run.ID, FileID: "fifth", Path: "/photos/next-largest.jpg", Size: 2_000_000}
	for _, file := range []index.ScanFile{first, second, third, fourth, fifth} {
		if err := idx.SaveScanFile(file); err != nil {
			t.Fatal(err)
		}
	}
	if err := idx.AddScanFindings([]index.ScanFinding{
		{ScanID: run.ID, IDx: first.FileID, IDy: second.FileID, Score: 9, NameMatchScore: 3, HashMatchScore: 3},
		{ScanID: run.ID, IDx: second.FileID, IDy: third.FileID, Score: 5},
		{ScanID: run.ID, IDx: fourth.FileID, IDy: fifth.FileID, Score: 7},
	}); err != nil {
		t.Fatal(err)
	}
	if err := idx.CompleteScan(run.ID); err != nil {
		t.Fatal(err)
	}

	report, err := buildReportData(idx, 6, 10_000)
	if err != nil {
		t.Fatal(err)
	}
	if report.FindingCount != 2 || report.AffectedFileCount != 4 || report.PotentialReclaimBytes != 2_900_000 {
		t.Fatalf("unexpected report summary: findings=%d files=%d potential=%d", report.FindingCount, report.AffectedFileCount, report.PotentialReclaimBytes)
	}
	if report.ScoreBins[8].Count != 1 {
		t.Fatalf("score 9 count = %d, want 1", report.ScoreBins[8].Count)
	}
	if len(report.CandidateFiles) != 4 || report.CandidateFiles[0].Size != fourth.Size || report.CandidateFiles[2].Size != first.Size || report.CandidateFiles[3].Size != second.Size {
		t.Fatalf("candidate files were not sorted largest first: %#v", report.CandidateFiles)
	}
	if len(report.Groups) != 2 || report.Groups[0].LargestFile.Path != fourth.Path || report.Groups[1].LargestFile.Path != first.Path {
		t.Fatalf("match groups were not sorted and separated by component: %#v", report.Groups)
	}
	if len(report.Groups[1].Files) != 2 || len(report.Groups[1].Matches) != 1 || report.CandidateFiles[2].GroupNumber != report.CandidateFiles[3].GroupNumber {
		t.Fatalf("filtered group does not include its two files and pair: %#v", report.Groups[1])
	}
	wantCommand := "rm -i -- " + shellQuote(first.Path)
	if report.Findings[0].First.RemoveCommand != wantCommand {
		t.Fatalf("remove command = %q, want %q", report.Findings[0].First.RemoveCommand, wantCommand)
	}

	allReport, err := buildReportData(idx, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(allReport.CandidateFiles) != 5 {
		t.Fatalf("candidate file count = %d, want 5", len(allReport.CandidateFiles))
	}
	if allReport.CandidateFiles[3].Path != second.Path || allReport.CandidateFiles[3].FindingCount != 2 || allReport.CandidateFiles[3].BestScore != 9 {
		t.Fatalf("shared candidate was not aggregated correctly: %#v", allReport.CandidateFiles[3])
	}
	if len(allReport.Groups) != 2 || len(allReport.Groups[1].Files) != 3 || len(allReport.Groups[1].Matches) != 2 || allReport.Groups[1].SpaceBeyondLargestBytes != 904_000 {
		t.Fatalf("transitive group was not built correctly: %#v", allReport.Groups[1])
	}

	outputPath := filepath.Join(t.TempDir(), "report.html")
	if err := writeHTMLReport(outputPath, report); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	html := string(contents)
	for _, want := range []string{"MessMaid findings", "Similarity score distribution", "Connected match groups", "Group 1", "Exact matched pairs", "Files to review", "Minimum size", "Maximum size", "All sizes", "Largest first", "Smallest first", "Copy rm command", "rm -i --", "Score 9", "Potential space in smaller files"} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML report does not contain %q", want)
		}
	}
	if strings.Contains(html, "<img src=x") || !strings.Contains(html, "&lt;img src=x") {
		t.Fatal("file path was not escaped in the generated HTML")
	}
}

func TestSamePathOrFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.sqlite")
	if !samePathOrFile(path, filepath.Join(filepath.Dir(path), ".", filepath.Base(path))) {
		t.Fatal("equivalent paths should be treated as the same file")
	}
	if samePathOrFile(path, path+".html") {
		t.Fatal("different paths should not be treated as the same file")
	}
}
