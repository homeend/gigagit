package web

import (
	"errors"
	"net/http"
	"slices"

	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/model"
)

func init() { RegisterOp("delete-branches", buildDeleteBranches) }

// buildDeleteBranches deletes the branches marked in the sidebar. Both of the
// engine's questions ("delete-branches", then "branches-unmerged") park in
// the browser modal. Whether a name IS a local branch is the engine's check,
// against a list it reads itself: it touches nothing else, and a branch that
// vanished since it was marked is reported without stopping the rest.
//
// req.Path is the main checkout of the repository the page's rows belong to.
// In a workspace the server can already serve another member while the old
// rows are still on screen: same-named branches there must not be deleted.
func buildDeleteBranches(s *Server, r *http.Request, req opStartRequest) (engine.Operation, func(), int, error) {
	bad := func(name string) bool { return name == "" || !isGitArgSafe(name) }
	if len(req.Branches) == 0 || slices.ContainsFunc(req.Branches, bad) {
		return nil, nil, http.StatusBadRequest, errors.New("invalid branches")
	}
	wts, err := s.service().Worktrees(r.Context())
	if err != nil {
		return nil, nil, http.StatusInternalServerError, err
	}
	if req.Path == "" || len(wts) == 0 || !model.SamePath(wts[0].Path, req.Path) {
		return nil, nil, http.StatusConflict, errors.New("the branches on screen are of another repository; refresh and mark them again")
	}
	return engine.DeleteBranches{Names: req.Branches}, nil, 0, nil
}
