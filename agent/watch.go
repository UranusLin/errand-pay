package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/store"
)

// Failure texts the watcher writes.
const (
	failSessionMismatch = "the task was created on chain with a different session key than the one stored; create a new task"
	failClosedOnChain   = "the owner closed the task on chain"
	failNotSigned       = "the task expired before it was signed on chain"
	failOwnerCancelled  = "cancelled by the owner"
	// onChainOpenSuffix ends the failure of a task the watcher fails before it
	// runs: that only happens once its createTask was seen, so the on-chain
	// task exists and holds the budget.
	onChainOpenSuffix = " The task exists on chain: close it to reclaim its budget."
)

// EventChainTaskOpen is the status step event written once on a task that
// ended here without running while its on-chain task was created (and is
// open): the owner must close it to reclaim the budget.
const EventChainTaskOpen = "chain_task_open"

// Texts of the chain_task_open step, by the task's final status. A task that
// never ran can only be failed by the watcher itself (FailUnstarted), which
// happens because its createTask was seen, never before it: failed tasks
// already say why they did not start and are not noted again.
var chainTaskOpenText = map[Status]string{
	StatusCancelled: "This task was created on chain after it was cancelled here. Close the task to reclaim its budget.",
	StatusExpired:   "This task was created on chain after it expired here. Close the task to reclaim its budget.",
}

// strandedLookback bounds the resync's search for ended tasks whose on-chain
// task appeared later (task expiry is at most 2 h; createTask after expiry
// cannot succeed).
const strandedLookback = 24 * time.Hour

// noteChainTaskOpen writes the chain_task_open step (once) when task ended
// without running and its on-chain task exists and is open. No on-chain action.
func (s *Service) noteChainTaskOpen(ctx context.Context, task Task) {
	text, ok := chainTaskOpenText[task.Status]
	if !ok || task.RunStartedAt != nil || task.ChainTaskID == nil {
		return
	}
	onchain, err := s.r.d.Vault.Task(ctx, task.Vault, *task.ChainTaskID)
	if err != nil || onchain.SessionKey == (common.Address{}) || onchain.Closed {
		return // not readable now (the resync retries), not created, or already closed
	}
	if _, err := s.r.d.Store.AppendStatusOnce(ctx, task.ID, EventChainTaskOpen,
		stepStatus{Event: EventChainTaskOpen, Message: text, ChainTaskOpen: true}); err != nil {
		s.d.Log.Error("agent: note open chain task", "task", task.ID, "err", err)
	}
}

// Watch drives runs from indexer events until ctx ends: TaskCreated starts a
// run, ApprovalResolved wakes a parked run, TaskClosed/TaskRevoked stop a run
// (status cancelled, key wiped). It reconciles with the database and the chain
// on start, whenever its subscription is closed (it then resubscribes) and every
// Timing.ResyncEvery, so events missed while not listening are still acted on.
func (s *Service) Watch(ctx context.Context) error {
	if s.r == nil {
		return ErrRunnerDisabled
	}
	if s.r.d.Events == nil {
		return errors.New("agent: Watch needs RunnerDeps.Events")
	}
	tick := time.NewTicker(s.r.tm.ResyncEvery)
	defer tick.Stop()
	for {
		ch, unsub := s.r.d.Events.Subscribe() // subscribe first, then resync: no gap
		s.safely("resync", func() { s.resync(ctx) })
	recv:
		for {
			select {
			case <-ctx.Done():
				unsub()
				return ctx.Err()
			case <-tick.C:
				s.safely("resync", func() { s.resync(ctx) })
			case ev, ok := <-ch:
				if !ok {
					break recv // dropped by the indexer (slow consumer): resubscribe and resync
				}
				s.safely("event "+ev.Name, func() { s.handleEvent(ctx, ev) })
			}
		}
		unsub()
	}
}

// safely runs f, logging (not propagating) a panic so one bad event or
// resync cannot stop the watcher.
func (s *Service) safely(what string, f func()) {
	defer func() {
		if p := recover(); p != nil {
			s.d.Log.Error("agent watcher panicked", "in", clip(what, 60), "panicType", fmt.Sprintf("%T", p), "stack", sanitizeStack(debug.Stack()))
		}
	}()
	f()
}

