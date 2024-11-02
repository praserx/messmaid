package scanner

import (
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/praserx/messmaid/pkg/console/progressbar"
	"github.com/praserx/messmaid/pkg/index"
	"github.com/stretchr/testify/assert"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func mockIndex(t *testing.T) *index.Index {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	assert.NoError(t, err)

	// Migrate the schema
	err = db.AutoMigrate(&index.FileMetadata{}, &index.SimilarityFinding{})
	assert.NoError(t, err)

	return &index.Index{DB: db}
}

func TestWalk(t *testing.T) {
	idx = mockIndex(t)
	status = progressbar.ProgressStatus{
		Mutex: sync.RWMutex{},
		File:  "",
		Total: 0,
	}

	tests := []struct {
		name    string
		path    string
		info    os.FileInfo
		err     error
		wantErr bool
	}{
		{
			name:    "No error, file does not exist, valid media file",
			path:    "test.mp4",
			info:    nil,
			err:     nil,
			wantErr: false,
		},
		{
			name:    "No error, file already exists",
			path:    "existing.mp4",
			info:    nil,
			err:     nil,
			wantErr: false,
		},
		{
			name:    "Error passed to walk",
			path:    "error.mp4",
			info:    nil,
			err:     errors.New("walk error"),
			wantErr: true,
		},
		{
			name:    "No error, file does not exist, invalid media file",
			path:    "test.txt",
			info:    nil,
			err:     nil,
			wantErr: false,
		},
		{
			name:    "No error, file does not exist, add file error",
			path:    "error",
			info:    nil,
			err:     nil,
			wantErr: false,
		},
	}

	// Prepopulate the index with an existing file
	idx.AddFile(index.FileMetadata{
		ID:   index.GetFileID("path/to/existing.mp4"),
		Path: "path/to/existing.mp4",
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := walk(tt.path, tt.info, tt.err)
			if (err != nil) != tt.wantErr {
				t.Errorf("walk() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
