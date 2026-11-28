package usecase

import (
	"strings"

	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
)

func validateCalculate(input CalculateInput) error {
	if input.CategoryID == "" {
		return domain.ErrNotCategory
	}
	if input.PurchaseAmountKop < 0 {
		return domain.ErrInvalidAmount
	}
	if input.UserID == "" {
		return domain.ErrNotUserID
	}
	return nil
}

func validateReservations(orderID string, userID string) error {
	if strings.TrimSpace(orderID) == "" {
		return ErrOrderIDEmpty
	}
	if strings.TrimSpace(userID) == "" {
		return ErrUserIDEmpty
	}
	return nil
}
