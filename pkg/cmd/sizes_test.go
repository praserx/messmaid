package main

import "testing"

func TestParseMinimumSize(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  int64
	}{
		{name: "bare bytes", input: "123", want: 123},
		{name: "bytes suffix", input: "123B", want: 123},
		{name: "decimal gigabytes", input: "1GB", want: 1_000_000_000},
		{name: "binary gibibytes", input: "1GiB", want: 1 << 30},
		{name: "decimal fraction", input: "1.5GB", want: 1_500_000_000},
		{name: "fraction without leading zero", input: ".5GB", want: 500_000_000},
		{name: "round fractional byte up", input: "0.1B", want: 1},
		{name: "space before unit", input: "500 MiB", want: 500 * (1 << 20)},
		{name: "trim whitespace", input: " 2 MB ", want: 2_000_000},
		{name: "zero", input: "0B", want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseMinimumSize(tt.input)
			if err != nil {
				t.Fatalf("parseMinimumSize(%q) returned error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Errorf("parseMinimumSize(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseMinimumSizeRejectsInvalidValues(t *testing.T) {
	for _, input := range []string{"", "-1GB", "1.2.3GB", "1PB", "9223372036854775808B", "1e3B"} {
		t.Run(input, func(t *testing.T) {
			if _, err := parseMinimumSize(input); err == nil {
				t.Errorf("parseMinimumSize(%q) expected an error", input)
			}
		})
	}
}

func TestMatchMeetsMinimumSize(t *testing.T) {
	tests := []struct {
		name         string
		sizeX, sizeY int64
		minimum      int64
		want         bool
	}{
		{name: "both above", sizeX: 2_000, sizeY: 3_000, minimum: 1_000, want: true},
		{name: "inclusive boundary", sizeX: 1_000, sizeY: 1_000, minimum: 1_000, want: true},
		{name: "first below", sizeX: 999, sizeY: 2_000, minimum: 1_000, want: false},
		{name: "second below", sizeX: 2_000, sizeY: 999, minimum: 1_000, want: false},
		{name: "zero minimum", sizeX: 0, sizeY: 0, minimum: 0, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := matchMeetsMinimumSize(tt.sizeX, tt.sizeY, tt.minimum); got != tt.want {
				t.Errorf("matchMeetsMinimumSize(%d, %d, %d) = %t, want %t", tt.sizeX, tt.sizeY, tt.minimum, got, tt.want)
			}
		})
	}
}
