package glowtest_test

import (
	"fmt"

	"github.com/adamreaksmey/glow"
	"github.com/adamreaksmey/glow/glowtest"
)

func ExampleNewLogger() {
	logger, capture := glowtest.NewLogger(glow.WithService("api"))
	logger.Context("AuthService").Info("User logged in", glow.Int("userId", 42))

	fmt.Println(capture.Len())
	last, _ := capture.Last()
	fmt.Println(last.Level, last.Context, last.Message)
	// Output:
	// 1
	// info AuthService User logged in
}