// Resume starts a goroutine for every task left running or waiting_approval
// (call it at startup; Watch also does this on every resync).
func (s *Service) Resume(ctx context.Context) error {
	if s.r == nil {
		return ErrRunnerDisabled
	}
	tasks, err := s.r.d.Store.TasksInStatus(ctx, StatusRunning, StatusWaitingApproval)
	if err != nil {
		return err
	}
	for _, t := range tasks {
		if err := s.Start(ctx, t.ID); err != nil && !errors.Is(err, ErrNotRunnable) {
			s.d.Log.Error("agent: resume run", "task", t.ID, "err", err)
		}
	}
	return nil
}

// Cancel stops the owner's run and marks the task cancelled (session key
// wiped). It does not touch the chain: the owner closes or revokes the
// on-chain task from the dashboard. Another owner's task is ErrNotFound; a
// task already finished is ErrBadTransition.
func (s *Service) Cancel(ctx context.Context, owner common.Address, taskID uuid.UUID) error {
	if s.r == nil {
		return ErrRunnerDisabled
	}
	task, err := s.r.d.Store.TaskByID(ctx, owner, taskID)
	if err != nil {
		return err
	}
	if task.Status.Terminal() {
		return ErrBadTransition
	}
	s.stopRun(taskID, errStopOwner)
	return s.r.d.Store.SetStatus(ctx, taskID, StatusCancelled, failOwnerCancelled)
}

func (s *Service) handleEvent(ctx context.Context, ev store.Event) {
	if ev.Vault == nil {
		return
	}
	switch ev.Name {
	case "TaskCreated":
		var p struct {
			TaskID     common.Hash    `json:"taskId"`
			SessionKey common.Address `json:"sessionKey"`
		}
		if json.Unmarshal(ev.Payload, &p) != nil {
			return
		}
		task, ok := s.taskOf(ctx, *ev.Vault, p.TaskID)
		switch {
		case ok && task.Status == StatusAwaitingSignature:
			s.beginRun(ctx, task, p.SessionKey)
		case ok && task.Status.Terminal():
			s.noteChainTaskOpen(ctx, task)
		}
	case "ApprovalResolved":
		var p struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(ev.Payload, &p) != nil {
			return
		}
		id, err := strconv.ParseUint(p.ID, 10, 64)
		if err != nil {
			return
		}
		s.r.mu.Lock()
		h := s.r.parked[approvalKey{*ev.Vault, id}]
		s.r.mu.Unlock()
		if h != nil {
			select {
			case h.wake <- struct{}{}:
			default:
			}
		}
	case "TaskClosed", "TaskRevoked":
		var p struct {
			TaskID common.Hash `json:"taskId"`
		}
		if json.Unmarshal(ev.Payload, &p) != nil {
			return
		}
		if task, ok := s.taskOf(ctx, *ev.Vault, p.TaskID); ok && !task.Status.Terminal() {
			s.closeOnChain(ctx, task)
		}
	}
}

// taskOf finds our task for an on-chain task id, only if it belongs to vault
// (task ids are chosen by us, but an event from another vault must never drive
// someone else's task).
func (s *Service) taskOf(ctx context.Context, vault common.Address, chainTask common.Hash) (Task, bool) {
	task, err := s.r.d.Store.TaskByChainID(ctx, chainTask)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			s.d.Log.Error("agent: task lookup", "err", err)
		}
		return Task{}, false
	}
	if task.Vault != vault {
		s.d.Log.Warn("agent: event for a task id from a foreign vault ignored", "task", task.ID)
		return Task{}, false
	}
	return task, true
}

func (s *Service) closeOnChain(ctx context.Context, task Task) {
	s.stopRun(task.ID, errStopChain)
	if err := s.r.d.Store.SetStatus(ctx, task.ID, StatusCancelled, failClosedOnChain); err != nil && !errors.Is(err, ErrBadTransition) {
		s.d.Log.Error("agent: cancel closed task", "task", task.ID, "err", err)
	}
}

