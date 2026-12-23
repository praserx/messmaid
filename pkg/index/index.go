package index

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

type Index struct {
	DB *gorm.DB
}

// Close releases the underlying SQLite connection pool.
func (i *Index) Close() error {
	if i == nil || i.DB == nil {
		return nil
	}
	db, err := i.DB.DB()
	if err != nil {
		return fmt.Errorf("failed to access SQLite connection: %w", err)
	}
	if err := db.Close(); err != nil {
		return fmt.Errorf("failed to close SQLite index: %w", err)
	}
	return nil
}

// New creates a new Index instance and initializes the database.
func New(indexPath string) (*Index, error) {
	config := gorm.Config{Logger: logger.Default.LogMode(logger.Silent)}

	db, err := gorm.Open(sqlite.Open(sqliteDataSource(indexPath)), &config)
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to access SQLite connection pool: %w", err)
	}
	// Scans save files from concurrent workers, while heartbeat updates may also
	// write. SQLite permits one writer, so serialize this process's connections.
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)

	if err := db.AutoMigrate(&SchemaMigration{}); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("failed to initialize migration table: %w", err)
	}
	if err := applyMigrations(db); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("failed to migrate index: %w", err)
	}

	return &Index{
		DB: db,
	}, nil
}

func sqliteDataSource(indexPath string) string {
	separator := "?"
	if strings.Contains(indexPath, "?") {
		separator = "&"
	}
	return indexPath + separator + "cache=shared&_busy_timeout=5000&_txlock=immediate"
}

type migration struct {
	version int
	apply   func(*gorm.DB) error
}

var migrations = []migration{{
	version: 1,
	apply: func(db *gorm.DB) error {
		return db.AutoMigrate(
			&Schema{},
			&FileMetadata{},
			&SimilarityFinding{},
			&ScanRun{},
			&ScanRoot{},
			&ScanFile{},
			&ScanFinding{},
		)
	},
}, {
	version: 2,
	apply: func(db *gorm.DB) error {
		return db.AutoMigrate(&ScanRun{})
	},
}, {
	version: 3,
	apply:   applyQueryIndexMigration,
}}

func applyQueryIndexMigration(db *gorm.DB) error {
	if err := db.AutoMigrate(&FileMetadata{}, &ScanRun{}, &ScanRoot{}, &ScanFile{}, &ScanFinding{}); err != nil {
		return err
	}
	for _, obsolete := range []string{
		"idx_file_metadata_id",
		"idx_file_metadata_name",
		"idx_file_metadata_size",
		"idx_file_metadata_media_type",
		"idx_file_metadata_modified_at",
		"idx_file_metadata_duration",
		"idx_scan_runs_started_at",
		"idx_scan_runs_last_heartbeat_at",
		"idx_scan_runs_status",
		"idx_scan_roots_scan_id",
		"idx_scan_roots_path",
		"idx_scan_files_scan_id",
		"idx_scan_files_path",
		"idx_scan_files_file_id",
		"idx_scan_files_media_type",
		"idx_scan_findings_scan_id",
	} {
		if err := db.Exec("DROP INDEX IF EXISTS `" + obsolete + "`").Error; err != nil {
			return fmt.Errorf("failed to remove obsolete index %s: %w", obsolete, err)
		}
	}
	return nil
}

func applyMigrations(db *gorm.DB) error {
	var current SchemaMigration
	result := db.Order("version DESC").First(&current)
	if result.Error != nil && !errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return result.Error
	}
	if len(migrations) > 0 && current.Version > migrations[len(migrations)-1].version {
		return fmt.Errorf("index schema version %d is newer than supported version %d", current.Version, migrations[len(migrations)-1].version)
	}

	for _, next := range migrations {
		if next.version <= current.Version {
			continue
		}
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := next.apply(tx); err != nil {
				return err
			}
			return tx.Create(&SchemaMigration{Version: next.version, AppliedAt: time.Now()}).Error
		}); err != nil {
			return fmt.Errorf("migration %d: %w", next.version, err)
		}
		current.Version = next.version
	}
	return nil
}

