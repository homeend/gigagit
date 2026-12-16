package tui

import (
	"testing"

	"github.com/homeend/gigagit/internal/model"
)

func statusModel() Model {
	m := Model{width: 100, height: 30, focus: panelFiles, sel: map[panel]int{}}
	m.status = model.WorkingTreeStatus{Branch: "main", Files: []model.FileStatus{
		{Path: "a.go", Unstaged: 'M'},
		{Path: "b.go", Unstaged: 'M'},
	}}
	return m
}

func TestStatusMMultiMarks(t *testing.T) {
	t.Parallel()
	m := statusModel()
	m.sel[panelFiles] = 0
	mm, _ := m.handleMarkKey()
	m = mm.(Model)
	m.sel[panelFiles] = 1
	mm, _ = m.handleMarkKey()
	m = mm.(Model)
	if !m.fileMarks["a.go"] || !m.fileMarks["b.go"] {
		t.Fatalf("both files should be marked, got %v", m.fileMarks)
	}
	m.sel[panelFiles] = 0
	mm, _ = m.handleMarkKey()
	m = mm.(Model)
	if m.fileMarks["a.go"] || !m.fileMarks["b.go"] {
		t.Fatalf("a.go should toggle off, b.go stay, got %v", m.fileMarks)
	}
}
