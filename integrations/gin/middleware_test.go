package gin_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/adamreaksmey/glow"
	"github.com/adamreaksmey/glow/glowtest"
	glowgin "github.com/adamreaksmey/glow/integrations/gin"
	glowhttp "github.com/adamreaksmey/glow/middleware/http"
	"github.com/gin-gonic/gin"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

func TestMiddlewareLogsRequest(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()

	router := gin.New()
	router.Use(glowgin.Middleware(logger))
	router.GET("/users/:id", func(context *gin.Context) {
		context.Status(http.StatusOK)
	})

	request := httptest.NewRequest(http.MethodGet, "/users/42", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	logs.AssertLen(t, 1)
	logs.AssertMessage(t, "GET /users/:id")
	logs.AssertFieldEquals(t, glowhttp.FieldStatus, http.StatusOK)
	logs.AssertLevel(t, glow.InfoLevel)
}

func TestMiddlewareSkipPaths(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()

	router := gin.New()
	router.Use(glowgin.Middleware(logger, glowhttp.WithSkipPaths("/healthz")))
	router.GET("/healthz", func(context *gin.Context) {
		context.Status(http.StatusOK)
	})

	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	logs.AssertEmpty(t)
}
