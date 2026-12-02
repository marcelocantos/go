// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid

// RoundingDirection is a rounding direction. Five of the seven values are
// the rounding-direction attributes of IEEE 754-2019 (clause 4.3), with its
// names. The other two are rounding directions of the General Decimal
// Arithmetic specification: RoundAwayFromZero is its round-up, which rounds
// every inexact magnitude up, and Round05Up its round-05up. A
// RoundingDirection outside the seven behaves as RoundTiesToEven. The first
// six values and their order are those of math/big's RoundingMode, and
// the rounding directions of internal/decimal and math/decimal share them,
// which the compiler relies on when it passes a direction through
// unchanged. The language
// operators use RoundTiesToEven only. See "Rounding directions" in the
// package documentation.
type RoundingDirection uint8

const (
	RoundTiesToEven     RoundingDirection = iota // roundTiesToEven (clause 4.3.1)
	RoundTiesToAway                              // roundTiesToAway (clause 4.3.1)
	RoundTowardZero                              // roundTowardZero (clause 4.3.2)
	RoundAwayFromZero                            // round-up of the General Decimal Arithmetic
	RoundTowardNegative                          // roundTowardNegative (clause 4.3.2)
	RoundTowardPositive                          // roundTowardPositive (clause 4.3.2)
	Round05Up                                    // round-05up of the General Decimal Arithmetic
)

// Status reports the conditions met by a conversion: from a character
// sequence (Parse64, Parse128), to an integer (Int64From64 and its
// relatives), or from exact parts (Round64, Round128). It is a bit set; the
// zero value Exact means the result is the exact value. Arithmetic
// operations do not return a Status: they return the IEEE default result
// for every exception (clause 7) and nothing else. The conditions and
// their default results are defined in "Conditions" in the package
// documentation.
//
// Callers map a Status to their own error type. For example, a parser
// reports Syntax as a syntax error and Overflow as a range error, as
// strconv.ParseFloat does, and ignores Inexact and Underflow.
type Status uint8

// Exact is the zero Status: the result is the exact value.
const Exact Status = 0

const (
	// Inexact is set when the result differs from the exact value
	// (clause 7.6). It accompanies every Overflow and Underflow.
	Inexact Status = 1 << iota

	// Overflow is set when the rounded value's magnitude is too large for
	// the destination (clause 7.4). A decimal result is then the infinity
	// or the largest finite value that the mode selects; an integer result
	// is the nearest bound of the integer type.
	Overflow

	// Underflow is set when a non-zero exact value is below the smallest
	// normal magnitude, judged before rounding, and the result is inexact
	// (clause 7.5, default handling).
	Underflow

	// Invalid is set when the operation has no numeric result (clause
	// 7.2): a NaN or an infinity converted to an integer. The integer
	// result is zero for a NaN and the bound of the infinity's sign.
	Invalid

	// Syntax is set when a character sequence is not a decimal numeral or
	// a special value in the accepted grammar; the decimal result is the
	// canonical quiet NaN.
	Syntax
)

// Round64 is the rounding routine of the package, exposed for callers that
// hold an exact value in parts: the compiler encoding a constant whose
// exact value it has reduced, and the string parser. The general
// rounding implementation is round64 in arith64.go. Fixed-quantum
// operations with bounded coefficients use its shared roundFinite64
// helper; the comments of both document their preconditions.
//
// The input describes the exact value v = (-1)^neg × (coeff + f) × 10^exp,
// where f is zero when sticky is false and an unspecified fraction with
// 0 < f < 1 when sticky is true. The coefficient may be any uint64 and the
// exponent any int. A caller holding more digits than fit keeps them in
// coeff as far as it can and folds the rest into sticky; a caller with an
// inexact value must keep at least one digit beyond the destination
// precision (a round digit) in coeff, because sticky records only that f
// is non-zero, not its size.
//
// The result is v rounded to decimal64 in the given mode, with the
// preferred exponent exp, under the rules of the package documentation
// ("Rounding from exact parts" and the sections it refers to), and the
// Status reports Inexact, Overflow and Underflow as they occur.
func Round64(neg bool, coeff uint64, exp int, sticky bool, mode RoundingDirection) (uint64, Status) {
	return roundParts64(neg, wide64{Lo: coeff}, exp, sticky, mode)
}

// RoundWide64 is Round64 for a coefficient of up to 128 bits, which may hold
// more digits than a uint64: the parts of a decimal128 or of an
// arbitrary-precision value rounded to decimal64 in one step.
func RoundWide64(neg bool, coeff Uint128, exp int, sticky bool, mode RoundingDirection) (uint64, Status) {
	return roundParts64(neg, coeff, exp, sticky, mode)
}