// StartScan creates a running scan and stores its normalized roots.
func (i *Index) StartScan(roots []string) (ScanRun, error) {
	if _, err := i.RecoverStaleScans(time.Now().Add(-StaleScanTimeout)); err != nil {
		return ScanRun{}, err
	}
	now := time.Now()
	run := ScanRun{StartedAt: now, LastHeartbeatAt: now, Status: ScanStatusRunning}
	err := i.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&run).Error; err != nil {
			return err
		}
		seenRoots := make(map[string]struct{}, len(roots))
		for _, root := range roots {
			normalized, err := NormalizePath(root)
			if err != nil {
				return fmt.Errorf("cannot resolve scan root %q: %w", root, err)
			}
			if _, exists := seenRoots[normalized]; exists {
				continue
			}
			seenRoots[normalized] = struct{}{}
			if err := tx.Create(&ScanRoot{ScanID: run.ID, Path: normalized}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return ScanRun{}, fmt.Errorf("failed to start scan: %w", err)
	}
	return run, nil
}

// HeartbeatScan refreshes the liveness timestamp for a running scan.
func (i *Index) HeartbeatScan(id uint) error {
	result := i.DB.Model(&ScanRun{}).
		Where("id = ? AND status = ?", id, ScanStatusRunning).
		Update("last_heartbeat_at", time.Now())
	if result.Error != nil {
		return fmt.Errorf("failed to update heartbeat for scan %d: %w", id, result.Error)
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("scan %d is not running", id)
	}
	return nil
}

// RecoverStaleScans marks running scans with no heartbeat before staleBefore
// as failed. Callers choose a threshold long enough to exceed their heartbeat
// interval.
func (i *Index) RecoverStaleScans(staleBefore time.Time) (int64, error) {
	now := time.Now()
	result := i.DB.Model(&ScanRun{}).
		Where("status = ? AND last_heartbeat_at < ?", ScanStatusRunning, staleBefore).
		Updates(map[string]any{
			"status":       ScanStatusFailed,
			"completed_at": now,
			"error":        "scan interrupted; heartbeat expired",
		})
	if result.Error != nil {
		return 0, fmt.Errorf("failed to recover stale scans: %w", result.Error)
	}
	return result.RowsAffected, nil
}

// CompleteScan marks a scan as eligible for comparisons.
func (i *Index) CompleteScan(id uint) error {
	now := time.Now()
	result := i.DB.Model(&ScanRun{}).
		Where("id = ? AND status = ?", id, ScanStatusRunning).
		Updates(map[string]any{"status": ScanStatusCompleted, "completed_at": now})
	if result.Error != nil {
		return fmt.Errorf("failed to complete scan %d: %w", id, result.Error)
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("scan %d is not running", id)
	}
	return nil
}

// FailScan records the reason a scan did not complete.
func (i *Index) FailScan(id uint, cause error) error {
	message := "scan failed"
	if cause != nil {
		message = cause.Error()
	}
	now := time.Now()
	result := i.DB.Model(&ScanRun{}).
		Where("id = ? AND status = ?", id, ScanStatusRunning).
		Updates(map[string]any{"status": ScanStatusFailed, "completed_at": now, "error": message})
	if result.Error != nil {
		return fmt.Errorf("failed to mark scan %d as failed: %w", id, result.Error)
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("scan %d is not running", id)
	}
	return nil
}

func (i *Index) GetScan(id uint) (ScanRun, error) {
	var run ScanRun
	if err := i.DB.First(&run, "id = ?", id).Error; err != nil {
		return ScanRun{}, fmt.Errorf("failed to get scan %d: %w", id, err)
	}
	return run, nil
}

func (i *Index) ListScans() ([]ScanRun, error) {
	if _, err := i.RecoverStaleScans(time.Now().Add(-StaleScanTimeout)); err != nil {
		return nil, err
	}
	var runs []ScanRun
	if err := i.DB.Order("id DESC").Find(&runs).Error; err != nil {
		return nil, fmt.Errorf("failed to list scans: %w", err)
	}
	return runs, nil
}

