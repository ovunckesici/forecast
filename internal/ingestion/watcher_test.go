package ingestion

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"forecast/internal/domain"
)

func TestNewWatcher(t *testing.T) {
	scanner := newTestScanner(t, fstest.MapFS{}, true, ".grib")
	tracker := newTestStabilityTracker(t, time.Second, 2)
	handler := func(context.Context, domain.FileCandidate) error { return nil }
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	tests := []struct {
		name     string
		scanner  *Scanner
		tracker  *StabilityTracker
		interval time.Duration
		handler  ReadyHandler
		logger   *slog.Logger
		wantErr  string
	}{
		{name: "nil scanner", tracker: tracker, interval: time.Second, handler: handler, logger: logger, wantErr: "scanner must not be nil"},
		{name: "nil tracker", scanner: scanner, interval: time.Second, handler: handler, logger: logger, wantErr: "tracker must not be nil"},
		{name: "zero interval", scanner: scanner, tracker: tracker, handler: handler, logger: logger, wantErr: "interval must be positive"},
		{name: "negative interval", scanner: scanner, tracker: tracker, interval: -time.Second, handler: handler, logger: logger, wantErr: "interval must be positive"},
		{name: "nil handler", scanner: scanner, tracker: tracker, interval: time.Second, logger: logger, wantErr: "handler must not be nil"},
		{name: "nil logger", scanner: scanner, tracker: tracker, interval: time.Second, handler: handler, wantErr: "logger must not be nil"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			watcher, err := NewWatcher(tt.scanner, tt.tracker, tt.interval, tt.handler, tt.logger)
			if watcher != nil {
				t.Errorf("NewWatcher() watcher = %v, want nil", watcher)
			}
			if err == nil || err.Error() != tt.wantErr {
				t.Errorf("NewWatcher() error = %v, want %q", err, tt.wantErr)
			}
		})
	}

	t.Run("valid config", func(t *testing.T) {
		watcher, err := NewWatcher(scanner, tracker, 5*time.Second, handler, logger)
		if err != nil {
			t.Fatalf("NewWatcher() error = %v", err)
		}
		if watcher == nil || watcher.scanner != scanner || watcher.tracker != tracker || watcher.interval != 5*time.Second {
			t.Errorf("NewWatcher() = %#v, want watcher with supplied dependencies and interval", watcher)
		}
	})
}

func TestWatcherRunOnce(t *testing.T) {
	watcher, _, want := newWatcherTestFixture(t, 2)
	var got []domain.FileCandidate
	watcher.handler = func(_ context.Context, candidate domain.FileCandidate) error {
		got = append(got, candidate)
		return nil
	}

	if err := watcher.RunOnce(context.Background()); err != nil {
		t.Fatalf("first RunOnce() error = %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("first RunOnce() delivered %#v before the candidate was stable", got)
	}
	if got := watcher.tracker.Len(); got != 1 {
		t.Fatalf("tracker.Len() after first scan = %d, want 1", got)
	}

	if err := watcher.RunOnce(context.Background()); err != nil {
		t.Fatalf("second RunOnce() error = %v", err)
	}
	if !reflect.DeepEqual(got, []domain.FileCandidate{want}) {
		t.Errorf("delivered candidates = %#v, want %#v", got, []domain.FileCandidate{want})
	}
}

func TestWatcherReadyHandler(t *testing.T) {
	watcher, _, want := newWatcherTestFixture(t, 3)
	var got []domain.FileCandidate
	watcher.handler = func(_ context.Context, candidate domain.FileCandidate) error {
		got = append(got, candidate)
		return nil
	}

	for i := 1; i < 3; i++ {
		if err := watcher.RunOnce(context.Background()); err != nil {
			t.Fatalf("RunOnce() cycle %d error = %v", i, err)
		}
		if len(got) != 0 {
			t.Fatalf("cycle %d delivered candidate before stabilization: %#v", i, got)
		}
	}

	if err := watcher.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce() ready cycle error = %v", err)
	}
	if !reflect.DeepEqual(got, []domain.FileCandidate{want}) {
		t.Errorf("handler candidates = %#v, want stable candidate %#v", got, want)
	}
}

func TestWatcherHandlerFailure(t *testing.T) {
	watcher, _, candidate := newWatcherTestFixture(t, 2)
	primeWatcherCandidate(t, watcher.tracker, candidate)
	handlerErr := errors.New("temporary handler failure")
	watcher.handler = func(context.Context, domain.FileCandidate) error { return handlerErr }

	if err := watcher.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce() error = %v, want handler errors to be logged and retried", err)
	}
	entry := watcher.tracker.entries[candidate.Path]
	if entry == nil {
		t.Fatal("tracker entry was removed after handler failure")
	}
	if entry.acknowledged {
		t.Error("candidate was acknowledged after handler failure")
	}
}

