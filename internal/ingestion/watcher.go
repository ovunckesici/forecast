package ingestion

import (
	"context"
	"errors"
	"fmt"
	"forecast/internal/domain"
	"log/slog"
	"time"
)

type ReadyHandler func(ctx context.Context, candidate domain.FileCandidate) error

type Watcher struct {
	health   *Health
	scanner  *Scanner
	tracker  *StabilityTracker
	interval time.Duration
	handler  ReadyHandler
	log      *slog.Logger
}

func NewWatcher(scanner *Scanner, tracker *StabilityTracker, interval time.Duration, handler ReadyHandler, log *slog.Logger) (*Watcher, error) {
	if scanner == nil {
		return nil, errors.New("scanner must not be nil")
	}

	if tracker == nil {
		return nil, errors.New("tracker must not be nil")
	}

	if interval <= 0 {
		return nil, errors.New("interval must be positive")
	}

	if handler == nil {
		return nil, errors.New("handler must not be nil")
	}

	if log == nil {
		return nil, errors.New("logger must not be nil")
	}

	return &Watcher{
		scanner:  scanner,
		tracker:  tracker,
		interval: interval,
		handler:  handler,
		log:      log,
	}, nil
}

func (w *Watcher) RunOnce(ctx context.Context) error {
	startedAt := time.Now()

	candidates, err := w.scanner.Scan(ctx)
	if w.health != nil {
		w.health.scanFinished(err == nil)
	}

	if err != nil {
		return fmt.Errorf("scan failed: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	ready := w.tracker.Observe(candidates, time.Now())

	w.log.Debug("scan completed", slog.Int("candidates", len(candidates)), slog.Int("tracked", w.tracker.Len()), slog.Int("ready", len(ready)), slog.Duration("duration", time.Since(startedAt)))

	for _, candidate := range ready {
		if err := ctx.Err(); err != nil {
			return err
		}

		err := w.handler(ctx, candidate)
		if w.health != nil {
			w.health.Progress()
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}

			w.log.Error("ready handler failed",
				slog.String("path", candidate.Path),
				slog.Any("error", err))

			continue
		}

		if !w.tracker.Acknowledge(candidate) {
			w.log.Warn("file version could not be acknowledged, skipping",
				slog.String("path", candidate.Path))
		}
	}

	return nil
}

func (w *Watcher) Run(ctx context.Context) error {
	w.log.Info("starting watcher",
		slog.Duration("interval", w.interval))

	defer w.log.Info("watcher stopped")

	timer := time.NewTimer(0)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil

		case <-timer.C:
			if err := ctx.Err(); err != nil {
				return nil
			}

			if err := w.RunOnce(ctx); err != nil {
				if ctx.Err() != nil {
					return nil
				}

				w.log.Error("watcher cycle failed",
					slog.Any("error", err))
			}

			timer.Reset(w.interval)
		}
	}
}
