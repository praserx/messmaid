package main

import (
	"fmt"
	"math/big"
	"strings"
)

// parseMinimumSize converts a human-readable byte size such as "1GB" or
// "500MiB" to an inclusive minimum size in bytes. Bare numbers mean bytes.
func parseMinimumSize(input string) (int64, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return 0, fmt.Errorf("size cannot be empty")
	}

	numericEnd := 0
	dotSeen := false
	for numericEnd < len(input) {
		ch := input[numericEnd]
		switch {
		case ch >= '0' && ch <= '9':
			numericEnd++
		case ch == '.' && !dotSeen:
			dotSeen = true
			numericEnd++
		default:
			goto parsedNumber
		}
	}

parsedNumber:
	numberText := input[:numericEnd]
	unit := strings.ToUpper(strings.TrimSpace(input[numericEnd:]))
	if numberText == "" || numberText == "." {
		return 0, fmt.Errorf("expected a non-negative number followed by a size unit")
	}

	value, ok := new(big.Rat).SetString(numberText)
	if !ok {
		return 0, fmt.Errorf("invalid numeric size %q", numberText)
	}
	if value.Sign() < 0 {
		return 0, fmt.Errorf("size cannot be negative")
	}

	unitMultipliers := map[string]int64{
		"": 1, "B": 1,
		"KB": 1_000, "MB": 1_000_000, "GB": 1_000_000_000, "TB": 1_000_000_000_000,
		"KIB": 1 << 10, "MIB": 1 << 20, "GIB": 1 << 30, "TIB": 1 << 40,
	}
	multiplier, exists := unitMultipliers[unit]
	if !exists {
		return 0, fmt.Errorf("unsupported size unit %q", unit)
	}

	value.Mul(value, new(big.Rat).SetInt64(multiplier))
	// A fractional byte still requires a file at least as large as the given
	// threshold, so round the required byte count up.
	quotient, remainder := new(big.Int).QuoRem(value.Num(), value.Denom(), new(big.Int))
	if remainder.Sign() > 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	if !quotient.IsInt64() {
		return 0, fmt.Errorf("size is too large")
	}
	return quotient.Int64(), nil
}

// matchMeetsMinimumSize reports whether both files in a match meet the
// inclusive minimum byte size.
func matchMeetsMinimumSize(sizeX, sizeY, minimum int64) bool {
	return sizeX >= minimum && sizeY >= minimum
}
