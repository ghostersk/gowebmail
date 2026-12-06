package db

import (
	"bytes"
	"database/sql"
	"testing"
)

func TestPasskeyStorage(t *testing.T) {
	d := newNotesDB(t)
	cred := []byte("credential-one")
	if err := d.CreatePasskey(1, cred, []byte("pubkey-one"), "Laptop"); err != nil {
		t.Fatalf("CreatePasskey: %v", err)
	}
	list, err := d.ListPasskeys(1)
	if err != nil || len(list) != 1 || list[0].Name != "Laptop" {
		t.Fatalf("ListPasskeys = %+v, %v", list, err)
	}
	if err := d.CreatePasskey(1, cred, []byte("pubkey-two"), "dup"); err == nil {
		t.Fatal("duplicate credential_id accepted")
	}
	s, err := d.GetPasskeyByCredential(cred)
	if err != nil || !bytes.Equal(s.PublicKey, []byte("pubkey-one")) || s.UserID != 1 {
		t.Fatalf("GetPasskeyByCredential = %+v, %v", s, err)
	}
	if _, err := d.GetPasskeyByCredential([]byte("nope")); err != sql.ErrNoRows {
		t.Fatalf("unknown credential = %v, want ErrNoRows", err)
	}
	// User 2 cannot delete user 1's passkey.
	var pid int64
	if err := d.sql.QueryRow(`SELECT id FROM user_passkeys WHERE credential_id=?`, cred).Scan(&pid); err != nil {
		t.Fatalf("select id: %v", err)
	}
	if err := d.DeletePasskey(2, pid); err != sql.ErrNoRows {
		t.Fatalf("cross-user DeletePasskey = %v, want ErrNoRows", err)
	}
	if err := d.TouchPasskey(cred); err != nil {
		t.Fatalf("TouchPasskey: %v", err)
	}
	list, _ = d.ListPasskeys(1)
	if list[0].LastUsedAt == "" {
		t.Fatal("last_used_at not set")
	}
	if err := d.DeletePasskey(1, pid); err != nil {
		t.Fatalf("DeletePasskey: %v", err)
	}
}