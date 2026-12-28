package cli

import (
	"forecast/internal/config"
	"forecast/internal/domain"
	"forecast/internal/ingestion"
	"forecast/internal/pipeline"
	"github.com/spf13/cobra"
	"os"
	"path/filepath"
)

type publishOptions struct {
	pipeline.Options
	input, dir string
}

func (o *publishOptions) flags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.StringVarP(&o.dir, "output", "o", "", "Archive directory (defaults to configured output)")
	f.StringVar(&o.Binary, "pmtiles-binary", "go-pmtiles", "PMTiles executable")
	f.BoolVar(&o.DataTiles, "data-tiles", false, "Also publish lossless 257x257 TCC data grids")
	f.IntVar(&o.Priority, "priority", 100, "Source priority (regional 100, global 50)")
	f.IntVarP(&o.Workers, "workers", "w", 8, "Tile workers")
	f.IntVar(&o.MaxZoom, "max-zoom", 6, "Maximum zoom (regional 6, global 4)")
}

func (o publishOptions) open(cmd *cobra.Command, cfg *config.Config, progress func()) (*pipeline.Publisher, error) {
	if o.dir == "" {
		o.dir = cfg.Storage.OutputDir
	}
	o.ExplicitZoom = cmd.Flags().Changed("max-zoom")
	o.ExplicitPriority = cmd.Flags().Changed("priority")
	return pipeline.NewPublisher(o.dir, o.Options, cmd.OutOrStdout(), progress)
}
func newPublishCommand() *cobra.Command {
	var o publishOptions
	cmd := &cobra.Command{Use: "publish", Short: "Publish NetCDF or GRIB cloud frames", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		info, err := os.Stat(o.input)
		if err != nil {
			return err
		}
		fsys := os.DirFS(filepath.Dir(o.input))
		candidate := domain.FileCandidate{Path: filepath.Base(o.input), Size: info.Size(), ModifiedAt: info.ModTime()}
		format, err := ingestion.Inspect(cmd.Context(), fsys, candidate)
		if err != nil {
			return err
		}
		fp, err := ingestion.NewFingerprinter(fsys)
		if err != nil {
			return err
		}
		publisher, err := o.open(cmd, cfg, nil)
		if err != nil {
			return err
		}
		defer publisher.Close()
		return publisher.Publish(cmd.Context(), fp, candidate, format)
	}}
	o.flags(cmd)
	cmd.Flags().StringVarP(&o.input, "input", "i", "", "NetCDF or GRIB file")
	_ = cmd.MarkFlagRequired("input")
	return cmd
}
