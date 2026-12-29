package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/homeend/gigagit/internal/agentinit"
)

// User report 2026-12-29: rows were cut at 52 columns with half the screen
// free. The window is as wide as its longest row; a filter keeps the width; a
// terminal too narrow still gets a box that fits, its rows cut.
func TestSettingsMenuFitsItsRows(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 200, 50
	m, _ = m.openSettings()
	p := layerOf[*settingsPopup](m)
	box := ansi.Strip(p.box(m))
	for i := range settingsMenu {
		if row := settingsMenuLabel(m, i); !strings.Contains(box, row) {
			t.Errorf("cut: %q", row)
		}
	}
	wide := lipgloss.Width(box)
	p.query = "theme"
	if got := lipgloss.Width(p.box(m)); got != wide {
		t.Errorf("a filter resized the box: %d, was %d", got, wide)
	}
	p.query = ""
	m.width = 60
	if got := lipgloss.Width(p.box(m)); got > 60 {
		t.Errorf("the box is %d wide on a 60-column terminal", got)
	}
}

func TestAgentPickerFitsItsRows(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 200, 50
	m, _ = m.openSettings()
	p := layerOf[*settingsPopup](m)
	d := agentinit.Detection{Agent: agentinit.Agent{Label: strings.Repeat("a long agent name ", 5) + "end"}}
	p.picker, p.dets, p.checked = true, []agentinit.Detection{d}, []bool{false}
	if row := agentPickerRow("[ ]", d); !strings.Contains(ansi.Strip(p.box(m)), row) {
		t.Errorf("cut: %q", row)
	}
}
