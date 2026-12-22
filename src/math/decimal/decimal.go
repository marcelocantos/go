// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.decimal

// Package decimal provides functions for the decimal floating-point types
// decimal64 and decimal128, the counterparts of package math's functions for
// float64, and the operations IEEE 754 defines for decimal arithmetic that
// the operators don't provide: quantizing, reducing, rounding in an
// explicit direction, the quantum of a value, and reading and writing the
// payload of a NaN.
//
// For fixed-scale arithmetic, such as money in cents, it adds what IEEE 754
// leaves out: the [RoundAwayFromZero] and [Round05Up] rounding directions,
// division rounded once to a quantum ([QuoQuantize]), and taking a value
// apart into its coefficient and exponent and putting it back together
// ([Decompose] and [Compose]).
//
// It also provides the square root, the powers, the exponentials and the
// logarithms, and the trigonometric and hyperbolic functions and their
// inverses. Those are correctly rounded: each returns the value of its
// type nearest to the exact result, with ties to even. They are slower
// than the arithmetic, hundreds of nanoseconds to a few microseconds a
// call (tens of microseconds for sin, cos and tan of an argument beyond
// 10^38), and they do not allocate, except for the rare result so close to
// a rounding boundary that it takes many times the usual precision to
// tell which side it is on.
//
// Each function is generic over [Decimal] and computes in the format of its
// type argument, so a decimal64 result is rounded once, as a decimal64, not
// computed in decimal128 and narrowed. The arithmetic is internal/bid's,
// which also does the arithmetic of the operators.
package decimal

import impl "internal/decimal"

// Decimal is the set of decimal floating-point types.
type Decimal interface {
	~decimal64 | ~decimal128
}

// Decimal limit values, as [math.MaxFloat64] and [math.SmallestNonzeroFloat64]
// are for the floats. Max is the largest finite value of the type and
// SmallestNonzero the least positive one, a subnormal.
const (
	MaxDecimal64             = 9.999999999999999e384
	SmallestNonzeroDecimal64 = 1e-398

	MaxDecimal128             = 9.999999999999999999999999999999999e6144
	SmallestNonzeroDecimal128 = 1e-6176
)

// A RoundingDirection determines how a result that is not exactly
// representable is rounded: it is IEEE 754-2019's rounding-direction
// attribute (clause 4.3), given to each function that rounds rather than
// held as a mode. The operators always round to nearest, ties to even.
type RoundingDirection byte

// The rounding directions: the five of IEEE 754-2019, with its names, and
// two of the General Decimal Arithmetic specification. RoundAwayFromZero
// rounds every inexact magnitude up ("round up to the next cent").
// Round05Up rounds toward zero, except that an inexact result whose last
// digit would be 0 or 5 is rounded away from zero; an inexact result then
// never ends in 0 or 5, so rounding it again later, to fewer digits and in
// any direction, gives the result of rounding the exact value once. The
// first six values are those of math/big's RoundingMode.
const (
	RoundTiesToEven     RoundingDirection = iota // to nearest, ties to even
	RoundTiesToAway                              // to nearest, ties away from zero
	RoundTowardZero                              // toward zero
	RoundAwayFromZero                            // away from zero
	RoundTowardNegative                          // toward -Inf
	RoundTowardPositive                          // toward +Inf
	Round05Up                                    // toward zero, or away when the last digit would be 0 or 5
)

// String returns the name of the direction.
func (rd RoundingDirection) String() string {
	switch rd {
	case RoundTiesToEven:
		return "RoundTiesToEven"
	case RoundTiesToAway:
		return "RoundTiesToAway"
	case RoundTowardZero:
		return "RoundTowardZero"
	case RoundAwayFromZero:
		return "RoundAwayFromZero"
	case RoundTowardNegative:
		return "RoundTowardNegative"
	case RoundTowardPositive:
		return "RoundTowardPositive"
	case Round05Up:
		return "Round05Up"
	}
	return "RoundingDirection(" + itoa(int(rd)) + ")"
}

// itoa formats a small non-negative integer; the package does not import strconv.
func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

// NaN returns an IEEE 754 "not-a-number" value of type D.
func NaN[D Decimal]() D { return impl.NaN[D]() }

// Inf returns positive infinity if sign >= 0, negative infinity if sign < 0.
func Inf[D Decimal](sign int) D { return impl.Inf[D](sign) }

// IsNaN reports whether x is an IEEE 754 "not-a-number" value.
func IsNaN[D Decimal](x D) bool { return impl.IsNaN[D](x) }

// IsInf reports whether x is an infinity, according to sign.
// If sign > 0, IsInf reports whether x is positive infinity.
// If sign < 0, IsInf reports whether x is negative infinity.
// If sign == 0, IsInf reports whether x is either infinity.
func IsInf[D Decimal](x D, sign int) bool { return impl.IsInf[D](x, sign) }

// Payload returns the payload of the NaN x (the getPayload operation of
// IEEE 754-2019 clause 9.7): the non-negative integer it carries, as a value
// of type D with exponent 0. The sign of x and whether it is signaling do
// not matter. A NaN's payload survives the arithmetic that propagates the
// NaN, and widening or narrowing keeps its value when the narrower format
// can hold it; otherwise it becomes 0.
//
// Payload returns -1 if x is not a NaN, which no payload is.
func Payload[D Decimal](x D) D { return impl.Payload[D](x) }

