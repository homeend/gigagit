package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/homeend/gigagit/internal/repogate"
)

// DeleteBranches' decision ids. In both the safe option comes first.
const (
	DeleteBranchesDecisionID   = "delete-branches"
	BranchesUnmergedDecisionID = "branches-unmerged"
)

// DeleteBranches deletes several local branches: one confirmation for all of
// them, then ONE question for the branches git calls not fully merged. A
// branch some worktree holds is skipped, and a branch that cannot be deleted
// never stops the others; the summary names every branch that stayed.
type DeleteBranches struct {
	Names []string // required; duplicates and empty names are ignored
}

// LockMode: removes refs (plus version snapshot refs); never
// index/worktree/HEAD — checked-out branches are skipped up front.
func (op DeleteBranches) LockMode() repogate.Mode { return repogate.RefWrite }

func (op DeleteBranches) Run(ctx context.Context, deps OpDeps) (Result, error) {
	targets, held, missing, upstream, err := op.sort(ctx, deps)
	if err != nil {
		return Result{}, err
	}
	if len(targets) == 0 {
		switch {
		case len(held) > 0:
			return Result{}, fmt.Errorf("delete branches: nothing to delete: %s checked out in a worktree", strings.Join(held, ", "))
		case len(missing) > 0:
			return Result{}, fmt.Errorf("delete branches: no such branch: %s", strings.Join(missing, ", "))
		}
		return Result{}, errors.New("delete branches: no branches named")
	}

	confirm, err := deps.decide(ctx, deleteBranchesPrompt(targets, held))
	if err != nil {
		return Result{}, err
	}
	if confirm.Option != "delete" {
		return Result{Changed: false}.WithSummary("cancelled"), nil
	}

	var deleted, refused, kept, failed []string
	var failure error // the first failed delete's: git's own words
	result := func() Result {
		res := deletedSummary(len(deleted))
		res.DeletedBranches = deleted
		if len(kept) > 0 {
			res = res.AppendSummary("; kept %s (not fully merged)", strings.Join(kept, ", "))
		}
		if len(held) > 0 {
			res = res.AppendSummary("; skipped %s (checked out)", strings.Join(held, ", "))
		}
		if len(missing) > 0 {
			res = res.AppendSummary("; no such branch: %s", strings.Join(missing, ", "))
		}
		if len(failed) > 0 {
			res = res.AppendSummary("; not deleted: %s (%s)", strings.Join(failed, ", "), gitErrorLine(failure))
		}
		return res
	}
	// remove deletes names one by one; false = the context ended.
	remove := func(names []string, force bool) bool {
		for _, name := range names {
			if !force {
				snapshotBranchTip(ctx, deps, name, "delete-branch", "", "")
			}
			deps.emit(ctx, Progress{Step: "deleting branch", Detail: name})
			err := deps.Repo.DeleteBranch(ctx, name, force)
			if err == nil {
				deleted = append(deleted, name)
				continue
			}
			if ctx.Err() != nil {
				return false // the kill, not git's verdict on the branch
			}
			if !force && unmerged(ctx, deps.Repo, name, upstream[name]) {
				refused = append(refused, name)
				continue
			}
			failed = append(failed, name)
			if failure == nil {
				failure = err
			}
		}
		return true
	}

	// Safe delete first; the branches git refuses as unmerged are asked about
	// once, at the end.
	if !remove(targets, false) {
		return result(), ctx.Err()
	}
	if len(refused) > 0 {
		choice, derr := deps.decide(ctx, branchesUnmergedPrompt(refused))
		if derr != nil {
			kept = refused
			return result(), derr
		}
		if choice.Option != "force-delete" {
			kept = refused
		} else if !remove(refused, true) {
			return result(), ctx.Err()
		}
	}

	if len(deleted) == 0 && failure != nil {
		return Result{}, fmt.Errorf("delete branches: %w", failure)
	}
	res := result()
	if res.Changed {
		deps.emit(ctx, Done{Result: res})
	}
	return res, nil
}

