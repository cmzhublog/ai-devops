package main

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	migrations "github.com/cmzhublog/ai-devops/backend/db"
	"github.com/cmzhublog/ai-devops/backend/internal/agents"
	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/identity"
	"github.com/cmzhublog/ai-devops/backend/internal/integrations/cloudsync"
	"github.com/cmzhublog/ai-devops/backend/internal/integrations/ldapdirectory"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/config"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/secretbox"
	"github.com/cmzhublog/ai-devops/backend/internal/transport/httpapi"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("application stopped", "error", err.Error())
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
	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	if command == "probe" {
		if cfg.UnixSocket == "" {
			return errors.New("probe requires API_UNIX_SOCKET")
		}
		return httpapi.ProbeGateway(ctx, cfg.UnixSocket)
	}
	if command == "migrate" {
		db, err := sql.Open("pgx", cfg.DatabaseURL)
		if err != nil {
			return errors.New("database configuration invalid")
		}
		defer func() {
			if err := db.Close(); err != nil {
				log.Error("close migration database failed")
			}
		}()
		if err := migrations.Up(ctx, db); err != nil {
			return errors.New("database migration failed; inspect database availability and migration state")
		}
		log.Info("database migrations applied")
		return nil
	}
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return errors.New("database configuration invalid")
	}
	poolCfg.MaxConns = 12
	poolCfg.ConnConfig.ConnectTimeout = 5 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return errors.New("database connection failed")
	}
	defer pool.Close()
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err = pool.Ping(pingCtx)
	cancel()
	if err != nil {
		return errors.New("database is unavailable")
	}
	auth := authorization.NewService(dbgen.New(pool))
	service, err := identity.NewService(pool, auth)
	if err != nil {
		return err
	}
	if command == "bootstrap" || command == "bootstrap-if-empty" {
		password, err := os.ReadFile(os.Getenv("BOOTSTRAP_PASSWORD_FILE"))
		if err != nil {
			return errors.New("BOOTSTRAP_PASSWORD_FILE must refer to a readable private file")
		}
		initialize := service.Bootstrap
		if command == "bootstrap-if-empty" {
			initialize = service.BootstrapIfEmpty
		}
		if err := initialize(ctx, strings.TrimSpace(string(password))); err != nil {
			return err
		}
		log.Info("administrator initialization checked", "username", "admin")
		return nil
	}
	if path := os.Getenv("LDAP_CONFIG_FILE"); path != "" {
		directory, err := ldapdirectory.Load(path)
		if err != nil {
			return err
		}
		service.SetDirectory(directory)
	}
	if command != "serve" {
		return fmt.Errorf("unknown command: %s", command)
	}
	if cfg.UnixSocket == "" && (cfg.Certificate == "" || cfg.PrivateKey == "") {
		return errors.New("TLS_CERT_FILE and TLS_KEY_FILE are required; plaintext serving is disabled")
	}
	vault, err := secretbox.Load(os.Getenv("CLOUD_KEYRING_FILE"))
	if err != nil {
		return err
	}
	server := &http.Server{Addr: cfg.Address, Handler: httpapi.NewRouterWithServices(service, auth, cfg.Origins, log, pool, cloudsync.NewServiceWithCredentials(pool, vault), agents.NewService(pool, agents.PublicConfig{EnrollmentOrigin: cfg.AgentEnrollmentOrigin, AgentOrigin: cfg.AgentOrigin, ServerCA: cfg.AgentServerCA})), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}, ConnContext: httpapi.GatewayConnContext}
	serverErr := make(chan error, 1)
	if cfg.UnixSocket != "" {
		listener, err := httpapi.ListenGatewaySocket(cfg.UnixSocket)
		if err != nil {
			return err
		}
		go func() { serverErr <- server.Serve(listener) }()
		log.Info("gateway API starting", "socket", cfg.UnixSocket)
	} else {
		go func() { serverErr <- server.ListenAndServeTLS(cfg.Certificate, cfg.PrivateKey) }()
		log.Info("HTTPS API starting", "address", cfg.Address)
	}
	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown HTTPS API: %w", err)
		}
	}
	return nil
}
