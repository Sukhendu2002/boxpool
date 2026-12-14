package daemon

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/coder/websocket"
)

// eventPoll is how often GET /v1/events compares the sandbox list.
var eventPoll = time.Second

// Event is a message of GET /v1/events. Type is "added" for a sandbox that
// is new or existed when the stream opened, "state" when its state
// changed, and "removed" when it is gone, with its last state.
type Event struct {
	Type    string  `json:"type"`
	Sandbox Sandbox `json:"sandbox"`
}

// events streams GET /v1/sandboxes' list as it changes: a WebSocket with
// one Event per text message, for the sandboxes known by node and name.
// shortcut: each stream polls the list every eventPoll; push from the handlers that change sandboxes if many clients watch.
func (s *server) events(w http.ResponseWriter, r *http.Request) {
	list, err := s.sandboxes(r.Context())
	if err != nil {
		writeError(w, listStatus(err), err)
		return
	}
	tick := time.NewTicker(eventPoll)
	defer tick.Stop()
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return // Accept has written the HTTP error
	}
	defer c.CloseNow()
	ctx := c.CloseRead(r.Context())
	seen := map[string]Sandbox{}
	for {
		now := make(map[string]Sandbox, len(list))
		var events []Event
		for _, sb := range list {
			key := sb.Node + "/" + sb.Name
			now[key] = sb
			if old, ok := seen[key]; !ok {
				events = append(events, Event{"added", sb})
			} else if old.State != sb.State {
				events = append(events, Event{"state", sb})
			}
		}
		for key, sb := range seen {
			if _, ok := now[key]; !ok {
				events = append(events, Event{"removed", sb})
			}
		}
		seen = now
		for _, e := range events {
			b, _ := json.Marshal(e)
			if c.Write(ctx, websocket.MessageText, b) != nil {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if list, err = s.sandboxes(ctx); err != nil {
			if ctx.Err() == nil {
				slog.Warn("events stream: listing sandboxes failed", "err", err)
				c.Close(websocket.StatusInternalError, "listing sandboxes failed")
			}
			return
		}
	}
}
