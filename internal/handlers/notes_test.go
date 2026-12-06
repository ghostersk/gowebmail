package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ghostersk/gowebmail/internal/models"
)

func TestNotesAPIRoundTrip(t *testing.T) {
	h, _, uid := newTestHandler(t)

	rec := httptest.NewRecorder()
	h.CreateNote(rec, authedRequest(t, "POST", "/api/notes", uid, nil, map[string]string{"title": "Shopping", "body": "milk, eggs"}))
	var created struct{ ID int64 `json:"id"` }
	decodeJSON(t, rec, &created)
	if created.ID == 0 {
		t.Fatalf("CreateNote returned no id: %s", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ListNotes(rec, authedRequest(t, "GET", "/api/notes", uid, nil, nil))
	var list struct{ Notes []models.Note `json:"notes"` }
	decodeJSON(t, rec, &list)
	if len(list.Notes) != 1 || list.Notes[0].Title != "Shopping" {
		t.Fatalf("ListNotes = %+v", list)
	}

	vars := map[string]string{"id": itoa(created.ID)}
	rec = httptest.NewRecorder()
	h.GetNote(rec, authedRequest(t, "GET", "/api/notes/"+vars["id"], uid, vars, nil))
	var full models.NoteFull
	decodeJSON(t, rec, &full)
	if full.Body != "milk, eggs" {
		t.Fatalf("GetNote body = %q", full.Body)
	}

	rec = httptest.NewRecorder()
	h.UpdateNote(rec, authedRequest(t, "PUT", "/api/notes/"+vars["id"], uid, vars, map[string]string{"title": "Shopping 2", "body": "bread"}))
	rec = httptest.NewRecorder()
	h.GetNote(rec, authedRequest(t, "GET", "/api/notes/"+vars["id"], uid, vars, nil))
	decodeJSON(t, rec, &full)
	if full.Title != "Shopping 2" || full.Body != "bread" {
		t.Fatalf("after update = %+v", full)
	}

	rec = httptest.NewRecorder()
	h.DeleteNote(rec, authedRequest(t, "DELETE", "/api/notes/"+vars["id"], uid, vars, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("DeleteNote = %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.GetNote(rec, authedRequest(t, "GET", "/api/notes/"+vars["id"], uid, vars, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GetNote after delete = %d", rec.Code)
	}
}

func TestNotesAPIIsolationAndValidation(t *testing.T) {
	h, _, uid1 := newTestHandler(t)
	uid2 := uid1 + 100

	rec := httptest.NewRecorder()
	h.CreateNote(rec, authedRequest(t, "POST", "/api/notes", uid1, nil, map[string]string{"title": "private", "body": "mine"}))
	var created struct{ ID int64 `json:"id"` }
	decodeJSON(t, rec, &created)

	// User 2 sees an empty list and gets 404 on user 1's note.
	rec = httptest.NewRecorder()
	h.ListNotes(rec, authedRequest(t, "GET", "/api/notes", uid2, nil, nil))
	var list struct{ Notes []models.Note `json:"notes"` }
	decodeJSON(t, rec, &list)
	if len(list.Notes) != 0 {
		t.Fatalf("user 2 list = %+v", list)
	}
	vars := map[string]string{"id": itoa(created.ID)}
	rec = httptest.NewRecorder()
	h.GetNote(rec, authedRequest(t, "GET", "/api/notes/"+vars["id"], uid2, vars, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-user GetNote = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.DeleteNote(rec, authedRequest(t, "DELETE", "/api/notes/"+vars["id"], uid2, vars, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-user DeleteNote = %d", rec.Code)
	}

	// Import round-trip: export user 1's notes, import them as user 2.
	rec = httptest.NewRecorder()
	h.ExportNotes(rec, authedRequest(t, "GET", "/api/notes/export", uid1, nil, nil))
	var exp struct{ Notes []models.NoteImport `json:"notes"` }
	decodeJSON(t, rec, &exp)
	if len(exp.Notes) != 1 || exp.Notes[0].Body != "mine" {
		t.Fatalf("export = %+v", exp)
	}
	rec = httptest.NewRecorder()
	h.ImportNotes(rec, authedRequest(t, "POST", "/api/notes/import", uid2, nil, exp))
	var imp struct{ Imported int `json:"imported"` }
	decodeJSON(t, rec, &imp)
	if imp.Imported != 1 {
		t.Fatalf("import = %+v", imp)
	}

	// Malformed import: missing title → 400, nothing inserted.
	rec = httptest.NewRecorder()
	h.ImportNotes(rec, authedRequest(t, "POST", "/api/notes/import", uid1, nil, map[string]interface{}{
		"notes": []map[string]string{{"body": "x"}},
	}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("title-less import = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ImportNotes(rec, authedRequest(t, "POST", "/api/notes/import", uid1, nil, map[string]string{"notes": "garbage"}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("garbage import = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ListNotes(rec, authedRequest(t, "GET", "/api/notes", uid1, nil, nil))
	decodeJSON(t, rec, &list)
	if len(list.Notes) != 1 {
		t.Fatalf("list after failed imports = %+v", list)
	}
}