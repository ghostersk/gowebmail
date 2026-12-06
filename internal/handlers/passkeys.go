package handlers

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/gorilla/mux"

	"github.com/ghostersk/gowebmail/config"
	"github.com/ghostersk/gowebmail/internal/middleware"
	"github.com/ghostersk/gowebmail/internal/models"
)

// webauthnUser adapts a models.User + its stored credentials to the library's User interface.
type webauthnUser struct {
	id    int64
	name  string
	creds []webauthn.Credential
}

func (u *webauthnUser) WebAuthnID() []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint64(b, uint64(u.id))
	return b
}
func (u *webauthnUser) WebAuthnName() string                       { return u.name }
func (u *webauthnUser) WebAuthnDisplayName() string                { return u.name }
func (u *webauthnUser) WebAuthnCredentials() []webauthn.Credential { return u.creds }

// Ceremony hand-off between begin and finish: single-use tokens over an in-memory
// session map. A server restart drops an in-flight ceremony; the user retries.
var pkCeremony = struct {
	mu sync.Mutex
	m  map[string]*pkCeremonyEntry
}{m: map[string]*pkCeremonyEntry{}}

type pkCeremonyEntry struct {
	data *webauthn.SessionData
	at   time.Time
}

func pkStore(s *webauthn.SessionData) string {
	now := time.Now()
	buf := make([]byte, 16)
	rand.Read(buf)
	tok := hex.EncodeToString(buf)
	pkCeremony.mu.Lock()
	defer pkCeremony.mu.Unlock()
	for k, v := range pkCeremony.m {
		if now.Sub(v.at) > 5*time.Minute {
			delete(pkCeremony.m, k)
		}
	}
	pkCeremony.m[tok] = &pkCeremonyEntry{data: s, at: now}
	return tok
}

func pkTake(tok string) (*webauthn.SessionData, bool) {
	pkCeremony.mu.Lock()
	defer pkCeremony.mu.Unlock()
	e, ok := pkCeremony.m[tok]
	if !ok {
		return nil, false
	}
	delete(pkCeremony.m, tok)
	return e.data, true
}

// webauthnFor builds the relying-party config from the instance's public URL
// (config BaseURL), falling back to the request's host for local installs.
func webauthnFor(cfg *config.Config, r *http.Request) (*webauthn.WebAuthn, error) {
	base := ""
	if cfg != nil {
		base = strings.TrimRight(cfg.BaseURL, "/")
	}
	if base == "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		base = scheme + "://" + r.Host
	}
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" {
		return nil, errBadRP
	}
	return webauthn.New(&webauthn.Config{
		RPDisplayName: "GoWebMail",
		RPID:          u.Hostname(),
		RPOrigins:     []string{base},
	})
}

var errBadRP = &rpError{}

// errNoUser is the sentinel for "no such user / credential / inactive user".
var errNoUser = errors.New("no such user")

type rpError struct{}

func (*rpError) Error() string { return "invalid relying party origin" }

func (h *APIHandler) passkeyUser(userID int64) (*webauthnUser, error) {
	u, err := h.db.GetUserByID(userID)
	if err != nil || u == nil {
		return nil, errNoUser
	}
	secrets, err := h.db.ListPasskeySecrets(userID)
	if err != nil {
		return nil, err
	}
	creds := make([]webauthn.Credential, 0, len(secrets))
	for _, s := range secrets {
		creds = append(creds, webauthn.Credential{ID: s.CredentialID, PublicKey: s.PublicKey})
	}
	return &webauthnUser{id: u.ID, name: u.Username, creds: creds}, nil
}

// ---- Registration (authenticated) ----

// unwrapPublicKey strips the library's envelope layers so the client receives
// exactly the PublicKeyCredentialCreation/RequestOptions object.
func unwrapPublicKey(v interface{}) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var env map[string]json.RawMessage
	if json.Unmarshal(raw, &env) != nil {
		return raw
	}
	inner, ok := env["publicKey"]
	if !ok {
		return raw
	}
	var opts map[string]json.RawMessage
	if json.Unmarshal(inner, &opts) != nil {
		return inner
	}
	if o, ok := opts["publicKey"]; ok {
		return o
	}
	return inner
}

func (h *APIHandler) PasskeyList(w http.ResponseWriter, r *http.Request) {
	list, err := h.db.ListPasskeys(middleware.GetUserID(r))
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "failed to list passkeys")
		return
	}
	h.writeJSON(w, map[string]interface{}{"passkeys": list})
}

