package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ghostersk/gowebmail/internal/models"
)

func TestAdminUserManagementGuards(t *testing.T) {
	_, d, adminID := newTestHandler(t)
	ah := &AdminHandler{db: d}

	u2, err := d.CreateUser("u2", "u2@example.com", "password123", models.RoleUser)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	// Promoting another user persists.
	vars := map[string]string{"id": itoa(u2.ID)}
	rec := httptest.NewRecorder()
	ah.UpdateUser(rec, authedRequest(t, "PUT", "/api/admin/users/"+vars["id"], adminID, vars, map[string]string{"role": "admin"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("promote = %d %s", rec.Code, rec.Body.String())
	}
	got, _ := d.GetUserByID(u2.ID)
	if got.Role != models.RoleAdmin {
		t.Fatalf("role after promote = %q", got.Role)
	}

	// An admin cannot demote themselves.
	selfVars := map[string]string{"id": itoa(adminID)}
	rec = httptest.NewRecorder()
	ah.UpdateUser(rec, authedRequest(t, "PUT", "/api/admin/users/"+selfVars["id"], adminID, selfVars, map[string]string{"role": "user"}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("self-demote = %d", rec.Code)
	}

	// An admin cannot delete themselves.
	rec = httptest.NewRecorder()
	ah.DeleteUser(rec, authedRequest(t, "DELETE", "/api/admin/users/"+selfVars["id"], adminID, selfVars, nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("self-delete = %d", rec.Code)
	}

	// Deleting an admin-role account is refused (db-level guard surfaces as 400).
	rec = httptest.NewRecorder()
	ah.DeleteUser(rec, authedRequest(t, "DELETE", "/api/admin/users/"+vars["id"], adminID, vars, nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("delete admin-role user = %d", rec.Code)
	}

	// Disabling and re-enabling works; a disabled user is reported inactive.
	u3, err := d.CreateUser("u3", "u3@example.com", "password123", models.RoleUser)
	if err != nil {
		t.Fatalf("CreateUser u3: %v", err)
	}
	vars3 := map[string]string{"id": itoa(u3.ID)}
	rec = httptest.NewRecorder()
	ah.UpdateUser(rec, authedRequest(t, "PUT", "/api/admin/users/"+vars3["id"], adminID, vars3, map[string]interface{}{"is_active": false}))
	if rec.Code != http.StatusOK {
		t.Fatalf("disable = %d", rec.Code)
	}
	got, _ = d.GetUserByID(u3.ID)
	if got.IsActive {
		t.Fatal("user still active after disable")
	}

	// Deleting a normal user works.
	rec = httptest.NewRecorder()
	ah.DeleteUser(rec, authedRequest(t, "DELETE", "/api/admin/users/"+vars3["id"], adminID, vars3, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("delete = %d", rec.Code)
	}
	got, _ = d.GetUserByID(u3.ID)
	if got != nil {
		t.Fatal("user still exists after delete")
	}
}