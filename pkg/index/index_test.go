package index

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Helper function to create a new in-memory database instance for each test
func setupTestDB(t *testing.T) *Index {
	idx, err := New(":memory:")
	assert.NoError(t, err)
	return idx
}

// Test New function
func TestNew(t *testing.T) {
	idx, err := New(":memory:")
	assert.NoError(t, err)
	assert.NotNil(t, idx)
	var migration SchemaMigration
	assert.NoError(t, idx.DB.Order("version DESC").First(&migration).Error)
	assert.Equal(t, SchemaVersion, migration.Version)
}

func TestMigrationPreservesExistingFileRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	assert.NoError(t, err)
	legacyFile := FileMetadata{ID: GetFileID("/legacy/photo.jpg"), Path: "/legacy/photo.jpg", Hash: "old-sample"}
	statement := &gorm.Statement{DB: db}
	assert.NoError(t, statement.Parse(&FileMetadata{}))
	table := statement.Schema.Table
	assert.NoError(t, db.Exec(fmt.Sprintf("CREATE TABLE `%s` (id text PRIMARY KEY, path text UNIQUE, hash text)", table)).Error)
	assert.NoError(t, db.Exec(fmt.Sprintf("INSERT INTO `%s` (id, path, hash) VALUES (?, ?, ?)", table), legacyFile.ID, legacyFile.Path, legacyFile.Hash).Error)
	sqlDB, err := db.DB()
	assert.NoError(t, err)
	assert.NoError(t, sqlDB.Close())

	idx, err := New(path)
	assert.NoError(t, err)
	loaded, err := idx.GetFileByID(legacyFile.ID)
	assert.NoError(t, err)
	assert.Equal(t, legacyFile.Path, loaded.Path)
	assert.Equal(t, legacyFile.Hash, loaded.Hash)
	assert.Equal(t, "", loaded.MediaType)
}

func TestMigrationRejectsNewerSchemaVersion(t *testing.T) {
	idx := setupTestDB(t)
	assert.NoError(t, idx.DB.Create(&SchemaMigration{Version: SchemaVersion + 1}).Error)
	err := applyMigrations(idx.DB)
	assert.ErrorContains(t, err, "newer than supported")
}

func TestScanLifecycleAndRoots(t *testing.T) {
	idx := setupTestDB(t)
	root := t.TempDir()
	run, err := idx.StartScan([]string{root})
	assert.NoError(t, err)
	assert.Equal(t, ScanStatusRunning, run.Status)

	roots, err := idx.GetScanRoots(run.ID)
	assert.NoError(t, err)
	assert.Len(t, roots, 1)
	absRoot, err := filepath.Abs(root)
	assert.NoError(t, err)
	assert.Equal(t, filepath.Clean(absRoot), roots[0].Path)

	assert.NoError(t, idx.CompleteScan(run.ID))
	completed, err := idx.GetScan(run.ID)
	assert.NoError(t, err)
	assert.Equal(t, ScanStatusCompleted, completed.Status)
	assert.NotNil(t, completed.CompletedAt)
}

func TestAddScanFindingsWritesBatchesAndIgnoresDuplicates(t *testing.T) {
	idx := setupTestDB(t)
	run, err := idx.StartScan(nil)
	assert.NoError(t, err)
	findings := make([]ScanFinding, 251)
	for i := range findings {
		findings[i] = ScanFinding{ScanID: run.ID, IDx: fmt.Sprintf("left-%03d", i), IDy: fmt.Sprintf("right-%03d", i), Score: 6}
	}
	findings = append(findings, findings[0])
	assert.NoError(t, idx.AddScanFindings(findings))
	stored, err := idx.ListScanFindings(run.ID)
	assert.NoError(t, err)
	assert.Len(t, stored, 251)
}

func TestIndexCloseReleasesSQLiteDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "close.sqlite")
	idx, err := New(path)
	assert.NoError(t, err)
	assert.NoError(t, idx.Close())

	reopened, err := New(path)
	assert.NoError(t, err)
	assert.NoError(t, reopened.Close())
}

