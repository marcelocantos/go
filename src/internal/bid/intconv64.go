// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid

// The integer conversions of "Integer conversions" in the package
// documentation, for decimal64. The width-independent halves, the split of
// an integer into sign and magnitude and the range and Status rules of the
// result, are in intconv.go.

// intTo64 is convertFromInt for a magnitude m of sign neg: m rounded once to
// Precision64 digits in mode, with preferred exponent 0, by round64.
func intTo64(neg bool, m uint64, mode RoundingDirection) coef64 {
	x, _ := round64(neg, wide64{Lo: cFromU6464(m)}, 0, classZero, mode, MinExp64)
	return x
}

// int64To64 is Int64To64: x converted to a decimal64.
func int64To64(x int64, mode RoundingDirection) coef64 {
	neg, m := int64Parts(x)
	return intTo64(neg, m, mode)
}

// uint64To64 is Uint64To64: x converted to a decimal64.
func uint64To64(x uint64, mode RoundingDirection) coef64 {
	return intTo64(false, x, mode)
}

// intParts64 rounds x to an integer in mode and describes the result as a
// magnitude: m is the rounded integer's magnitude and neg its sign, valid
// unless big, which says that the magnitude exceeds a uint64 (m is then
// zero). inexact says that a non-zero fraction was discarded. For a NaN or
// an infinity, kind says so and the rest is meaningless.
//
// The value is c × 10^exp. With a non-negative exponent it is an integer
// and scaled, which cScale64 does without overflow for any exponent, up to
// the type. With a negative one the digits below the units are dropped in a
// single shift, whose class is all that the rounding direction needs; the
// quotient is at most a coefficient, so adding one cannot carry out of the
// type.
func intParts64(x coef64, mode RoundingDirection) (kind Kind, neg bool, m uint64, big, inexact bool) {
	neg, c, exp, xok := unpackFirst64(x)
	kind = KindFinite
	if !xok {
		kind, neg, c, exp = unpackRest64(x)
	}
	if kind != KindFinite {
		return kind, neg, 0, false, false
	}
	if exp >= 0 {
		scaled, over := cScale64(c, exp)
		m, fits := cToU6464(scaled)
		if over || !fits {
			return kind, neg, 0, true, false
		}
		return kind, neg, m, false, false
	}
	q, class := cShift64(c, -exp)
	if class != classZero {
		inexact = true
		q = cAddU6464(q, roundInc(class, mode, neg, cOdd64(q), mode == Round05Up && cZeroOrFive64(q)))
	}
	m, fits := cToU6464(q)
	if !fits {
		return kind, neg, 0, true, inexact
	}
	return kind, neg, m, false, inexact
}

// int64From64 is Int64From64.
func int64From64(x coef64, mode RoundingDirection) (int64, Status) {
	kind, neg, m, big, inexact := intParts64(x, mode)
	return int64Result(kind, neg, m, big, inexact)
}

// uint64From64 is Uint64From64.
func uint64From64(x coef64, mode RoundingDirection) (uint64, Status) {
	kind, neg, m, big, inexact := intParts64(x, mode)
	return uint64Result(kind, neg, m, big, inexact)
}
