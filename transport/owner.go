package transport

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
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
	ReaderID, RedirectURI                                    string
	Scopes                                                   []string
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
	brick    *brickHouseVerifier
	policy   OwnerPolicy
}

func httpsAddress(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return nil, errors.New("expected a fixed HTTPS address")
	}
	return u, nil
}

func newVerifier(policy OwnerPolicy, secret []byte) (*verifier, error) {
	if policy.Mode == BrickHouseMode {
		b, err := newBrickHouseVerifier(policy, secret)
		if err != nil {
			return nil, err
		}
		return &verifier{policy: b.policy, brick: b}, nil
	}
	if policy.Mode == "local-bearer" {
		if policy.ReaderID != "" || policy.RedirectURI != "" || len(policy.Scopes) != 0 {
			return nil, errors.New("Brick House registration fields require Brick House mode")
		}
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
	return nil, errors.New("unsupported or unspecified owner authorization mode")
}

// Reject duplicate or case-ambiguous field names in the protected local grant.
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
	if v.policy.Mode == BrickHouseMode {
		return v.brick.grant(ctx, token)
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
	return nil, http.StatusUnauthorized
}
