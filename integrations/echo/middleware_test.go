package echo_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/adamreaksmey/glow"
	"github.com/adamreaksmey/glow/glowtest"
	glowecho "github.com/adamreaksmey/glow/integrations/echo"
	glowhttp "github.com/adamreaksmey/glow/middleware/http"
	"github.com/labstack/echo/v4"
)

func TestMiddlewareLogsRequest(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()

	server := echo.New()
	server.Use(glowecho.Middleware(logger))
	server.GET("/users/:id", func(context echo.Context) error {
		return context.NoContent(http.StatusOK)
	})

	request := httptest.NewRequest(http.MethodGet, "/users/7", nil)
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, request)

	logs.AssertLen(t, 1)
	logs.AssertMessage(t, "GET /users/:id")
	logs.AssertFieldEquals(t, glowhttp.FieldStatus, http.StatusOK)
	logs.AssertLevel(t, glow.InfoLevel)
}

func TestMiddlewareSkipPaths(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()

	server := echo.New()
	server.Use(glowecho.Middleware(logger, glowhttp.WithSkipPaths("/healthz")))
	server.GET("/healthz", func(context echo.Context) error {
		return context.NoContent(http.StatusOK)
	})

	server.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	logs.AssertEmpty(t)
}
