package usecase

import "github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"

type CalculateInput struct {
	UserID            string
	ShopID            string
	CategoryID        string
	PurchaseAmountKop int64
}

type BestVariant struct {
	DiscountKop int64
	RateBPS     int64
}

type CashbackHistoryPage struct {
	Entries       []domain.CashbackHistoryEntry
	NextPageToken string
}
