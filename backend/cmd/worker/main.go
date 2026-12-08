package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/platform/config"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("maintenance worker stopped", "error", err.Error())
		os.Exit(1)
	}
}

// This first worker only removes expired authentication data. Persistent jobs
// and Outbox delivery are introduced with the asset and workflow modules.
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
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		attempt, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := q.PruneExpiredSessions(attempt)
		if err == nil {
			err = q.PruneExpiredLimits(attempt)
		}
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Error("expired authentication cleanup failed")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
