package storage_test

import (
	"slices"
	"testing"
	"time"

	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
	"github.com/jackc/pgx/v5"
)

func cashbackOnly(amount int64) []domain.OptionResult {
	return []domain.OptionResult{{CashbackKop: amount}}
}

func TestReserveCashbackSharesRemainingLimitAndIsIdempotentIntegration(t *testing.T) {
	fixture := newIntegrationStorage(t)
	ctx := storageTestContext(t)
	const userID = "user-1"
	periodStart := time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)

	_, err := fixture.pool.Exec(ctx, `
		INSERT INTO cashback_monthly_limits
			(user_id, period_start, limit_kopecks, reserved_kopecks, credited_kopecks)
		VALUES ($1, $2, 100000, 0, 94000)
	`, userID, periodStart)
	if err != nil {
		t.Fatalf("seed monthly limit: %v", err)
	}

	type reservationRow struct {
		orderID     string
		userID      string
		periodStart string
		amount      int64
		status      string
	}
	first := reservationRow{"order-1", userID, "2026-11-01", 5_000, "reserved"}
	second := reservationRow{"order-2", userID, "2026-11-01", 1_000, "reserved"}

	steps := []struct {
		name         string
		orderID      string
		wantAmount   int64
		wantReserved int64
		wantRows     []reservationRow
	}{
		{
			name: "first_order_reserves_requested_amount", orderID: "order-1",
			wantAmount: 5_000, wantReserved: 5_000,
			wantRows: []reservationRow{first},
		},
		{
			name: "second_order_gets_only_remaining_limit", orderID: "order-2",
			wantAmount: 1_000, wantReserved: 6_000,
			wantRows: []reservationRow{first, second},
		},
		{
			name: "repeat_returns_original_amount_even_when_limit_is_exhausted", orderID: "order-2",
			wantAmount: 1_000, wantReserved: 6_000,
			wantRows: []reservationRow{first, second},
		},
	}
	// Steps deliberately share state and run sequentially.
	for _, step := range steps {
		got, err := fixture.ReserveCashback(ctx, step.orderID, userID, periodStart, cashbackOnly(5_000))
		if err != nil {
			t.Fatalf("%s: ReserveCashback(): %v", step.name, err)
		}
		if got.AmountKop != step.wantAmount {
			t.Fatalf("%s: reserved amount = %d, want %d", step.name, got.AmountKop, step.wantAmount)
		}

		// Read through an independent pool: uncommitted changes must not count
		// as success, and reserving must never change credited cashback.
		var limit, reserved, credited int64
		err = fixture.pool.QueryRow(ctx, `
			SELECT limit_kopecks, reserved_kopecks, credited_kopecks
			FROM cashback_monthly_limits
			WHERE user_id = $1 AND period_start = $2
		`, userID, periodStart).Scan(&limit, &reserved, &credited)
		if err != nil {
			t.Fatalf("%s: read monthly limit: %v", step.name, err)
		}
		if limit != 100_000 || reserved != step.wantReserved || credited != 94_000 {
			t.Fatalf("%s: monthly amounts = (limit=%d, reserved=%d, credited=%d), want (100000, %d, 94000)",
				step.name, limit, reserved, credited, step.wantReserved)
		}

		rows, err := fixture.pool.Query(ctx, `
			SELECT order_id, user_id, period_start::text, amount_kopecks, status
			FROM cashback_reservations
			ORDER BY order_id
		`)
		if err != nil {
			t.Fatalf("%s: query reservations: %v", step.name, err)
		}
		gotRows, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (reservationRow, error) {
			var reservation reservationRow
			err := row.Scan(&reservation.orderID, &reservation.userID, &reservation.periodStart,
				&reservation.amount, &reservation.status)
			return reservation, err
		})
		if err != nil {
			t.Fatalf("%s: read reservations: %v", step.name, err)
		}
		if !slices.Equal(gotRows, step.wantRows) {
			t.Fatalf("%s: reservations = %+v, want %+v", step.name, gotRows, step.wantRows)
		}
	}
}

