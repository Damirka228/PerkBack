package storage

import (
	"context"
	"fmt"

	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
)

func (s *Storage) ListCashbackReservations(ctx context.Context, userID string, limit int, cursor *domain.CashbackHistoryCursor) ([]domain.CashbackHistoryEntry, error) {
	query := `
		SELECT order_id, period_start, created_at, amount_kopecks, status,
		       discount_kopecks, payable_kopecks
		FROM cashback_reservations
		WHERE user_id = $1
	`
	args := []any{userID, limit}
	if cursor != nil {
		if cursor.CreatedAt != nil {
			query += `
			AND (
				created_at < $3
				OR (created_at = $3 AND order_id < $4)
				OR created_at IS NULL
			)
		`
			args = append(args, *cursor.CreatedAt, cursor.OrderID)
		} else {
			query += `
			AND created_at IS NULL
			AND order_id < $3
		`
			args = append(args, cursor.OrderID)
		}
	}
	query += `
		ORDER BY created_at DESC NULLS LAST, order_id DESC
		LIMIT $2
	`
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query cashback history: %w", err)
	}
	defer rows.Close()

	entries := []domain.CashbackHistoryEntry{}
	for rows.Next() {
		var entry domain.CashbackHistoryEntry
		var discount, payable *int64
		if err := rows.Scan(
			&entry.OrderID, &entry.PeriodStart, &entry.CreatedAt, &entry.AmountKop,
			&entry.Status, &discount, &payable,
		); err != nil {
			return nil, fmt.Errorf("scan cashback history entry: %w", err)
		}
		if discount != nil && payable != nil {
			entry.Result = &domain.ReservationResult{
				DiscountKop:         *discount,
				PayableKop:          *payable,
				ReservedCashbackKop: entry.AmountKop,
			}
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read cashback history: %w", err)
	}
	return entries, nil
}
