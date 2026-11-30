package statements

import (
	"context"
)

// RunScheduler performs one recent run, then waits SyncInterval after each
// completed run. Runs never overlap, even when retries and several accounts make
// a run longer than the interval. Cancellation stops both work and the wait.
func (s *Service) RunScheduler(ctx context.Context) error {
	for {
		err := s.RunRecent(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil && s.logger != nil {
			s.logger.Error("recent statement synchronization failed", "error", err)
		}
		if err := s.clock.Sleep(ctx, s.syncInterval); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return operationError("scheduler wait", err)
		}
	}
}
