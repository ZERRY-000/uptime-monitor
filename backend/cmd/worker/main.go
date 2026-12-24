// Command worker reads check jobs from the Redis stream and probes the monitored URLs.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"uptime-monitor/config"
	"uptime-monitor/internal/discord"
	"uptime-monitor/internal/probe"
	"uptime-monitor/internal/queue"
	"uptime-monitor/internal/store"
	"uptime-monitor/internal/worker"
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
	host, err := os.Hostname()
	if err != nil {
		return err
	}
	// every container has its own hostname; the pid tells apart workers on the same machine
	name := fmt.Sprintf("%s-%d", host, os.Getpid())
	slog.Info("worker ready", "stream", queue.Stream, "group", queue.Group, "name", name)

	var wg sync.WaitGroup
	if cfg.DiscordWebhookURL == "" {
		slog.Info("alerts are off: DISCORD_WEBHOOK_URL is empty")
	} else {
		hook, err := discord.New(cfg.DiscordWebhookURL)
		if err != nil {
			return err
		}
		wg.Go(func() { worker.NewAlerter(st.DB, hook).Run(ctx) })
	}
	worker.New(st.DB, queue.NewConsumer(st.Redis, name), probe.New(probe.IsPublic)).Run(ctx)
	wg.Wait()
	slog.Info("worker stopped")
	return nil
}
