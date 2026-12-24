// Package router builds the HTTP server and its routes.
package router

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"uptime-monitor/internal/auth"
	"uptime-monitor/internal/monitor"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

func New(deps Pinger, a *auth.Auth, monitors *monitor.Handler) *echo.Echo {
	e := echo.New()
	e.Use(middleware.Recover())
	e.Use(middleware.BodyLimit(64 << 10)) // bytes; requests here are small JSON

	// liveness: the process answers
	e.GET("/healthz", func(c *echo.Context) error { return c.String(http.StatusOK, "ok") })

	// readiness: Postgres and Redis answer too
	e.GET("/readyz", func(c *echo.Context) error {
		ctx, cancel := context.WithTimeout(c.Request().Context(), 2*time.Second)
		defer cancel()
		if err := deps.Ping(ctx); err != nil {
			slog.Error("not ready", "error", err)
			return c.String(http.StatusServiceUnavailable, "not ready")
		}
		return c.String(http.StatusOK, "ready")
	})

	e.POST("/auth/login", a.LoginHandler)
	e.POST("/auth/logout", a.LogoutHandler)

	// Everything in this group needs a login. It also catches unknown paths,
	// so without a login those answer 401 too.
	private := e.Group("", a.Require)
	private.GET("/auth/me", a.MeHandler)
	monitors.Register(private)
	return e
}
