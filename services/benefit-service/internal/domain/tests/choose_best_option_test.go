package domain_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
)

func TestChooseBestOption(t *testing.T) {
	cashback := domain.OptionResult{
		PayableKop: 100_000, CashbackKop: 5_000,
		PersonalizationStatus: domain.PersonalizationApplied,
	}
	discount := domain.OptionResult{DiscountKop: 2_000, PayableKop: 98_000}
	capped := cashback
	capped.CashbackKop = 2_000

	for _, tt := range []struct {
		name  string
		limit int64
		want  domain.OptionResult
	}{
		{"enough_limit", 6_000, cashback},
		{"discount_wins_after_cap", 1_000, discount},
		{"zero_limit", 0, discount},
		{"tie_keeps_first_and_caps_cashback", 2_000, capped},
	} {
		t.Run(tt.name, func(t *testing.T) {
			options := []domain.OptionResult{cashback, discount}
			original := slices.Clone(options)
			got, err := domain.ChooseBestOption(options, tt.limit)
			if err != nil || got != tt.want {
				t.Fatalf("ChooseBestOption() = (%+v, %v), want (%+v, nil)", got, err, tt.want)
			}
			if !slices.Equal(options, original) {
				t.Errorf("ChooseBestOption changed input: got %+v, want %+v", options, original)
			}
		})
	}
}

func TestChooseBestOptionInvalidInput(t *testing.T) {
	for _, tt := range []struct {
		name    string
		options []domain.OptionResult
		limit   int64
		want    error
	}{
		{"no_options", nil, 1_000, domain.ErrNoOptions},
		{"negative_limit", []domain.OptionResult{{CashbackKop: 100}}, -1, domain.ErrInvalidRemainingLimit},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := domain.ChooseBestOption(tt.options, tt.limit)
			if got != (domain.OptionResult{}) || !errors.Is(err, tt.want) {
				t.Fatalf("ChooseBestOption() = (%+v, %v), want empty result and %v", got, err, tt.want)
			}
		})
	}
}
