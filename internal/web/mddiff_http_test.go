package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/markdown"
	"github.com/homeend/gigagit/internal/mddiff"
)

func postMdDiff(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/mddiff", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	writeGuard((&Server{}).handleMdDiff)(rec, req)
	return rec
}

func TestMdDiffRendersTheLinesItIsSent(t *testing.T) {
	t.Parallel()
	rec := postMdDiff(t, `{"old":["# T","","one two\r","three"],"new":["# T","","one","two THREE"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var res mddiff.Result
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 2 || res.Rows[0].Kind != mddiff.RowSame || res.Rows[1].Kind != mddiff.RowChange {
		t.Fatalf("rows = %+v", res.Rows)
	}
	if res.New[1].Line != 3 || res.New[1].End != 4 {
		t.Fatalf("source lines = %d-%d, want 3-4", res.New[1].Line, res.New[1].End)
	}
	if !strings.Contains(rec.Body.String(), `"k":"mark"`) {
		t.Fatalf("no marked text on the wire: %s", rec.Body)
	}
}

func TestMdDiffRefusesWhatItCannotRender(t *testing.T) {
	t.Parallel()
	big, _ := json.Marshal(strings.Repeat("x", markdown.MaxInput+1))
	if rec := postMdDiff(t, `{"old":[],"new":[`+string(big)+`]}`); rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), "too large to show rendered") {
		t.Fatalf("over the parser's bound: %d %s", rec.Code, rec.Body)
	}
	huge, _ := json.Marshal(strings.Repeat("x", maxMdDiffBody))
	if rec := postMdDiff(t, `{"old":[],"new":[`+string(huge)+`]}`); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("over the body bound: %d", rec.Code)
	}
	if rec := postMdDiff(t, `{"old":`); rec.Code != http.StatusBadRequest {
		t.Fatalf("broken JSON: %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/mddiff", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	writeGuard((&Server{}).handleMdDiff)(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("no JSON content type: %d", rec.Code)
	}
}