func TestSQLiteConnectionPoolSerializesConcurrentWrites(t *testing.T) {
	idx := setupTestDB(t)
	sqlDB, err := idx.DB.DB()
	assert.NoError(t, err)
	assert.Equal(t, 1, sqlDB.Stats().MaxOpenConnections)
	var busyTimeout int
	assert.NoError(t, idx.DB.Raw("PRAGMA busy_timeout").Scan(&busyTimeout).Error)
	assert.Equal(t, 5000, busyTimeout)

	run, err := idx.StartScan(nil)
	assert.NoError(t, err)
	const workers = 8
	const writesPerWorker = 8
	errorsFound := make(chan error, workers*writesPerWorker*2+workers)
	var group sync.WaitGroup
	group.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func(worker int) {
			defer group.Done()
			for write := 0; write < writesPerWorker; write++ {
				id := fmt.Sprintf("file-%d-%d", worker, write)
				path := fmt.Sprintf("/library/%s.jpg", id)
				if err := idx.SaveFile(FileMetadata{ID: id, Path: path}); err != nil {
					errorsFound <- err
					return
				}
				if err := idx.SaveScanFile(ScanFile{ScanID: run.ID, FileID: id, Path: path}); err != nil {
					errorsFound <- err
					return
				}
			}
			if err := idx.HeartbeatScan(run.ID); err != nil {
				errorsFound <- err
			}
		}(worker)
	}
	group.Wait()
	close(errorsFound)
	for err := range errorsFound {
		t.Errorf("concurrent SQLite write failed: %v", err)
	}
	count, err := idx.GetScanFilesCount(run.ID)
	assert.NoError(t, err)
	assert.EqualValues(t, workers*writesPerWorker, count)
}

func TestQueryIndexesMatchSQLiteReadPatterns(t *testing.T) {
	idx := setupTestDB(t)
	tests := []struct {
		name      string
		query     string
		args      []any
		indexName string
	}{
		{
			name:      "scan file lookup by scan and file ID",
			query:     "SELECT * FROM scan_files WHERE scan_id = ? AND file_id = ?",
			args:      []any{1, "file"},
			indexName: "idx_scan_files_by_scan_file",
		},
		{
			name:      "findings ordered by score within one scan",
			query:     "SELECT * FROM scan_findings WHERE scan_id = ? ORDER BY score DESC",
			args:      []any{1},
			indexName: "idx_scan_findings_by_scan_score",
		},
		{
			name:      "latest completed scan",
			query:     "SELECT * FROM scan_runs WHERE status = ? ORDER BY id DESC LIMIT 1",
			args:      []any{ScanStatusCompleted},
			indexName: "idx_scan_runs_by_status_id",
		},
		{
			name:      "stale running scan recovery",
			query:     "SELECT * FROM scan_runs WHERE status = ? AND last_heartbeat_at < ?",
			args:      []any{ScanStatusRunning, time.Now()},
			indexName: "idx_scan_runs_by_status_heartbeat",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var plan []struct {
				Detail string
			}
			if err := idx.DB.Raw("EXPLAIN QUERY PLAN "+test.query, test.args...).Scan(&plan).Error; err != nil {
				t.Fatal(err)
			}
			for _, row := range plan {
				if strings.Contains(row.Detail, test.indexName) {
					return
				}
			}
			t.Fatalf("query plan %v does not use index %s", plan, test.indexName)
		})
	}
}

func TestQueryIndexMigrationDropsUnusedLegacyIndexes(t *testing.T) {
	idx := setupTestDB(t)
	assert.NoError(t, idx.DB.Exec("CREATE INDEX idx_file_metadata_name ON file_metadata(name)").Error)
	assert.NoError(t, idx.DB.Exec("CREATE INDEX idx_scan_files_file_id ON scan_files(file_id)").Error)
	assert.NoError(t, applyQueryIndexMigration(idx.DB))
	for _, obsolete := range []string{"idx_file_metadata_name", "idx_scan_files_file_id"} {
		var count int64
		assert.NoError(t, idx.DB.Raw("SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?", obsolete).Scan(&count).Error)
		assert.Zero(t, count, "obsolete index %s remains", obsolete)
	}
}

