package glow_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"

	"github.com/adamreaksmey/glow"
)

func Example() {
	logger := glow.New(
		glow.WithService("api"),
		glow.WithLevel(glow.InfoLevel),
		glow.WithWriter(os.Stdout),
		glow.WithTheme(glow.ThemeClassic),
		glow.WithColor(false),
		glow.WithExitFunc(func(int) {}),
	)

	auth := logger.Context("AuthService")
	auth.Info("User logged in", glow.Int("id", 42), glow.String("role", "admin"))
	// Output:
	// INFO [AuthService] User logged in
	//   id:   42
	//   role: admin
}

func ExampleFanout() {
	var development bytes.Buffer
	var jsonOut bytes.Buffer

	logger := glow.New(
		glow.WithService("api"),
		glow.WithHandler(glow.NewDevelopmentHandler(&development).
			SetTheme(glow.ThemeClassic).
			SetColor(false)),
		glow.WithHandler(glow.NewJSONHandler(&jsonOut)),
	)
	logger.Info("dual sink")

	fmt.Print(development.String())
	// Output:
	// INFO dual sink
}

func ExampleSensitive() {
	logger := glow.New(
		glow.WithService("api"),
		glow.WithWriter(os.Stdout),
		glow.WithTheme(glow.ThemeClassic),
		glow.WithColor(false),
	)
	logger.Info("API request", glow.Sensitive("apiKey", "super-secret"))
	// Output:
	// INFO API request
	//   apiKey: [REDACTED]
}

func ExampleWithSampling() {
	logger := glow.New(
		glow.WithLevel(glow.DebugLevel),
		glow.WithSampling(glow.DebugLevel, 0),
		glow.WithWriter(os.Stdout),
		glow.WithTheme(glow.ThemeClassic),
		glow.WithColor(false),
		glow.WithService("api"),
	)
	logger.Debug("sampled out")
	logger.Info("always kept when unconfigured")
	// Output:
	// INFO always kept when unconfigured
}

func ExampleNewHandler() {
	var output bytes.Buffer
	handler := glow.NewHandler(
		glow.WithService("api"),
		glow.WithHandler(glow.NewDevelopmentHandler(&output).
			SetTheme(glow.ThemeClassic).
			SetColor(false)),
	)
	slog.New(handler).Info("via slog", "role", "admin")
	fmt.Print(output.String())
	// Output:
	// INFO via slog
	//   role: admin
}

func ExampleTraceID() {
	logger := glow.New(
		glow.WithService("api"),
		glow.WithWriter(os.Stdout),
		glow.WithTheme(glow.ThemeClassic),
		glow.WithColor(false),
	)
	logger = logger.With(glow.TraceID("abc-123-def"), glow.SpanID("xyz-789"))
	logger.Context("AuthService").Info("Processing request")
	// Output:
	// INFO [AuthService] Processing request
	//   traceID: abc-123-def
	//   spanID:  xyz-789
}

func ExampleNewJSONHandler() {
	var output bytes.Buffer
	logger := glow.New(
		glow.WithService("api"),
		glow.WithHandler(glow.NewJSONHandler(&output)),
	)
	logger.Context("AuthService").Info("User logged in", glow.Int("id", 42))

	var payload map[string]any
	if err := json.Unmarshal(output.Bytes(), &payload); err != nil {
		panic(err)
	}
	fmt.Println(payload["level"], payload["message"], payload["id"])
	// Output:
	// info User logged in 42
}

func ExampleLogger_With() {
	logger := glow.New(
		glow.WithService("api"),
		glow.WithWriter(os.Stdout),
		glow.WithTheme(glow.ThemeClassic),
		glow.WithColor(false),
	)
	request := logger.With(glow.String("requestID", "req-1"))
	request.Info("accepted")
	// Output:
	// INFO accepted
	//   requestID: req-1
}
