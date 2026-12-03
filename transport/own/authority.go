package own

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	oauth "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/compose"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

const prefix = "/oauth/"
const MetadataPath = "/.well-known/oauth-authorization-server"

// Settings binds this authority to one installation. The operator explicitly
// chooses the existing owner's subject; passkeys and grants cannot change it.
type Settings struct {
	Issuer, Resource, Subject, Database string
	Scopes                              []string
}

func (s Settings) Validate() error {
	if !filepath.IsAbs(s.Database) || filepath.Base(s.Database) != DBName {
		return errors.New("absolute owner-auth.sqlite path required")
	}
	issuer, err := url.Parse(s.Issuer)
	if err != nil || issuer.Scheme != "https" || issuer.Hostname() == "" || issuer.User != nil || issuer.Path != "" || issuer.RawQuery != "" || issuer.ForceQuery || issuer.Fragment != "" || issuer.Opaque != "" {
		return errors.New("embedded issuer must be the canonical HTTPS origin")
	}
	resource, err := url.Parse(s.Resource)
	if err != nil || resource.Scheme != "https" || resource.Host != issuer.Host || resource.User != nil || resource.RawQuery != "" || resource.ForceQuery || resource.Fragment != "" || resource.EscapedPath() != resource.Path || resource.Opaque != "" || resource.Path == "/oauth" || strings.HasPrefix(resource.Path, prefix) || resource.Path == MetadataPath || strings.HasPrefix(resource.Path, MetadataPath+"/") {
		return errors.New("embedded resource must share the issuer origin and not overlap auth routes")
	}
	if s.Subject == "" || len(s.Subject) > 256 || len(s.Scopes) == 0 {
		return errors.New("owner subject and scopes required")
	}
	return nil
}
func (s Settings) binding() string {
	data, _ := json.Marshal([]string{s.Issuer, s.Resource, s.Subject})
	return string(data)
}

type Authority struct {
	settings Settings
	store    *store
	provider oauth.Provider
	wa       *webauthn.WebAuthn
	// One private writer; serialize auth operations including the provider's
	// validation-to-transaction gap. Peer requests never acquire this mutex.
	mu       sync.Mutex
	metadata []byte
}

func Open(ctx context.Context, s Settings, key []byte) (a *Authority, err error) {
	if err = s.Validate(); err != nil {
		return nil, err
	}
	if len(key) < 32 {
		return nil, errors.New("embedded OAuth key must have at least 32 bytes")
	}
	st, err := openStore(ctx, s.Database, s.binding(), false)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			st.close()
		}
	}()
	u, _ := url.Parse(s.Issuer)
	wa, err := webauthn.New(&webauthn.Config{
		RPID: u.Hostname(), RPDisplayName: "Cypher owner", RPOrigins: []string{s.Issuer},
		AuthenticatorSelection: protocol.AuthenticatorSelection{ResidentKey: protocol.ResidentKeyRequirementRequired, UserVerification: protocol.VerificationRequired},
		Timeouts:               webauthn.TimeoutsConfig{Login: webauthn.TimeoutConfig{Enforce: true, Timeout: 2 * time.Minute}, Registration: webauthn.TimeoutConfig{Enforce: true, Timeout: 2 * time.Minute}},
	})
	if err != nil {
		return nil, err
	}
	config := &oauth.Config{
		Issuer: s.Issuer, GlobalSecret: slices.Clone(key),
		AccessTokenLifespan: 10 * time.Minute, AuthorizeCodeLifespan: time.Minute,
		RefreshTokenLifespan: 7 * 24 * time.Hour, RefreshTokenMaximumLifespan: 30 * 24 * time.Hour,
		ScopeStrategy:   oauth.ExactScopeStrategy,
		EndpointURLs:    oauth.EndpointURLs{Authorization: s.Issuer + prefix + "authorize", Token: s.Issuer + prefix + "token", Revocation: s.Issuer + prefix + "revoke"},
		ScopesSupported: s.Scopes, ProtectedResources: []string{s.Resource},
		TokenEndpointAuthMethods: []string{"none"}, RevocationEndpointAuthMethods: []string{"none"},
		// All explicitly consented agent grants may renew; the UI discloses this.
		RefreshTokenScopes: []string{},
	}
	compose.ApplyOAuth21Profile(config)
	p := compose.Compose(config, st, compose.NewOAuth2HMACStrategy(config), compose.OAuth2AuthorizeExplicitFactory, compose.OAuth2RefreshTokenGrantFactory, compose.OAuth2TokenIntrospectionFactory, compose.OAuth2TokenRevocationFactory, compose.OAuth2PKCEFactory)
	if err = compose.ValidateOAuth21Profile(ctx, config); err != nil {
		return nil, err
	}
	meta, err := p.NewOAuth2AuthorizationServerMetadata(ctx)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	return &Authority{settings: s, store: st, provider: p, wa: wa, metadata: raw}, nil
}
func (a *Authority) Close() error { return a.store.close() }
func Handles(path string) bool {
	return path == MetadataPath || strings.HasPrefix(path, prefix)
}