// PruneCompletedScans removes completed snapshots older than the newest keep
// runs. Failed scans remain in history, and running scans are never touched.
func (i *Index) PruneCompletedScans(keep int) (int, error) {
	if keep < 0 {
		return 0, fmt.Errorf("scan retention count cannot be negative")
	}
	var expired []ScanRun
	if err := i.DB.Where("status = ?", ScanStatusCompleted).
		Order("id DESC").Offset(keep).Find(&expired).Error; err != nil {
		return 0, fmt.Errorf("failed to find completed scans to prune: %w", err)
	}
	if len(expired) == 0 {
		return 0, nil
	}
	ids := make([]uint, 0, len(expired))
	for _, run := range expired {
		ids = append(ids, run.ID)
	}
	if err := i.DB.Transaction(func(tx *gorm.DB) error {
		for _, model := range []any{&ScanFinding{}, &ScanFile{}, &ScanRoot{}} {
			if err := tx.Where("scan_id IN ?", ids).Delete(model).Error; err != nil {
				return err
			}
		}
		return tx.Where("id IN ?", ids).Delete(&ScanRun{}).Error
	}); err != nil {
		return 0, fmt.Errorf("failed to prune completed scans: %w", err)
	}
	return len(ids), nil
}

func (i *Index) GetScanRoots(scanID uint) ([]ScanRoot, error) {
	var roots []ScanRoot
	if err := i.DB.Where("scan_id = ?", scanID).Order("path").Find(&roots).Error; err != nil {
		return nil, fmt.Errorf("failed to get roots for scan %d: %w", scanID, err)
	}
	return roots, nil
}

func (i *Index) GetLatestCompletedScan() (ScanRun, error) {
	var run ScanRun
	if err := i.DB.Where("status = ?", ScanStatusCompleted).Order("id DESC").First(&run).Error; err != nil {
		return ScanRun{}, fmt.Errorf("failed to get latest completed scan: %w", err)
	}
	return run, nil
}

func (i *Index) SaveScanFile(file ScanFile) error {
	result := i.DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "scan_id"}, {Name: "path"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"file_id", "name", "hash", "size", "extension", "media_type", "duration", "modified_at",
		}),
	}).Create(&file)
	if result.Error != nil {
		return fmt.Errorf("failed to save scan file %s in scan %d: %w", file.Path, file.ScanID, result.Error)
	}
	return nil
}

// SaveScanFiles inserts or updates a batch of per-scan file observations.
func (i *Index) SaveScanFiles(files []ScanFile) error {
	if len(files) == 0 {
		return nil
	}
	if err := i.DB.Transaction(func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "scan_id"}, {Name: "path"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"file_id", "name", "hash", "size", "extension", "media_type", "duration", "modified_at",
			}),
		}).CreateInBatches(&files, 75).Error
	}); err != nil {
		return fmt.Errorf("failed to save scan file batch: %w", err)
	}
	return nil
}

func (i *Index) GetScanFiles(scanID uint) ([]ScanFile, error) {
	var files []ScanFile
	if err := i.DB.Where("scan_id = ?", scanID).Order("path").Find(&files).Error; err != nil {
		return nil, fmt.Errorf("failed to get files for scan %d: %w", scanID, err)
	}
	return files, nil
}

func (i *Index) GetScanFilesCount(scanID uint) (int64, error) {
	var count int64
	if err := i.DB.Model(&ScanFile{}).Where("scan_id = ?", scanID).Count(&count).Error; err != nil {
		return 0, fmt.Errorf("failed to count files for scan %d: %w", scanID, err)
	}
	return count, nil
}

func (i *Index) GetScanFileByID(scanID uint, fileID string) (ScanFile, error) {
	var file ScanFile
	if err := i.DB.Where("scan_id = ? AND file_id = ?", scanID, fileID).First(&file).Error; err != nil {
		return ScanFile{}, fmt.Errorf("failed to get file %s in scan %d: %w", fileID, scanID, err)
	}
	return file, nil
}

func (i *Index) AddScanFinding(finding ScanFinding) error {
	return i.AddScanFindings([]ScanFinding{finding})
}

// AddScanFindings inserts findings in bounded batches and ignores duplicate
// pairs, which can be emitted by more than one candidate feature group.
func (i *Index) AddScanFindings(findings []ScanFinding) error {
	if len(findings) == 0 {
		return nil
	}
	const batchSize = 100
	if err := i.DB.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&findings, batchSize).Error; err != nil {
		return fmt.Errorf("failed to add scan findings: %w", err)
	}
	return nil
}

