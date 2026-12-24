package cli

import "github.com/spf13/cobra"

func newRootCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "forecastctl",
		Short:         "Forecast CLI is a tool for managing forecast data",
		Long:          "Forecast CLI provides tools for inspecting, processing and managing meteorological forecast datasets and PMTiles archives",
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	cmd.AddCommand(newServeCommand(), newPublishCommand(), newVersionCommand(), newConfigCommand(), newScanCommand(), newWatchCommand(), newRenderCommand(), newTileCommand(), newPyramidCommand())

	return cmd
}