func (h *APIHandler) PasskeyRegisterBegin(w http.ResponseWriter, r *http.Request) {
	u, err := h.passkeyUser(middleware.GetUserID(r))
	if err != nil {
		h.writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	wa, err := webauthnFor(h.cfg, r)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "passkey not configured")
		return
	}
	creation, session, err := wa.BeginRegistration(u)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "failed to begin registration")
		return
	}
	h.writeJSON(w, map[string]interface{}{"token": pkStore(session), "publicKey": unwrapPublicKey(creation)})
}

func (h *APIHandler) PasskeyRegisterFinish(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r)
	var req struct {
		Token string `json:"token"`
		Name  string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Token == "" {
		h.writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	session, ok := pkTake(req.Token)
	if !ok {
		h.writeError(w, http.StatusBadRequest, "ceremony expired or unknown")
		return
	}
	u, err := h.passkeyUser(uid)
	if err != nil {
		h.writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	wa, err := webauthnFor(h.cfg, r)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "passkey not configured")
		return
	}
	cred, err := wa.FinishRegistration(u, *session, r)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "registration failed")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "Passkey"
	}
	if err := h.db.CreatePasskey(uid, cred.ID, cred.PublicKey, name); err != nil {
		h.writeError(w, http.StatusInternalServerError, "failed to store passkey")
		return
	}
	h.writeJSON(w, map[string]bool{"ok": true})
}

func (h *APIHandler) PasskeyDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "bad passkey id")
		return
	}
	if err := h.db.DeletePasskey(middleware.GetUserID(r), id); err != nil {
		h.writeError(w, http.StatusNotFound, "not found")
		return
	}
	h.writeJSON(w, map[string]bool{"ok": true})
}

// ---- Login (unauthenticated, discoverable credentials) ----

func (h *AuthHandler) PasskeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	wa, err := webauthnFor(h.cfg, r)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "passkey not configured")
		return
	}
	asser, session, err := wa.BeginDiscoverableLogin()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to begin login")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"token": pkStore(session), "publicKey": unwrapPublicKey(asser)})
}

func (h *AuthHandler) PasskeyLoginFinish(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Token == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return
	}
	session, ok := pkTake(req.Token)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "ceremony expired or unknown")
		return
	}
	wa, err := webauthnFor(h.cfg, r)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "passkey not configured")
		return
	}
	ip := middleware.ClientIP(r)
	ua := r.UserAgent()
	handler := func(rawID, userHandle []byte) (webauthn.User, error) {
		secret, err := h.db.GetPasskeyByCredential(rawID)
		if err != nil {
			return nil, errNoUser
		}
		user, err := h.db.GetUserByID(secret.UserID)
		if err != nil || user == nil || !user.IsActive {
			return nil, errNoUser
		}
		secrets, _ := h.db.ListPasskeySecrets(secret.UserID)
		creds := make([]webauthn.Credential, 0, len(secrets))
		for _, s := range secrets {
			creds = append(creds, webauthn.Credential{ID: s.CredentialID, PublicKey: s.PublicKey})
		}
		return &webauthnUser{id: user.ID, name: user.Username, creds: creds}, nil
	}
	user, cred, err := wa.FinishPasskeyLogin(handler, *session, r)
	if err != nil || user == nil {
		h.db.WriteAudit(nil, models.AuditLoginFail, "passkey login failed", ip, ua)
		writeJSONError(w, http.StatusBadRequest, "passkey login failed")
		return
	}
	u, _ := user.(*webauthnUser)
	dbUser, err := h.db.GetUserByID(u.id)
	if err != nil || dbUser == nil || !dbUser.IsActive {
		writeJSONError(w, http.StatusForbidden, "account disabled")
		return
	}
	if res := h.db.CheckUserIPAccess(dbUser.ID, ip); res == "deny" {
		h.db.WriteAudit(&dbUser.ID, models.AuditLoginFail, "IP not in allow-list: "+ip, ip, ua)
		writeJSONError(w, http.StatusForbidden, "not authorized from this address")
		return
	}
	h.db.TouchPasskey(cred.ID)
	token, _ := h.db.CreateSession(dbUser.ID, 7*24*time.Hour)
	h.setSessionCookie(w, token)
	h.db.TouchLastLogin(dbUser.ID)
	h.db.WriteAudit(&dbUser.ID, models.AuditLogin, "passkey login from "+ip, ip, ua)
	if dbUser.MFAEnabled {
		http.Redirect(w, r, "/auth/mfa", http.StatusFound)
		return
	}
	http.Redirect(w, r, "/", http.StatusFound)
}
