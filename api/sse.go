package api

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/UranusLin/errand-pay/core/store"
)

const (
	replayPage   = 500
	writeTimeout = 30 * time.Second
)

// posAfter reports whether a is strictly after b.
func posAfter(a, b store.EventPos) bool {
	return a.Block > b.Block || (a.Block == b.Block && a.LogIndex > b.LogIndex)
}

// handleStream is GET /v1/stream (Server-Sent Events).
//
// The indexer's per-subscriber channel is the fan-out: a slow client only ever
// stalls its own goroutine, and if its channel overflows the indexer closes it.
// One loop serves connect and resync: subscribe, replay from the DB after the
// last delivered position, then go live dropping anything not newer than that.
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	v, ok := s.ownerVault(w, r)
	if !ok {
		return
	}
	var last store.EventPos
	haveLast := false
	if id := r.Header.Get("Last-Event-ID"); id != "" {
		p, ok := parseEventID(id)
		if !ok {
			badRequest(w, r, "Last-Event-ID must look like <block>:<logIndex>")
			return
		}
		last, haveLast = p, true
	}
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	write := func(format string, a ...any) error {
		_ = rc.SetWriteDeadline(time.Now().Add(writeTimeout)) // per write: the server has no stream-wide deadline
		if _, err := fmt.Fprintf(w, format, a...); err != nil {
			return err
		}
		return rc.Flush()
	}
	if err := write(": connected\n\n"); err != nil {
		return
	}
	ctx := r.Context()
	for {
		ch, unsub := s.events.Subscribe()
		if !haveLast {
			// No resume point: start live. Anything committed before this
			// cursor read is history the client fetches from /v1/events.
			cur, ok, err := s.store.IndexCursor(ctx)
			if err != nil {
				unsub()
				s.log.ErrorContext(ctx, "stream cursor", "request_id", requestID(ctx), "err", err)
				return
			}
			if ok {
				last = store.EventPos{Block: uint64(cur), LogIndex: math.MaxUint32}
			}
			haveLast = true
		}
		var err error
		last, err = s.replay(ctx, v.Address, last, write)
		if err != nil {
			unsub()
			s.log.WarnContext(ctx, "stream replay ended", "request_id", requestID(ctx), "err", err)
			return
		}
		var resync bool
		last, resync = s.live(ctx, v.Address, last, ch, write)
		unsub()
		if !resync {
			return
		}
	}
}

type writeFunc func(format string, a ...any) error

func writeEvent(write writeFunc, e store.Event) error {
	data, err := marshalEvent(e)
	if err != nil {
		return err
	}
	return write("id: %s\nevent: %s\ndata: %s\n\n", eventID(e.Pos()), e.Name, data)
}

// replay sends stored events after position last in pages and returns the new position.
func (s *Server) replay(ctx context.Context, vault common.Address, last store.EventPos, write writeFunc) (store.EventPos, error) {
	for {
		evs, err := s.store.ListEvents(ctx, vault, last, replayPage)
		if err != nil {
			return last, err
		}
		for _, e := range evs {
			if err := writeEvent(write, e); err != nil {
				return last, err
			}
			last = e.Pos()
		}
		if len(evs) < replayPage {
			return last, nil
		}
	}
}

// live forwards subscriber events for vault newer than last. It returns
// resync=true when the indexer closed the channel (overflow), false when the
// client went away or a write failed.
func (s *Server) live(ctx context.Context, vault common.Address, last store.EventPos, ch <-chan store.Event, write writeFunc) (store.EventPos, bool) {
	tick := time.NewTicker(s.heartbeat)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return last, false
		case e, ok := <-ch:
			if !ok {
				return last, true
			}
			if e.Vault == nil || *e.Vault != vault || !posAfter(e.Pos(), last) {
				continue
			}
			if err := writeEvent(write, e); err != nil {
				return last, false
			}
			last = e.Pos()
		case <-tick.C:
			if err := write(": keepalive\n\n"); err != nil {
				return last, false
			}
		}
	}
}
