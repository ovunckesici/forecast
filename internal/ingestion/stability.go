package ingestion

import (
	"errors"
	"forecast/internal/config"
	"forecast/internal/domain"
	"sync"
	"time"
)

type StabilityTracker struct {
	mu             sync.Mutex
	interval       time.Duration
	requiredChecks int
	entries        map[string]*stabilityEntry
}

type stabilityEntry struct {
	candidate     domain.FileCandidate
	lastCheckedAt time.Time
	observations  int
	acknowledged  bool
}

func NewStabilityTracker(cfg config.IngestionConfig) (*StabilityTracker, error) {
	if cfg.StabilityInterval <= 0 {
		return nil, errors.New("stability interval must be a positive number")
	}

	if cfg.StableChecks < 2 {
		return nil, errors.New("stability checks must be at least 2")
	}

	return &StabilityTracker{
		interval:       cfg.StabilityInterval,
		requiredChecks: cfg.StableChecks,
		entries:        make(map[string]*stabilityEntry),
	}, nil
}

func sameFileVersion(a domain.FileCandidate, b domain.FileCandidate) bool {
	return a.Path == b.Path && a.ModifiedAt.Equal(b.ModifiedAt) && a.Size == b.Size
}

func (t *StabilityTracker) Observe(candidates []domain.FileCandidate, now time.Time) []domain.FileCandidate {
	t.mu.Lock()
	defer t.mu.Unlock()

	ready := make([]domain.FileCandidate, 0)
	seen := make(map[string]struct{}, len(candidates))

	for _, candidate := range candidates {
		if _, exists := seen[candidate.Path]; exists {
			continue
		}

		seen[candidate.Path] = struct{}{}

		if candidate.Size <= 0 {
			delete(t.entries, candidate.Path)
			continue
		}

		entry, exists := t.entries[candidate.Path]

		if !exists || !sameFileVersion(entry.candidate, candidate) {
			t.entries[candidate.Path] = &stabilityEntry{
				candidate:     candidate,
				lastCheckedAt: now,
				observations:  1,
			}

			continue
		}

		if entry.acknowledged {
			continue
		}

		if entry.observations < t.requiredChecks {
			if now.Sub(entry.lastCheckedAt) < t.interval {
				continue
			}

			entry.observations++
			entry.lastCheckedAt = now
		}

		if entry.observations >= t.requiredChecks {
			ready = append(ready, candidate)
		}
	}

	for filePath := range t.entries {
		if _, exists := seen[filePath]; !exists {
			delete(t.entries, filePath)
		}
	}

	return ready
}

func (t *StabilityTracker) Reset(filePath string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	delete(t.entries, filePath)
}

func (t *StabilityTracker) Len() int {
	t.mu.Lock()
	defer t.mu.Unlock()

	return len(t.entries)
}

func (t *StabilityTracker) Acknowledge(candidate domain.FileCandidate) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	entry, exists := t.entries[candidate.Path]
	if !exists {
		return false
	}

	if !sameFileVersion(entry.candidate, candidate) {
		return false
	}

	if entry.observations < t.requiredChecks {
		return false
	}

	entry.acknowledged = true

	return true
}
