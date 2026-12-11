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
// division rounded once to a quantum ([RoundingDirection.QuoQuantize]), and
// taking a value apart into its coefficient and exponent and putting it back
// together ([Decompose] and [Compose]).
//
// It also provides the square root, the powers, the exponential and the
// logarithms. Those are correctly rounded: each returns the value of its
// type nearest to the exact result, with ties to even. They are slower
// than the arithmetic, hundreds of nanoseconds to a few microseconds a
// call, and they do not allocate, except for the rare result so close to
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

// Add returns x + y rounded in direction rd. Sub, Mul and Quo are the
// same for x - y, x * y and x / y. The operators are these methods of
// RoundTiesToEven.
func (rd RoundingDirection) Add[D Decimal](x, y D) D {
	return impl.AddDir[D](x, y, impl.RoundingDirection(rd))
}

// Sub returns x - y rounded in direction rd.
func (rd RoundingDirection) Sub[D Decimal](x, y D) D {
	return impl.SubDir[D](x, y, impl.RoundingDirection(rd))
}

// Mul returns x * y rounded in direction rd.
func (rd RoundingDirection) Mul[D Decimal](x, y D) D {
	return impl.MulDir[D](x, y, impl.RoundingDirection(rd))
}

// Quo returns x / y rounded in direction rd.
func (rd RoundingDirection) Quo[D Decimal](x, y D) D {
	return impl.QuoDir[D](x, y, impl.RoundingDirection(rd))
}

// FMA returns x * y + z, computed with only one rounding, in direction rd.
// [FMA] is RoundTiesToEven.FMA.
func (rd RoundingDirection) FMA[D Decimal](x, y, z D) D {
	return impl.FMADir[D](x, y, z, impl.RoundingDirection(rd))
}

// Sqrt returns the square root of x rounded in direction rd. [Sqrt] is
// RoundTiesToEven.Sqrt; the special cases and the exponent of an exact
// root are Sqrt's.
func (rd RoundingDirection) Sqrt[D Decimal](x D) D {
	return impl.SqrtDir[D](x, impl.RoundingDirection(rd))
}

// ToIntegral returns x rounded to an integer in direction rd: the
// roundToIntegral operations of IEEE 754-2019 clause 5.9, with the
// direction the receiver, and its roundToIntegralExact, which differs
// from them only in signaling the inexact exception, which this package
// does not report. The result has the exponent of x if that is positive
// and exponent 0 otherwise: RoundTiesToAway.ToIntegral(12.50) is 13, and
// 1.2E+3 is returned as it is.
//
// RoundTowardZero.ToIntegral is [Trunc], RoundTowardNegative.ToIntegral
// [Floor], RoundTowardPositive.ToIntegral [Ceil], RoundTiesToAway.ToIntegral
// [Round] and RoundTiesToEven.ToIntegral [RoundToEven].
//
// Special cases are:
//
//	rd.ToIntegral(±0) = ±0
//	rd.ToIntegral(±Inf) = ±Inf
//	rd.ToIntegral(NaN) = NaN
func (rd RoundingDirection) ToIntegral[D Decimal](x D) D {
	return impl.ToIntegralDir[D](x, impl.RoundingDirection(rd))
}

// Compose is [Compose] rounded in direction rd: the value of type D nearest
// to (-1)^neg × (hi × 2^64 + lo) × 10^exp in that direction. A coefficient
// with more digits than D holds is rounded once; a value too large is an
// infinity or the largest finite value of the sign, as rd directs, and one
// too small rounds to a subnormal or zero. An exact value keeps exp as its
// exponent in every direction. Compose is RoundTiesToEven.Compose. The type
// argument is required, as for Compose:
// RoundTowardZero.Compose[decimal64](false, 0, 12345678901234567, 0) is
// 1234567890123456E+1.
func (rd RoundingDirection) Compose[D Decimal](neg bool, hi, lo uint64, exp int) D {
	return impl.ComposeDir[D](neg, hi, lo, exp, impl.RoundingDirection(rd))
}

