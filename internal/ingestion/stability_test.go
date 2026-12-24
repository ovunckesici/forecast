package ingestion

import (
	"reflect"
	"sync"
	"testing"
	"time"

	"forecast/internal/config"
	"forecast/internal/domain"
)

func TestNewStabilityTracker(t *testing.T) {
	tests := []struct {
		name     string
		interval time.Duration
		checks   int
		wantErr  string
	}{
		{name: "zero interval", interval: 0, checks: 2, wantErr: "stability interval must be a positive number"},
		{name: "negative interval", interval: -time.Second, checks: 2, wantErr: "stability interval must be a positive number"},
		{name: "too few checks", interval: time.Second, checks: 1, wantErr: "stability checks must be at least 2"},
		{name: "negative checks", interval: time.Second, checks: -1, wantErr: "stability checks must be at least 2"},
		{name: "interval error takes precedence", interval: 0, checks: 1, wantErr: "stability interval must be a positive number"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tracker, err := NewStabilityTracker(config.IngestionConfig{
				StabilityInterval: tt.interval,
				StableChecks:      tt.checks,
			})
			if tracker != nil {
				t.Errorf("NewStabilityTracker() tracker = %v, want nil", tracker)
			}
			if err == nil || err.Error() != tt.wantErr {
				t.Errorf("NewStabilityTracker() error = %v, want %q", err, tt.wantErr)
			}
		})
	}

	t.Run("valid config", func(t *testing.T) {
		tracker, err := NewStabilityTracker(config.IngestionConfig{
			StabilityInterval: 5 * time.Second,
			StableChecks:      3,
		})
		if err != nil {
			t.Fatalf("NewStabilityTracker() error = %v", err)
		}
		if tracker.interval != 5*time.Second || tracker.requiredChecks != 3 {
			t.Errorf("tracker = interval %s, checks %d; want interval 5s, checks 3", tracker.interval, tracker.requiredChecks)
		}
		if got := tracker.Len(); got != 0 {
			t.Errorf("Len() = %d, want 0", got)
		}
	})
}

func TestSameFileVersion(t *testing.T) {
	modifiedAt := time.Date(2025, time.March, 4, 5, 6, 7, 0, time.UTC)
	base := domain.FileCandidate{
		Path:       "models/run.grib",
		Name:       "run.grib",
		Extension:  ".grib",
		Size:       100,
		ModifiedAt: modifiedAt,
	}

	tests := []struct {
		name  string
		left  domain.FileCandidate
		right domain.FileCandidate
		want  bool
	}{
		{name: "same path and version", left: base, right: base, want: true},
		{
			name: "same instant in another timezone",
			left: base,
			right: func() domain.FileCandidate {
				candidate := base
				candidate.ModifiedAt = modifiedAt.In(time.FixedZone("offset", 3*60*60))
				return candidate
			}(),
			want: true,
		},
		{
			name: "display metadata does not define version",
			left: base,
			right: domain.FileCandidate{
				Path:       base.Path,
				Name:       "renamed display value",
				Extension:  ".other",
				Size:       base.Size,
				ModifiedAt: base.ModifiedAt,
			},
			want: true,
		},
		{
			name: "different size",
			left: base,
			right: func() domain.FileCandidate {
				candidate := base
				candidate.Size++
				return candidate
			}(),
			want: false,
		},
		{
			name: "different path",
			left: base,
			right: func() domain.FileCandidate {
				candidate := base
				candidate.Path = "models/other.grib"
				return candidate
			}(),
			want: false,
		},
		{
			name: "different modification time",
			left: base,
			right: func() domain.FileCandidate {
				candidate := base
				candidate.ModifiedAt = candidate.ModifiedAt.Add(time.Nanosecond)
				return candidate
			}(),
			want: false,
		},
		{
			name:  "both zero modification times",
			left:  domain.FileCandidate{Path: base.Path},
			right: domain.FileCandidate{Path: base.Path},
			want:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sameFileVersion(tt.left, tt.right); got != tt.want {
				t.Errorf("sameFileVersion() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestStabilityTrackerObserveIntervals(t *testing.T) {
	tracker := newTestStabilityTracker(t, 10*time.Second, 3)
	start := time.Date(2025, time.April, 1, 0, 0, 0, 0, time.UTC)
	candidate := stabilityTestCandidate("model.grib", 100, start)

	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start), nil)
	if got := tracker.Len(); got != 1 {
		t.Fatalf("Len() after first observation = %d, want 1", got)
	}

	// An observation before the interval, including exactly one nanosecond early, must not count.
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(10*time.Second-time.Nanosecond)), nil)
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(10*time.Second)), nil)

	// A long pause contributes only one check, rather than filling missed intervals.
	readyAt := start.Add(time.Hour)
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, readyAt), []domain.FileCandidate{candidate})
	// Ready candidates remain eligible on every scan until acknowledged.
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, readyAt.Add(time.Second)), []domain.FileCandidate{candidate})
}

