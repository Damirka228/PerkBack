package usecase_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
	"github.com/Damirka228/PerkBack/services/benefit-service/internal/usecase"
)

type monthlyLimitReaderFunc func(context.Context, string, time.Time) (domain.MonthlyLimit, error)

func (f monthlyLimitReaderFunc) GetMonthlyLimit(ctx context.Context, userID string, period time.Time) (domain.MonthlyLimit, error) {
	return f(ctx, userID, period)
}

func TestGetMonthlyLimitUsesCurrentUTCMonth(t *testing.T) {
	for _, tt := range []struct {
		name    string
		result  domain.MonthlyLimit
		readErr error
		want    domain.MonthlyLimit
		wantErr error
	}{
		{
			name:   "existing_limit",
			result: domain.MonthlyLimit{LimitKop: 80_000, ReservedKop: 3_000, CreditedKop: 5_000},
			want:   domain.MonthlyLimit{LimitKop: 80_000, ReservedKop: 3_000, CreditedKop: 5_000},
		},
		{
			name:    "missing_limit_uses_default",
			readErr: fmt.Errorf("read: %w", domain.ErrMonthlyLimitNotFound),
			want:    domain.MonthlyLimit{LimitKop: domain.DefaultMonthlyLimitKop},
		},
		{name: "deadline_is_not_a_missing_limit", readErr: context.DeadlineExceeded, wantErr: context.DeadlineExceeded},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			var period time.Time
			calls := 0
			reader := monthlyLimitReaderFunc(func(gotCtx context.Context, userID string, periodStart time.Time) (domain.MonthlyLimit, error) {
				calls++
				if gotCtx != ctx || userID != "user-1" {
					t.Errorf("unexpected reader arguments: context matches=%t, userID=%q", gotCtx == ctx, userID)
				}
				period = periodStart
				result := tt.result
				result.PeriodStart = periodStart
				return result, tt.readErr
			})
			service := usecase.NewService(nil, nil, nil, nil, reader, nil, 500)

			before := time.Now().UTC()
			got, err := service.GetMonthlyLimit(ctx, "user-1")
			after := time.Now().UTC()
			if calls != 1 {
				t.Fatalf("reader calls = %d, want 1", calls)
			}
			assertCurrentUTCPeriod(t, period, before, after)
			want := tt.want
			if tt.wantErr == nil {
				want.PeriodStart = period
			}
			if !errors.Is(err, tt.wantErr) || got != want {
				t.Fatalf("GetMonthlyLimit() = (%+v, %v), want (%+v, %v)", got, err, want, tt.wantErr)
			}
		})
	}
}

func TestGetMonthlyLimitRejectsBlankUserID(t *testing.T) {
	reader := monthlyLimitReaderFunc(func(context.Context, string, time.Time) (domain.MonthlyLimit, error) {
		t.Fatal("reader must not be called with a blank user ID")
		return domain.MonthlyLimit{}, nil
	})
	service := usecase.NewService(nil, nil, nil, nil, reader, nil, 500)
	got, err := service.GetMonthlyLimit(t.Context(), " \t")
	if got != (domain.MonthlyLimit{}) || !errors.Is(err, usecase.ErrUserIDEmpty) {
		t.Fatalf("GetMonthlyLimit() = (%+v, %v), want empty result and ErrUserIDEmpty", got, err)
	}
}
