package bubbletea_test

import (
	"testing"

	"github.com/adamreaksmey/glow"
	"github.com/adamreaksmey/glow/glowtest"
	glowtea "github.com/adamreaksmey/glow/integrations/bubbletea"
	tea "github.com/charmbracelet/bubbletea"
)

type stubModel struct{}

func (stubModel) Init() tea.Cmd                       { return tea.Quit }
func (stubModel) Update(tea.Msg) (tea.Model, tea.Cmd) { return stubModel{}, tea.Quit }
func (stubModel) View() string                        { return "" }

func TestNewProgramLogsCreation(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()
	program := glowtea.NewProgram(logger, stubModel{}, tea.WithoutRenderer(), tea.WithInput(nil))
	if program == nil {
		t.Fatal("expected program")
	}
	logs.AssertContains(t, "program created")
	logs.AssertContext(t, "TUI")
}

func TestWriterLogsLines(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()
	writer := glowtea.Writer(logger)
	n, err := writer.Write([]byte("hello tui\n"))
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if n != len("hello tui\n") {
		t.Fatalf("bytes written: got %d", n)
	}
	logs.AssertMessage(t, "hello tui")
	logs.AssertLevel(t, glow.InfoLevel)
}
