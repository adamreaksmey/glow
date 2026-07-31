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

func BenchmarkDevelopmentOutput(benchmark *testing.B) {
	logger := New(
		WithLevel(DebugLevel),
		WithWriter(io.Discard),
		WithTheme(ThemeDefault),
		WithColor(false),
		WithService("api"),
	)
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for index := 0; index < benchmark.N; index++ {
		logger.Info("hello", Int("id", 42))
	}
}

func BenchmarkJSONOutput(benchmark *testing.B) {
	logger := New(
		WithLevel(DebugLevel),
		WithHandler(NewJSONHandler(io.Discard)),
		WithService("api"),
	)
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for index := 0; index < benchmark.N; index++ {
		logger.Info("hello", Int("id", 42), String("role", "admin"))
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

func BenchmarkCallerCapture(benchmark *testing.B) {
	logger := New(WithLevel(DebugLevel), WithWriter(io.Discard))
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for index := 0; index < benchmark.N; index++ {
		logger.Info("ok", Caller())
	}
}

func BenchmarkFanout(benchmark *testing.B) {
	logger := New(
		WithLevel(DebugLevel),
		WithHandler(NewDevelopmentHandler(io.Discard).SetColor(false)),
		WithHandler(NewJSONHandler(io.Discard)),
		WithService("api"),
	)
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for index := 0; index < benchmark.N; index++ {
		logger.Info("hello", Int("id", 42))
	}
}
