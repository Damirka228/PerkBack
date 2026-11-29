package usecase

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
)

type UserProvider interface {
	GetProfile(ctx context.Context, userID string) (domain.UserProfile, error)
}

type OptionsProvider interface {
	GetOptions(ctx context.Context, input CalculateInput) ([]BestVariant, error)
}

type CashbackReserver interface {
	ReserveCashback(ctx context.Context, orderID, userID string, periodStart time.Time, options []domain.OptionResult) (domain.CashbackReservation, error)
	GetReservationByOrderID(ctx context.Context, orderID string) (domain.CashbackReservation, error)
}

type CashbackSetter interface {
	ConfirmCashback(ctx context.Context, orderID, userID string) (int64, error)
	CancelCashback(ctx context.Context, orderID, userID string) error
}

type MonthlyLimitReader interface {
	GetMonthlyLimit(ctx context.Context, userID string, periodStart time.Time) (domain.MonthlyLimit, error)
}

type CashbackHistoryReader interface {
	ListCashbackReservations(ctx context.Context, userID string, limit int, cursor *domain.CashbackHistoryCursor) ([]domain.CashbackHistoryEntry, error)
}

type Service struct {
	optionsProvider         OptionsProvider
	cashbackReserver        CashbackReserver
	cashbackSetter          CashbackSetter
	userProvider            UserProvider
	monthlyLimitReader      MonthlyLimitReader
	cashbackHistoryReader   CashbackHistoryReader
	selectedCategoryRateBPS int64
	timeNow                 func() time.Time
}

func NewService(
	optionsProvider OptionsProvider,
	cashbackReserver CashbackReserver,
	cashbackSetter CashbackSetter,
	userProvider UserProvider,
	monthlyLimitReader MonthlyLimitReader,
	cashbackHistoryReader CashbackHistoryReader,
	selectedCategoryRateBPS int64,
) *Service {
	return &Service{
		optionsProvider:         optionsProvider,
		cashbackReserver:        cashbackReserver,
		cashbackSetter:          cashbackSetter,
		userProvider:            userProvider,
		selectedCategoryRateBPS: selectedCategoryRateBPS,
		monthlyLimitReader:      monthlyLimitReader,
		cashbackHistoryReader:   cashbackHistoryReader,
		timeNow:                 time.Now,
	}
}

func (s *Service) Calculate(ctx context.Context, input CalculateInput) (domain.OptionResult, error) {
	options, err := s.calculateOptions(ctx, input)
	if err != nil {
		return domain.OptionResult{}, err
	}
	return domain.ChooseBestOption(options, input.PurchaseAmountKop)
}

func (s *Service) calculateOptions(ctx context.Context, input CalculateInput) ([]domain.OptionResult, error) {
	status := domain.PersonalizationNotApplied
	if err := validateCalculate(input); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	profile, err := s.userProvider.GetProfile(ctx, input.UserID)
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context error: %w", err)
	}
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrProfileNotFound):
			profile = domain.UserProfile{}

		case errors.Is(err, domain.ErrUserServiceUnavailable):
			profile = domain.UserProfile{}
			status = domain.PersonalizationUnavailable

		default:
			return nil, fmt.Errorf("get profile: %w", err)
		}
	}
	variants, err := s.optionsProvider.GetOptions(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("error get list variant:%w", err)
	}

	if len(variants) == 0 {
		return nil, fmt.Errorf("variants list is empty")
	}

	categorySelected := slices.Contains(profile.SelectedCategoryIDs, input.CategoryID)
	if categorySelected {
		status = domain.PersonalizationApplied
	}

	var results []domain.OptionResult
	for _, variant := range variants {
		rateBPS, err := domain.ApplyCategoryRate(variant.RateBPS, s.selectedCategoryRateBPS, categorySelected)
		if err != nil {
			return nil, fmt.Errorf("apply category rate: %w", err)
		}
		res, err := domain.CalculateOptions(input.PurchaseAmountKop, variant.DiscountKop, rateBPS)
		if err != nil {
			return nil, fmt.Errorf("calculate options: %w", err)
		}
		res.PersonalizationStatus = status
		results = append(results, res)
	}
	return results, nil
}

func (s *Service) ConfirmCashback(ctx context.Context, orderID, userID string) (int64, error) {
	if err := validateReservations(orderID, userID); err != nil {
		return 0, fmt.Errorf("error validate: %w", err)
	}
	amount, err := s.cashbackSetter.ConfirmCashback(ctx, orderID, userID)
	if err != nil {
		return 0, fmt.Errorf("err confirm cashback: %w", err)
	}
	return amount, nil
}

func (s *Service) CancelCashback(ctx context.Context, orderID, userID string) error {
	if err := validateReservations(orderID, userID); err != nil {
		return fmt.Errorf("error validate: %w", err)
	}
	if err := s.cashbackSetter.CancelCashback(ctx, orderID, userID); err != nil {
		return fmt.Errorf("cancel order: %w", err)
	}
	return nil
}

func (s *Service) GetMonthlyLimit(ctx context.Context, userID string) (domain.MonthlyLimit, error) {
	if strings.TrimSpace(userID) == "" {
		return domain.MonthlyLimit{}, ErrUserIDEmpty
	}
	now := s.timeNow().UTC()
	periodStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	limit, err := s.monthlyLimitReader.GetMonthlyLimit(ctx, userID, periodStart)
	if errors.Is(err, domain.ErrMonthlyLimitNotFound) {
		return domain.MonthlyLimit{
			PeriodStart: periodStart,
			LimitKop:    domain.DefaultMonthlyLimitKop,
		}, nil
	}
	if err != nil {
		return domain.MonthlyLimit{}, fmt.Errorf("get monthly limit: %w", err)
	}
	return limit, nil
}
