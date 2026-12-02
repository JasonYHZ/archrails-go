package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"go-framework/internal/application"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := application.LoadConfigFromEnv()
	if err != nil {
		logger.Error("load startup config failed", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	app, err := application.NewApp(ctx, cfg, logger)
	if err != nil {
		logger.Error("assemble application failed", "error", err)
		os.Exit(1)
	}

	if err := app.Run(ctx); err != nil {
		logger.Error("application exited with error", "error", err)
		os.Exit(1)
	}
}