func TestWatcherHandlerRetry(t *testing.T) {
	watcher, _, candidate := newWatcherTestFixture(t, 2)
	primeWatcherCandidate(t, watcher.tracker, candidate)
	handlerErr := errors.New("temporary handler failure")
	calls := 0
	watcher.handler = func(context.Context, domain.FileCandidate) error {
		calls++
		if calls == 1 {
			return handlerErr
		}
		return nil
	}

	for i := 0; i < 2; i++ {
		if err := watcher.RunOnce(context.Background()); err != nil {
			t.Fatalf("RunOnce() cycle %d error = %v", i+1, err)
		}
	}
	if calls != 2 {
		t.Fatalf("handler calls after retry = %d, want 2", calls)
	}
	if !watcher.tracker.entries[candidate.Path].acknowledged {
		t.Fatal("candidate was not acknowledged after successful retry")
	}
	if err := watcher.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce() after successful retry error = %v", err)
	}
	if calls != 2 {
		t.Errorf("handler calls after acknowledged cycle = %d, want 2", calls)
	}
}

func TestWatcherScanFailure(t *testing.T) {
	base := fstest.MapFS{"model.grib": {Data: []byte("model")}}
	fsys := &scannerTestFS{FS: base, readDirErrs: make(map[string]error)}
	scanner := newTestScanner(t, fsys, true, ".grib")
	tracker := newTestStabilityTracker(t, time.Nanosecond, 3)
	handlerCalls := 0
	watcher := newTestWatcher(t, scanner, tracker, time.Second, func(context.Context, domain.FileCandidate) error {
		handlerCalls++
		return nil
	})

	if err := watcher.RunOnce(context.Background()); err != nil {
		t.Fatalf("initial RunOnce() error = %v", err)
	}
	entry := tracker.entries["model.grib"]
	if entry == nil || entry.observations != 1 {
		t.Fatalf("tracker entry after initial scan = %#v, want one observation", entry)
	}

	scanErr := errors.New("directory unavailable")
	fsys.readDirErrs["."] = scanErr
	err := watcher.RunOnce(context.Background())
	if !errors.Is(err, scanErr) {
		t.Fatalf("RunOnce() error = %v, want wrapped %v", err, scanErr)
	}
	if got := tracker.entries["model.grib"]; got != entry || got.observations != 1 {
		t.Errorf("tracker entry after scan failure = %#v, want unchanged entry %#v", got, entry)
	}
	if handlerCalls != 0 {
		t.Errorf("handler calls after scan failure = %d, want 0", handlerCalls)
	}

	delete(fsys.readDirErrs, ".")
	if err := watcher.RunOnce(context.Background()); err != nil {
		t.Fatalf("first recovered RunOnce() error = %v", err)
	}
	if handlerCalls != 0 {
		t.Fatalf("handler calls after one recovered observation = %d, want 0", handlerCalls)
	}
	if err := watcher.RunOnce(context.Background()); err != nil {
		t.Fatalf("second recovered RunOnce() error = %v", err)
	}
	if handlerCalls != 1 {
		t.Errorf("handler calls after stabilization = %d, want 1", handlerCalls)
	}
}

func TestWatcherCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		watcher, _, candidate := newWatcherTestFixture(t, 2)
		primeWatcherCandidate(t, watcher.tracker, candidate)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		watcher.handler = func(context.Context, domain.FileCandidate) error {
			cancel()
			return context.Canceled
		}

		done := make(chan error, 1)
		go func() { done <- watcher.Run(ctx) }()
		synctest.Wait()

		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Run() after cancellation error = %v, want nil graceful shutdown", err)
			}
		case <-time.After(time.Second):
			t.Fatal("Run() did not stop after context cancellation")
		}
		if watcher.tracker.entries[candidate.Path].acknowledged {
			t.Error("candidate was acknowledged after cancellation interrupted its handler")
		}
	})
}

func TestWatcherMultipleFiles(t *testing.T) {
	files := fstest.MapFS{
		"first.grib":  {Data: []byte("first")},
		"second.grib": {Data: []byte("second")},
	}
	watcher, _, candidates := newWatcherTestFiles(t, files, 2)
	primeWatcherCandidate(t, watcher.tracker, candidates...)
	calls := make(map[string]int)
	watcher.handler = func(_ context.Context, candidate domain.FileCandidate) error {
		calls[candidate.Path]++
		if candidate.Path == "first.grib" && calls[candidate.Path] == 1 {
			return errors.New("first file failed")
		}
		return nil
	}

	if err := watcher.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if calls["first.grib"] != 1 || calls["second.grib"] != 1 {
		t.Fatalf("handler calls after first cycle = %v, want one call for each file", calls)
	}
	if !watcher.tracker.entries["second.grib"].acknowledged {
		t.Fatal("successful second file was not acknowledged")
	}

	if err := watcher.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce() retry cycle error = %v", err)
	}
	if calls["first.grib"] != 2 || calls["second.grib"] != 1 {
		t.Errorf("handler calls after retry cycle = %v, want first=2 and second=1", calls)
	}
}

