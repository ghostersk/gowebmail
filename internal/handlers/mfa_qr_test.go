package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ghostersk/gowebmail/config"
)

func TestMFAQR(t *testing.T) {
	_, d, uid := newTestHandler(t)
	ah := &AuthHandler{db: d, cfg: &config.Config{}}

	// Anonymous → 401.
	rec := httptest.NewRecorder()
	ah.MFAQR(rec, httptest.NewRequest("GET", "/api/mfa/qr.png", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous qr = %d", rec.Code)
	}

	// No secret yet → 404.
	rec = httptest.NewRecorder()
	ah.MFAQR(rec, authedRequest(t, "GET", "/api/mfa/qr.png", uid, nil, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("qr without secret = %d", rec.Code)
	}

	// After setup begins, the QR renders as PNG from the stored secret.
	rec = httptest.NewRecorder()
	ah.MFASetupBegin(rec, authedRequest(t, "POST", "/api/mfa/setup", uid, nil, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("setup begin = %d %s", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); strings.Contains(body, "qrserver.com") {
		t.Fatalf("setup still leaks secret to a third-party QR service: %s", body)
	}
	rec = httptest.NewRecorder()
	ah.MFAQR(rec, authedRequest(t, "GET", "/api/mfa/qr.png", uid, nil, nil))
	if rec.Code != http.StatusOK || rec.Body.Len() < 8 || rec.Body.Bytes()[0] != 0x89 || rec.Body.Bytes()[1] != 'P' {
		t.Fatalf("qr png = %d %v", rec.Code, rec.Body.Bytes()[:min(4, rec.Body.Len())])
	}
}

func contains(h, n string) bool {
	for i := 0; i+len(n) <= len(h); i++ {
		if h[i:i+len(n)] == n {
			return true
		}
	}
	return false
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