// Ldexp is [Ldexp] rounded in direction rd: frac × 10**exp, the scaleB
// operation of IEEE 754-2019 clause 5.3.3 with the direction the receiver.
// The result is exact, and the same in every direction, unless it is
// beyond the format's range: a result too large is an infinity or the
// largest finite value of the sign of frac, as rd directs, and one too
// small is rounded to a subnormal or zero, keeping as many digits as the
// format allows. Ldexp is RoundTiesToEven.Ldexp. For example,
// Ldexp(decimal64(1.234), -398) and RoundTowardZero.Ldexp of the same
// operands are 1E-398, the least subnormal decimal64, and
// RoundAwayFromZero.Ldexp gives 2E-398.
func (rd RoundingDirection) Ldexp[D Decimal](frac D, exp int) D {
	return impl.LdexpDir[D](frac, exp, impl.RoundingDirection(rd))
}

// Decimal64FromDecimal128 returns x converted to decimal64, rounded in
// direction rd: the convertFormat operation of IEEE 754-2019 clause
// 5.4.2, with the direction the receiver. The conversion decimal64(x) is
// RoundTiesToEven.Decimal64FromDecimal128(x). An exact result has the
// exponent of x if decimal64 can hold the value with it.
//
// A result too large for decimal64 is an infinity or the largest finite
// decimal64 of the sign of x, as rd directs; a result too small is
// subnormal or zero. An infinity converts to the same infinity, and a NaN
// to a quiet NaN.
func (rd RoundingDirection) Decimal64FromDecimal128(x decimal128) decimal64 {
	return impl.Decimal64FromDecimal128Dir(x, impl.RoundingDirection(rd))
}

// Decimal64FromInt64 returns n converted to decimal64, rounded in
// direction rd: the convertFromInt operation of IEEE 754-2019 clause
// 5.4.1, with the direction the receiver. The conversion decimal64(n) is
// RoundTiesToEven.Decimal64FromInt64(n). An n of at most 16 digits
// converts exactly, with exponent 0; a longer one is rounded to 16 digits.
func (rd RoundingDirection) Decimal64FromInt64(n int64) decimal64 {
	return impl.Decimal64FromInt64Dir(n, impl.RoundingDirection(rd))
}

// Decimal64FromUint64 is [RoundingDirection.Decimal64FromInt64] for a
// uint64.
func (rd RoundingDirection) Decimal64FromUint64(n uint64) decimal64 {
	return impl.Decimal64FromUint64Dir(n, impl.RoundingDirection(rd))
}

// Decimal64FromFloat64 returns f converted to decimal64, rounded in
// direction rd from the exact binary value of f: the convertFormat
// operation of IEEE 754-2019 clause 5.4.2 from a binary format, with the
// direction the receiver. The conversion decimal64(f) is
// RoundTiesToEven.Decimal64FromFloat64(f). An exact result has exponent
// 0 if it can, and an inexact one the least exponent possible (clause
// 5.4.2), so that it keeps all 16 digits: RoundTowardZero gives 0.1 as
// 0.1000000000000000 and RoundTowardPositive as 0.1000000000000001.
//
// An infinity converts to the same infinity, and a NaN to a quiet NaN.
// Every finite float64 is within decimal64's range.
func (rd RoundingDirection) Decimal64FromFloat64(f float64) decimal64 {
	return impl.Decimal64FromFloat64Dir(f, impl.RoundingDirection(rd))
}

// Decimal64FromFloat32 is [RoundingDirection.Decimal64FromFloat64] for a
// float32.
func (rd RoundingDirection) Decimal64FromFloat32(f float32) decimal64 {
	return impl.Decimal64FromFloat32Dir(f, impl.RoundingDirection(rd))
}

