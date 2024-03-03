package index

import (
	"time"
)

const RATENONE = 0
const RATELOW = 1
const RATEHIGH = 2
const RATEEXACT = 3

const STATEINTIAL = 0
const STATESCANNED = 1

const SchemaVersion = 1

type Schema struct {
	// Schema version
	Version int
	// Index state
	State int
}

type Record struct {
	// File unique hash identification based on path
	ID string `gorm:"primaryKey;unique;index"`
	// File path
	Path string `gorm:"unique"`
	// File name
	Name string `gorm:"index"`
	// File size
	Size int64 `gorm:"index"`
	// File extension
	Extension string
	// Media file duration
	Duration float64 `gorm:"index"`
	// File hash
	Hash string
	// Creation time - automatically managed by GORM
	CreatedAt time.Time
	// Update time - automatically managed by GORM
	UpdatedAt time.Time
}

type SimilarityIndex struct {
	// Identification of file X
	IDx string `gorm:"primaryKey"`
	// Identification of file y
	IDy string `gorm:"primaryKey"`
	// Name match rate
	NameMatch int
	// Size match rate
	SizeMatch int
	// Duration match rate
	DurationMatch int
	// Hash match
	HashMatch int
	// Finding total match rate (sum of all previous metrics)
	Rate int
}
