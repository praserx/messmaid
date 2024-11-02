package index

import (
	"errors"
	"fmt"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type Index struct {
	DB *gorm.DB
}

// New creates a new Index instance and initializes the database.
func New(indexPath string) (*Index, error) {
	config := gorm.Config{Logger: logger.Default.LogMode(logger.Silent)}

	db, err := gorm.Open(sqlite.Open(indexPath), &config)
	if err != nil {
		return nil, err
	}

	db.AutoMigrate(&Schema{}, &FileMetadata{}, &SimilarityFinding{})

	return &Index{
		DB: db,
	}, nil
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
	result := i.DB.Save(&file)
	if result.Error != nil {
		return fmt.Errorf("failed to update file: %w", result.Error)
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

// FlushDatabase deletes all files and similarity indices from the database.
func (i *Index) FlushDatabase() error {
	return i.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().Where("1 = 1").Delete(&FileMetadata{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("1 = 1").Delete(&SimilarityFinding{}).Error; err != nil {
			return err
		}
		return nil
	})
}
