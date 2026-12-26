package security

import "errors"

var ErrInvalidBetAmount = errors.New("invalid bet amount")

// ValidateBetAmount مبلغ شرط را در محدوده مجاز بررسی می‌کند.
func ValidateBetAmount(amount, min, max int64) error {
	if amount < min || amount > max {
		return ErrInvalidBetAmount
	}
	return nil
}
