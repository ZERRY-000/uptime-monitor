// Command scheduler puts a job on the Redis stream for every monitor that is due.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"uptime-monitor/config"
	"uptime-monitor/internal/queue"
	"uptime-monitor/internal/scheduler"
	"uptime-monitor/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("scheduler stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	// Ctrl+C or SIGTERM (docker stop) cancels ctx
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()

	if err := queue.EnsureGroup(ctx, st.Redis); err != nil {
		return err
	}
	slog.Info("scheduler ready", "stream", queue.Stream)

	scheduler.New(st.DB, st.Redis).Run(ctx)
	slog.Info("scheduler stopped")
	return nil
}
