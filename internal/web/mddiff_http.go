package web

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/homeend/gigagit/internal/markdown"
	"github.com/homeend/gigagit/internal/mddiff"
)

// maxMdDiffBody bounds a rendered-diff request: two texts of the parser's
// bound each, with room for JSON's escaping of them.
const maxMdDiffBody = 6 * markdown.MaxInput

// handleMdDiff answers the RENDERED comparison of two versions of a markdown
// file (the TUI's M in a diff). The page sends the lines it is already
// showing — the diff's own rows, whatever diff that is (a commit, the working
// tree, a merge preview, a review, a stack's file) — so the view is of
// exactly those bytes and no diff form needs a second route. Nothing is read
// from the repository: this is a pure function of the request.
func (s *Server) handleMdDiff(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Old []string `json:"old"`
		New []string `json:"new"`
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
	old, new := mddiff.Join(req.Old), mddiff.Join(req.New)
	if !mddiff.Fits(old, new) {
		writeErr(w, http.StatusRequestEntityTooLarge, errMdDiffTooLarge)
		return
	}
	writeJSON(w, mddiff.Compare(old, new))
}

// errMdDiffTooLarge is refused rather than drawn: past the parser's bound a
// text degrades to plain paragraphs, which is not its rendering.
var errMdDiffTooLarge = errors.New("too large to show rendered")
