package mirror

import (
	"context"
	"io"

	mirrorexport "github.com/kumbuka-me/cli/internal/mirror"

	appkitlogging "github.com/containeroo/appkit/logging"
)

// Run opens PostgreSQL and writes a complete mirror into the configured output directory.
func Run(ctx context.Context, cfg Config, stdout io.Writer) error {
	logger := appkitlogging.Setup(cfg.LogFormat, false, stdout).With("component", "mirror")
	database, err := mirrorexport.OpenPostgres(ctx, cfg.DatabaseURL.Reveal())
	if err != nil {
		return err
	}
	defer database.Close()

	if err := mirrorexport.Export(ctx, database, cfg.OutputDir); err != nil {
		return err
	}

	logger.Info("mirror complete", "event", "mirror_complete", "output", cfg.OutputDir)

	return nil
}
