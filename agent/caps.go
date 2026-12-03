package agent

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ethereum/go-ethereum/common"
)

// Limits are the per-run and per-owner caps. The zero value of a field means
// the default below.
type Limits struct {
	MaxTurns        int           // model calls per run (25)
	MaxToolCalls    int           // executed tool calls per run (40)
	MaxInputTokens  int           // summed input tokens per run (200,000)
	MaxOutputTokens int           // summed output tokens per run, thinking included (60,000)
	MaxActive       time.Duration // active wall clock per run, parked time excluded (10 min)
	MaxSearches     int           // search_flights calls per run (6)
	MaxPayments     int           // successful payments per run (1)
	RunsPerHour     int           // runs started per owner per hour (5)
	RunsPerDay      int           // runs started globally per 24 h (config AgentMaxRunsPerDay, default 200)
}

// DefaultLimits are the caps from the plan's global constraints.
var DefaultLimits = Limits{
	MaxTurns: 25, MaxToolCalls: 40, MaxInputTokens: 200_000, MaxOutputTokens: 60_000,
	MaxActive: 10 * time.Minute, MaxSearches: 6, MaxPayments: 1, RunsPerHour: 5, RunsPerDay: 200,
}

func (l Limits) withDefaults() Limits {
	d := DefaultLimits
	if l.MaxTurns > 0 {
		d.MaxTurns = l.MaxTurns
	}
	if l.MaxToolCalls > 0 {
		d.MaxToolCalls = l.MaxToolCalls
	}
	if l.MaxInputTokens > 0 {
		d.MaxInputTokens = l.MaxInputTokens
	}
	if l.MaxOutputTokens > 0 {
		d.MaxOutputTokens = l.MaxOutputTokens
	}
	if l.MaxActive > 0 {
		d.MaxActive = l.MaxActive
	}
	if l.MaxSearches > 0 {
		d.MaxSearches = l.MaxSearches
	}
	if l.MaxPayments > 0 {
		d.MaxPayments = l.MaxPayments
	}
	if l.RunsPerHour > 0 {
		d.RunsPerHour = l.RunsPerHour
	}
	if l.RunsPerDay > 0 {
		d.RunsPerDay = l.RunsPerDay
	}
	return d
}

// Run-start caps, for the HTTP layer (Task 7 maps both to 429). CheckRunCaps
// returns ErrRunsHourly wrapped in an error whose text names the configured
// limit; match it with errors.Is.
var (
	ErrRunsHourly = errors.New("agent: this owner reached the hourly limit of agent runs; try again later")
	ErrRunsDaily  = errors.New("agent: the service reached its daily limit of agent runs; try again tomorrow")
	// ErrRunnerDisabled means the Service was built without RunnerDeps.
	ErrRunnerDisabled = errors.New("agent: the runner is not configured")
)

// CheckRunCaps reports whether owner may start another run now:
// ErrRunsHourly (per owner) or ErrRunsDaily (global). A run counts from the
// moment its task reaches running.
func (s *Service) CheckRunCaps(ctx context.Context, owner common.Address) error {
	if s.r == nil {
		return ErrRunnerDisabled
	}
	now := s.d.Now()
	n, err := s.r.d.Store.CountRunsSince(ctx, owner, now.Add(-time.Hour))
	if err != nil {
		return err
	}
	if n >= s.r.lim.RunsPerHour {
		return runsHourlyError(s.r.lim.RunsPerHour)
	}
	all, err := s.r.d.Store.CountRunsSinceAll(ctx, now.Add(-24*time.Hour))
	if err != nil {
		return err
	}
	if all >= s.r.lim.RunsPerDay {
		return ErrRunsDaily
	}
	return nil
}

// runsHourlyError is ErrRunsHourly with the configured limit in its text
// (the watcher writes the text into an unstarted task's failure).
type runsHourlyError int

func (e runsHourlyError) Error() string {
	runs := "agent runs"
	if e == 1 {
		runs = "agent run"
	}
	return fmt.Sprintf("agent: this owner already started %d %s in the last hour; try again later", int(e), runs)
}

func (e runsHourlyError) Is(target error) bool { return target == ErrRunsHourly }

// capError ends a run: the message names the cap for the owner.
type capError struct{ msg string }

func (e *capError) Error() string { return e.msg }

func capErr(format string, args ...any) error { return &capError{msg: fmt.Sprintf(format, args...)} }

