package cli

import (
	"errors"
	"fmt"
	"forecast/internal/decoder/netcdf"
	"forecast/internal/pipeline"
	"forecast/internal/tile"
	"os"
	"os/exec"

	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type pyramidOptions struct {
	Format, PMTilesBinary string
	Input                 string
	Output                string
	Variable              string
	TimeIndex             int
	Palette               string
	MinZoom               int
	MaxZoom               int
	Workers               int
	Size                  int
}

func newPyramidCommand() *cobra.Command {
	var opts pyramidOptions

	cmd := &cobra.Command{
		Use:   "pyramid",
		Short: "Generate a forecast XYZ tile pyramid",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPyramid(cmd, opts)
		},
	}

	flags := cmd.Flags()

	flags.StringVarP(&opts.Input, "input", "i", "", "Input NetCDF dataset")
	flags.StringVarP(&opts.Output, "output", "o", "", "Output directory or archive path")
	flags.StringVar(&opts.Format, "format", "directory", "Output format: directory, mbtiles or pmtiles")
	flags.StringVar(&opts.PMTilesBinary, "pmtiles-binary", "go-pmtiles", "Path to go-pmtiles")
	flags.StringVarP(&opts.Variable, "variable", "v", "tcc", "Forecast variable")
	flags.IntVarP(&opts.TimeIndex, "time-index", "t", 0, "Forecast time index")
	flags.StringVarP(&opts.Palette, "palette", "p", "cloud", "Color palette")

	flags.IntVar(&opts.MinZoom, "min-zoom", 0, "Minimum zoom")
	flags.IntVar(&opts.MaxZoom, "max-zoom", 6, "Maximum zoom")
	workers := runtime.GOMAXPROCS(0)
	if workers < 1 {
		workers = 1
	}
	flags.IntVarP(&opts.Workers, "workers", "w", workers, "Concurrent workers")
	flags.IntVar(&opts.Size, "size", 256, "Tile size")

	return cmd
}

func runPyramid(
	cmd *cobra.Command,
	opts pyramidOptions,
) error {
	if strings.TrimSpace(opts.Input) == "" {
		return errors.New("--input is required")
	}

	if strings.TrimSpace(opts.Output) == "" {
		return errors.New("--output is required")
	}

	ctx := cmd.Context()

	if err := ctx.Err(); err != nil {
		return err
	}

	switch opts.Format {
	case "directory", "mbtiles":
	case "pmtiles":
		if _, err := exec.LookPath(opts.PMTilesBinary); err != nil {
			return fmt.Errorf("locate --pmtiles-binary: %w", err)
		}
		if _, err := os.Lstat(opts.Output); err == nil {
			return fmt.Errorf("%s: %w", opts.Output, os.ErrExist)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	default:
		return fmt.Errorf("unsupported output format %q", opts.Format)
	}
	palette, err := resolvePalette(opts.Palette)
	if err != nil {
		return err
	}

	dataset, err := netcdf.Open(opts.Input)
	if err != nil {
		return fmt.Errorf("open dataset: %w", err)
	}
	defer dataset.Close()

	frame, err := dataset.ReadFrame(
		opts.Variable,
		opts.TimeIndex,
	)
	if err != nil {
		return fmt.Errorf("decode frame: %w", err)
	}

	if frame.Variable.Units != "0-1" {
		return fmt.Errorf(
			"cloud palette requires units 0-1, got %q",
			frame.Variable.Units,
		)
	}

	source, err := pipeline.LoadRegularGrid(dataset, frame)
	if err != nil {
		return err
	}

	west, south, east, north := source.GeographicBounds()

	bounds := tile.Bounds{
		West:  west,
		South: south,
		East:  east,
		North: north,
	}

	generator, err := tile.NewGenerator(
		source,
		palette,
		opts.Size,
	)
	if err != nil {
		return err
	}

	pyramid, err := tile.NewPyramid(
		generator,
		tile.PyramidOptions{
			MinZoom: opts.MinZoom,
			MaxZoom: opts.MaxZoom,
			Workers: opts.Workers,
		},
	)
	if err != nil {
		return err
	}

	ranges, err := tile.CalculatePyramidCoverage(
		bounds,
		opts.MinZoom,
		opts.MaxZoom,
	)
	if err != nil {
		return err
	}

	out := cmd.OutOrStdout()

	fmt.Fprintf(out, "Variable:    %s\n", frame.Variable.Name)
	fmt.Fprintf(out, "Time index:  %d\n", frame.TimeIndex)
	fmt.Fprintf(out, "Source grid: %dx%d\n", frame.Width, frame.Height)
	fmt.Fprintf(out, "Workers:     %d\n", opts.Workers)
	fmt.Fprintf(out, "Tile size:   %d\n", opts.Size)
	fmt.Fprintln(out)

	for _, r := range ranges {
		fmt.Fprintf(
			out,
			"z=%-2d x=%d..%d y=%d..%d tiles=%d\n",
			r.Zoom,
			r.MinX,
			r.MaxX,
			r.MinY,
			r.MaxY,
			r.Count(),
		)
	}

	fmt.Fprintf(
		out,
		"\nTotal candidates: %d\n\n",
		tile.CountTiles(ranges),
	)

	start := time.Now()
	stats, err := pipeline.GenerateOutput(ctx, pyramid, bounds, pipeline.Output{
		Format: opts.Format, PMTilesBinary: opts.PMTilesBinary, Output: opts.Output, Variable: opts.Variable, MinZoom: opts.MinZoom, MaxZoom: opts.MaxZoom, TimeIndex: opts.TimeIndex,
	})
	if err != nil {
		return err
	}
	elapsed := time.Since(start)
	var throughput float64

	if elapsed > 0 {
		throughput = float64(stats.Written) /
			elapsed.Seconds()
	}

	_, err = fmt.Fprintf(
		out,
		"Written:     %d\n"+
			"Skipped:     %d\n"+
			"WebP bytes:  %s\n"+
			"Duration:    %s\n"+
			"Throughput:  %.2f tiles/sec\n"+
			"Output:      %s\n",
		stats.Written,
		stats.Skipped,
		formatBytes(stats.Bytes),
		elapsed,
		throughput,
		opts.Output,
	)

	return err
}
