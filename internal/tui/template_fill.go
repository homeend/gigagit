package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/template"
)

// templateFill collects values for a prefix's interactive <user:LABEL> tokens
// (in first-appearance order) so the call site can template.Resolve the prefix.
// Pure: it never touches the Model.
type templateFill struct {
	labels []string
	fields []textfield
	// defaults are the values an empty field stands for ("" = none), drawn
	// dim in it by viewWindow; template.ResolveText applies them.
	defaults []string
	idx      int
	// scrolls is each field's first shown display line under viewWindow
	// (sized lazily; view ignores it).
	scrolls []int
}

func newTemplateFill(value string) templateFill {
	return newTemplateFillLabels(template.UserLabels(value))
}

// newTemplateFillVars asks for a text template's variables (it scans with its
// own token rules, and a variable may have a default).
func newTemplateFillVars(vars []domain.TextTemplateVar) templateFill {
	labels := make([]string, len(vars))
	for i, v := range vars {
		labels[i] = v.Label
	}
	f := newTemplateFillLabels(labels)
	for i, v := range vars {
		f.defaults[i] = v.Default
	}
	return f
}

func newTemplateFillLabels(labels []string) templateFill {
	f := templateFill{labels: labels, fields: make([]textfield, len(labels)), defaults: make([]string, len(labels))}
	for i := range f.fields {
		f.fields[i] = newTextField("")
	}
	return f
}

func (f *templateFill) needsInput() bool { return len(f.labels) > 0 }

func (f *templateFill) inputs() map[string]string {
	out := make(map[string]string, len(f.labels))
	for i, l := range f.labels {
		out[l] = f.fields[i].Value()
	}
	return out
}

// handleKey routes one key. tab/enter advance; enter on the last field returns
// done=true; esc returns cancel=true. Other keys edit the focused field.
func (f *templateFill) handleKey(msg tea.KeyMsg) (done, cancel bool) {
	switch msg.Type {
	case tea.KeyEsc:
		return false, true
	case tea.KeyTab, tea.KeyEnter:
		if f.idx >= len(f.fields)-1 {
			return true, false
		}
		f.idx++
		return false, false
	default:
		if f.idx >= 0 && f.idx < len(f.fields) {
			f.fields[f.idx].HandleEditKey(msg)
		}
		return false, false
	}
}

func (f *templateFill) view(contentWidth int) []string {
	lines := make([]string, len(f.labels))
	for i, l := range f.labels {
		cursor := "  "
		if i == f.idx {
			cursor = "> "
		}
		lines[i] = viewField(cursor+l+": ", f.fields[i], i == f.idx, contentWidth)
	}
	return lines
}

// viewWindow is view for a window with room rows for the fields. A value
// that runs over many lines (a pasted stack trace) no longer draws them all:
// the focused field shows a window that follows its cursor in the rows the
// others leave, the other fields one line and a scroll marker, and on a
// terminal too short for all that the rows shown follow the focused field.
func (f *templateFill) viewWindow(contentWidth, room int) []string {
	room = max(1, room)
	if len(f.scrolls) != len(f.fields) {
		f.scrolls = make([]int, len(f.fields))
	}
	var lines []string
	focusTop, focusLen := 0, 0
	for i, l := range f.labels {
		cursor, maxLines := "  ", 2
		if i != f.idx {
			f.scrolls[i] = 0 // an unfocused value shows its first line
		} else {
			// The other fields keep their (at most two) rows on screen.
			cursor, maxLines = "> ", max(2, room-2*(len(f.fields)-1))
		}
		prefix := cursor + l + ": "
		block := strings.Split(viewFieldWindow(prefix, f.fields[i], i == f.idx, contentWidth, maxLines, &f.scrolls[i]), "\n")
		if f.defaults[i] != "" && f.fields[i].Value() == "" {
			block = []string{prefix + placeholderLine(f.defaults[i], i == f.idx, contentWidth-lipgloss.Width(prefix))}
		}
		if i == f.idx {
			focusTop, focusLen = len(lines), len(block)
		}
		lines = append(lines, block...)
	}
	if len(lines) <= room {
		return lines
	}
	top := max(0, min(focusTop-max(0, room-focusLen)/2, len(lines)-room))
	return lines[top : top+room]
}

// multiLine reports whether the focused field holds more than one line.
func (f *templateFill) multiLine() bool {
	return f.idx >= 0 && f.idx < len(f.fields) && strings.ContainsRune(f.fields[f.idx].Value(), '\n')
}

// moveLines moves the focused field's cursor n lines down (up when n < 0).
func (f *templateFill) moveLines(n int) {
	if f.idx < 0 || f.idx >= len(f.fields) {
		return
	}
	for ; n > 0; n-- {
		f.fields[f.idx].Down()
	}
	for ; n < 0; n++ {
		f.fields[f.idx].Up()
	}
}

// scrollKey walks a multi-line value (a pasted stack trace) under
// viewWindow: ↑/↓ move the focused field's cursor a line, PgUp/PgDn a page;
// the window follows the cursor. Reports whether it took the key.
func (f *templateFill) scrollKey(msg tea.KeyMsg, page int) bool {
	switch page = max(1, page); msg.Type {
	case tea.KeyUp:
		f.moveLines(-1)
	case tea.KeyDown:
		f.moveLines(1)
	case tea.KeyPgUp:
		f.moveLines(-page)
	case tea.KeyPgDown:
		f.moveLines(page)
	default:
		return false
	}
	return true
}
