package cli

import (
	"encoding/json"
	"fmt"
	"forecast/internal/config"
	"forecast/internal/domain"
	"forecast/internal/ingestion"
	"forecast/internal/logger"
	"io"
	"log/slog"
	"os"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
)

type scanOptions struct {
	Directory string
	Recursive bool
	Output    string
}

type scanResult struct {
	Directory  string                 `json:"directory"`
	Count      int                    `json:"count"`
	TotalBytes int64                  `json:"total_bytes"`
	DurationMs int64                  `json:"duration_ms"`
	Files      []domain.FileCandidate `json:"files"`
}

func newScanCommand() *cobra.Command {
	var opts scanOptions
	cmd := &cobra.Command{
		Use:   "scan",
		Short: "Scan a directory or a file",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runScan(cmd, opts)
		},
	}

	cmd.Flags().StringVarP(&opts.Directory, "directory", "d", "", "Directory to scan")
	cmd.Flags().BoolVarP(&opts.Recursive, "recursive", "r", true, "Recursive scan")
	cmd.Flags().StringVarP(&opts.Output, "output", "o", "table", "Output format (table, json)")

	return cmd
}

func runScan(cmd *cobra.Command, opts scanOptions) error {
	if opts.Output != "table" && opts.Output != "json" {
		return fmt.Errorf("invalid output format: %s", opts.Output)
	}

	cfg, err := config.Load()

	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	directory := cfg.Storage.RawDir

	if cmd.Flags().Changed("directory") {
		directory = opts.Directory
	}

	if directory == "" {
		return fmt.Errorf("--directory is required")
	}

	if cmd.Flags().Changed("recursive") {
		cfg.Ingestion.Recursive = opts.Recursive
	}

	log, err := logger.New(cfg.Log, cmd.ErrOrStderr())

	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}

	log = log.With(slog.String("app", cfg.App.Name), slog.String("service", "forecastctl"), slog.String("component", "scanner"))

	root, err := os.OpenRoot(directory)

	if err != nil {
		return fmt.Errorf("open root directory: %w", err)
	}

	defer root.Close()

	scanner, err := ingestion.NewScanner(root.FS(), cfg.Ingestion)

	if err != nil {
		return fmt.Errorf("init ingestion: %w", err)
	}

	log.Debug("starting scan", slog.String("directory", directory), slog.Bool("recursive", cfg.Ingestion.Recursive))

	startedAt := time.Now()

	candidates, err := scanner.Scan(cmd.Context())

	if err != nil {
		return fmt.Errorf("scan: %w", err)
	}

	elapsed := time.Since(startedAt)

	var totalBytes int64
	for _, candidate := range candidates {
		totalBytes += candidate.Size
	}

	result := scanResult{
		Directory:  directory,
		Count:      len(candidates),
		TotalBytes: totalBytes,
		DurationMs: elapsed.Milliseconds(),
		Files:      candidates,
	}

	log.Info("directory scan completed", slog.String("directory", directory), slog.Int("file_count", result.Count), slog.Int64("total_bytes", result.TotalBytes), slog.Duration("duration", elapsed))

	return printScanResult(cmd.OutOrStdout(), result, opts.Output)
}

func printScanResult(
	out io.Writer,
	result scanResult,
	format string,
) error {
	switch format {
	case "json":
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")

		return encoder.Encode(result)

	case "table":
		return printScanTable(out, result)

	default:
		return fmt.Errorf("unsupported output format %q", format)
	}
}

func printScanTable(out io.Writer, result scanResult) error {
	w := tabwriter.NewWriter(out, 0, 0, 3, ' ', 0)

	if _, err := fmt.Fprintln(
		w,
		"PATH\tEXTENSION\tSIZE\tMODIFIED (UTC)",
	); err != nil {
		return err
	}

	for _, file := range result.Files {
		if _, err := fmt.Fprintf(
			w,
			"%s\t%s\t%s\t%s\n",
			file.Path,
			file.Extension,
			formatBytes(file.Size),
			file.ModifiedAt.UTC().Format(time.RFC3339),
		); err != nil {
			return err
		}
	}

	if err := w.Flush(); err != nil {
		return err
	}

	_, err := fmt.Fprintf(
		out,
		"\nFiles: %d\nTotal size: %s\nDuration: %d ms\n",
		result.Count,
		formatBytes(result.TotalBytes),
		result.DurationMs,
	)

	return err
}

func formatBytes(size int64) string {
	const unit = 1024

	if size < unit {
		return fmt.Sprintf("%d B", size)
	}

	divisor, exponent := int64(unit), 0

	for n := size / unit; n >= unit; n /= unit {
		divisor *= unit
		exponent++
	}

	return fmt.Sprintf(
		"%.2f %ciB",
		float64(size)/float64(divisor),
		"KMGTPE"[exponent],
	)
}
