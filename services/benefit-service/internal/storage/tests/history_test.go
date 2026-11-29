package storage_test

import (
	"slices"
	"testing"
	"time"

	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
)

func TestListCashbackReservationsReadsOnlyRequestedUserInOrderIntegration(t *testing.T) {
	fixture := newIntegrationStorage(t)
	ctx := storageTestContext(t)
	period := reservationTestPeriod()
	for _, userID := range []string{"user-1", "another-user"} {
		seedMonthlyLimit(t, fixture, monthlyLimitRow{
			UserID: userID, Period: period.Format(time.DateOnly), Limit: 100_000,
		})
	}
	createdAt := period.Add(24 * time.Hour)
	if _, err := fixture.pool.Exec(ctx, `
		INSERT INTO cashback_reservations
		    (order_id, user_id, period_start, created_at, amount_kopecks, status, discount_kopecks, payable_kopecks)
		VALUES
		    ('order-a', 'user-1', $1, $2, 1000, 'reserved', 0, 100000),
		    ('order-b', 'user-1', $1, $2, 2000, 'credited', 7000, 93000),
		    ('legacy', 'user-1', $1, NULL, 500, 'canceled', NULL, NULL),
		    ('foreign', 'another-user', $1, $2, 3000, 'reserved', 0, 100000)
	`, period, createdAt); err != nil {
		t.Fatalf("seed cashback history: %v", err)
	}

	entries, err := fixture.ListCashbackReservations(ctx, "user-1", 10, nil)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.OrderID)
	}
	if want := []string{"order-b", "order-a", "legacy"}; !slices.Equal(ids, want) {
		t.Fatalf("order IDs = %v, want %v", ids, want)
	}
	first := entries[0]
	wantResult := domain.ReservationResult{DiscountKop: 7_000, PayableKop: 93_000, ReservedCashbackKop: 2_000}
	if !first.PeriodStart.Equal(period) || first.CreatedAt == nil || !first.CreatedAt.Equal(createdAt) ||
		first.AmountKop != 2_000 || first.Status != "credited" || first.Result == nil || *first.Result != wantResult {
		t.Errorf("first entry = %+v, want credited reservation with result %+v", first, wantResult)
	}
	if result := entries[1].Result; result == nil || result.DiscountKop != 0 || result.PayableKop != 100_000 {
		t.Errorf("zero discount must be preserved in the result: %+v", result)
	}
	legacy := entries[2]
	if legacy.CreatedAt != nil || legacy.Result != nil || legacy.Status != "canceled" || legacy.AmountKop != 500 {
		t.Errorf("legacy entry = %+v, want canceled reservation without date or result details", legacy)
	}

	limited, err := fixture.ListCashbackReservations(ctx, "user-1", 1, nil)
	if err != nil || len(limited) != 1 || limited[0].OrderID != "order-b" {
		t.Fatalf("ListCashbackReservations(limit=1) = (%+v, %v), want only order-b", limited, err)
	}
}

func TestListCashbackReservationsEmptyHistoryIntegration(t *testing.T) {
	fixture := newIntegrationStorage(t)
	entries, err := fixture.ListCashbackReservations(storageTestContext(t), "missing-user", 10, nil)
	if err != nil || len(entries) != 0 {
		t.Fatalf("ListCashbackReservations() = (%+v, %v), want empty history and nil error", entries, err)
	}
	assertReservationState(t, fixture, nil, nil)
}

func TestListCashbackReservationsPaginatesByCursorIntegration(t *testing.T) {
	fixture := newIntegrationStorage(t)
	ctx := storageTestContext(t)
	period := reservationTestPeriod()
	seedMonthlyLimit(t, fixture, monthlyLimitRow{
		UserID: "user-1", Period: period.Format(time.DateOnly), Limit: 100_000,
	})
	older := period.Add(24 * time.Hour)
	newer := older.Add(time.Microsecond)
	if _, err := fixture.pool.Exec(ctx, `
		INSERT INTO cashback_reservations (order_id, user_id, period_start, created_at, amount_kopecks)
		VALUES
		    ('legacy-a', 'user-1', $1, NULL, 0),
		    ('order-a', 'user-1', $1, $2, 0),
		    ('order-z', 'user-1', $1, $3, 0),
		    ('legacy-b', 'user-1', $1, NULL, 0),
		    ('order-b', 'user-1', $1, $2, 0)
	`, period, newer, older); err != nil {
		t.Fatalf("seed paginated history: %v", err)
	}

	var cursor *domain.CashbackHistoryCursor
	for i, want := range []string{"order-b", "order-a", "order-z", "legacy-b", "legacy-a"} {
		entries, err := fixture.ListCashbackReservations(ctx, "user-1", 1, cursor)
		if err != nil {
			t.Fatalf("page %d: %v", i+1, err)
		}
		if len(entries) != 1 || entries[0].OrderID != want {
			t.Fatalf("page %d = %+v, want only %q", i+1, entries, want)
		}
		cursor = &domain.CashbackHistoryCursor{
			CreatedAt: entries[0].CreatedAt,
			OrderID:   entries[0].OrderID,
		}
	}

	entries, err := fixture.ListCashbackReservations(ctx, "user-1", 1, cursor)
	if err != nil || len(entries) != 0 {
		t.Fatalf("after last cursor = (%+v, %v), want empty page and nil error", entries, err)
	}
}
