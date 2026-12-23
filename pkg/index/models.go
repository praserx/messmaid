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

const SchemaVersion = 2

const ScanHeartbeatInterval = 20 * time.Second
const StaleScanTimeout = 2 * time.Minute

type ScanStatus string

const (
	ScanStatusRunning   ScanStatus = "running"
	ScanStatusCompleted ScanStatus = "completed"
	ScanStatusFailed    ScanStatus = "failed"
)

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
	// Sampled content fingerprint retained under the legacy Hash field name.
	Hash string
	// File size
	Size int64 `gorm:"index"`
	// File extension
	Extension string
	// Broad media category inferred from the file extension.
	MediaType string `gorm:"index"`
	// Filesystem modification time observed by the scanner.
	ModifiedAt time.Time `gorm:"index"`
	// Media file duration
	Duration float64 `gorm:"index"`
	// Creation time - automatically managed by GORM
	CreatedAt time.Time
	// Update time - automatically managed by GORM
	UpdatedAt time.Time
}

// SchemaMigration records an applied SQLite schema migration.
type SchemaMigration struct {
	Version   int `gorm:"primaryKey"`
	AppliedAt time.Time
}

// ScanRun is one completed or attempted directory scan. Failed runs are kept
// for diagnosis but cannot be used as a diff baseline.
type ScanRun struct {
	ID              uint      `gorm:"primaryKey"`
	StartedAt       time.Time `gorm:"index"`
	LastHeartbeatAt time.Time `gorm:"index"`
	CompletedAt     *time.Time
	Status          ScanStatus `gorm:"index"`
	Error           string
}

// ScanRoot records a root directory included in a scan run.
type ScanRoot struct {
	ScanID uint   `gorm:"primaryKey;index"`
	Path   string `gorm:"primaryKey"`
}

// ScanFile is a per-run observation of a file at a path. Completed snapshots
// are retained for later comparisons.
type ScanFile struct {
	ScanID     uint   `gorm:"primaryKey;index"`
	Path       string `gorm:"primaryKey;index"`
	FileID     string `gorm:"index"`
	Name       string
	Hash       string // Sampled fingerprint of the first and last 128 bytes, not a full-content hash.
	Size       int64
	Extension  string
	MediaType  string `gorm:"index"`
	Duration   float64
	ModifiedAt time.Time
}

// ScanFinding stores similarity results for one scan snapshot.
type ScanFinding struct {
	ScanID             uint   `gorm:"primaryKey;index"`
	IDx                string `gorm:"primaryKey"`
	IDy                string `gorm:"primaryKey"`
	NameMatchScore     int
	SizeMatchScore     int
	DurationMatchScore int
	HashMatchScore     int
	Score              int
}

type FileDiffKind string

const (
	FileDiffAdded   FileDiffKind = "added"
	FileDiffRemoved FileDiffKind = "removed"
	FileDiffChanged FileDiffKind = "changed"
)

// FileDiff describes the difference between two observations at the same path.
type FileDiff struct {
	Kind    FileDiffKind
	Path    string
	Before  *ScanFile
	After   *ScanFile
	Changes []string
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
