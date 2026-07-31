package glow

import "testing"

func TestVersion(test *testing.T) {
	test.Parallel()
	if Version != "v1.0.0" {
		test.Fatalf("Version = %q, want v1.0.0", Version)
	}
}
