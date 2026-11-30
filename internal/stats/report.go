package stats

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"

	"monobot/internal/categories"
	"monobot/internal/statements"
	"monobot/internal/storage"
)

// Store is the SQLite report and coverage repository.
type Store interface {
	ListStatementItems(context.Context, int64, int64) ([]storage.StatementItem, error)
	ListAccounts(context.Context) ([]storage.Account, error)
	CoveredRanges(context.Context, string) ([]storage.StatementRange, error)
}

// Reporter builds reports from cached rows without changing statement data or
// performing network synchronization.
type Reporter struct {
	store Store
}

// NewReporter validates report dependencies without doing I/O.
func NewReporter(store Store) (*Reporter, error) {
	if store == nil {
		return nil, fmt.Errorf("report store is required")
	}
	return &Reporter{store: store}, nil
}

// Report contains currency-separated aggregates and explicit cache coverage.
type Report struct {
	Period     Period
	Coverage   CoverageReport
	Currencies []CurrencyReport
}

// CoverageReport describes missing committed account ranges. A report is
// complete only when every known account covers the entire requested period.
type CoverageReport struct {
	Complete        bool
	MissingAccounts []AccountCoverage
}

// AccountCoverage identifies incomplete coverage only by a safe account label.
type AccountCoverage struct {
	AccountLabel string
	Missing      []statements.Range
}

// CurrencyReport contains gross values in minor units for one currency.
// ExpenseMinor is a positive magnitude; IncomeMinor is nonnegative.
type CurrencyReport struct {
	CurrencyCode             int
	ExpenseMinor             int64
	IncomeMinor              int64
	TransactionCount         int
	Categories               []CategoryReport
	Accounts                 []AccountReport
	ExcludedHoldCount        int
	ExcludedOwnTransferCount int
}

// CategoryReport aggregates included transactions for one formatted MCC.
// Separate codes remain separate even when their Ukrainian labels match.
type CategoryReport struct {
	MCC              string
	Label            string
	ExpenseMinor     int64
	IncomeMinor      int64
	TransactionCount int
}

// AccountReport aggregates included transactions for one account and currency.
type AccountReport struct {
	Label            string
	ExpenseMinor     int64
	IncomeMinor      int64
	TransactionCount int
}

// Build reads committed rows and coverage. Report-only classification never
// mutates raw statement items.
func (r *Reporter) Build(ctx context.Context, period Period) (Report, error) {
	if period.FromUnix >= period.ToUnix {
		return Report{}, fmt.Errorf("report period must satisfy from < to")
	}

	accounts, err := r.store.ListAccounts(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("load report accounts: %w", err)
	}
	labeler := newAccountLabeler(accounts)
	coverage, err := r.coverage(ctx, period, accounts, labeler)
	if err != nil {
		return Report{}, err
	}
	items, err := r.store.ListStatementItems(ctx, period.FromUnix, period.ToUnix)
	if err != nil {
		return Report{}, fmt.Errorf("load report statement items: %w", err)
	}

	report := Report{Period: period, Coverage: coverage}
	ownIBANs := make(map[string]struct{})
	for _, account := range accounts {
		if account.IBAN == nil {
			continue
		}
		if normalized := normalizeIBAN(*account.IBAN); normalized != "" {
			ownIBANs[normalized] = struct{}{}
		}
	}

	accumulators := make(currencyAccumulators)
	for _, item := range items {
		currency := accumulators.forCode(item.CurrencyCode)
		if item.Hold {
			currency.totals.ExcludedHoldCount++
			continue
		}
		if matchesOwnIBAN(item.CounterIBAN, ownIBANs) {
			currency.totals.ExcludedOwnTransferCount++
			continue
		}

		accountReport := currency.account(item.AccountID, labeler.label(item.AccountID, item.Account, item.CurrencyCode))
		categoryReport := currency.category(item.MCC)
		currency.totals.TransactionCount++
		accountReport.TransactionCount++
		categoryReport.TransactionCount++

		switch {
		case item.Amount < 0:
			if item.Amount == math.MinInt64 {
				return Report{}, errMoneyOverflow
			}
			expense := -item.Amount
			if err := addNonnegative(&currency.totals.ExpenseMinor, expense); err != nil {
				return Report{}, err
			}
			if err := addNonnegative(&accountReport.ExpenseMinor, expense); err != nil {
				return Report{}, err
			}
			if err := addNonnegative(&categoryReport.ExpenseMinor, expense); err != nil {
				return Report{}, err
			}
		case item.Amount > 0:
			if err := addNonnegative(&currency.totals.IncomeMinor, item.Amount); err != nil {
				return Report{}, err
			}
			if err := addNonnegative(&accountReport.IncomeMinor, item.Amount); err != nil {
				return Report{}, err
			}
			if err := addNonnegative(&categoryReport.IncomeMinor, item.Amount); err != nil {
				return Report{}, err
			}
		}
	}

	report.Currencies = accumulators.reports()
	return report, nil
}

func (r *Reporter) coverage(ctx context.Context, period Period, accounts []storage.Account, labeler accountLabeler) (CoverageReport, error) {
	coverage := CoverageReport{Complete: true}
	requested := statements.Range{FromUnix: period.FromUnix, ToUnix: period.ToUnix}
	for _, account := range accounts {
		storedRanges, err := r.store.CoveredRanges(ctx, account.ID)
		if err != nil {
			return CoverageReport{}, fmt.Errorf("load report coverage: %w", err)
		}
		covered := make([]statements.Range, 0, len(storedRanges))
		for _, current := range storedRanges {
			covered = append(covered, statements.Range{FromUnix: current.FromUnix, ToUnix: current.ToUnix})
		}
		plan, err := statements.PlanRange(requested, covered)
		if err != nil {
			return CoverageReport{}, fmt.Errorf("plan report coverage: %w", err)
		}
		if len(plan.Missing) == 0 {
			continue
		}
		coverage.Complete = false
		coverage.MissingAccounts = append(coverage.MissingAccounts, AccountCoverage{
			AccountLabel: labeler.label(account.ID, account, account.CurrencyCode),
			Missing:      plan.Missing,
		})
	}
	return coverage, nil
}

