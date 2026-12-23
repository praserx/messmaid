package main

import (
	"testing"

	"github.com/praserx/messmaid/pkg/index"
)

func TestFormatDiffDetailsIncludesOldAndNewValues(t *testing.T) {
	diff := index.FileDiff{
		Kind:    index.FileDiffChanged,
		Before:  &index.ScanFile{Size: 100, Hash: "old"},
		After:   &index.ScanFile{Size: 200, Hash: "new"},
		Changes: []string{"size", "fingerprint"},
	}
	got := formatDiffDetails(diff)
	want := "size: 100 -> 200; fingerprint: old -> new"
	if got != want {
		t.Fatalf("formatDiffDetails() = %q, want %q", got, want)
	}
}

func TestFormatDiffDetailsForAddition(t *testing.T) {
	diff := index.FileDiff{Kind: index.FileDiffAdded, After: &index.ScanFile{Size: 42, MediaType: "image"}}
	if got, want := formatDiffDetails(diff), "size=42, type=image"; got != want {
		t.Fatalf("formatDiffDetails() = %q, want %q", got, want)
	}
}
