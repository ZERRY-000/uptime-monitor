package auth

import (
	"errors"
	"math"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"
)

const (
	cookieName = "token"
	emailKey   = "email" // where Require puts the user's email in the echo context
)

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResponse struct {
	Email string `json:"email"`
}

// LoginHandler (POST /auth/login) sets the token cookie.
func (a *Auth) LoginHandler(c *echo.Context) error {
	var req loginRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if req.Email == "" || req.Password == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "email and password are required")
	}

	token, err := a.Login(c.Request().Context(), req.Email, req.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		return echo.NewHTTPError(http.StatusUnauthorized, err.Error())
	}
	var tooMany *TooManyAttemptsError
	if errors.As(err, &tooMany) {
		c.Response().Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(tooMany.RetryAfter.Seconds()))))
		return echo.NewHTTPError(http.StatusTooManyRequests, tooMany.Error())
	}
	if err != nil {
		return err // 500
	}
	c.SetCookie(tokenCookie(token, int(TokenTTL.Seconds())))
	return c.JSON(http.StatusOK, userResponse{Email: a.email})
}

// LogoutHandler (POST /auth/logout) deletes the browser's cookie. The JWT itself can't be
// taken back: a copy of it works until it expires, or until JWT_SECRET changes.
func (a *Auth) LogoutHandler(c *echo.Context) error {
	c.SetCookie(tokenCookie("", -1))
	return c.NoContent(http.StatusNoContent)
}

// MeHandler (GET /auth/me) says who is logged in. Only for routes behind Require.
func (a *Auth) MeHandler(c *echo.Context) error {
	email, _ := c.Get(emailKey).(string)
	return c.JSON(http.StatusOK, userResponse{Email: email})
}

// Require is the middleware that lets only a logged-in user through.
func (a *Auth) Require(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		cookie, err := c.Cookie(cookieName)
		if err != nil {
			return echo.NewHTTPError(http.StatusUnauthorized, "not logged in")
		}
		email, err := a.verify(cookie.Value)
		if err != nil {
			return echo.NewHTTPError(http.StatusUnauthorized, "invalid or expired login")
		}
		c.Set(emailKey, email)
		return next(c)
	}
}

// tokenCookie is shared by login and logout: a browser only replaces a cookie whose name,
// path and domain match.
func tokenCookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     cookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,                  // seconds; negative deletes the cookie
		HttpOnly: true,                    // JavaScript can't read it, so XSS can't steal it
		Secure:   true,                    // HTTPS only; Chrome and Firefox also allow http://localhost
		SameSite: http.SameSiteStrictMode, // other sites' pages can't send it (CSRF)
	}
}
