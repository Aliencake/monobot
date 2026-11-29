package storage

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
)

func TestAccountMetadataUpsertPreservesSyncState(t *testing.T) {
	db, _ := openTestDB(t)
	ctx := context.Background()
	initialIBAN := "UA000000000000000000000000001"
	account := Account{
		ID:           "account-a",
		IBAN:         &initialIBAN,
		AccountType:  "black",
		CurrencyCode: 980,
	}
	if err := db.UpsertAccounts(ctx, []Account{account}); err != nil {
		t.Fatalf("UpsertAccounts() error: %v", err)
	}
	if err := db.EnsureRecentAnchor(ctx, account.ID, 100); err != nil {
		t.Fatalf("EnsureRecentAnchor() error: %v", err)
	}
	if err := db.EnsureRecentAnchor(ctx, account.ID, 200); err != nil {
		t.Fatalf("second EnsureRecentAnchor() error: %v", err)
	}
	if err := db.RecordSyncFailure(ctx, account.ID, "sanitized failure"); err != nil {
		t.Fatalf("RecordSyncFailure() error: %v", err)
	}

	updatedIBAN := "UA000000000000000000000000002"
	maskedPAN := "000000******0000"
	account.IBAN = &updatedIBAN
	account.AccountType = "fop"
	account.CurrencyCode = 840
	account.MaskedPAN = &maskedPAN
	account.RecentAnchorUnix = int64Pointer(999)
	if err := db.UpsertAccounts(ctx, []Account{account}); err != nil {
		t.Fatalf("metadata UpsertAccounts() error: %v", err)
	}

	accounts, err := db.ListAccounts(ctx)
	if err != nil {
		t.Fatalf("ListAccounts() error: %v", err)
	}
	if len(accounts) != 1 {
		t.Fatalf("account count = %d, want 1", len(accounts))
	}
	got := accounts[0]
	if got.RecentAnchorUnix == nil || *got.RecentAnchorUnix != 100 {
		t.Errorf("recent anchor = %v, want 100", got.RecentAnchorUnix)
	}
	if got.LastSyncError == nil || *got.LastSyncError != "sanitized failure" {
		t.Errorf("last sync error = %v, want sanitized failure", got.LastSyncError)
	}
	if got.IBAN == nil || *got.IBAN != updatedIBAN || got.AccountType != "fop" || got.CurrencyCode != 840 {
		t.Errorf("account metadata was not refreshed: %+v", got)
	}

	if err := db.RecordSyncSuccess(ctx, account.ID, 300); err != nil {
		t.Fatalf("RecordSyncSuccess() error: %v", err)
	}
	accounts, err = db.ListAccounts(ctx)
	if err != nil {
		t.Fatalf("ListAccounts() after success error: %v", err)
	}
	if accounts[0].LastSuccessAtUnix == nil || *accounts[0].LastSuccessAtUnix != 300 {
		t.Errorf("last success = %v, want 300", accounts[0].LastSuccessAtUnix)
	}
	if accounts[0].LastSyncError != nil {
		t.Errorf("last sync error was not cleared: %v", accounts[0].LastSyncError)
	}

	if err := db.RecordSyncSuccess(ctx, "missing", 1); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("unknown account success error = %v, want ErrRecordNotFound", err)
	}
	if err := db.EnsureRecentAnchor(ctx, "missing", 1); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("unknown account anchor error = %v, want ErrRecordNotFound", err)
	}
}

