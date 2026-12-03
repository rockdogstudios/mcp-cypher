package transport

import (
	"crypto/sha256"
	"crypto/tls"
	"cypher.contact/transport/own"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRootAndNestedDiscovery(t *testing.T) {
	for _, suffix := range []string{"", "/", "/cypher", "/apps/cypher/"} {
		resource := "https://kit.example" + suffix
		p := OwnerPolicy{Mode: "local-bearer", Subject: "kit", Resource: resource}
		sum := sha256.Sum256([]byte("synthetic"))
		grant, _ := json.Marshal(map[string]any{"resource": resource, "subject": "kit", "sha256": hex.EncodeToString(sum[:]), "expires_at": time.Now().Add(time.Hour).Unix(), "scopes": []string{"identity.read"}})
		g, err := NewGateway(p, grant, filepath.Join(t.TempDir(), "socket"))
		if err != nil {
			t.Fatal(err)
		}
		path := "/.well-known/oauth-protected-resource" + strings.TrimSuffix(suffix, "/")
		req := httptest.NewRequest(http.MethodGet, "https://kit.example"+path, nil)
		req.TLS = &tls.ConnectionState{Version: tls.VersionTLS13}
		w := httptest.NewRecorder()
		g.ServeHTTP(w, req)
		if w.Code != 200 || !strings.Contains(w.Body.String(), resource) {
			t.Fatalf("metadata %s: %d", suffix, w.Code)
		}
		req.Host = "other.example"
		w = httptest.NewRecorder()
		g.ServeHTTP(w, req)
		if w.Code != 400 {
			t.Fatalf("unexpected host admitted on %s", suffix)
		}
	}
}

func TestSecretReaderRejectsAliasesAndBroadModes(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "secret")
	if err := os.WriteFile(target, []byte("synthetic"), 0400); err != nil {
		t.Fatal(err)
	}
	if _, err := Credential(dir, "secret"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	if _, err := Credential(dir, "alias"); err == nil {
		t.Fatal("symlink accepted")
	}
	if err := os.Link(target, filepath.Join(dir, "hard")); err != nil {
		t.Fatal(err)
	}
	if _, err := Credential(dir, "hard"); err == nil {
		t.Fatal("multiply linked credential accepted")
	}
	if err := os.Remove(filepath.Join(dir, "hard")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Credential(dir, "secret"); err == nil {
		t.Fatal("broad permissions accepted")
	}
	if _, err := Credential(dir, "../secret"); err == nil {
		t.Fatal("parent traversal accepted")
	}
}

func TestLocalGrantAndPublicInstallContract(t *testing.T) {
	const token = "synthetic-owner-token"
	policy := OwnerPolicy{Mode: "local-bearer", Subject: "owner", Resource: "https://unit.example/mcp"}
	sum := sha256.Sum256([]byte(token))
	grant := map[string]any{"resource": policy.Resource, "subject": policy.Subject, "sha256": hex.EncodeToString(sum[:]), "expires_at": time.Now().Add(time.Hour).Unix(), "scopes": []string{"identity.read"}}
	data, _ := json.Marshal(grant)
	gateway, err := NewGateway(policy, data, filepath.Join(t.TempDir(), "backend.sock"))
	if err != nil {
		t.Fatal(err)
	}
	check := func(value, scope string, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", policy.Resource, nil)
		r.Header.Set("Authorization", "Bearer "+value)
		w := httptest.NewRecorder()
		gateway.authorize(w, r, scope)
		if w.Code != want {
			t.Fatalf("scope %q: got %d, want %d", scope, w.Code, want)
		}
	}
	check(token, "identity.read", 200)
	check(token, "contacts.manage", 403)
	check("unknown", "identity.read", 401)
	gateway.owner.local.ExpiresAt = time.Now().Unix()
	check(token, "identity.read", 401)
	for _, entry := range []struct {
		path     string
		expected int
	}{{"/mcp/install/v1", 200}, {"/mcp/install/v2", 404}, {"/.well-known/oauth-protected-resource/mcp", 200}} {
		r := httptest.NewRequest("GET", "https://unit.example"+entry.path, nil)
		r.TLS = &tls.ConnectionState{Version: tls.VersionTLS13}
		w := httptest.NewRecorder()
		gateway.ServeHTTP(w, r)
		if w.Code != entry.expected {
			t.Fatal(w.Code, entry.path)
		}
		if entry.path == "/mcp/install/v1" {
			var doc struct {
				Version int
				Release string
			}
			if json.Unmarshal(w.Body.Bytes(), &doc) != nil || doc.Version != 1 || doc.Release != ReleaseVersion {
				t.Fatal("invalid install contract")
			}
		}
		if strings.Contains(w.Body.String(), "authorization_servers") || strings.Contains(w.Body.String(), hex.EncodeToString(sum[:])) {
			t.Fatal("unexpected metadata")
		}
	}
	for key, bad := range map[string]any{"resource": "https://other.example/mcp", "subject": "other", "sha256": "abc", "expires_at": 0, "scopes": []string{"admin"}} {
		var altered map[string]any
		json.Unmarshal(data, &altered)
		altered[key] = bad
		raw, _ := json.Marshal(altered)
		if _, err := NewGateway(policy, raw, "/private/socket"); err == nil {
			t.Fatalf("accepted invalid %s", key)
		}
	}
}

func TestExternalOrImplicitOwnerAuthorizationRefused(t *testing.T) {
	for _, mode := range []string{"", "oauth", "external-oauth"} {
		policy := OwnerPolicy{Mode: mode, Resource: "https://unit.example/mcp", Subject: "owner", Issuer: "https://auth.example", Introspection: "https://auth.example/token", ClientID: "test"}
		if _, err := NewGateway(policy, []byte("synthetic"), "/private/socket"); err == nil {
			t.Fatal("unsupported owner mode accepted")
		}
	}
}

type localPeerBackend func(*http.Request) (*http.Response, error)

func (f localPeerBackend) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestEmbeddedIssuerUnavailableDoesNotChangePeerRoutes(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	// The configured owner database has not been initialized. A valid format
	// of owner credentials can never grant access while the issuer is unavailable.
	p := OwnerPolicy{Mode: "embedded-oauth", Issuer: "https://unit.example", Subject: "owner", Resource: "https://unit.example/mcp"}
	g, err := NewEmbeddedGateway(t.Context(), p, make([]byte, 32), filepath.Join(dir, "backend.sock"), filepath.Join(dir, own.DBName))
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	g.backend.Transport = localPeerBackend(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/v1/claims" {
			t.Fatalf("unexpected backend route %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}")), Header: make(http.Header)}, nil
	})
	tests := []struct {
		method, path, auth string
		status             int
	}{
		{"GET", own.MetadataPath, "", 503},
		{"POST", "/mcp/v1/owner/identity", "Bearer synthetic", 503},
		{"POST", "/mcp/v1/claims", "", 200},
		{"POST", "/mcp/v1/claims?x=1", "", 400},
		{"POST", "/mcp/v1/claims", "Bearer synthetic", 403},
	}
	for _, test := range tests {
		req := httptest.NewRequest(test.method, "https://unit.example"+test.path, strings.NewReader("{}"))
		req.TLS = &tls.ConnectionState{Version: tls.VersionTLS13}
		req.Header.Set("Content-Type", "application/json")
		if test.auth != "" {
			req.Header.Set("Authorization", test.auth)
		}
		w := httptest.NewRecorder()
		g.ServeHTTP(w, req)
		if w.Code != test.status {
			t.Fatalf("%s: %d, expected %d", test.path, w.Code, test.status)
		}
	}
}
