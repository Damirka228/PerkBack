package benefit

import (
	"context"
	"time"

	benefitv1 "github.com/Damirka228/PerkBack/gen/go/benefit/v1"
	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
	"github.com/Damirka228/PerkBack/services/benefit-service/internal/usecase"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Calculator interface {
	Calculate(ctx context.Context, input usecase.CalculateInput) (domain.OptionResult, error)
}

type CashbackReserver interface {
	ReserveCashback(ctx context.Context, orderID string, input usecase.CalculateInput) (domain.CashbackReservation, error)
}

type CashbackSetter interface {
	ConfirmCashback(ctx context.Context, orderID, userID string) (int64, error)
	CancelCashback(ctx context.Context, orderID, userID string) error
}

type MonthlyLimitGetter interface {
	GetMonthlyLimit(ctx context.Context, userID string) (domain.MonthlyLimit, error)
}

type CashbackHistoryLister interface {
	ListCashbackReservations(ctx context.Context, userID string, pageSize int, pageToken string) (usecase.CashbackHistoryPage, error)
}

type Handler struct {
	benefitv1.UnimplementedBenefitServiceServer
	calculator         Calculator
	reserver           CashbackReserver
	setter             CashbackSetter
	monthlyLimitGetter MonthlyLimitGetter
	historyLister      CashbackHistoryLister
}

func NewHandler(
	calculator Calculator,
	reserver CashbackReserver,
	setter CashbackSetter,
	monthlyLimitGetter MonthlyLimitGetter,
	historyLister CashbackHistoryLister,
) *Handler {
	return &Handler{
		calculator:         calculator,
		reserver:           reserver,
		setter:             setter,
		monthlyLimitGetter: monthlyLimitGetter,
		historyLister:      historyLister,
	}
}

func (h *Handler) CalculateBenefit(ctx context.Context, req *benefitv1.CalculateBenefitRequest) (*benefitv1.CalculateBenefitResponse, error) {
	input := usecase.CalculateInput{
		UserID:            req.GetUserId(),
		ShopID:            req.GetShopId(),
		CategoryID:        req.GetCategoryId(),
		PurchaseAmountKop: req.GetPurchaseAmountKopecks(),
	}

	result, err := h.calculator.Calculate(ctx, input)
	if err != nil {
		return nil, calculateError(err)
	}

	var personalizationStatus benefitv1.PersonalizationStatus
	switch result.PersonalizationStatus {
	case domain.PersonalizationApplied:
		personalizationStatus = benefitv1.PersonalizationStatus_PERSONALIZATION_STATUS_APPLIED
	case domain.PersonalizationNotApplied:
		personalizationStatus = benefitv1.PersonalizationStatus_PERSONALIZATION_STATUS_NOT_APPLIED
	case domain.PersonalizationUnavailable:
		personalizationStatus = benefitv1.PersonalizationStatus_PERSONALIZATION_STATUS_UNAVAILABLE
	default:
		personalizationStatus = benefitv1.PersonalizationStatus_PERSONALIZATION_STATUS_UNSPECIFIED
	}

	return &benefitv1.CalculateBenefitResponse{
		PurchaseAmountKopecks: input.PurchaseAmountKop,
		DiscountKopecks:       result.DiscountKop,
		PayableKopecks:        result.PayableKop,
		CashbackKopecks:       result.CashbackKop,
		PersonalizationStatus: personalizationStatus,
	}, nil
}

func (h *Handler) ReserveCashback(ctx context.Context, req *benefitv1.ReserveCashbackRequest) (*benefitv1.ReserveCashbackResponse, error) {
	input := usecase.CalculateInput{
		UserID:            req.GetUserId(),
		ShopID:            req.GetShopId(),
		CategoryID:        req.GetCategoryId(),
		PurchaseAmountKop: req.GetPurchaseAmountKopecks(),
	}
	reservation, err := h.reserver.ReserveCashback(ctx, req.GetOrderId(), input)
	if err != nil {
		return nil, reservError(err)
	}
	resp := &benefitv1.ReserveCashbackResponse{
		ReservedCashbackKopecks: reservation.AmountKop,
	}
	if reservation.Result != nil {
		resp.DiscountKopecks = &reservation.Result.DiscountKop
		resp.PayableKopecks = &reservation.Result.PayableKop
	}
	return resp, nil
}

func (h *Handler) ConfirmCashback(ctx context.Context, req *benefitv1.ConfirmCashbackRequest) (*benefitv1.ConfirmCashbackResponse, error) {
	amount, err := h.setter.ConfirmCashback(ctx, req.GetOrderId(), req.GetUserId())
	if err != nil {
		return nil, confirmError(err)
	}
	return &benefitv1.ConfirmCashbackResponse{
		CreditedCashbackKopecks: amount,
	}, nil
}

func (h *Handler) CancelCashback(ctx context.Context, req *benefitv1.CancelCashbackRequest) (*benefitv1.CancelCashbackResponse, error) {
	if err := h.setter.CancelCashback(ctx, req.GetOrderId(), req.GetUserId()); err != nil {
		return nil, cancelError(err)
	}
	return &benefitv1.CancelCashbackResponse{}, nil
}

func (h *Handler) GetMonthlyLimit(ctx context.Context, req *benefitv1.GetMonthlyLimitRequest) (*benefitv1.GetMonthlyLimitResponse, error) {
	limit, err := h.monthlyLimitGetter.GetMonthlyLimit(ctx, req.GetUserId())
	if err != nil {
		return nil, monthlyLimitError(err)
	}
	return &benefitv1.GetMonthlyLimitResponse{
		PeriodStart:      limit.PeriodStart.Format(time.DateOnly),
		LimitKopecks:     limit.LimitKop,
		ReservedKopecks:  limit.ReservedKop,
		CreditedKopecks:  limit.CreditedKop,
		AvailableKopecks: limit.LimitKop - limit.ReservedKop - limit.CreditedKop,
	}, nil
}

func (h *Handler) ListCashbackReservations(ctx context.Context, req *benefitv1.ListCashbackReservationsRequest) (*benefitv1.ListCashbackReservationsResponse, error) {
	page, err := h.historyLister.ListCashbackReservations(ctx, req.GetUserId(), int(req.GetPageSize()), req.GetPageToken())
	if err != nil {
		return nil, historyError(err)
	}

	resp := &benefitv1.ListCashbackReservationsResponse{
		Reservations:  make([]*benefitv1.CashbackHistoryEntry, 0, len(page.Entries)),
		NextPageToken: page.NextPageToken,
	}
	for _, entry := range page.Entries {
		reservation, err := toProtoHistoryEntry(entry)
		if err != nil {
			return nil, historyError(err)
		}
		resp.Reservations = append(resp.Reservations, reservation)
	}
	return resp, nil
}

func toProtoHistoryEntry(entry domain.CashbackHistoryEntry) (*benefitv1.CashbackHistoryEntry, error) {
	reservation := &benefitv1.CashbackHistoryEntry{
		OrderId:       entry.OrderID,
		PeriodStart:   entry.PeriodStart.Format(time.DateOnly),
		AmountKopecks: entry.AmountKop,
		Status:        entry.Status,
	}
	if entry.CreatedAt != nil {
		reservation.CreatedAt = timestamppb.New(*entry.CreatedAt)
		if err := reservation.CreatedAt.CheckValid(); err != nil {
			return nil, err
		}
	}
	if entry.Result != nil {
		reservation.DiscountKopecks = &entry.Result.DiscountKop
		reservation.PayableKopecks = &entry.Result.PayableKop
	}
	return reservation, nil
}
