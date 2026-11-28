package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
	"github.com/jackc/pgx/v5"
)

var (
	ErrOrderConflict   = errors.New("order belongs to another user or period")
	ErrNegativeKopecks = errors.New("requested cashback must be non-negative")
	ErrUnknownStatus   = errors.New("unknow status is cashback reservation")
)

func (s *Storage) ReserveCashback(ctx context.Context, orderID, userID string, periodStart time.Time, options []domain.OptionResult) (domain.CashbackReservation, error) {
	if len(options) == 0 {
		return domain.CashbackReservation{}, domain.ErrNoOptions
	}
	for _, option := range options {
		if option.CashbackKop < 0 {
			return domain.CashbackReservation{}, ErrNegativeKopecks
		}
	}
	var reservation domain.CashbackReservation
	err := s.transaction(ctx, s.log, func(tx pgx.Tx) error {
		limit, err := getOrCreateMonthlyLimitForUpdate(
			ctx, tx, userID, periodStart,
		)
		if err != nil {
			return err
		}

		existing, err := findReservation(ctx, tx, orderID)
		switch {
		case err == nil:
			samePeriod := existing.periodStart.Format(time.DateOnly) ==
				periodStart.Format(time.DateOnly)

			if existing.userID != userID || !samePeriod {
				return ErrOrderConflict
			}

			if existing.status == "canceled" {
				return domain.ErrReservationCanceled
			}

			reservation = domain.CashbackReservation{
				UserID:      existing.userID,
				PeriodStart: existing.periodStart,
				AmountKop:   existing.amountKopecks,
				Status:      existing.status,
				Result:      existing.result,
			}
			return nil

		case errors.Is(err, pgx.ErrNoRows):
		default:
			return fmt.Errorf("get reservation: %w", err)
		}
		remaining := limit.limitKopecks - limit.reservedKopecks - limit.creditedKopecks
		best, err := domain.ChooseBestOption(options, remaining)
		if err != nil {
			return fmt.Errorf("choose reservation option: %w", err)
		}
		reservation = domain.CashbackReservation{
			UserID:      userID,
			PeriodStart: periodStart,
			AmountKop:   best.CashbackKop,
			Status:      "reserved",
			Result: &domain.ReservationResult{
				DiscountKop:         best.DiscountKop,
				PayableKop:          best.PayableKop,
				ReservedCashbackKop: best.CashbackKop,
			},
		}

		return saveReservation(ctx, tx, orderID, userID, periodStart, *reservation.Result)
	})

	if err != nil {
		return domain.CashbackReservation{}, err
	}
	return reservation, nil
}
