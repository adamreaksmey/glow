package chi_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/adamreaksmey/glow"
	"github.com/adamreaksmey/glow/glowtest"
	glowchi "github.com/adamreaksmey/glow/integrations/chi"
	glowhttp "github.com/adamreaksmey/glow/middleware/http"
	"github.com/go-chi/chi/v5"
)

func TestMiddlewareLogsRequest(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()

	router := chi.NewRouter()
	router.Use(glowchi.Middleware(logger))
	router.Get("/users/{id}", func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	request := httptest.NewRequest(http.MethodGet, "/users/3", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	logs.AssertLen(t, 1)
	logs.AssertMessage(t, "GET /users/3")
	logs.AssertFieldEquals(t, glowhttp.FieldStatus, http.StatusOK)
	logs.AssertLevel(t, glow.InfoLevel)
}
