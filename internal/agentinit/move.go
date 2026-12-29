package agentinit

import "github.com/homeend/gigagit/internal/storemove"

// MoveCustomTargets points the remembered install locations inside a renamed
// repository at its new folder; one already remembered there stands.
func MoveCustomTargets(file string, mv storemove.Path) error {
	ts, err := LoadCustomTargets(file)
	if err != nil {
		return err
	}
	var kept, moved []CustomTarget
	for _, t := range ts {
		if to, ok := mv(t.Path); ok {
			t.Path = to
			moved = append(moved, t)
			continue
		}
		kept = append(kept, t)
	}
	if len(moved) == 0 {
		return nil
	}
	all, _ := storemove.Union(kept, moved, func(t CustomTarget) string { return t.Path })
	return SaveCustomTargets(file, all)
}