// NaNWithPayload returns a quiet NaN of type D whose payload is payload (the
// setPayload operation of IEEE 754-2019 clause 9.7). The payload must be an
// integer from 0 to 10^15-1 for decimal64, or to 10^33-1 for decimal128; its
// exponent does not matter, so 42, 42.0 and 4.2E+1 all give payload 42.
// Payload(NaNWithPayload(p)) == p for every such p.
//
// NaNWithPayload returns +0 if payload is not such an integer: a fraction,
// a negative number, an integer out of range, an infinity or a NaN.
func NaNWithPayload[D Decimal](payload D) D { return impl.NaNWithPayload[D](payload) }

// SignalingNaNWithPayload is NaNWithPayload, but returns a signaling NaN (the
// setPayloadSignaling operation of IEEE 754-2019 clause 9.7). Arithmetic on
// a signaling NaN returns it made quiet, with the same payload.
func SignalingNaNWithPayload[D Decimal](payload D) D { return impl.SignalingNaNWithPayload[D](payload) }

// Signbit reports whether x is negative or negative zero.
func Signbit[D Decimal](x D) bool { return impl.Signbit[D](x) }

// TotalOrder reports whether x precedes or is y in the total order of IEEE
// 754-2019 clause 5.10 (the totalOrder operation). The order is defined on
// every pair of values, NaNs included, so it can sort them:
//
//   - numerically, x < y puts x first;
//   - -0 precedes +0;
//   - members of one cohort, equal values with different exponents, are
//     ordered by exponent, the smaller first for a positive value and the
//     larger first for a negative one, so -1.0 precedes -1.00, which
//     precedes 1.00, which precedes 1.0;
//   - a NaN with a negative sign precedes every number and one with a
//     positive sign follows every number;
//   - between two NaNs, a negative sign comes first, then, for a positive
//     sign, a signaling NaN precedes a quiet one, and the reverse for a
//     negative sign; NaNs of one sign and kind are ordered by payload,
//     ascending for a positive sign and descending for a negative one.
//
// For decimal128 on every target but ppc64le, TotalOrder of two
// different values is never true both ways: it is
// antisymmetric across finite cohorts, zeros, infinities, and NaN kinds and
// canonical payloads on every target.
func TotalOrder[D Decimal](x, y D) bool { return impl.TotalOrder[D](x, y) }

// TotalCompare is [TotalOrder] as a three-way comparison, for
// [slices.SortFunc] and the like: -1, 0 or +1 as x precedes, is, or follows
// y. It is 0 only when x and y are the same value with the same exponent,
// sign and, for a NaN, kind and canonical payload.
func TotalCompare[D Decimal](x, y D) int { return impl.TotalCompare[D](x, y) }

// TotalOrderMag reports whether the magnitude of x precedes or is the
// magnitude of y in the total order: TotalOrder(Abs(x), Abs(y)) (the
// totalOrderMag operation of IEEE 754-2019 clause 5.7.2).
func TotalOrderMag[D Decimal](x, y D) bool { return impl.TotalOrderMag[D](x, y) }

// TotalCompareMag is [TotalOrderMag] as a three-way comparison, for sorting
// by magnitude with [slices.SortFunc] and the like: -1, 0 or +1 as the
// magnitude of x precedes, is, or follows the magnitude of y in the total
// order, TotalCompare(Abs(x), Abs(y)). It is 0 only when x and y differ at
// most in sign.
func TotalCompareMag[D Decimal](x, y D) int { return impl.TotalCompareMag[D](x, y) }

// IsFinite reports whether x is neither an infinity nor a NaN (the isFinite
// operation of IEEE 754-2019 clause 5.7.2).
func IsFinite[D Decimal](x D) bool { return impl.IsFinite[D](x) }

// IsZero reports whether x is a zero of either sign (isZero). It gives the
// same answer as x == 0.
func IsZero[D Decimal](x D) bool { return impl.IsZero[D](x) }

// IsNormal reports whether x is finite, non-zero and not subnormal
// (isNormal).
func IsNormal[D Decimal](x D) bool { return impl.IsNormal[D](x) }

// IsSubnormal reports whether x is finite, non-zero and smaller in magnitude
// than the smallest normal value of its type, 1e-383 for decimal64 and
// 1e-6143 for decimal128 (isSubnormal).
func IsSubnormal[D Decimal](x D) bool { return impl.IsSubnormal[D](x) }

// IsCanonical reports whether x is stored in its canonical encoding
// (isCanonical). On every target but ppc64le a decimal128 is always
// canonical: a non-canonical BID or DPD
// encoding is stored as the value IEEE 754-2019 clause 3.5.2 gives it. A
// decimal64, or a decimal128 on ppc64le, is not canonical when it was made
// from a non-canonical encoding by [BID64frombits], [BID128frombits],
// [DPD64frombits] or [DPD128frombits], or copies one through a sign
// operation. [IsCanonicalBID128] and [IsCanonicalDPD128] tell whether a
// decimal128 encoding is canonical before it is converted.
func IsCanonical[D Decimal](x D) bool { return impl.IsCanonical[D](x) }

// IsSignaling reports whether x is a signaling NaN (isSignaling). A
// signaling NaN comes from [SignalingNaNWithPayload] or from an interchange
// encoding, such as one given to [BID64frombits]. Copies and the sign
// operations keep it signaling; arithmetic returns it made quiet.
func IsSignaling[D Decimal](x D) bool { return impl.IsSignaling[D](x) }

// An IEEE754Class is one of the ten classes of IEEE 754-2019 clause 5.7.2
// into which every decimal value falls.
type IEEE754Class int

// The classes, in the order of the standard's list.
const (
	ClassSignalingNaN IEEE754Class = iota
	ClassQuietNaN
	ClassNegativeInfinity
	ClassNegativeNormal
	ClassNegativeSubnormal
	ClassNegativeZero
	ClassPositiveZero
	ClassPositiveSubnormal
	ClassPositiveNormal
	ClassPositiveInfinity
)

