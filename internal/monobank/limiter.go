package monobank

import (
	"context"
	"errors"
	"time"

	"golang.org/x/time/rate"
)

// RequestInterval is the minimum spacing between request start times.
const RequestInterval = time.Minute

// Limiter serializes permission to start outbound API requests.
type Limiter interface {
	Wait(context.Context) error
}

type rateLimiter struct {
	clock   Clock
	limiter *rate.Limiter
}

// NewRateLimiter constructs the production no-burst, one-request-per-minute
// limiter. A nil clock uses the system clock.
func NewRateLimiter(clock Clock) Limiter {
	if clock == nil {
		clock = systemClock{}
	}
	return &rateLimiter{
		clock:   clock,
		limiter: rate.NewLimiter(rate.Every(RequestInterval), 1),
	}
}

func (l *rateLimiter) Wait(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	// ReserveN/DelayFrom use the injected clock explicitly. rate.WaitN would use
	// the process wall clock and make deterministic local verification impossible.
	reservation := l.limiter.ReserveN(l.clock.Now(), 1)
	if !reservation.OK() {
		return errors.New("monobank rate limiter rejected a request")
	}
	delay := reservation.DelayFrom(l.clock.Now())
	if delay <= 0 {
		return nil
	}
	// x/time/rate converts through float64 seconds and truncates to a Duration.
	// Add the lost nanosecond so rounding can never start a request early.
	delay++
	if err := l.clock.Sleep(ctx, delay); err != nil {
		reservation.CancelAt(l.clock.Now())
		return err
	}
	return nil
}