// Round128 is Round64 for decimal128. The coefficient may be any Uint128.
func Round128(neg bool, coeff Uint128, exp int, sticky bool, mode RoundingDirection) (Uint128, Status) {
	r, st := UBDRound128(neg, coeff, exp, sticky, mode)
	return fromUBD(r), st
}

// The width-independent half of the rounding routine (rule 5 of
// "Width-specific code" in the package documentation): the direction
// decision and the overflow result, which look at a digit class, a mode
// and a sign and at no coefficient. round64 and roundFinite64 in arith64.go
// and their UBD counterparts in ubd_add.go are the coefficient-dependent
// half.

// roundInc returns the increment of a truncated magnitude, 1 if it is to be
// rounded up by one unit in its last place and 0 if not: class is the
// class of the discarded part (never classZero; an exact value is not
// rounded), odd the parity of the truncated coefficient and neg the sign of
// the value (IEEE 754-2019 clause 4.3), and zeroOrFive whether the last digit
// of the truncated coefficient is 0 or 5, which only Round05Up reads: it
// increments exactly then, so that an inexact result never ends in 0 or 5.
// A RoundingDirection outside the seven behaves as RoundTiesToEven, as the
// contract says, which is why that direction is the default case and not a
// named one. Callers use roundInc64 and roundInc128, which work out
// zeroOrFive only in Round05Up.
//
// The result is a number to add, not a condition to branch on: whether a
// value rounds up is in its discarded digits, as good as random, and a
// branch on it mispredicts every other time on operands with no pattern.
// The mode is the only branch, and it does not vary. To nearest, ties to
// even, increments for a class above the half, and for the half when the
// coefficient is odd: class + odd reaches 3 in exactly those cases. Ties
// away increments from the half up, the classes with the high bit set.
func roundInc(class digitClass, mode RoundingDirection, neg, odd, zeroOrFive bool) uint64 {
	switch mode {
	case RoundTiesToAway:
		return uint64(class >> 1)
	case RoundTowardZero:
		return 0
	case RoundAwayFromZero:
		return 1
	case RoundTowardPositive:
		return b2u(!neg)
	case RoundTowardNegative:
		return b2u(neg)
	case Round05Up:
		return b2u(zeroOrFive)
	}
	return (uint64(class) + b2u(odd) + 1) >> 2
}

// roundInc64 is roundInc for the truncated coefficient q of a decimal64.
func roundInc64(class digitClass, mode RoundingDirection, neg bool, q coef64) uint64 {
	return roundInc(class, mode, neg, cOdd64(q), mode == Round05Up && q%5 == 0)
}

// roundInc128 is roundInc for the truncated coefficient q of a decimal128.
// As 2^64 leaves 1 modulo 5, q is a multiple of 5 exactly when the sum of
// its words' residues is.
func roundInc128(class digitClass, mode RoundingDirection, neg bool, q coef128) uint64 {
	return roundInc(class, mode, neg, cOdd128(q), mode == Round05Up && (q.Hi%5+q.Lo%5)%5 == 0)
}

// b2u returns 1 for true and 0 for false; the compiler emits no branch.
func b2u(b bool) uint64 {
	var u uint64
	if b {
		u = 1
	}
	return u
}

// overflowsToInf reports whether an overflow of sign neg delivers the
// infinity of that sign in mode; otherwise it delivers the largest finite
// value of that sign (IEEE 754-2019 clause 7.4; the table under "Overflow"
// in the package documentation). Round05Up overflows as round-down does,
// as the General Decimal Arithmetic specifies.
func overflowsToInf(mode RoundingDirection, neg bool) bool {
	switch mode {
	case RoundTowardZero, Round05Up:
		return false
	case RoundTowardPositive:
		return !neg
	case RoundTowardNegative:
		return neg
	}
	return true
}

// errRoundRange is the panic value of pack64 and ubdPack128 when a rounding
// routine hands them a coefficient or exponent outside the format, which
// is an internal bug.
const errRoundRange = "internal/bid: rounded result outside the format"

// maxWideDigits bounds the decimal digits of a wide64 or wide128: the
// larger, a Uint256, is below 10^78. round64 and ubdRoundFloor128 clamp an
// exponent far outside the format to within this many places of it, so
// that no exponent arithmetic can overflow an int and no shift count
// exceeds what the digit primitives need; the clamp preserves the result
// because a value that far out overflows, or underflows to nothing, in
// every mode.
const maxWideDigits = len(pow10tab256)