// String returns the class's name without its prefix, such as "QuietNaN".
func (c IEEE754Class) String() string {
	switch c {
	case ClassSignalingNaN:
		return "SignalingNaN"
	case ClassQuietNaN:
		return "QuietNaN"
	case ClassNegativeInfinity:
		return "NegativeInfinity"
	case ClassNegativeNormal:
		return "NegativeNormal"
	case ClassNegativeSubnormal:
		return "NegativeSubnormal"
	case ClassNegativeZero:
		return "NegativeZero"
	case ClassPositiveZero:
		return "PositiveZero"
	case ClassPositiveSubnormal:
		return "PositiveSubnormal"
	case ClassPositiveNormal:
		return "PositiveNormal"
	case ClassPositiveInfinity:
		return "PositiveInfinity"
	}
	if c < 0 {
		return "IEEE754Class(-" + itoa(int(-c)) + ")"
	}
	return "IEEE754Class(" + itoa(int(c)) + ")"
}

// Class returns the class of x (the class operation of IEEE 754-2019 clause
// 5.7.2). Like the other operations of that clause it is never exceptional,
// even for a signaling NaN.
func Class[D Decimal](x D) IEEE754Class { return IEEE754Class(impl.Class[D](x)) }

// Radix is the radix of the decimal formats (the radix operation of IEEE
// 754-2019 clause 5.7.2).
const Radix = 10

// Abs returns the absolute value of x, keeping its quantum.
//
// Special cases are:
//
//	Abs(±Inf) = +Inf
//	Abs(NaN) = NaN
func Abs[D Decimal](x D) D { return impl.Abs[D](x) }

// Copysign returns a value with the magnitude and quantum of f and the sign
// of sign.
func Copysign[D Decimal](f, sign D) D { return impl.Copysign[D](f, sign) }

// Dim returns the maximum of x-y or 0.
//
// Special cases are:
//
//	Dim(+Inf, +Inf) = NaN
//	Dim(-Inf, -Inf) = NaN
//	Dim(x, NaN) = Dim(NaN, x) = NaN
func Dim[D Decimal](x, y D) D { return impl.Dim[D](x, y) }

// Trunc returns the integer value of x, rounding toward zero.
func Trunc[D Decimal](x D) D { return impl.Trunc[D](x) }

// Floor returns the greatest integer value less than or equal to x.
func Floor[D Decimal](x D) D { return impl.Floor[D](x) }

// Ceil returns the least integer value greater than or equal to x.
func Ceil[D Decimal](x D) D { return impl.Ceil[D](x) }

// Round returns the nearest integer, rounding half away from zero.
func Round[D Decimal](x D) D { return impl.Round[D](x) }

// RoundToEven returns the nearest integer, rounding ties to even.
func RoundToEven[D Decimal](x D) D { return impl.RoundToEven[D](x) }

// Mod returns the floating-point remainder of x/y. The magnitude of the
// result is less than y and its sign agrees with that of x. The result is
// exact whatever the magnitude of the quotient.
//
// Special cases are:
//
//	Mod(±Inf, y) = NaN
//	Mod(NaN, y) = NaN
//	Mod(x, 0) = NaN
//	Mod(x, ±Inf) = x
//	Mod(x, NaN) = NaN
func Mod[D Decimal](x, y D) D { return impl.Mod[D](x, y) }

// Remainder returns the IEEE 754 floating-point remainder of x/y. The result
// is exact whatever the magnitude of the quotient.
//
// Special cases are:
//
//	Remainder(±Inf, y) = NaN
//	Remainder(NaN, y) = NaN
//	Remainder(x, 0) = NaN
//	Remainder(x, ±Inf) = x
//	Remainder(x, NaN) = NaN
func Remainder[D Decimal](x, y D) D { return impl.Remainder[D](x, y) }

// FMA returns x * y + z, computed with only one rounding.
func FMA[D Decimal](x, y, z D) D { return impl.FMA[D](x, y, z) }

// Quantize returns x rounded in direction rd to the quantum of y: the result
// has the exponent of y and, of the values with that exponent, the one rd
// selects for x. Quantize(x, 0.01, RoundTiesToEven) rounds x to the cent,
// and Quantize(x, 0.01, RoundTiesToAway) rounds half a cent up in magnitude.
//
// Special cases are:
//
//	Quantize(NaN, y, rd) = NaN
//	Quantize(x, NaN, rd) = NaN
//	Quantize(±Inf, ±Inf, rd) = ±Inf, with the sign of x
//	Quantize(±Inf, y, rd) = NaN, for finite y
//	Quantize(x, ±Inf, rd) = NaN, for finite x
//	Quantize(x, y, rd) = NaN, if the result does not fit the format
func Quantize[D Decimal](x, y D, rd RoundingDirection) D {
	return impl.QuantizeMode[D](x, y, impl.RoundingDirection(rd))
}