// Decimal128FromFloat64 is [RoundingDirection.Decimal64FromFloat64] with a
// decimal128 result, which keeps 34 digits. The exact value of a float64
// can have hundreds of digits, so the conversion rounds in general:
// decimal128(f) is RoundTiesToEven.Decimal128FromFloat64(f).
func (rd RoundingDirection) Decimal128FromFloat64(f float64) decimal128 {
	return impl.Decimal128FromFloat64Dir(f, impl.RoundingDirection(rd))
}

// Decimal128FromFloat32 is [RoundingDirection.Decimal128FromFloat64] for a
// float32.
func (rd RoundingDirection) Decimal128FromFloat32(f float32) decimal128 {
	return impl.Decimal128FromFloat32Dir(f, impl.RoundingDirection(rd))
}

// Quantize returns x rounded in direction rd to the quantum of y: the result
// has the exponent of y and, of the values with that exponent, the one rd
// selects for x. RoundTiesToEven.Quantize(x, 0.01) rounds x to the cent, and
// RoundTiesToAway.Quantize(x, 0.01) rounds half a cent up in magnitude.
//
// Special cases are:
//
//	rd.Quantize(NaN, y) = NaN
//	rd.Quantize(x, NaN) = NaN
//	rd.Quantize(±Inf, ±Inf) = ±Inf, with the sign of x
//	rd.Quantize(±Inf, y) = NaN, for finite y
//	rd.Quantize(x, ±Inf) = NaN, for finite x
//	rd.Quantize(x, y) = NaN, if the result does not fit the format
func (rd RoundingDirection) Quantize[D Decimal](x, y D) D {
	return impl.QuantizeMode[D](x, y, impl.RoundingDirection(rd))
}

// QuoQuantize returns x / y rounded once, in direction rd, to the quantum of
// q: the result has the exponent of q and, of the values with that exponent,
// the one rd selects for the exact quotient. RoundTiesToAway.QuoQuantize(x,
// 12, 0.01) divides by twelve and rounds half a cent up in magnitude.
//
// It differs from rd.Quantize(x/y, q) by rounding once. The operator rounds
// the quotient to the precision of D first, and that rounding can move it
// onto the half the second rounding decides: in decimal64,
// 2.009999999999999 / 2 is 1.0049999999999995, which the operator rounds to
// 1.005000000000000 and RoundTiesToAway.Quantize then rounds half up to 1.01,
// while RoundTiesToAway.QuoQuantize rounds the exact quotient to 1.00. With
// q = 1 and RoundTowardZero it is integer division: 17 divided by 5 is 3.
//
// The sign and coefficient of q are ignored. Special cases are those of
// dividing and then quantizing:
//
//	rd.QuoQuantize(x, y, q) = NaN, if the result does not fit the format
//	rd.QuoQuantize(±Inf, ±Inf, q) = NaN
//	rd.QuoQuantize(0, 0, q) = NaN
//	rd.QuoQuantize(x, 0, q) = NaN, for finite x != 0 and finite q
//	rd.QuoQuantize(x, 0, ±Inf) = ±Inf, for finite x != 0
//	rd.QuoQuantize(±Inf, y, ±Inf) = ±Inf, for finite y
//	rd.QuoQuantize(±Inf, y, q) = NaN, for finite y and finite q
//	rd.QuoQuantize(x, ±Inf, q) = ±0 with the exponent of q, for finite x and finite q
//	rd.QuoQuantize(x, y, ±Inf) = NaN, for a finite quotient
//	rd.QuoQuantize(x, y, q) = NaN, if x, y or q is a NaN
func (rd RoundingDirection) QuoQuantize[D Decimal](x, y, q D) D {
	return impl.QuoQuantize[D](x, y, q, impl.RoundingDirection(rd))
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
// rd.Quantize(x, Quantum(y)) is rd.Quantize(x, y) for every finite y.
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
// Sqrt(4.00) is 2.0. [RoundingDirection.Sqrt] rounds in another direction.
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
// repeated multiplication would give it: Pow(1.5, 2) is 2.25 and
// Pow(2.25, 0.5) is 1.5.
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
// not when x is a small rate whose digits the sum would lose.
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
