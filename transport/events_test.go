package transport

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEventSubscriptionStopsOnGrantExpiry(t *testing.T) {
	p := OwnerPolicy{Mode: "local-bearer", Subject: "synthetic-owner", Resource: "https://unit.example/cypher"}
	token := "synthetic-event-token"
	sum := sha256.Sum256([]byte(token))
	grant, _ := json.Marshal(map[string]any{
		"resource": p.Resource, "subject": p.Subject, "sha256": hex.EncodeToString(sum[:]),
		"expires_at": time.Now().Add(time.Hour).Unix(), "scopes": []string{eventScope},
	})
	g, err := NewGateway(p, grant, filepath.Join(t.TempDir(), "backend.sock"))
	if err != nil {
		t.Fatal(err)
	}
	reads := 0
	g.AttachNativeBook(func(ctx context.Context, route string, body, leaf []byte) (int, []byte) {
		if route != "owner/events" || len(leaf) != 0 {
			t.Fatalf("wrong event dispatch: %s", route)
		}
		reads++
		if reads == 1 {
			return 200, []byte(`{"items":[],"cursor":"","has_more":false}`)
		}
		return 200, []byte(`{"items":[{"cursor":"0123456789abcdef0123456789abcdef","type":"connection.accepted"}],"has_more":false}`)
	})
	changes := make(chan struct{})
	g.AttachNativeEvents(func() <-chan struct{} { return changes })
	request := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", p.Resource+"/v1/owner/events", nil)
		req.TLS = &tls.ConnectionState{Version: tls.VersionTLS13}
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		g.ServeHTTP(w, req)
		return w
	}
	// A valid grant opens an idle subscription, then expires before the next
	// page. An event becoming available after expiry must not be delivered.
	g.owner.local.ExpiresAt = time.Now().Add(eventHeartbeat).Unix()
	w := request()
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), ": connected") || strings.Contains(w.Body.String(), "connection.accepted") || reads < 2 {
		t.Fatalf("expired subscription exposed event or did not open: status=%d body=%q reads=%d", w.Code, w.Body.String(), reads)
	}
	w = request()
	if w.Code != http.StatusUnauthorized || reads != 2 {
		t.Fatalf("expired owner grant reached event store: status=%d reads=%d", w.Code, reads)
	}
}