// sort splits the named branches into those to delete, those a worktree holds
// (checked out, or being rewritten by a paused rebase) and those that do not
// exist; upstream is each branch's, "" for none.
func (op DeleteBranches) sort(ctx context.Context, deps OpDeps) (targets, held, missing []string, upstream map[string]string, err error) {
	branches, err := deps.Repo.Branches(ctx)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	wts, err := deps.Repo.Worktrees(ctx)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	upstream = map[string]string{}
	exists, holds, seen := map[string]bool{}, map[string]bool{}, map[string]bool{"": true}
	for _, b := range branches {
		exists[b.Name] = true
		upstream[b.Name] = b.Upstream
		holds[b.Name] = b.IsHead
	}
	for _, wt := range wts {
		holds[wt.HeldBranch()] = true
	}
	for _, name := range op.Names {
		if seen[name] {
			continue
		}
		seen[name] = true
		switch {
		case holds[name]:
			held = append(held, name)
		case !exists[name]:
			missing = append(missing, name)
		default:
			targets = append(targets, name)
		}
	}
	return targets, held, missing, upstream, nil
}

// unmerged reports whether git refused `branch -d name` because the branch
// is not fully merged — git's own test, into the upstream when it has one,
// else into HEAD — and not for another reason (a stale lock, a bisect). Read
// from the graph, not from git's message, which is translated. A branch that
// cannot be judged is not called unmerged: the user would be asked to force
// a delete on a guess.
func unmerged(ctx context.Context, repo GitOps, name, upstream string) bool {
	if upstream != "" {
		if in, err := repo.IsAncestor(ctx, "refs/heads/"+name, upstream); err == nil {
			return !in
		} // the upstream is gone: git falls back to HEAD too
	}
	in, err := repo.IsAncestor(ctx, "refs/heads/"+name, "HEAD")
	return err == nil && !in
}

// gitErrorLine is the first line git printed for err, without the runner's
// "<command> failed (exit N): " in front.
func gitErrorLine(err error) string {
	line, _, _ := strings.Cut(err.Error(), "\n")
	if _, msg, ok := strings.Cut(line, "): "); ok {
		return msg
	}
	return line
}

// deleteBranchesPrompt names every branch, one per line: the user must see
// what goes, marks hidden by a filter included.
func deleteBranchesPrompt(targets, held []string) DecisionRequest {
	options := []string{"abort", "delete"}
	list, skipped := strings.Join(targets, "\n"), strings.Join(held, "\n")
	one := len(targets) == 1
	switch {
	case one && len(held) == 0:
		return PromptReq(DeleteBranchesDecisionID, "Delete 1 branch?\n\n%s", options, list)
	case one:
		return PromptReq(DeleteBranchesDecisionID, "Delete 1 branch?\n\n%s\n\nSkipped, checked out in a worktree:\n%s", options, list, skipped)
	case len(held) == 0:
		return PromptReq(DeleteBranchesDecisionID, "Delete %d branches?\n\n%s", options, len(targets), list)
	}
	return PromptReq(DeleteBranchesDecisionID, "Delete %d branches?\n\n%s\n\nSkipped, checked out in a worktree:\n%s", options, len(targets), list, skipped)
}

func branchesUnmergedPrompt(names []string) DecisionRequest {
	options := []string{"keep", "force-delete"}
	list := strings.Join(names, "\n")
	if len(names) == 1 {
		return PromptReq(BranchesUnmergedDecisionID, "1 branch is not fully merged; force-delete discards its unmerged commits.\n\n%s", options, list)
	}
	return PromptReq(BranchesUnmergedDecisionID, "%d branches are not fully merged; force-delete discards their unmerged commits.\n\n%s", options, len(names), list)
}

func deletedSummary(n int) Result {
	switch n {
	case 0:
		return Result{Changed: false}.WithSummary("no branch deleted")
	case 1:
		return Result{Changed: true}.WithSummary("deleted 1 branch")
	}
	return Result{Changed: true}.WithSummary("deleted %d branches", n)
}

var _ Operation = DeleteBranches{}