func TestWatcherNoDuplicateDelivery(t *testing.T) {
	watcher, _, candidate := newWatcherTestFixture(t, 2)
	primeWatcherCandidate(t, watcher.tracker, candidate)
	calls := 0
	watcher.handler = func(context.Context, domain.FileCandidate) error {
		calls++
		return nil
	}

	for i := 0; i < 3; i++ {
		if err := watcher.RunOnce(context.Background()); err != nil {
			t.Fatalf("RunOnce() cycle %d error = %v", i+1, err)
		}
	}
	if calls != 1 {
		t.Errorf("handler calls = %d, want exactly one successful delivery", calls)
	}
}

func TestWatcherRunContinuesAfterScanFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		candidate := watcherTestCandidate("model.grib", "model", time.Time{})
		scanErr := errors.New("initial scan failure")
		fsys := &scannerTestFS{
			FS:          fstest.MapFS{"model.grib": {Data: []byte("model")}},
			readDirErrs: map[string]error{".": scanErr},
		}
		readDirCalls := 0
		fsys.onReadDir = func(name string) {
			if name != "." {
				return
			}
			readDirCalls++
			if readDirCalls == 2 {
				delete(fsys.readDirErrs, ".")
			}
		}
		scanner := newTestScanner(t, fsys, true, ".grib")
		tracker := newTestStabilityTracker(t, time.Nanosecond, 2)
		primeWatcherCandidate(t, tracker, candidate)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		handlerCalls := 0
		watcher := newTestWatcher(t, scanner, tracker, time.Second, func(context.Context, domain.FileCandidate) error {
			handlerCalls++
			cancel()
			return nil
		})

		done := make(chan error, 1)
		go func() { done <- watcher.Run(ctx) }()
		time.Sleep(2 * time.Second)
		synctest.Wait()

		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Run() error after recovering from scan failure = %v, want nil", err)
			}
		case <-time.After(time.Second):
			t.Fatal("Run() did not finish after recovered scan and cancellation")
		}
		if readDirCalls != 2 {
			t.Errorf("root directory reads = %d, want failed scan followed by successful scan", readDirCalls)
		}
		if handlerCalls != 1 {
			t.Errorf("handler calls after recovered scan = %d, want 1", handlerCalls)
		}
	})
}

func newWatcherTestFixture(t *testing.T, stableChecks int) (*Watcher, *scannerTestFS, domain.FileCandidate) {
	t.Helper()
	watcher, fsys, candidates := newWatcherTestFiles(t, fstest.MapFS{
		"model.grib": {Data: []byte("model"), ModTime: time.Date(2026, time.April, 5, 6, 7, 8, 0, time.UTC)},
	}, stableChecks)
	if len(candidates) != 1 {
		t.Fatalf("test fixture candidates = %d, want 1", len(candidates))
	}
	return watcher, fsys, candidates[0]
}

func newWatcherTestFiles(t *testing.T, files fstest.MapFS, stableChecks int) (*Watcher, *scannerTestFS, []domain.FileCandidate) {
	t.Helper()
	fsys := &scannerTestFS{FS: files}
	scanner := newTestScanner(t, fsys, true, ".grib")
	tracker := newTestStabilityTracker(t, time.Nanosecond, stableChecks)
	watcher := newTestWatcher(t, scanner, tracker, time.Second, nil)
	candidates := make([]domain.FileCandidate, 0, len(files))
	for name, file := range files {
		if !file.Mode.IsRegular() && file.Mode != 0 {
			continue
		}
		candidate := watcherTestCandidate(name, string(file.Data), file.ModTime)
		candidates = append(candidates, candidate)
	}
	return watcher, fsys, candidates
}

func newTestWatcher(t *testing.T, scanner *Scanner, tracker *StabilityTracker, interval time.Duration, handler ReadyHandler) *Watcher {
	t.Helper()
	if handler == nil {
		handler = func(context.Context, domain.FileCandidate) error { return nil }
	}
	watcher, err := NewWatcher(scanner, tracker, interval, handler, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewWatcher() error = %v", err)
	}
	return watcher
}

func primeWatcherCandidate(t *testing.T, tracker *StabilityTracker, candidates ...domain.FileCandidate) {
	t.Helper()
	tracker.Observe(candidates, time.Now().Add(-time.Hour))
}

func watcherTestCandidate(filePath, data string, modifiedAt time.Time) domain.FileCandidate {
	return domain.FileCandidate{
		Path:       filePath,
		Name:       filePath,
		Extension:  ".grib",
		Size:       int64(len(data)),
		ModifiedAt: modifiedAt.UTC(),
	}
}
