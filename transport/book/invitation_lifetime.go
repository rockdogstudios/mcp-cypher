package book

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Only the known older CHECK requires an upgrade. The owner identity and
// storage key have already been verified. All earlier deadlines and reference
// state survive the transaction; staging/rollback remain administrator-owned.
func migrateInvitationLifetime(db *sql.DB, root string) error {
	var definition string
	if err := db.QueryRow("SELECT sql FROM sqlite_master WHERE type='table' AND name='invitations'").Scan(&definition); err != nil {
		return err
	}
	if strings.Contains(definition, "CHECK(expires_at-created_at IN (300,3600))") {
		return nil
	}
	if !strings.Contains(definition, "CHECK(expires_at=created_at+300)") {
		return errors.New("unknown invitation expiry schema")
	}
	raw, err := os.ReadFile(filepath.Join(root, "schema", "invitation-lifetime-v1.sql"))
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(string(raw)); err != nil {
		return err
	}
	rows, err := tx.Query("PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	if rows.Next() {
		rows.Close()
		return errors.New("invitation lifetime migration foreign key check failed")
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	return tx.Commit()
}