// Grant uses the provider's stateful introspection in-process. No network
// introspection endpoint, token forwarding, or acceptance of refresh tokens.
func (a *Authority) Grant(ctx context.Context, token string) ([]string, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	use, r, err := a.provider.IntrospectToken(ctx, token, oauth.AccessToken, &oauth.DefaultSession{})
	if err != nil {
		if _, server := oauth.IntrospectionServerFailure(err); server {
			return nil, http.StatusServiceUnavailable
		}
		return nil, http.StatusUnauthorized
	}
	if use != oauth.AccessToken || r == nil {
		return nil, http.StatusUnauthorized
	}
	session, ok := r.GetSession().(*oauth.DefaultSession)
	if !ok || session.GetSubject() != a.settings.Subject || !time.Now().Before(session.GetExpiresAt(oauth.AccessToken)) ||
		!slices.Equal(r.GetGrantedResource(), []string{a.settings.Resource}) ||
		session.GetDPoPJWKThumbprint() != "" || session.GetClientCertificateSHA256Thumbprint() != "" {
		return nil, http.StatusUnauthorized
	}
	scopes := r.GetGrantedScopes()
	if len(scopes) == 0 {
		return nil, http.StatusUnauthorized
	}
	for _, scope := range scopes {
		if !slices.Contains(a.settings.Scopes, scope) {
			return nil, http.StatusUnauthorized
		}
	}
	return scopes, http.StatusOK
}
func (a *Authority) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Omit the referrer on cross-origin authorization redirects, but permit
	// normal same-origin form navigation (which carries the Origin header).
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self'; img-src 'self'; form-action 'self' https: http:; frame-ancestors 'none'; base-uri 'none'")
	w.Header().Set("X-Frame-Options", "DENY")
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if r.URL.Path != prefix+"authorize" && (r.URL.RawQuery != "" || r.URL.ForceQuery) {
		http.Error(w, "invalid endpoint", 400)
		return
	}
	if r.Method == http.MethodGet {
		switch r.URL.Path {
		case MetadataPath:
			w.Header().Set("Content-Type", "application/json")
			w.Write(a.metadata)
			return
		case prefix + "app.js":
			serveScript(w)
			return
		case prefix + "owner.css":
			serveStyle(w)
			return
		case prefix + "record-room.webp":
			serveRoom(w)
			return
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	ctx := r.Context()
	if err := a.store.prune(ctx); err != nil {
		unavailable(w)
		return
	}
	switch r.URL.Path {
	case prefix + "token":
		if !formPost(w, r) {
			return
		}
		// MCP requires the canonical RFC 8707 resource in token requests.
		if !slices.Equal(r.PostForm["resource"], []string{a.settings.Resource}) {
			a.provider.WriteAccessError(ctx, w, nil, oauth.ErrInvalidTarget)
			return
		}
		request, err := a.provider.NewAccessRequest(ctx, r, &oauth.DefaultSession{})
		if err != nil {
			a.provider.WriteAccessError(ctx, w, request, err)
			return
		}
		response, err := a.provider.NewAccessResponse(ctx, request)
		if err != nil {
			a.provider.WriteAccessError(ctx, w, request, err)
			return
		}
		a.provider.WriteAccessResponse(ctx, w, request, response)
	case prefix + "revoke":
		if !formPost(w, r) {
			return
		}
		a.provider.WriteRevocationResponse(ctx, w, a.provider.NewRevocationRequest(ctx, r))
	case prefix + "authorize":
		if r.Method != http.MethodGet || len(r.URL.RawQuery) > 8192 {
			http.Error(w, "invalid authorization request", 400)
			return
		}
		request, err := a.authorization(r)
		if err != nil {
			a.provider.WriteAuthorizeError(ctx, w, request, err)
			return
		}
		a.startBrowser(w, r, r.URL.RawQuery)
	case prefix + "owner":
		if r.Method != http.MethodGet {
			http.Error(w, "method", 405)
			return
		}
		a.startBrowser(w, r, "")
	case prefix + "status":
		if r.Method != http.MethodGet {
			http.Error(w, "method", 405)
			return
		}
		a.browserStatus(w, r)
	case prefix + "begin", prefix + "finish", prefix + "consent", prefix + "retire", prefix + "logout":
		if r.Method != http.MethodPost || r.Header.Get("Origin") != a.settings.Issuer {
			http.Error(w, "same-origin owner POST required", 403)
			return
		}
		a.browserPost(w, r)
	default:
		http.NotFound(w, r)
	}
}
func (a *Authority) authorization(r *http.Request) (oauth.AuthorizeRequester, error) {
	request, err := a.provider.NewAuthorizeRequest(r.Context(), r)
	if err != nil {
		return request, err
	}
	f := request.GetRequestForm()
	if !slices.Equal(f["resource"], []string{a.settings.Resource}) ||
		!slices.Contains(request.GetClient().GetRedirectURIs(), f.Get("redirect_uri")) ||
		len(request.GetRequestedScopes()) == 0 || len(request.GetRequestedAudience()) != 0 {
		return request, oauth.ErrInvalidRequest
	}
	for _, scope := range request.GetRequestedScopes() {
		if !slices.Contains(a.settings.Scopes, scope) {
			return request, oauth.ErrInvalidScope
		}
	}
	return request, nil
}
func formPost(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") || r.ParseForm() != nil {
		http.Error(w, "form POST required", 400)
		return false
	}
	for _, v := range r.PostForm {
		if len(v) != 1 {
			http.Error(w, "duplicate form parameter", 400)
			return false
		}
	}
	return true
}
func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
func unavailable(w http.ResponseWriter) { http.Error(w, "owner authority unavailable", 503) }
func jsonReply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
