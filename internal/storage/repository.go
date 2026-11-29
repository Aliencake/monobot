package storage

import (
	"context"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// UpsertAccounts refreshes account metadata without resetting synchronization
// state. Accounts no longer returned by client-info are retained for history.
func (d *DB) UpsertAccounts(ctx context.Context, accounts []Account) error {
	if len(accounts) == 0 {
		return nil
	}
	for _, account := range accounts {
		if account.ID == "" {
			return fmt.Errorf("account ID is required")
		}
	}

	return d.writeTx(ctx, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"iban",
				"account_type",
				"currency_code",
				"masked_pan",
			}),
		}).Create(&accounts).Error
	})
}

// ListAccounts returns all known accounts, including their sync state.
func (d *DB) ListAccounts(ctx context.Context) ([]Account, error) {
	var accounts []Account
	err := d.orm.WithContext(ctx).Order("id").Find(&accounts).Error
	return accounts, err
}

// EnsureRecentAnchor sets an account's anchor only when it does not have one.
func (d *DB) EnsureRecentAnchor(ctx context.Context, accountID string, anchorUnix int64) error {
	if accountID == "" {
		return fmt.Errorf("account ID is required")
	}

	return d.writeTx(ctx, func(tx *gorm.DB) error {
		result := tx.Model(&Account{}).
			Where("id = ? AND recent_anchor_unix IS NULL", accountID).
			Update("recent_anchor_unix", anchorUnix)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected > 0 {
			return nil
		}
		return requireAccount(tx, accountID)
	})
}

// RecordSyncSuccess records the last successful account run and clears its error.
func (d *DB) RecordSyncSuccess(ctx context.Context, accountID string, successAtUnix int64) error {
	if accountID == "" {
		return fmt.Errorf("account ID is required")
	}

	return d.writeTx(ctx, func(tx *gorm.DB) error {
		result := tx.Model(&Account{}).Where("id = ?", accountID).Updates(map[string]any{
			"last_success_at_unix": successAtUnix,
			"last_sync_error":      nil,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

// RecordSyncFailure stores a caller-sanitized operational error for /status.
func (d *DB) RecordSyncFailure(ctx context.Context, accountID, sanitizedError string) error {
	if accountID == "" {
		return fmt.Errorf("account ID is required")
	}

	return d.writeTx(ctx, func(tx *gorm.DB) error {
		result := tx.Model(&Account{}).Where("id = ?", accountID).
			Update("last_sync_error", sanitizedError)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func requireAccount(tx *gorm.DB, accountID string) error {
	var count int64
	if err := tx.Model(&Account{}).Where("id = ?", accountID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// UpsertStatementItems inserts statement rows idempotently. Existing raw bank
// facts are left unchanged when an overlapping response repeats an ID.
func (d *DB) UpsertStatementItems(ctx context.Context, items []StatementItem) error {
	if err := validateStatementItems(items); err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}

	return d.writeTx(ctx, func(tx *gorm.DB) error {
		return insertStatementItems(tx, items)
	})
}

// Keep each multi-row insert below SQLite's bind-variable limit with headroom
// for additional statement fields. Batches still share the outer transaction.
const statementInsertBatchSize = 500

func insertStatementItems(tx *gorm.DB, items []StatementItem) error {
	for start := 0; start < len(items); start += statementInsertBatchSize {
		end := min(start+statementInsertBatchSize, len(items))
		batch := items[start:end]
		if err := tx.Omit(clause.Associations).Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "account_id"}, {Name: "statement_id"}},
			DoNothing: true,
		}).Create(&batch).Error; err != nil {
			return err
		}
	}
	return nil
}

func validateStatementItems(items []StatementItem) error {
	for _, item := range items {
		if item.AccountID == "" || item.StatementID == "" {
			return fmt.Errorf("statement account and statement IDs are required")
		}
	}
	return nil
}

// SaveStatementWindow commits a complete response and its coverage atomically.
// An empty items slice still records successful coverage.
func (d *DB) SaveStatementWindow(ctx context.Context, items []StatementItem, covered StatementRange) error {
	if err := validateRange(covered); err != nil {
		return err
	}
	if err := validateStatementItems(items); err != nil {
		return err
	}
	for _, item := range items {
		if item.AccountID != covered.AccountID {
			return fmt.Errorf("statement items must belong to the covered account")
		}
	}

	return d.writeTx(ctx, func(tx *gorm.DB) error {
		if err := insertStatementItems(tx, items); err != nil {
			return err
		}
		return mergeCoveredRange(tx, covered)
	})
}

// AddCoveredRange records successful coverage without adding statement rows.
func (d *DB) AddCoveredRange(ctx context.Context, covered StatementRange) error {
	if err := validateRange(covered); err != nil {
		return err
	}
	return d.writeTx(ctx, func(tx *gorm.DB) error {
		return mergeCoveredRange(tx, covered)
	})
}

func validateRange(covered StatementRange) error {
	if covered.AccountID == "" {
		return fmt.Errorf("covered range account ID is required")
	}
	if covered.FromUnix >= covered.ToUnix {
		return fmt.Errorf("covered range must satisfy from_unix < to_unix")
	}
	return nil
}

func mergeCoveredRange(tx *gorm.DB, covered StatementRange) error {
	fromUnix := covered.FromUnix
	toUnix := covered.ToUnix

	// Repeat after expansion so a new range can bridge several existing ranges.
	for {
		var connected []StatementRange
		if err := tx.Where(
			"account_id = ? AND from_unix <= ? AND to_unix >= ?",
			covered.AccountID,
			toUnix,
			fromUnix,
		).Order("from_unix").Find(&connected).Error; err != nil {
			return err
		}
		if len(connected) == 0 {
			break
		}

		starts := make([]int64, 0, len(connected))
		for _, existing := range connected {
			if existing.FromUnix < fromUnix {
				fromUnix = existing.FromUnix
			}
			if existing.ToUnix > toUnix {
				toUnix = existing.ToUnix
			}
			starts = append(starts, existing.FromUnix)
		}
		if err := tx.Where(
			"account_id = ? AND from_unix IN ?",
			covered.AccountID,
			starts,
		).Delete(&StatementRange{}).Error; err != nil {
			return err
		}
	}

	return tx.Create(&StatementRange{
		AccountID: covered.AccountID,
		FromUnix:  fromUnix,
		ToUnix:    toUnix,
	}).Error
}

// CoveredRanges returns normalized ranges ordered for gap subtraction.
func (d *DB) CoveredRanges(ctx context.Context, accountID string) ([]StatementRange, error) {
	if accountID == "" {
		return nil, fmt.Errorf("account ID is required")
	}
	var ranges []StatementRange
	err := d.orm.WithContext(ctx).
		Where("account_id = ?", accountID).
		Order("from_unix").
		Find(&ranges).Error
	return ranges, err
}

// ListStatementItems returns report input in the half-open period [from, to).
// Currency and account grouping remain the statistics package's responsibility.
func (d *DB) ListStatementItems(ctx context.Context, fromUnix, toUnix int64) ([]StatementItem, error) {
	if fromUnix >= toUnix {
		return nil, fmt.Errorf("report range must satisfy from_unix < to_unix")
	}

	var items []StatementItem
	err := d.orm.WithContext(ctx).
		Preload("Account").
		Where("time_unix >= ? AND time_unix < ?", fromUnix, toUnix).
		Order("account_id, time_unix, statement_id").
		Find(&items).Error
	return items, err
}