// QuoQuantize returns x / y rounded once, in direction rd, to the quantum of
// q: the result has the exponent of q and, of the values with that exponent,
// the one rd selects for the exact quotient. QuoQuantize(x, 12, 0.01,
// RoundTiesToAway) divides by twelve and rounds half a cent up in magnitude.
//
// It differs from Quantize(x/y, q, rd) by rounding once. The operator
// rounds the quotient to the precision of D first, and that rounding can
// move it onto the half the second rounding decides: in decimal64,
// 2.009999999999999 / 2 is 1.0049999999999995, which the operator rounds to
// 1.005000000000000 and Quantize then rounds half up to 1.01, while
// QuoQuantize rounds the exact quotient to 1.00. With q = 1 and
// RoundTowardZero it is integer division: QuoQuantize(17, 5, 1,
// RoundTowardZero) is 3.
//
// The sign and coefficient of q are ignored. Special cases are those of
// dividing and then quantizing:
//
//	QuoQuantize(x, y, q, rd) = NaN, if the result does not fit the format
//	QuoQuantize(±Inf, ±Inf, q, rd) = NaN
//	QuoQuantize(0, 0, q, rd) = NaN
//	QuoQuantize(x, 0, q, rd) = NaN, for finite x != 0 and finite q
//	QuoQuantize(x, 0, ±Inf, rd) = ±Inf, for finite x != 0
//	QuoQuantize(±Inf, y, ±Inf, rd) = ±Inf, for finite y
//	QuoQuantize(±Inf, y, q, rd) = NaN, for finite y and finite q
//	QuoQuantize(x, ±Inf, q, rd) = ±0 with the exponent of q, for finite x and finite q
//	QuoQuantize(x, y, ±Inf, rd) = NaN, for a finite quotient
//	QuoQuantize(x, y, q, rd) = NaN, if x, y or q is a NaN
func QuoQuantize[D Decimal](x, y, q D, rd RoundingDirection) D {
	return impl.QuoQuantize[D](x, y, q, impl.RoundingDirection(rd))
}

// Decompose returns the sign, coefficient and exponent of a finite x, so
// that x = (-1)^neg × (hi × 2^64 + lo) × 10^exp, and ok true. The
// coefficient has at most 16 digits for a decimal64, whose hi is always
// zero, and at most 34 for a decimal128. The exponent is that of x's last
// digit, so Decompose(1.50) is 150 and -2, the parts of a SQL NUMERIC, an
// Arrow or BSON decimal, or a coefficient and scale in another library. A
// zero keeps its sign and exponent. For an infinity or a NaN, Decompose
// returns zeros and ok false.
func Decompose[D Decimal](x D) (neg bool, hi, lo uint64, exp int, ok bool) {
	return impl.Decompose[D](x)
}

// Compose returns the value of type D nearest to (-1)^neg × (hi × 2^64 + lo)
// × 10^exp, with ties to even, as parsing the same digits does: a
// coefficient with more digits than D holds is rounded once, a value too
// large is an infinity and one too small rounds to a subnormal or zero. An
// exact value keeps exp as its exponent, so Compose of the parts that
// Decompose returns gives back every finite canonical x of type D.
func Compose[D Decimal](neg bool, hi, lo uint64, exp int) D {
	return impl.Compose[D](neg, hi, lo, exp)
}

// SameQuantum reports whether x and y have the same quantum, the exponent of
// their last digit. Two NaNs have the same quantum, and so do two infinities.
func SameQuantum[D Decimal](x, y D) bool { return impl.SameQuantum[D](x, y) }

// Quantum returns the quantum of x, the value of one unit in its last digit
// (the quantum operation of IEEE 754-2019 clause 5.3.2): 1 × 10^e, where e is
// the exponent of x, as a positive value of type D with exponent e.
// Quantum(1.50) is 0.01, Quantum(-5E+3) is 1E+3 and Quantum(0.00) is 0.01.
// Quantize(x, Quantum(y)) is Quantize(x, y) for every finite y.
//
// Special cases are:
//
//	Quantum(±Inf) = +Inf
//	Quantum(NaN) = NaN, with the payload of the NaN operand
func Quantum[D Decimal](x D) D { return impl.Quantum[D](x) }

// Reduce returns x with its trailing zeros removed: the value of x with the
// largest exponent at which it is representable. Reduce(1.50) is 1.5, and
// Reduce of any zero is a zero with exponent 0 and the sign of x.
func Reduce[D Decimal](x D) D { return impl.Reduce[D](x) }

// Sqrt returns the square root of x, correctly rounded. An exact root
// has the exponent nearest to half that of x: Sqrt(2.25) is 1.5 and
// Sqrt(4.00) is 2.0.
//
// Special cases are:
//
//	Sqrt(+Inf) = +Inf
//	Sqrt(±0) = ±0
//	Sqrt(x < 0) = NaN
//	Sqrt(NaN) = NaN
func Sqrt[D Decimal](x D) D { return impl.Sqrt[D](x) }

// Exp returns e**x, the base-e exponential of x, correctly rounded.
//
// Special cases are:
//
//	Exp(+Inf) = +Inf
//	Exp(-Inf) = 0
//	Exp(±0) = 1
//	Exp(NaN) = NaN
//
// Very large values overflow to +Inf and very small values underflow to
// 0.
func Exp[D Decimal](x D) D { return impl.Exp[D](x) }

// Log returns the natural logarithm of x, correctly rounded.
//
// Special cases are:
//
//	Log(+Inf) = +Inf
//	Log(1) = 0
//	Log(±0) = -Inf
//	Log(x < 0) = NaN
//	Log(NaN) = NaN
func Log[D Decimal](x D) D { return impl.Log[D](x) }

// Log10 returns the decimal logarithm of x, correctly rounded. The
// logarithm of a power of ten is exact: Log10(1000) is 3 and Log10(0.01)
// is -2. The special cases are the same as for [Log].
func Log10[D Decimal](x D) D { return impl.Log10[D](x) }

