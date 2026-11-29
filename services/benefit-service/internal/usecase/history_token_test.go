package usecase

import (
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
)

func TestHistoryPageTokenRoundTrip(t *testing.T) {
	createdAt := time.Date(2026, time.November, 29, 12, 30, 0, 123_456_000, time.UTC)
	for _, tt := range []struct {
		name   string
		cursor *domain.CashbackHistoryCursor
	}{
		{"empty", nil},
		{"dated", &domain.CashbackHistoryCursor{CreatedAt: &createdAt, OrderID: "order-1"}},
		{"legacy", &domain.CashbackHistoryCursor{OrderID: "order-2"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			token, err := encodePageToken("user-1", tt.cursor)
			if err != nil || (token == "") != (tt.cursor == nil) {
				t.Fatalf("encodePageToken() = (%q, %v)", token, err)
			}
			got, err := decodePageToken("user-1", token)
			if err != nil {
				t.Fatalf("decodePageToken(): %v", err)
			}
			if tt.cursor == nil {
				if got != nil {
					t.Fatalf("cursor = %+v, want nil", got)
				}
				return
			}
			if got == nil || got.OrderID != tt.cursor.OrderID ||
				(got.CreatedAt == nil) != (tt.cursor.CreatedAt == nil) ||
				(got.CreatedAt != nil && !got.CreatedAt.Equal(*tt.cursor.CreatedAt)) {
				t.Fatalf("cursor = %+v, want %+v", got, tt.cursor)
			}
		})
	}
}

func TestDecodePageTokenRejectsInvalidInput(t *testing.T) {
	base64Token := base64.RawURLEncoding.EncodeToString
	for _, tt := range []struct {
		name  string
		token string
	}{
		{"invalid_base64", "%"},
		{"invalid_json", base64Token([]byte(`{"user_id":`))},
		{"invalid_date", base64Token([]byte(`{"user_id":"user-1","order_id":"order-1","created_at":"2026-11-29"}`))},
		{"missing_user", base64Token([]byte(`{"order_id":"order-1"}`))},
		{"another_user", base64Token([]byte(`{"user_id":"user-2","order_id":"order-1"}`))},
		{"blank_order", base64Token([]byte(`{"user_id":"user-1","order_id":" "}`))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decodePageToken("user-1", tt.token)
			if got != nil || !errors.Is(err, ErrInvalidPageToken) {
				t.Fatalf("decodePageToken() = (%+v, %v), want nil and ErrInvalidPageToken", got, err)
			}
		})
	}
}
