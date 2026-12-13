package transport

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"cypher.contact/transport/internal/peerwire"
	"cypher.contact/transport/own"
	"cypher.contact/transport/presentation"
)

//go:embed install-v1.json
var installContract []byte

var peerRoutes = map[string]bool{"invite": false, "claims": false, "rotations": false, "endpoint-migrations": true, "registrations": true, "messages": true, "profiles": true, "reference-messages": true, "reference-capability": true, "reference-content": true}

type Gateway struct {
	owner                *verifier
	host, base, metadata string
	backend              *http.Client
	localDispatch        func(context.Context, string, []byte, []byte) (int, []byte)
	style                *presentation.Style
	mcpHandler           http.Handler
	eventChanges         func() <-chan struct{}
	eventSlots           chan struct{}
}

func NewGateway(policy OwnerPolicy, secret []byte, socket string) (*Gateway, error) {
	owner, err := newVerifier(policy, secret)
	if err != nil {
		return nil, err
	}
	return newGateway(owner, socket)
}

// NewEmbeddedGateway preserves the resource and peer gateway, replacing only
// owner-token verification with the local issuer.
func NewEmbeddedGateway(ctx context.Context, policy OwnerPolicy, key []byte, socket, database string) (*Gateway, error) {
	if policy.Mode != "embedded-oauth" || policy.ClientID != "" || policy.Introspection != "" || policy.ReaderID != "" || policy.RedirectURI != "" || len(policy.Scopes) != 0 {
		return nil, errors.New("embedded OAuth requires only issuer, subject and resource")
	}
	settings := EmbeddedSettings(policy, database)
	if err := settings.Validate(); err != nil {
		return nil, err
	}
	owner := &verifier{policy: policy}
	gateway, err := newGateway(owner, socket)
	if err != nil {
		return nil, err
	}
	owner.embedded, err = own.Open(ctx, settings, key)
	if err != nil {
		// Access fails closed even at startup, but enrolled peers are independent
		// of the owner authority. Repair the private auth state and restart.
		slog.Error("embedded owner authority unavailable; peer routes remain available", "error", err)
	}
	return gateway, nil
}

func EmbeddedSettings(policy OwnerPolicy, database string) own.Settings {
	return own.Settings{Issuer: policy.Issuer, Resource: policy.Resource, Subject: policy.Subject, Database: database, Scopes: supportedScopes()}
}

func (g *Gateway) Close() error {
	if g.owner.embedded != nil {
		return g.owner.embedded.Close()
	}
	return nil
}

func newGateway(owner *verifier, socket string) (*Gateway, error) {
	u, _ := httpsAddress(owner.policy.Resource)
	base := strings.TrimSuffix(u.Path, "/")
	if !filepath.IsAbs(socket) || u.EscapedPath() != u.Path || (base != "" && path.Clean(base) != base) || strings.HasSuffix(base, "/") {
		return nil, errors.New("expected an absolute private socket and canonical installation base path")
	}
	d := net.Dialer{Timeout: 2 * time.Second}
	client := &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		dir, err := os.Lstat(filepath.Dir(socket))
		if err != nil || !dir.IsDir() || dir.Mode().Perm()&0077 != 0 || dir.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
			return nil, errors.New("private runtime directory required")
		}
		info, err := os.Lstat(socket)
		if err != nil || info.Mode()&os.ModeSocket == 0 || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
			return nil, errors.New("private backend socket required")
		}
		return d.DialContext(ctx, "unix", socket)
	}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	gateway := &Gateway{owner: owner, host: u.Host, base: base, metadata: "/.well-known/oauth-protected-resource" + base, backend: client, style: presentation.Default(), eventSlots: make(chan struct{}, 8)}
	gateway.mcpHandler = gateway.newMCPHandler()
	return gateway, nil
}

func TLSConfig(cert tls.Certificate) *tls.Config {
	ordinary := &tls.Config{MinVersion: tls.VersionTLS13, MaxVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert},
		SessionTicketsDisabled: true, NextProtos: []string{"http/1.1"}}
	peer := ordinary.Clone()
	peer.ClientAuth = tls.RequestClientCert
	ordinary.GetConfigForClient = func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		if slices.Contains(hello.SupportedProtos, peerwire.ClientCertALPN) {
			return peer, nil
		}
		return nil, nil
	}
	return ordinary
}

