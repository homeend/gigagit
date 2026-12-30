package repos

// MoveRepo points the recent list at a renamed repository's new folder. When
// that is listed too the two become one, with the later opening.
func MoveRepo(statePath string, mv func(string) (string, bool)) error {
	if statePath == "" {
		return nil
	}
	reg := read(statePath)
	var out []Entry
	at := map[string]int{}
	changed := false
	for _, e := range reg.Repos {
		if to, ok := mv(e.Path); ok {
			e.Path, changed = to, true
		}
		i, dup := at[e.Path]
		if !dup {
			at[e.Path] = len(out)
			out = append(out, e)
			continue
		}
		if e.LastOpened.After(out[i].LastOpened) {
			out[i].LastOpened = e.LastOpened
		}
		if out[i].Remote == "" {
			out[i].Remote = e.Remote
		}
	}
	if !changed {
		return nil
	}
	reg.Repos = out
	return write(statePath, reg)
}
