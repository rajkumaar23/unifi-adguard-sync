package main

import (
	"flag"
	"log/slog"
	"os"

	"github.com/joho/godotenv"
	"unifi-adguard-sync/internal/config"
	"unifi-adguard-sync/internal/sync"
)

func main() {
	debug := flag.Bool("debug", false, "set log level to debug and print all clients from both services")
	reset := flag.Bool("reset", false, "delete all existing AdGuard clients before syncing")
	flag.Parse()

	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))

	if err := godotenv.Load(); err == nil {
		slog.Debug("loaded .env file")
	}

	cfg, err := config.Load()
	if err != nil {
		slog.Error("config error", "err", err)
		os.Exit(1)
	}

	if err := sync.Run(cfg, *reset); err != nil {
		slog.Error("sync failed", "err", err)
		os.Exit(1)
	}
}
