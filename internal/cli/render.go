package cli

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"forecast/internal/decoder/netcdf"
	"forecast/internal/rendering"
	"forecast/internal/rendering/webp"
)

type renderOptions struct {
	Input, Output, Variable, Palette string
	TimeIndex                        int
}

func newRenderCommand() *cobra.Command {
	var opts renderOptions
	cmd := &cobra.Command{
		Use: "render", Short: "Render a normalized NetCDF cloud frame as a north-up lossless WebP",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runRender(cmd, opts) },
	}
	flags := cmd.Flags()
	flags.StringVarP(&opts.Input, "input", "i", "", "Input NetCDF dataset")
	flags.StringVarP(&opts.Output, "output", "o", "", "New WebP file (no overwrite)")
	flags.StringVarP(&opts.Variable, "variable", "v", "tcc", "Cloud fraction variable (units 0-1)")
	flags.IntVarP(&opts.TimeIndex, "time-index", "t", 0, "Zero-based time index")
	flags.StringVarP(&opts.Palette, "palette", "p", "cloud", "Color palette (cloud, grayscale)")
	return cmd
}

func resolvePalette(name string) (rendering.Palette, error) {
	switch strings.ToLower(name) {
	case "cloud":
		return rendering.CloudOverlay, nil
	case "grayscale":
		return rendering.CloudGrayscale, nil
	default:
		return nil, fmt.Errorf("unsupported palette %q", name)
	}
}

func axisAscending(values []float64) (bool, error) {
	if len(values) < 2 {
		return false, errors.New("need at least two coordinates")
	}
	ascending := values[1] > values[0]
	for i, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false, fmt.Errorf("non-finite coordinate at index %d", i)
		}
		if i > 0 && (v == values[i-1] || (v > values[i-1]) != ascending) {
			return false, fmt.Errorf("non-monotonic coordinate at index %d", i)
		}
	}
	return ascending, nil
}

func rasterOrientation(ds *netcdf.Dataset, frame *netcdf.Frame) (rendering.RasterOptions, error) {
	var opts rendering.RasterOptions
	dims := frame.Variable.Dimensions
	if len(dims) != 3 {
		return opts, netcdf.ErrInvalidFrameDimensions
	}
	for i, length := range []int{frame.Height, frame.Width} {
		name := dims[i+1].Name
		values, err := ds.ReadCoordinate(name)
		if err != nil {
			return opts, fmt.Errorf("read %q: %w", name, err)
		}
		if len(values) != length {
			return opts, fmt.Errorf("coordinate %q length mismatch", name)
		}
		ascending, err := axisAscending(values)
		if err != nil {
			return opts, fmt.Errorf("coordinate %q: %w", name, err)
		}
		if i == 0 {
			opts.FlipY = ascending
		} else {
			opts.FlipX = !ascending
		}
	}
	return opts, nil
}

func renderFrame(ctx context.Context, opts renderOptions) (*netcdf.Frame, []byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	palette, err := resolvePalette(opts.Palette)
	if err != nil {
		return nil, nil, err
	}
	ds, err := netcdf.Open(opts.Input)
	if err != nil {
		return nil, nil, err
	}
	defer ds.Close()
	frame, err := ds.ReadFrame(opts.Variable, opts.TimeIndex)
	if err != nil {
		return nil, nil, fmt.Errorf("decode frame: %w", err)
	}
	if frame.Variable.Units != "0-1" {
		return nil, nil, fmt.Errorf("cloud palette requires units 0-1, got %q", frame.Variable.Units)
	}
	orientation, err := rasterOrientation(ds, frame)
	if err != nil {
		return nil, nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	img, err := rendering.Render(frame.Values, frame.Width, frame.Height, palette, orientation)
	if err != nil {
		return nil, nil, fmt.Errorf("render raster: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	data, err := webp.EncodeLossless(img)
	if err != nil {
		return nil, nil, fmt.Errorf("encode WebP: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	return frame, data, nil
}

func writeRenderedImage(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

func runRender(cmd *cobra.Command, opts renderOptions) error {
	if strings.TrimSpace(opts.Input) == "" {
		return errors.New("--input is required")
	}
	if strings.TrimSpace(opts.Output) == "" {
		return errors.New("--output is required")
	}
	if !strings.EqualFold(filepath.Ext(opts.Output), ".webp") {
		return errors.New("output must have .webp extension")
	}
	if opts.TimeIndex < 0 {
		return errors.New("time index must not be negative")
	}
	start := time.Now()
	frame, data, err := renderFrame(cmd.Context(), opts)
	if err != nil {
		return err
	}
	stats, err := frame.Statistics()
	if err != nil {
		return err
	}
	if err := writeRenderedImage(opts.Output, data); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), `Variable:    %s
Time index:  %d
Dimensions:  %dx%d
Grid points: %d
Minimum:     %.6f
Maximum:     %.6f
Mean:        %.8f
Palette:     %s
Encoder:     libwebp %s
Image size:  %s
Output:      %s
Duration:    %s
`, frame.Variable.Name, frame.TimeIndex, frame.Width, frame.Height, frame.Len(), stats.Minimum, stats.Maximum, stats.Mean, opts.Palette, webp.Version(), formatBytes(int64(len(data))), opts.Output, time.Since(start))
	return err
}
