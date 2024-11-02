package index

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Helper function to create a new in-memory database instance for each test
func setupTestDB(t *testing.T) *Index {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	assert.NoError(t, err)

	// Migrate the schema
	err = db.AutoMigrate(&FileMetadata{}, &SimilarityFinding{})
	assert.NoError(t, err)

	return &Index{DB: db}
}

// Test New function
func TestNew(t *testing.T) {
	idx, err := New(":memory:")
	assert.NoError(t, err)
	assert.NotNil(t, idx)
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

	// Update the file
	file.Path = "updated/path"
	err = idx.SaveFile(file)
	assert.NoError(t, err)

	// Retrieve the updated file
	result, err := idx.GetFileByID(file.ID)
	assert.NoError(t, err)
	assert.Equal(t, "updated/path", result.Path)
}

// Test UpdateFile function
func TestUpdateFile(t *testing.T) {
	idx := setupTestDB(t)

	// Add a sample file
	file := FileMetadata{ID: GetFileID("sample/path"), Path: "sample/path"}
	err := idx.AddFile(file)
	assert.NoError(t, err)

	// Update the file
	file.Path = "updated/path"
	err = idx.SaveFile(file)
	assert.NoError(t, err)

	// Retrieve the updated file
	result, err := idx.GetFileByID(GetFileID("sample/path"))
	assert.NoError(t, err)
	assert.Equal(t, "updated/path", result.Path)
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
}
