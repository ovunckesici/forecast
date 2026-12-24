package config

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAppConfigValidate(t *testing.T) {
	for _, env := range []string{"development", "test", "staging", "production"} {
		t.Run("valid environment "+env, func(t *testing.T) {
			cfg := defaultConfig().App
			cfg.Env = env
			if err := cfg.Validate(); err != nil {
				t.Errorf("Validate() error = %v, want nil", err)
			}
		})
	}

	cfg := AppConfig{Name: " \t ", Env: "invalid", Timezone: "Local", ShutdownTimeout: -time.Second}
	err := cfg.Validate()
	for _, want := range []string{
		"app.name is required",
		"app.env must be one of",
		"app.timezone must be UTC",
		"app.shutdown_timeout must be positive",
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Validate() error = %v, want it to contain %q", err, want)
		}
	}
}

func TestLogConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		config  LogConfig
		wantErr string
	}{
		{name: "debug json", config: LogConfig{Level: "debug", Format: "json"}},
		{name: "error text", config: LogConfig{Level: "error", Format: "text"}},
		{name: "invalid level", config: LogConfig{Level: "trace", Format: "json"}, wantErr: "log.level must be one of"},
		{name: "invalid format", config: LogConfig{Level: "info", Format: "yaml"}, wantErr: "log.format must be one of"},
		{name: "both invalid", config: LogConfig{Level: "trace", Format: "yaml"}, wantErr: "log.level must be one of"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Errorf("Validate() error = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Validate() error = nil, want it to contain %q", tt.wantErr)
			}

			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Validate() error = %v, want it to contain %q", err, tt.wantErr)
			}

			if tt.name == "both invalid" &&
				!strings.Contains(err.Error(), "log.format must be one of") {
				t.Errorf("Validate() error = %v, want both level and format errors", err)
			}
		})
	}
}

func TestStorageConfigValidate(t *testing.T) {
	t.Run("valid directories", func(t *testing.T) {
		cfg := defaultConfig().Storage
		if err := cfg.Validate(); err != nil {
			t.Errorf("Validate() error = %v, want nil", err)
		}
	})

	t.Run("unsupported driver and missing directories", func(t *testing.T) {
		cfg := StorageConfig{Driver: "s3"}
		err := cfg.Validate()
		for _, want := range []string{
			"unsupported storage.driver",
			"storage.raw_dir is required",
			"storage.output_dir is required",
			"storage.staging_dir is required",
			"storage.temp_dir is required",
			"storage.geometry_dir is required",
		} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("Validate() error = %v, want it to contain %q", err, want)
			}
		}
	})

	t.Run("relative and absolute paths collide", func(t *testing.T) {
		t.Chdir(t.TempDir())
		cwd, err := filepath.Abs(".")
		if err != nil {
			t.Fatalf("filepath.Abs(.) error = %v", err)
		}
		cfg := defaultConfig().Storage
		cfg.RawDir = "."
		cfg.OutputDir = cwd

		err = cfg.Validate()
		if err == nil || !strings.Contains(err.Error(), "storage.raw_dir and storage.output_dir must use different directories") {
			t.Errorf("Validate() error = %v, want duplicate directory error", err)
		}
	})
}

func TestIngestionConfigValidate(t *testing.T) {
	t.Run("valid config", func(t *testing.T) {
		cfg := defaultConfig().Ingestion
		if err := cfg.Validate(); err != nil {
			t.Errorf("Validate() error = %v, want nil", err)
		}
	})

	t.Run("disabled config skips validation", func(t *testing.T) {
		cfg := IngestionConfig{}
		if err := cfg.Validate(); err != nil {
			t.Errorf("Validate() error = %v, want nil", err)
		}
	})

	t.Run("required values", func(t *testing.T) {
		cfg := IngestionConfig{Enabled: true}
		err := cfg.Validate()
		for _, want := range []string{
			"ingestion.scan_interval must be greater than zero",
			"ingestion.stability_interval must be greater than zero",
			"ingestion.stable_checks must be at least 2",
			"ingestion.max_concurrent_scans must be at least 1",
			"ingestion.extensions must not be empty",
		} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("Validate() error = %v, want it to contain %q", err, want)
			}
		}
	})

	t.Run("extension format and duplicates", func(t *testing.T) {
		tests := []struct {
			name       string
			extensions []string
			wantErr    string
		}{
			{name: "valid", extensions: []string{".grib", ".nc"}},
			{name: "extension needs suffix", extensions: []string{"."}, wantErr: "invalid ingestion extension"},
			{name: "missing leading dot", extensions: []string{"grib"}, wantErr: "invalid ingestion extension"},
			{name: "path separator", extensions: []string{".dir/grib"}, wantErr: "invalid ingestion extension"},
			{name: "multiple dots", extensions: []string{".tar.gz"}, wantErr: "invalid ingestion extension"},
			{name: "surrounding whitespace", extensions: []string{".nc "}, wantErr: "invalid ingestion extension"},
			{name: "case insensitive duplicate", extensions: []string{".GRIB", ".grib"}, wantErr: "duplicate ingestion extension"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				cfg := defaultConfig().Ingestion
				cfg.Extensions = tt.extensions
				err := cfg.Validate()
				if tt.wantErr == "" {
					if err != nil {
						t.Errorf("Validate() error = %v, want nil", err)
					}
					return
				}
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("Validate() error = %v, want it to contain %q", err, tt.wantErr)
				}
			})
		}
	})
}

func TestConfigValidateAggregatesErrors(t *testing.T) {
	cfg := defaultConfig()
	cfg.App.Name = ""
	cfg.Log.Level = "trace"
	cfg.Storage.Driver = "s3"
	cfg.Ingestion.ScanInterval = 0

	err := cfg.Validate()
	for _, want := range []string{
		"app.name is required",
		"log.level must be one of",
		"unsupported storage.driver",
		"ingestion.scan_interval must be greater than zero",
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Validate() error = %v, want it to contain %q", err, want)
		}
	}
}
