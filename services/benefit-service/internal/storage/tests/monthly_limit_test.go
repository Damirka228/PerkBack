package storage_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
)

func TestGetMonthlyLimitReadsExactUserAndPeriodIntegration(t *testing.T) {
	fixture := newIntegrationStorage(t)
	ctx := storageTestContext(t)
	period := reservationTestPeriod()
	limits := []monthlyLimitRow{
		{"another-user", period.Format(time.DateOnly), 90_000, 500, 1_000},
		{"user-1", period.AddDate(0, -1, 0).Format(time.DateOnly), 80_000, 1_000, 2_000},
		{"user-1", period.Format(time.DateOnly), 100_000, 3_000, 5_000},
	}
	for _, limit := range limits {
		seedMonthlyLimit(t, fixture, limit)
	}

	got, err := fixture.GetMonthlyLimit(ctx, "user-1", period)
	want := domain.MonthlyLimit{PeriodStart: period, LimitKop: 100_000, ReservedKop: 3_000, CreditedKop: 5_000}
	if err != nil || !got.PeriodStart.Equal(want.PeriodStart) || got.LimitKop != want.LimitKop ||
		got.ReservedKop != want.ReservedKop || got.CreditedKop != want.CreditedKop {
		t.Fatalf("GetMonthlyLimit() = (%+v, %v), want (%+v, nil)", got, err, want)
	}
	assertReservationState(t, fixture, limits, nil)
}

func TestGetMonthlyLimitMissingDoesNotCreateRowIntegration(t *testing.T) {
	fixture := newIntegrationStorage(t)
	got, err := fixture.GetMonthlyLimit(storageTestContext(t), "user-1", reservationTestPeriod())
	if got != (domain.MonthlyLimit{}) || !errors.Is(err, domain.ErrMonthlyLimitNotFound) {
		t.Fatalf("GetMonthlyLimit() = (%+v, %v), want empty result and ErrMonthlyLimitNotFound", got, err)
	}
	assertReservationState(t, fixture, nil, nil)
}

func TestGetMonthlyLimitPreservesCancellationIntegration(t *testing.T) {
	fixture := newIntegrationStorage(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	got, err := fixture.GetMonthlyLimit(ctx, "user-1", reservationTestPeriod())
	if got != (domain.MonthlyLimit{}) || !errors.Is(err, context.Canceled) {
		t.Fatalf("GetMonthlyLimit() = (%+v, %v), want empty result and context.Canceled", got, err)
	}
}
