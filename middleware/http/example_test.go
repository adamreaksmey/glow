package http_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"

	"github.com/adamreaksmey/glow"
	glowhttp "github.com/adamreaksmey/glow/middleware/http"
)

func ExampleMiddleware() {
	logger := glow.New(glow.WithWriter(io.Discard))
	mux := http.NewServeMux()
	mux.HandleFunc("/users", func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	handler := glowhttp.Middleware(logger)(mux)
	request := httptest.NewRequest(http.MethodGet, "/users", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	fmt.Println(recorder.Code)
	// Output: 200
}
