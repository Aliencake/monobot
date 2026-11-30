package statements

import (
	"context"
	"errors"
)

type accountKind uint8

const (
	accountRecent accountKind = iota
	accountBackfill
)

type accountJob struct {
	kind      accountKind
	requested Range
	done      chan struct{}
	result    Progress
	err       error
}

type accountState struct {
	active  *accountJob
	changed chan struct{}
}

func (s *Service) runAccount(
	ctx context.Context,
	accountID string,
	kind accountKind,
	requested Range,
	report func(Progress),
	run func() (Progress, error),
) (Progress, error) {
	for {
		if err := ctx.Err(); err != nil {
			return Progress{}, operationError("check cancellation", err)
		}

		s.accountsMu.Lock()
		state := s.accounts[accountID]
		if state == nil {
			state = &accountState{changed: make(chan struct{})}
			s.accounts[accountID] = state
		}
		if active := state.active; active != nil {
			if kind == accountBackfill && active.kind == accountBackfill && contains(active.requested, requested) {
				done := active.done
				s.accountsMu.Unlock()
				select {
				case <-ctx.Done():
					return Progress{}, operationError("wait for account synchronization", ctx.Err())
				case <-done:
					notify(report, active.result)
					return active.result, active.err
				}
			}
			changed := state.changed
			s.accountsMu.Unlock()
			select {
			case <-ctx.Done():
				return Progress{}, operationError("wait for account synchronization", ctx.Err())
			case <-changed:
				continue
			}
		}

		job := &accountJob{kind: kind, requested: requested, done: make(chan struct{})}
		state.active = job
		s.accountsMu.Unlock()

		result, err := s.trackAccountRun(ctx, accountID, run)

		s.accountsMu.Lock()
		job.result = result
		job.err = err
		state.active = nil
		close(job.done)
		close(state.changed)
		state.changed = make(chan struct{})
		s.accountsMu.Unlock()
		return result, err
	}
}

func contains(outer, inner Range) bool {
	return outer.FromUnix <= inner.FromUnix && inner.ToUnix <= outer.ToUnix
}

func (s *Service) trackAccountRun(
	ctx context.Context,
	accountID string,
	run func() (Progress, error),
) (result Progress, err error) {
	defer func() {
		if err != nil {
			if ctx.Err() == nil {
				status := "statement synchronization failed"
				switch {
				case errors.Is(err, context.Canceled):
					status = "statement synchronization canceled"
				case errors.Is(err, context.DeadlineExceeded):
					status = "statement synchronization timed out"
				}
				if recordErr := s.store.RecordSyncFailure(ctx, accountID, status); recordErr != nil {
					err = errors.Join(err, operationError("record synchronization failure", recordErr))
				}
			}
			return
		}
		if successErr := s.store.RecordSyncSuccess(ctx, accountID, s.clock.Now().Unix()); successErr != nil {
			err = operationError("record synchronization success", successErr)
		}
	}()
	return run()
}
