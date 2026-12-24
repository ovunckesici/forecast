package cli

import (
	"bytes"
	"context"
	"errors"
	"forecast/internal/config"
	"forecast/internal/domain"
	"forecast/internal/ingestion"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyWatchOptions(t *testing.T) {
	prepareCommandTest(t)
	t.Run("changed flags override config and enable ingestion", func(t *testing.T) {
		cfg, err := config.Load()
		if err != nil {
			t.Fatalf("config.Load() error = %v", err)
		}
		cfg.Ingestion.Enabled = false
		opts := watchOptions{}
		cmd := useWatchFlags(t, &opts,
			"--directory=/incoming",
			"--interval=10s",
			"--stability-interval=2s",
			"--stable-checks=2",
			"--recursive=false",
		)
		if err := applyWatchOptions(cmd, cfg, opts); err != nil {
			t.Fatalf("applyWatchOptions() error = %v", err)
		}
		if cfg.Storage.RawDir != "/incoming" || cfg.Ingestion.ScanInterval.String() != "10s" || cfg.Ingestion.StabilityInterval.String() != "2s" || cfg.Ingestion.StableChecks != 2 || cfg.Ingestion.Recursive || !cfg.Ingestion.Enabled {
			t.Errorf("applied config = %#v, want all changed options and ingestion enabled", cfg)
		}
	})

	t.Run("unchanged flags preserve configured values", func(t *testing.T) {
		cfg, err := config.Load()
		if err != nil {
			t.Fatalf("config.Load() error = %v", err)
		}
		wantScanInterval := cfg.Ingestion.ScanInterval
		wantDirectory := cfg.Storage.RawDir
		cfg.Ingestion.Enabled = false
		opts := watchOptions{}
		cmd := useWatchFlags(t, &opts)
		if err := applyWatchOptions(cmd, cfg, opts); err != nil {
			t.Fatalf("applyWatchOptions() error = %v", err)
		}
		if cfg.Storage.RawDir != wantDirectory || cfg.Ingestion.ScanInterval != wantScanInterval || !cfg.Ingestion.Recursive || !cfg.Ingestion.Enabled {
			t.Errorf("unchanged options altered config: %#v", cfg)
		}
	})

	t.Run("invalid changed value is rejected", func(t *testing.T) {
		cfg, err := config.Load()
		if err != nil {
			t.Fatalf("config.Load() error = %v", err)
		}
		opts := watchOptions{}
		cmd := useWatchFlags(t, &opts, "--stable-checks=0")
		err = applyWatchOptions(cmd, cfg, opts)
		if err == nil || !strings.Contains(err.Error(), "validate watch options") {
			t.Errorf("applyWatchOptions() error = %v, want validation error", err)
		}
	})
}

func TestRunWatchSetupAndCancellation(t *testing.T) {
	dir := prepareCommandTest(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	t.Setenv("FORECAST_STORAGE_RAW_DIR", dir)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cmd := newRootCommand()
	cmd.SetArgs([]string{"watch"})
	cmd.SetContext(ctx)
	var stderr bytes.Buffer
	cmd.SetErr(&stderr)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("watch with canceled context error = %v; stderr=%q", err, stderr.String())
	}
	if !strings.Contains(stderr.String(), "watching forecast directory") {
		t.Errorf("watch startup log = %q, want startup message", stderr.String())
	}
}

func TestRunWatchReportsSetupFailures(t *testing.T) {
	dir := prepareCommandTest(t)
	t.Run("invalid config", func(t *testing.T) {
		t.Setenv("FORECAST_LOG_FORMAT", "invalid")
		_, _, err := executeForecastCommand(t, "watch")
		if err == nil || !strings.Contains(err.Error(), "load config") {
			t.Errorf("watch error = %v, want config loading error", err)
		}
	})
	t.Run("missing raw directory", func(t *testing.T) {
		t.Setenv("FORECAST_STORAGE_RAW_DIR", filepath.Join(dir, "missing"))
		_, _, err := executeForecastCommand(t, "watch")
		if err == nil || !strings.Contains(err.Error(), "open raw directory") {
			t.Errorf("watch error = %v, want raw-directory open error", err)
		}
	})
	t.Run("invalid watch interval", func(t *testing.T) {
		t.Setenv("FORECAST_STORAGE_RAW_DIR", dir)
		_, _, err := executeForecastCommand(t, "watch", "--interval=0s")
		if err == nil || !strings.Contains(err.Error(), "validate watch options") {
			t.Errorf("watch error = %v, want validation error", err)
		}
	})
}

func TestWatchReadyHandler(t *testing.T) {
	dir := prepareCommandTest(t)
	copyFixture := func(name, fixture string) domain.FileCandidate {
		t.Helper()
		data, err := os.ReadFile(commandFixturePath(t, fixture))
		if err != nil {
			t.Fatalf("ReadFile(%q) error = %v", fixture, err)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatalf("WriteFile(%q) error = %v", path, err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Stat(%q) error = %v", path, err)
		}
		return domain.FileCandidate{Path: name, Name: filepath.Base(name), Extension: filepath.Ext(name), Size: info.Size(), ModifiedAt: info.ModTime().UTC()}
	}

	valid := copyFixture("valid.nc", "classic.nc")
	if err := os.WriteFile(filepath.Join(dir, "bad.nc"), []byte("not a supported format"), 0o644); err != nil {
		t.Fatalf("WriteFile(bad.nc) error = %v", err)
	}
	badInfo, err := os.Stat(filepath.Join(dir, "bad.nc"))
	if err != nil {
		t.Fatalf("Stat(bad.nc) error = %v", err)
	}
	bad := domain.FileCandidate{Path: "bad.nc", Name: "bad.nc", Extension: ".nc", Size: badInfo.Size(), ModifiedAt: badInfo.ModTime().UTC()}
	if err := os.WriteFile(filepath.Join(dir, "short.grib2"), []byte{'G', 'R', 'I', 'B', 0, 0, 0, 2}, 0o644); err != nil {
		t.Fatalf("WriteFile(short.grib2) error = %v", err)
	}
	shortInfo, err := os.Stat(filepath.Join(dir, "short.grib2"))
	if err != nil {
		t.Fatalf("Stat(short.grib2) error = %v", err)
	}
	short := domain.FileCandidate{Path: "short.grib2", Name: "short.grib2", Extension: ".grib2", Size: shortInfo.Size(), ModifiedAt: shortInfo.ModTime().UTC()}

	fsys := os.DirFS(dir)
	fingerprinter, err := ingestion.NewFingerprinter(fsys)
	if err != nil {
		t.Fatalf("NewFingerprinter() error = %v", err)
	}
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	handler := newWatchReadyHandler(log, fsys, fingerprinter, nil)
	if err := handler(context.Background(), valid); err != nil {
		t.Fatalf("handler(valid) error = %v", err)
	}
	if !strings.Contains(logs.String(), "forecast source fingerprinted") || !strings.Contains(logs.String(), "algorithm=sha256") {
		t.Errorf("handler log = %q, want successful fingerprint details", logs.String())
	}

	if err := handler(context.Background(), bad); !errors.Is(err, ingestion.ErrUnknownFormat) || !strings.Contains(err.Error(), "detect file") {
		t.Errorf("handler(bad) error = %v, want wrapped unknown-format detection error", err)
	}
	if err := handler(context.Background(), short); !errors.Is(err, ingestion.ErrIncompleteSource) || !strings.Contains(err.Error(), "validate file") {
		t.Errorf("handler(short) error = %v, want wrapped incomplete-source validation error", err)
	}

	fingerprintFS := os.DirFS(t.TempDir())
	missingFingerprinter, err := ingestion.NewFingerprinter(fingerprintFS)
	if err != nil {
		t.Fatalf("NewFingerprinter(missing filesystem) error = %v", err)
	}
	fingerprintFailureHandler := newWatchReadyHandler(log, fsys, missingFingerprinter, nil)
	if err := fingerprintFailureHandler(context.Background(), valid); !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), "fingerprint source") {
		t.Errorf("handler(fingerprint failure) error = %v, want wrapped missing-file error", err)
	}
}
