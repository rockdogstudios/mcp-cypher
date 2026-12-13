package own

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"time"

	oauth "authelia.com/provider/oauth2"
	"github.com/go-webauthn/webauthn/webauthn"
)

//go:embed owner.html
var ownerPage []byte

//go:embed owner.js
var ownerScript []byte

//go:embed owner.css
var ownerStyle []byte

//go:embed record-room.webp
var ownerRoom []byte

const (
	browserCookie              = "__Host-cypher-owner"
	maxPendingBrowserSessions  = 256
	maxVerifiedBrowserSessions = 32
)

type browserSession struct {
	Query, CSRF           string
	Verified              string
	VerifiedUntil         int64
	Ceremony              *webauthn.SessionData
	Kind, BootstrapDigest string
}
type ownerUser struct {
	handle      []byte
	credentials []webauthn.Credential
}

func (u ownerUser) WebAuthnID() []byte                         { return u.handle }
func (ownerUser) WebAuthnName() string                         { return "owner" }
func (ownerUser) WebAuthnDisplayName() string                  { return "Cypher owner" }
func (u ownerUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }
func (a *Authority) owner(ctx context.Context) (ownerUser, error) {
	handle := sha256.Sum256([]byte(a.settings.binding()))
	u := ownerUser{handle: handle[:]}
	rows, err := a.store.q(ctx).QueryContext(ctx, "SELECT data FROM credentials")
	if err != nil {
		return u, err
	}
	defer rows.Close()
	for rows.Next() {
		var data []byte
		var credential webauthn.Credential
		if err = rows.Scan(&data); err != nil {
			return u, err
		}
		if err = json.Unmarshal(data, &credential); err != nil {
			return u, err
		}
		u.credentials = append(u.credentials, credential)
	}
	return u, rows.Err()
}
func credID(c *webauthn.Credential) string { return base64.RawURLEncoding.EncodeToString(c.ID) }
func (a *Authority) writeCredential(ctx context.Context, c *webauthn.Credential, new bool) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if new {
		_, err = a.store.q(ctx).ExecContext(ctx, "INSERT INTO credentials VALUES (?,?)", credID(c), raw)
	} else {
		_, err = a.store.q(ctx).ExecContext(ctx, "UPDATE credentials SET data=? WHERE id=?", raw, credID(c))
	}
	return err
}
func serveStyle(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Write(ownerStyle)
}
func serveRoom(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "image/webp")
	w.Write(ownerRoom)
}
func serveScript(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/javascript")
	w.Write(ownerScript)
}
func setCookie(w http.ResponseWriter, secret string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: browserCookie, Value: secret, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}
func (a *Authority) trimBrowserPool(ctx context.Context, verified, limit int, keepID string) error {
	var n int
	if err := a.store.q(ctx).QueryRowContext(ctx, "SELECT count(*) FROM browser WHERE verified=? AND id<>?", verified, keepID).Scan(&n); err != nil {
		return err
	}
	if n < limit {
		return nil
	}
	excess := n - limit + 1
	_, err := a.store.q(ctx).ExecContext(ctx, "DELETE FROM browser WHERE id IN (SELECT id FROM browser WHERE verified=? AND id<>? ORDER BY expires ASC, rowid ASC LIMIT ?)", verified, keepID, excess)
	return err
}

