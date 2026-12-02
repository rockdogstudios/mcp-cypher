package transport

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"cypher.contact/transport/own"
)

type OwnerPolicy struct {
	Mode, Issuer, Subject, Resource, Introspection, ClientID string
}

type localGrant struct {
	Resource  string
	Subject   string
	SHA256    string
	ExpiresAt int64 `json:"expires_at"`
	Scopes    []string
	digest    []byte
}

type verifier struct {
	local    *localGrant
	embedded *own.Authority
	policy   OwnerPolicy
	secret   string
	client   *http.Client
}

func httpsAddress(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return nil, errors.New("expected a fixed HTTPS address")
	}
	return u, nil
}

func newVerifier(policy OwnerPolicy, secret []byte, trust *tls.Config) (*verifier, error) {
	if policy.Mode == "local-bearer" {
		if _, err := httpsAddress(policy.Resource); err != nil {
			return nil, err
		}
		if policy.Subject == "" || policy.Issuer != "" || policy.ClientID != "" || policy.Introspection != "" {
			return nil, errors.New("local owner policy requires only subject and resource")
		}
		var grant localGrant
		dec := json.NewDecoder(bytes.NewReader(secret))
		dec.DisallowUnknownFields()
		if dec.Decode(&grant) != nil || dec.Decode(new(any)) != io.EOF || !unambiguousClaims(secret) || grant.Resource != policy.Resource || grant.Subject != policy.Subject || grant.ExpiresAt <= time.Now().Unix() || len(grant.Scopes) == 0 {
			return nil, errors.New("invalid local owner grant")
		}
		digest, err := hex.DecodeString(grant.SHA256)
		if err != nil || len(digest) != sha256.Size {
			return nil, errors.New("invalid owner verifier digest")
		}
		grant.digest = digest
		for _, scope := range grant.Scopes {
			if !slices.Contains(supportedScopes(), scope) {
				return nil, errors.New("unknown owner scope")
			}
		}
		return &verifier{policy: policy, local: &grant}, nil
	}
	if policy.Mode != "" && policy.Mode != "oauth" {
		return nil, errors.New("unknown owner authentication mode")
	}
	if trust != nil && trust.InsecureSkipVerify {
		return nil, errors.New("verified OAuth server TLS required")
	}
	for _, address := range []string{policy.Issuer, policy.Resource, policy.Introspection} {
		if _, err := httpsAddress(address); err != nil {
			return nil, err
		}
	}
	if policy.Subject == "" || policy.ClientID == "" || len(secret) == 0 {
		return nil, errors.New("incomplete owner policy")
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: trust, MaxIdleConnsPerHost: 4},
		Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &verifier{policy: policy, secret: string(secret), client: client}, nil
}

type audience []string

func (a *audience) UnmarshalJSON(data []byte) error {
	var single string
	if json.Unmarshal(data, &single) == nil {
		*a = []string{single}
		return nil
	}
	return json.Unmarshal(data, (*[]string)(a))
}

// Introspection responses may contain extension fields. Reject ambiguous claim names
// before decoding the standard fields consumed by this resource server.
func unambiguousClaims(data []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(data))
	open, err := dec.Token()
	if err != nil || open != json.Delim('{') {
		return false
	}
	seen := make(map[string]bool)
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		if err != nil || !ok || seen[strings.ToLower(name)] {
			return false
		}
		switch strings.ToLower(name) {
		case "active", "iss", "sub", "aud", "exp", "nbf", "scope", "token_type", "cnf":
			if name != strings.ToLower(name) {
				return false
			}
		}
		seen[strings.ToLower(name)] = true
		var value json.RawMessage
		if dec.Decode(&value) != nil {
			return false
		}
	}
	end, err := dec.Token()
	return err == nil && end == json.Delim('}')
}

func (v *verifier) grant(ctx context.Context, headers []string) ([]string, int) {
	if len(headers) != 1 || len(headers[0]) > 8192 {
		return nil, http.StatusUnauthorized
	}
	method, token, _ := strings.Cut(headers[0], " ")
	if !strings.EqualFold(method, "Bearer") || token == "" || strings.ContainsAny(token, " \t\r\n,") {
		return nil, http.StatusUnauthorized
	}
	if v.policy.Mode == "embedded-oauth" {
		if v.embedded == nil {
			return nil, http.StatusServiceUnavailable
		}
		return v.embedded.Grant(ctx, token)
	}
	if v.local != nil {
		digest := sha256.Sum256([]byte(token))
		if time.Now().Unix() >= v.local.ExpiresAt || subtle.ConstantTimeCompare(v.local.digest, digest[:]) != 1 {
			return nil, http.StatusUnauthorized
		}
		return v.local.Scopes, http.StatusOK
	}
	form := url.Values{"token": {token}, "token_type_hint": {"access_token"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.policy.Introspection, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, http.StatusServiceUnavailable
	}
	req.SetBasicAuth(url.QueryEscape(v.policy.ClientID), url.QueryEscape(v.secret))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := v.client.Do(req)
	if err != nil {
		return nil, http.StatusServiceUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, http.StatusServiceUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 32769))
	var t struct {
		Active          bool
		Iss, Sub, Scope string
		Aud             audience
		Exp, Nbf        int64
		TokenType       string          `json:"token_type"`
		Confirmation    json.RawMessage `json:"cnf"`
	}
	if err != nil || len(data) > 32768 || !unambiguousClaims(data) || json.Unmarshal(data, &t) != nil {
		return nil, http.StatusServiceUnavailable
	}
	now := time.Now().Unix()
	if !t.Active || t.Iss != v.policy.Issuer || t.Sub != v.policy.Subject ||
		!slices.Contains(t.Aud, v.policy.Resource) || now >= t.Exp || now < t.Nbf ||
		!strings.EqualFold(t.TokenType, "Bearer") || len(t.Confirmation) != 0 {
		return nil, http.StatusUnauthorized
	}
	return strings.Fields(t.Scope), http.StatusOK
}
