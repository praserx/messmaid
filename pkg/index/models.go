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

const SchemaVersion = 3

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
	ID string `gorm:"primaryKey"`
	// File path
	Path string `gorm:"unique"`
	// File name
	Name string
	// Sampled content fingerprint retained under the legacy Hash field name.
	Hash string
	// File size
	Size int64
	// File extension
	Extension string
	// Broad media category inferred from the file extension.
	MediaType string
	// Filesystem modification time observed by the scanner.
	ModifiedAt time.Time
	// Media file duration
	Duration float64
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
	ID              uint `gorm:"primaryKey;index:idx_scan_runs_by_status_id,priority:2,sort:desc"`
	StartedAt       time.Time
	LastHeartbeatAt time.Time `gorm:"index:idx_scan_runs_by_status_heartbeat,priority:2"`
	CompletedAt     *time.Time
	Status          ScanStatus `gorm:"index:idx_scan_runs_by_status_heartbeat,priority:1;index:idx_scan_runs_by_status_id,priority:1"`
	Error           string
}

// ScanRoot records a root directory included in a scan run.
type ScanRoot struct {
	ScanID uint   `gorm:"primaryKey"`
	Path   string `gorm:"primaryKey"`
}

// ScanFile is a per-run observation of a file at a path. Completed snapshots
// are retained for later comparisons.
type ScanFile struct {
	ScanID     uint   `gorm:"primaryKey;index:idx_scan_files_by_scan_file,priority:1"`
	Path       string `gorm:"primaryKey"`
	FileID     string `gorm:"index:idx_scan_files_by_scan_file,priority:2"`
	Name       string
	Hash       string // Sampled fingerprint of the first and last 128 bytes, not a full-content hash.
	Size       int64
	Extension  string
	MediaType  string
	Duration   float64
	ModifiedAt time.Time
}

// ScanFinding stores similarity results for one scan snapshot.
type ScanFinding struct {
	ScanID             uint   `gorm:"primaryKey;index:idx_scan_findings_by_scan_score,priority:1"`
	IDx                string `gorm:"primaryKey"`
	IDy                string `gorm:"primaryKey"`
	NameMatchScore     int
	SizeMatchScore     int
	DurationMatchScore int
	HashMatchScore     int
	Score              int `gorm:"index:idx_scan_findings_by_scan_score,priority:2,sort:desc"`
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
