package cli

import (
	"errors"
	"fmt"
	"forecast/internal/decoder/netcdf"
	"forecast/internal/pipeline"
	"forecast/internal/rendering/webp"
	"forecast/internal/tile"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type tileOptions struct {
	Input     string
	Output    string
	Variable  string
	TimeIndex int
	Palette   string
	Z         int
	X         int
	Y         int
	Size      int
}

func newTileCommand() *cobra.Command {
	var opts tileOptions

	cmd := &cobra.Command{
		Use:   "tile",
		Short: "Generate a Web Mercator XYZ forecast tile",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTile(cmd, opts)
		},
	}

	flags := cmd.Flags()

	flags.StringVarP(&opts.Input, "input", "i", "", "Input NetCDF dataset")
	flags.StringVarP(&opts.Output, "output", "o", "", "Output WebP tile")
	flags.StringVarP(&opts.Variable, "variable", "v", "tcc", "Forecast variable")
	flags.StringVarP(&opts.Palette, "palette", "p", "cloud", "Color palette")
	flags.IntVarP(&opts.TimeIndex, "time-index", "t", 0, "Forecast time index")

	flags.IntVarP(&opts.Z, "zoom", "z", -1, "XYZ zoom")
	flags.IntVarP(&opts.X, "x", "x", -1, "XYZ column")
	flags.IntVarP(&opts.Y, "y", "y", -1, "XYZ row")

	flags.IntVar(
		&opts.Size,
		"size",
		tile.DefaultTileSize,
		"Tile size (256 or 512)",
	)

	return cmd
}

func runTile(cmd *cobra.Command, opts tileOptions) error {
	if strings.TrimSpace(opts.Input) == "" {
		return errors.New("--input is required")
	}

	if strings.TrimSpace(opts.Output) == "" {
		return errors.New("--output is required")
	}

	if !strings.EqualFold(filepath.Ext(opts.Output), ".webp") {
		return errors.New("output must have .webp extension")
	}

	xyz, err := tile.NewXYZ(opts.Z, opts.X, opts.Y)
	if err != nil {
		return err
	}

	palette, err := resolvePalette(opts.Palette)
	if err != nil {
		return err
	}

	ctx := cmd.Context()

	if err := ctx.Err(); err != nil {
		return err
	}

	startedAt := time.Now()

	dataset, err := netcdf.Open(opts.Input)
	if err != nil {
		return err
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

	sourceGrid, err := pipeline.LoadRegularGrid(dataset, frame)
	if err != nil {
		return fmt.Errorf("create regular grid: %w", err)
	}

	generator, err := tile.NewGenerator(
		sourceGrid,
		palette,
		opts.Size,
	)
	if err != nil {
		return err
	}

	generationStartedAt := time.Now()

	result, err := generator.Generate(ctx, xyz)
	if err != nil {
		return fmt.Errorf("generate tile: %w", err)
	}

	generationDuration := time.Since(generationStartedAt)

	encodingStartedAt := time.Now()

	data, err := webp.EncodeLossless(result.Image)
	if err != nil {
		return fmt.Errorf("encode tile: %w", err)
	}

	encodingDuration := time.Since(encodingStartedAt)

	if err := ctx.Err(); err != nil {
		return err
	}

	if err := writeRenderedImage(opts.Output, data); err != nil {
		return fmt.Errorf("write tile: %w", err)
	}

	bounds, err := xyz.Bounds()
	if err != nil {
		return err
	}

	coverage := float64(result.ValidPixels) /
		float64(opts.Size*opts.Size) * 100

	_, err = fmt.Fprintf(
		cmd.OutOrStdout(),
		"Tile:        %s\n"+
			"Variable:    %s\n"+
			"Time index:  %d\n"+
			"Size:        %dx%d\n"+
			"West:        %.6f\n"+
			"East:        %.6f\n"+
			"North:       %.6f\n"+
			"South:       %.6f\n"+
			"Valid pixels: %d\n"+
			"Coverage:    %.2f%%\n"+
			"Image size:  %s\n"+
			"Generation:  %s\n"+
			"Encoding:    %s\n"+
			"Total:       %s\n"+
			"Output:      %s\n",
		xyz.String(),
		frame.Variable.Name,
		frame.TimeIndex,
		opts.Size,
		opts.Size,
		bounds.West,
		bounds.East,
		bounds.North,
		bounds.South,
		result.ValidPixels,
		coverage,
		formatBytes(int64(len(data))),
		generationDuration,
		encodingDuration,
		time.Since(startedAt),
		opts.Output,
	)

	return err
}
