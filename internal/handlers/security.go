package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"

	"github.com/ghostersk/gowebmail/internal/middleware"
	"github.com/ghostersk/gowebmail/internal/models"
)

// SecurityPolicy reports the live brute-force protection settings and whitelist.
func (h *AdminHandler) SecurityPolicy(w http.ResponseWriter, r *http.Request) {
	wl, _ := h.db.ListIPWhitelist()
	h.writeJSON(w, map[string]interface{}{
		"enabled":        h.cfg.BruteEnabled,
		"max_attempts":   h.cfg.BruteMaxAttempts,
		"window_minutes": h.cfg.BruteWindowMins,
		"ban_hours":      h.cfg.BruteBanHours,
		"whitelist":      wl,
	})
}

func (h *AdminHandler) ListIPWhitelist(w http.ResponseWriter, r *http.Request) {
	wl, err := h.db.ListIPWhitelist()
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "failed to list whitelist")
		return
	}
	h.writeJSON(w, map[string]interface{}{"whitelist": wl})
}

func (h *AdminHandler) AddIPWhitelist(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IP string `json:"ip"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.IP == "" {
		h.writeError(w, http.StatusBadRequest, "ip required")
		return
	}
	if err := h.db.AddIPWhitelist(req.IP); err != nil {
		h.writeError(w, http.StatusInternalServerError, "whitelist add failed")
		return
	}
	adminID := middleware.GetUserID(r)
	h.db.WriteAudit(&adminID, models.AuditConfigChange, "whitelisted IP: "+req.IP,
		middleware.ClientIP(r), r.UserAgent())
	h.writeJSON(w, map[string]bool{"ok": true})
}

func (h *AdminHandler) RemoveIPWhitelist(w http.ResponseWriter, r *http.Request) {
	ip := mux.Vars(r)["ip"]
	if ip == "" {
		h.writeError(w, http.StatusBadRequest, "ip required")
		return
	}
	if err := h.db.RemoveIPWhitelist(ip); err != nil {
		h.writeError(w, http.StatusInternalServerError, "whitelist remove failed")
		return
	}
	adminID := middleware.GetUserID(r)
	h.db.WriteAudit(&adminID, models.AuditConfigChange, "removed IP from whitelist: "+ip,
		middleware.ClientIP(r), r.UserAgent())
	h.writeJSON(w, map[string]bool{"ok": true})
}
