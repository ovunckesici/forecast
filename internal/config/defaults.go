package config

import (
	"time"

	"github.com/spf13/viper"
)

func setDefaults(v *viper.Viper) {
	v.SetDefault("server.catalog_refresh", time.Second)
	v.SetDefault("server.open_files", 64)
	v.SetDefault("server.directory_cache_mb", 16)
	v.SetDefault("server.tile_cache_mb", 128)
	v.SetDefault("server.address", "127.0.0.1:8080")
	v.SetDefault("server.tolerance", 90*time.Minute)
	v.SetDefault("server.stale_after", 12*time.Hour)
	v.SetDefault("app.name", "forecast")
	v.SetDefault("app.env", "development")
	v.SetDefault("app.timezone", "UTC")
	v.SetDefault("app.shutdown_timeout", 30*time.Second)

	v.SetDefault("log.level", "info")
	v.SetDefault("log.format", "json")
	v.SetDefault("log.add_source", false)

	v.SetDefault("storage.driver", "filesystem")
	v.SetDefault("storage.raw_dir", "./testdata")
	v.SetDefault("storage.output_dir", "./data/archives")
	v.SetDefault("storage.staging_dir", "./data/staging")
	v.SetDefault("storage.temp_dir", "./data/tmp")
	v.SetDefault("storage.geometry_dir", "./data/geometry")

	v.SetDefault("ingestion.enabled", true)
	v.SetDefault("ingestion.scan_interval", 60*time.Second)
	v.SetDefault("ingestion.stability_interval", 60*time.Second)
	v.SetDefault("ingestion.stable_checks", 3)
	v.SetDefault("ingestion.recursive", true)
	v.SetDefault("ingestion.follow_symlinks", false)
	v.SetDefault("ingestion.max_concurrent_scans", 1)

	v.SetDefault("ingestion.extensions", []string{
		".grib",
		".grib1",
		".grib2",
		".grb",
		".grb2",
		".nc",
		".nc4",
	})
}
