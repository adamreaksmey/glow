package fiber_test

import (
	"io"
	"net/http"
	"testing"

	"github.com/adamreaksmey/glow"
	"github.com/adamreaksmey/glow/glowtest"
	glowfiber "github.com/adamreaksmey/glow/integrations/fiber"
	glowhttp "github.com/adamreaksmey/glow/middleware/http"
	"github.com/gofiber/fiber/v2"
)

func TestMiddlewareLogsRequest(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()

	app := fiber.New()
	app.Use(glowfiber.Middleware(logger))
	app.Get("/users/:id", func(context *fiber.Ctx) error {
		return context.SendStatus(fiber.StatusOK)
	})

	response, err := app.Test(fiberRequest(http.MethodGet, "/users/9"), -1)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d", response.StatusCode)
	}

	logs.AssertLen(t, 1)
	logs.AssertFieldEquals(t, glowhttp.FieldMethod, http.MethodGet)
	logs.AssertFieldEquals(t, glowhttp.FieldStatus, http.StatusOK)
	logs.AssertLevel(t, glow.InfoLevel)
}

func TestMiddlewareSkipPaths(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()

	app := fiber.New()
	app.Use(glowfiber.Middleware(logger, glowhttp.WithSkipPaths("/healthz")))
	app.Get("/healthz", func(context *fiber.Ctx) error {
		return context.SendStatus(fiber.StatusOK)
	})

	response, err := app.Test(fiberRequest(http.MethodGet, "/healthz"), -1)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	logs.AssertEmpty(t)
}

func fiberRequest(method, target string) *http.Request {
	request, err := http.NewRequest(method, target, nil)
	if err != nil {
		panic(err)
	}
	return request
}
