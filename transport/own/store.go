// Package own implements Cypher's opt-in, single-owner authorization authority.
package own

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	oauth "authelia.com/provider/oauth2"
	_ "github.com/mattn/go-sqlite3"
)

const DBName = "owner-auth.sqlite"

type store struct {
	db   *sql.DB
	lock *os.File
}
type txKey struct{}
type queryer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (s *store) q(ctx context.Context) queryer {
	if tx, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
		return tx
	}
	return s.db
}
func (s *store) BeginTX(ctx context.Context) (context.Context, error) {
	if ctx.Value(txKey{}) != nil {
		return ctx, errors.New("nested auth transaction")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, txKey{}, tx), nil
}
func (s *store) Commit(ctx context.Context) error {
	tx, ok := ctx.Value(txKey{}).(*sql.Tx)
	if !ok {
		return errors.New("missing auth transaction")
	}
	return tx.Commit()
}
func (s *store) Rollback(ctx context.Context) error {
	tx, ok := ctx.Value(txKey{}).(*sql.Tx)
	if !ok {
		return errors.New("missing auth transaction")
	}
	return tx.Rollback()
}
func (s *store) close() error { err := s.db.Close(); return errors.Join(err, s.lock.Close()) }

func openStore(ctx context.Context, filename, binding string, create bool) (_ *store, err error) {
	if !filepath.IsAbs(filename) || filepath.Base(filename) != DBName {
		return nil, errors.New("auth database must be an absolute owner-auth.sqlite path")
	}
	dir := filepath.Dir(filename)
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil || resolved != dir {
		return nil, errors.New("private canonical auth directory required")
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return nil, errors.New("private owner-owned auth directory required")
	}
	flags := os.O_RDWR | syscall.O_NOFOLLOW
	if create {
		flags |= os.O_CREATE
	}
	file, err := os.OpenFile(filename, flags, 0600)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			file.Close()
		}
	}()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return nil, errors.New("private regular auth database required")
	}
	if err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, errors.New("auth database already in use; stop its gateway before administration")
	}
	db, err := sql.Open("sqlite3", filename+"?_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			db.Close()
		}
	}()
	db.SetMaxOpenConns(1)
	s := &store{db: db, lock: file}
	if _, err = db.ExecContext(ctx, `PRAGMA journal_mode=DELETE; PRAGMA synchronous=FULL; PRAGMA secure_delete=ON;
CREATE TABLE IF NOT EXISTS binding (id INTEGER PRIMARY KEY CHECK(id=1), value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS clients (id TEXT PRIMARY KEY, data BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS oauth_sessions (kind TEXT NOT NULL, signature TEXT NOT NULL, grant_id TEXT NOT NULL, client_id TEXT NOT NULL, data BLOB NOT NULL, expires INTEGER NOT NULL, active INTEGER NOT NULL DEFAULT 1, PRIMARY KEY(kind,signature));
CREATE INDEX IF NOT EXISTS oauth_family ON oauth_sessions(grant_id,kind);
CREATE TABLE IF NOT EXISTS pkce_challenges (client_id TEXT NOT NULL, challenge TEXT NOT NULL, expires INTEGER NOT NULL, PRIMARY KEY(client_id,challenge));
CREATE TABLE IF NOT EXISTS credentials (id TEXT PRIMARY KEY, data BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS browser (id TEXT PRIMARY KEY, expires INTEGER NOT NULL, data BLOB NOT NULL, verified INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS bootstrap (id INTEGER PRIMARY KEY CHECK(id=1), digest TEXT NOT NULL, expires INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS audit (at INTEGER NOT NULL, event TEXT NOT NULL, client_id TEXT NOT NULL DEFAULT '');
`); err != nil {
		return nil, err
	}
	if err = ensureBrowserSchema(ctx, db); err != nil {
		return nil, err
	}
	var stored string
	err = db.QueryRowContext(ctx, "SELECT value FROM binding WHERE id=1").Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) && create {
		_, err = db.ExecContext(ctx, "INSERT INTO binding VALUES (1,?)", binding)
		stored = binding
	}
	if err != nil {
		return nil, err
	}
	if stored != binding {
		return nil, errors.New("auth database is bound to a different owner or resource")
	}
	return s, nil
}

