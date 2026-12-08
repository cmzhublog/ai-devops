package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/integrations/cloudsync"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/config"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/secretbox"
	"github.com/cmzhublog/ai-devops/backend/internal/plugins/aliyun"
	"github.com/cmzhublog/ai-devops/backend/internal/workflow"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("maintenance worker stopped", "error", err.Error())
		os.Exit(1)
	}
}

// Maintenance and database-only Outbox delivery resume from persisted state.
func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return errors.New("initialize maintenance database")
	}
	defer pool.Close()
	q := dbgen.New(pool)
	vault, err := secretbox.Load(os.Getenv("CLOUD_KEYRING_FILE"))
	if err != nil {
		return err
	}
	cloudRegistry := aliyun.RegistryWithCredentials(os.Getenv("CLOUD_CREDENTIALS_DIR"), cloudsync.NewServiceWithCredentials(pool, vault).ResolveCredentials)
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		attempt, cancel := context.WithTimeout(ctx, 50*time.Second)
		err := q.PruneExpiredSessions(attempt)
		if err == nil {
			err = q.PruneExpiredLimits(attempt)
		}
		if err == nil {
			err = workflow.ProcessNotifications(attempt, pool)
		}
		if err == nil {
			err = cloudsync.ProcessSchedules(attempt, pool, time.Now())
		}
		if err == nil {
			err = cloudsync.ProcessOne(attempt, pool, cloudRegistry)
		}
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Error("maintenance cycle failed")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
