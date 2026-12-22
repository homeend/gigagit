package template

import (
	"fmt"
	"regexp"
	"strings"
)

// textTokenRe is tokenRe for prose: a token never spans a line and never
// contains a '<', so a bare '<' ("a < b") cannot swallow the token after it.
var textTokenRe = regexp.MustCompile(`<([^<>\n]+)>`)

// textTokenKinds are the token prefixes ResolveText resolves; any other <…>
// is literal text (HTML tags, <me@example.com>).
var textTokenKinds = map[string]bool{
	"parent-branch": true, "repo": true, "branch": true, "date": true,
	"seq": true, "user": true, "random-alpha": true, "random-num": true,
}

// ResolveText is Resolve for a text template (a multi-line body). It differs
// in three ways: a <…> whose kind is not a token stays in the output as
// written; <branch> is Ctx.Branch verbatim (an unset branch is ""); a token
// never spans lines. A KNOWN token with malformed arguments is still an
// error — as are <branch:…> (it takes no argument) and <user:> (no label).
// Substituted values are never scanned again.
//
// <user:LABEL=default> names a default: an empty or missing value resolves to
// it, in every use of the label (see TextVar).
func ResolveText(tmpl string, inputs map[string]string, ctx Ctx) (string, error) {
	var firstErr error
	vars := map[string]TextVar{}
	for _, v := range TextTokens(tmpl).UserVars {
		vars[v.Label] = v
	}
	out := textTokenRe.ReplaceAllStringFunc(tmpl, func(tok string) string {
		body := tok[1 : len(tok)-1]
		kind, rest, hasColon := cutColon(body)
		if !textTokenKinds[kind] {
			return tok
		}
		fail := func(err error) string {
			if firstErr == nil {
				firstErr = err
			}
			return ""
		}
		switch {
		case body == "branch":
			return ctx.Branch
		case kind == "branch":
			// Not left to resolveToken: its <branch> is the path-template one.
			return fail(fmt.Errorf("template: <branch> takes no argument"))
		case kind == "user" && hasColon:
			// Not left to resolveToken: a default is a text-template rule.
			label, _, _ := splitUserVar(rest)
			if label == "" {
				return fail(fmt.Errorf("template: <user:> requires a label, e.g. <user:issue-id>"))
			}
			v, given := inputs[label]
			if v == "" {
				v = vars[label].Default
			}
			if !given && !vars[label].Optional {
				return fail(fmt.Errorf("template: missing input for <user:%s>", label))
			}
			return v
		}
		val, err := resolveToken(body, inputs, ctx)
		if err != nil {
			return fail(err)
		}
		return val
	})
	if firstErr != nil {
		return "", firstErr
	}
	return out, nil
}

// TextVar is one variable of a text template. <user:LABEL=default> gives it a
// Default: plain text on one line, without '<' or '>'. A label used several
// times is ONE variable: the first non-empty default serves every use.
type TextVar struct {
	Label   string
	Default string
	// Optional: some use has a '=' (its default may be empty), so a value
	// need not be given.
	Optional bool
}

// String is the variable as the frontends list it: "URL (as before)".
func (v TextVar) String() string {
	if v.Default == "" {
		return v.Label
	}
	return v.Label + " (" + v.Default + ")"
}

// splitUserVar splits what follows "user:" at the first '='. Without one the
// label is taken verbatim; with one, spaces around both parts are dropped.
func splitUserVar(rest string) (label, def string, hasDefault bool) {
	label, def, hasDefault = strings.Cut(rest, "=")
	if hasDefault {
		label, def = strings.TrimSpace(label), strings.TrimSpace(def)
	}
	return label, def, hasDefault
}

// cutDefaultRe finds a <user:LABEL=… whose default runs into a '<' on the
// same line: textTokenRe does not see it as a token.
var cutDefaultRe = regexp.MustCompile(`<user:[^<>\n=]*=[^<>\n]*<`)

// ValidateTextDefaults refuses a default that holds a '<' (a token inside a
// default, say): it would silently stay in the text as written.
func ValidateTextDefaults(tmpl string) error {
	if m := cutDefaultRe.FindString(tmpl); m != "" {
		return fmt.Errorf("template: %s…: a default is plain text and cannot hold < or >", m)
	}
	return nil
}

// TextTokenSet is what a text template asks for: the <user:…> variables to
// prompt for, the <seq:…> counters it consumes, and the other tokens it
// uses, each as written (for the "Automatic" line). All distinct, in order
// of first appearance.
type TextTokenSet struct {
	UserVars  []TextVar
	SeqNames  []string
	Automatic []string
}

// TextTokens scans a text template with ResolveText's token rules.
func TextTokens(tmpl string) TextTokenSet {
	var set TextTokenSet
	seen := map[string]bool{}
	at := map[string]int{} // label → its index in UserVars
	add := func(list *[]string, key, v string) {
		if !seen[key] {
			seen[key] = true
			*list = append(*list, v)
		}
	}
	for _, m := range textTokenRe.FindAllStringSubmatch(tmpl, -1) {
		kind, rest, _ := cutColon(m[1])
		if !textTokenKinds[kind] {
			continue
		}
		switch kind {
		case "user":
			label, def, hasDefault := splitUserVar(rest)
			i, ok := at[label]
			if !ok {
				i = len(set.UserVars)
				at[label] = i
				set.UserVars = append(set.UserVars, TextVar{Label: label})
			}
			v := &set.UserVars[i]
			v.Optional = v.Optional || hasDefault
			if v.Default == "" {
				v.Default = def
			}
		case "seq":
			name, _, _ := cutColon(rest)
			add(&set.SeqNames, "s:"+name, name)
			add(&set.Automatic, "a:"+m[0], m[0])
		default:
			add(&set.Automatic, "a:"+m[0], m[0])
		}
	}
	return set
}
