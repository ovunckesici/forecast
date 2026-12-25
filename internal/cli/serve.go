package cli

import (
	"context"
	"errors"
	"fmt"
	"forecast/internal/catalog"
	"forecast/internal/config"
	"forecast/internal/resolver"
	"forecast/internal/server"
	"github.com/spf13/cobra"
	"net/http"
	"time"
)

func newServeCommand() *cobra.Command {
	var addr, dir string
	var tolerance, stale time.Duration
	cmd := &cobra.Command{Use: "serve", Short: "Serve cloud tiles and timeline", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		if dir == "" {
			dir = cfg.Storage.OutputDir
		}
		if !cmd.Flags().Changed("tolerance") {
			tolerance = cfg.Server.Tolerance
		}
		if !cmd.Flags().Changed("stale-after") {
			stale = cfg.Server.StaleAfter
		}
		if addr == "" {
			addr = cfg.Server.Address
		}
		if tolerance < 0 || stale <= 0 {
			return errors.New("invalid forecast time policy")
		}
		c, err := catalog.Open(dir)
		if err != nil {
			return err
		}
		defer c.Close()
		s := cfg.Server
		if s.OpenFiles < 1 || s.DirectoryCacheMB < 0 || s.TileCacheMB < 0 || s.DirectoryCacheMB > 1<<42 || s.TileCacheMB > 1<<42 {
			return errors.New("invalid server cache limits")
		}
		if s.CatalogRefresh <= 0 {
			return errors.New("server.catalog_refresh must be positive")
		}
		if err = c.Refresh(cmd.Context()); err != nil {
			return fmt.Errorf("load forecast catalog: %w", err)
		}
		handler := server.NewWithRefresh(resolver.Resolver{Catalog: c, Tolerance: tolerance, StaleAfter: stale}, s.OpenFiles, s.DirectoryCacheMB<<20, s.TileCacheMB<<20, s.CatalogRefresh)
		defer handler.Close()
		srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute}
		done := make(chan error, 1)
		go func() { done <- srv.ListenAndServe() }()
		fmt.Fprintln(cmd.OutOrStdout(), "Serving forecasts at http://"+addr)
		select {
		case err := <-done:
			return err
		case <-cmd.Context().Done():
			ctx, cancel := context.WithTimeout(context.Background(), cfg.App.ShutdownTimeout)
			defer cancel()
			return srv.Shutdown(ctx)
		}
	}}
	f := cmd.Flags()
	f.StringVar(&addr, "addr", "", "Listen address")
	f.StringVarP(&dir, "directory", "d", "", "Archive directory")
	f.DurationVar(&tolerance, "tolerance", 90*time.Minute, "Maximum time offset")
	f.DurationVar(&stale, "stale-after", 12*time.Hour, "Maximum fresh model age")
	return cmd
}