func TestRecoverStaleScansMarksOnlyExpiredRunsFailed(t *testing.T) {
	idx := setupTestDB(t)
	stale, err := idx.StartScan(nil)
	assert.NoError(t, err)
	active, err := idx.StartScan(nil)
	assert.NoError(t, err)
	assert.NoError(t, idx.DB.Model(&ScanRun{}).Where("id = ?", stale.ID).
		Update("last_heartbeat_at", time.Now().Add(-3*StaleScanTimeout)).Error)

	runs, err := idx.ListScans()
	assert.NoError(t, err)
	assert.Len(t, runs, 2)
	loadedStale, err := idx.GetScan(stale.ID)
	assert.NoError(t, err)
	assert.Equal(t, ScanStatusFailed, loadedStale.Status)
	assert.Contains(t, loadedStale.Error, "heartbeat expired")
	loadedActive, err := idx.GetScan(active.ID)
	assert.NoError(t, err)
	assert.Equal(t, ScanStatusRunning, loadedActive.Status)
}

func TestPruneCompletedScansKeepsNewestAndLeavesOtherStatuses(t *testing.T) {
	idx := setupTestDB(t)
	legacySimilarity := SimilarityFinding{IDx: "legacy-a", IDy: "legacy-b", Score: 6}
	assert.NoError(t, idx.AddSimilarityFinding(legacySimilarity))
	completed := make([]ScanRun, 3)
	for i := range completed {
		run, err := idx.StartScan([]string{"/library"})
		assert.NoError(t, err)
		completed[i] = run
		assert.NoError(t, idx.SaveScanFile(ScanFile{ScanID: run.ID, Path: fmt.Sprintf("/library/%d.jpg", i), FileID: fmt.Sprintf("file-%d", i)}))
		assert.NoError(t, idx.AddScanFinding(ScanFinding{ScanID: run.ID, IDx: fmt.Sprintf("x-%d", i), IDy: fmt.Sprintf("y-%d", i), Score: 6}))
		assert.NoError(t, idx.CompleteScan(run.ID))
	}
	failed, err := idx.StartScan(nil)
	assert.NoError(t, err)
	assert.NoError(t, idx.FailScan(failed.ID, errors.New("test failure")))
	running, err := idx.StartScan(nil)
	assert.NoError(t, err)

	pruned, err := idx.PruneCompletedScans(1)
	assert.NoError(t, err)
	assert.Equal(t, 2, pruned)
	if _, err := idx.GetScan(completed[0].ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("old completed scan lookup error = %v, want record not found", err)
	}
	if _, err := idx.GetScan(completed[1].ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("old completed scan lookup error = %v, want record not found", err)
	}
	for _, id := range []uint{completed[2].ID, failed.ID, running.ID} {
		if _, err := idx.GetScan(id); err != nil {
			t.Errorf("kept scan %d could not be loaded: %v", id, err)
		}
	}
	files, err := idx.GetScanFiles(completed[2].ID)
	assert.NoError(t, err)
	assert.Len(t, files, 1)
	findings, err := idx.ListScanFindings(completed[2].ID)
	assert.NoError(t, err)
	assert.Len(t, findings, 1)
	legacyFindings, err := idx.ListAllSimilarities()
	assert.NoError(t, err)
	assert.Equal(t, []SimilarityFinding{legacySimilarity}, legacyFindings)
}