func (i *Index) ListScanFindings(scanID uint) ([]ScanFinding, error) {
	var findings []ScanFinding
	if err := i.DB.Where("scan_id = ?", scanID).Order("score DESC").Find(&findings).Error; err != nil {
		return nil, fmt.Errorf("failed to list findings for scan %d: %w", scanID, err)
	}
	return findings, nil
}

// DiffScans compares any two completed snapshots by their normalized paths.
func (i *Index) DiffScans(beforeID, afterID uint) ([]FileDiff, error) {
	beforeRun, err := i.GetScan(beforeID)
	if err != nil {
		return nil, err
	}
	afterRun, err := i.GetScan(afterID)
	if err != nil {
		return nil, err
	}
	if beforeRun.Status != ScanStatusCompleted || afterRun.Status != ScanStatusCompleted {
		return nil, fmt.Errorf("only completed scans can be compared")
	}
	before, err := i.GetScanFiles(beforeID)
	if err != nil {
		return nil, err
	}
	after, err := i.GetScanFiles(afterID)
	if err != nil {
		return nil, err
	}
	beforeRoots, err := i.GetScanRoots(beforeID)
	if err != nil {
		return nil, err
	}
	afterRoots, err := i.GetScanRoots(afterID)
	if err != nil {
		return nil, err
	}
	return CompareScanFilesWithinRoots(before, after, beforeRoots, afterRoots), nil
}

// CompareScanFiles computes deterministic path-based changes between snapshots.
func CompareScanFiles(before, after []ScanFile) []FileDiff {
	oldByPath := make(map[string]ScanFile, len(before))
	newByPath := make(map[string]ScanFile, len(after))
	for _, file := range before {
		oldByPath[file.Path] = file
	}
	for _, file := range after {
		newByPath[file.Path] = file
	}

	paths := make(map[string]struct{}, len(oldByPath)+len(newByPath))
	for path := range oldByPath {
		paths[path] = struct{}{}
	}
	for path := range newByPath {
		paths[path] = struct{}{}
	}
	orderedPaths := make([]string, 0, len(paths))
	for path := range paths {
		orderedPaths = append(orderedPaths, path)
	}
	sort.Strings(orderedPaths)

	diffs := make([]FileDiff, 0)
	for _, path := range orderedPaths {
		oldFile, hadOld := oldByPath[path]
		newFile, hasNew := newByPath[path]
		switch {
		case !hadOld:
			current := newFile
			diffs = append(diffs, FileDiff{Kind: FileDiffAdded, Path: path, After: &current})
		case !hasNew:
			previous := oldFile
			diffs = append(diffs, FileDiff{Kind: FileDiffRemoved, Path: path, Before: &previous})
		default:
			changes := changedScanFileFields(oldFile, newFile)
			if len(changes) > 0 {
				previous, current := oldFile, newFile
				diffs = append(diffs, FileDiff{Kind: FileDiffChanged, Path: path, Before: &previous, After: &current, Changes: changes})
			}
		}
	}
	return diffs
}

// CompareScanFilesWithinRoots avoids treating an unscanned path as added or
// removed when the two runs covered different root directories.
func CompareScanFilesWithinRoots(before, after []ScanFile, beforeRoots, afterRoots []ScanRoot) []FileDiff {
	diffs := CompareScanFiles(before, after)
	filtered := diffs[:0]
	for _, diff := range diffs {
		switch diff.Kind {
		case FileDiffAdded:
			if pathCoveredByRoots(diff.Path, beforeRoots) {
				filtered = append(filtered, diff)
			}
		case FileDiffRemoved:
			if pathCoveredByRoots(diff.Path, afterRoots) {
				filtered = append(filtered, diff)
			}
		default:
			filtered = append(filtered, diff)
		}
	}
	return filtered
}

func pathCoveredByRoots(path string, roots []ScanRoot) bool {
	for _, root := range roots {
		relative, err := filepath.Rel(root.Path, path)
		if err == nil && relative != ".." && !filepath.IsAbs(relative) && !hasParentPrefix(relative) {
			return true
		}
	}
	return false
}

func hasParentPrefix(path string) bool {
	separator := string(filepath.Separator)
	return len(path) >= 3 && path[:3] == ".."+separator
}

