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

func TestScoreMeetsMinimumIsInclusive(t *testing.T) {
	if !scoreMeetsMinimum(6, 6) {
		t.Fatal("score at the threshold should be included")
	}
	if scoreMeetsMinimum(5, 6) {
		t.Fatal("score below the threshold should be excluded")
	}
	if !scoreMeetsMinimum(1, 0) {
		t.Fatal("zero threshold should include every stored non-zero finding")
	}
}

func TestValidateSimilarityScore(t *testing.T) {
	for _, score := range []int{0, 6, 12} {
		if err := validateSimilarityScore(score); err != nil {
			t.Errorf("validateSimilarityScore(%d) returned %v", score, err)
		}
	}
	for _, score := range []int{-1, 13} {
		if err := validateSimilarityScore(score); err == nil {
			t.Errorf("validateSimilarityScore(%d) should fail", score)
		}
	}
}