func TestStatementUpsertsAreIdempotentAndImmutable(t *testing.T) {
	db, _ := openTestDB(t)
	ctx := context.Background()
	seedAccount(t, db, "account-a")

	item := testStatementItem("account-a", "statement-a", 100)
	item.Amount = math.MaxInt64
	item.CommissionRate = math.MinInt64
	if err := db.UpsertStatementItems(ctx, []StatementItem{item}); err != nil {
		t.Fatalf("UpsertStatementItems() error: %v", err)
	}

	duplicate := item
	duplicate.Amount = -999
	duplicate.Description = "changed duplicate"
	if err := db.UpsertStatementItems(ctx, []StatementItem{duplicate}); err != nil {
		t.Fatalf("duplicate UpsertStatementItems() error: %v", err)
	}

	items, err := db.ListStatementItems(ctx, 100, 101)
	if err != nil {
		t.Fatalf("ListStatementItems() error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("statement count = %d, want 1", len(items))
	}
	if items[0].Amount != math.MaxInt64 || items[0].CommissionRate != math.MinInt64 {
		t.Errorf("int64 money values changed: amount=%d commission=%d", items[0].Amount, items[0].CommissionRate)
	}
	if items[0].Description != item.Description {
		t.Errorf("duplicate changed immutable row: description = %q, want %q", items[0].Description, item.Description)
	}
}

func TestStatementIDUniquenessIsAccountScoped(t *testing.T) {
	db, _ := openTestDB(t)
	ctx := context.Background()
	seedAccount(t, db, "account-a")
	seedAccount(t, db, "account-b")

	items := []StatementItem{
		testStatementItem("account-a", "shared-statement-id", 100),
		testStatementItem("account-b", "shared-statement-id", 101),
	}
	if err := db.UpsertStatementItems(ctx, items); err != nil {
		t.Fatalf("UpsertStatementItems() error: %v", err)
	}
	got, err := db.ListStatementItems(ctx, 100, 102)
	if err != nil {
		t.Fatalf("ListStatementItems() error: %v", err)
	}
	if len(got) != 2 || got[0].AccountID != "account-a" || got[1].AccountID != "account-b" {
		t.Errorf("account-scoped statement rows = %+v, want one row per account", got)
	}
}

func TestStatementOptionalFieldsRoundTrip(t *testing.T) {
	db, _ := openTestDB(t)
	ctx := context.Background()
	seedAccount(t, db, "account-a")

	withNilFields := testStatementItem("account-a", "statement-nil", 100)
	withValues := testStatementItem("account-a", "statement-values", 101)
	emptyComment := ""
	receiptID := "receipt-test"
	invoiceID := "invoice-test"
	counterEdrpou := "0000000000"
	counterIBAN := "UA000000000000000000000000000"
	counterName := "Synthetic counterparty"
	withValues.Comment = &emptyComment
	withValues.ReceiptID = &receiptID
	withValues.InvoiceID = &invoiceID
	withValues.CounterEdrpou = &counterEdrpou
	withValues.CounterIBAN = &counterIBAN
	withValues.CounterName = &counterName
	if err := db.UpsertStatementItems(ctx, []StatementItem{withNilFields, withValues}); err != nil {
		t.Fatalf("UpsertStatementItems() error: %v", err)
	}

	got, err := db.ListStatementItems(ctx, 100, 102)
	if err != nil {
		t.Fatalf("ListStatementItems() error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("statement count = %d, want 2", len(got))
	}
	for i, field := range statementOptionalFields(got[0]) {
		if field != nil {
			t.Errorf("nil optional field %d = %q, want nil", i, *field)
		}
	}
	wantValues := []string{"", receiptID, invoiceID, counterEdrpou, counterIBAN, counterName}
	for i, field := range statementOptionalFields(got[1]) {
		if field == nil || *field != wantValues[i] {
			t.Errorf("optional field %d = %v, want %q", i, field, wantValues[i])
		}
	}
}

func TestStatementRejectsUnknownAccount(t *testing.T) {
	db, _ := openTestDB(t)
	item := testStatementItem("missing-account", "statement-a", 100)
	if err := db.UpsertStatementItems(context.Background(), []StatementItem{item}); err == nil {
		t.Fatal("UpsertStatementItems() succeeded with an unknown account")
	}
	assertStatementCount(t, db, 0)
}

func TestSaveStatementWindowBatchesLargeResponse(t *testing.T) {
	db, _ := openTestDB(t)
	ctx := context.Background()
	seedAccount(t, db, "account-a")

	const itemCount = 2000
	items := make([]StatementItem, 0, itemCount)
	for i := 0; i < itemCount; i++ {
		items = append(items, testStatementItem(
			"account-a",
			fmt.Sprintf("statement-%04d", i),
			int64(i),
		))
	}
	covered := StatementRange{AccountID: "account-a", FromUnix: 0, ToUnix: itemCount}
	if err := db.SaveStatementWindow(ctx, items, covered); err != nil {
		t.Fatalf("SaveStatementWindow() with %d rows error: %v", itemCount, err)
	}
	assertStatementCount(t, db, itemCount)
	ranges, err := db.CoveredRanges(ctx, "account-a")
	if err != nil {
		t.Fatalf("CoveredRanges() error: %v", err)
	}
	if len(ranges) != 1 || ranges[0] != covered {
		t.Errorf("large response coverage = %+v, want %+v", ranges, covered)
	}
}

func TestLaterStatementBatchFailureRollsBackEarlierBatches(t *testing.T) {
	db, _ := openTestDB(t)
	ctx := context.Background()
	seedAccount(t, db, "account-a")
	if _, err := db.sqlDB.ExecContext(ctx, `
		CREATE TRIGGER reject_later_statement
		BEFORE INSERT ON statement_items
		WHEN NEW.statement_id = 'statement-1500'
		BEGIN
			SELECT RAISE(ABORT, 'forced later batch failure');
		END;
	`); err != nil {
		t.Fatalf("create later batch failure trigger: %v", err)
	}

	const itemCount = 1600
	items := make([]StatementItem, 0, itemCount)
	for i := 0; i < itemCount; i++ {
		items = append(items, testStatementItem(
			"account-a",
			fmt.Sprintf("statement-%d", i),
			int64(i),
		))
	}
	covered := StatementRange{AccountID: "account-a", FromUnix: 0, ToUnix: itemCount}
	if err := db.SaveStatementWindow(ctx, items, covered); err == nil {
		t.Fatal("SaveStatementWindow() succeeded despite a later batch failure")
	}
	assertStatementCount(t, db, 0)
	ranges, err := db.CoveredRanges(ctx, "account-a")
	if err != nil {
		t.Fatalf("CoveredRanges() error: %v", err)
	}
	if len(ranges) != 0 {
		t.Errorf("coverage survived later batch rollback: %+v", ranges)
	}
}

func TestSaveStatementWindowRollsBackRowsAndCoverage(t *testing.T) {
	db, _ := openTestDB(t)
	ctx := context.Background()
	seedAccount(t, db, "account-a")
	existingCoverage := StatementRange{AccountID: "account-a", FromUnix: 0, ToUnix: 100}
	if err := db.AddCoveredRange(ctx, existingCoverage); err != nil {
		t.Fatalf("seed existing coverage: %v", err)
	}
	if _, err := db.sqlDB.ExecContext(ctx, `
		CREATE TRIGGER reject_statement_range
		BEFORE INSERT ON statement_ranges
		BEGIN
			SELECT RAISE(ABORT, 'forced coverage failure');
		END;
	`); err != nil {
		t.Fatalf("create failure trigger: %v", err)
	}

	item := testStatementItem("account-a", "statement-a", 150)
	covered := StatementRange{AccountID: "account-a", FromUnix: 50, ToUnix: 200}
	if err := db.SaveStatementWindow(ctx, []StatementItem{item}, covered); err == nil {
		t.Fatal("SaveStatementWindow() succeeded despite coverage failure")
	}

	assertStatementCount(t, db, 0)
	ranges, err := db.CoveredRanges(ctx, "account-a")
	if err != nil {
		t.Fatalf("CoveredRanges() error: %v", err)
	}
	if len(ranges) != 1 || ranges[0] != existingCoverage {
		t.Fatalf("existing coverage changed after rollback: %+v", ranges)
	}

	if _, err := db.sqlDB.ExecContext(ctx, "DROP TRIGGER reject_statement_range"); err != nil {
		t.Fatalf("drop failure trigger: %v", err)
	}
	if err := db.SaveStatementWindow(ctx, []StatementItem{item}, covered); err != nil {
		t.Fatalf("SaveStatementWindow() retry error: %v", err)
	}
	assertStatementCount(t, db, 1)
	ranges, err = db.CoveredRanges(ctx, "account-a")
	if err != nil {
		t.Fatalf("CoveredRanges() after retry error: %v", err)
	}
	if len(ranges) != 1 || ranges[0].FromUnix != 0 || ranges[0].ToUnix != 200 {
		t.Errorf("coverage after retry = %+v, want [0,200)", ranges)
	}
}

func TestCoveredRangesMergeOverlapAdjacencyAndBridges(t *testing.T) {
	db, _ := openTestDB(t)
	ctx := context.Background()
	seedAccount(t, db, "account-a")

	steps := []struct {
		name  string
		input StatementRange
		want  [][2]int64
	}{
		{name: "first", input: testRange(30, 40), want: [][2]int64{{30, 40}}},
		{name: "disjoint", input: testRange(10, 20), want: [][2]int64{{10, 20}, {30, 40}}},
		{name: "bridge", input: testRange(20, 30), want: [][2]int64{{10, 40}}},
		{name: "adjacent before", input: testRange(5, 10), want: [][2]int64{{5, 40}}},
		{name: "overlap and extend", input: testRange(35, 50), want: [][2]int64{{5, 50}}},
		{name: "second disjoint", input: testRange(60, 70), want: [][2]int64{{5, 50}, {60, 70}}},
		{name: "adjacent second", input: testRange(55, 60), want: [][2]int64{{5, 50}, {55, 70}}},
		{name: "bridge all", input: testRange(50, 55), want: [][2]int64{{5, 70}}},
		{name: "contained", input: testRange(10, 20), want: [][2]int64{{5, 70}}},
	}
	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			step.input.AccountID = "account-a"
			if err := db.AddCoveredRange(ctx, step.input); err != nil {
				t.Fatalf("AddCoveredRange() error: %v", err)
			}
			ranges, err := db.CoveredRanges(ctx, "account-a")
			if err != nil {
				t.Fatalf("CoveredRanges() error: %v", err)
			}
			got := make([][2]int64, 0, len(ranges))
			for _, item := range ranges {
				got = append(got, [2]int64{item.FromUnix, item.ToUnix})
			}
			if !reflect.DeepEqual(got, step.want) {
				t.Errorf("ranges = %v, want %v", got, step.want)
			}
		})
	}
}

