// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid

// Conversions between the two decimal widths and between decimals and
// integers (IEEE 754-2019 clause 5.4.1, convertFromInt and
// convertToInteger; clause 5.4.2, convertFormat). The names put the other
// type first and the decimal width last: Int64To64 converts an int64 to
// decimal64 and Int64From64 converts a decimal64 to int64. Conversions to
// and from binary floating point are in float.go. The exponent and Status
// rules are in the package documentation ("Format conversions" and
// "Integer conversions").

// Widen returns x converted to decimal128 (IEEE 754-2019 clause 5.4.2,
// convertFormat). The conversion is exact for every decimal64 value and
// preserves the exponent, so it takes no mode.
func Widen(x uint64) Uint128 {
	kind, neg, coeff, exp := Unpack64(x)
	switch kind {
	case KindNaN:
		// The decimal64 payload field lies within the decimal128 one, and
		// a canonical decimal64 payload is a canonical decimal128 one.
		q := cQuiet64(x)
		return Uint128{Hi: q&SignMask64 | NaN128Hi, Lo: q & nanPayloadMask64}
	case KindInf:
		return cInf128(neg)
	}
	// Exact fast path (named in round64's comment and in the allowlist of
	// TestRoundIsTheOnlyPacker): the coefficient and exponent came from
	// Unpack64, and every decimal64 pair is a decimal128 pair, so nothing
	// is rounded and Pack128 cannot refuse. Going through the rounding for a
	// 256-bit wide value costs two to three times as much (measured, 2026-10-30,
	// under load) for a result that is never anything but this one.
	z, _ := Pack128(neg, Uint128{Lo: coeff}, exp)
	return z
}

// Narrow returns x converted to decimal64, rounded in mode (IEEE 754-2019
// clause 5.4.2, convertFormat), with preferred exponent Q(x).
func Narrow(x Uint128, mode RoundingDirection) uint64 {
	kind, neg, coeff, exp := Unpack128(x)
	switch kind {
	case KindNaN:
		// A payload that decimal64 cannot hold canonically, 10^15 or
		// more, becomes zero.
		q := cQuiet128(x)
		sign := q.Hi & SignMask128Hi
		if q.Hi&nanPayloadMask128Hi != 0 || q.Lo >= maxNaNPayload64 {
			return sign | NaN64
		}
		return sign | NaN64 | q.Lo
	case KindInf:
		return cInf64(neg)
	}
	// The coefficient has at most 34 digits and is passed whole with an
	// empty tail: the rounding routine drops the excess digits itself,
	// with the exact class of everything it discards, so there is no
	// intermediate truncation to lose a sticky bit.
	z, _ := round64(neg, coeff, exp, classZero, mode, MinExp64)
	return z
}

// Int64To64 returns x converted to decimal64, rounded in mode
// (IEEE 754-2019 clause 5.4.1, convertFromInt), with preferred exponent 0.
func Int64To64(x int64, mode RoundingDirection) uint64 {
	return int64To64(x, mode)
}

// Int64To128 returns x converted to decimal128 with exponent 0. Every int64
// is exactly representable, so it takes no mode.
func Int64To128(x int64) Uint128 {
	neg, m := int64Parts(x)
	// A uint64 magnitude has at most 20 digits, below Precision128.
	z, _ := Pack128(neg, Uint128{Lo: m}, 0)
	return z
}

// Uint64To64 returns x converted to decimal64, rounded in mode, with
// preferred exponent 0.
func Uint64To64(x uint64, mode RoundingDirection) uint64 {
	return uint64To64(x, mode)
}

// Uint64To128 returns x converted to decimal128 with exponent 0. Every
// uint64 is exactly representable, so it takes no mode.
func Uint64To128(x uint64) Uint128 {
	z, _ := Pack128(false, Uint128{Lo: x}, 0)
	return z
}

// Int64From64 returns x rounded to an integer in mode and converted to
// int64 (IEEE 754-2019 clause 5.4.1 and 5.8, convertToInteger), with the
// Status of "Integer conversions" in the package documentation: Exact,
// Inexact, Inexact|Overflow with a saturated result, or Invalid for a NaN
// or an infinity. The language conversion uses RoundTowardZero.
func Int64From64(x uint64, mode RoundingDirection) (int64, Status) {
	return int64From64(x, mode)
}

// Int64From128 is Int64From64 for decimal128.
func Int64From128(x Uint128, mode RoundingDirection) (int64, Status) {
	return int64Result(ubdIntParts128(toUBD(x), mode))
}

// Uint64From64 is Int64From64 with a uint64 result, whose range is
// [0, math.MaxUint64]: a negative value that rounds to a non-zero integer
// is below the range and saturates to 0 with Inexact|Overflow, while a
// negative value that rounds to zero, such as -0.5 toward zero, is in
// range and gives 0 with Inexact.
func Uint64From64(x uint64, mode RoundingDirection) (uint64, Status) {
	return uint64From64(x, mode)
}

// Uint64From128 is Uint64From64 for decimal128.
func Uint64From128(x Uint128, mode RoundingDirection) (uint64, Status) {
	return uint64Result(ubdIntParts128(toUBD(x), mode))
}