func changedScanFileFields(before, after ScanFile) []string {
	changes := make([]string, 0)
	if before.Name != after.Name {
		changes = append(changes, "name")
	}
	if before.Size != after.Size {
		changes = append(changes, "size")
	}
	if before.Extension != after.Extension {
		changes = append(changes, "extension")
	}
	if before.MediaType != after.MediaType {
		changes = append(changes, "media type")
	}
	if before.Duration != after.Duration {
		changes = append(changes, "duration")
	}
	if before.Hash != after.Hash {
		changes = append(changes, "fingerprint")
	}
	if !before.ModifiedAt.Equal(after.ModifiedAt) {
		changes = append(changes, "modified time")
	}
	return changes
}

// AddFile adds a new file to the database.
func (i *Index) AddFile(file FileMetadata) error {
	result := i.DB.Create(&file)
	if result.Error != nil {
		return fmt.Errorf("failed to add file: %w", result.Error)
	}
	return nil
}

// GetFileByID retrieves a file by its ID.
func (i *Index) GetFileByID(id string) (FileMetadata, error) {
	var file FileMetadata
	result := i.DB.First(&file, "id = ?", id)
	if result.Error != nil {
		return FileMetadata{}, fmt.Errorf("failed to get file by ID %s: %w", id, result.Error)
	}
	return file, nil
}

// GetFilesByIDs retrieves indexed metadata for the requested file IDs in
// chunks that remain below SQLite's bound-parameter limit.
func (i *Index) GetFilesByIDs(ids []string) ([]FileMetadata, error) {
	files := make([]FileMetadata, 0, len(ids))
	for start := 0; start < len(ids); start += 500 {
		end := start + 500
		if end > len(ids) {
			end = len(ids)
		}
		var batch []FileMetadata
		if err := i.DB.Where("id IN ?", ids[start:end]).Find(&batch).Error; err != nil {
			return nil, fmt.Errorf("failed to get indexed files: %w", err)
		}
		files = append(files, batch...)
	}
	return files, nil
}

// GetFileByPath retrieves a file by its path.
func (i *Index) GetFileByPath(path string) (FileMetadata, error) {
	var file FileMetadata
	result := i.DB.Where("path = ?", path).First(&file)
	if result.Error != nil {
		return FileMetadata{}, fmt.Errorf("failed to get file by path %s: %w", path, result.Error)
	}
	return file, nil
}

// GetAllFiles retrieves all files from the database.
func (i *Index) GetAllFiles() ([]FileMetadata, error) {
	var files []FileMetadata
	result := i.DB.Find(&files)
	if result.Error != nil {
		return nil, fmt.Errorf("failed to get all files: %w", result.Error)
	}
	return files, nil
}

// GetFilesCount returns the total number of files in the database.
func (i *Index) GetFilesCount() (int64, error) {
	var count int64
	result := i.DB.Model(&FileMetadata{}).Count(&count)
	if result.Error != nil {
		return 0, fmt.Errorf("failed to count files: %w", result.Error)
	}
	return count, nil
}

// SaveFile updates an existing file in the database.
func (i *Index) SaveFile(file FileMetadata) error {
	if err := i.DB.Transaction(func(tx *gorm.DB) error {
		if err := ensureFileIDPath(tx, file); err != nil {
			return err
		}
		return tx.Save(&file).Error
	}); err != nil {
		return fmt.Errorf("failed to save file %s: %w", file.Path, err)
	}
	return nil
}