func TestStabilityTrackerObserveClockMovingBackwards(t *testing.T) {
	tracker := newTestStabilityTracker(t, 10*time.Second, 2)
	start := time.Date(2025, time.May, 1, 0, 0, 0, 0, time.UTC)
	candidate := stabilityTestCandidate("clock.grib", 1, start)

	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start), nil)
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(-time.Hour)), nil)
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(10*time.Second)), []domain.FileCandidate{candidate})
}

func TestStabilityTrackerObserveChangedVersion(t *testing.T) {
	tracker := newTestStabilityTracker(t, 10*time.Second, 2)
	start := time.Date(2025, time.June, 1, 0, 0, 0, 0, time.UTC)
	oldVersion := stabilityTestCandidate("model.grib", 100, start)
	newVersion := oldVersion
	newVersion.ModifiedAt = newVersion.ModifiedAt.Add(time.Second)
	latestVersion := newVersion
	latestVersion.ModifiedAt = latestVersion.ModifiedAt.Add(time.Second)

	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{oldVersion}, start), nil)
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{newVersion}, start.Add(10*time.Second)), nil)
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{newVersion}, start.Add(20*time.Second-time.Nanosecond)), nil)
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{newVersion}, start.Add(20*time.Second)), []domain.FileCandidate{newVersion})
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{latestVersion}, start.Add(30*time.Second)), nil)
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{latestVersion}, start.Add(40*time.Second-time.Nanosecond)), nil)
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{latestVersion}, start.Add(40*time.Second)), []domain.FileCandidate{latestVersion})
}

func TestStabilityTrackerObserveSizeChangeRestartsChecks(t *testing.T) {
	tracker := newTestStabilityTracker(t, time.Second, 2)
	start := time.Date(2025, time.July, 1, 0, 0, 0, 0, time.UTC)
	first := stabilityTestCandidate("growing.grib", 10, start)
	growing := first
	growing.Size = 20
	shrinking := growing
	shrinking.Size = 5

	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{first}, start), nil)
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{growing}, start.Add(time.Second)), nil)
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{growing}, start.Add(2*time.Second-time.Nanosecond)), nil)
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{growing}, start.Add(2*time.Second)), []domain.FileCandidate{growing})
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{shrinking}, start.Add(3*time.Second)), nil)
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{shrinking}, start.Add(4*time.Second)), []domain.FileCandidate{shrinking})
}

