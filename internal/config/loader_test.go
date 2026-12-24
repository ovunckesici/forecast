package config

import (
	"os"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

var forecastEnvironmentKeys = []string{
	"FORECAST_APP_NAME",
	"FORECAST_APP_ENV",
	"FORECAST_APP_TIMEZONE",
	"FORECAST_APP_SHUTDOWN_TIMEOUT",
	"FORECAST_LOG_LEVEL",
	"FORECAST_LOG_FORMAT",
	"FORECAST_LOG_ADD_SOURCE",
	"FORECAST_STORAGE_DRIVER",
	"FORECAST_STORAGE_RAW_DIR",
	"FORECAST_STORAGE_OUTPUT_DIR",
	"FORECAST_STORAGE_STAGING_DIR",
	"FORECAST_STORAGE_TEMP_DIR",
	"FORECAST_STORAGE_GEOMETRY_DIR",
	"FORECAST_INGESTION_ENABLED",
	"FORECAST_INGESTION_SCAN_INTERVAL",
	"FORECAST_INGESTION_STABILITY_INTERVAL",
	"FORECAST_INGESTION_STABLE_CHECKS",
	"FORECAST_INGESTION_RECURSIVE",
	"FORECAST_INGESTION_FOLLOW_SYMLINKS",
	"FORECAST_INGESTION_EXTENSIONS",
	"FORECAST_INGESTION_MAX_CONCURRENT_SCANS",
}

func TestLoadDotEnv(t *testing.T) {
	t.Run("missing file is ignored", func(t *testing.T) {
		isolateForecastEnv(t)
		t.Chdir(t.TempDir())

		if err := loadDotEnv(); err != nil {
			t.Fatalf("loadDotEnv() error = %v, want nil", err)
		}
	})

	t.Run("loads values", func(t *testing.T) {
		isolateForecastEnv(t)
		t.Chdir(t.TempDir())
		writeDotEnv(t, "FORECAST_APP_NAME=dotenv-name\n")

		if err := loadDotEnv(); err != nil {
			t.Fatalf("loadDotEnv() error = %v", err)
		}
		if got := os.Getenv("FORECAST_APP_NAME"); got != "dotenv-name" {
			t.Errorf("FORECAST_APP_NAME = %q, want %q", got, "dotenv-name")
		}
	})

	t.Run("reports read errors", func(t *testing.T) {
		isolateForecastEnv(t)
		t.Chdir(t.TempDir())
		if err := os.Mkdir(".env", 0o755); err != nil {
			t.Fatalf("Mkdir(.env) error = %v", err)
		}

		err := loadDotEnv()
		if err == nil || !strings.Contains(err.Error(), "loading .env file") {
			t.Errorf("loadDotEnv() error = %v, want wrapped .env read error", err)
		}
	})
}

func TestLoad(t *testing.T) {
	t.Run("environment overrides dotenv and values are decoded", func(t *testing.T) {
		isolateForecastEnv(t)
		t.Chdir(t.TempDir())
		writeDotEnv(t, "FORECAST_APP_NAME=dotenv-name\nFORECAST_APP_ENV=test\n")
		setEnv(t, "FORECAST_APP_NAME", "process-name")
		setEnv(t, "FORECAST_APP_SHUTDOWN_TIMEOUT", "45s")
		setEnv(t, "FORECAST_LOG_ADD_SOURCE", "true")
		setEnv(t, "FORECAST_INGESTION_STABLE_CHECKS", "4")
		setEnv(t, "FORECAST_INGESTION_MAX_CONCURRENT_SCANS", "2")
		setEnv(t, "FORECAST_INGESTION_EXTENSIONS", ".grib,.nc")

		got, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if got.App.Name != "process-name" {
			t.Errorf("App.Name = %q, want process-name", got.App.Name)
		}
		if got.App.Env != "test" {
			t.Errorf("App.Env = %q, want test from .env", got.App.Env)
		}
		if got.App.ShutdownTimeout.String() != "45s" {
			t.Errorf("App.ShutdownTimeout = %s, want 45s", got.App.ShutdownTimeout)
		}
		if !got.Log.AddSource {
			t.Error("Log.AddSource = false, want true")
		}
		if got.Ingestion.StableChecks != 4 {
			t.Errorf("Ingestion.StableChecks = %d, want 4", got.Ingestion.StableChecks)
		}
		if got.Ingestion.MaxConcurrentScans != 2 {
			t.Errorf("Ingestion.MaxConcurrentScans = %d, want 2", got.Ingestion.MaxConcurrentScans)
		}
		if len(got.Ingestion.Extensions) != 2 || got.Ingestion.Extensions[0] != ".grib" || got.Ingestion.Extensions[1] != ".nc" {
			t.Errorf("Ingestion.Extensions = %#v, want []string{\".grib\", \".nc\"}", got.Ingestion.Extensions)
		}
	})

	t.Run("empty environment value uses default", func(t *testing.T) {
		isolateForecastEnv(t)
		t.Chdir(t.TempDir())
		setEnv(t, "FORECAST_APP_NAME", "")

		got, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if got.App.Name != "forecast" {
			t.Errorf("App.Name = %q, want default forecast", got.App.Name)
		}
	})

	t.Run("invalid duration is reported", func(t *testing.T) {
		isolateForecastEnv(t)
		t.Chdir(t.TempDir())
		setEnv(t, "FORECAST_APP_SHUTDOWN_TIMEOUT", "not-a-duration")

		got, err := Load()
		if err == nil || got != nil || !strings.Contains(err.Error(), "failed to unmarshal config") {
			t.Errorf("Load() = (%v, %v), want unmarshal error and nil config", got, err)
		}
	})

	t.Run("invalid values fail validation", func(t *testing.T) {
		isolateForecastEnv(t)
		t.Chdir(t.TempDir())
		setEnv(t, "FORECAST_APP_ENV", "invalid")

		got, err := Load()
		if err == nil || got != nil || !strings.Contains(err.Error(), "failed to validate config") {
			t.Errorf("Load() = (%v, %v), want validation error and nil config", got, err)
		}
	})

	t.Run("dotenv read error is returned", func(t *testing.T) {
		isolateForecastEnv(t)
		t.Chdir(t.TempDir())
		if err := os.Mkdir(".env", 0o755); err != nil {
			t.Fatalf("Mkdir(.env) error = %v", err)
		}

		got, err := Load()
		if err == nil || got != nil || !strings.Contains(err.Error(), "loading .env file") {
			t.Errorf("Load() = (%v, %v), want .env error and nil config", got, err)
		}
	})
}

func TestBindEnvironment(t *testing.T) {
	isolateForecastEnv(t)
	setEnv(t, "FORECAST_APP_NAME", "from-environment")

	v := viper.New()
	setDefaults(v)
	if err := bindEnvironment(v); err != nil {
		t.Fatalf("bindEnvironment() error = %v", err)
	}
	if got := v.GetString("app.name"); got != "from-environment" {
		t.Errorf("v.GetString(app.name) = %q, want from-environment", got)
	}
}

func isolateForecastEnv(t *testing.T) {
	t.Helper()
	previous := make(map[string]string, len(forecastEnvironmentKeys))
	present := make(map[string]bool, len(forecastEnvironmentKeys))
	for _, key := range forecastEnvironmentKeys {
		value, ok := os.LookupEnv(key)
		previous[key] = value
		present[key] = ok
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("Unsetenv(%s) error = %v", key, err)
		}
	}
	t.Cleanup(func() {
		for _, key := range forecastEnvironmentKeys {
			var err error
			if present[key] {
				err = os.Setenv(key, previous[key])
			} else {
				err = os.Unsetenv(key)
			}
			if err != nil {
				t.Errorf("restore %s: %v", key, err)
			}
		}
	})
}

func setEnv(t *testing.T, key, value string) {
	t.Helper()
	if err := os.Setenv(key, value); err != nil {
		t.Fatalf("Setenv(%s) error = %v", key, err)
	}
}

func writeDotEnv(t *testing.T, content string) {
	t.Helper()
	if err := os.WriteFile(".env", []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile(.env) error = %v", err)
	}
}
