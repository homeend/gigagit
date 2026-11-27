package engine

import (
	"context"

	"github.com/homeend/gigagit/internal/repogate"
)

// Fetch updates tracking refs for every configured remote. RefWrite: it changes
// refs, not the working tree.
//
// Unattended marks a fetch nobody asked for (on start, on a timer): it runs
// without git's auto maintenance and without an interactive credential
// helper (git.Repo.FetchAllUnattended), and a failure is final — it never
// offers the stale-mapping repair.
type Fetch struct{ Unattended bool }

func (op Fetch) LockMode() repogate.Mode { return repogate.RefWrite }

func (op Fetch) Run(ctx context.Context, deps OpDeps) (Result, error) {
	deps.emit(ctx, Progress{Step: "fetching all remotes"})
	fetch := deps.Repo.FetchAll
	if op.Unattended {
		fetch = deps.Repo.FetchAllUnattended
	}
	if err := fetch(ctx); err != nil {
		// The stale-mapping repair asks a decision and lists the remote's
		// heads: neither belongs in a fetch nobody is watching. The user's
		// own fetch or pull offers it.
		if op.Unattended {
			return Result{}, err
		}
		if err = healStaleFetchMappings(ctx, deps, "", err, fetch); err != nil {
			return Result{}, err
		}
	}
	res := Result{Changed: true}.WithSummary("fetched all remotes")
	deps.emit(ctx, Done{Result: res})
	return res, nil
}

var _ Operation = Fetch{}
