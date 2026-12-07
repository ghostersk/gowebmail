package db

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/ghostersk/gowebmail/internal/models"
)

func TestSessionMetadata(t *testing.T) {
	d := newNotesDB(t)
	u, err := d.CreateUser("u1", "u1@example.com", "password123", models.RoleUser)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	tok1, err := d.CreateSession(u.ID, time.Hour, "1.2.3.4", "TestUA/1.0")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	tok2, err := d.CreateSession(u.ID, time.Hour, "9.9.9.9", "TestUA/2.0")
	if err != nil {
		t.Fatalf("CreateSession 2: %v", err)
	}
	if _, err := d.CreateSession(u.ID, -time.Hour, "8.8.8.8", "expired"); err != nil {
		t.Fatalf("CreateSession expired: %v", err)
	}

	list, err := d.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("ListSessions returned %d rows, want 2 (expired must be hidden)", len(list))
	}
	if list[0].IP != "9.9.9.9" || list[0].UserAgent != "TestUA/2.0" {
		t.Fatalf("newest session not first / metadata wrong: %+v", list[0])
	}
	if list[0].TokenPrefix != tok2[:8] || list[0].UserID != u.ID || list[0].Username != "u1" {
		t.Fatalf("session info wrong: %+v", list[0])
	}
	if strings.Contains(strings.Join([]string{list[0].TokenPrefix, list[1].TokenPrefix}, ""), tok1) {
		t.Fatal("full token leaked in listing")
	}

	// Activity refresh changes the IP when it changed.
	d.TouchSessionActivity(tok1, "5.5.5.5")
	list, _ = d.ListSessions()
	var found *models.SessionInfo
	for i := range list {
		if list[i].TokenPrefix == tok1[:8] {
			found = &list[i]
		}
	}
	if found == nil || found.IP != "5.5.5.5" {
		t.Fatalf("TouchSessionActivity did not update ip: %+v", found)
	}

	// Revoke all others keeps the kept token.
	if err := d.DeleteOtherSessions(u.ID, tok1); err != nil {
		t.Fatalf("DeleteOtherSessions: %v", err)
	}
	list, _ = d.ListSessions()
	if len(list) != 1 || list[0].TokenPrefix != tok1[:8] {
		t.Fatalf("DeleteOtherSessions left %+v", list)
	}

	if _, err := d.GetSessionByID(999999); err != sql.ErrNoRows {
		t.Fatalf("GetSessionByID unknown = %v, want ErrNoRows", err)
	}
}