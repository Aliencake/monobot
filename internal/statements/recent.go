package statements

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"

	"monobot/internal/monobank"
	"monobot/internal/storage"
)

type recentCall struct {
	done chan struct{}
	err  error
}

// RunRecent discovers current accounts and synchronizes [recent_anchor, now).
// Concurrent callers join the same discovery and account work. now is captured
// once and is also used to establish every missing initial anchor.
func (s *Service) RunRecent(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return operationError("check cancellation", err)
	}

	s.recentMu.Lock()
	if active := s.recentActive; active != nil {
		s.recentMu.Unlock()
		select {
		case <-ctx.Done():
			return operationError("wait for recent synchronization", ctx.Err())
		case <-active.done:
			return active.err
		}
	}
	active := &recentCall{done: make(chan struct{})}
	s.recentActive = active
	s.recentMu.Unlock()

	err := s.runRecent(ctx)

	s.recentMu.Lock()
	active.err = err
	s.recentActive = nil
	close(active.done)
	s.recentMu.Unlock()
	return err
}

func (s *Service) runRecent(ctx context.Context) error {
	nowUnix := s.clock.Now().Unix()
	accounts, err := s.discoverAccounts(ctx)
	if err != nil {
		return err
	}
	if err := s.validateAccountCount(len(accounts)); err != nil {
		return operationError("validate discovered account count", err)
	}
	if err := s.store.UpsertAccounts(ctx, accounts); err != nil {
		return operationError("store discovered accounts", err)
	}

	persisted, err := s.store.ListAccounts(ctx)
	if err != nil {
		return operationError("load account synchronization state", err)
	}
	states := make(map[string]storage.Account, len(persisted))
	for _, account := range persisted {
		states[account.ID] = account
	}

	var failures []error
	for _, discovered := range accounts {
		account, ok := states[discovered.ID]
		if !ok {
			failures = append(failures, operationError("load stored account", fmt.Errorf("discovered account was not persisted")))
			continue
		}
		_, err := s.runAccount(ctx, account.ID, accountRecent, Range{}, nil, func() (Progress, error) {
			return s.syncRecentAccount(ctx, account, nowUnix)
		})
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (s *Service) discoverAccounts(ctx context.Context) ([]storage.Account, error) {
	info, err := s.client.ClientInfo(ctx)
	if err != nil {
		return nil, operationError("discover accounts", err)
	}
	byID := make(map[string]storage.Account, len(info.Accounts))
	appendAccounts := func(accounts []monobank.Account) error {
		for _, account := range accounts {
			if account.ID == "" {
				return fmt.Errorf("discovered account ID is required")
			}
			var maskedPAN *string
			if len(account.MaskedPAN) > 0 {
				value := account.MaskedPAN[0]
				maskedPAN = &value
			}
			if existing, ok := byID[account.ID]; ok {
				if existing.IBAN == nil {
					existing.IBAN = account.IBAN
				}
				if existing.AccountType == "" {
					existing.AccountType = account.Type
				}
				if existing.CurrencyCode == 0 {
					existing.CurrencyCode = account.CurrencyCode
				}
				if existing.MaskedPAN == nil {
					existing.MaskedPAN = maskedPAN
				}
				byID[account.ID] = existing
				continue
			}
			byID[account.ID] = storage.Account{
				ID:           account.ID,
				IBAN:         account.IBAN,
				AccountType:  account.Type,
				CurrencyCode: account.CurrencyCode,
				MaskedPAN:    maskedPAN,
			}
		}
		return nil
	}
	if err := appendAccounts(info.Accounts); err != nil {
		return nil, operationError("validate discovered accounts", err)
	}
	for _, managed := range info.ManagedClients {
		if err := appendAccounts(managed.Accounts); err != nil {
			return nil, operationError("validate discovered accounts", err)
		}
	}

	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	accounts := make([]storage.Account, 0, len(ids))
	for _, id := range ids {
		accounts = append(accounts, byID[id])
	}
	return accounts, nil
}

func (s *Service) syncRecentAccount(ctx context.Context, account storage.Account, nowUnix int64) (Progress, error) {
	if account.RecentAnchorUnix == nil {
		if nowUnix < math.MinInt64+MaxStatementWindowSeconds {
			return Progress{}, operationError("establish recent anchor", fmt.Errorf("startup time is outside the supported Unix range"))
		}
		anchor := nowUnix - MaxStatementWindowSeconds
		if err := s.store.EnsureRecentAnchor(ctx, account.ID, anchor); err != nil {
			return Progress{}, operationError("establish recent anchor", err)
		}
		account.RecentAnchorUnix = &anchor
	}

	anchor := *account.RecentAnchorUnix
	if nowUnix < anchor {
		return Progress{}, operationError("plan recent synchronization", fmt.Errorf("startup time predates recent anchor"))
	}
	if nowUnix == anchor {
		return Progress{Plan: Plan{Requested: Range{FromUnix: anchor, ToUnix: nowUnix}}}, nil
	}
	return s.syncRequested(ctx, account.ID, Range{FromUnix: anchor, ToUnix: nowUnix}, nil)
}
