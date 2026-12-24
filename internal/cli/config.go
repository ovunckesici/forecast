package cli

import (
	"encoding/json"
	"fmt"
	"forecast/internal/config"

	"github.com/spf13/cobra"
)

func newConfigCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Print the forecast configuration",
	}

	cmd.AddCommand(
		newConfigShowCommand(), newConfigValidateCommand())
	return cmd
}

func newConfigValidateCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Validate configuration",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := config.Load(); err != nil {
				return fmt.Errorf("could not load config: %w", err)
			}

			_, err := fmt.Fprintln(cmd.OutOrStdout(), "config is valid")

			return err
		},
	}
}

func newConfigShowCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Show configuration",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()

			if err != nil {
				return fmt.Errorf("could not load config: %w", err)
			}

			output := struct {
				App       config.AppConfig       `json:"app"`
				Log       config.LogConfig       `json:"log"`
				Storage   config.StorageConfig   `json:"storage"`
				Ingestion config.IngestionConfig `json:"ingestion"`
			}{
				App:       cfg.App,
				Log:       cfg.Log,
				Storage:   cfg.Storage,
				Ingestion: cfg.Ingestion,
			}

			encoder := json.NewEncoder(cmd.OutOrStdout())
			encoder.SetIndent("", "  ")

			return encoder.Encode(output)
		},
	}
}
