package statements

import (
	"fmt"
	"sort"
	"time"

	"monobot/internal/monobank"
)

const (
	// MaxStatementWindow is the user-confirmed 31-day month plus one-hour allowance.
	MaxStatementWindow = 31*24*time.Hour + time.Hour
	// MaxStatementWindowSeconds is the maximum width of one half-open API request.
	MaxStatementWindowSeconds = int64(MaxStatementWindow / time.Second)
)

// Range is a half-open Unix-second interval [FromUnix, ToUnix).
type Range struct {
	FromUnix int64
	ToUnix   int64
}

// Plan describes the uncovered gaps and API-sized windows for a requested range.
type Plan struct {
	Requested Range
	Missing   []Range
	Windows   []Range
}

// Progress describes committed and remaining work. Slices are snapshots and are
// not modified after a callback returns.
type Progress struct {
	Plan
	CompletedWindows int
}

// RemainingWindows returns the number of windows not yet committed.
func (p Progress) RemainingWindows() int {
	remaining := len(p.Windows) - p.CompletedWindows
	if remaining < 0 {
		return 0
	}
	return remaining
}

// MinimumRemainingDelay returns the lower bound imposed by statement request
// spacing alone. The first remaining request has no additional delay. Limiter
// contention, retries, Retry-After, latency, and other API calls can increase it.
func (p Progress) MinimumRemainingDelay() time.Duration {
	remaining := p.RemainingWindows()
	if remaining <= 1 {
		return 0
	}
	return time.Duration(remaining-1) * monobank.RequestInterval
}

// Complete reports whether every planned window has been committed. It does not
// report whether a later failure made a larger caller's operation incomplete.
func (p Progress) Complete() bool {
	return p.RemainingWindows() == 0
}

// PlanRange subtracts all covered ranges from requested and splits only the
// missing gaps into maximum-size API windows. Covered ranges may be unsorted,
// overlapping, adjacent, or extend beyond requested.
func PlanRange(requested Range, covered []Range) (Plan, error) {
	if requested.FromUnix >= requested.ToUnix {
		return Plan{}, fmt.Errorf("statement range must satisfy from < to")
	}

	plan := Plan{Requested: requested}
	normalized := append([]Range(nil), covered...)
	for _, current := range normalized {
		if current.FromUnix >= current.ToUnix {
			return Plan{}, fmt.Errorf("covered statement range must satisfy from < to")
		}
	}
	sort.Slice(normalized, func(i, j int) bool {
		if normalized[i].FromUnix == normalized[j].FromUnix {
			return normalized[i].ToUnix < normalized[j].ToUnix
		}
		return normalized[i].FromUnix < normalized[j].FromUnix
	})

	cursor := requested.FromUnix
	for _, current := range normalized {
		if current.ToUnix <= cursor {
			continue
		}
		if current.FromUnix >= requested.ToUnix {
			break
		}

		start := max(current.FromUnix, requested.FromUnix)
		end := min(current.ToUnix, requested.ToUnix)
		if start > cursor {
			plan.Missing = append(plan.Missing, Range{FromUnix: cursor, ToUnix: start})
		}
		if end > cursor {
			cursor = end
		}
		if cursor >= requested.ToUnix {
			break
		}
	}
	if cursor < requested.ToUnix {
		plan.Missing = append(plan.Missing, Range{FromUnix: cursor, ToUnix: requested.ToUnix})
	}

	for _, gap := range plan.Missing {
		for from := gap.FromUnix; from < gap.ToUnix; {
			to := gap.ToUnix
			// Unsigned subtraction gives the exact positive width even when a
			// valid range crosses the signed Unix-second boundary.
			if uint64(gap.ToUnix)-uint64(from) > uint64(MaxStatementWindowSeconds) {
				to = from + MaxStatementWindowSeconds
			}
			plan.Windows = append(plan.Windows, Range{FromUnix: from, ToUnix: to})
			from = to
		}
	}
	return plan, nil
}