// Pow returns x**y, the base-x exponential of y, correctly rounded. A
// result that is exact has the exponent nearest to y times that of x, as
// repeated multiplication would give it: Pow(1.5, 2) is 2.25,
// Pow(2.25, 0.5) is 1.5 and Pow(0.00, 2) is 0.0000.
//
// Special cases are (in order):
//
//	Pow(x, ±0) = 1 for any x
//	Pow(1, y) = 1 for any y
//	Pow(x, NaN) = NaN
//	Pow(NaN, y) = NaN
//	Pow(±0, y) = ±Inf for y an odd integer < 0
//	Pow(±0, -Inf) = +Inf
//	Pow(±0, +Inf) = +0
//	Pow(±0, y) = +Inf for finite y < 0 and not an odd integer
//	Pow(±0, y) = ±0 for y an odd integer > 0
//	Pow(±0, y) = +0 for finite y > 0 and not an odd integer
//	Pow(-1, ±Inf) = 1
//	Pow(x, +Inf) = +Inf for |x| > 1
//	Pow(x, -Inf) = +0 for |x| > 1
//	Pow(x, +Inf) = +0 for |x| < 1
//	Pow(x, -Inf) = +Inf for |x| < 1
//	Pow(+Inf, y) = +Inf for y > 0
//	Pow(+Inf, y) = +0 for y < 0
//	Pow(-Inf, y) = Pow(-0, -y)
//	Pow(x, y) = NaN for finite x < 0 and finite non-integer y
func Pow[D Decimal](x, y D) D { return impl.Pow[D](x, y) }

// Pown returns x**n for an integer n, correctly rounded (the pown
// operation of IEEE 754-2019 clause 9.2). The exponent of an exact result
// is the nearest to n times that of x: Pown(1.5, 2) is 2.25 and
// Pown(2, -2) is 0.25.
//
// Special cases are:
//
//	Pown(x, 0) = 1 for any x, even a NaN
//	Pown(±0, n) = ±Inf for odd n < 0
//	Pown(±0, n) = +Inf for even n < 0
//	Pown(±0, n) = ±0 for odd n > 0
//	Pown(±0, n) = +0 for even n > 0
//	Pown(±Inf, n) = Pown(±0, -n)
//	Pown(NaN, n) = NaN
func Pown[D Decimal](x D, n int) D { return impl.Pown[D](x, n) }

// Compound returns (1+x)**n, correctly rounded (the compound operation
// of IEEE 754-2019 clause 9.2): the growth of one unit at the rate x
// over n periods. It is exact about the sum 1+x, which Pown(1+x, n) is
// not when x is a small rate whose digits the sum would lose. A result
// that is exact has the exponent nearest to n times the lesser of 0 and
// the exponent of x: Compound(0.05, 2) is 1.1025 and Compound(0.00, 2) is
// 1.0000.
//
// Special cases are:
//
//	Compound(x, 0) = 1 for x >= -1 or a NaN
//	Compound(-1, n) = +Inf for n < 0
//	Compound(-1, n) = +0 for n > 0
//	Compound(±0, n) = 1
//	Compound(+Inf, n) = +Inf for n > 0
//	Compound(+Inf, n) = +0 for n < 0
//	Compound(x, n) = NaN for x < -1
//	Compound(NaN, n) = NaN for n != 0
func Compound[D Decimal](x D, n int) D { return impl.Compound[D](x, n) }

// Rootn returns the nth root of x, correctly rounded (the rootn
// operation of IEEE 754-2019 clause 9.2): Rootn(x, 12) is the monthly
// growth factor of a yearly one. The root of a negative x is negative
// for an odd n.
//
// Special cases are:
//
//	Rootn(x, 0) = NaN
//	Rootn(±0, n) = ±Inf for odd n < 0
//	Rootn(±0, n) = +Inf for even n < 0
//	Rootn(±0, n) = ±0 for odd n > 0
//	Rootn(±0, n) = +0 for even n > 0
//	Rootn(+Inf, n) = +Inf for n > 0
//	Rootn(+Inf, n) = +0 for n < 0
//	Rootn(-Inf, n) = -Inf for odd n > 0
//	Rootn(-Inf, n) = -0 for odd n < 0
//	Rootn(x, n) = NaN for x < 0 and even n
//	Rootn(NaN, n) = NaN
func Rootn[D Decimal](x D, n int) D { return impl.Rootn[D](x, n) }

// Expm1 returns e**x - 1, correctly rounded (the expm1 operation of IEEE
// 754-2019 clause 9.2). It is more accurate than Exp(x) - 1 when x is
// near zero.
//
// Special cases are:
//
//	Expm1(+Inf) = +Inf
//	Expm1(-Inf) = -1
//	Expm1(±0) = ±0
//	Expm1(NaN) = NaN
//
// Very large values overflow to +Inf.
func Expm1[D Decimal](x D) D { return impl.Expm1[D](x) }

// Exp2 returns 2**x, the base-2 exponential of x, correctly rounded (the
// exp2 operation of IEEE 754-2019 clause 9.2). A result that is exact has
// the exponent nearest to 0: Exp2(10) is 1024 and Exp2(-2) is 0.25.
//
// Special cases are:
//
//	Exp2(+Inf) = +Inf
//	Exp2(-Inf) = 0
//	Exp2(±0) = 1
//	Exp2(NaN) = NaN
//
// Very large values overflow to +Inf and very small values underflow to
// 0.
func Exp2[D Decimal](x D) D { return impl.Exp2[D](x) }

// Exp2m1 returns 2**x - 1, correctly rounded (the exp2m1 operation of
// IEEE 754-2019 clause 9.2). It is more accurate than Exp2(x) - 1 when x
// is near zero.
//
// Special cases are:
//
//	Exp2m1(+Inf) = +Inf
//	Exp2m1(-Inf) = -1
//	Exp2m1(±0) = ±0
//	Exp2m1(NaN) = NaN
//
// Very large values overflow to +Inf.
func Exp2m1[D Decimal](x D) D { return impl.Exp2m1[D](x) }

