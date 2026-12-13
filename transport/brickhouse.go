package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// BrickHouse V1 is a resource-server integration, not an OAuth proxy. The
// operator registers the client and reader at the issuer; Cypher binds the
// pairwise subject to its own independent correspondence installation.
const BrickHouseMode = "brick-house-oauth"
const BrickHouseIssuer = "https://auth.brickhouse.network"
const BrickHouseIntrospection = BrickHouseIssuer + "/introspect"
const BrickHouseCredential = "brick-house-reader-secret"

type brickHouseVerifier struct {
	policy OwnerPolicy
	secret string
	client *http.Client
}

func newBrickHouseVerifier(p OwnerPolicy, secret []byte) (*brickHouseVerifier, error) {
	if p.Mode != BrickHouseMode || p.Issuer != BrickHouseIssuer || p.Introspection != BrickHouseIntrospection ||
		p.Subject == "" || len(p.Subject) > 256 || p.ClientID == "" || len(p.ClientID) > 128 ||
		p.ReaderID == "" || len(p.ReaderID) > 128 || p.ReaderID == p.ClientID || len(secret) < 32 || len(secret) > 4096 ||
		len(p.Scopes) == 0 || strings.ContainsAny(string(secret), "\r\n") || strings.ContainsAny(p.ReaderID, ":\r\n") {
		return nil, errors.New("complete approved Brick House owner, client and reader binding required")
	}
	for _, raw := range []string{p.Resource, p.RedirectURI} {
		if _, err := httpsAddress(raw); err != nil {
			return nil, err
		}
	}
	for i, scope := range p.Scopes {
		if !slices.Contains(supportedScopes(), scope) || slices.Contains(p.Scopes[:i], scope) {
			return nil, errors.New("invalid registered Cypher scope ceiling")
		}
	}
	p.Scopes = slices.Clone(p.Scopes)
	return &brickHouseVerifier{policy: p, secret: string(secret), client: &http.Client{
		Timeout: 4 * time.Second,
		// Reader credentials must never follow a redirect or use an environment proxy.
		Transport:     &http.Transport{DisableCompression: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (b *brickHouseVerifier) grant(ctx context.Context, token string) ([]string, int) {
	form := url.Values{"token": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, BrickHouseIntrospection, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, http.StatusServiceUnavailable
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.SetBasicAuth(b.policy.ReaderID, b.secret)
	res, err := b.client.Do(req)
	if err != nil {
		return nil, http.StatusServiceUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, http.StatusServiceUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16385))
	if err != nil || len(raw) > 16384 || !unambiguousClaims(raw) {
		return nil, http.StatusServiceUnavailable
	}
	var claims struct {
		Active    bool   `json:"active"`
		TokenType string `json:"token_type"`
		Issuer    string `json:"iss"`
		Subject   string `json:"sub"`
		Audience  string `json:"aud"`
		ClientID  string `json:"client_id"`
		JTI       string `json:"jti"`
		IAT       int64  `json:"iat"`
		Exp       int64  `json:"exp"`
		Scope     string `json:"scope"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if dec.Decode(&claims) != nil || dec.Decode(new(any)) != io.EOF {
		return nil, http.StatusServiceUnavailable
	}
	now := time.Now().Unix()
	// The authenticated issuer read validates RS256/at+jwt and current grant
	// state. No cache and no local authorization fallback, including for SSE.
	if !claims.Active || claims.TokenType != "at+jwt" || claims.Issuer != b.policy.Issuer || claims.Subject != b.policy.Subject ||
		claims.Audience != b.policy.Resource || claims.ClientID != b.policy.ClientID || claims.JTI == "" ||
		claims.IAT <= 0 || claims.IAT > now || claims.Exp <= now || claims.Exp-claims.IAT > 300 {
		return nil, http.StatusUnauthorized
	}
	scopes := strings.Split(claims.Scope, " ")
	if !slices.Contains(scopes, "openid") {
		return nil, http.StatusUnauthorized
	}
	var granted []string
	for i, scope := range scopes {
		if slices.Contains(scopes[:i], scope) {
			return nil, http.StatusUnauthorized
		}
		if scope == "openid" {
			continue
		}
		if !slices.Contains(b.policy.Scopes, scope) {
			return nil, http.StatusUnauthorized
		}
		granted = append(granted, scope)
	}
	if len(granted) == 0 {
		return nil, http.StatusUnauthorized
	}
	return granted, http.StatusOK
}