func TestDiffScansByPathAcrossArbitraryRuns(t *testing.T) {
	idx := setupTestDB(t)
	runs := make([]ScanRun, 3)
	for i := range runs {
		run, err := idx.StartScan([]string{"/library"})
		assert.NoError(t, err)
		runs[i] = run
	}

	before := runs[0]
	after := runs[2]
	assert.NoError(t, idx.SaveScanFile(ScanFile{ScanID: before.ID, FileID: "same", Path: "/library/changed.jpg", Name: "changed.jpg", Size: 10, Hash: "old"}))
	assert.NoError(t, idx.SaveScanFile(ScanFile{ScanID: before.ID, FileID: "removed", Path: "/library/removed.mp3", Name: "removed.mp3"}))
	assert.NoError(t, idx.SaveScanFile(ScanFile{ScanID: after.ID, FileID: "same", Path: "/library/changed.jpg", Name: "changed.jpg", Size: 11, Hash: "new"}))
	assert.NoError(t, idx.SaveScanFile(ScanFile{ScanID: after.ID, FileID: "added", Path: "/library/new.png", Name: "new.png"}))
	assert.NoError(t, idx.SaveScanFile(ScanFile{ScanID: after.ID, FileID: "moved", Path: "/library/new-location.mp3", Name: "removed.mp3"}))
	assert.NoError(t, idx.CompleteScan(before.ID))
	assert.NoError(t, idx.CompleteScan(runs[1].ID))
	assert.NoError(t, idx.CompleteScan(after.ID))

	diffs, err := idx.DiffScans(before.ID, after.ID)
	assert.NoError(t, err)
	assert.Len(t, diffs, 4)
	assert.Equal(t, []FileDiffKind{FileDiffChanged, FileDiffAdded, FileDiffAdded, FileDiffRemoved}, []FileDiffKind{diffs[0].Kind, diffs[1].Kind, diffs[2].Kind, diffs[3].Kind})
	assert.Equal(t, "/library/changed.jpg", diffs[0].Path)
	assert.Equal(t, []string{"size", "fingerprint"}, diffs[0].Changes)
	assert.Equal(t, "/library/new-location.mp3", diffs[1].Path)
	assert.Equal(t, "/library/new.png", diffs[2].Path)
	assert.Equal(t, "/library/removed.mp3", diffs[3].Path)
}

func TestDiffRejectsIncompleteScans(t *testing.T) {
	idx := setupTestDB(t)
	completed, err := idx.StartScan(nil)
	assert.NoError(t, err)
	assert.NoError(t, idx.CompleteScan(completed.ID))
	failed, err := idx.StartScan(nil)
	assert.NoError(t, err)
	wantErr := errors.New("walk failed")
	assert.NoError(t, idx.FailScan(failed.ID, wantErr))
	_, err = idx.DiffScans(completed.ID, failed.ID)
	assert.ErrorContains(t, err, "only completed scans")
}

func TestCompareScanFilesNoChanges(t *testing.T) {
	file := ScanFile{Path: "/library/photo.png", Hash: "sampled-fingerprint", Size: 100}
	diffs := CompareScanFiles([]ScanFile{file}, []ScanFile{file})
	assert.Empty(t, diffs)
}

func TestSaveScanFileUpdatesObservationForSameRunPath(t *testing.T) {
	idx := setupTestDB(t)
	run, err := idx.StartScan(nil)
	assert.NoError(t, err)
	file := ScanFile{ScanID: run.ID, FileID: "id", Path: "/library/file.jpg", Size: 10}
	assert.NoError(t, idx.SaveScanFile(file))
	file.Size = 20
	file.Hash = "new-fingerprint"
	assert.NoError(t, idx.SaveScanFile(file))

	files, err := idx.GetScanFiles(run.ID)
	assert.NoError(t, err)
	assert.Len(t, files, 1)
	assert.Equal(t, int64(20), files[0].Size)
	assert.Equal(t, "new-fingerprint", files[0].Hash)
}