func TestStabilityTrackerObserveDeletedAndReappearingFiles(t *testing.T) {
	start := time.Date(2025, time.August, 1, 0, 0, 0, 0, time.UTC)
	candidate := stabilityTestCandidate("vanishing.grib", 50, start)

	t.Run("deleted before stable", func(t *testing.T) {
		tracker := newTestStabilityTracker(t, 10*time.Second, 2)
		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start), nil)
		assertStabilityCandidates(t, tracker.Observe(nil, start.Add(time.Second)), nil)
		if got := tracker.Len(); got != 0 {
			t.Fatalf("Len() after deletion = %d, want 0", got)
		}

		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(2*time.Second)), nil)
		if got := tracker.Len(); got != 1 {
			t.Fatalf("Len() after reappearance = %d, want 1", got)
		}
		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(12*time.Second)), []domain.FileCandidate{candidate})
	})

	t.Run("deleted after stable", func(t *testing.T) {
		tracker := newTestStabilityTracker(t, 10*time.Second, 2)
		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start), nil)
		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(10*time.Second)), []domain.FileCandidate{candidate})
		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{}, start.Add(11*time.Second)), nil)
		if got := tracker.Len(); got != 0 {
			t.Fatalf("Len() after deletion = %d, want 0", got)
		}

		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(12*time.Second)), nil)
		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(22*time.Second)), []domain.FileCandidate{candidate})
	})
}

func TestStabilityTrackerObserveInvalidSizeRemovesEntry(t *testing.T) {
	tracker := newTestStabilityTracker(t, time.Second, 2)
	start := time.Date(2025, time.September, 1, 0, 0, 0, 0, time.UTC)
	valid := stabilityTestCandidate("emptying.grib", 10, start)

	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{valid}, start), nil)
	for _, size := range []int64{0, -1} {
		invalid := valid
		invalid.Size = size
		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{invalid}, start.Add(time.Second)), nil)
		if got := tracker.Len(); got != 0 {
			t.Fatalf("Len() after size %d = %d, want 0", size, got)
		}
		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{valid}, start.Add(2*time.Second)), nil)
		if got := tracker.Len(); got != 1 {
			t.Fatalf("Len() after valid file reappears = %d, want 1", got)
		}
	}
}

func TestStabilityTrackerObserveMultipleFilesAndMissingOne(t *testing.T) {
	tracker := newTestStabilityTracker(t, time.Second, 2)
	start := time.Date(2025, time.October, 1, 0, 0, 0, 0, time.UTC)
	first := stabilityTestCandidate("first.grib", 10, start)
	second := stabilityTestCandidate("second.grib", 20, start)

	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{first, second}, start), nil)
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{second}, start.Add(time.Second)), []domain.FileCandidate{second})
	if got := tracker.Len(); got != 1 {
		t.Fatalf("Len() after first file disappears = %d, want 1", got)
	}
}

func TestStabilityTrackerObserveDuplicatePaths(t *testing.T) {
	start := time.Date(2025, time.November, 1, 0, 0, 0, 0, time.UTC)
	valid := stabilityTestCandidate("duplicate.grib", 10, start)
	invalid := valid
	invalid.Size = 0
	invalid.ModifiedAt = invalid.ModifiedAt.Add(time.Hour)

	t.Run("first valid path wins", func(t *testing.T) {
		tracker := newTestStabilityTracker(t, time.Second, 2)
		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{valid, invalid}, start), nil)
		if got := tracker.Len(); got != 1 {
			t.Fatalf("Len() = %d, want 1; later duplicate must not remove first entry", got)
		}
		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{valid}, start.Add(time.Second)), []domain.FileCandidate{valid})
	})

	t.Run("first invalid path wins", func(t *testing.T) {
		tracker := newTestStabilityTracker(t, time.Second, 2)
		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{invalid, valid}, start), nil)
		if got := tracker.Len(); got != 0 {
			t.Fatalf("Len() = %d, want 0; later duplicate must be ignored", got)
		}
	})
}

func TestStabilityTrackerObserveNilAndEmptyScansRemoveEntries(t *testing.T) {
	for _, candidates := range [][]domain.FileCandidate{nil, {}} {
		tracker := newTestStabilityTracker(t, time.Second, 2)
		start := time.Date(2025, time.December, 1, 0, 0, 0, 0, time.UTC)
		file := stabilityTestCandidate("tracked.grib", 1, start)
		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{file}, start), nil)
		assertStabilityCandidates(t, tracker.Observe(candidates, start.Add(time.Second)), nil)
		if got := tracker.Len(); got != 0 {
			t.Errorf("Len() after empty scan = %d, want 0", got)
		}
	}
}

