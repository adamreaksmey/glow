package glow

import (
	"io"
	"testing"
)

func BenchmarkDisabledLog(benchmark *testing.B) {
	logger := New(WithLevel(ErrorLevel), WithWriter(io.Discard))
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for index := 0; index < benchmark.N; index++ {
		logger.Info("disabled")
	}
}

func BenchmarkSimpleMessage(benchmark *testing.B) {
	logger := New(WithLevel(DebugLevel), WithWriter(io.Discard))
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for index := 0; index < benchmark.N; index++ {
		logger.Info("hello")
	}
}

func BenchmarkTypedFields(benchmark *testing.B) {
	logger := New(WithLevel(DebugLevel), WithWriter(io.Discard))
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for index := 0; index < benchmark.N; index++ {
		logger.Info("login", Int("id", 42), String("role", "admin"))
	}
}

func BenchmarkWithContext(benchmark *testing.B) {
	logger := New(WithLevel(DebugLevel), WithWriter(io.Discard)).
		Context("AuthService").
		With(String("requestID", "abc"))
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for index := 0; index < benchmark.N; index++ {
		logger.Info("ok")
	}
}
