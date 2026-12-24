package monitor

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc} }

// Register adds the monitor routes to g, which must already require a login.
func (h *Handler) Register(g *echo.Group) {
	g.GET("/monitors", h.list)
	g.POST("/monitors", h.create)
	g.GET("/monitors/:id", withID(h.get))
	g.PUT("/monitors/:id", withID(h.update))
	g.DELETE("/monitors/:id", withID(h.delete))
	g.POST("/monitors/:id/pause", withID(h.pause))
	g.POST("/monitors/:id/resume", withID(h.resume))
	g.GET("/monitors/:id/checks", withID(h.checks))
	g.GET("/monitors/:id/incidents", withID(h.incidents))
}

func (h *Handler) list(c *echo.Context) error {
	ms, err := h.svc.List(c.Request().Context())
	return reply(c, http.StatusOK, ms, err)
}

func (h *Handler) create(c *echo.Context) error {
	// fields missing from the body keep these; the same defaults as the table
	in := Settings{IntervalSeconds: 60, TimeoutMS: 10000, ExpectedStatus: 200}
	if err := c.Bind(&in); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	m, err := h.svc.Create(c.Request().Context(), in)
	return reply(c, http.StatusCreated, m, err)
}

func (h *Handler) get(c *echo.Context, id uuid.UUID) error {
	m, err := h.svc.Get(c.Request().Context(), id)
	return reply(c, http.StatusOK, m, err)
}

// update replaces all the settings: a missing field is 0 or "" and fails validation.
func (h *Handler) update(c *echo.Context, id uuid.UUID) error {
	var in Settings
	if err := c.Bind(&in); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	m, err := h.svc.Update(c.Request().Context(), id, in)
	return reply(c, http.StatusOK, m, err)
}

func (h *Handler) delete(c *echo.Context, id uuid.UUID) error {
	if err := h.svc.Delete(c.Request().Context(), id); err != nil {
		return httpError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *Handler) pause(c *echo.Context, id uuid.UUID) error {
	m, err := h.svc.SetPaused(c.Request().Context(), id, true)
	return reply(c, http.StatusOK, m, err)
}

func (h *Handler) resume(c *echo.Context, id uuid.UUID) error {
	m, err := h.svc.SetPaused(c.Request().Context(), id, false)
	return reply(c, http.StatusOK, m, err)
}

func (h *Handler) checks(c *echo.Context, id uuid.UUID) error {
	hours, err := echo.QueryParamOr(c, "hours", defaultHours)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "hours must be a number")
	}
	history, err := h.svc.History(c.Request().Context(), id, hours)
	return reply(c, http.StatusOK, history, err)
}

func (h *Handler) incidents(c *echo.Context, id uuid.UUID) error {
	is, err := h.svc.Incidents(c.Request().Context(), id)
	return reply(c, http.StatusOK, is, err)
}

// withID reads :id for the handlers that need it.
func withID(next func(*echo.Context, uuid.UUID) error) echo.HandlerFunc {
	return func(c *echo.Context) error {
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			return httpError(ErrNotFound)
		}
		return next(c, id)
	}
}

func reply(c *echo.Context, status int, body any, err error) error {
	if err != nil {
		return httpError(err)
	}
	return c.JSON(status, body)
}

func httpError(err error) error {
	var invalid ValidationError
	switch {
	case errors.As(err, &invalid):
		return echo.NewHTTPError(http.StatusBadRequest, invalid.Error())
	case errors.Is(err, ErrNotFound):
		return echo.NewHTTPError(http.StatusNotFound, err.Error())
	default:
		return err // 500
	}
}
