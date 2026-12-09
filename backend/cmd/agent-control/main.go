package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/agents"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/config"
	"github.com/cmzhublog/ai-devops/backend/internal/transport/httpapi"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("agent control stopped", "error", err)
		os.Exit(1)
	}
}
func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.UnixSocket == "" {
		return errors.New("agent control requires a dedicated gateway Unix socket")
	}
	if len(os.Args) > 1 && os.Args[1] == "probe" {
		return httpapi.ProbeGateway(ctx, cfg.UnixSocket)
	}
	issuer, err := agents.LoadIssuer(os.Getenv("AGENT_CA_CERT_FILE"), os.Getenv("AGENT_CA_KEY_FILE"))
	if err != nil {
		return err
	}
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return errors.New("invalid agent database configuration")
	}
	poolCfg.MaxConns = 8
	poolCfg.ConnConfig.ConnectTimeout = 5 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	listener, err := httpapi.ListenGatewaySocket(cfg.UnixSocket)
	if err != nil {
		return err
	}
	service := agents.NewService(pool, agents.PublicConfig{})
	server := &http.Server{Handler: httpapi.NewAgentControlRouter(service, issuer, log), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10, ConnContext: httpapi.GatewayConnContext}
	result := make(chan error, 1)
	go func() { result <- server.Serve(listener) }()
	select {
	case err := <-result:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
	return nil
}
