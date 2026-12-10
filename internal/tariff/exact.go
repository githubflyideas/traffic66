package tariff

import "math/big"

// Decimal parses a plain decimal string ("12", "0.005") into an exact
// rational, with the limits a rule's numbers have.
func Decimal(s string) (*big.Rat, error) { return dec(s) }

// Money turns an amount in the currency's major unit into whole smallest
// units (cents, fen), rounding half up, the way every line of a bill is.
func Money(q *big.Rat, exponent int) (int64, error) { return money(q, exponent) }
