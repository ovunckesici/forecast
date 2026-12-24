package config

import (
	"reflect"
	"testing"
	"time"

	"github.com/spf13/viper"
)

func TestSetDefaults(t *testing.T) {
	v := viper.New()
	setDefaults(v)

	var got Config
	if err := v.UnmarshalExact(&got); err != nil {
		t.Fatalf("UnmarshalExact() error = %v", err)
	}

	want := defaultConfig()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("default config = %#v, want %#v", got, want)
	}

	if err := got.Validate(); err != nil {
		t.Errorf("default config should be valid: %v", err)
	}
}

func defaultConfig() Config {
	return Config{Server: ServerConfig{CatalogRefresh: time.Second, OpenFiles: 64, DirectoryCacheMB: 16, TileCacheMB: 128, Address: "127.0.0.1:8080", Tolerance: 30 * time.Minute, StaleAfter: 12 * time.Hour},
		App: AppConfig{
			Name:            "forecast",
			Env:             "development",
			Timezone:        "UTC",
			ShutdownTimeout: 30 * time.Second,
		},
		Log: LogConfig{
			Level:  "info",
			Format: "json",
		},
		Storage: StorageConfig{
			Driver:      "filesystem",
			RawDir:      "./testdata",
			OutputDir:   "./data/archives",
			StagingDir:  "./data/staging",
			TempDir:     "./data/tmp",
			GeometryDir: "./data/geometry",
		},
		Ingestion: IngestionConfig{
			Enabled:            true,
			ScanInterval:       60 * time.Second,
			StabilityInterval:  60 * time.Second,
			StableChecks:       3,
			Recursive:          true,
			Extensions:         []string{".grib", ".grib1", ".grib2", ".grb", ".grb2", ".nc", ".nc4"},
			MaxConcurrentScans: 1,
		},
	}
}