func TestCoveredRangesAreIsolatedByAccount(t *testing.T) {
	db, _ := openTestDB(t)
	ctx := context.Background()
	seedAccount(t, db, "account-a")
	seedAccount(t, db, "account-b")

	input := []StatementRange{
		{AccountID: "account-a", FromUnix: 0, ToUnix: 10},
		{AccountID: "account-b", FromUnix: 10, ToUnix: 20},
		{AccountID: "account-a", FromUnix: 10, ToUnix: 20},
		{AccountID: "account-b", FromUnix: 0, ToUnix: 10},
		{AccountID: "account-a", FromUnix: 20, ToUnix: 30},
		{AccountID: "account-b", FromUnix: 20, ToUnix: 30},
	}
	for _, covered := range input {
		if err := db.AddCoveredRange(ctx, covered); err != nil {
			t.Fatalf("AddCoveredRange(%q, [%d,%d)) error: %v", covered.AccountID, covered.FromUnix, covered.ToUnix, err)
		}
	}
	for _, accountID := range []string{"account-a", "account-b"} {
		ranges, err := db.CoveredRanges(ctx, accountID)
		if err != nil {
			t.Fatalf("CoveredRanges(%q) error: %v", accountID, err)
		}
		if len(ranges) != 1 || ranges[0].AccountID != accountID || ranges[0].FromUnix != 0 || ranges[0].ToUnix != 30 {
			t.Errorf("ranges for %q = %+v, want only its own [0,30)", accountID, ranges)
		}
	}
}