func TestDiffIgnoresPathsOutsideTheOtherRunRoots(t *testing.T) {
	idx := setupTestDB(t)
	before, err := idx.StartScan([]string{"/library"})
	assert.NoError(t, err)
	after, err := idx.StartScan([]string{"/separate-library"})
	assert.NoError(t, err)
	assert.NoError(t, idx.SaveScanFile(ScanFile{ScanID: before.ID, FileID: "old", Path: "/library/old.jpg"}))
	assert.NoError(t, idx.SaveScanFile(ScanFile{ScanID: after.ID, FileID: "new", Path: "/separate-library/new.jpg"}))
	assert.NoError(t, idx.CompleteScan(before.ID))
	assert.NoError(t, idx.CompleteScan(after.ID))

	diffs, err := idx.DiffScans(before.ID, after.ID)
	assert.NoError(t, err)
	assert.Empty(t, diffs)
}

func TestScanSnapshotsPersistAcrossIndexReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.sqlite")
	idx, err := New(path)
	assert.NoError(t, err)
	before, err := idx.StartScan([]string{"/library"})
	assert.NoError(t, err)
	assert.NoError(t, idx.SaveScanFile(ScanFile{ScanID: before.ID, Path: "/library/photo.jpg", FileID: "photo", Size: 100}))
	assert.NoError(t, idx.CompleteScan(before.ID))
	after, err := idx.StartScan([]string{"/library"})
	assert.NoError(t, err)
	assert.NoError(t, idx.SaveScanFile(ScanFile{ScanID: after.ID, Path: "/library/photo.jpg", FileID: "photo", Size: 200}))
	assert.NoError(t, idx.CompleteScan(after.ID))

	db, err := idx.DB.DB()
	assert.NoError(t, err)
	assert.NoError(t, db.Close())

	reopened, err := New(path)
	assert.NoError(t, err)
	diffs, err := reopened.DiffScans(before.ID, after.ID)
	assert.NoError(t, err)
	assert.Len(t, diffs, 1)
	assert.Equal(t, FileDiffChanged, diffs[0].Kind)
	assert.Equal(t, []string{"size"}, diffs[0].Changes)
}

// Test AddFile and GetFileByID functions
func TestAddAndGetFileByID(t *testing.T) {
	idx := setupTestDB(t)

	// Add a sample file
	file := FileMetadata{ID: GetFileID("sample/path"), Path: "sample/path"}
	err := idx.AddFile(file)
	assert.NoError(t, err)

	// Retrieve the file by ID
	result, err := idx.GetFileByID(GetFileID("sample/path"))
	assert.NoError(t, err)
	assert.Equal(t, file.Path, result.Path)
}

// Test GetFileByPath function
func TestGetFileByPath(t *testing.T) {
	idx := setupTestDB(t)

	// Add a sample file
	file := FileMetadata{ID: GetFileID("sample/path"), Path: "sample/path"}
	err := idx.AddFile(file)
	assert.NoError(t, err)

	// Retrieve the file by Path
	result, err := idx.GetFileByPath("sample/path")
	assert.NoError(t, err)
	assert.Equal(t, file.ID, result.ID)
}

// Test DoesFileExist function
func TestDoesFileExist(t *testing.T) {
	idx := setupTestDB(t)

	// Add a sample file
	file := FileMetadata{ID: GetFileID("sample/path"), Path: "sample/path"}
	err := idx.SaveFile(file)
	assert.NoError(t, err)

	// Check if file exists by path
	exists := idx.DoesFileExistByPath("sample/path")
	assert.True(t, exists)

	// Check non-existing file
	exists = idx.DoesFileExistByPath("non/existent/path")
	assert.False(t, exists)
}

// Test DoesFileExistByPath function
func TestDoesFileExistByPath(t *testing.T) {
	idx := setupTestDB(t)

	// Add a sample file
	file := FileMetadata{ID: GetFileID("sample/path"), Path: "sample/path"}
	err := idx.SaveFile(file)
	assert.NoError(t, err)

	// Check if file exists by path
	exists := idx.DoesFileExistByPath("sample/path")
	assert.True(t, exists)

	// Check non-existing file
	exists = idx.DoesFileExistByPath("non/existent/path")
	assert.False(t, exists)
}

