package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ghostersk/gowebmail/config"
	"github.com/ghostersk/gowebmail/internal/geo"
	"github.com/ghostersk/gowebmail/internal/middleware"
)

func TestSecurityWhitelistAndPolicy(t *testing.T) {
	_, d, adminID := newTestHandler(t)
	// Offline geo so the middleware's per-request lookup never hits the network.
	if err := geo.LoadDB("../../tests/ipinfo_lite.mmdb"); err == nil {
		t.Cleanup(func() { geo.LoadDB("") })
	}
	ah := &AdminHandler{db: d, cfg: &config.Config{
		BruteEnabled: true, BruteMaxAttempts: 5, BruteWindowMins: 60, BruteBanHours: 12,
	}}

	// Policy endpoint shape.
	rec := httptest.NewRecorder()
	ah.SecurityPolicy(rec, authedRequest(t, "GET", "/api/admin/security-policy", adminID, nil, nil))
	var policy struct {
		Enabled       bool     `json:"enabled"`
		MaxAttempts   int      `json:"max_attempts"`
		WindowMinutes int      `json:"window_minutes"`
		BanHours      int      `json:"ban_hours"`
		Whitelist     []string `json:"whitelist"`
	}
	decodeJSON(t, rec, &policy)
	if !policy.Enabled || policy.MaxAttempts != 5 || policy.WindowMinutes != 60 || policy.BanHours != 12 {
		t.Fatalf("policy = %+v", policy)
	}

	// Whitelist CRUD round-trip through the handlers.
	rec = httptest.NewRecorder()
	ah.AddIPWhitelist(rec, authedRequest(t, "POST", "/api/admin/ip-whitelist", adminID, nil, map[string]string{"ip": "192.0.2.55"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("add whitelist = %d %s", rec.Code, rec.Body.String())
	}
	if !d.IsIPWhitelistedDB("192.0.2.55") {
		t.Fatal("ip not whitelisted after add")
	}
	rec = httptest.NewRecorder()
	ah.ListIPWhitelist(rec, authedRequest(t, "GET", "/api/admin/ip-whitelist", adminID, nil, nil))
	var wl struct {
		Whitelist []string `json:"whitelist"`
	}
	decodeJSON(t, rec, &wl)
	if len(wl.Whitelist) != 1 || wl.Whitelist[0] != "192.0.2.55" {
		t.Fatalf("list whitelist = %+v", wl)
	}

	// Middleware: a blocked IP gets 403; the whitelisted one passes even while blocked.
	stub := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	handler := middleware.BruteForceProtect(d, ah.cfg, stub)
	d.BlockIP("192.0.2.55", "test", "", "", 5, 12)
	d.BlockIP("198.51.100.7", "test", "", "", 5, 12)
	req := httptest.NewRequest("POST", "/auth/login", nil)
	req.RemoteAddr = "198.51.100.7:1234"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("blocked ip = %d, want 403", rec.Code)
	}
	req = httptest.NewRequest("POST", "/auth/login", nil)
	req.RemoteAddr = "192.0.2.55:1234"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("whitelisted ip = %d, want 200", rec.Code)
	}

	// Remove proves deletion works.
	rec = httptest.NewRecorder()
	ah.RemoveIPWhitelist(rec, authedRequest(t, "DELETE", "/api/admin/ip-whitelist/192.0.2.55", adminID, map[string]string{"ip": "192.0.2.55"}, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("remove whitelist = %d %s", rec.Code, rec.Body.String())
	}
	if d.IsIPWhitelistedDB("192.0.2.55") {
		t.Fatal("ip still whitelisted after remove")
	}
}
