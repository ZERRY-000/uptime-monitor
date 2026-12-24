// Package router builds the HTTP server and its routes.
package router

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

func New(deps Pinger) *echo.Echo {
	e := echo.New()
	e.Use(middleware.Recover())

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
	return e
}