// Exp10 returns 10**x, the base-10 exponential of x, correctly rounded
// (the exp10 operation of IEEE 754-2019 clause 9.2). The exponential of
// an integer is exact, with the exponent nearest to 0: Exp10(3) is 1000
// and Exp10(-2) is 0.01.
//
// Special cases are:
//
//	Exp10(+Inf) = +Inf
//	Exp10(-Inf) = 0
//	Exp10(±0) = 1
//	Exp10(NaN) = NaN
//
// Very large values overflow to +Inf and very small values underflow to
// 0.
func Exp10[D Decimal](x D) D { return impl.Exp10[D](x) }

// Exp10m1 returns 10**x - 1, correctly rounded (the exp10m1 operation of
// IEEE 754-2019 clause 9.2). It is more accurate than Exp10(x) - 1 when x
// is near zero.
//
// Special cases are:
//
//	Exp10m1(+Inf) = +Inf
//	Exp10m1(-Inf) = -1
//	Exp10m1(±0) = ±0
//	Exp10m1(NaN) = NaN
//
// Very large values overflow to +Inf.
func Exp10m1[D Decimal](x D) D { return impl.Exp10m1[D](x) }

// Log2 returns the binary logarithm of x, correctly rounded (the log2
// operation of IEEE 754-2019 clause 9.2). The logarithm of a power of two
// is exact: Log2(1024) is 10 and Log2(0.125) is -3. The special cases are
// the same as for [Log].
func Log2[D Decimal](x D) D { return impl.Log2[D](x) }

// Log1p returns the natural logarithm of 1 plus x, correctly rounded (the
// logp1 operation of IEEE 754-2019 clause 9.2). It is exact about the sum
// 1+x, which Log(1+x) is not when x is small.
//
// Special cases are:
//
//	Log1p(+Inf) = +Inf
//	Log1p(±0) = ±0
//	Log1p(-1) = -Inf
//	Log1p(x < -1) = NaN
//	Log1p(NaN) = NaN
func Log1p[D Decimal](x D) D { return impl.Log1p[D](x) }

// Log2p1 returns the binary logarithm of 1 plus x, correctly rounded (the
// log2p1 operation of IEEE 754-2019 clause 9.2). It is exact when 1+x is
// a power of two: Log2p1(7) is 3. The special cases are the same as for
// [Log1p].
func Log2p1[D Decimal](x D) D { return impl.Log2p1[D](x) }

// Log10p1 returns the decimal logarithm of 1 plus x, correctly rounded
// (the log10p1 operation of IEEE 754-2019 clause 9.2). It is exact when
// 1+x is a power of ten: Log10p1(99) is 2 and Log10p1(-0.9) is -1. The
// special cases are the same as for [Log1p].
func Log10p1[D Decimal](x D) D { return impl.Log10p1[D](x) }

// Hypot returns Sqrt(x*x + y*y), correctly rounded and computed without
// intermediate overflow or underflow (the hypot operation of IEEE
// 754-2019 clause 9.2). A result that is exact has the exponent nearest
// to the lesser of those of x and y: Hypot(3, 4.0) is 5.0.
//
// Special cases are:
//
//	Hypot(±Inf, y) = +Inf, even for a NaN y
//	Hypot(x, ±Inf) = +Inf, even for a NaN x
//	Hypot(NaN, y) = NaN
//	Hypot(x, NaN) = NaN
func Hypot[D Decimal](x, y D) D { return impl.Hypot[D](x, y) }

// RSqrt returns 1/Sqrt(x), correctly rounded (the rSqrt operation of IEEE
// 754-2019 clause 9.2). A result that is exact has the exponent nearest
// to minus half that of x: RSqrt(0.25) is 2 and RSqrt(400) is 0.05.
//
// Special cases are:
//
//	RSqrt(+Inf) = +0
//	RSqrt(±0) = ±Inf
//	RSqrt(x < 0) = NaN
//	RSqrt(NaN) = NaN
func RSqrt[D Decimal](x D) D { return impl.RSqrt[D](x) }

// Powr returns x**y defined as e**(y×ln x), correctly rounded (the powr
// operation of IEEE 754-2019 clause 9.2). It is [Pow] for a positive x,
// but its domain has no negative x, and the cases that Pow defines by
// limits or by integer exponents are invalid.
//
// Special cases are (in order):
//
//	Powr(x, y) = NaN for a NaN x or y
//	Powr(x < 0, y) = NaN, x = -Inf included
//	Powr(±0, ±0) = NaN
//	Powr(+Inf, ±0) = NaN
//	Powr(x, ±0) = 1 for finite x > 0
//	Powr(±0, y) = +Inf for y < 0, y = -Inf included
//	Powr(±0, y) = +0 for y > 0
//	Powr(1, ±Inf) = NaN
//	Powr(x, +Inf) = +Inf for x > 1
//	Powr(x, -Inf) = +0 for x > 1
//	Powr(x, +Inf) = +0 for 0 < x < 1
//	Powr(x, -Inf) = +Inf for 0 < x < 1
//	Powr(+Inf, y) = +Inf for y > 0
//	Powr(+Inf, y) = +0 for y < 0
func Powr[D Decimal](x, y D) D { return impl.Powr[D](x, y) }

// Sin returns the sine of the radian argument x, correctly rounded (the
// sin operation of IEEE 754-2019 clause 9.2). The argument is reduced
// exactly, however large it is.
//
// Special cases are:
//
//	Sin(±0) = ±0
//	Sin(±Inf) = NaN
//	Sin(NaN) = NaN
func Sin[D Decimal](x D) D { return impl.Sin[D](x) }

