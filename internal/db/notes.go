package db

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/ghostersk/gowebmail/internal/crypto"
	"github.com/ghostersk/gowebmail/internal/models"
	"golang.org/x/crypto/hkdf"
)

// Per-account encryptors for notes: HKDF-SHA256(master key, "gowebmail:notes:<userID>")
// so that compromising one account's key material cannot decrypt another's notes.
// Cached per DB instance — never across DBs, whose master keys differ.

func (d *DB) notesEnc(userID int64) (*crypto.Encryptor, error) {
	d.notesMu.Lock()
	defer d.notesMu.Unlock()
	if d.notesEncMap == nil {
		d.notesEncMap = map[int64]*crypto.Encryptor{}
	}
	if e, ok := d.notesEncMap[userID]; ok {
		return e, nil
	}
	info := []byte("gowebmail:notes:" + strconv.FormatInt(userID, 10))
	key := make([]byte, 32)
	if _, err := io.ReadFull(hkdf.New(sha256.New, d.masterKey, nil, info), key); err != nil {
		return nil, fmt.Errorf("derive notes key: %w", err)
	}
	e, err := crypto.New(key)
	if err != nil {
		return nil, err
	}
	d.notesEncMap[userID] = e
	return e, nil
}

func (d *DB) CreateNote(userID int64, title, body string) (int64, error) {
	enc, err := d.notesEnc(userID)
	if err != nil {
		return 0, err
	}
	ct, err := enc.Encrypt(body)
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := d.sql.Exec(`INSERT INTO notes (user_id, title, body_enc, created_at, updated_at) VALUES (?,?,?,?,?)`,
		userID, title, ct, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (d *DB) ListNotes(userID int64) ([]models.Note, error) {
	rows, err := d.sql.Query(`SELECT id, title, updated_at FROM notes WHERE user_id=? ORDER BY updated_at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Note{}
	for rows.Next() {
		var n models.Note
		if err := rows.Scan(&n.ID, &n.Title, &n.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (d *DB) GetNote(userID, id int64) (*models.NoteFull, error) {
	var n models.NoteFull
	var ct string
	err := d.sql.QueryRow(`SELECT id, title, body_enc, updated_at FROM notes WHERE user_id=? AND id=?`, userID, id).
		Scan(&n.ID, &n.Title, &ct, &n.UpdatedAt)
	if err != nil {
		return nil, err // sql.ErrNoRows when the note is missing or owned by someone else
	}
	enc, err := d.notesEnc(userID)
	if err != nil {
		return nil, err
	}
	if n.Body, err = enc.Decrypt(ct); err != nil {
		return nil, err
	}
	return &n, nil
}

func (d *DB) UpdateNote(userID, id int64, title, body string) error {
	enc, err := d.notesEnc(userID)
	if err != nil {
		return err
	}
	ct, err := enc.Encrypt(body)
	if err != nil {
		return err
	}
	res, err := d.sql.Exec(`UPDATE notes SET title=?, body_enc=?, updated_at=? WHERE user_id=? AND id=?`,
		title, ct, time.Now().UTC().Format(time.RFC3339), userID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (d *DB) DeleteNote(userID, id int64) error {
	res, err := d.sql.Exec(`DELETE FROM notes WHERE user_id=? AND id=?`, userID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ImportNotes inserts each item as a new note (fresh timestamps); returns how many were stored.
func (d *DB) ImportNotes(userID int64, items []models.NoteImport) (int, error) {
	n := 0
	for _, it := range items {
		if _, err := d.CreateNote(userID, it.Title, it.Body); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
