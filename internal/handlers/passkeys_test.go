package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ghostersk/gowebmail/config"
)

func TestPasskeyEndpoints(t *testing.T) {
	h, d, uid := newTestHandler(t)
	ah := &AuthHandler{db: d, cfg: &config.Config{}}

	// Registration begin: anonymous → 401; authenticated → options with a challenge.
	rec := httptest.NewRecorder()
	h.PasskeyRegisterBegin(rec, httptest.NewRequest("POST", "/api/passkeys/register/begin", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous register begin = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.PasskeyRegisterBegin(rec, authedRequest(t, "POST", "/api/passkeys/register/begin", uid, nil, nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("register begin = %d %s", rec.Code, body)
	}
	var begin struct {
		Token     string `json:"token"`
		PublicKey struct {
			Challenge string `json:"challenge"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal([]byte(body), &begin); err != nil {
		t.Fatalf("decode: %v (%s)", err, body)
	}
	if begin.Token == "" || begin.PublicKey.Challenge == "" {
		t.Fatalf("begin payload missing token/challenge: %s", body)
	}
	if strings.Contains(body, "admin@") {
		t.Fatal("begin payload leaks user email")
	}

	// Finish with an expired/unknown token → 400, never 500.
	rec = httptest.NewRecorder()
	h.PasskeyRegisterFinish(rec, authedRequest(t, "POST", "/api/passkeys/register/finish", uid, nil, map[string]string{"token": "nope", "name": "x"}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("register finish bad token = %d", rec.Code)
	}

	// Discoverable login begin works anonymously; finish rejects unknown tokens.
	rec = httptest.NewRecorder()
	ah.PasskeyLoginBegin(rec, httptest.NewRequest("POST", "/auth/passkey/login/begin", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("login begin = %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	ah.PasskeyLoginFinish(rec, httptest.NewRequest("POST", "/auth/passkey/login/finish", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("login finish bad token = %d", rec.Code)
	}

	// List/delete are scoped to the session user.
	cred := []byte{1, 2, 3, 4}
	if err := d.CreatePasskey(uid, cred, []byte("pub"), "Mine"); err != nil {
		t.Fatalf("CreatePasskey: %v", err)
	}
	rec = httptest.NewRecorder()
	h.PasskeyList(rec, authedRequest(t, "GET", "/api/passkeys", uid+100, nil, nil))
	var other struct {
		Passkeys []map[string]interface{} `json:"passkeys"`
	}
	decodeJSON(t, rec, &other)
	if len(other.Passkeys) != 0 {
		t.Fatalf("other user sees passkeys: %+v", other)
	}
	rec = httptest.NewRecorder()
	h.PasskeyList(rec, authedRequest(t, "GET", "/api/passkeys", uid, nil, nil))
	var mine struct {
		Passkeys []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"passkeys"`
	}
	decodeJSON(t, rec, &mine)
	if len(mine.Passkeys) != 1 || mine.Passkeys[0].Name != "Mine" {
		t.Fatalf("owner list = %+v", mine)
	}
	vars := map[string]string{"id": itoa(mine.Passkeys[0].ID)}
	rec = httptest.NewRecorder()
	h.PasskeyDelete(rec, authedRequest(t, "DELETE", "/api/passkeys/"+vars["id"], uid+100, vars, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-user delete = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.PasskeyDelete(rec, authedRequest(t, "DELETE", "/api/passkeys/"+vars["id"], uid, vars, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("owner delete = %d", rec.Code)
	}
}