func (s *store) GetClient(ctx context.Context, id string) (oauth.Client, error) {
	var data []byte
	if err := s.q(ctx).QueryRowContext(ctx, "SELECT data FROM clients WHERE id=?", id).Scan(&data); err != nil {
		return nil, missing(err)
	}
	var client oauth.DefaultClient
	if err := json.Unmarshal(data, &client); err != nil {
		return nil, err
	}
	return &client, nil
}

// Registration is local administrative only. No DCR or assertion authentication.
func (s *store) CreateClient(context.Context, oauth.Client) error         { return oauth.ErrNotFound }
func (s *store) UpdateClient(context.Context, string, oauth.Client) error { return oauth.ErrNotFound }
func (s *store) DeleteClient(context.Context, string) error               { return oauth.ErrNotFound }
func (s *store) ClientAssertionJWTValid(context.Context, string, string) error {
	return oauth.ErrInvalidClient
}
func (s *store) SetClientAssertionJWT(context.Context, string, string, time.Time) error {
	return oauth.ErrInvalidClient
}
func missing(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return oauth.ErrNotFound
	}
	return err
}
func (s *store) put(ctx context.Context, kind, sig string, r oauth.Requester) error {
	session, ok := r.GetSession().(*oauth.DefaultSession)
	if !ok || session == nil {
		return errors.New("unexpected OAuth session type")
	}
	// The provider supplies a sanitized Request. Persist only its fields, not client secrets.
	request := oauth.Request{ID: r.GetID(), RequestedAt: r.GetRequestedAt(), RequestedScope: r.GetRequestedScopes(), GrantedScope: r.GetGrantedScopes(), Form: r.GetRequestForm(), Session: session, RequestedAudience: r.GetRequestedAudience(), GrantedAudience: r.GetGrantedAudience(), RequestedResource: r.GetRequestedResource(), GrantedResource: r.GetGrantedResource()}
	data, err := json.Marshal(&request)
	if err != nil {
		return err
	}
	// Retain invalidation markers until the entire grant's absolute lifetime has passed.
	expiry := session.GetExpiryDeadline()
	if expiry.IsZero() {
		expiry = time.Now().Add(31 * 24 * time.Hour)
	}
	_, err = s.q(ctx).ExecContext(ctx, "INSERT INTO oauth_sessions(kind,signature,grant_id,client_id,data,expires) VALUES (?,?,?,?,?,?)", kind, sig, request.ID, r.GetClient().GetID(), data, expiry.Unix())
	return err
}
func (s *store) get(ctx context.Context, kind, sig string) (oauth.Requester, error) {
	var data []byte
	var clientID string
	var active bool
	err := s.q(ctx).QueryRowContext(ctx, "SELECT data,client_id,active FROM oauth_sessions WHERE kind=? AND signature=? AND expires>?", kind, sig, time.Now().Unix()).Scan(&data, &clientID, &active)
	if err != nil {
		return nil, missing(err)
	}
	r := oauth.Request{Session: &oauth.DefaultSession{}}
	if err = json.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	r.Client, err = s.GetClient(ctx, clientID)
	if err != nil {
		return nil, err
	}
	if !active {
		if kind == "code" {
			return &r, oauth.ErrInvalidatedAuthorizeCode
		}
		return &r, oauth.ErrInactiveToken
	}
	return &r, nil
}
func (s *store) remove(ctx context.Context, kind, sig string) error {
	_, err := s.q(ctx).ExecContext(ctx, "DELETE FROM oauth_sessions WHERE kind=? AND signature=?", kind, sig)
	return err
}
func (s *store) deactivate(ctx context.Context, kind, sig string, inactive error) error {
	res, err := s.q(ctx).ExecContext(ctx, "UPDATE oauth_sessions SET active=0 WHERE kind=? AND signature=? AND active=1", kind, sig)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 0 {
		return nil
	}
	var active bool
	if err = s.q(ctx).QueryRowContext(ctx, "SELECT active FROM oauth_sessions WHERE kind=? AND signature=?", kind, sig).Scan(&active); err != nil {
		return missing(err)
	}
	return inactive
}
func (s *store) CreateAuthorizeCodeSession(c context.Context, k string, r oauth.Requester) error {
	return s.put(c, "code", k, r)
}
func (s *store) GetAuthorizeCodeSession(c context.Context, k string, _ oauth.Session) (oauth.Requester, error) {
	return s.get(c, "code", k)
}
func (s *store) InvalidateAuthorizeCodeSession(c context.Context, k string) error {
	return s.deactivate(c, "code", k, oauth.ErrInvalidatedAuthorizeCode)
}
func (s *store) CreateAccessTokenSession(c context.Context, k string, r oauth.Requester) error {
	return s.put(c, "access", k, r)
}
func (s *store) GetAccessTokenSession(c context.Context, k string, _ oauth.Session) (oauth.Requester, error) {
	return s.get(c, "access", k)
}
func (s *store) DeleteAccessTokenSession(c context.Context, k string) error {
	return s.remove(c, "access", k)
}
func (s *store) CreateRefreshTokenSession(c context.Context, k, _ string, r oauth.Requester) error {
	return s.put(c, "refresh", k, r)
}
func (s *store) GetRefreshTokenSession(c context.Context, k string, _ oauth.Session) (oauth.Requester, error) {
	return s.get(c, "refresh", k)
}
func (s *store) DeleteRefreshTokenSession(c context.Context, k string) error {
	return s.remove(c, "refresh", k)
}
func (s *store) UpdateRefreshTokenSession(context.Context, string, oauth.Requester) error {
	return errors.New("non-rotating refresh disabled")
}
func (s *store) RotateRefreshToken(c context.Context, id, k string) error {
	if err := s.deactivate(c, "refresh", k, oauth.ErrInactiveToken); err != nil {
		return err
	}
	return s.RevokeAccessToken(c, id)
}
func (s *store) RevokeRefreshToken(c context.Context, id string) error {
	_, err := s.q(c).ExecContext(c, "UPDATE oauth_sessions SET active=0 WHERE kind='refresh' AND grant_id=?", id)
	return err
}
func (s *store) RevokeAccessToken(c context.Context, id string) error {
	_, err := s.q(c).ExecContext(c, "DELETE FROM oauth_sessions WHERE kind='access' AND grant_id=?", id)
	return err
}
func (s *store) CreatePKCERequestSession(c context.Context, k string, r oauth.Requester) error {
	return s.put(c, "pkce", k, r)
}
func (s *store) GetPKCERequestSession(c context.Context, k string, _ oauth.Session) (oauth.Requester, error) {
	return s.get(c, "pkce", k)
}
func (s *store) DeletePKCERequestSession(c context.Context, k string) error {
	return s.remove(c, "pkce", k)
}
func (s *store) SetPKCEChallengeUsed(c context.Context, id, challenge string, expires time.Time) error {
	res, err := s.q(c).ExecContext(c, "INSERT INTO pkce_challenges VALUES (?,?,?) ON CONFLICT(client_id,challenge) DO UPDATE SET expires=excluded.expires WHERE pkce_challenges.expires<=?", id, challenge, expires.Unix(), time.Now().Unix())
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return oauth.ErrPKCEChallengeReused
	}
	return nil
}
func (s *store) prune(ctx context.Context) error {
	for _, table := range []string{"browser", "oauth_sessions", "pkce_challenges", "bootstrap"} {
		if _, err := s.q(ctx).ExecContext(ctx, fmt.Sprintf("DELETE FROM %s WHERE expires<=?", table), time.Now().Unix()); err != nil {
			return err
		}
	}
	return nil
}

func ensureBrowserSchema(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, "PRAGMA table_info(browser)")
	if err != nil {
		return err
	}
	hasVerified := false
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt any
		if err = rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == "verified" {
			hasVerified = true
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	if !hasVerified {
		if _, err = db.ExecContext(ctx, "ALTER TABLE browser ADD COLUMN verified INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
	}
	return nil
}