var errMoneyOverflow = errors.New("report money total exceeds int64")

func addNonnegative(total *int64, delta int64) error {
	if delta < 0 || *total > math.MaxInt64-delta {
		return errMoneyOverflow
	}
	*total += delta
	return nil
}

type currencyAccumulator struct {
	totals     CurrencyReport
	categories map[string]*CategoryReport
	accounts   map[string]*AccountReport
}

type currencyAccumulators map[int]*currencyAccumulator

func (a currencyAccumulators) forCode(code int) *currencyAccumulator {
	if current, ok := a[code]; ok {
		return current
	}
	current := &currencyAccumulator{
		totals:     CurrencyReport{CurrencyCode: code},
		categories: make(map[string]*CategoryReport),
		accounts:   make(map[string]*AccountReport),
	}
	a[code] = current
	return current
}

func (c *currencyAccumulator) category(mcc int) *CategoryReport {
	code := categories.Code(mcc)
	if current, ok := c.categories[code]; ok {
		return current
	}
	current := &CategoryReport{MCC: code, Label: categories.Label(mcc)}
	c.categories[code] = current
	return current
}

func (c *currencyAccumulator) account(accountID, label string) *AccountReport {
	if current, ok := c.accounts[accountID]; ok {
		return current
	}
	current := &AccountReport{Label: label}
	c.accounts[accountID] = current
	return current
}

func (a currencyAccumulators) reports() []CurrencyReport {
	codes := make([]int, 0, len(a))
	for code := range a {
		codes = append(codes, code)
	}
	sort.Ints(codes)

	reports := make([]CurrencyReport, 0, len(codes))
	for _, code := range codes {
		current := a[code]
		categoryCodes := make([]string, 0, len(current.categories))
		for categoryCode := range current.categories {
			categoryCodes = append(categoryCodes, categoryCode)
		}
		sort.Strings(categoryCodes)
		for _, categoryCode := range categoryCodes {
			current.totals.Categories = append(current.totals.Categories, *current.categories[categoryCode])
		}

		accountIDs := make([]string, 0, len(current.accounts))
		for accountID := range current.accounts {
			accountIDs = append(accountIDs, accountID)
		}
		sort.Strings(accountIDs)
		for _, accountID := range accountIDs {
			current.totals.Accounts = append(current.totals.Accounts, *current.accounts[accountID])
		}
		reports = append(reports, current.totals)
	}
	return reports
}

func matchesOwnIBAN(counterIBAN *string, ownIBANs map[string]struct{}) bool {
	if counterIBAN == nil {
		return false
	}
	normalized := normalizeIBAN(*counterIBAN)
	if normalized == "" {
		return false
	}
	_, ok := ownIBANs[normalized]
	return ok
}

func normalizeIBAN(value string) string {
	withoutWhitespace := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, value)
	return strings.ToUpper(withoutWhitespace)
}

var accountTypeLabels = map[string]string{
	"black":    "Чорна картка",
	"white":    "Біла картка",
	"platinum": "Платинова картка",
	"fop":      "Рахунок ФОП",
}

// accountLabeler assigns stable report-local numbers without exposing account
// IDs. The same number appears in coverage and currency account sections.
type accountLabeler struct {
	accounts map[string]storage.Account
	ordinals map[string]int
}

func newAccountLabeler(accounts []storage.Account) accountLabeler {
	ordered := append([]storage.Account(nil), accounts...)
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].ID < ordered[j].ID
	})
	labeler := accountLabeler{
		accounts: make(map[string]storage.Account, len(ordered)),
		ordinals: make(map[string]int, len(ordered)),
	}
	for index, account := range ordered {
		labeler.accounts[account.ID] = account
		labeler.ordinals[account.ID] = index + 1
	}
	return labeler
}

func (l accountLabeler) label(accountID string, fallback storage.Account, currencyCode int) string {
	account := fallback
	if known, ok := l.accounts[accountID]; ok {
		account = known
	}
	label := safeAccountLabel(account, currencyCode)
	if ordinal := l.ordinals[accountID]; ordinal > 0 {
		label += fmt.Sprintf(", №%d", ordinal)
	}
	return label
}

func safeAccountLabel(account storage.Account, currencyCode int) string {
	label := "Рахунок"
	if known, ok := accountTypeLabels[strings.ToLower(strings.TrimSpace(account.AccountType))]; ok {
		label = known
	}
	label = fmt.Sprintf("%s, валюта %d", label, currencyCode)
	if maskedPAN := validMaskedPAN(account.MaskedPAN); maskedPAN != "" {
		label += ", " + maskedPAN
	}
	return label
}

// validMaskedPAN accepts only the supplied six digits, six stars, four digits
// shape. Malformed values, whitespace, full identifiers, and newlines are omitted.
func validMaskedPAN(value *string) string {
	if value == nil || len(*value) != 16 {
		return ""
	}
	maskedPAN := *value
	for index := 0; index < len(maskedPAN); index++ {
		switch {
		case index >= 6 && index < 12:
			if maskedPAN[index] != '*' {
				return ""
			}
		case maskedPAN[index] < '0' || maskedPAN[index] > '9':
			return ""
		}
	}
	return maskedPAN
}
