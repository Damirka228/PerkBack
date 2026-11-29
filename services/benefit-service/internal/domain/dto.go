package domain

import "time"

type PersonalizationStatus string

const DefaultMonthlyLimitKop int64 = 100_000

const (
	PersonalizationApplied     PersonalizationStatus = "APPLIED"
	PersonalizationNotApplied  PersonalizationStatus = "NOT_APPLIED"
	PersonalizationUnavailable PersonalizationStatus = "UNAVAILABLE"
)

type OptionResult struct {
	DiscountKop           int64
	PayableKop            int64
	CashbackKop           int64
	PersonalizationStatus PersonalizationStatus
}

type RulePromotion struct {
	ID                   string
	ShopID               string
	CategoryID           string
	MinPurchaseAmountKop int64
	DiscountKop          int64
	RateBPS              int64
}

type CashbackReservation struct {
	UserID      string
	PeriodStart time.Time
	AmountKop   int64
	Status      string
	Result      *ReservationResult
}

type UserProfile struct {
	UserID              string
	SelectedCategoryIDs []string
}

type ReservationResult struct {
	DiscountKop         int64
	PayableKop          int64
	ReservedCashbackKop int64
}

type MonthlyLimit struct {
	PeriodStart time.Time
	LimitKop    int64
	ReservedKop int64
	CreditedKop int64
}

type CashbackHistoryEntry struct {
	OrderID     string
	PeriodStart time.Time
	CreatedAt   *time.Time
	AmountKop   int64
	Status      string
	Result      *ReservationResult
}

type CashbackHistoryCursor struct {
	CreatedAt *time.Time
	OrderID   string
}
