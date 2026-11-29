package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
)

var (
	ErrOrderIDEmpty = errors.New("order id is empty")
	ErrUserIDEmpty  = errors.New("user id is empty")
)

func (s *Service) ReserveCashback(ctx context.Context, orderID string, input CalculateInput) (domain.CashbackReservation, error) {
	if err := validateReservations(orderID, input.UserID); err != nil {
		return domain.CashbackReservation{}, fmt.Errorf("validate get reserv: %w", err)
	}
	reservCashback, err := s.cashbackReserver.GetReservationByOrderID(ctx, orderID)
	switch {
	case err == nil:
		if input.UserID != reservCashback.UserID {
			return domain.CashbackReservation{}, domain.ErrNotUserID
		}
		if reservCashback.Status == "canceled" {
			return domain.CashbackReservation{}, domain.ErrReservationCanceled
		}
		return reservCashback, nil
	case errors.Is(err, domain.ErrReservationNotFound):
	default:
		return domain.CashbackReservation{}, fmt.Errorf("reserv cashback error: %w", err)
	}

	options, err := s.calculateOptions(ctx, input)
	if err != nil {
		return domain.CashbackReservation{}, fmt.Errorf("calculate options: %w", err)
	}
	for _, option := range options {
		if option.PersonalizationStatus == domain.PersonalizationUnavailable {
			return domain.CashbackReservation{}, domain.ErrUserServiceUnavailable
		}
	}

	now := s.timeNow().UTC()
	periodStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)

	reservation, err := s.cashbackReserver.ReserveCashback(ctx, orderID, input.UserID, periodStart, options)
	if err != nil {
		return domain.CashbackReservation{}, fmt.Errorf("reserve cashback: %w", err)
	}
	return reservation, nil
}
