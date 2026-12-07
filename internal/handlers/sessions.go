package handlers

import (
	"database/sql"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"

	"github.com/ghostersk/gowebmail/internal/geo"
	"github.com/ghostersk/gowebmail/internal/middleware"
	"github.com/ghostersk/gowebmail/internal/models"
)

type sessionRow struct {
	models.SessionInfo
	Location string `json:"location"`
	Current  bool   `json:"current"`
}

// ListSessions returns live sessions. Admins see every user's sessions with
// their own first; normal users see only their own. Full tokens never leave.
func (h *APIHandler) ListSessions(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r)
	isAdmin := middleware.GetUserRole(r) == models.RoleAdmin
	rows, err := h.db.ListSessions()
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "failed to list sessions")
		return
	}
	cookie, _ := r.Cookie("gomail_session")
	current := ""
	if cookie != nil {
		current = cookie.Value
	}

	out := []sessionRow{}
	own, others := []sessionRow{}, []sessionRow{}
	for _, s := range rows {
		row := sessionRow{SessionInfo: s, Location: geo.Lookup(s.IP).Country}
		if cookie != nil && s.TokenPrefix == current[:min(8, len(current))] {
			row.Current = true
		}
		if s.UserID == uid {
			own = append(own, row)
		} else {
			others = append(others, row)
		}
	}
	out = append(out, own...)
	if isAdmin {
		out = append(out, others...)
	}
	h.writeJSON(w, map[string]interface{}{"sessions": out})
}

// RevokeSession removes one session; admins may revoke any, users only their own.
func (h *APIHandler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "bad session id")
		return
	}
	s, err := h.db.GetSessionByID(id)
	if err != nil {
		if err == sql.ErrNoRows {
			h.writeError(w, http.StatusNotFound, "session not found")
			return
		}
		h.writeError(w, http.StatusInternalServerError, "revoke failed")
		return
	}
	uid := middleware.GetUserID(r)
	if s.UserID != uid && middleware.GetUserRole(r) != models.RoleAdmin {
		h.writeError(w, http.StatusForbidden, "not your session")
		return
	}
	if err := h.db.DeleteSessionByID(id); err != nil {
		h.writeError(w, http.StatusInternalServerError, "revoke failed")
		return
	}
	h.db.WriteAudit(&uid, models.AuditSessionRevoke,
		"revoked session "+strconv.FormatInt(id, 10)+" of "+s.Email,
		middleware.ClientIP(r), r.UserAgent())
	h.writeJSON(w, map[string]bool{"ok": true})
}

// RevokeOtherSessions removes every session of the caller except the current one.
func (h *APIHandler) RevokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("others") != "1" {
		h.writeError(w, http.StatusBadRequest, "missing others=1")
		return
	}
	cookie, _ := r.Cookie("gomail_session")
	if cookie == nil {
		h.writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	uid := middleware.GetUserID(r)
	if err := h.db.DeleteOtherSessions(uid, cookie.Value); err != nil {
		h.writeError(w, http.StatusInternalServerError, "revoke failed")
		return
	}
	h.db.WriteAudit(&uid, models.AuditSessionRevoke, "revoked all other sessions",
		middleware.ClientIP(r), r.UserAgent())
	h.writeJSON(w, map[string]bool{"ok": true})
}
