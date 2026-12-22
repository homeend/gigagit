package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/model"
)

// textTemplateRow is one text template on the wire. UserLabels are the
// body's <user:…> labels in order (the client prompts for these before a
// render), UserDefaults the text an empty value stands for, by label (only
// labels that have one); Automatic the other tokens it uses, as written.
type textTemplateRow struct {
	ID           string            `json:"id"`
	Title        string            `json:"title"`
	Body         string            `json:"body"`
	Scope        string            `json:"scope"` // "global" | "repo"
	UserLabels   []string          `json:"user_labels"`
	UserDefaults map[string]string `json:"user_defaults"`
	Automatic    []string          `json:"automatic"`
}

func textTemplateRowOf(t model.TextTemplate) textTemplateRow {
	vars, auto := domain.TextTemplateTokens(t.Body)
	labels, defaults := []string{}, map[string]string{}
	for _, v := range vars {
		labels = append(labels, v.Label)
		if v.Default != "" {
			defaults[v.Label] = v.Default
		}
	}
	if auto == nil {
		auto = []string{}
	}
	return textTemplateRow{ID: t.ID, Title: t.Title, Body: t.Body, Scope: t.Scope.String(), UserLabels: labels, UserDefaults: defaults, Automatic: auto}
}

// handleTextTemplates lists the text templates, global rows then repo rows.
// A scope that cannot be read rides along as "error" beside the other's rows.
func (s *Server) handleTextTemplates(w http.ResponseWriter, r *http.Request) {
	ts, err := s.service().TextTemplates(readCtx(r))
	if err != nil && len(ts) == 0 {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	rows := make([]textTemplateRow, 0, len(ts))
	for _, t := range ts {
		rows = append(rows, textTemplateRowOf(t))
	}
	out := map[string]any{"templates": rows}
	if err != nil {
		// One scope's file is damaged: the other's rows, and the reason.
		out["error"] = err.Error()
	}
	writeJSON(w, out)
}

// textTemplateReq is the body every text-template write shares.
type textTemplateReq struct {
	ID     string            `json:"id"`
	Scope  string            `json:"scope"`
	Title  string            `json:"title"`
	Body   string            `json:"body"`
	Inputs map[string]string `json:"inputs"`
}

// decodeTextTemplateReq reads the body and resolves its scope (400 on either).
func decodeTextTemplateReq(w http.ResponseWriter, r *http.Request) (textTemplateReq, model.ProfileScope, bool) {
	var req textTemplateReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return req, 0, false
	}
	scope, ok := parseProfileScope(req.Scope)
	if !ok {
		writeErr(w, http.StatusBadRequest, errors.New("scope must be global or repo"))
		return req, 0, false
	}
	return req, scope, true
}

// writeTextTemplateErr maps a store error: an unknown id is 404, a title
// whose id is already taken in the scope 409.
func writeTextTemplateErr(w http.ResponseWriter, err error) {
	switch {
	case domain.IsTextTemplateNotFound(err):
		writeErr(w, http.StatusNotFound, errors.New("unknown text template"))
	case domain.IsTextTemplateDuplicate(err):
		// The store's text names the id and the title that holds it.
		writeErr(w, http.StatusConflict, errors.New(strings.TrimPrefix(err.Error(), "text template: ")))
	default:
		writeErr(w, http.StatusInternalServerError, err)
	}
}

// handleTextTemplateAdd stores a new template. Title and text are validated
// up front so a refusal is a clean 400 rather than a store error.
func (s *Server) handleTextTemplateAdd(w http.ResponseWriter, r *http.Request) {
	req, scope, ok := decodeTextTemplateReq(w, r)
	if !ok {
		return
	}
	if err := domain.ValidateTextTemplate(req.Title, req.Body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	added, err := s.service().AddTextTemplate(r.Context(), model.TextTemplate{Title: req.Title, Body: req.Body, Scope: scope})
	if err != nil {
		writeTextTemplateErr(w, err)
		return
	}
	writeJSON(w, textTemplateRowOf(added))
}

// handleTextTemplateUpdate replaces the title and text of the template
// (id, scope) names; the id follows the title, so the reply carries the row.
func (s *Server) handleTextTemplateUpdate(w http.ResponseWriter, r *http.Request) {
	req, scope, ok := decodeTextTemplateReq(w, r)
	if !ok {
		return
	}
	if err := domain.ValidateTextTemplate(req.Title, req.Body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	saved, err := s.service().UpdateTextTemplate(r.Context(), scope, req.ID, model.TextTemplate{Title: req.Title, Body: req.Body})
	if err != nil {
		writeTextTemplateErr(w, err)
		return
	}
	writeJSON(w, textTemplateRowOf(saved))
}

func (s *Server) handleTextTemplateRemove(w http.ResponseWriter, r *http.Request) {
	req, scope, ok := decodeTextTemplateReq(w, r)
	if !ok {
		return
	}
	if err := s.service().RemoveTextTemplate(r.Context(), scope, req.ID); err != nil {
		writeTextTemplateErr(w, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// storedTextTemplate reads the template (id, scope) names in a fresh read.
// The id must be exact — a prefix is a CLI convenience, not a wire value —
// so an unknown or ambiguous one is 404; a scope whose store cannot be read
// is 500 with the reason, never "unknown".
func (s *Server) storedTextTemplate(w http.ResponseWriter, r *http.Request, id string, scope model.ProfileScope) (model.TextTemplate, bool) {
	t, err := s.service().FindTextTemplate(r.Context(), id, &scope)
	switch {
	case err == nil && t.ID == id:
		return t, true
	case err == nil || domain.IsTextTemplateNotFound(err) || domain.IsTextTemplateAmbiguous(err):
		writeErr(w, http.StatusNotFound, errors.New("unknown text template"))
	default:
		writeErr(w, http.StatusInternalServerError, err)
	}
	return model.TextTemplate{}, false
}

// handleTextTemplateRender previews a stored template: tokens resolve against
// the live repo, seq counters are PEEKED (the page consumes them through
// /take once the text is copied), and the wire never carries a raw template
// — only the exact id of one that exists in a fresh read.
func (s *Server) handleTextTemplateRender(w http.ResponseWriter, r *http.Request) {
	req, scope, ok := decodeTextTemplateReq(w, r)
	if !ok {
		return
	}
	svc := s.service()
	t, ok := s.storedTextTemplate(w, r, req.ID, scope)
	if !ok {
		return
	}
	vars, _ := domain.TextTemplateTokens(t.Body)
	for _, v := range vars {
		if _, ok := req.Inputs[v.Label]; !ok && !v.Optional {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("missing variable %s", v.Label))
			return
		}
	}
	text, seqNames, err := svc.RenderTextTemplate(r.Context(), t.Body, req.Inputs)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err)
		return
	}
	if seqNames == nil {
		seqNames = []string{}
	}
	writeJSON(w, map[string]any{"text": text, "seq_names": seqNames})
}

// handleTextTemplateTake consumes the counters of a rendered text the page
// has just copied (the TUI's bump on y). The counter names come from the
// STORED text of the template (id, scope) names — never from the wire — so
// the page cannot advance a counter no template of this repo uses.
func (s *Server) handleTextTemplateTake(w http.ResponseWriter, r *http.Request) {
	req, scope, ok := decodeTextTemplateReq(w, r)
	if !ok {
		return
	}
	svc := s.service()
	t, ok := s.storedTextTemplate(w, r, req.ID, scope)
	if !ok {
		return
	}
	// One write: the text's counters advance together or not at all.
	if err := svc.TakeTextTemplateSeqs(r.Context(), domain.TextTemplateSeqNames(t.Body)); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}
