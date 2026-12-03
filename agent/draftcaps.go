package agent

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ethereum/go-ethereum/common"
)

// Draft caps bound the paid model calls made by DraftIntent. CheckRunCaps only
// counts tasks that reached running, so without these a signed-in owner (or a
// swarm of fresh keys) could create drafts, each one a model call and a row,
// as fast as the request limiter allows.
var (
	// ErrDraftsDaily means the owner created the maximum number of drafts in the last 24 h.
	ErrDraftsDaily = errors.New("agent: this owner already created the maximum number of drafts in the last 24 hours; try again later")
	// ErrDraftsGlobal means the service reached its daily draft limit.
	ErrDraftsGlobal = errors.New("agent: the service reached its daily limit of drafts; try again later")
)

// Default draft caps (rolling 24 h).
const (
	DefaultDraftsPerOwnerDay = 30
	DefaultDraftsGlobalDay   = 500
)

// DraftLimits are the rolling-24h draft caps; a zero field means the default.
type DraftLimits struct {
	PerOwnerDay int
	GlobalDay   int
}

// SetDraftLimits replaces the draft caps of s (Deps.DraftLimits sets them at
// construction; zero fields mean the defaults).
func (s *Service) SetDraftLimits(l DraftLimits) {
	s.limMu.Lock()
	defer s.limMu.Unlock()
	s.draftLim = l
}

func (s *Service) draftLimits() DraftLimits {
	s.limMu.Lock()
	c := s.draftLim
	s.limMu.Unlock()
	l := DraftLimits{PerOwnerDay: DefaultDraftsPerOwnerDay, GlobalDay: DefaultDraftsGlobalDay}
	if c.PerOwnerDay > 0 {
		l.PerOwnerDay = c.PerOwnerDay
	}
	if c.GlobalDay > 0 {
		l.GlobalDay = c.GlobalDay
	}
	return l
}

type draftCounter interface {
	CountDraftsSince(ctx context.Context, owner common.Address, since time.Time) (int, error)
	CountDraftsSinceAll(ctx context.Context, since time.Time) (int, error)
}

// CheckDraftCaps reports whether owner may create another draft now:
// ErrDraftsDaily (per owner) or ErrDraftsGlobal. Every draft is a row in
// agent_tasks, counted by created_at against the service clock. The check is
// not atomic with the insert: concurrent requests can overshoot by at most the
// number the HTTP per-minute bucket lets through.
func (s *Service) CheckDraftCaps(ctx context.Context, owner common.Address) error {
	dc, ok := s.d.Tasks.(draftCounter)
	if !ok {
		return errors.New("agent: task store cannot count drafts")
	}
	lim := s.draftLimits()
	since := s.d.Now().Add(-24 * time.Hour)
	n, err := dc.CountDraftsSince(ctx, owner, since)
	if err != nil {
		return err
	}
	if n >= lim.PerOwnerDay {
		return ErrDraftsDaily
	}
	all, err := dc.CountDraftsSinceAll(ctx, since)
	if err != nil {
		return err
	}
	if all >= lim.GlobalDay {
		return ErrDraftsGlobal
	}
	return nil
}

// CountDraftsSince counts the owner's tasks created at or after since (every
// task starts as a draft).
func (s *Store) CountDraftsSince(ctx context.Context, owner common.Address, since time.Time) (int, error) {
	var n int
	if err := s.db.Pool().QueryRow(ctx, `SELECT count(*) FROM agent_tasks WHERE owner = $1 AND created_at >= $2`,
		owner.Bytes(), since).Scan(&n); err != nil {
		return 0, fmt.Errorf("agent: count drafts: %w", err)
	}
	return n, nil
}

// CountDraftsSinceAll counts all tasks created at or after since.
func (s *Store) CountDraftsSinceAll(ctx context.Context, since time.Time) (int, error) {
	var n int
	if err := s.db.Pool().QueryRow(ctx, `SELECT count(*) FROM agent_tasks WHERE created_at >= $1`, since).Scan(&n); err != nil {
		return 0, fmt.Errorf("agent: count drafts: %w", err)
	}
	return n, nil
}