func ensureFileIDPath(tx *gorm.DB, file FileMetadata) error {
	var existing FileMetadata
	err := tx.Select("id", "path").First(&existing, "id = ?", file.ID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if existing.Path != file.Path && !sameNormalizedPath(existing.Path, file.Path) {
		return fmt.Errorf("file ID collision for %s: already belongs to %q, cannot assign to %q", file.ID, existing.Path, file.Path)
	}
	return nil
}

func sameNormalizedPath(first, second string) bool {
	normalizedFirst, firstErr := NormalizePath(first)
	normalizedSecond, secondErr := NormalizePath(second)
	return firstErr == nil && secondErr == nil && normalizedFirst == normalizedSecond
}

// SaveFiles inserts or updates a batch of indexed files.
func (i *Index) SaveFiles(files []FileMetadata) error {
	if len(files) == 0 {
		return nil
	}
	if err := i.DB.Transaction(func(tx *gorm.DB) error {
		seenPathsByID := make(map[string]string, len(files))
		for start := 0; start < len(files); start += 500 {
			end := start + 500
			if end > len(files) {
				end = len(files)
			}
			ids := make([]string, 0, end-start)
			for _, file := range files[start:end] {
				ids = append(ids, file.ID)
			}
			var existing []FileMetadata
			if err := tx.Select("id", "path").Where("id IN ?", ids).Find(&existing).Error; err != nil {
				return err
			}
			pathByID := make(map[string]string, len(existing))
			for _, file := range existing {
				pathByID[file.ID] = file.Path
			}
			for _, file := range files[start:end] {
				if previousPath, found := seenPathsByID[file.ID]; found && previousPath != file.Path && !sameNormalizedPath(previousPath, file.Path) {
					return fmt.Errorf("file ID collision for %s: batch assigns it to both %q and %q", file.ID, previousPath, file.Path)
				}
				seenPathsByID[file.ID] = file.Path
				if existingPath, found := pathByID[file.ID]; found && existingPath != file.Path && !sameNormalizedPath(existingPath, file.Path) {
					return fmt.Errorf("file ID collision for %s: already belongs to %q, cannot assign to %q", file.ID, existingPath, file.Path)
				}
			}
		}
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"path", "name", "hash", "size", "extension", "media_type", "modified_at", "duration", "updated_at",
			}),
		}).CreateInBatches(&files, 75).Error
	}); err != nil {
		return fmt.Errorf("failed to save indexed file batch: %w", err)
	}
	return nil
}

// DoesFileExist checks if a file exists by its ID.
func (i *Index) DoesFileExist(id string) bool {
	var file FileMetadata
	result := i.DB.First(&file, "id = ?", id)
	return result.Error == nil
}

// DoesFileExistByPath checks if a file exists by its path.
func (i *Index) DoesFileExistByPath(path string) bool {
	var file FileMetadata
	result := i.DB.First(&file, "id = ?", GetFileID(path))
	return result.Error == nil
}

// AddSimilarityFinding adds a new similarity index to the database.
func (i *Index) AddSimilarityFinding(s SimilarityFinding) error {
	result := i.DB.Create(&s)
	if result.Error != nil {
		return fmt.Errorf("failed to add similarity index: %w", result.Error)
	}
	return nil
}

// GetSimilarityFindingByIDs retrieves a similarity index by its IDs.
func (i *Index) GetSimilarityFindingByIDs(ix, iy string) (SimilarityFinding, error) {
	var si SimilarityFinding
	result := i.DB.Where("idx = ? AND idy = ?", ix, iy).First(&si)
	if result.Error != nil {
		return SimilarityFinding{}, fmt.Errorf("failed to get similarity index by IDs %s and %s: %w", ix, iy, result.Error)
	}
	return si, nil
}

// ListAllSimilarities returns all similarity indices from the database.
func (i *Index) ListAllSimilarities() ([]SimilarityFinding, error) {
	var similarities []SimilarityFinding
	result := i.DB.Find(&similarities)
	if result.Error != nil {
		return nil, fmt.Errorf("failed to get all similarities: %w", result.Error)
	}
	return similarities, nil
}

// DoesSimilarityFindingExists checks if a similarity index exists between two IDs.
func (i *Index) DoesSimilarityFindingExists(ix, iy string) bool {
	var si SimilarityFinding
	result := i.DB.Where("(idx = ? AND idy = ?) OR (idx = ? AND idy = ?)", ix, iy, iy, ix).First(&si)
	if result.Error != nil || errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return false
	}
	return true
}

// FlushDatabase deletes all indexed files, scan history, and similarity findings.
func (i *Index) FlushDatabase() error {
	return i.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().Where("1 = 1").Delete(&ScanFinding{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("1 = 1").Delete(&ScanFile{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("1 = 1").Delete(&ScanRoot{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("1 = 1").Delete(&ScanRun{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("1 = 1").Delete(&FileMetadata{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("1 = 1").Delete(&SimilarityFinding{}).Error; err != nil {
			return err
		}
		return nil
	})
}
