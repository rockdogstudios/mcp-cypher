package transport

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBrickHouseOwnerLifecycle(t *testing.T) {
	p := OwnerPolicy{Mode: BrickHouseMode, Issuer: BrickHouseIssuer, Introspection: BrickHouseIntrospection,
		Subject: "synthetic-pairwise-owner", Resource: "https://cypher.example.invalid/mcp", ClientID: "cypher-fixture",
		ReaderID: "cypher-inspector-fixture", RedirectURI: "https://cypher.example.invalid/callback", Scopes: []string{"events.read"}}
	secret := strings.Repeat("synthetic+reader/", 3)
	g, err := NewGateway(p, []byte(secret), filepath.Join(t.TempDir(), "socket"))
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	active := true
	scope := "openid events.read"
	available := true
	reads := 0
	g.owner.brick.client.Transport = localPeerBackend(func(r *http.Request) (*http.Response, error) {
		reads++
		id, key, ok := r.BasicAuth()
		if !ok || id != p.ReaderID || key != secret || r.URL.String() != BrickHouseIntrospection || r.Method != "POST" || r.ParseForm() != nil || r.PostForm.Get("token") != "synthetic-access-token" {
			t.Fatal("unexpected reader request")
		}
		if !available {
			return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		now := time.Now().Unix()
		raw, _ := json.Marshal(map[string]any{"active": active, "token_type": "at+jwt", "iss": p.Issuer, "sub": p.Subject, "aud": p.Resource, "client_id": p.ClientID, "jti": "synthetic-id", "iat": now, "exp": now + 300, "scope": scope})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	})
	g.AttachNativeBook(func(_ context.Context, route string, _, _ []byte) (int, []byte) { return 200, []byte(`{"items":[]}`) })
	request := func(method, path, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://cypher.example.invalid"+path, strings.NewReader(`{}`))
		r.TLS = &tls.ConnectionState{Version: tls.VersionTLS13}
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		return w
	}
	w := request("GET", "/.well-known/oauth-protected-resource/mcp", "")
	var metadata struct {
		AuthorizationServers []string `json:"authorization_servers"`
		Scopes               []string `json:"scopes_supported"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &metadata) != nil || len(metadata.AuthorizationServers) != 1 || metadata.AuthorizationServers[0] != p.Issuer || len(metadata.Scopes) != 1 || metadata.Scopes[0] != "events.read" {
		t.Fatal("incorrect protected resource metadata")
	}
	if w := request("POST", "/mcp/v1/owner/events", "synthetic-access-token"); w.Code != 200 {
		t.Fatalf("events returned %d", w.Code)
	}
	if w := request("POST", "/mcp/v1/owner/identity", "synthetic-access-token"); w.Code != 403 {
		t.Fatalf("ungranted identity returned %d", w.Code)
	}
	// Discover tools through the real stateless MCP handler using an approved grant.
	mcpRequest := httptest.NewRequest(http.MethodPost, p.Resource, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
	mcpRequest.TLS = &tls.ConnectionState{Version: tls.VersionTLS13}
	mcpRequest.Header.Set("Authorization", "Bearer synthetic-access-token")
	mcpRequest.Header.Set("Content-Type", "application/json")
	mcpRequest.Header.Set("Accept", "application/json, text/event-stream")
	mcpRequest.Header.Set("MCP-Protocol-Version", "2025-11-25")
	mcpResponse := httptest.NewRecorder()
	g.ServeHTTP(mcpResponse, mcpRequest)
	if mcpResponse.Code != 200 || !strings.Contains(mcpResponse.Body.String(), `"cypher_events"`) || strings.Contains(mcpResponse.Body.String(), `"cypher_identity"`) {
		t.Fatalf("unexpected scoped MCP discovery: %d", mcpResponse.Code)
	}
	scope = "openid"
	if w := request("POST", "/mcp/v1/owner/events", "synthetic-access-token"); w.Code != 401 {
		t.Fatalf("identity-only grant returned %d", w.Code)
	}
	scope = "openid events.read"
	active = false
	if w := request("POST", "/mcp/v1/owner/events", "synthetic-access-token"); w.Code != 401 {
		t.Fatalf("revoked event grant returned %d", w.Code)
	}
	available = false
	if w := request("POST", "/mcp/v1/owner/events", "synthetic-access-token"); w.Code != 503 {
		t.Fatalf("unavailable issuer returned %d", w.Code)
	}
	if reads != 6 {
		t.Fatalf("expected fresh reads, got %d", reads)
	}
	if w := request("POST", "/mcp/v1/owner/events", ""); w.Code != 401 {
		t.Fatalf("missing grant returned %d", w.Code)
	}
	if w := request("GET", "/oauth/owner", ""); w.Code != 404 {
		t.Fatalf("embedded owner route returned %d", w.Code)
	}
	// Public invitation lookup stays independent of the issuer.
	if w := request("POST", "/mcp/v1/invite", ""); w.Code != 200 {
		t.Fatalf("peer route returned %d", w.Code)
	}
}
