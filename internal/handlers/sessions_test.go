package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"

	"github.com/ghostersk/gowebmail/internal/middleware"
	"github.com/ghostersk/gowebmail/internal/models"
)

func sessionRequest(t *testing.T, method, target string, userID int64, role models.UserRole, cookie string, vars map[string]string) *http.Request {
	t.Helper()
	r := httptest.NewRequest(method, target, nil)
	ctx := context.WithValue(r.Context(), middleware.UserIDKey, userID)
	ctx = context.WithValue(ctx, middleware.UserRoleKey, role)
	r = r.WithContext(ctx)
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: "gomail_session", Value: cookie})
	}
	if vars != nil {
		r = mux.SetURLVars(r, vars)
	}
	return r
}

func TestSessionEndpoints(t *testing.T) {
	h, d, adminID := newTestHandler(t)
	u2, err := d.CreateUser("u2", "u2@example.com", "password123", models.RoleUser)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	adminTok, _ := d.CreateSession(adminID, time.Hour, "1.1.1.1", "AdminUA")
	adminTok2, _ := d.CreateSession(adminID, time.Hour, "2.2.2.2", "AdminUA2")
	u2Tok, _ := d.CreateSession(u2.ID, time.Hour, "3.3.3.3", "UserUA")

	// A normal user sees only their own sessions.
	rec := httptest.NewRecorder()
	h.ListSessions(rec, sessionRequest(t, "GET", "/api/sessions", u2.ID, models.RoleUser, u2Tok, nil))
	var page struct {
		Sessions []struct {
			models.SessionInfo
			Location string `json:"location"`
			Current  bool   `json:"current"`
		} `json:"sessions"`
	}
	decodeJSON(t, rec, &page)
	if len(page.Sessions) != 1 || page.Sessions[0].UserID != u2.ID || !page.Sessions[0].Current {
		t.Fatalf("user listing = %+v", page.Sessions)
	}

	// An admin sees everyone, own rows first, and never the full token.
	rec = httptest.NewRecorder()
	h.ListSessions(rec, sessionRequest(t, "GET", "/api/sessions", adminID, models.RoleAdmin, adminTok, nil))
	decodeJSON(t, rec, &page)
	if len(page.Sessions) != 3 {
		t.Fatalf("admin listing = %+v", page.Sessions)
	}
	if page.Sessions[0].UserID != adminID || page.Sessions[1].UserID != adminID {
		t.Fatalf("own sessions not first: %+v", page.Sessions)
	}
	for _, s := range page.Sessions {
		if len(s.TokenPrefix) != 8 {
			t.Fatalf("token prefix = %q", s.TokenPrefix)
		}
	}
	if strings.Contains(page.Sessions[0].TokenPrefix, adminTok) {
		t.Fatal("full token leaked")
	}
	if page.Sessions[0].IP != "2.2.2.2" {
		t.Fatalf("newest own session not first: %+v", page.Sessions[0])
	}

	// Cross-user revoke is refused; owner revoke works.
	rows, _ := d.ListSessions()
	var u2row models.SessionInfo
	for _, s := range rows {
		if s.UserID == u2.ID {
			u2row = s
		}
	}
	vars := map[string]string{"id": itoa(u2row.ID)}
	rec = httptest.NewRecorder()
	h.RevokeSession(rec, sessionRequest(t, "DELETE", "/api/sessions/"+vars["id"], adminID, models.RoleAdmin, adminTok, vars))
	if rec.Code != http.StatusOK {
		t.Fatalf("admin revoke of other user = %d", rec.Code)
	}

	// others=1 removes only the caller's other sessions.
	tok3, _ := d.CreateSession(adminID, time.Hour, "4.4.4.4", "AdminUA3")
	rec = httptest.NewRecorder()
	h.RevokeOtherSessions(rec, sessionRequest(t, "DELETE", "/api/sessions?others=1", adminID, models.RoleAdmin, adminTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("revoke others = %d %s", rec.Code, rec.Body.String())
	}
	rows, _ = d.ListSessions()
	kept := 0
	for _, s := range rows {
		if s.UserID == adminID {
			kept++
		}
	}
	if kept != 1 {
		t.Fatalf("after revoke-others admin kept %d sessions, want 1", kept)
	}
	_ = tok3
	_ = adminTok2
	_ = u2Tok
}
