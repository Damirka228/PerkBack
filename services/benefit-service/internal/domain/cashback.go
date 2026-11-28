package domain

import (
	"fmt"
)

func CalculateCashback(payableKop int64, rateBPS int64) (int64, error) {
	if payableKop < 0 {
		return 0, ErrInvalidAmount
	}
	if rateBPS < 0 || rateBPS > 10000 {
		return 0, ErrInvalidRate
	}

	q := payableKop / 10000
	r := payableKop % 10000

	cashback := q*rateBPS + (r*rateBPS)/10000
	return cashback, nil
}

func CalculateOptions(payableKop int64, discountKop int64, rateBPS int64) (OptionResult, error) { //подсчет выгоды
	if payableKop < 0 {
		return OptionResult{}, fmt.Errorf("err invalid amount: %w", ErrInvalidAmount)
	}
	if discountKop < 0 || discountKop > payableKop {
		return OptionResult{}, fmt.Errorf("err invalid discount: %w", ErrInvalidDiscount)
	}
	payWithDisc := payableKop - discountKop
	cashback, err := CalculateCashback(payWithDisc, rateBPS)
	if err != nil {
		return OptionResult{}, fmt.Errorf("err to get cashback: %w", err)
	}
	return OptionResult{
		DiscountKop: discountKop,
		PayableKop:  payWithDisc,
		CashbackKop: cashback,
	}, nil
}

func ChooseBestOption(options []OptionResult, remainingLimitKop int64) (OptionResult, error) {
	if len(options) == 0 {
		return OptionResult{}, ErrNoOptions
	}
	if remainingLimitKop < 0 {
		return OptionResult{}, ErrInvalidRemainingLimit
	}

	var best OptionResult
	var maxBenefit int64
	for i, option := range options {
		option.CashbackKop = min(option.CashbackKop, remainingLimitKop)
		benefit := option.DiscountKop + option.CashbackKop
		if i == 0 || benefit > maxBenefit {
			best = option
			maxBenefit = benefit
		}
	}
	return best, nil
}
