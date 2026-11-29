package benefit_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	benefitv1 "github.com/Damirka228/PerkBack/gen/go/benefit/v1"
	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
	"github.com/Damirka228/PerkBack/services/benefit-service/internal/handlers/benefit"
	"github.com/Damirka228/PerkBack/services/benefit-service/internal/usecase"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

type monthlyLimitGetterFunc func(context.Context, string) (domain.MonthlyLimit, error)

func (f monthlyLimitGetterFunc) GetMonthlyLimit(ctx context.Context, userID string) (domain.MonthlyLimit, error) {
	return f(ctx, userID)
}

func TestGetMonthlyLimitMapsResponse(t *testing.T) {
	ctx := t.Context()
	period := time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)
	handler := benefit.NewHandler(nil, nil, nil, monthlyLimitGetterFunc(func(gotCtx context.Context, userID string) (domain.MonthlyLimit, error) {
		if gotCtx != ctx || userID != "user-1" {
			t.Errorf("unexpected usecase arguments: context matches=%t, userID=%q", gotCtx == ctx, userID)
		}
		return domain.MonthlyLimit{PeriodStart: period, LimitKop: 100_000, ReservedKop: 3_000, CreditedKop: 5_000}, nil
	}), nil)

	got, err := handler.GetMonthlyLimit(ctx, &benefitv1.GetMonthlyLimitRequest{UserId: "user-1"})
	want := &benefitv1.GetMonthlyLimitResponse{
		PeriodStart: "2026-11-01", LimitKopecks: 100_000,
		ReservedKopecks: 3_000, CreditedKopecks: 5_000, AvailableKopecks: 92_000,
	}
	if err != nil || !proto.Equal(got, want) {
		t.Fatalf("GetMonthlyLimit() = (%v, %v), want (%v, nil)", got, err, want)
	}
}

func TestGetMonthlyLimitMapsErrors(t *testing.T) {
	for _, tt := range []struct {
		name    string
		err     error
		code    codes.Code
		message string
	}{
		{"missing_user", usecase.ErrUserIDEmpty, codes.InvalidArgument, "user id is required"},
		{"canceled", context.Canceled, codes.Canceled, "request canceled"},
		{"deadline", context.DeadlineExceeded, codes.DeadlineExceeded, "request deadline exceeded"},
		{"unexpected", errors.New("private database details"), codes.Internal, "failed to get monthly limit"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			handler := benefit.NewHandler(nil, nil, nil, monthlyLimitGetterFunc(func(_ context.Context, userID string) (domain.MonthlyLimit, error) {
				if userID != "" {
					t.Errorf("nil request produced userID %q, want empty", userID)
				}
				return domain.MonthlyLimit{}, fmt.Errorf("usecase: %w", tt.err)
			}), nil)
			got, err := handler.GetMonthlyLimit(t.Context(), nil)
			st := status.Convert(err)
			if got != nil || st.Code() != tt.code || st.Message() != tt.message {
				t.Fatalf("GetMonthlyLimit() = (%v, %v), want nil response and %s: %q", got, err, tt.code, tt.message)
			}
		})
	}
}
