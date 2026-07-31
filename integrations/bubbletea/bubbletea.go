// Package bubbletea integrates Glow with Charmbracelet Bubble Tea programs.
//
//	program := glowtea.NewProgram(logger, model)
//	if _, err := program.Run(); err != nil {
//		return err
//	}
//
// This module depends on github.com/charmbracelet/bubbletea and is not
// imported by the core glow package.
package bubbletea

import (
	"fmt"
	"io"
	"strings"

	"github.com/adamreaksmey/glow"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	defaultContextName = "TUI"
	fieldBytes         = "bytes"
)

// NewProgram constructs a Bubble Tea program and logs lifecycle start. Callers
// still own Run/Kill; use [Run] to also log completion and failures.
func NewProgram(logger *glow.Logger, model tea.Model, options ...tea.ProgramOption) *tea.Program {
	if logger != nil {
		logger.Context(defaultContextName).Info("program created")
	}
	return tea.NewProgram(model, options...)
}

// Run starts program, logs completion or failure, and returns Run's result.
func Run(logger *glow.Logger, program *tea.Program) (tea.Model, error) {
	if program == nil {
		return nil, fmt.Errorf("bubbletea: program is nil")
	}
	model, err := program.Run()
	if logger == nil {
		return model, err
	}
	requestLogger := logger.Context(defaultContextName)
	if err != nil {
		requestLogger.Error("program failed", glow.Err(err))
		return model, err
	}
	requestLogger.Info("program finished")
	return model, nil
}

// Writer returns an io.Writer that logs each Write as a Glow info message.
// Trailing newlines are trimmed. Empty writes are ignored.
func Writer(logger *glow.Logger) io.Writer {
	return &logWriter{logger: logger}
}

type logWriter struct {
	logger *glow.Logger
}

func (writer *logWriter) Write(payload []byte) (int, error) {
	if writer == nil || writer.logger == nil {
		return len(payload), nil
	}
	message := strings.TrimRight(string(payload), "\r\n")
	if message == "" {
		return len(payload), nil
	}
	writer.logger.Context(defaultContextName).Info(message, glow.Int(fieldBytes, len(payload)))
	return len(payload), nil
}