func TestStabilityTrackerAcknowledge(t *testing.T) {
	start := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	candidate := stabilityTestCandidate("acknowledged.grib", 10, start)

	t.Run("unknown and mismatched versions are rejected without suppressing candidate", func(t *testing.T) {
		tracker := newTestStabilityTracker(t, time.Second, 2)
		unknown := candidate
		unknown.Path = "unknown.grib"
		if tracker.Acknowledge(unknown) {
			t.Fatal("Acknowledge() for unknown candidate = true, want false")
		}

		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start), nil)
		if tracker.Acknowledge(candidate) {
			t.Fatal("Acknowledge() before the required checks = true, want false")
		}

		wrongSize := candidate
		wrongSize.Size++
		wrongTime := candidate
		wrongTime.ModifiedAt = wrongTime.ModifiedAt.Add(time.Second)
		for _, mismatch := range []domain.FileCandidate{wrongSize, wrongTime} {
			if tracker.Acknowledge(mismatch) {
				t.Errorf("Acknowledge() for mismatched version %#v = true, want false", mismatch)
			}
		}

		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(time.Second)), []domain.FileCandidate{candidate})
		if tracker.Acknowledge(wrongSize) || tracker.Acknowledge(wrongTime) {
			t.Fatal("Acknowledge() for mismatched version after stabilization = true, want false")
		}
		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(2*time.Second)), []domain.FileCandidate{candidate})
	})

	t.Run("acknowledges ready version and ignores display metadata", func(t *testing.T) {
		tracker := newTestStabilityTracker(t, time.Second, 2)
		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start), nil)
		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(time.Second)), []domain.FileCandidate{candidate})

		displayVariant := candidate
		displayVariant.Name = "renamed display value"
		displayVariant.Extension = ".other"
		if !tracker.Acknowledge(displayVariant) {
			t.Fatal("Acknowledge() for ready version with different display metadata = false, want true")
		}
		if !tracker.Acknowledge(candidate) {
			t.Fatal("repeated Acknowledge() = false, want true")
		}
		assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(2*time.Second)), nil)
	})

	for _, change := range []struct {
		name   string
		update func(*domain.FileCandidate)
	}{
		{name: "size change", update: func(candidate *domain.FileCandidate) { candidate.Size++ }},
		{name: "modification time change", update: func(candidate *domain.FileCandidate) { candidate.ModifiedAt = candidate.ModifiedAt.Add(time.Second) }},
	} {
		t.Run("new "+change.name+" requires fresh checks", func(t *testing.T) {
			tracker := newTestStabilityTracker(t, time.Second, 2)
			assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start), nil)
			assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(time.Second)), []domain.FileCandidate{candidate})
			if !tracker.Acknowledge(candidate) {
				t.Fatal("Acknowledge() of ready version = false, want true")
			}

			newVersion := candidate
			change.update(&newVersion)
			assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{newVersion}, start.Add(2*time.Second)), nil)
			if tracker.Acknowledge(candidate) {
				t.Error("Acknowledge() for previous version = true, want false")
			}
			if tracker.Acknowledge(newVersion) {
				t.Error("Acknowledge() for new version before stabilization = true, want false")
			}
			assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{newVersion}, start.Add(3*time.Second)), []domain.FileCandidate{newVersion})
			if !tracker.Acknowledge(newVersion) {
				t.Error("Acknowledge() for stabilized new version = false, want true")
			}
			assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{newVersion}, start.Add(4*time.Second)), nil)
		})
	}
}

