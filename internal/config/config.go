package config

import (
	"time"
)

type AppConfig struct {
	Name            string        `mapstructure:"name"`
	Env             string        `mapstructure:"env"`
	Timezone        string        `mapstructure:"timezone"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout"`
}

type LogConfig struct {
	Level     string `mapstructure:"level"`
	Format    string `mapstructure:"format"`
	AddSource bool   `mapstructure:"add_source"`
}

type StorageConfig struct {
	Driver      string `mapstructure:"driver"`
	RawDir      string `mapstructure:"raw_dir"`
	OutputDir   string `mapstructure:"output_dir"`
	StagingDir  string `mapstructure:"staging_dir"`
	TempDir     string `mapstructure:"temp_dir"`
	GeometryDir string `mapstructure:"geometry_dir"`
}

type IngestionConfig struct {
	Enabled            bool          `mapstructure:"enabled"`
	ScanInterval       time.Duration `mapstructure:"scan_interval"`
	StabilityInterval  time.Duration `mapstructure:"stability_interval"`
	StableChecks       int           `mapstructure:"stable_checks"`
	Recursive          bool          `mapstructure:"recursive"`
	FollowSymlinks     bool          `mapstructure:"follow_symlinks"`
	Extensions         []string      `mapstructure:"extensions"`
	MaxConcurrentScans int           `mapstructure:"max_concurrent_scans"`
}

type ServerConfig struct {
	CatalogRefresh   time.Duration `mapstructure:"catalog_refresh"`
	OpenFiles        int           `mapstructure:"open_files"`
	DirectoryCacheMB int64         `mapstructure:"directory_cache_mb"`
	TileCacheMB      int64         `mapstructure:"tile_cache_mb"`
	Address          string        `mapstructure:"address"`
	Tolerance        time.Duration `mapstructure:"tolerance"`
	StaleAfter       time.Duration `mapstructure:"stale_after"`
}
type Config struct {
	Server    ServerConfig    `mapstructure:"server"`
	App       AppConfig       `mapstructure:"app"`
	Log       LogConfig       `mapstructure:"log"`
	Storage   StorageConfig   `mapstructure:"storage"`
	Ingestion IngestionConfig `mapstructure:"ingestion"`
}