// Cos returns the cosine of the radian argument x, correctly rounded (the
// cos operation of IEEE 754-2019 clause 9.2).
//
// Special cases are:
//
//	Cos(±0) = 1
//	Cos(±Inf) = NaN
//	Cos(NaN) = NaN
func Cos[D Decimal](x D) D { return impl.Cos[D](x) }

// Tan returns the tangent of the radian argument x, correctly rounded
// (the tan operation of IEEE 754-2019 clause 9.2).
//
// Special cases are:
//
//	Tan(±0) = ±0
//	Tan(±Inf) = NaN
//	Tan(NaN) = NaN
func Tan[D Decimal](x D) D { return impl.Tan[D](x) }

// SinPi returns the sine of pi×x, correctly rounded (the sinPi operation
// of IEEE 754-2019 clause 9.2). It is exact where the value is rational:
// SinPi(0.5) is 1 and SinPi(3) is 0.
//
// Special cases are:
//
//	SinPi(±0) = ±0
//	SinPi(n) = +0 for an integer n > 0, -0 for n < 0
//	SinPi(±Inf) = NaN
//	SinPi(NaN) = NaN
func SinPi[D Decimal](x D) D { return impl.SinPi[D](x) }

// CosPi returns the cosine of pi×x, correctly rounded (the cosPi
// operation of IEEE 754-2019 clause 9.2). It is exact where the value is
// rational: CosPi(1) is -1.
//
// Special cases are:
//
//	CosPi(±0) = 1
//	CosPi(n + 0.5) = +0 for an integer n
//	CosPi(±Inf) = NaN
//	CosPi(NaN) = NaN
func CosPi[D Decimal](x D) D { return impl.CosPi[D](x) }

// TanPi returns the tangent of pi×x, correctly rounded (the tanPi
// operation of IEEE 754-2019 clause 9.2). It is exact where the value is
// rational: TanPi(0.25) is 1.
//
// Special cases are:
//
//	TanPi(±0) = ±0
//	TanPi(n) = +0 for a positive even or negative odd integer n
//	TanPi(n) = -0 for a positive odd or negative even integer n
//	TanPi(n + 0.5) = +Inf for an even integer n, -Inf for an odd one
//	TanPi(±Inf) = NaN
//	TanPi(NaN) = NaN
func TanPi[D Decimal](x D) D { return impl.TanPi[D](x) }

// Asin returns the arcsine, in radians, of x, correctly rounded (the asin
// operation of IEEE 754-2019 clause 9.2).
//
// Special cases are:
//
//	Asin(±0) = ±0
//	Asin(x) = NaN if x < -1 or x > 1
//	Asin(NaN) = NaN
func Asin[D Decimal](x D) D { return impl.Asin[D](x) }

// Acos returns the arccosine, in radians, of x, correctly rounded (the
// acos operation of IEEE 754-2019 clause 9.2).
//
// Special cases are:
//
//	Acos(1) = +0
//	Acos(x) = NaN if x < -1 or x > 1
//	Acos(NaN) = NaN
func Acos[D Decimal](x D) D { return impl.Acos[D](x) }

// Atan returns the arctangent, in radians, of x, correctly rounded (the
// atan operation of IEEE 754-2019 clause 9.2).
//
// Special cases are:
//
//	Atan(±0) = ±0
//	Atan(±Inf) = ±Pi/2, rounded
//	Atan(NaN) = NaN
func Atan[D Decimal](x D) D { return impl.Atan[D](x) }

// Atan2 returns the arctangent of y/x, using the signs of the two to
// determine the quadrant of the return value, correctly rounded (the
// atan2 operation of IEEE 754-2019 clause 9.2). Pi and its fractions are
// rounded.
//
// Special cases are (in order):
//
//	Atan2(y, NaN) = NaN
//	Atan2(NaN, x) = NaN
//	Atan2(+0, x>=0) = +0
//	Atan2(-0, x>=0) = -0
//	Atan2(+0, x<=-0) = +Pi
//	Atan2(-0, x<=-0) = -Pi
//	Atan2(y>0, 0) = +Pi/2
//	Atan2(y<0, 0) = -Pi/2
//	Atan2(+Inf, +Inf) = +Pi/4
//	Atan2(-Inf, +Inf) = -Pi/4
//	Atan2(+Inf, -Inf) = 3Pi/4
//	Atan2(-Inf, -Inf) = -3Pi/4
//	Atan2(y>0, +Inf) = +0
//	Atan2(y<0, +Inf) = -0
//	Atan2(y>0, -Inf) = +Pi
//	Atan2(y<0, -Inf) = -Pi
//	Atan2(+Inf, x) = +Pi/2 for finite x
//	Atan2(-Inf, x) = -Pi/2 for finite x
func Atan2[D Decimal](y, x D) D { return impl.Atan2[D](y, x) }

// AsinPi returns the arcsine of x in half-revolutions, Asin(x)/Pi,
// correctly rounded (the asinPi operation of IEEE 754-2019 clause 9.2).
//
// Special cases are:
//
//	AsinPi(±0) = ±0
//	AsinPi(±1) = ±0.5
//	AsinPi(x) = NaN if x < -1 or x > 1
//	AsinPi(NaN) = NaN
func AsinPi[D Decimal](x D) D { return impl.AsinPi[D](x) }

// AcosPi returns the arccosine of x in half-revolutions, Acos(x)/Pi,
// correctly rounded (the acosPi operation of IEEE 754-2019 clause 9.2).
//
// Special cases are:
//
//	AcosPi(1) = +0
//	AcosPi(±0) = 0.5
//	AcosPi(-1) = 1
//	AcosPi(x) = NaN if x < -1 or x > 1
//	AcosPi(NaN) = NaN
func AcosPi[D Decimal](x D) D { return impl.AcosPi[D](x) }

