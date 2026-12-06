package db

import (
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/ghostersk/gowebmail/internal/models"
)

func (d *DB) CreatePasskey(userID int64, credID, pubKey []byte, name string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := d.sql.Exec(`INSERT INTO user_passkeys (user_id, credential_id, public_key, name, created_at, last_used_at) VALUES (?,?,?,?,?,?)`,
		userID, credID, pubKey, name, now, now)
	return err
}

func (d *DB) ListPasskeys(userID int64) ([]models.Passkey, error) {
	rows, err := d.sql.Query(`SELECT credential_id, name, created_at, last_used_at FROM user_passkeys WHERE user_id=? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Passkey{}
	for rows.Next() {
		var credID []byte
		var p models.Passkey
		if err := rows.Scan(&credID, &p.Name, &p.CreatedAt, &p.LastUsedAt); err != nil {
			return nil, err
		}
		p.ID = hex.EncodeToString(credID)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (d *DB) GetPasskeyByCredential(credID []byte) (*models.PasskeySecret, error) {
	var s models.PasskeySecret
	var id int64
	err := d.sql.QueryRow(`SELECT id, user_id, name, credential_id, public_key FROM user_passkeys WHERE credential_id=?`, credID).
		Scan(&id, &s.UserID, &s.Name, &s.CredentialID, &s.PublicKey)
	if err != nil {
		return nil, err
	}
	s.ID = id
	return &s, nil
}

func (d *DB) DeletePasskey(userID, id int64) error {
	res, err := d.sql.Exec(`DELETE FROM user_passkeys WHERE user_id=? AND id=?`, userID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (d *DB) TouchPasskey(credID []byte) error {
	_, err := d.sql.Exec(`UPDATE user_passkeys SET last_used_at=? WHERE credential_id=?`,
		time.Now().UTC().Format(time.RFC3339), credID)
	if err != nil {
		return fmt.Errorf("touch passkey: %w", err)
	}
	return nil
}