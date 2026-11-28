package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Damirka228/PerkBack/services/benefit-service/internal/config"
	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sirupsen/logrus"
)

type Storage struct {
	pool *pgxpool.Pool
	log  *logrus.Logger
}

func NewStorage(ctx context.Context, cfg config.DB, log *logrus.Logger) (*Storage, error) {
	conn, err := pgxpool.ParseConfig(cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("error to parse config: %w", err)
	}

	conn.ConnConfig.ConnectTimeout = cfg.ConnectTimeout

	pool, err := pgxpool.NewWithConfig(ctx, conn)
	if err != nil {
		return nil, fmt.Errorf("error to get pool db: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	defer cancel()

	if err = pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("err to ping db:%w", err)
	}
	return &Storage{
		pool: pool,
		log:  log,
	}, nil
}

func (s *Storage) Close() {
	if s.pool != nil {
		s.pool.Close()
	}
}

func (s *Storage) GetReservByOrderID(ctx context.Context, orderID string) (domain.CashbackReservation, error) {
	var result domain.CashbackReservation
	const sqlQuery = `
		SELECT user_id, period_start, amount_kopecks, status, discount_kopecks, payable_kopecks
		FROM cashback_reservations
		WHERE order_id = $1
	`
	row := s.pool.QueryRow(ctx, sqlQuery, orderID)
	var discount, payable *int64
	err := row.Scan(&result.UserID, &result.PeriodStart, &result.AmountKop, &result.Status, &discount, &payable)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.CashbackReservation{}, domain.ErrReservationNotFound
	case err != nil:
		return domain.CashbackReservation{}, fmt.Errorf("cashback reserv bd: %w", err)
	}
	if discount != nil && payable != nil {
		result.Result = &domain.ReservationResult{
			DiscountKop:         *discount,
			PayableKop:          *payable,
			ReservedCashbackKop: result.AmountKop,
		}
	}
	return result, nil
}

func (s *Storage) ConfirmCashback(ctx context.Context, orderID, userID string) (int64, error) {
	var confirmedAmount int64
	err := s.transaction(ctx, s.log, func(tx pgx.Tx) error {
		reservation, err := lockReservationForUser(ctx, orderID, userID, tx)
		if err != nil {
			return err
		}
		switch {
		case reservation.Status == "credited":
			confirmedAmount = reservation.AmountKop
			return nil
		case reservation.Status == "canceled":
			return domain.ErrStatusCancel
		case reservation.Status == "reserved":
		default:
			return ErrUnknownStatus
		}
		if err := updateReserveCashbackMonthLimit(ctx, reservation.AmountKop, reservation.UserID, reservation.PeriodStart, tx); err != nil {
			return err
		}
		if err := updateStatusReserveCashback(ctx, orderID, tx); err != nil {
			return err
		}
		confirmedAmount = reservation.AmountKop
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("err transaction: %w", err)
	}
	return confirmedAmount, nil
}

func (s *Storage) CancelCashback(ctx context.Context, orderId, userId string) error {
	err := s.transaction(ctx, s.log, func(tx pgx.Tx) error {
		reservation, err := lockReservationForUser(ctx, orderId, userId, tx)
		if err != nil {
			return err
		}
		switch {
		case reservation.Status == "canceled":
			return nil
		case reservation.Status == "credited":
			return domain.ErrCanceledOrder
		case reservation.Status == "reserved":
		default:
			return ErrUnknownStatus
		}

		if err := updateReserveCancel(ctx, reservation.AmountKop, reservation.UserID, reservation.PeriodStart, tx); err != nil {
			return err
		}

		if err := updateStatusCancel(ctx, orderId, tx); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("err transaction: %w", err)
	}
	return nil
}

func (s *Storage) GetMonthlyLimit(ctx context.Context, userID string, periodStart time.Time) (domain.MonthlyLimit, error) {
	const query = `
		SELECT period_start, limit_kopecks, reserved_kopecks, credited_kopecks
		FROM cashback_monthly_limits
		WHERE user_id = $1 AND period_start = $2
	`
	var limit domain.MonthlyLimit
	err := s.pool.QueryRow(ctx, query, userID, periodStart).Scan(
		&limit.PeriodStart, &limit.LimitKop, &limit.ReservedKop, &limit.CreditedKop,
	)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.MonthlyLimit{}, domain.ErrMonthlyLimitNotFound
	case err != nil:
		return domain.MonthlyLimit{}, fmt.Errorf("get monthly cashback limit: %w", err)
	}
	return limit, nil
}
