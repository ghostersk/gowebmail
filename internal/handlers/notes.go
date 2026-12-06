package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/ghostersk/gowebmail/internal/models"
	"github.com/ghostersk/gowebmail/internal/middleware"

	"github.com/gorilla/mux"
)

// ---- Notes: per-user encrypted notes (bodies encrypted at rest, see internal/db/notes.go) ----

func (h *APIHandler) ListNotes(w http.ResponseWriter, r *http.Request) {
	notes, err := h.db.ListNotes(middleware.GetUserID(r))
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "failed to list notes")
		return
	}
	h.writeJSON(w, map[string]interface{}{"notes": notes})
}

func (h *APIHandler) GetNote(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "bad note id")
		return
	}
	n, err := h.db.GetNote(middleware.GetUserID(r), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			h.writeError(w, http.StatusNotFound, "not found")
			return
		}
		h.writeError(w, http.StatusInternalServerError, "failed to load note")
		return
	}
	h.writeJSON(w, n)
}

func (h *APIHandler) CreateNote(w http.ResponseWriter, r *http.Request) {
	var req models.NoteImport
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if req.Title == "" {
		h.writeError(w, http.StatusBadRequest, "title is required")
		return
	}
	id, err := h.db.CreateNote(middleware.GetUserID(r), req.Title, req.Body)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "failed to create note")
		return
	}
	h.writeJSON(w, map[string]int64{"id": id})
}

func (h *APIHandler) UpdateNote(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "bad note id")
		return
	}
	var req models.NoteImport
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := h.db.UpdateNote(middleware.GetUserID(r), id, req.Title, req.Body); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			h.writeError(w, http.StatusNotFound, "not found")
			return
		}
		h.writeError(w, http.StatusInternalServerError, "failed to update note")
		return
	}
	h.writeJSON(w, map[string]bool{"ok": true})
}

func (h *APIHandler) DeleteNote(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "bad note id")
		return
	}
	if err := h.db.DeleteNote(middleware.GetUserID(r), id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			h.writeError(w, http.StatusNotFound, "not found")
			return
		}
		h.writeError(w, http.StatusInternalServerError, "failed to delete note")
		return
	}
	h.writeJSON(w, map[string]bool{"ok": true})
}

// ExportNotes returns the user's notes with plaintext bodies — that is the point of an export.
func (h *APIHandler) ExportNotes(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	list, err := h.db.ListNotes(userID)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "failed to export notes")
		return
	}
	out := make([]models.NoteImport, 0, len(list))
	for _, n := range list {
		full, err := h.db.GetNote(userID, n.ID)
		if err != nil {
			h.writeError(w, http.StatusInternalServerError, "failed to export notes")
			return
		}
		out = append(out, models.NoteImport{Title: full.Title, Body: full.Body, UpdatedAt: full.UpdatedAt})
	}
	h.writeJSON(w, map[string]interface{}{"notes": out})
}

// ImportNotes inserts each incoming note as a new note; rejects the whole file
// if any entry lacks a title, so nothing half-imports.
func (h *APIHandler) ImportNotes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Notes []models.NoteImport `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	for _, n := range req.Notes {
		if n.Title == "" {
			h.writeError(w, http.StatusBadRequest, "every note needs a title")
			return
		}
	}
	n, err := h.db.ImportNotes(middleware.GetUserID(r), req.Notes)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "failed to import notes")
		return
	}
	h.writeJSON(w, map[string]int{"imported": n})
}