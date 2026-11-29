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
	"google.golang.org/protobuf/types/known/timestamppb"
)

type historyListerFunc func(context.Context, string, int, string) (usecase.CashbackHistoryPage, error)

func (f historyListerFunc) ListCashbackReservations(ctx context.Context, userID string, pageSize int, pageToken string) (usecase.CashbackHistoryPage, error) {
	return f(ctx, userID, pageSize, pageToken)
}

func TestListCashbackReservationsMapsRequestAndResponse(t *testing.T) {
	ctx := t.Context()
	period := time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)
	createdAt := time.Date(2026, time.November, 2, 13, 0, 0, 123_456_000, time.UTC)
	handler := benefit.NewHandler(nil, nil, nil, nil, historyListerFunc(func(gotCtx context.Context, userID string, pageSize int, pageToken string) (usecase.CashbackHistoryPage, error) {
		if gotCtx != ctx || userID != "user-1" || pageSize != 2 || pageToken != "previous-token" {
			t.Errorf("unexpected usecase arguments: context matches=%t, userID=%q, pageSize=%d, pageToken=%q",
				gotCtx == ctx, userID, pageSize, pageToken)
		}
		return usecase.CashbackHistoryPage{
			Entries: []domain.CashbackHistoryEntry{
				{
					OrderID: "order-1", PeriodStart: period, CreatedAt: &createdAt, AmountKop: 5_000, Status: "credited",
					Result: &domain.ReservationResult{PayableKop: 100_000, ReservedCashbackKop: 5_000},
				},
				{OrderID: "legacy", PeriodStart: period, AmountKop: 500, Status: "canceled"},
			},
			NextPageToken: "next-token",
		}, nil
	}))

	got, err := handler.ListCashbackReservations(ctx, &benefitv1.ListCashbackReservationsRequest{
		UserId: "user-1", PageSize: 2, PageToken: "previous-token",
	})
	want := &benefitv1.ListCashbackReservationsResponse{
		Reservations: []*benefitv1.CashbackHistoryEntry{
			{
				OrderId: "order-1", PeriodStart: "2026-11-01", CreatedAt: timestamppb.New(createdAt),
				AmountKopecks: 5_000, Status: "credited", DiscountKopecks: proto.Int64(0), PayableKopecks: proto.Int64(100_000),
			},
			{OrderId: "legacy", PeriodStart: "2026-11-01", AmountKopecks: 500, Status: "canceled"},
		},
		NextPageToken: "next-token",
	}
	if err != nil || !proto.Equal(got, want) {
		t.Fatalf("ListCashbackReservations() = (%v, %v), want (%v, nil)", got, err, want)
	}
}

func TestListCashbackReservationsMapsErrors(t *testing.T) {
	for _, tt := range []struct {
		name    string
		err     error
		code    codes.Code
		message string
	}{
		{"empty_user", usecase.ErrUserIDEmpty, codes.InvalidArgument, "user id is required"},
		{"invalid_page_size", usecase.ErrInvalidPageSize, codes.InvalidArgument, usecase.ErrInvalidPageSize.Error()},
		{"invalid_token", usecase.ErrInvalidPageToken, codes.InvalidArgument, "invalid page token"},
		{"canceled", context.Canceled, codes.Canceled, "request canceled"},
		{"deadline", context.DeadlineExceeded, codes.DeadlineExceeded, "request deadline exceeded"},
		{"unexpected", errors.New("private database details"), codes.Internal, "failed to list cashback history"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			handler := benefit.NewHandler(nil, nil, nil, nil, historyListerFunc(func(_ context.Context, userID string, pageSize int, pageToken string) (usecase.CashbackHistoryPage, error) {
				if userID != "" || pageSize != 0 || pageToken != "" {
					t.Errorf("nil request produced userID=%q, pageSize=%d, pageToken=%q", userID, pageSize, pageToken)
				}
				return usecase.CashbackHistoryPage{}, fmt.Errorf("usecase: %w", tt.err)
			}))
			got, err := handler.ListCashbackReservations(t.Context(), nil)
			st := status.Convert(err)
			if got != nil || st.Code() != tt.code || st.Message() != tt.message {
				t.Fatalf("ListCashbackReservations() = (%v, %v), want nil response and %s: %q", got, err, tt.code, tt.message)
			}
		})
	}
}
