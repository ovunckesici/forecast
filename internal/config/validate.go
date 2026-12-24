package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

func (c *Config) Validate() error {
	return errors.Join(
		c.App.Validate(),
		c.Log.Validate(),
		c.Storage.Validate(),
		c.Ingestion.Validate(),
	)
}

func (c *AppConfig) Validate() error {
	var errs []error

	if strings.TrimSpace(c.Name) == "" {
		errs = append(errs, errors.New("app.name is required"))
	}

	allowedEnvs := []string{
		"development",
		"test",
		"staging",
		"production",
	}

	if !slices.Contains(allowedEnvs, c.Env) {
		errs = append(errs, errors.New("app.env must be one of "+strings.Join(allowedEnvs, ", ")))
	}

	// todo not sure utc is the only acceptable timezone
	if c.Timezone != "UTC" {
		errs = append(errs, errors.New("app.timezone must be UTC"))
	}

	if c.ShutdownTimeout <= 0 {
		errs = append(errs, errors.New("app.shutdown_timeout must be positive"))
	}

	return errors.Join(errs...)
}

func (c *LogConfig) Validate() error {
	var errs []error

	allowedLevels := []string{
		"debug",
		"info",
		"warn",
		"error",
	}

	allowedFormats := []string{
		"json",
		"text",
	}

	if !slices.Contains(allowedLevels, c.Level) {
		errs = append(errs, fmt.Errorf(
			"log.level must be one of %v, got %q",
			allowedLevels,
			c.Level,
		))
	}

	if !slices.Contains(allowedFormats, c.Format) {
		errs = append(errs, fmt.Errorf(
			"log.format must be one of %v, got %q",
			allowedFormats,
			c.Format,
		))
	}

	return errors.Join(errs...)
}

func (c *StorageConfig) Validate() error {
	var errs []error

	if c.Driver != "filesystem" {
		errs = append(errs, fmt.Errorf(
			"unsupported storage.driver %q",
			c.Driver,
		))
	}

	directories := []struct {
		name string
		path string
	}{
		{"storage.raw_dir", c.RawDir},
		{"storage.output_dir", c.OutputDir},
		{"storage.staging_dir", c.StagingDir},
		{"storage.temp_dir", c.TempDir},
		{"storage.geometry_dir", c.GeometryDir},
	}

	seen := make(map[string]string, len(directories))

	for _, dir := range directories {
		if strings.TrimSpace(dir.path) == "" {
			errs = append(errs, fmt.Errorf(
				"%s is required",
				dir.name,
			))
			continue
		}

		absolutePath, err := filepath.Abs(dir.path)
		if err != nil {
			errs = append(errs, fmt.Errorf(
				"resolve %s: %w",
				dir.name,
				err,
			))
			continue
		}

		if existing, ok := seen[absolutePath]; ok {
			errs = append(errs, fmt.Errorf(
				"%s and %s must use different directories",
				existing,
				dir.name,
			))
			continue
		}

		seen[absolutePath] = dir.name
	}

	return errors.Join(errs...)
}

func (c *IngestionConfig) Validate() error {
	if !c.Enabled {
		return nil
	}

	var errs []error

	if c.ScanInterval <= 0 {
		errs = append(errs, errors.New(
			"ingestion.scan_interval must be greater than zero",
		))
	}

	if c.StabilityInterval <= 0 {
		errs = append(errs, errors.New(
			"ingestion.stability_interval must be greater than zero",
		))
	}

	if c.StableChecks < 2 {
		errs = append(errs, errors.New(
			"ingestion.stable_checks must be at least 2",
		))
	}

	if c.MaxConcurrentScans < 1 {
		errs = append(errs, errors.New(
			"ingestion.max_concurrent_scans must be at least 1",
		))
	}

	if len(c.Extensions) == 0 {
		errs = append(errs, errors.New(
			"ingestion.extensions must not be empty",
		))
	}

	seen := make(map[string]struct{}, len(c.Extensions))

	for _, ext := range c.Extensions {
		if len(ext) < 2 ||
			!strings.HasPrefix(ext, ".") ||
			strings.ContainsAny(ext, `/\`) ||
			strings.Contains(ext[1:], ".") ||
			strings.TrimSpace(ext) != ext {

			errs = append(errs, fmt.Errorf(
				"invalid ingestion extension %q",
				ext,
			))
			continue
		}

		normalized := strings.ToLower(ext)

		if _, exists := seen[normalized]; exists {
			errs = append(errs, fmt.Errorf(
				"duplicate ingestion extension %q",
				ext,
			))
			continue
		}

		seen[normalized] = struct{}{}
	}

	return errors.Join(errs...)
}
