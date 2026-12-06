package db

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func newNotesDB(t *testing.T) *DB {
	t.Helper()
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 7)
	}
	d, err := New(filepath.Join(t.TempDir(), "t.db"), key)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	if err := d.Migrate(); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return d
}

func TestNotesCRUD(t *testing.T) {
	d := newNotesDB(t)
	id, err := d.CreateNote(1, "Groceries", "milk, eggs")
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	list, err := d.ListNotes(1)
	if err != nil || len(list) != 1 || list[0].Title != "Groceries" {
		t.Fatalf("ListNotes = %+v, %v", list, err)
	}
	n, err := d.GetNote(1, id)
	if err != nil || n.Body != "milk, eggs" {
		t.Fatalf("GetNote = %+v, %v", n, err)
	}
	if err := d.UpdateNote(1, id, "Groceries v2", "bread"); err != nil {
		t.Fatalf("UpdateNote: %v", err)
	}
	n, _ = d.GetNote(1, id)
	if n.Title != "Groceries v2" || n.Body != "bread" {
		t.Fatalf("after update = %+v", n)
	}
	if err := d.DeleteNote(1, id); err != nil {
		t.Fatalf("DeleteNote: %v", err)
	}
	if _, err := d.GetNote(1, id); err != sql.ErrNoRows {
		t.Fatalf("GetNote after delete = %v, want ErrNoRows", err)
	}
}

func TestNotesBodyEncryptedAtRest(t *testing.T) {
	d := newNotesDB(t)
	id, err := d.CreateNote(1, "t", "secret plaintext marker")
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	var ct string
	if err := d.sql.QueryRow(`SELECT body_enc FROM notes WHERE id=?`, id).Scan(&ct); err != nil {
		t.Fatalf("raw select: %v", err)
	}
	if ct == "" || strings.Contains(ct, "secret plaintext marker") {
		t.Fatalf("body stored in plaintext: %q", ct)
	}
}

func TestNotesEmptyBodyRoundTrip(t *testing.T) {
	d := newNotesDB(t)
	id, err := d.CreateNote(1, "empty", "")
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	n, err := d.GetNote(1, id)
	if err != nil || n.Body != "" {
		t.Fatalf("GetNote = %+v, %v; want empty body", n, err)
	}
}

func TestNotesCrossUserIsolation(t *testing.T) {
	d := newNotesDB(t)
	id, err := d.CreateNote(1, "private", "mine")
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	if _, err := d.GetNote(2, id); err != sql.ErrNoRows {
		t.Fatalf("GetNote as user 2 = %v, want ErrNoRows", err)
	}
	if err := d.UpdateNote(2, id, "x", "y"); err != sql.ErrNoRows {
		t.Fatalf("UpdateNote as user 2 = %v, want ErrNoRows", err)
	}
	if err := d.DeleteNote(2, id); err != sql.ErrNoRows {
		t.Fatalf("DeleteNote as user 2 = %v, want ErrNoRows", err)
	}
	list, err := d.ListNotes(2)
	if err != nil || len(list) != 0 {
		t.Fatalf("ListNotes as user 2 = %+v, %v", list, err)
	}
}

func TestNotesPerUserKeysDiffer(t *testing.T) {
	d := newNotesDB(t)
	if _, err := d.CreateNote(1, "same", "same body"); err != nil {
		t.Fatalf("CreateNote user 1: %v", err)
	}
	id2, err := d.CreateNote(2, "same", "same body")
	if err != nil {
		t.Fatalf("CreateNote user 2: %v", err)
	}
	var ct1, ct2 string
	if err := d.sql.QueryRow(`SELECT body_enc FROM notes WHERE user_id=1`).Scan(&ct1); err != nil {
		t.Fatalf("raw 1: %v", err)
	}
	if err := d.sql.QueryRow(`SELECT body_enc FROM notes WHERE id=?`, id2).Scan(&ct2); err != nil {
		t.Fatalf("raw 2: %v", err)
	}
	if ct1 == ct2 {
		t.Fatal("user 1 and user 2 notes encrypted with the same key material")
	}
}