package glow

import (
	"io"
	"testing"
)

// Allocation budgets are regression gates, not absolute guarantees.
// Writer I/O and OS/Go version differences can move numbers; keep headroom
// and document caveats in docs/PERFORMANCE.md.

const (
	allocBudgetDisabledLog       = 0.0
	allocBudgetSimpleMessage     = 12.0
	allocBudgetTypedFields       = 20.0
	allocBudgetWithContext       = 18.0
	allocBudgetDevelopmentOutput = 18.0
	allocBudgetJSONOutput        = 45.0
	allocBudgetCallerCapture     = 20.0
	allocBudgetFanout            = 50.0
	allocWarmupRuns              = 10
	allocMeasureRuns             = 1000
)

func TestAllocationBudgets(test *testing.T) {
	if testing.Short() {
		test.Skip("allocation budgets are skipped in short mode")
	}

	test.Run("disabled", func(test *testing.T) {
		logger := New(WithLevel(ErrorLevel), WithWriter(io.Discard))
		assertAllocBudget(test, allocBudgetDisabledLog, func() {
			logger.Info("disabled")
		})
	})

	test.Run("simple", func(test *testing.T) {
		logger := New(WithLevel(DebugLevel), WithWriter(io.Discard))
		assertAllocBudget(test, allocBudgetSimpleMessage, func() {
			logger.Info("hello")
		})
	})

	test.Run("typed_fields", func(test *testing.T) {
		logger := New(WithLevel(DebugLevel), WithWriter(io.Discard))
		assertAllocBudget(test, allocBudgetTypedFields, func() {
			logger.Info("login", Int("id", 42), String("role", "admin"))
		})
	})

	test.Run("with_context", func(test *testing.T) {
		logger := New(WithLevel(DebugLevel), WithWriter(io.Discard)).
			Context("AuthService").
			With(String("requestID", "abc"))
		assertAllocBudget(test, allocBudgetWithContext, func() {
			logger.Info("ok")
		})
	})

	test.Run("development", func(test *testing.T) {
		logger := New(
			WithLevel(DebugLevel),
			WithWriter(io.Discard),
			WithTheme(ThemeDefault),
			WithColor(false),
			WithService("api"),
		)
		assertAllocBudget(test, allocBudgetDevelopmentOutput, func() {
			logger.Info("hello", Int("id", 42))
		})
	})

	test.Run("json", func(test *testing.T) {
		logger := New(
			WithLevel(DebugLevel),
			WithHandler(NewJSONHandler(io.Discard)),
			WithService("api"),
		)
		assertAllocBudget(test, allocBudgetJSONOutput, func() {
			logger.Info("hello", Int("id", 42), String("role", "admin"))
		})
	})

	test.Run("caller", func(test *testing.T) {
		logger := New(WithLevel(DebugLevel), WithWriter(io.Discard))
		assertAllocBudget(test, allocBudgetCallerCapture, func() {
			logger.Info("ok", Caller())
		})
	})

	test.Run("fanout", func(test *testing.T) {
		logger := New(
			WithLevel(DebugLevel),
			WithHandler(NewDevelopmentHandler(io.Discard).SetColor(false)),
			WithHandler(NewJSONHandler(io.Discard)),
			WithService("api"),
		)
		assertAllocBudget(test, allocBudgetFanout, func() {
			logger.Info("hello", Int("id", 42))
		})
	})
}

func assertAllocBudget(test *testing.T, budget float64, run func()) {
	test.Helper()
	for range allocWarmupRuns {
		run()
	}
	average := testing.AllocsPerRun(allocMeasureRuns, run)
	if average > budget {
		test.Fatalf("allocs/op = %.2f, budget = %.2f", average, budget)
	}
}