func TestEmptySuccessfulWindowRecordsCoverage(t *testing.T) {
	db, _ := openTestDB(t)
	ctx := context.Background()
	seedAccount(t, db, "account-a")

	covered := testRange(100, 200)
	covered.AccountID = "account-a"
	if err := db.SaveStatementWindow(ctx, nil, covered); err != nil {
		t.Fatalf("SaveStatementWindow() error: %v", err)
	}
	assertStatementCount(t, db, 0)
	ranges, err := db.CoveredRanges(ctx, "account-a")
	if err != nil {
		t.Fatalf("CoveredRanges() error: %v", err)
	}
	if len(ranges) != 1 || ranges[0].FromUnix != 100 || ranges[0].ToUnix != 200 {
		t.Errorf("empty response coverage = %+v, want [100,200)", ranges)
	}
}

func TestListStatementItemsUsesHalfOpenRangeAndStableOrder(t *testing.T) {
	db, _ := openTestDB(t)
	ctx := context.Background()
	seedAccount(t, db, "account-a")
	seedAccount(t, db, "account-b")

	items := []StatementItem{
		testStatementItem("account-b", "statement-z", 150),
		testStatementItem("account-a", "statement-b", 100),
		testStatementItem("account-a", "statement-a", 100),
		testStatementItem("account-a", "statement-before", 99),
		testStatementItem("account-a", "statement-after", 200),
	}
	if err := db.UpsertStatementItems(ctx, items); err != nil {
		t.Fatalf("UpsertStatementItems() error: %v", err)
	}

	got, err := db.ListStatementItems(ctx, 100, 200)
	if err != nil {
		t.Fatalf("ListStatementItems() error: %v", err)
	}
	var gotIDs []string
	for _, item := range got {
		gotIDs = append(gotIDs, item.StatementID)
		if item.Account.ID != item.AccountID {
			t.Errorf("preloaded account ID = %q, want %q", item.Account.ID, item.AccountID)
		}
	}
	wantIDs := []string{"statement-a", "statement-b", "statement-z"}
	if !reflect.DeepEqual(gotIDs, wantIDs) {
		t.Errorf("statement IDs = %v, want %v", gotIDs, wantIDs)
	}
}

