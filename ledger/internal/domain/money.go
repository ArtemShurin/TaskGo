package domain

import (
	"errors"
	"math/big"
	"regexp"
)

// Keep the original decimal until it has been checked in whole cents.
// Bound both mantissa and exponent before allocating arbitrary precision values.
var decimal = regexp.MustCompile("^-?[0-9]+([.][0-9]+)?([eE][+-]?[0-9]{1,3})?$")

func ParseCents(raw string) (int64, error) {
	if len(raw) > 64 || !decimal.MatchString(raw) {
		return 0, errors.New("invalid decimal amount")
	}
	n, ok := new(big.Rat).SetString(raw)
	if !ok {
		return 0, errors.New("invalid decimal amount")
	}
	n.Mul(n, big.NewRat(100, 1))
	if !n.IsInt() {
		return 0, errors.New("amount must have at most two decimal places")
	}
	if !n.Num().IsInt64() || n.Num().Int64() >= maxAmount*100 || n.Num().Int64() <= -maxAmount*100 {
		return 0, errors.New("amount is too large")
	}
	return n.Num().Int64(), nil
}
