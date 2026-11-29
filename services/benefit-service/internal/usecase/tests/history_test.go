package usecase_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
	"github.com/Damirka228/PerkBack/services/benefit-service/internal/usecase"
)

type historyReaderFunc func(context.Context, string, int, *domain.CashbackHistoryCursor) ([]domain.CashbackHistoryEntry, error)

func (f historyReaderFunc) ListCashbackReservations(ctx context.Context, userID string, limit int, cursor *domain.CashbackHistoryCursor) ([]domain.CashbackHistoryEntry, error) {
	return f(ctx, userID, limit, cursor)
}

func TestListCashbackReservationsBuildsPage(t *testing.T) {
	ctx := t.Context()
	createdAt := time.Date(2026, time.November, 2, 12, 0, 0, 0, time.UTC)
	dates := []domain.CashbackHistoryEntry{
		{OrderID: "order-b", CreatedAt: &createdAt},
		{OrderID: "order-a", CreatedAt: &createdAt},
		{OrderID: "legacy"},
	}
	for _, tt := range []struct {
		name      string
		pageSize  int
		wantLimit int
		rows      []domain.CashbackHistoryEntry
		wantRows  int
	}{
		{name: "default_size", wantLimit: 21, rows: dates, wantRows: 3},
		{name: "last_page_exactly_full", pageSize: 3, wantLimit: 4, rows: dates, wantRows: 3},
		{name: "empty_history_at_maximum_size", pageSize: 100, wantLimit: 101},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			reader := historyReaderFunc(func(gotCtx context.Context, userID string, limit int, cursor *domain.CashbackHistoryCursor) ([]domain.CashbackHistoryEntry, error) {
				calls++
				if gotCtx != ctx || userID != "user-1" || limit != tt.wantLimit || cursor != nil {
					t.Errorf("reader arguments: context matches=%t, userID=%q, limit=%d, cursor=%+v", gotCtx == ctx, userID, limit, cursor)
				}
				return tt.rows, nil
			})
			service := usecase.NewService(nil, nil, nil, nil, nil, reader, 500)
			got, err := service.ListCashbackReservations(ctx, "user-1", tt.pageSize, "")
			if err != nil || !slices.Equal(got.Entries, tt.rows[:tt.wantRows]) || got.NextPageToken != "" {
				t.Fatalf("ListCashbackReservations() = (%+v, %v), want %v and no next token", got, err, tt.rows[:tt.wantRows])
			}
			if calls != 1 {
				t.Errorf("reader calls = %d, want 1", calls)
			}
		})
	}
}

func TestListCashbackReservationsContinuesFromReturnedToken(t *testing.T) {
	ctx := t.Context()
	createdAt := time.Date(2026, time.November, 2, 12, 0, 0, 123_456_000, time.UTC)
	entries := []domain.CashbackHistoryEntry{
		{OrderID: "order-b", CreatedAt: &createdAt},
		{OrderID: "legacy-b"},
		{OrderID: "legacy-a"},
	}
	calls := 0
	reader := historyReaderFunc(func(gotCtx context.Context, userID string, limit int, cursor *domain.CashbackHistoryCursor) ([]domain.CashbackHistoryEntry, error) {
		index := calls
		calls++
		if index >= len(entries) {
			t.Fatal("unexpected reader call after the final page")
		}
		var wantCursor *domain.CashbackHistoryCursor
		if index > 0 {
			last := entries[index-1]
			wantCursor = &domain.CashbackHistoryCursor{OrderID: last.OrderID, CreatedAt: last.CreatedAt}
		}
		if gotCtx != ctx || userID != "user-1" || limit != 2 || !reflect.DeepEqual(cursor, wantCursor) {
			t.Fatalf("page %d reader arguments: context matches=%t, userID=%q, limit=%d, cursor=%+v, want cursor %+v",
				index+1, gotCtx == ctx, userID, limit, cursor, wantCursor)
		}
		return entries[index:min(index+2, len(entries))], nil
	})
	service := usecase.NewService(nil, nil, nil, nil, nil, reader, 500)

	token := ""
	for i, entry := range entries {
		page, err := service.ListCashbackReservations(ctx, "user-1", 1, token)
		if err != nil || len(page.Entries) != 1 || page.Entries[0].OrderID != entry.OrderID {
			t.Fatalf("page %d = (%+v, %v), want only %q", i+1, page, err, entry.OrderID)
		}
		if wantNext := i < len(entries)-1; (page.NextPageToken != "") != wantNext {
			t.Fatalf("page %d next token = %q, want present=%t", i+1, page.NextPageToken, wantNext)
		}
		token = page.NextPageToken
	}
	if calls != len(entries) {
		t.Errorf("reader calls = %d, want %d", calls, len(entries))
	}
}

func TestListCashbackReservationsRejectsInvalidInput(t *testing.T) {
	reader := historyReaderFunc(func(context.Context, string, int, *domain.CashbackHistoryCursor) ([]domain.CashbackHistoryEntry, error) {
		t.Fatal("reader must not be called with invalid input")
		return nil, nil
	})
	service := usecase.NewService(nil, nil, nil, nil, nil, reader, 500)
	for _, tt := range []struct {
		name     string
		userID   string
		pageSize int
		token    string
		wantErr  error
	}{
		{"blank_user", " \t", 20, "", usecase.ErrUserIDEmpty},
		{"negative_page_size", "user-1", -1, "", usecase.ErrInvalidPageSize},
		{"oversized_page", "user-1", 101, "", usecase.ErrInvalidPageSize},
		{"invalid_token", "user-1", 20, "%", usecase.ErrInvalidPageToken},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.ListCashbackReservations(t.Context(), tt.userID, tt.pageSize, tt.token)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ListCashbackReservations() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestListCashbackReservationsPreservesReaderError(t *testing.T) {
	reader := historyReaderFunc(func(context.Context, string, int, *domain.CashbackHistoryCursor) ([]domain.CashbackHistoryEntry, error) {
		return nil, context.DeadlineExceeded
	})
	service := usecase.NewService(nil, nil, nil, nil, nil, reader, 500)
	got, err := service.ListCashbackReservations(t.Context(), "user-1", 1, "")
	if got.Entries != nil || got.NextPageToken != "" || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ListCashbackReservations() = (%+v, %v), want empty result and deadline error", got, err)
	}
}