func TestReaderCanUseWALDuringUncommittedWrite(t *testing.T) {
	db, _ := openTestDB(t)
	ctx := context.Background()
	seedAccount(t, db, "account-a")
	oldItem := testStatementItem("account-a", "statement-old", 100)
	if err := db.UpsertStatementItems(ctx, []StatementItem{oldItem}); err != nil {
		t.Fatalf("seed statement: %v", err)
	}

	db.writeMu.Lock()
	locked := true
	tx := db.orm.WithContext(ctx).Begin()
	if tx.Error != nil {
		db.writeMu.Unlock()
		t.Fatalf("begin write transaction: %v", tx.Error)
	}
	defer func() {
		if locked {
			_ = tx.Rollback().Error
			db.writeMu.Unlock()
		}
	}()
	newItem := testStatementItem("account-a", "statement-new", 101)
	if err := insertStatementItems(tx, []StatementItem{newItem}); err != nil {
		t.Fatalf("insert uncommitted statement: %v", err)
	}

	readerCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	items, err := db.ListStatementItems(readerCtx, 0, 200)
	if err != nil {
		t.Fatalf("concurrent reader error: %v", err)
	}
	if len(items) != 1 || items[0].StatementID != oldItem.StatementID {
		t.Errorf("reader saw %+v, want only the committed old row", items)
	}

	if err := tx.Commit().Error; err != nil {
		t.Fatalf("commit write transaction: %v", err)
	}
	db.writeMu.Unlock()
	locked = false

	items, err = db.ListStatementItems(ctx, 0, 200)
	if err != nil {
		t.Fatalf("reader after commit error: %v", err)
	}
	if len(items) != 2 {
		t.Errorf("statement count after commit = %d, want 2", len(items))
	}
}

func TestConcurrentWindowWritersRemainConsistent(t *testing.T) {
	db, _ := openTestDB(t)
	ctx := context.Background()
	seedAccount(t, db, "account-a")

	const writerCount = 8
	var wg sync.WaitGroup
	errorsByWriter := make([]error, writerCount)
	for i := 0; i < writerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			item := testStatementItem("account-a", fmt.Sprintf("statement-%d", i), int64(i))
			covered := StatementRange{AccountID: "account-a", FromUnix: int64(i * 10), ToUnix: int64(i*10 + 11)}
			errorsByWriter[i] = db.SaveStatementWindow(ctx, []StatementItem{item}, covered)
		}()
	}
	wg.Wait()
	for i, err := range errorsByWriter {
		if err != nil {
			t.Errorf("writer %d error: %v", i, err)
		}
	}
	assertStatementCount(t, db, writerCount)
	ranges, err := db.CoveredRanges(ctx, "account-a")
	if err != nil {
		t.Fatalf("CoveredRanges() error: %v", err)
	}
	if len(ranges) != 1 || ranges[0].FromUnix != 0 || ranges[0].ToUnix != 81 {
		t.Errorf("concurrent merged ranges = %+v, want [0,81)", ranges)
	}
}

func seedAccount(t *testing.T, db *DB, accountID string) {
	t.Helper()
	if err := db.UpsertAccounts(context.Background(), []Account{{
		ID:           accountID,
		AccountType:  "black",
		CurrencyCode: 980,
	}}); err != nil {
		t.Fatalf("seed account: %v", err)
	}
}

func testStatementItem(accountID, statementID string, timeUnix int64) StatementItem {
	return StatementItem{
		AccountID:       accountID,
		StatementID:     statementID,
		TimeUnix:        timeUnix,
		Description:     "test statement",
		MCC:             7997,
		OriginalMCC:     7997,
		Amount:          -95000,
		OperationAmount: -95000,
		CurrencyCode:    980,
		CashbackAmount:  19000,
		Balance:         10050000,
	}
}

func testRange(fromUnix, toUnix int64) StatementRange {
	return StatementRange{FromUnix: fromUnix, ToUnix: toUnix}
}

func assertStatementCount(t *testing.T, db *DB, want int) {
	t.Helper()
	var got int64
	if err := db.orm.Model(&StatementItem{}).Count(&got).Error; err != nil {
		t.Fatalf("count statements: %v", err)
	}
	if got != int64(want) {
		t.Errorf("statement count = %d, want %d", got, want)
	}
}

func statementOptionalFields(item StatementItem) []*string {
	return []*string{
		item.Comment,
		item.ReceiptID,
		item.InvoiceID,
		item.CounterEdrpou,
		item.CounterIBAN,
		item.CounterName,
	}
}

func int64Pointer(value int64) *int64 {
	return &value
}
