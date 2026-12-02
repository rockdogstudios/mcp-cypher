package own

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	oauth "authelia.com/provider/oauth2"
)

type Client struct {
	ID           string   `json:"id"`
	RedirectURIs []string `json:"redirect_uris"`
	Scopes       []string `json:"scopes"`
}

func randomID() string { return rand.Text() }
func audit(ctx context.Context, s *store, event, client string) error {
	_, err := s.q(ctx).ExecContext(ctx, "INSERT INTO audit VALUES (?,?,?)", time.Now().Unix(), event, client)
	return err
}

// Administer is callable only by a local operator able to open the private
// database under the service account. Holding the database lock fences the
// running gateway. A recovered owner must register again and approve fresh grants.
func Administer(ctx context.Context, settings Settings, action string, client *Client) (string, error) {
	if err := settings.Validate(); err != nil {
		return "", err
	}
	s, err := openStore(ctx, settings.Database, settings.binding(), true)
	if err != nil {
		return "", err
	}
	defer s.close()
	tx, err := s.BeginTX(ctx)
	if err != nil {
		return "", err
	}
	defer s.Rollback(tx)
	result := ""
	switch action {
	case "bootstrap", "recover":
		if action == "bootstrap" {
			var n int
			if err = s.q(tx).QueryRowContext(tx, "SELECT count(*) FROM credentials").Scan(&n); err != nil {
				return "", err
			}
			if n != 0 {
				return "", errors.New("owner already enrolled; use protected recovery")
			}
		} else {
			if _, err = s.q(tx).ExecContext(tx, "DELETE FROM oauth_sessions; DELETE FROM pkce_challenges; DELETE FROM browser; DELETE FROM credentials; DELETE FROM bootstrap"); err != nil {
				return "", err
			}
		}
		secret := make([]byte, 32)
		if _, err = rand.Read(secret); err != nil {
			return "", err
		}
		result = base64.RawURLEncoding.EncodeToString(secret)
		if _, err = s.q(tx).ExecContext(tx, "INSERT OR REPLACE INTO bootstrap VALUES (1,?,?)", digest(result), time.Now().Add(10*time.Minute).Unix()); err != nil {
			return "", err
		}
	case "register-client":
		if client == nil || client.ID == "" || len(client.ID) > 128 || strings.ContainsAny(client.ID, " \t\r\n") || len(client.RedirectURIs) == 0 || len(client.Scopes) == 0 {
			return "", errors.New("explicit client ID, redirects and scopes required")
		}
		for _, redirect := range client.RedirectURIs {
			u, e := url.Parse(redirect)
			if e != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.Opaque != "" || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "[::1]" || u.Hostname() == "::1"))) {
				return "", errors.New("redirect must be an exact HTTPS or loopback IP HTTP URI")
			}
		}
		for _, scope := range client.Scopes {
			if !slices.Contains(settings.Scopes, scope) {
				return "", errors.New("unrecognized client scope")
			}
		}
		raw, e := json.Marshal(&oauth.DefaultClient{ID: client.ID, Public: true, RedirectURIs: client.RedirectURIs, Scopes: client.Scopes, GrantTypes: []string{"authorization_code", "refresh_token"}, ResponseTypes: []string{"code"}, Resource: []string{settings.Resource}})
		if e != nil {
			return "", e
		}
		if _, err = s.q(tx).ExecContext(tx, "INSERT INTO clients VALUES (?,?)", client.ID, raw); err != nil {
			return "", err
		}
	default:
		return "", errors.New("unknown auth administration action")
	}
	id := ""
	if client != nil {
		id = client.ID
	}
	if err = audit(tx, s, action, id); err != nil {
		return "", err
	}
	if err = s.Commit(tx); err != nil {
		return "", err
	}
	return result, nil
}
