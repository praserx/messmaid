package index

import (
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type Index struct {
	db *gorm.DB
}

// New returns initialized index instance.
func New(indexPath string) (*Index, error) {
	config := gorm.Config{Logger: logger.Default.LogMode(logger.Silent)}

	db, err := gorm.Open(sqlite.Open(indexPath), &config)
	if err != nil {
		return nil, err
	}

	db.AutoMigrate(&Schema{}, &Record{}, &SimilarityIndex{})

	return &Index{
		db: db,
	}, nil
}

// AddRecord method adds record to index under its hashed path as a key.
func (i *Index) AddRecord(record Record) error {
	result := i.db.Create(&record)
	return result.Error
}

// GetRecord method returns record.
func (i *Index) GetRecordByID(id string) (Record, error) {
	var record Record
	result := i.db.First(&record, id)
	return record, result.Error
}

// GetRecord method returns record.
func (i *Index) GetRecordByPath(path string) (Record, error) {
	var record Record
	result := i.db.Where("path = ?", path).First(&record)
	return record, result.Error
}

// GetIndex method returns whole raw index map.
func (i *Index) GetAllRecords() ([]Record, error) {
	var records []Record
	result := i.db.Find(&records)
	return records, result.Error
}

func (i *Index) GetRecordsCount() int64 {
	var count int64
	i.db.Table("records").Count(&count)
	return count
}

// Add method adds record to index under its hashed path as a key.
func (i *Index) UpdateRecord(record Record) error {
	result := i.db.Save(&record)
	return result.Error
}

func (i *Index) RecordExists(path string) bool {
	var record Record
	result := i.db.First(&record, GetFileID(path))
	return result.Error == nil
}

// AddRecord method adds record to index under its hashed path as a key.
func (i *Index) AddSimilarityIndex(s SimilarityIndex) error {
	result := i.db.Create(&s)
	return result.Error
}

// GetRecord method returns record.
func (i *Index) GetSimilarityIndexByIDs(ix, iy string) (SimilarityIndex, error) {
	var si SimilarityIndex
	result := i.db.Where("idx = ? AND idy = ?", ix, iy).First(&si)
	return si, result.Error
}

// GetIndex method returns whole raw index map.
func (i *Index) GetAllSimilarities() ([]SimilarityIndex, error) {
	var similarities []SimilarityIndex
	result := i.db.Find(&similarities)
	return similarities, result.Error
}

func (i *Index) SimilarityIndexExists(ix, iy string) bool {
	var si SimilarityIndex
	resultx := i.db.Where("idx = ? AND idy = ?", ix, iy).First(&si)
	resulty := i.db.Where("idx = ? AND idy = ?", iy, ix).First(&si)
	return resultx.Error == nil || resulty.Error == nil
}

func (i *Index) FlushDatabase() {
	i.db.Unscoped().Where("1 = 1").Delete(&Record{})
	i.db.Unscoped().Where("1 = 1").Delete(&SimilarityIndex{})
}
