package storage

// Account contains metadata needed for synchronization, own-transfer detection,
// and safe report labels. Live balances and credit limits are not persisted.
type Account struct {
	ID           string  `gorm:"primaryKey"`
	IBAN         *string `gorm:"index"`
	AccountType  string  `gorm:"not null"`
	CurrencyCode int     `gorm:"not null"`
	MaskedPAN    *string

	RecentAnchorUnix  *int64
	LastSuccessAtUnix *int64
	LastSyncError     *string `gorm:"type:text"`
}

// StatementItem contains the supplied Monobank statement fields. Statement rows
// are immutable bank facts; report exclusions are applied only while reading.
type StatementItem struct {
	AccountID   string `gorm:"primaryKey;index:idx_statement_account_time,priority:1"`
	StatementID string `gorm:"primaryKey"`

	TimeUnix        int64  `gorm:"not null;index:idx_statement_account_time,priority:2"`
	Description     string `gorm:"not null"`
	MCC             int    `gorm:"not null"`
	OriginalMCC     int    `gorm:"not null"`
	Hold            bool   `gorm:"not null"`
	Amount          int64  `gorm:"not null"`
	OperationAmount int64  `gorm:"not null"`
	CurrencyCode    int    `gorm:"not null"`
	CommissionRate  int64  `gorm:"not null"`
	CashbackAmount  int64  `gorm:"not null"`
	Balance         int64  `gorm:"not null"`

	Comment       *string
	ReceiptID     *string
	InvoiceID     *string
	CounterEdrpou *string
	CounterIBAN   *string
	CounterName   *string

	Account Account `gorm:"constraint:OnUpdate:RESTRICT,OnDelete:RESTRICT"`
}

// StatementRange records successful coverage of [FromUnix, ToUnix).
type StatementRange struct {
	AccountID string `gorm:"primaryKey"`
	FromUnix  int64  `gorm:"primaryKey"`
	ToUnix    int64  `gorm:"not null"`

	Account Account `gorm:"constraint:OnUpdate:RESTRICT,OnDelete:RESTRICT"`
}