// Test SaveFile function
func TestSaveFile(t *testing.T) {
	idx := setupTestDB(t)

	// Add a sample file
	file := FileMetadata{ID: GetFileID("sample/path"), Path: "sample/path"}
	err := idx.SaveFile(file)
	assert.NoError(t, err)

	// A path-derived ID cannot be reused for a different path.
	file.Path = "updated/path"
	err = idx.SaveFile(file)
	assert.ErrorContains(t, err, "file ID collision")

	// The original record remains intact.
	result, err := idx.GetFileByID(file.ID)
	assert.NoError(t, err)
	assert.Equal(t, "sample/path", result.Path)
}

func TestGetFileIDUsesNormalizedAbsolutePath(t *testing.T) {
	absolute, err := filepath.Abs("sample/../sample/path")
	assert.NoError(t, err)
	assert.Equal(t, GetFileID("sample/path"), GetFileID(absolute))
}

func TestSaveFilesRejectsFileIDCollision(t *testing.T) {
	idx := setupTestDB(t)
	assert.NoError(t, idx.SaveFile(FileMetadata{ID: "shared-id", Path: "/library/first.jpg"}))
	err := idx.SaveFiles([]FileMetadata{{ID: "shared-id", Path: "/library/second.jpg"}})
	assert.ErrorContains(t, err, "file ID collision")
	file, getErr := idx.GetFileByID("shared-id")
	assert.NoError(t, getErr)
	assert.Equal(t, "/library/first.jpg", file.Path)
}

func TestSaveFilesRejectsConflictingPathsForOneIDInBatch(t *testing.T) {
	idx := setupTestDB(t)
	err := idx.SaveFiles([]FileMetadata{
		{ID: "shared-id", Path: "/library/first.jpg"},
		{ID: "shared-id", Path: "/library/second.jpg"},
	})
	assert.ErrorContains(t, err, "file ID collision")
	assert.EqualValues(t, 0, func() int64 {
		count, countErr := idx.GetFilesCount()
		assert.NoError(t, countErr)
		return count
	}())
}

func TestBatchFileMethods(t *testing.T) {
	idx := setupTestDB(t)
	run, err := idx.StartScan([]string{"/library"})
	assert.NoError(t, err)

	files := make([]FileMetadata, 501)
	ids := make([]string, len(files))
	createdAt := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	for i := range files {
		files[i] = FileMetadata{
			ID:        fmt.Sprintf("file-%03d", i),
			Path:      fmt.Sprintf("/library/file-%03d.jpg", i),
			Name:      fmt.Sprintf("file-%03d.jpg", i),
			Hash:      "old-hash",
			CreatedAt: createdAt,
		}
		ids[i] = files[i].ID
	}
	assert.NoError(t, idx.SaveFiles(files))

	loaded, err := idx.GetFilesByIDs(ids)
	assert.NoError(t, err)
	assert.Len(t, loaded, len(files))

	files[0].Name = "renamed.jpg"
	files[0].Hash = "new-hash"
	assert.NoError(t, idx.SaveFiles(files[:1]))
	updated, err := idx.GetFileByID(files[0].ID)
	assert.NoError(t, err)
	assert.Equal(t, "renamed.jpg", updated.Name)
	assert.Equal(t, "new-hash", updated.Hash)
	assert.True(t, updated.CreatedAt.Equal(createdAt), "batch upsert should preserve CreatedAt")

	observations := make([]ScanFile, 151)
	for i := range observations {
		observations[i] = ScanFile{
			ScanID: run.ID,
			Path:   fmt.Sprintf("/library/snapshot-%03d.jpg", i),
			FileID: fmt.Sprintf("file-%03d", i),
			Name:   "old-name.jpg",
			Hash:   "old-hash",
		}
	}
	assert.NoError(t, idx.SaveScanFiles(observations))
	observations[0].Name = "new-name.jpg"
	observations[0].Hash = "new-hash"
	assert.NoError(t, idx.SaveScanFiles(observations[:1]))
	snapshot, err := idx.GetScanFileByID(run.ID, observations[0].FileID)
	assert.NoError(t, err)
	assert.Equal(t, "new-name.jpg", snapshot.Name)
	assert.Equal(t, "new-hash", snapshot.Hash)
	count, err := idx.GetScanFilesCount(run.ID)
	assert.NoError(t, err)
	assert.EqualValues(t, len(observations), count)
}

