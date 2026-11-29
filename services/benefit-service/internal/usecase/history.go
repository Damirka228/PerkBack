package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
)

const (
	defaultHistoryPageSize = 20
	maxHistoryPageSize     = 100
)

var ErrInvalidPageSize = errors.New("page size must be between 1 and 100, or 0 for the default")

func (s *Service) ListCashbackReservations(ctx context.Context, userID string, pageSize int, pageToken string) (CashbackHistoryPage, error) {
	if strings.TrimSpace(userID) == "" {
		return CashbackHistoryPage{}, ErrUserIDEmpty
	}
	if pageSize < 0 || pageSize > maxHistoryPageSize {
		return CashbackHistoryPage{}, ErrInvalidPageSize
	}
	if pageSize == 0 {
		pageSize = defaultHistoryPageSize
	}

	cursor, err := decodePageToken(userID, pageToken)
	if err != nil {
		return CashbackHistoryPage{}, err
	}

	entries, err := s.cashbackHistoryReader.ListCashbackReservations(ctx, userID, pageSize+1, cursor)
	if err != nil {
		return CashbackHistoryPage{}, fmt.Errorf("list cashback history: %w", err)
	}
	page, err := buildCashbackHistoryPage(userID, entries, pageSize)
	if err != nil {
		return CashbackHistoryPage{}, fmt.Errorf("build cashback history page: %w", err)
	}
	return page, nil
}

func buildCashbackHistoryPage(userID string, entries []domain.CashbackHistoryEntry, pageSize int) (CashbackHistoryPage, error) {
	page := CashbackHistoryPage{Entries: entries}
	if len(entries) > pageSize {
		page.Entries = entries[:pageSize]
		last := page.Entries[pageSize-1]
		token, err := encodePageToken(userID, &domain.CashbackHistoryCursor{
			CreatedAt: last.CreatedAt,
			OrderID:   last.OrderID,
		})
		if err != nil {
			return CashbackHistoryPage{}, fmt.Errorf("encode next cashback history page token: %w", err)
		}
		page.NextPageToken = token
	}
	return page, nil
}