func TestStabilityTrackerAcknowledgeAfterRemoval(t *testing.T) {
	start := time.Date(2026, time.January, 15, 0, 0, 0, 0, time.UTC)
	candidate := stabilityTestCandidate("removed.grib", 10, start)

	for _, removal := range []struct {
		name  string
		apply func(*StabilityTracker)
	}{
		{name: "deleted scan", apply: func(tracker *StabilityTracker) { tracker.Observe(nil, start.Add(2*time.Second)) }},
		{name: "reset", apply: func(tracker *StabilityTracker) { tracker.Reset(candidate.Path) }},
	} {
		t.Run(removal.name, func(t *testing.T) {
			tracker := newTestStabilityTracker(t, time.Second, 2)
			assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start), nil)
			assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(time.Second)), []domain.FileCandidate{candidate})
			if !tracker.Acknowledge(candidate) {
				t.Fatal("Acknowledge() of ready candidate = false, want true")
			}

			removal.apply(tracker)
			if tracker.Acknowledge(candidate) {
				t.Fatal("Acknowledge() after removal = true, want false")
			}
			assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(3*time.Second)), nil)
			if tracker.Acknowledge(candidate) {
				t.Fatal("Acknowledge() before reappeared candidate stabilizes = true, want false")
			}
			assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{candidate}, start.Add(4*time.Second)), []domain.FileCandidate{candidate})
		})
	}
}

func TestStabilityTrackerResetAndLen(t *testing.T) {
	tracker := newTestStabilityTracker(t, time.Second, 2)
	start := time.Date(2026, time.February, 1, 0, 0, 0, 0, time.UTC)
	first := stabilityTestCandidate("first.grib", 1, start)
	second := stabilityTestCandidate("second.grib", 1, start)
	assertStabilityCandidates(t, tracker.Observe([]domain.FileCandidate{first, second}, start), nil)

	tracker.Reset(first.Path)
	if got := tracker.Len(); got != 1 {
		t.Fatalf("Len() after resetting one path = %d, want 1", got)
	}
	tracker.Reset(first.Path)
	tracker.Reset("not-tracked.grib")
	if got := tracker.Len(); got != 1 {
		t.Errorf("Len() after repeated/unknown reset = %d, want 1", got)
	}

	tracker.Reset(second.Path)
	if got := tracker.Len(); got != 0 {
		t.Errorf("Len() after resetting all paths = %d, want 0", got)
	}
}

func TestStabilityTrackerConcurrentObserveAcknowledgeResetAndLen(t *testing.T) {
	tracker := newTestStabilityTracker(t, time.Second, 2)
	start := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)
	candidate := stabilityTestCandidate("concurrent.grib", 10, start)

	var workers sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		workers.Add(1)
		go func(worker int) {
			defer workers.Done()
			for i := 0; i < 250; i++ {
				switch worker % 4 {
				case 0:
					tracker.Observe([]domain.FileCandidate{candidate}, start.Add(time.Duration(i)*time.Second))
				case 1:
					tracker.Reset(candidate.Path)
				case 2:
					tracker.Len()
				case 3:
					tracker.Acknowledge(candidate)
				}
			}
		}(worker)
	}
	workers.Wait()

	tracker.Reset(candidate.Path)
	if got := tracker.Len(); got != 0 {
		t.Errorf("Len() after concurrent operations and reset = %d, want 0", got)
	}
}

func newTestStabilityTracker(t *testing.T, interval time.Duration, checks int) *StabilityTracker {
	t.Helper()
	tracker, err := NewStabilityTracker(config.IngestionConfig{
		StabilityInterval: interval,
		StableChecks:      checks,
	})
	if err != nil {
		t.Fatalf("NewStabilityTracker() error = %v", err)
	}
	return tracker
}

func stabilityTestCandidate(filePath string, size int64, modifiedAt time.Time) domain.FileCandidate {
	return domain.FileCandidate{
		Path:       filePath,
		Name:       filePath,
		Extension:  ".grib",
		Size:       size,
		ModifiedAt: modifiedAt,
	}
}

func assertStabilityCandidates(t *testing.T, got, want []domain.FileCandidate) {
	t.Helper()
	if want == nil {
		if len(got) != 0 {
			t.Errorf("Observe() = %#v, want no candidates", got)
		}
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Observe() = %#v, want %#v", got, want)
	}
}
