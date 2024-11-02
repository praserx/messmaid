package index

import (
	"time"
)

const MatchNone = 0
const MatchLow = 1
const MatchHigh = 2
const MatchExact = 3

const StateInitial = 0
const StateScanned = 1

const SchemaVersion = 1

type Schema struct {
	// Schema version
	Version int
	// Index state
	State int
}

type FileMetadata struct {
	// File unique hash identification based on path
	ID string `gorm:"primaryKey;unique;index"`
	// File path
	Path string `gorm:"unique"`
	// File name
	Name string `gorm:"index"`
	// File hash
	Hash string
	// File size
	Size int64 `gorm:"index"`
	// File extension
	Extension string
	// Media file duration
	Duration float64 `gorm:"index"`
	// Creation time - automatically managed by GORM
	CreatedAt time.Time
	// Update time - automatically managed by GORM
	UpdatedAt time.Time
}

type SimilarityFinding struct {
	// Identification of file X
	IDx string `gorm:"primaryKey"`
	// Identification of file y
	IDy string `gorm:"primaryKey"`
	// Name match score
	NameMatchScore int
	// Size match score
	SizeMatchScore int
	// Duration match score
	DurationMatchScore int
	// Hash match score
	HashMatchScore int
	// Finding total match score (sum of all previous metrics)
	Score int
}
