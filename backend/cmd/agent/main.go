package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/cmzhublog/ai-devops/backend/internal/agentproto"
	"github.com/cmzhublog/ai-devops/backend/internal/hostagent"
)

func main() {
	configPath := flag.String("config", "/etc/ai-devops-agent/config.json", "root-managed JSON configuration")
	version := flag.Bool("version", false, "print version")
	flag.Parse()
	if *version {
		fmt.Println(agentproto.AgentVersion)
		return
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	config, err := hostagent.LoadConfig(*configPath)
	if err != nil {
		log.Error("configuration rejected")
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := hostagent.Run(ctx, config, log); err != nil {
		log.Error("agent stopped", "error", err)
		os.Exit(1)
	}
}