func currentPeer(state *tls.ConnectionState) ([]byte, bool) {
	if len(state.PeerCertificates) != 1 {
		return nil, false
	}
	leaf := state.PeerCertificates[0]
	_, isEd := leaf.PublicKey.(ed25519.PublicKey)
	now := time.Now()
	valid := isEd && leaf.BasicConstraintsValid && !leaf.IsCA && len(leaf.UnhandledCriticalExtensions) == 0 &&
		slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageClientAuth) &&
		!now.Before(leaf.NotBefore) && now.Before(leaf.NotAfter) &&
		bytes.Equal(leaf.RawIssuer, leaf.RawSubject) && leaf.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature) == nil
	return leaf.Raw, valid
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.TLS == nil || r.TLS.Version != tls.VersionTLS13 || r.TLS.DidResume || !strings.EqualFold(r.Host, g.host) ||
		r.URL.EscapedPath() != r.URL.Path {
		http.Error(w, "invalid endpoint", 400)
		return
	}
	// Only the explicit issuer namespace admits OAuth query parameters.
	// The original strict query rule still applies to MCP and every peer route.
	if g.owner.policy.Mode == "embedded-oauth" && own.Handles(r.URL.Path) {
		if g.owner.embedded == nil {
			http.Error(w, "owner authority unavailable", 503)
			return
		}
		g.owner.embedded.ServeHTTP(w, r)
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		http.Error(w, "invalid endpoint", 400)
		return
	}
	w.Header().Set("Link", "<"+g.base+"/install/v1>; rel=\"service-desc\"; type=\"application/json\"")
	if r.URL.Path == g.base+"/install/v1" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method", 405)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method == http.MethodGet {
			w.Write(installContract)
		}
		return
	}
	if r.URL.Path == g.metadata && r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		metadata := map[string]any{"resource": g.owner.policy.Resource, "bearer_methods_supported": []string{"header"}, "scopes_supported": supportedScopes()}
		if g.owner.brick != nil {
			metadata["scopes_supported"] = g.owner.policy.Scopes
		}
		if g.owner.local == nil {
			metadata["authorization_servers"] = []string{g.owner.policy.Issuer}
		}
		json.NewEncoder(w).Encode(metadata)
		return
	}
	if r.URL.Path == g.base || r.URL.Path == g.base+"/" {
		g.serveMCP(w, r)
		return
	}
	route, ok := strings.CutPrefix(r.URL.Path, g.base+"/v1/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if route == "owner/events" {
		origin := r.Header.Values("Origin")
		if len(origin) > 0 && (len(origin) != 1 || origin[0] != "https://"+g.host) {
			http.Error(w, "origin denied", http.StatusForbidden)
			return
		}
		switch r.Method {
		case http.MethodGet:
			g.serveEvents(w, r)
			return
		case http.MethodPost:
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
	}
	ownerOp, owner := strings.CutPrefix(route, "owner/")
	tool, knownOwner := ownerTools[ownerOp]
	requiresLeaf, knownPeer := peerRoutes[route]
	if !(owner && knownOwner || knownPeer) {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method", 405)
		return
	}
	var leaf []byte
	if owner {
		if _, ok := g.authorize(w, r, tool.scope); !ok {
			return
		}
	} else {
		if len(r.Header.Values("Authorization")) != 0 {
			http.Error(w, "peer route", 403)
			return
		}
		if requiresLeaf {
			var valid bool
			leaf, valid = currentPeer(r.TLS)
			if !valid {
				http.Error(w, "peer credential required", 403)
				return
			}
		}
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		http.Error(w, "JSON required", 415)
		return
	}
	limit := int64(1 << 20)
	if route == "invite" {
		limit = 256
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		http.Error(w, "invalid request size", 413)
		return
	}
	status, reply := g.dispatch(r.Context(), route, body, leaf)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(reply)
}

func (g *Gateway) authorize(w http.ResponseWriter, r *http.Request, scope string) ([]string, bool) {
	scopes, code := g.owner.grant(r.Context(), r.Header.Values("Authorization"))
	if code == 200 && scope != "" && !slices.Contains(scopes, scope) {
		code = 403
	}
	if code == 200 {
		return scopes, true
	}
	if code == 401 || code == 403 {
		challenge := fmt.Sprintf(`Bearer resource_metadata="%s"`, "https://"+g.host+g.metadata)
		if scope != "" {
			challenge += fmt.Sprintf(`, scope="%s"`, scope)
		}
		if code == 403 {
			challenge += `, error="insufficient_scope"`
		}
		w.Header().Set("WWW-Authenticate", challenge)
	}
	http.Error(w, http.StatusText(code), code)
	return nil, false
}

// AttachNativeBook connects the in-process correspondence core before starting
// the listener. Owner authorization and TLS pinning stay at the gateway boundary.
func (g *Gateway) UsePresentation(style *presentation.Style) {
	if style != nil {
		g.style = style
	}
}

func (g *Gateway) AttachNativeBook(dispatch func(context.Context, string, []byte, []byte) (int, []byte)) {
	g.localDispatch = dispatch
}

// AttachNativeEvents connects the native book commit wakeup before serving.
func (g *Gateway) AttachNativeEvents(changes func() <-chan struct{}) {
	g.eventChanges = changes
}

func (g *Gateway) dispatch(ctx context.Context, route string, body, leaf []byte) (int, []byte) {
	if g.localDispatch != nil {
		return g.localDispatch(ctx, route, body, leaf)
	}
	if route == "owner/events" {
		return 503, []byte(`{"error":"native event stream unavailable"}`)
	}
	upstream, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://local/v1/"+route, bytes.NewReader(body))
	if err != nil {
		return 503, []byte(`{"error":"backend unavailable"}`)
	}
	upstream.Header.Set("Content-Type", "application/json")
	upstream.Header.Set("Cypher-Resource", g.owner.policy.Resource)
	if len(leaf) > 0 {
		upstream.Header.Set("Cypher-Peer-DER", base64.RawURLEncoding.EncodeToString(leaf))
	}
	res, err := g.backend.Do(upstream)
	if err != nil {
		return 503, []byte(`{"error":"backend unavailable"}`)
	}
	defer res.Body.Close()
	reply, err := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if err != nil || len(reply) > 1<<20 || res.StatusCode < 200 || res.StatusCode >= 500 ||
		(res.StatusCode >= 300 && res.StatusCode < 400) {
		return 503, []byte(`{"error":"backend unavailable"}`)
	}
	return res.StatusCode, reply
}
