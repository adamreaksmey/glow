package glow_test

import (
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
