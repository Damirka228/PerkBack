package usecase

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
)

var ErrInvalidPageToken = errors.New("invalid page token")

type historyPageToken struct {
	UserID    string     `json:"user_id"`
	CreatedAt *time.Time `json:"created_at"`
	OrderID   string     `json:"order_id"`
}

func encodePageToken(userID string, cursor *domain.CashbackHistoryCursor) (string, error) {
	if cursor == nil {
		return "", nil
	}
	token := historyPageToken{
		UserID:    userID,
		CreatedAt: cursor.CreatedAt,
		OrderID:   cursor.OrderID,
	}
	data, err := json.Marshal(token)
	if err != nil {
		return "", fmt.Errorf("marshal page token: %w", err)
	}
	result := base64.RawURLEncoding.EncodeToString(data)
	return result, nil
}

func decodePageToken(userID, pageToken string) (*domain.CashbackHistoryCursor, error) {
	if pageToken == "" {
		return nil, nil
	}

	data, err := base64.RawURLEncoding.DecodeString(pageToken)
	if err != nil {
		return nil, ErrInvalidPageToken
	}
	var token historyPageToken
	if err := json.Unmarshal(data, &token); err != nil {
		return nil, ErrInvalidPageToken
	}
	if token.UserID != userID || strings.TrimSpace(token.UserID) == "" || strings.TrimSpace(token.OrderID) == "" {
		return nil, ErrInvalidPageToken
	}

	return &domain.CashbackHistoryCursor{
		CreatedAt: token.CreatedAt,
		OrderID:   token.OrderID,
	}, nil
}
