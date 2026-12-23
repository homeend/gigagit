package domain

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/homeend/gigagit/internal/fuzzy"
	"github.com/homeend/gigagit/internal/workspace"
)

// SessionLogView is how the history is grouped.
type SessionLogView int

const (
	SessionLogByDay SessionLogView = iota
	SessionLogByRepo
)

// SessionLogQuery is what a window asks for. Only and First are main
// checkouts: Only hides every other repository, First puts these on top.
// Now's location decides where a day begins.
type SessionLogQuery struct {
	View        SessionLogView
	Text        string
	Only, First []string
	Now         time.Time
}

// SessionLogKind is what a line of the history is.
type SessionLogKind int

const (
	LineDay SessionLogKind = iota
	LineRepo
	LineBranch // Text is "" on a detached worktree
	LineSession
)

// SessionLogLine is one line; only a LineSession can be selected.
type SessionLogLine struct {
	Depth      int
	Kind       SessionLogKind
	Day        time.Time      // LineDay
	Text, Path string         // LineRepo, LineBranch
	Row        *SessionLogRow // LineSession
}

// fields are the texts a search looks in, each on its own: a word scattered
// over a title and a path is no match.
func (r *SessionLogRow) fields() []string {
	f := []string{r.Title, r.Name, r.Agent, r.Label, r.Branch, r.Repo}
	if r.Yolo {
		f = append(f, "yolo")
	}
	return f
}

// searchWord is one space-separated term in the file finder's syntax.
type searchWord struct {
	text    string
	negated bool
	fuzzy   bool
}

// scoreRow: every term matches some field; a !term matches none.
func scoreRow(words []searchWord, r *SessionLogRow) (int, bool) {
	total := 0
	for _, w := range words {
		best, hits, fields := 0, 0, r.fields()
		// A path is long enough to hold nearly any word's letters in order:
		// there the word must stand as written.
		path := w.text
		if w.fuzzy {
			path = "'" + path
		}
		if s, ok := fuzzy.Score(path, r.Worktree); ok {
			best, hits = s, 1
		}
		for _, f := range fields {
			if s, ok := fuzzy.Score(w.text, f); ok {
				best = max(best, s)
				hits++
			}
		}
		if hits == 0 || (w.negated && hits < len(fields)+1) {
			return 0, false
		}
		total += best
	}
	return total, true
}

// SessionLogTree lays the history out in groups, newest first at every
// level. best is the line for the cursor: the best match, the newest on a
// tie or without a search, -1 when there is no session.
func SessionLogTree(rows []SessionLogRow, q SessionLogQuery) (lines []SessionLogLine, best int) {
	inAny := func(paths []string, p string) bool {
		return slices.ContainsFunc(paths, func(o string) bool { return SameCheckout(o, p) })
	}
	var words []searchWord
	for _, w := range strings.Fields(q.Text) {
		if ts := fuzzy.Parse(w).Terms; len(ts) == 1 {
			words = append(words, searchWord{w, ts[0].Negate, ts[0].Kind == fuzzy.Fuzzy})
		}
	}
	type hit struct {
		row   *SessionLogRow
		score int
		day   time.Time
		repo  string
	}
	var hits []hit
	for i := range rows {
		r := &rows[i]
		if len(q.Only) > 0 && !inAny(q.Only, r.RepoPath) {
			continue
		}
		if s, ok := scoreRow(words, r); ok {
			at := r.LastUsed.In(q.Now.Location())
			y, m, d := at.Date()
			hits = append(hits, hit{r, s, time.Date(y, m, d, 0, 0, 0, 0, at.Location()), CheckoutKey(r.RepoPath)})
		}
	}
	if len(hits) == 0 {
		return nil, -1
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return b.row.LastUsed.Compare(a.row.LastUsed) })
	top := hits[0].row
	for score, i := hits[0].score, 1; i < len(hits); i++ {
		if hits[i].score > score {
			top, score = hits[i].row, hits[i].score
		}
	}

	// Rank each repository and branch by its newest session, then sort by
	// the levels of the view.
	repoRank, dayRepoRank, branchRank := map[string]int{}, map[string]int{}, map[string]int{}
	rank := func(m map[string]int, k string) int {
		if _, ok := m[k]; !ok {
			m[k] = len(m)
		}
		return m[k]
	}
	dayRepo := func(h hit) string { return h.day.Format(time.DateOnly) + "\x00" + h.repo }
	branch := func(h hit) string {
		return dayRepo(h) + "\x00" + h.row.Branch + "\x00" + CheckoutKey(h.row.Worktree)
	}
	var names, paths []string
	for _, h := range hits {
		if _, seen := repoRank[h.repo]; !seen {
			names, paths = append(names, h.row.Repo), append(paths, h.row.RepoPath)
		}
		rank(repoRank, h.repo)
		rank(dayRepoRank, dayRepo(h))
		rank(branchRank, branch(h))
	}
	labels := workspace.HeadingLabels(names, paths)
	member := func(h hit) int {
		if inAny(q.First, h.row.RepoPath) {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(hits, func(a, b hit) int {
		day, first := b.day.Compare(a.day), cmp.Compare(member(a), member(b))
		if q.View == SessionLogByRepo {
			return cmp.Or(first, cmp.Compare(repoRank[a.repo], repoRank[b.repo]), day, cmp.Compare(branchRank[branch(a)], branchRank[branch(b)]))
		}
		return cmp.Or(day, first, cmp.Compare(dayRepoRank[dayRepo(a)], dayRepoRank[dayRepo(b)]), cmp.Compare(branchRank[branch(a)], branchRank[branch(b)]))
	})

	var prev *hit
	for i := range hits {
		h := &hits[i]
		dayLine := SessionLogLine{Kind: LineDay, Day: h.day}
		repoLine := SessionLogLine{Kind: LineRepo, Text: labels[repoRank[h.repo]], Path: h.row.RepoPath}
		newDay, newRepo := prev == nil || !prev.day.Equal(h.day), prev == nil || prev.repo != h.repo
		outer, inner, newOuter, newInner := dayLine, repoLine, newDay, newRepo
		if q.View == SessionLogByRepo {
			outer, inner, newOuter, newInner = repoLine, dayLine, newRepo, newDay
		}
		if newOuter {
			lines = append(lines, outer)
		}
		if newOuter || newInner {
			inner.Depth = 1
			lines = append(lines, inner)
		}
		if newOuter || newInner || branch(*prev) != branch(*h) {
			lines = append(lines, SessionLogLine{Depth: 2, Kind: LineBranch, Text: h.row.Branch, Path: h.row.Worktree})
		}
		if h.row == top {
			best = len(lines)
		}
		lines = append(lines, SessionLogLine{Depth: 3, Kind: LineSession, Row: h.row})
		prev = h
	}
	return lines, best
}
