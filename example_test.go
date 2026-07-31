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
		glow.WithExitFunc(func(int) {}),
	)

	auth := logger.Context("AuthService")
	auth.Info("User logged in", glow.Int("id", 42), glow.String("role", "admin"))
	// Output:
	// info User logged in
}
