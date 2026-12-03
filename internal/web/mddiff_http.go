package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/homeend/gigagit/internal/diagram"
	"github.com/homeend/gigagit/internal/markdown"
	"github.com/homeend/gigagit/internal/mddiff"
)

// maxMdDiffBody bounds a rendered-diff request: two texts of the parser's
// bound each, with room for JSON's escaping of them.
const maxMdDiffBody = 6 * markdown.MaxInput

// handleMdDiff answers the RENDERED comparison of two versions of a markdown
// or HTML file (the TUI's M in a diff). The page sends the lines it is already
// showing — the diff's own rows, whatever diff that is (a commit, the working
// tree, a merge preview, a review, a stack's file) — so the view is of
// exactly those bytes and no diff form needs a second route. Nothing is read
// from the repository: this is a pure function of the request.
func (s *Server) handleMdDiff(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind mddiff.Kind `json:"kind"` // what the file is read as; "" = markdown
		Old  []string    `json:"old"`
		New  []string    `json:"new"`
		// Diagrams asks for the file's Mermaid / PlantUML blocks drawn (the
		// reader said yes); Recheck first forgets what is known about the
		// installed tools (the reader installed one).
		Diagrams bool `json:"diagrams"`
		Recheck  bool `json:"recheck"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxMdDiffBody)).Decode(&req); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeErr(w, http.StatusRequestEntityTooLarge, errMdDiffTooLarge)
			return
		}
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.Kind == "" {
		req.Kind = mddiff.Markdown
	}
	if !req.Kind.Valid() {
		writeErr(w, http.StatusBadRequest, errors.New("unknown kind of file"))
		return
	}
	old, new := mddiff.Join(req.Old), mddiff.Join(req.New)
	if !mddiff.Fits(old, new) {
		writeErr(w, http.StatusRequestEntityTooLarge, errMdDiffTooLarge)
		return
	}
	if req.Kind != mddiff.Markdown {
		writeJSON(w, mddiff.CompareAs(req.Kind, old, new))
		return
	}
	writeJSON(w, mdDiffWithDiagrams(r.Context(), old, new, req.Diagrams, req.Recheck))
}

// mdDiffAnswer is a comparison plus what the page needs to know about the
// file's diagrams: how many there are (it asks before any is drawn), and —
// once drawn — why some were not and how to install a missing tool.
type mdDiffAnswer struct {
	mddiff.Result
	Diagrams *mdDiagrams `json:"diagrams,omitempty"`
}

type mdDiagrams struct {
	Count int      `json:"count"`
	Drawn bool     `json:"drawn"`
	Notes []string `json:"notes,omitempty"`
	// Missing: a PlantUML block could not be drawn for want of a usable
	// PlantUML; Install is the command that would install it here ("" when
	// gg knows none). The page shows the command — it never runs it.
	Missing bool   `json:"missing,omitempty"`
	Install string `json:"install,omitempty"`
}

// mdDiagramsLimit bounds one request's drawing: PlantUML starts a JVM per
// diagram.
const mdDiagramsLimit = 90 * time.Second

var mdDiagramPass = make(chan struct{}, 1)

func mdDiffWithDiagrams(ctx context.Context, old, new string, draw, recheck bool) mdDiffAnswer {
	docs := [2]markdown.Doc{mddiff.Parse(mddiff.Markdown, old), mddiff.Parse(mddiff.Markdown, new)}
	fences := [2][]diagram.Fence{diagram.Fences(docs[0]), diagram.Fences(docs[1])}
	count := len(fences[1]) // the file as it is now; the old text's when a diagram was removed
	if count == 0 {
		count = len(fences[0])
	}
	if count == 0 {
		return mdDiffAnswer{Result: mddiff.CompareAs(mddiff.Markdown, old, new)}
	}
	info := &mdDiagrams{Count: count}
	if !draw {
		return mdDiffAnswer{Result: mddiff.CompareAs(mddiff.Markdown, old, new), Diagrams: info}
	}
	ctx, cancel := context.WithTimeout(ctx, mdDiagramsLimit)
	defer cancel()
	// One drawing pass at a time for the whole page: a reader clicking
	// "check again" (or re-opening) must not stack minute-long passes.
	select {
	case mdDiagramPass <- struct{}{}:
		defer func() { <-mdDiagramPass }()
	case <-ctx.Done():
		info.Drawn = true
		info.Notes = []string{diagram.Note(diagram.Drawn{Reason: diagram.TimedOut})}
		return mdDiffAnswer{Result: mddiff.CompareAs(mddiff.Markdown, old, new), Diagrams: info}
	}
	if recheck {
		diagram.Recheck()
	}
	opts := diagram.Options{Format: diagram.Picture}
	results := diagram.DrawAll(ctx, fences[0], opts, nil)
	diagram.DrawAll(ctx, fences[1], opts, results)
	var picked [2]*diagram.Picked
	res := mddiff.CompareWith(mddiff.Markdown, old, new, mddiff.Options{Doc: func(side int, doc markdown.Doc) markdown.Doc {
		picked[side] = &diagram.Picked{Options: opts, Results: results}
		return diagram.Replace(doc, picked[side].Pick)
	}})
	info.Drawn = true
	notes := []diagram.Drawn(nil)
	for _, side := range []int{1, 0} {
		if p := picked[side]; p != nil && len(notes) == 0 {
			notes = p.Notes
			if p.Missed > 0 { // the limit cut the pass short
				notes = append(notes, diagram.Drawn{Reason: diagram.TimedOut})
			}
		}
	}
	seen := map[string]bool{}
	for _, d := range notes {
		if d.Reason == diagram.ToolMissing || d.Reason == diagram.ToolOld {
			info.Missing = true
		}
		if n := diagram.Note(d); !seen[n] {
			seen[n] = true
			info.Notes = append(info.Notes, n)
		}
	}
	if info.Missing {
		// its own clock: the pass may have used all of the request's
		ictx, icancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer icancel()
		if argv, err := diagram.InstallCommand(ictx); err == nil {
			info.Install = strings.Join(argv, " ")
		}
	}
	return mdDiffAnswer{Result: res, Diagrams: info}
}

// errMdDiffTooLarge is refused rather than drawn: past the parser's bound a
// text degrades to plain paragraphs, which is not its rendering.
var errMdDiffTooLarge = errors.New("too large to show rendered")
