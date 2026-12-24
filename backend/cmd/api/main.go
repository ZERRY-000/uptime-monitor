// Command api serves the HTTP API. `api hash-password` makes a value for AUTH_PASSWORD_HASH.
package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"

	"uptime-monitor/config"
	"uptime-monitor/internal/auth"
	"uptime-monitor/internal/monitor"
	"uptime-monitor/internal/router"
	"uptime-monitor/internal/store"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "hash-password" {
		if err := hashPassword(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		slog.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	authCfg, err := config.LoadAuth()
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

	sc := echo.StartConfig{
		Address:         ":" + cfg.Port,
		GracefulTimeout: 10 * time.Second,
		// without timeouts a slow client holds a connection open forever
		BeforeServeFunc: func(s *http.Server) error {
			s.ReadHeaderTimeout = 5 * time.Second
			s.ReadTimeout = 10 * time.Second
			s.WriteTimeout = 10 * time.Second
			s.IdleTimeout = 60 * time.Second
			return nil
		},
	}
	login := auth.New(authCfg, auth.NewRedisLimiter(st.Redis))
	monitors := monitor.NewHandler(monitor.NewService(monitor.NewRepository(st.DB)))
	return sc.Start(ctx, router.New(st, login, monitors))
}

// hashPassword reads a password from in and prints the line for .env. The password is typed,
// not passed as an argument, so it doesn't end up in the shell history.
func hashPassword(in io.Reader, out io.Writer) error {
	fmt.Fprint(os.Stderr, "Password (shown as you type): ")
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && err != io.EOF {
		return err
	}
	hash, err := auth.HashPassword(strings.TrimRight(line, "\r\n"))
	if err != nil {
		return err
	}
	// single quotes: without them .env treats the $ signs in the hash as variables
	_, err = fmt.Fprintf(out, "AUTH_PASSWORD_HASH='%s'\n", hash)
	return err
}
