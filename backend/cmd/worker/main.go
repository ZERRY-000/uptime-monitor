// Command worker reads check jobs from the Redis stream and probes the monitored URLs.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"uptime-monitor/config"
	"uptime-monitor/internal/queue"
	"uptime-monitor/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("worker stopped", "error", err)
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
	slog.Info("worker ready", "stream", queue.Stream, "group", queue.Group)

	// TODO: XREADGROUP, probe the URL (blocking private IPs, also after redirects), save, XACK
	<-ctx.Done()
	return nil
}
