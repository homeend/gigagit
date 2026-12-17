package web

import (
	"errors"
	"net/http"
	"slices"

	"github.com/homeend/gigagit/internal/engine"
)

func init() { RegisterOp("delete-branches", buildDeleteBranches) }

// buildDeleteBranches deletes the branches marked in the sidebar. Both of the
// engine's questions ("delete-branches", then "branches-unmerged") park in
// the browser modal. Whether a name IS a local branch is the engine's check,
// against a list it reads itself: it touches nothing else, and a branch that
// vanished since it was marked is reported without stopping the rest.
func buildDeleteBranches(_ *Server, _ *http.Request, req opStartRequest) (engine.Operation, func(), int, error) {
	bad := func(name string) bool { return name == "" || !isGitArgSafe(name) }
	if len(req.Branches) == 0 || slices.ContainsFunc(req.Branches, bad) {
		return nil, nil, http.StatusBadRequest, errors.New("invalid branches")
	}
	return engine.DeleteBranches{Names: req.Branches}, nil, 0, nil
}
