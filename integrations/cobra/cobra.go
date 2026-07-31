// Package cobra integrates Glow with spf13/cobra command execution.
//
//	root := &cobra.Command{Use: "app"}
//	root.PersistentPreRunE = glowcobra.PersistentPreRunE(logger)
//	err := glowcobra.Execute(logger, root)
//
// This module depends on github.com/spf13/cobra and is not imported by the
// core glow package.
package cobra

import (
	"fmt"
	"time"

	"github.com/adamreaksmey/glow"
	"github.com/spf13/cobra"
)

const (
	defaultContextName = "CLI"
	fieldCommand       = "command"
	fieldArgs          = "args"
	fieldLatency       = "latency"
)

// PersistentPreRun returns a cobra PersistentPreRun hook that logs command start.
func PersistentPreRun(logger *glow.Logger) func(*cobra.Command, []string) {
	return func(command *cobra.Command, args []string) {
		logStart(logger, command, args)
	}
}

// PersistentPreRunE returns a cobra PersistentPreRunE hook that logs command
// start and never returns an error.
func PersistentPreRunE(logger *glow.Logger) func(*cobra.Command, []string) error {
	return func(command *cobra.Command, args []string) error {
		logStart(logger, command, args)
		return nil
	}
}

// Execute runs root.Execute, logs success or failure, and returns the error
// unchanged. Latency is measured around the full Execute call.
func Execute(logger *glow.Logger, root *cobra.Command) error {
	if root == nil {
		return fmt.Errorf("cobra: root command is nil")
	}
	started := time.Now()
	err := root.Execute()
	latency := time.Since(started)
	if err != nil {
		logFinish(logger, "command failed", root.CommandPath(), latency, err)
		return err
	}
	logFinish(logger, "command finished", root.CommandPath(), latency, nil)
	return nil
}

func logStart(logger *glow.Logger, command *cobra.Command, args []string) {
	if logger == nil {
		return
	}
	fields := []glow.Field{}
	if command != nil {
		fields = append(fields, glow.String(fieldCommand, command.CommandPath()))
	}
	if len(args) > 0 {
		fields = append(fields, glow.String(fieldArgs, fmt.Sprint(args)))
	}
	logger.Context(defaultContextName).Info("command start", fields...)
}

func logFinish(logger *glow.Logger, message, commandPath string, latency time.Duration, err error) {
	if logger == nil {
		return
	}
	fields := []glow.Field{
		glow.String(fieldCommand, commandPath),
		glow.Duration(fieldLatency, latency),
	}
	requestLogger := logger.Context(defaultContextName)
	if err != nil {
		fields = append(fields, glow.Err(err))
		requestLogger.Error(message, fields...)
		return
	}
	requestLogger.Info(message, fields...)
}