// AtanPi returns the arctangent of x in half-revolutions, Atan(x)/Pi,
// correctly rounded (the atanPi operation of IEEE 754-2019 clause 9.2).
//
// Special cases are:
//
//	AtanPi(±0) = ±0
//	AtanPi(±1) = ±0.25
//	AtanPi(±Inf) = ±0.5
//	AtanPi(NaN) = NaN
func AtanPi[D Decimal](x D) D { return impl.AtanPi[D](x) }

// Atan2Pi returns the arctangent of y/x in half-revolutions,
// Atan2(y, x)/Pi, correctly rounded (the atan2Pi operation of IEEE
// 754-2019 clause 9.2). Its special cases are those of [Atan2] divided by
// Pi, which are exact, and it is exact where |y| = |x|: ±0.25 or ±0.75.
func Atan2Pi[D Decimal](y, x D) D { return impl.Atan2Pi[D](y, x) }

// Sinh returns the hyperbolic sine of x, correctly rounded (the sinh
// operation of IEEE 754-2019 clause 9.2).
//
// Special cases are:
//
//	Sinh(±0) = ±0
//	Sinh(±Inf) = ±Inf
//	Sinh(NaN) = NaN
//
// Very large values overflow to ±Inf.
func Sinh[D Decimal](x D) D { return impl.Sinh[D](x) }

// Cosh returns the hyperbolic cosine of x, correctly rounded (the cosh
// operation of IEEE 754-2019 clause 9.2).
//
// Special cases are:
//
//	Cosh(±0) = 1
//	Cosh(±Inf) = +Inf
//	Cosh(NaN) = NaN
//
// Very large values overflow to +Inf.
func Cosh[D Decimal](x D) D { return impl.Cosh[D](x) }

// Tanh returns the hyperbolic tangent of x, correctly rounded (the tanh
// operation of IEEE 754-2019 clause 9.2).
//
// Special cases are:
//
//	Tanh(±0) = ±0
//	Tanh(±Inf) = ±1
//	Tanh(NaN) = NaN
func Tanh[D Decimal](x D) D { return impl.Tanh[D](x) }

// Asinh returns the inverse hyperbolic sine of x, correctly rounded (the
// asinh operation of IEEE 754-2019 clause 9.2).
//
// Special cases are:
//
//	Asinh(±0) = ±0
//	Asinh(±Inf) = ±Inf
//	Asinh(NaN) = NaN
func Asinh[D Decimal](x D) D { return impl.Asinh[D](x) }

// Acosh returns the inverse hyperbolic cosine of x, correctly rounded (the
// acosh operation of IEEE 754-2019 clause 9.2).
//
// Special cases are:
//
//	Acosh(+Inf) = +Inf
//	Acosh(1) = +0
//	Acosh(x) = NaN if x < 1
//	Acosh(NaN) = NaN
func Acosh[D Decimal](x D) D { return impl.Acosh[D](x) }

// Atanh returns the inverse hyperbolic tangent of x, correctly rounded
// (the atanh operation of IEEE 754-2019 clause 9.2).
//
// Special cases are:
//
//	Atanh(1) = +Inf
//	Atanh(±0) = ±0
//	Atanh(-1) = -Inf
//	Atanh(x) = NaN if x < -1 or x > 1
//	Atanh(NaN) = NaN
func Atanh[D Decimal](x D) D { return impl.Atanh[D](x) }

// Ldexp returns frac × 10**exp, the inverse of [Logb] as [math.Ldexp] is
// of math.Logb, with the radix of the format, ten (the scaleB operation of
// IEEE 754-2019 clause 5.3.3). It moves the decimal point and changes no
// digit, unless the result is beyond the format's range: Ldexp(1.50, 2) is
// 150 and Ldexp(150, -2) is 1.50.
//
// Special cases are:
//
//	Ldexp(±0, exp) = ±0, with its exponent moved
//	Ldexp(±Inf, exp) = ±Inf
//	Ldexp(NaN, exp) = NaN
func Ldexp[D Decimal](frac D, exp int) D { return impl.Ldexp[D](frac, exp) }

// Logb returns the decimal exponent of x as an integer value of type D, as
// [math.Logb] returns the binary exponent of a float64 (the logB operation
// of IEEE 754-2019 clause 5.3.3): the exponent of x written with one digit
// before the point, so Logb(250) is 2 and Logb(0.025) is -2.
//
// Special cases are:
//
//	Logb(±Inf) = +Inf
//	Logb(0) = -Inf
//	Logb(NaN) = NaN
func Logb[D Decimal](x D) D { return impl.Logb[D](x) }

// Ilogb returns the decimal exponent of x as an integer, as [math.Ilogb]
// returns the binary exponent of a float64.
//
// Special cases are:
//
//	Ilogb(±Inf) = MaxInt32
//	Ilogb(0) = MinInt32
//	Ilogb(NaN) = MaxInt32
func Ilogb[D Decimal](x D) int { return impl.Ilogb[D](x) }

// Nextafter returns the next representable value of type D after x towards
// y, as [math.Nextafter] does for float64. IEEE 754-2019's nextUp(x)
// (clause 5.3.1) is Nextafter(x, Inf[D](1)), and its nextDown(x) is
// Nextafter(x, Inf[D](-1)). The next value after ±0 is the least subnormal
// of the sign of the direction, and a result has the least exponent that
// holds it.
//
// Special cases are:
//
//	Nextafter(x, x) = x, also for x and y of one cohort, such as 1.0 and 1.00
//	Nextafter(NaN, y) = NaN
//	Nextafter(x, NaN) = NaN
func Nextafter[D Decimal](x, y D) D { return impl.Nextafter[D](x, y) }