// beginRun moves a signed task to running (only with the session key the
// chain confirmed) and starts it.
func (s *Service) beginRun(ctx context.Context, task Task, sessionKey common.Address) {
	if task.ChainTaskID == nil {
		return
	}
	// Check-then-mark is serialised in this process, so concurrent starts
	// cannot overshoot the run caps here; across processes the bound is one
	// extra run per process (errand serve holds an instance lock, so one).
	s.r.startMu.Lock()
	defer s.r.startMu.Unlock()
	if err := s.CheckRunCaps(ctx, task.Owner); err != nil {
		if errors.Is(err, ErrRunsHourly) || errors.Is(err, ErrRunsDaily) {
			if e := s.r.d.Store.FailUnstarted(ctx, task.ID, "not started: "+err.Error()+"."+onChainOpenSuffix); e != nil && !errors.Is(e, ErrBadTransition) {
				s.d.Log.Error("agent: fail capped task", "task", task.ID, "err", e)
			}
			return
		}
		s.d.Log.Error("agent: run caps", "err", err)
		return
	}
	err := s.r.d.Store.MarkRunning(ctx, task.ID, *task.ChainTaskID, sessionKey)
	switch {
	case errors.Is(err, ErrSessionMismatch):
		if e := s.r.d.Store.FailUnstarted(ctx, task.ID, failSessionMismatch+"."+onChainOpenSuffix); e != nil && !errors.Is(e, ErrBadTransition) {
			s.d.Log.Error("agent: fail mismatched task", "task", task.ID, "err", e)
		}
		return
	case errors.Is(err, ErrNoSessionKey):
		_ = s.r.d.Store.FailUnstarted(ctx, task.ID, "the task's session key is gone; create a new task."+onChainOpenSuffix)
		return
	case err != nil && !errors.Is(err, ErrBadTransition):
		s.d.Log.Error("agent: mark running", "task", task.ID, "err", err)
		return
	}
	if err := s.Start(ctx, task.ID); err != nil && !errors.Is(err, ErrNotRunnable) {
		s.d.Log.Error("agent: start run", "task", task.ID, "err", err)
	}
}

// resync reconciles live tasks with chain state: signed tasks whose
// TaskCreated we missed start, unsigned ones past expiry expire, closed ones
// are cancelled, and running ones without a goroutine resume (a parked run
// reads its approval from chain, so a resolution while we were down is seen).
func (s *Service) resync(ctx context.Context) {
	tasks, err := s.r.d.Store.TasksInStatus(ctx, StatusAwaitingSignature, StatusRunning, StatusWaitingApproval)
	if err != nil {
		if ctx.Err() == nil {
			s.d.Log.Error("agent: resync", "err", err)
		}
		return
	}
	now := s.d.Now()
	defer s.resyncStranded(ctx, now)
	for _, t := range tasks {
		if ctx.Err() != nil {
			return
		}
		if t.ChainTaskID == nil {
			continue
		}
		onchain, err := s.r.d.Vault.Task(ctx, t.Vault, *t.ChainTaskID)
		if err != nil {
			continue // chain unreachable: try again next resync
		}
		created := onchain.SessionKey != (common.Address{})
		switch {
		case created && onchain.Closed:
			s.closeOnChain(ctx, t)
		case t.Status == StatusAwaitingSignature && created:
			s.beginRun(ctx, t, onchain.SessionKey)
		case t.Status == StatusAwaitingSignature:
			if t.ExpiresAt != nil && !now.Before(*t.ExpiresAt) {
				if err := s.r.d.Store.SetStatus(ctx, t.ID, StatusExpired, failNotSigned); err != nil && !errors.Is(err, ErrBadTransition) {
					s.d.Log.Error("agent: expire unsigned task", "task", t.ID, "err", err)
				}
			}
		default:
			if err := s.Start(ctx, t.ID); err != nil && !errors.Is(err, ErrNotRunnable) {
				s.d.Log.Error("agent: resume run", "task", t.ID, "err", err)
			}
		}
	}
}

// resyncStranded catches TaskCreated events missed for tasks that ended
// without running (see noteChainTaskOpen).
func (s *Service) resyncStranded(ctx context.Context, now time.Time) {
	if ctx.Err() != nil {
		return
	}
	tasks, err := s.r.d.Store.UnstartedEndedTasks(ctx, now.Add(-strandedLookback))
	if err != nil {
		if ctx.Err() == nil {
			s.d.Log.Error("agent: resync ended tasks", "err", err)
		}
		return
	}
	for _, t := range tasks {
		if ctx.Err() != nil {
			return
		}
		s.noteChainTaskOpen(ctx, t)
	}
}
