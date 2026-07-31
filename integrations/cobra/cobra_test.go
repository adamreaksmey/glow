package cobra_test

import (
	"bytes"
	"testing"

	"github.com/adamreaksmey/glow"
	"github.com/adamreaksmey/glow/glowtest"
	glowcobra "github.com/adamreaksmey/glow/integrations/cobra"
	"github.com/spf13/cobra"
)

func TestExecuteLogsSuccess(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()

	root := &cobra.Command{
		Use: "app",
		Run: func(*cobra.Command, []string) {},
	}
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{})

	if err := glowcobra.Execute(logger, root); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	logs.AssertContains(t, "command finished")
	logs.AssertContext(t, "CLI")
	logs.AssertLevel(t, glow.InfoLevel)
}

func TestPersistentPreRunELogsStart(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()

	root := &cobra.Command{
		Use: "app",
		Run: func(*cobra.Command, []string) {},
	}
	root.PersistentPreRunE = glowcobra.PersistentPreRunE(logger)
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{})

	if err := root.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	logs.AssertContains(t, "command start")
	logs.AssertFieldEquals(t, "command", "app")
}