func TestReserveCashbackChoosesBestOptionUsingRemainingLimitIntegration(t *testing.T) {
	fixture := newIntegrationStorage(t)
	ctx := storageTestContext(t)
	period := reservationTestPeriod()
	limit := monthlyLimitRow{"user-1", period.Format(time.DateOnly), 100_000, 0, 94_000}
	seedMonthlyLimit(t, fixture, limit)

	options := []domain.OptionResult{
		{PayableKop: 100_000, CashbackKop: 5_000},
		{DiscountKop: 2_000, PayableKop: 98_000},
	}
	assertResult := func(operation string, got domain.CashbackReservation, err error, want domain.ReservationResult) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", operation, err)
		}
		if got.Result == nil || *got.Result != want {
			t.Fatalf("%s: reservation details = %+v, want %+v", operation, got.Result, want)
		}
		if got.AmountKop != want.ReservedCashbackKop || got.UserID != limit.UserID ||
			got.Status != "reserved" || got.PeriodStart.Format(time.DateOnly) != limit.Period {
			t.Errorf("%s: wrong reservation metadata: %+v", operation, got)
		}
	}

	got, err := fixture.ReserveCashback(ctx, "order-1", limit.UserID, period, options)
	first := domain.ReservationResult{PayableKop: 100_000, ReservedCashbackKop: 5_000}
	assertResult("first reserve", got, err, first)

	// Only 1000 is left, so the 2000 discount wins without consuming it.
	got, err = fixture.ReserveCashback(ctx, "order-2", limit.UserID, period, options)
	second := domain.ReservationResult{DiscountKop: 2_000, PayableKop: 98_000}
	assertResult("second reserve", got, err, second)

	for _, saved := range []struct {
		order string
		want  domain.ReservationResult
	}{{"order-1", first}, {"order-2", second}} {
		got, err := fixture.GetReservationByOrderID(ctx, saved.order)
		assertResult("lookup "+saved.order, got, err, saved.want)
	}

	changedOptions := []domain.OptionResult{{DiscountKop: 20_000, PayableKop: 80_000, CashbackKop: 8_000}}
	got, err = fixture.ReserveCashback(ctx, "order-2", limit.UserID, period, changedOptions)
	assertResult("replay with different options", got, err, second)

	limit.Reserved = 5_000
	assertReservationState(t, fixture, []monthlyLimitRow{limit}, []reservationRow{
		{"order-1", limit.UserID, limit.Period, 5_000, "reserved"},
		{"order-2", limit.UserID, limit.Period, 0, "reserved"},
	})
}

func TestReserveCashbackReplaysLegacyReservationIntegration(t *testing.T) {
	fixture := newIntegrationStorage(t)
	ctx := storageTestContext(t)
	period := reservationTestPeriod()
	limit := monthlyLimitRow{"user-1", period.Format(time.DateOnly), 100_000, 2_000, 0}
	seedMonthlyLimit(t, fixture, limit)

	// A legacy row has a cashback amount but neither result detail.
	if _, err := fixture.pool.Exec(ctx, `
		INSERT INTO cashback_reservations (order_id, user_id, period_start, amount_kopecks)
		VALUES ($1, $2, $3, 2000)
	`, "order-1", limit.UserID, period); err != nil {
		t.Fatalf("seed legacy reservation: %v", err)
	}

	got, err := fixture.ReserveCashback(ctx, "order-1", limit.UserID, period, cashbackOnly(5_000))
	if err != nil || got.AmountKop != 2_000 || got.Result != nil {
		t.Fatalf("replay = (%+v, %v), want cashback 2000 with no result details", got, err)
	}
	assertReservationState(t, fixture, []monthlyLimitRow{limit}, []reservationRow{
		{"order-1", limit.UserID, limit.Period, 2_000, "reserved"},
	})
}
