package own

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	oauth "authelia.com/provider/oauth2"
)

func testSettings(t *testing.T) Settings {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return Settings{Issuer: "https://owner.example.invalid", Resource: "https://owner.example.invalid/mcp", Subject: "synthetic-owner", Database: filepath.Join(dir, DBName), Scopes: []string{"identity.read", "contacts.read"}}
}
func testClient(t *testing.T, s Settings, id string) {
	t.Helper()
	if _, err := Administer(t.Context(), s, "register-client", &Client{ID: id, RedirectURIs: []string{"https://agent.example.invalid/callback"}, Scopes: []string{"identity.read"}}); err != nil {
		t.Fatal(err)
	}
}

type tokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
}

func formRequest(a *Authority, path string, form url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", a.settings.Issuer+prefix+path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}
func issue(t *testing.T, a *Authority, client string) tokens {
	t.Helper()
	// Storage/provider integration test. The distinct browser acceptance test
	// exercises real owner authentication and consent instead of this fixture.
	verifier := base64.RawURLEncoding.EncodeToString(randomBytes(t))
	challenge := sha256.Sum256([]byte(verifier))
	form := url.Values{"client_id": {client}, "redirect_uri": {"https://agent.example.invalid/callback"}, "response_type": {"code"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"}, "scope": {"identity.read"}, "state": {randomID()}, "resource": {a.settings.Resource}}
	req := httptest.NewRequest("GET", a.settings.Issuer+prefix+"authorize?"+form.Encode(), nil)
	ar, err := a.authorization(req)
	if err != nil {
		t.Fatal("authorization request", err)
	}
	ar.GrantScope("identity.read")
	ar.GrantResource(a.settings.Resource)
	tx, err := a.store.BeginTX(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer a.store.Rollback(tx)
	response, err := a.provider.NewAuthorizeResponse(tx, ar, &oauth.DefaultSession{Subject: a.settings.Subject})
	if err != nil {
		t.Fatal("authorization response", err)
	}
	if err = a.store.Commit(tx); err != nil {
		t.Fatal(err)
	}
	w := formRequest(a, "token", url.Values{"client_id": {client}, "redirect_uri": {"https://agent.example.invalid/callback"}, "grant_type": {"authorization_code"}, "code": {response.GetCode()}, "code_verifier": {verifier}, "resource": {a.settings.Resource}})
	return parseTokens(t, w)
}
func randomBytes(t *testing.T) []byte {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}
func parseTokens(t *testing.T, w *httptest.ResponseRecorder) tokens {
	t.Helper()
	if w.Code != 200 {
		var body map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		t.Fatalf("token request: %d (%v, %v)", w.Code, body["error"], body["error_description"])
	}
	var result tokens
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Access == "" || result.Refresh == "" {
		t.Fatal("missing access or refresh token")
	}
	return result
}
func requireGrant(t *testing.T, a *Authority, token string, expected int) {
	t.Helper()
	scope, status := a.Grant(t.Context(), token)
	if status != expected || status == 200 && !slices.Equal(scope, []string{"identity.read"}) {
		t.Fatalf("grant status %d, wanted %d", status, expected)
	}
}
func TestDurableLibraryLifecycle(t *testing.T) {
	s := testSettings(t)
	testClient(t, s, "agent-one")
	testClient(t, s, "agent-two")
	key := randomBytes(t)
	a, err := Open(t.Context(), s, key)
	if err != nil {
		t.Fatal(err)
	}
	first := issue(t, a, "agent-one")
	second := issue(t, a, "agent-two")
	requireGrant(t, a, first.Access, 200)
	requireGrant(t, a, first.Refresh, 401)
	requireGrant(t, a, second.Access, 200)
	if err = a.Close(); err != nil {
		t.Fatal(err)
	}
	a, err = Open(t.Context(), s, key)
	if err != nil {
		t.Fatal(err)
	}
	requireGrant(t, a, first.Access, 200)
	w := formRequest(a, "token", url.Values{"client_id": {"agent-one"}, "grant_type": {"refresh_token"}, "refresh_token": {first.Refresh}, "resource": {s.Resource}})
	next := parseTokens(t, w)
	if next.Refresh == first.Refresh || next.Access == first.Access {
		t.Fatal("tokens not rotated")
	}
	requireGrant(t, a, first.Access, 401)
	requireGrant(t, a, next.Access, 200)
	requireGrant(t, a, second.Access, 200)
	w = formRequest(a, "revoke", url.Values{"client_id": {"agent-one"}, "token": {next.Refresh}, "token_type_hint": {"refresh_token"}})
	if w.Code != 200 {
		t.Fatalf("revocation status %d", w.Code)
	}
	requireGrant(t, a, next.Access, 401)
	requireGrant(t, a, second.Access, 200)
	if err = a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = Administer(t.Context(), s, "recover", nil); err != nil {
		t.Fatal(err)
	}
	a, err = Open(t.Context(), s, key)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	requireGrant(t, a, second.Access, 401)
	fresh := issue(t, a, "agent-one")
	requireGrant(t, a, fresh.Access, 200)
}
func TestRetiredRefreshAndUnavailableAuthority(t *testing.T) {
	s := testSettings(t)
	testClient(t, s, "agent")
	testClient(t, s, "other")
	a, err := Open(t.Context(), s, randomBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	first := issue(t, a, "agent")
	other := issue(t, a, "other")
	w := formRequest(a, "token", url.Values{"client_id": {"agent"}, "grant_type": {"refresh_token"}, "refresh_token": {first.Refresh}, "resource": {s.Resource}})
	next := parseTokens(t, w)
	requireGrant(t, a, next.Access, 200)
	// Normal stale credential rejection after renewal retires the grant family.
	w = formRequest(a, "token", url.Values{"client_id": {"agent"}, "grant_type": {"refresh_token"}, "refresh_token": {first.Refresh}, "resource": {s.Resource}})
	if w.Code == 200 {
		t.Fatal("retired refresh credential accepted")
	}
	requireGrant(t, a, next.Access, 401)
	requireGrant(t, a, other.Access, 200)
	if err = a.Close(); err != nil {
		t.Fatal(err)
	}
	requireGrant(t, a, other.Access, http.StatusServiceUnavailable)
}

func TestStoreExpiry(t *testing.T) {
	s := testSettings(t)
	testClient(t, s, "agent")
	a, err := Open(t.Context(), s, randomBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	issued := issue(t, a, "agent")
	// Advance only the stored expiry of this disposable access record.
	var sig string
	var raw []byte
	if err = a.store.db.QueryRowContext(t.Context(), "SELECT signature,data FROM oauth_sessions WHERE kind='access'").Scan(&sig, &raw); err != nil {
		t.Fatal(err)
	}
	r := oauth.Request{Session: &oauth.DefaultSession{}}
	if err = json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	r.GetSession().SetExpiresAt(oauth.AccessToken, time.Now().Add(-time.Second))
	raw, err = json.Marshal(&r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.store.db.ExecContext(t.Context(), "UPDATE oauth_sessions SET data=? WHERE kind='access' AND signature=?", raw, sig); err != nil {
		t.Fatal(err)
	}
	requireGrant(t, a, issued.Access, 401)
}

func TestBindingAndLocalAdministration(t *testing.T) {
	s := testSettings(t)
	other := s
	other.Subject = "other-owner"
	if _, err := Administer(t.Context(), s, "bootstrap", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := Administer(t.Context(), other, "bootstrap", nil); err == nil {
		t.Fatal("owner binding changed")
	}
	a, err := Open(t.Context(), s, randomBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if _, err = Administer(t.Context(), s, "recover", nil); err == nil {
		t.Fatal("administrator did not respect writer fence")
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", s.Issuer+MetadataPath, nil))
	if w.Code != http.StatusOK {
		t.Fatal(w.Code)
	}
	var meta oauth.OAuth2AuthorizationServerMetadata
	if err = json.Unmarshal(w.Body.Bytes(), &meta); err != nil {
		t.Fatal(err)
	}
	if meta.Issuer != s.Issuer || !slices.Equal(meta.CodeChallengeMethodsSupported, []string{"S256"}) || meta.RevocationEndpoint != s.Issuer+prefix+"revoke" || meta.RegistrationEndpoint != "" || meta.IntrospectionEndpoint != "" {
		t.Fatal("incorrect advertised profile")
	}
}

// Visual resources are static, same-origin and use the approved asset bytes.
func TestOwnerVisualResources(t *testing.T) {
	a := new(Authority)
	tests := []struct {
		path, media string
		body        []byte
	}{
		{"/oauth/owner.css", "text/css; charset=utf-8", ownerStyle},
		{"/oauth/record-room.webp", "image/webp", ownerRoom},
		{"/oauth/app.js", "application/javascript", ownerScript},
	}
	for _, tt := range tests {
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("GET", "https://owner.example.invalid"+tt.path, nil))
		if w.Code != 200 || w.Header().Get("Content-Type") != tt.media || !slices.Equal(w.Body.Bytes(), tt.body) {
			t.Fatalf("incorrect static resource response: %s", tt.path)
		}
		csp := w.Header().Get("Content-Security-Policy")
		for _, policy := range []string{"default-src 'none'", "script-src 'self'", "style-src 'self'", "img-src 'self'", "connect-src 'self'", "frame-ancestors 'none'", "base-uri 'none'"} {
			if !strings.Contains(csp, policy) {
				t.Fatalf("missing owner CSP policy %s", policy)
			}
		}
		if strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal("changed owner resource security policy")
		}
	}
	sum := sha256.Sum256(ownerRoom)
	if fmt.Sprintf("%x", sum) != "6d6ed890a451bfb229d0e846f40008cfab2c6ac7865dd521b95ba9006607f847" {
		t.Fatal("Record Room derivative differs from approved bytes")
	}
	if strings.Contains(string(ownerPage), `for="bootstrap"`) || strings.Contains(string(ownerPage), `type="password"`) {
		t.Fatal("owner enrollment renders an editable secret or label")
	}
	for _, markup := range []string{`href="/oauth/owner.css"`, `src="/oauth/record-room.webp"`, `src="/oauth/app.js"`, `action="/oauth/consent"`, `type="hidden" name="csrf"`, `<input id="bootstrap" type="hidden" hidden>`} {
		if !strings.Contains(string(ownerPage), markup) {
			t.Fatalf("missing local asset or consent form boundary: %s", markup)
		}
	}
}

func TestBrowserSessionDefensiveBoundsAndCSRF(t *testing.T) {
	s := testSettings(t)
	if _, err := Administer(t.Context(), s, "bootstrap", nil); err != nil {
		t.Fatal(err)
	}
	a, err := Open(t.Context(), s, randomBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	// Seed one verified owner session and two unverified rows, then verify
	// trimBrowserPool evicts only the oldest unverified row while preserving
	// verified sessions intact.
	now := time.Now().Unix()
	verifiedSecret := randomID()
	verifiedCSRF := randomID()
	verifiedRaw, _ := json.Marshal(&browserSession{
		CSRF:          verifiedCSRF,
		Verified:      "cred-keep",
		VerifiedUntil: now + 300,
	})
	if _, err = a.store.db.ExecContext(t.Context(), "INSERT INTO browser(id,expires,data,verified) VALUES (?,?,?,1)", digest(verifiedSecret), now+600, verifiedRaw); err != nil {
		t.Fatal(err)
	}
	pendingRaw, _ := json.Marshal(&browserSession{CSRF: randomID()})
	if _, err = a.store.db.ExecContext(t.Context(), "INSERT INTO browser(id,expires,data,verified) VALUES ('oldest',?,?,0),('newer',?,?,0)", now+100, pendingRaw, now+200, pendingRaw); err != nil {
		t.Fatal(err)
	}
	if err = a.trimBrowserPool(t.Context(), 0, 2, ""); err != nil {
		t.Fatal(err)
	}
	var keptVerified, keptOldest, keptNewer int
	_ = a.store.db.QueryRowContext(t.Context(), "SELECT count(*) FROM browser WHERE id=?", digest(verifiedSecret)).Scan(&keptVerified)
	_ = a.store.db.QueryRowContext(t.Context(), "SELECT count(*) FROM browser WHERE id='oldest'").Scan(&keptOldest)
	_ = a.store.db.QueryRowContext(t.Context(), "SELECT count(*) FROM browser WHERE id='newer'").Scan(&keptNewer)
	if keptVerified != 1 || keptOldest != 0 || keptNewer != 1 {
		t.Fatalf("unexpected pool trim state: verified=%d oldest=%d newer=%d", keptVerified, keptOldest, keptNewer)
	}

	// Register two synthetic passkey rows so retirement checks target existence.
	if _, err = a.store.db.ExecContext(t.Context(), "INSERT INTO credentials VALUES ('cred-keep','{}'),('cred-other','{}')"); err != nil {
		t.Fatal(err)
	}
	postOwner := func(path string, form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, s.Issuer+prefix+path, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", s.Issuer)
		r.AddCookie(&http.Cookie{Name: browserCookie, Value: verifiedSecret})
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w
	}

	// Missing CSRF on retire and logout must be refused.
	if w := postOwner("retire", url.Values{"kind": {"passkey"}, "id": {"cred-other"}}); w.Code != http.StatusForbidden {
		t.Fatalf("retire without csrf: got %d, want 403", w.Code)
	}
	if w := postOwner("logout", url.Values{}); w.Code != http.StatusForbidden {
		t.Fatalf("logout without csrf: got %d, want 403", w.Code)
	}

	// Retiring a nonexistent passkey must return 404 without clearing sessions or auditing.
	if w := postOwner("retire", url.Values{"kind": {"passkey"}, "id": {"cred-missing"}, "csrf": {verifiedCSRF}}); w.Code != http.StatusNotFound {
		t.Fatalf("retire missing passkey: got %d, want 404", w.Code)
	}
	var stillThere, retiredAudit int
	_ = a.store.db.QueryRowContext(t.Context(), "SELECT count(*) FROM browser WHERE id=?", digest(verifiedSecret)).Scan(&stillThere)
	_ = a.store.db.QueryRowContext(t.Context(), "SELECT count(*) FROM audit WHERE event='passkey-retired'").Scan(&retiredAudit)
	if stillThere != 1 || retiredAudit != 0 {
		t.Fatalf("missing passkey mutated state: session=%d audit=%d", stillThere, retiredAudit)
	}

	// Valid CSRF logout clears only the verified session.
	if w := postOwner("logout", url.Values{"csrf": {verifiedCSRF}}); w.Code != http.StatusOK {
		t.Fatalf("logout with csrf: got %d, want 200", w.Code)
	}
}