func (a *Authority) startBrowser(w http.ResponseWriter, r *http.Request, query string) {
	ctx := r.Context()
	if c, err := r.Cookie(browserCookie); err == nil && len(c.Value) <= 128 {
		if _, err := a.store.db.ExecContext(ctx, "DELETE FROM browser WHERE id=?", digest(c.Value)); err != nil {
			unavailable(w)
			return
		}
	}
	// Bound unverified browser journeys by evicting the oldest unverified row
	// instead of locking out owner sign-in. Verified sessions stay isolated.
	if err := a.trimBrowserPool(ctx, 0, maxPendingBrowserSessions, ""); err != nil {
		unavailable(w)
		return
	}
	secret := randomID()
	b := browserSession{Query: query, CSRF: randomID()}
	data, err := json.Marshal(&b)
	if err != nil {
		unavailable(w)
		return
	}
	if _, err = a.store.db.ExecContext(ctx, "INSERT INTO browser(id,expires,data,verified) VALUES (?,?,?,0)", digest(secret), time.Now().Add(10*time.Minute).Unix(), data); err != nil {
		unavailable(w)
		return
	}
	setCookie(w, secret, 600)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(ownerPage)
}
func (a *Authority) readBrowser(r *http.Request) (string, *browserSession, error) {
	c, err := r.Cookie(browserCookie)
	if err != nil || len(c.Value) > 128 {
		return "", nil, errors.New("no owner session")
	}
	id := digest(c.Value)
	var data []byte
	err = a.store.db.QueryRowContext(r.Context(), "SELECT data FROM browser WHERE id=? AND expires>?", id, time.Now().Unix()).Scan(&data)
	if err != nil {
		return "", nil, err
	}
	var b browserSession
	if err = json.Unmarshal(data, &b); err != nil {
		return "", nil, err
	}
	return id, &b, nil
}
func (a *Authority) saveBrowser(ctx context.Context, id string, b *browserSession) error {
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	_, err = a.store.q(ctx).ExecContext(ctx, "UPDATE browser SET data=? WHERE id=?", raw, id)
	return err
}
func (b *browserSession) verified() bool {
	return b.Verified != "" && time.Now().Unix() < b.VerifiedUntil
}
func (a *Authority) browserStatus(w http.ResponseWriter, r *http.Request) {
	_, b, err := a.readBrowser(r)
	if err != nil {
		http.Error(w, "start owner sign-in again", 401)
		return
	}
	u, err := a.owner(r.Context())
	if err != nil {
		unavailable(w)
		return
	}
	out := map[string]any{"enrolled": len(u.credentials) > 0, "verified": b.verified(), "authorize": b.Query != "", "scope": a.settings.Scopes}
	if b.verified() {
		out["csrf"] = b.CSRF
	}
	if b.Query != "" {
		q, err := url.ParseQuery(b.Query)
		if err != nil {
			unavailable(w)
			return
		}
		out["client"] = q.Get("client_id")
		out["requested_scopes"] = q.Get("scope")
		out["resource"] = a.settings.Resource
		out["redirect"] = q.Get("redirect_uri")
	}
	if b.verified() && b.Query == "" {
		var credentials []string
		for _, c := range u.credentials {
			credentials = append(credentials, credID(&c))
		}
		out["passkeys"] = credentials
		out["current_passkey"] = b.Verified
		type grant struct {
			ID     string   `json:"id"`
			Client string   `json:"client"`
			Scopes []string `json:"scopes"`
		}
		grants := []grant{}
		rows, err := a.store.db.QueryContext(r.Context(), "SELECT grant_id,client_id,data,kind FROM oauth_sessions WHERE active=1 AND kind IN ('code','refresh')")
		if err != nil {
			unavailable(w)
			return
		}
		for rows.Next() {
			var g grant
			var data []byte
			var kind string
			if err = rows.Scan(&g.ID, &g.Client, &data, &kind); err != nil {
				rows.Close()
				unavailable(w)
				return
			}
			var request oauth.Request
			request.Session = &oauth.DefaultSession{}
			if err = json.Unmarshal(data, &request); err != nil {
				rows.Close()
				unavailable(w)
				return
			}
			session, ok := request.Session.(*oauth.DefaultSession)
			if !ok {
				rows.Close()
				unavailable(w)
				return
			}
			tokenType := oauth.RefreshToken
			if kind == "code" {
				tokenType = oauth.AuthorizeCode
			}
			if !time.Now().Before(session.GetExpiresAt(tokenType)) {
				continue
			}
			g.Scopes = request.GrantedScope
			grants = append(grants, g)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			unavailable(w)
			return
		}
		out["grants"] = grants
	}
	jsonReply(w, out)
}
func (a *Authority) browserPost(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, b, err := a.readBrowser(r)
	if err != nil {
		http.Error(w, "start owner sign-in again", 401)
		return
	}
	switch r.URL.Path {
	case prefix + "begin":
		if !formPost(w, r) {
			return
		}
		u, err := a.owner(ctx)
		if err != nil {
			unavailable(w)
			return
		}
		var options any
		var ceremony *webauthn.SessionData
		b.Kind = r.PostForm.Get("kind")
		b.BootstrapDigest = ""
		switch b.Kind {
		case "register":
			if len(u.credentials) == 0 {
				var expected string
				err = a.store.db.QueryRowContext(ctx, "SELECT digest FROM bootstrap WHERE expires>?", time.Now().Unix()).Scan(&expected)
				supplied := digest(r.PostForm.Get("bootstrap"))
				if err != nil || subtle.ConstantTimeCompare([]byte(expected), []byte(supplied)) != 1 {
					http.Error(w, "protected enrollment required", 403)
					return
				}
				b.BootstrapDigest = supplied
			} else if !b.verified() || b.Query != "" {
				http.Error(w, "owner verification required", 403)
				return
			}
			options, ceremony, err = a.wa.BeginRegistration(u, webauthn.WithExclusions(webauthn.Credentials(u.credentials).CredentialDescriptors()))
		case "login":
			if len(u.credentials) == 0 {
				http.Error(w, "owner enrollment required", 403)
				return
			}
			options, ceremony, err = a.wa.BeginLogin(u)
		default:
			http.Error(w, "unknown ceremony", 400)
			return
		}
		if err != nil {
			unavailable(w)
			return
		}
		b.Ceremony = ceremony
		if err = a.saveBrowser(ctx, id, b); err != nil {
			unavailable(w)
			return
		}
		jsonReply(w, options)
	case prefix + "finish":
		if b.Ceremony == nil {
			http.Error(w, "ceremony required", 400)
			return
		}
		ceremony := *b.Ceremony
		b.Ceremony = nil
		// Consume the challenge before verification; failed verification never makes it reusable.
		if err = a.saveBrowser(ctx, id, b); err != nil {
			unavailable(w)
			return
		}
		u, err := a.owner(ctx)
		if err != nil {
			unavailable(w)
			return
		}
		var credential *webauthn.Credential
		switch b.Kind {
		case "register":
			if len(u.credentials) == 0 {
				var expected string
				if err = a.store.db.QueryRowContext(ctx, "SELECT digest FROM bootstrap WHERE expires>?", time.Now().Unix()).Scan(&expected); err != nil || subtle.ConstantTimeCompare([]byte(expected), []byte(b.BootstrapDigest)) != 1 {
					http.Error(w, "enrollment expired", 403)
					return
				}
			} else if !b.verified() || b.Query != "" {
				http.Error(w, "owner verification required", 403)
				return
			}
			credential, err = a.wa.FinishRegistration(u, ceremony, r)
			if err != nil {
				http.Error(w, "passkey registration not verified", 400)
				return
			}
			tx, err := a.store.BeginTX(ctx)
			if err != nil {
				unavailable(w)
				return
			}
			defer a.store.Rollback(tx)
			if err = a.writeCredential(tx, credential, true); err != nil {
				unavailable(w)
				return
			}
			if _, err = a.store.q(tx).ExecContext(tx, "DELETE FROM bootstrap"); err != nil {
				unavailable(w)
				return
			}
			if err = audit(tx, a.store, "passkey-enrolled", ""); err != nil {
				unavailable(w)
				return
			}
			if err = a.store.Commit(tx); err != nil {
				unavailable(w)
				return
			}
			// Require a subsequent assertion to establish a verified login.
			b.Verified = ""
			b.VerifiedUntil = 0
		case "login":
			credential, err = a.wa.FinishLogin(u, ceremony, r)
			if err != nil || credential.Authenticator.CloneWarning {
				http.Error(w, "passkey assertion not verified", 403)
				return
			}
			if err = a.writeCredential(ctx, credential, false); err != nil {
				unavailable(w)
				return
			}
			b.Verified = credID(credential)
			b.VerifiedUntil = time.Now().Add(5 * time.Minute).Unix()
		default:
			http.Error(w, "unknown ceremony", 400)
			return
		}
		b.BootstrapDigest = ""
		b.Kind = ""
		// Rotate the browser session at an authentication boundary.
		secret := randomID()
		raw, err := json.Marshal(b)
		if err != nil {
			unavailable(w)
			return
		}
		verified := 0
		if b.verified() {
			verified = 1
			if err = a.trimBrowserPool(ctx, 1, maxVerifiedBrowserSessions, id); err != nil {
				unavailable(w)
				return
			}
		}
		res, err := a.store.db.ExecContext(ctx, "UPDATE browser SET id=?,data=?,verified=? WHERE id=?", digest(secret), raw, verified, id)
		if err != nil {
			unavailable(w)
			return
		}
		if n, e := res.RowsAffected(); e != nil || n != 1 {
			unavailable(w)
			return
		}
		setCookie(w, secret, 600)
		jsonReply(w, map[string]bool{"ok": true})
	case prefix + "consent":
		if !formPost(w, r) {
			return
		}
		if !b.verified() || b.Query == "" || subtle.ConstantTimeCompare([]byte(b.CSRF), []byte(r.PostForm.Get("csrf"))) != 1 {
			http.Error(w, "verified owner consent required", 403)
			return
		}
		query := b.Query
		// The browser never sends a new client, scope or redirect URI during consent.
		// The stored request and this one-time browser session are authoritative.
		authorize := r.Clone(ctx)
		authorize.Method = http.MethodGet
		authorize.URL = &url.URL{Path: prefix + "authorize", RawQuery: query}
		authorize.Form = nil
		authorize.PostForm = nil
		authorize.Body = http.NoBody
		request, err := a.authorization(authorize)
		if err != nil {
			a.provider.WriteAuthorizeError(ctx, w, request, err)
			return
		}
		decision := r.PostForm.Get("decision")
		if decision != "allow" && decision != "deny" {
			http.Error(w, "explicit consent required", 400)
			return
		}
		if _, err = a.store.db.ExecContext(ctx, "DELETE FROM browser WHERE id=?", id); err != nil {
			unavailable(w)
			return
		}
		setCookie(w, "", -1)
		if decision == "deny" {
			a.provider.WriteAuthorizeError(ctx, w, request, oauth.ErrAccessDenied)
			return
		}
		for _, scope := range request.GetRequestedScopes() {
			request.GrantScope(scope)
		}
		request.GrantResource(a.settings.Resource)
		tx, err := a.store.BeginTX(ctx)
		if err != nil {
			unavailable(w)
			return
		}
		defer a.store.Rollback(tx)
		response, err := a.provider.NewAuthorizeResponse(tx, request, &oauth.DefaultSession{Subject: a.settings.Subject})
		if err != nil {
			a.provider.WriteAuthorizeError(ctx, w, request, err)
			return
		}
		if err = audit(tx, a.store, "grant-consented", request.GetClient().GetID()); err != nil {
			unavailable(w)
			return
		}
		if err = a.store.Commit(tx); err != nil {
			unavailable(w)
			return
		}
		a.provider.WriteAuthorizeResponse(ctx, w, request, response)
	case prefix + "retire":
		if !formPost(w, r) {
			return
		}
		if !b.verified() || b.Query != "" || subtle.ConstantTimeCompare([]byte(b.CSRF), []byte(r.PostForm.Get("csrf"))) != 1 {
			http.Error(w, "verified owner required", 403)
			return
		}
		tx, err := a.store.BeginTX(ctx)
		if err != nil {
			unavailable(w)
			return
		}
		defer a.store.Rollback(tx)
		switch r.PostForm.Get("kind") {
		case "grant":
			grant := r.PostForm.Get("id")
			var clientID string
			if err = a.store.q(tx).QueryRowContext(tx, "SELECT client_id FROM oauth_sessions WHERE grant_id=? AND active=1 LIMIT 1", grant).Scan(&clientID); err != nil {
				http.Error(w, "grant not active", 404)
				return
			}
			// Revoke only this consent family, not other approved agent grants.
			if _, err = a.store.q(tx).ExecContext(tx, "UPDATE oauth_sessions SET active=0 WHERE grant_id=? AND kind IN ('refresh','code')", grant); err != nil {
				unavailable(w)
				return
			}
			if err = a.store.RevokeAccessToken(tx, grant); err != nil {
				unavailable(w)
				return
			}
			err = audit(tx, a.store, "grant-revoked", clientID)
		case "passkey":
			target := r.PostForm.Get("id")
			if target == b.Verified {
				http.Error(w, "sign in with the retained passkey to retire another", 403)
				return
			}
			var n int
			if err = a.store.q(tx).QueryRowContext(tx, "SELECT count(*) FROM credentials").Scan(&n); err != nil {
				unavailable(w)
				return
			}
			if n < 2 {
				http.Error(w, "retain an independent credential", 403)
				return
			}
			res, err := a.store.q(tx).ExecContext(tx, "DELETE FROM credentials WHERE id=?", target)
			if err != nil {
				unavailable(w)
				return
			}
			deleted, err := res.RowsAffected()
			if err != nil {
				unavailable(w)
				return
			}
			if deleted != 1 {
				http.Error(w, "passkey not found", 404)
				return
			}
			// Invalidate all browser sessions when a credential is retired.
			if _, err = a.store.q(tx).ExecContext(tx, "DELETE FROM browser"); err != nil {
				unavailable(w)
				return
			}
			err = audit(tx, a.store, "passkey-retired", "")
			setCookie(w, "", -1)
		default:
			http.Error(w, "unknown retirement", 400)
			return
		}
		if err != nil || a.store.Commit(tx) != nil {
			unavailable(w)
			return
		}
		jsonReply(w, map[string]bool{"ok": true})
	case prefix + "logout":
		if !formPost(w, r) {
			return
		}
		if !b.verified() || subtle.ConstantTimeCompare([]byte(b.CSRF), []byte(r.PostForm.Get("csrf"))) != 1 {
			http.Error(w, "verified owner required", 403)
			return
		}
		if _, err = a.store.db.ExecContext(ctx, "DELETE FROM browser WHERE id=?", id); err != nil {
			unavailable(w)
			return
		}
		setCookie(w, "", -1)
		jsonReply(w, map[string]bool{"ok": true})
	default:
		http.NotFound(w, r)
	}
}
