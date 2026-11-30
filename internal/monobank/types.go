package monobank

// ClientInfo is the typed response from /personal/client-info.
type ClientInfo struct {
	ClientID       string          `json:"clientId"`
	Name           string          `json:"name"`
	WebHookURL     string          `json:"webHookUrl"`
	Permissions    string          `json:"permissions"`
	Accounts       []Account       `json:"accounts"`
	Jars           []Jar           `json:"jars"`
	ManagedClients []ManagedClient `json:"managedClients"`
}

// Account describes a personal or managed account. Optional metadata remains
// nullable because managed-account responses can omit fields present on personal
// accounts.
type Account struct {
	ID           string   `json:"id"`
	SendID       *string  `json:"sendId"`
	Balance      int64    `json:"balance"`
	CreditLimit  int64    `json:"creditLimit"`
	Type         string   `json:"type"`
	CurrencyCode int      `json:"currencyCode"`
	CashbackType *string  `json:"cashbackType"`
	MaskedPAN    []string `json:"maskedPan"`
	IBAN         *string  `json:"iban"`
}

// Jar describes a savings jar. A missing goal is distinct from a zero goal.
type Jar struct {
	ID           string `json:"id"`
	SendID       string `json:"sendId"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	CurrencyCode int    `json:"currencyCode"`
	Balance      int64  `json:"balance"`
	Goal         *int64 `json:"goal"`
}

// ManagedClient describes a managed client and that client's accounts.
type ManagedClient struct {
	ClientID string    `json:"clientId"`
	TIN      int64     `json:"tin"`
	Name     string    `json:"name"`
	Accounts []Account `json:"accounts"`
}

// StatementItem contains every supplied statement field. Unknown JSON fields
// are intentionally ignored; raw responses are never retained.
type StatementItem struct {
	ID              string  `json:"id"`
	TimeUnix        int64   `json:"time"`
	Description     string  `json:"description"`
	MCC             int     `json:"mcc"`
	OriginalMCC     int     `json:"originalMcc"`
	Hold            bool    `json:"hold"`
	Amount          int64   `json:"amount"`
	OperationAmount int64   `json:"operationAmount"`
	CurrencyCode    int     `json:"currencyCode"`
	CommissionRate  int64   `json:"commissionRate"`
	CashbackAmount  int64   `json:"cashbackAmount"`
	Balance         int64   `json:"balance"`
	Comment         *string `json:"comment"`
	ReceiptID       *string `json:"receiptId"`
	InvoiceID       *string `json:"invoiceId"`
	CounterEdrpou   *string `json:"counterEdrpou"`
	CounterIBAN     *string `json:"counterIban"`
	CounterName     *string `json:"counterName"`
}
