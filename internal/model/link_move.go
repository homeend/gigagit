package model

import "path/filepath"

// Moved is l with a local repository's checkout path rewritten by mv; a link
// that names its repository by its remote is unchanged.
func (l Link) Moved(mv func(string) (string, bool)) Link {
	if l.Repo.Abs == "" {
		return l
	}
	if to, ok := mv(l.Repo.Abs); ok {
		l.Repo.Abs = filepath.ToSlash(to)
	}
	return l
}

// MoveLinkText is Moved for a link's text; a text that is no link is returned
// as it is.
func MoveLinkText(s string, mv func(string) (string, bool)) string {
	l, err := ParseLink(s)
	if err != nil {
		return s
	}
	if to := l.Moved(mv); to.Repo != l.Repo {
		return to.String()
	}
	return s
}
