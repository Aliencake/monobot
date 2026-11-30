package statements

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"monobot/internal/monobank"
	"monobot/internal/storage"
)

// Client is the Monobank API surface used by synchronization.
type Client interface {
	ClientInfo(context.Context) (monobank.ClientInfo, error)
	Statement(context.Context, string, int64, int64) ([]monobank.StatementItem, error)
}

// Store is the durable account, statement, and coverage repository.
type Store interface {
	UpsertAccounts(context.Context, []storage.Account) error
	ListAccounts(context.Context) ([]storage.Account, error)
	EnsureRecentAnchor(context.Context, string, int64) error
	RecordSyncSuccess(context.Context, string, int64) error
	RecordSyncFailure(context.Context, string, string) error
	SaveStatementWindow(context.Context, []storage.StatementItem, storage.StatementRange) error
	CoveredRanges(context.Context, string) ([]storage.StatementRange, error)
}

// Options contains service dependencies. Production uses one Client instance so
// its limiter is shared by discovery, every statement window, and every retry.
type Options struct {
	Store                Store
	Client               Client
	Clock                monobank.Clock
	SyncInterval         time.Duration
	ValidateAccountCount func(int) error
	Logger               *slog.Logger
}

// Service computes range plans and serializes synchronization per account.
type Service struct {
	store                Store
	client               Client
	clock                monobank.Clock
	syncInterval         time.Duration
	validateAccountCount func(int) error
	logger               *slog.Logger

	recentMu     sync.Mutex
	recentActive *recentCall

	accountsMu sync.Mutex
	accounts   map[string]*accountState
}

// NewService validates synchronization dependencies without doing I/O.
func NewService(options Options) (*Service, error) {
	if options.Store == nil {
		return nil, fmt.Errorf("statement store is required")
	}
	if options.Client == nil {
		return nil, fmt.Errorf("statement client is required")
	}
	if options.SyncInterval <= 0 {
		return nil, fmt.Errorf("statement sync interval must be greater than zero")
	}
	clock := options.Clock
	if clock == nil {
		clock = systemClock{}
	}
	validateAccountCount := options.ValidateAccountCount
	if validateAccountCount == nil {
		validateAccountCount = func(int) error { return nil }
	}
	return &Service{
		store:                options.Store,
		client:               options.Client,
		clock:                clock,
		syncInterval:         options.SyncInterval,
		validateAccountCount: validateAccountCount,
		logger:               options.Logger,
		accounts:             make(map[string]*accountState),
	}, nil
}

// Plan calculates currently missing on-demand windows without changing sync
// state or recent_anchor. A subsequent Sync recalculates after account
// serialization, so committed concurrent work is never fetched again.
func (s *Service) Plan(ctx context.Context, accountID string, requested Range) (Plan, error) {
	if accountID == "" {
		return Plan{}, fmt.Errorf("statement account ID is required")
	}
	if requested.FromUnix >= requested.ToUnix {
		return Plan{}, fmt.Errorf("statement range must satisfy from < to")
	}
	return s.plan(ctx, accountID, requested)
}

func (s *Service) plan(ctx context.Context, accountID string, requested Range) (Plan, error) {
	covered, err := s.store.CoveredRanges(ctx, accountID)
	if err != nil {
		return Plan{}, operationError("load coverage", err)
	}
	ranges := make([]Range, 0, len(covered))
	for _, current := range covered {
		ranges = append(ranges, Range{FromUnix: current.FromUnix, ToUnix: current.ToUnix})
	}
	plan, err := PlanRange(requested, ranges)
	if err != nil {
		return Plan{}, operationError("normalize coverage", err)
	}
	return plan, nil
}

// Sync fills missing on-demand coverage. It never creates or moves
// recent_anchor. Concurrent contained requests join the active account job;
// partial or disjoint requests wait and then replan against committed coverage.
func (s *Service) Sync(ctx context.Context, accountID string, requested Range, report func(Progress)) (Progress, error) {
	if accountID == "" {
		return Progress{}, fmt.Errorf("statement account ID is required")
	}
	if requested.FromUnix >= requested.ToUnix {
		return Progress{}, fmt.Errorf("statement range must satisfy from < to")
	}
	return s.runAccount(ctx, accountID, accountBackfill, requested, report, func() (Progress, error) {
		return s.syncRequested(ctx, accountID, requested, report)
	})
}

func (s *Service) syncRequested(ctx context.Context, accountID string, requested Range, report func(Progress)) (Progress, error) {
	plan, err := s.plan(ctx, accountID, requested)
	if err != nil {
		return Progress{}, err
	}
	progress := Progress{Plan: plan}
	notify(report, progress)

	for _, window := range plan.Windows {
		if err := ctx.Err(); err != nil {
			return progress, operationError("check cancellation", err)
		}
		items, err := s.client.Statement(ctx, accountID, window.FromUnix, window.ToUnix)
		if err != nil {
			return progress, operationError("fetch statement window", err)
		}
		mapped, err := mapStatementItems(accountID, window, items)
		if err != nil {
			return progress, err
		}
		covered := storage.StatementRange{
			AccountID: accountID,
			FromUnix:  window.FromUnix,
			ToUnix:    window.ToUnix,
		}
		if err := s.store.SaveStatementWindow(ctx, mapped, covered); err != nil {
			return progress, operationError("save statement window", err)
		}
		progress.CompletedWindows++
		notify(report, progress)
	}
	return progress, nil
}

func mapStatementItems(accountID string, window Range, items []monobank.StatementItem) ([]storage.StatementItem, error) {
	mapped := make([]storage.StatementItem, 0, len(items))
	for _, item := range items {
		if item.ID == "" || item.TimeUnix < window.FromUnix || item.TimeUnix >= window.ToUnix {
			return nil, operationError("validate statement response", fmt.Errorf("statement item is malformed or outside its requested window"))
		}
		mapped = append(mapped, storage.StatementItem{
			AccountID:       accountID,
			StatementID:     item.ID,
			TimeUnix:        item.TimeUnix,
			Description:     item.Description,
			MCC:             item.MCC,
			OriginalMCC:     item.OriginalMCC,
			Hold:            item.Hold,
			Amount:          item.Amount,
			OperationAmount: item.OperationAmount,
			CurrencyCode:    item.CurrencyCode,
			CommissionRate:  item.CommissionRate,
			CashbackAmount:  item.CashbackAmount,
			Balance:         item.Balance,
			Comment:         item.Comment,
			ReceiptID:       item.ReceiptID,
			InvoiceID:       item.InvoiceID,
			CounterEdrpou:   item.CounterEdrpou,
			CounterIBAN:     item.CounterIBAN,
			CounterName:     item.CounterName,
		})
	}
	return mapped, nil
}

func notify(report func(Progress), progress Progress) {
	if report != nil {
		report(progress)
	}
}

// operationError keeps returned and logged text free of account identifiers and
// storage/API details while retaining cancellation and classification via Unwrap.
type operationErrorValue struct {
	operation string
	cause     error
}

func (e *operationErrorValue) Error() string {
	return "statement synchronization " + e.operation + " failed"
}

func (e *operationErrorValue) Unwrap() error {
	return e.cause
}

func operationError(operation string, cause error) error {
	return &operationErrorValue{operation: operation, cause: cause}
}

type systemClock struct{}

func (systemClock) Now() time.Time {
	return time.Now()
}

func (systemClock) Sleep(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