// counters are the run's cap counters, rebuilt from steps on resume.
type counters struct {
	Turns        int
	ToolCalls    int
	InputTokens  int
	OutputTokens int
	Searches     int
	ActiveMs     int64
}

// beforeTurn checks the caps that must hold before another model call.
func (c counters) beforeTurn(l Limits) error {
	switch {
	case c.Turns >= l.MaxTurns:
		return capErr("stopped: the run reached its limit of %d model turns", l.MaxTurns)
	case c.InputTokens >= l.MaxInputTokens:
		return capErr("stopped: the run reached its limit of %d input tokens", l.MaxInputTokens)
	case c.OutputTokens >= l.MaxOutputTokens:
		return capErr("stopped: the run reached its limit of %d output tokens", l.MaxOutputTokens)
	case time.Duration(c.ActiveMs)*time.Millisecond >= l.MaxActive:
		return capErr("stopped: the run reached its limit of %s of active time", l.MaxActive)
	}
	return nil
}

// afterResponse checks the token caps once a response's usage is added; a
// response that crosses a cap is not acted on.
func (c counters) afterResponse(l Limits) error {
	switch {
	case c.InputTokens > l.MaxInputTokens:
		return capErr("stopped: the run exceeded its limit of %d input tokens", l.MaxInputTokens)
	case c.OutputTokens > l.MaxOutputTokens:
		return capErr("stopped: the run exceeded its limit of %d output tokens", l.MaxOutputTokens)
	}
	return nil
}

// beforeTool checks the caps that must hold before executing a tool call.
func (c counters) beforeTool(l Limits) error {
	if c.ToolCalls >= l.MaxToolCalls {
		return capErr("stopped: the run reached its limit of %d tool calls", l.MaxToolCalls)
	}
	if time.Duration(c.ActiveMs)*time.Millisecond >= l.MaxActive {
		return capErr("stopped: the run reached its limit of %s of active time", l.MaxActive)
	}
	return nil
}

// Grace: once a payment is in flight or made, a cap hit does not end the run
// at once; it may go on this much further to conclude (order_status,
// check_budget, finish only).
const (
	graceTurns        = 8
	graceToolCalls    = 10
	graceOutputTokens = 20_000
	graceInputTokens  = 100_000 // not in the ruling's list; without it an input cap would end a paid run at once
	graceActive       = 5 * time.Minute
	// maxOverSearches is how many over-cap search_flights calls (after the
	// first, which only gets search_limit) end the run.
	maxOverSearches = 3
)

func (l Limits) withGrace() Limits {
	l.MaxTurns += graceTurns
	l.MaxToolCalls += graceToolCalls
	l.MaxOutputTokens += graceOutputTokens
	l.MaxInputTokens += graceInputTokens
	l.MaxActive += graceActive
	return l
}

// overBase reports whether any run counter is at or past the base caps.
func (c counters) overBase(l Limits) bool {
	return c.beforeTurn(l) != nil || c.beforeTool(l) != nil || c.afterResponse(l) != nil
}

// hasPayment reports whether a payment is in flight or made.
func (rn *run) hasPayment() bool { return rn.st.paid != nil || rn.st.unresolvedQuote() != "" }

// limits are the caps in force: the base caps, plus grace once a payment exists.
func (rn *run) limits() Limits {
	if rn.hasPayment() {
		return rn.s.r.lim.withGrace()
	}
	return rn.s.r.lim
}

// inGrace reports whether the run is past its base caps but kept alive by a payment.
func (rn *run) inGrace() bool { return rn.hasPayment() && rn.st.c.overBase(rn.s.r.lim) }

// capCheck runs a counters check against the caps in force; a hit names the
// cap and, when a payment exists, the payment to follow up.
func (rn *run) capCheck(check func(counters, Limits) error) error {
	return rn.capEnd(check(rn.st.c, rn.limits()))
}

// capEnd is the single exit for every run-ending cap: when a payment exists
// the failure states it (paymentNote's contract), after the grace remark if
// the grace was in force.
func (rn *run) capEnd(err error) error {
	var ce *capError
	if err == nil || !errors.As(err, &ce) || !rn.hasPayment() {
		return err
	}
	msg := ce.msg
	if rn.st.c.overBase(rn.s.r.lim) {
		msg += " (including the grace allowed to conclude after a payment)"
	}
	return &capError{msg: msg + rn.paymentNote()}
}
