package transport

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

const (
	eventScope          = "events.read"
	eventStreamLifetime = 10 * time.Second
	eventHeartbeat      = 2 * time.Second
	eventWriteTimeout   = 4 * time.Second
)

type eventPage struct {
	Items   []json.RawMessage `json:"items"`
	HasMore bool              `json:"has_more"`
}

func validEventCursor(id string) bool {
	if len(id) != 32 || strings.ToLower(id) != id {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func (g *Gateway) serveEvents(w http.ResponseWriter, r *http.Request) {
	if _, ok := g.authorize(w, r, eventScope); !ok {
		return
	}
	if g.eventChanges == nil || g.localDispatch == nil {
		http.Error(w, "native event stream unavailable", http.StatusServiceUnavailable)
		return
	}
	var after string
	if ids := r.Header.Values("Last-Event-ID"); len(ids) != 0 {
		if len(ids) != 1 || (ids[0] != "" && !validEventCursor(ids[0])) {
			http.Error(w, "invalid event cursor", http.StatusBadRequest)
			return
		}
		after = ids[0]
	}
	select {
	case g.eventSlots <- struct{}{}:
		defer func() { <-g.eventSlots }()
	default:
		w.Header().Set("Retry-After", "2")
		http.Error(w, "event subscription limit", http.StatusServiceUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), eventStreamLifetime)
	defer cancel()
	controller := http.NewResponseController(w)
	write := func(s string) bool {
		// Bound slow readers without extending the lifetime of the subscription.
		_ = controller.SetWriteDeadline(time.Now().Add(eventWriteTimeout))
		if _, err := fmt.Fprint(w, s); err != nil {
			return false
		}
		return controller.Flush() == nil
	}
	started := false
	heartbeat := time.NewTicker(eventHeartbeat)
	defer heartbeat.Stop()
	for ctx.Err() == nil {
		changed := g.eventChanges()
		request, _ := json.Marshal(map[string]any{"after": after, "limit": 50})
		code, raw := g.dispatch(ctx, "owner/events", request, nil)
		if ctx.Err() != nil {
			return
		}
		// Recheck before exposing a page (or cursor status), including after
		// an idle heartbeat. No cached grant survives across replay batches.
		if !started {
			if _, ok := g.authorize(w, r.WithContext(ctx), eventScope); !ok {
				return
			}
		} else {
			scopes, status := g.owner.grant(ctx, r.Header.Values("Authorization"))
			if status != http.StatusOK || !slices.Contains(scopes, eventScope) {
				return
			}
		}
		var page eventPage
		if code != http.StatusOK || json.Unmarshal(raw, &page) != nil {
			if !started {
				if code == http.StatusConflict {
					http.Error(w, "event cursor unavailable", code)
				} else {
					http.Error(w, "event stream unavailable", http.StatusServiceUnavailable)
				}
			} else if code == http.StatusConflict {
				write("event: reset\ndata: {\"error\":\"event cursor unavailable\"}\n\n")
			}
			return
		}
		if !started {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Accel-Buffering", "no")
			if !write("retry: 1000\n: connected\n\n") {
				return
			}
			started = true
		}
		if len(page.Items) == 0 && !write(": keepalive\n\n") {
			return
		}
		for _, item := range page.Items {
			var event struct{ Cursor string }
			payload, err := json.Marshal(item) // compact JSON, never SSE framing from payloads
			if ctx.Err() != nil || err != nil || json.Unmarshal(item, &event) != nil || !validEventCursor(event.Cursor) {
				return
			}
			if !write("id: " + event.Cursor + "\nevent: cypher\ndata: " + string(payload) + "\n\n") {
				return
			}
			after = event.Cursor
		}
		if page.HasMore {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-heartbeat.C:
			// The next iteration revalidates the grant before flushing.
		}
	}
}
