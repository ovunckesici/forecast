package cli

import (
	"context"
	"errors"
	"fmt"
	"forecast/internal/config"
	"forecast/internal/decoder/grib"
	"forecast/internal/domain"
	"forecast/internal/ingestion"
	"forecast/internal/logger"
	"forecast/internal/pipeline"
	"io/fs"
	"log/slog"
	"os"
	"time"

	"github.com/spf13/cobra"
)

type watchOptions struct {
	HealthAddr        string
	HealthTimeout     time.Duration
	Publish           bool
	Output            publishOptions
	Directory         string
	Interval          time.Duration
	StabilityInterval time.Duration
	StableChecks      int
	Recursive         bool
}

func newWatchCommand() *cobra.Command {
	var opts watchOptions

	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Watch forecasts",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runWatch(cmd, opts)
		},
	}

	opts.Output.flags(cmd)
	cmd.Flags().StringVar(&opts.HealthAddr, "health-addr", "", "Optional HTTP address for watcher probes")
	cmd.Flags().DurationVar(&opts.HealthTimeout, "health-timeout", 15*time.Minute, "Maximum time without scan or publication progress")
	cmd.Flags().BoolVar(&opts.Publish, "publish", false, "Publish stable NetCDF or GRIB cloud frames")
	cmd.Flags().StringVarP(
		&opts.Directory,
		"directory",
		"d",
		"",
		"Directory containing forecast datasets",
	)

	cmd.Flags().DurationVarP(
		&opts.Interval,
		"interval",
		"i",
		0,
		"Interval between scans",
	)

	cmd.Flags().DurationVar(
		&opts.StabilityInterval,
		"stability-interval",
		0,
		"Minimum interval between stability observations",
	)

	cmd.Flags().IntVar(
		&opts.StableChecks,
		"stable-checks",
		0,
		"Required consecutive stable observations",
	)

	cmd.Flags().BoolVarP(
		&opts.Recursive,
		"recursive",
		"r",
		true,
		"Scan directories recursively",
	)

	return cmd
}

func applyWatchOptions(
	cmd *cobra.Command,
	cfg *config.Config,
	opts watchOptions,
) error {
	flags := cmd.Flags()

	if flags.Changed("directory") {
		cfg.Storage.RawDir = opts.Directory
	}

	if flags.Changed("interval") {
		cfg.Ingestion.ScanInterval = opts.Interval
	}

	if flags.Changed("stability-interval") {
		cfg.Ingestion.StabilityInterval = opts.StabilityInterval
	}

	if flags.Changed("stable-checks") {
		cfg.Ingestion.StableChecks = opts.StableChecks
	}

	if flags.Changed("recursive") {
		cfg.Ingestion.Recursive = opts.Recursive
	}

	cfg.Ingestion.Enabled = true

	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("validate watch options: %w", err)
	}

	return nil
}

func runWatch(cmd *cobra.Command, opts watchOptions) error {
	cfg, err := config.Load()

	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	if err := applyWatchOptions(cmd, cfg, opts); err != nil {
		return err
	}

	log, err := logger.New(cfg.Log, cmd.ErrOrStderr())

	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}

	log = log.With(
		slog.String("app", cfg.App.Name),
		slog.String("env", cfg.App.Env),
		slog.String("service", "forecastctl"),
		slog.String("command", "watch"),
	)

	root, err := os.OpenRoot(cfg.Storage.RawDir)
	if err != nil {
		return fmt.Errorf("open raw directory: %w", err)
	}
	defer root.Close()

	scanner, err := ingestion.NewScanner(
		root.FS(),
		cfg.Ingestion,
	)
	if err != nil {
		return fmt.Errorf("create scanner: %w", err)
	}

	tracker, err := ingestion.NewStabilityTracker(cfg.Ingestion)
	if err != nil {
		return fmt.Errorf("create stability tracker: %w", err)
	}

	fingerprint, err := ingestion.NewFingerprinter(root.FS())
	if err != nil {
		return err
	}
	health := ingestion.NewHealth(opts.HealthTimeout)
	var check func(context.Context) error
	var publisher *pipeline.Publisher
	if opts.Publish {
		publisher, err = opts.Output.open(cmd, cfg, health.Progress)
		if err != nil {
			return err
		}
		defer publisher.Close()
		check = publisher.Ready
	}
	handler := newWatchReadyHandler(log, root.FS(), fingerprint, publisher)
	watcher, err := ingestion.NewWatcher(
		scanner,
		tracker,
		cfg.Ingestion.ScanInterval,
		handler,
		log,
	)
	if err != nil {
		return fmt.Errorf("create watcher: %w", err)
	}

	log.Info("watching forecast directory",
		slog.String("directory", cfg.Storage.RawDir),
		slog.Duration("scan_interval", cfg.Ingestion.ScanInterval),
		slog.Duration("stability_interval", cfg.Ingestion.StabilityInterval),
		slog.Int("stable_checks", cfg.Ingestion.StableChecks),
		slog.Bool("recursive", cfg.Ingestion.Recursive),
	)

	return watcher.RunWithHealth(cmd.Context(), opts.HealthAddr, health, check)
}

func newWatchReadyHandler(log *slog.Logger, fsys fs.FS, fingerprint *ingestion.Fingerprinter, publisher *pipeline.Publisher) ingestion.ReadyHandler {
	return func(ctx context.Context, c domain.FileCandidate) error {
		format, err := ingestion.Inspect(ctx, fsys, c)
		if err != nil {
			return err
		}
		if publisher == nil {
			fp, err := fingerprint.Compute(ctx, c)
			if err != nil {
				return fmt.Errorf("fingerprint source %q: %w", c.Path, err)
			}
			log.InfoContext(ctx, "forecast source fingerprinted", "path", c.Path, "format", format.String(), "algorithm", string(fp.Algorithm), "checksum", fp.Checksum, "size_bytes", c.Size)
			return nil
		}
		err = publisher.Publish(ctx, fingerprint, c, format)
		if errors.Is(err, grib.ErrNoCloud) {
			log.WarnContext(ctx, "skipping GRIB without usable total cloud cover", "path", c.Path)
			return nil
		}
		return err
	}
}
