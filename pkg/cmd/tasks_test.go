package main

import (
	"errors"
	"sync"
	"testing"

	"github.com/jedib0t/go-pretty/v6/progress"
)

func TestRunProgressStageReturnsWorkError(t *testing.T) {
	wantErr := errors.New("stage failed")
	processed := int64(3)
	called := false
	pw := progress.NewWriter()

	err := runProgressStageWithWriter(pw, &testNotificationWriter{written: make(chan struct{})}, "test stage", 3, func() int64 {
		return processed
	}, func() string {
		return "test-file"
	}, func() error {
		called = true
		return wantErr
	})
	if !called {
		t.Fatal("work was not called")
	}
	if !errors.Is(err, wantErr) {
		t.Fatalf("runProgressStageWithWriter() error = %v, want %v", err, wantErr)
	}
}

func TestRunProgressStageReturnsSuccessAfterRenderStarts(t *testing.T) {
	pw := progress.NewWriter()
	writer := &testNotificationWriter{written: make(chan struct{})}
	processed := int64(2)
	if err := runProgressStageWithWriter(pw, writer, "test stage", 2, func() int64 {
		return processed
	}, func() string {
		return ""
	}, func() error {
		<-writer.written
		return nil
	}); err != nil {
		t.Fatalf("runProgressStageWithWriter() error = %v, want nil", err)
	}
}

type testNotificationWriter struct {
	written chan struct{}
	once    sync.Once
}

func (w *testNotificationWriter) Write(data []byte) (int, error) {
	w.once.Do(func() { close(w.written) })
	return len(data), nil
}