// Test UpdateFile function
func TestUpdateFileRejectsPathIdentityChange(t *testing.T) {
	idx := setupTestDB(t)

	// Add a sample file
	file := FileMetadata{ID: GetFileID("sample/path"), Path: "sample/path"}
	err := idx.AddFile(file)
	assert.NoError(t, err)

	// A moved path gets a new file ID rather than changing identity in place.
	file.Path = "updated/path"
	err = idx.SaveFile(file)
	assert.ErrorContains(t, err, "file ID collision")

	// The indexed path remains unchanged after rejection.
	result, err := idx.GetFileByID(GetFileID("sample/path"))
	assert.NoError(t, err)
	assert.Equal(t, "sample/path", result.Path)
}

// Test AddSimilarityFinding and DoesSimilarityFindingExists functions
func TestAddAndCheckSimilarityIndex(t *testing.T) {
	idx := setupTestDB(t)

	// Add a sample similarity index
	similarityIndex := SimilarityFinding{IDx: GetFileID("sample/path/x"), IDy: GetFileID("sample/path/y")}
	err := idx.AddSimilarityFinding(similarityIndex)
	assert.NoError(t, err)

	// Check if similarity index exists
	exists := idx.DoesSimilarityFindingExists(GetFileID("sample/path/x"), GetFileID("sample/path/y"))
	assert.True(t, exists)

	// Check if similarity index exists with reversed indices
	exists = idx.DoesSimilarityFindingExists(GetFileID("sample/path/y"), GetFileID("sample/path/x"))
	assert.True(t, exists)
}

// Test GetAllFiles function
func TestGetAllFiles(t *testing.T) {
	idx := setupTestDB(t)

	// Add multiple files
	files := []FileMetadata{
		{ID: GetFileID("sample/path"), Path: "path/1"},
		{ID: "2", Path: "path/2"},
	}
	for _, file := range files {
		err := idx.AddFile(file)
		assert.NoError(t, err)
	}

	// Retrieve all files
	result, err := idx.GetAllFiles()
	assert.NoError(t, err)
	assert.Equal(t, 2, len(result))
}

// Test FlushDatabase function
func TestFlushDatabase(t *testing.T) {
	idx := setupTestDB(t)

	// Add files and similarity indices
	err := idx.AddFile(FileMetadata{ID: GetFileID("sample/path"), Path: "sample/path"})
	assert.NoError(t, err)
	err = idx.AddSimilarityFinding(SimilarityFinding{IDx: GetFileID("sample/path"), IDy: "2"})
	assert.NoError(t, err)
	run, err := idx.StartScan(nil)
	assert.NoError(t, err)
	assert.NoError(t, idx.SaveScanFile(ScanFile{ScanID: run.ID, Path: "sample/path", FileID: GetFileID("sample/path")}))
	assert.NoError(t, idx.AddScanFinding(ScanFinding{ScanID: run.ID, IDx: "1", IDy: "2"}))

	// Flush the database
	err = idx.FlushDatabase()
	assert.NoError(t, err)

	// Verify no files or similarity indices remain
	files, err := idx.GetAllFiles()
	assert.NoError(t, err)
	assert.Empty(t, files)

	similarities, err := idx.ListAllSimilarities()
	assert.NoError(t, err)
	assert.Empty(t, similarities)
	scans, err := idx.ListScans()
	assert.NoError(t, err)
	assert.Empty(t, scans)
	scanFiles, err := idx.GetScanFiles(run.ID)
	assert.NoError(t, err)
	assert.Empty(t, scanFiles)
}
