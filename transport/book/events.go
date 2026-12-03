package book

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
)

var eventCursor = regexp.MustCompile("^[0-9a-f]{32}$")

func migrateEvents(db *sql.DB, root string) error {
	raw, err := os.ReadFile(filepath.Join(root, "schema", "events-v1.sql"))
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(string(raw)); err != nil {
		return err
	}
	return tx.Commit()
}

// EventChanges is a coalesced wakeup, not an event queue. Capture it before
// reading durable state so a concurrent commit cannot be missed.
func (b *Book) EventChanges() <-chan struct{} {
	b.eventMu.Lock()
	defer b.eventMu.Unlock()
	if b.eventChanged == nil {
		b.eventChanged = make(chan struct{})
	}
	return b.eventChanged
}

func (b *Book) notifyEventChanges() {
	b.eventMu.Lock()
	defer b.eventMu.Unlock()
	if b.eventChanged != nil {
		close(b.eventChanged)
		b.eventChanged = nil
	}
}

func (b *Book) eventPage(ctx context.Context, p object) object {
	subset(p, "after", "limit")
	limit, after := page(p)
	// A missing cursor means replay from the earliest retained event. An
	// explicit cursor must belong to this owner and still be retained.
	check(after == "" || eventCursor.MatchString(after))
	tx, err := b.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	must(err)
	defer tx.Rollback()
	var sequence int64
	if after != "" {
		err = tx.QueryRowContext(ctx, "SELECT sequence FROM owner_events WHERE owner_id=? AND cursor=?", b.owner, after).Scan(&sequence)
		if err == sql.ErrNoRows {
			panic(failure{409})
		}
		must(err)
	}
	events := rows(tx, "SELECT cursor,type,relationship_id,message_id,reference_id,recorded_at FROM owner_events WHERE owner_id=? AND sequence>? ORDER BY sequence LIMIT ?", b.owner, sequence, limit+1)
	more := len(events) > limit
	if more {
		events = events[:limit]
	}
	for _, event := range events {
		for _, key := range []string{"message_id", "reference_id"} {
			if event[key] == nil {
				delete(event, key)
			}
		}
	}
	if len(events) > 0 {
		after = text(events[len(events)-1], "cursor")
	}
	must(tx.Commit())
	return object{"items": events, "cursor": after, "has_more": more}
}
