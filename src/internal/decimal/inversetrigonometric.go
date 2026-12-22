// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal

import (
	"internal/bid"
	"math/bits"
)

// This file holds asin, acos, atan and atan2 of IEEE 754-2019 clause 9.2,
// in radians, and asinPi, acosPi, atanPi and atan2Pi, in
// half-revolutions. Each is correctly rounded. Table 9.1 gives their
// domains (asin, acos, asinPi and acosPi of |x| > 1 are invalid) and 9.2.1
// their special values; the exact results take the preferred exponent 0
// (9.2.2). Only zeros and the half-revolution forms at their rational
// points are exact: asinPi(±1) = ±1/2, acosPi(0) = 1/2, acosPi(-1) = 1,
// acosPi(1) = acos(1) = +0, atanPi(±1) = ±1/4, atanPi(±Inf) = ±1/2,
// atan2Pi(y, x) at |y| = |x| (±1/4, ±3/4), and 9.2.1's constants of
// atan2Pi. atan2(y, x) and atan2Pi(y, x) take y first.
//
// The rest is the angle of a point, in fixed point (fixedpointtrig.go)
// or, when its error bound does not decide the rounding, in the
// wide-precision kernel (wideprecisionkernel.go). Tiny arguments: asin x
// = x + x³/6 + ... is x nudged away from zero, atan x = x - x³/3 + ...
// toward it; a tiny y/x makes atan2 a nudge of y/x, of pi or of pi/2.
//
// It is decimal128-c's (core/src/D128InverseTrig.c, 853412f), after
// decimal128-c-libbid 648b420 (src/bid128_trig.c, arc, atan, atan2) for
// the special values and the tiny arguments, with the half-revolution
// forms added.

// A trigConstant is a constant c × 10^q given by its first 34 digits and
// whether the rest is above a half.
type trigConstant struct {
	c         u128
	aboveHalf bool
}

// arcExact returns ±v × 10^q, an exact result: 1/4, 1/2, 3/4 or 1 (25,
// -2; 5, -1; 75, -2; 1, 0).
func (f *format) arcExact(neg bool, v uint64, q int) result {
	return f.exact(neg, u128{Lo: v}, int64(q), 0)
}

// arcConstant returns k × 10^q, nudged (by less than a tenth of a unit)
// by a term too small to cross a half.
func arcConstant(neg bool, k trigConstant, q int) result {
	if k.aboveHalf {
		return fixedNudge(neg, addU(k.c, u128{Lo: 1}), q, false)
	}
	return fixedNudge(neg, k.c, q, true)
}

// arcHalfPi returns ±pi/2.
func arcHalfPi(neg bool) result { return arcConstant(neg, trigDecPiOver2, -33) }

// arcFullPi returns ±pi.
func arcFullPi(neg bool) result { return arcConstant(neg, trigDecPi, -33) }

// times10 returns a × 10 + d, below 2^128.
func times10(a u128, d uint64) u128 {
	hi, lo := bits.Mul64(a.Lo, 10)
	hi += a.Hi * 10
	var c uint64
	lo, c = bits.Add64(lo, d, 0)
	return u128{Hi: hi + c, Lo: lo}
}

// arcQuotient returns y/x = yc × 10^yq / (xc × 10^xq) as z × 10^e, z of
// 36 digits (35 if it is 10^35 less 1), and whether the quotient is
// exact (no remainder): long division, digit by digit.
func arcQuotient(yc u128, yq int, xc u128, xq int) (z u128, e int, exact bool) {
	var digits [34]uint64
	ny := 0
	for t := yc; t.Hi|t.Lo != 0; ny++ {
		var r uint64
		t, r = divWordU(t, 10)
		digits[ny] = r
	}
	var r u128
	limit := pow10U(35)
	e = yq - xq
	for i := ny - 1; ; i-- {
		var d uint64
		switch {
		case i >= 0:
			d = digits[i]
		case cmpU(z, limit) >= 0:
			return z, e, r.Hi|r.Lo == 0
		default:
			e--
		}
		r = times10(r, d) // below 10 xc, under 2^117
		var qd uint64
		for cmpU(r, xc) >= 0 {
			r = subU(r, xc)
			qd++
		}
		z = times10(z, qd)
	}
}

// arcQuotientRounded returns z × 10^e, a little more (when !exact: z is
// y/x cut short) or a little less (exact: z less 1 and above a half).
func arcQuotientRounded(neg bool, z u128, e int, exact bool) result {
	if exact {
		return fixedResult(neg, subU(z, u128{Lo: 1}), true, e)
	}
	return fixedResult(neg, z, false, e)
}

// arcAngle returns the angle of the point (±xc × 10^xq, yc × 10^yq), - if
// left, both not zero and finite, with the sign neg, in radians or, if
// pi, in half-revolutions; not an exact result.
func arcAngle(pi, neg, left bool, yc u128, yq int, xc u128, xq int) result {
	ny, nx := digitsU(yc), digitsU(xc)
	delta := (yq + ny) - (xq + nx) // y/x in (10^(delta - 1), 10^(delta + 1))
	if delta >= 40 {               // pi/2 less (or, left, more) x/y, below 10^-39
		if pi {
			return fixedNudge(neg, u128{Lo: 5}, -1, left)
		}
		return arcHalfPi(neg)
	}
	if delta <= -40 { // y/x below 10^-39
		if left { // pi less it
			if pi {
				return fixedNudge(neg, u128{Lo: 1}, 0, false)
			}
			return arcFullPi(neg)
		}
		if !pi { // y/x less a relative 10^-78 at most: 36 digits leave it on the same side of each half
			z, e, exact := arcQuotient(yc, yq, xc, xq)
			return arcQuotientRounded(neg, z, e, exact)
		}
		// (y/x)/pi, its series' second term below 10^-78 of the first: y/x
		// moved to 10^-40, and the power of ten after
		q := -40 - ny + nx
		e10 := (yq - xq) - q
		if r, ok := fixedPointAngle(true, neg, false, yc, xc, q, e10); ok {
			return r
		}
		return wideAngle(wideAtan2, true, neg, false, yc, yq, xc, xq)
	}
	if r, ok := fixedPointAngle(pi, neg, left, yc, xc, yq-xq, 0); ok {
		return r
	}
	if !pi && !left && delta <= -3 {
		if r, ok := fixedPointArcNearZero(false, neg, yc, xc, yq-xq); ok {
			return r
		}
	}
	if !pi && !left && delta <= -19 {
		// A y/x below 10^-18 that is exact in 36 digits leaves atan(y/x) =
		// y/x (1 - (y/x)²/3 + ...) too near it for the fixed-point bound;
		// it is y/x nudged down.
		if z, e, exact := arcQuotient(yc, yq, xc, xq); exact {
			return arcQuotientRounded(neg, z, e, true)
		}
	}
	return wideAngle(wideAtan2, pi, neg, left, yc, yq, xc, xq)
}

// atanDec returns atan x, or atanPi x if pi.
func (f *format) atanDec(x dec, pi bool) result {
	neg := x.neg
	switch {
	case x.kind == bid.KindInf: // 9.2.1
		if pi {
			return f.arcExact(neg, 5, -1)
		}
		return arcHalfPi(neg)
	case x.isZero():
		return resZero(neg, 0)
	}
	c, q := x.c, x.e
	n := digitsU(c)
	if pi && q+n == 1 && q <= 0 && c == pow10U(n-1) {
		return f.arcExact(neg, 25, -2) // atanPi(±1)
	}
	if !pi && q+n <= -20 { // x - x³/3
		return fixedNudge(neg, c, q, false)
	}
	return arcAngle(pi, neg, false, c, q, u128{Lo: 1}, 0)
}

// asinDec returns asin x, or acos x if acos, or their half-revolution
// forms if pi.
func (f *format) asinDec(x dec, acos, pi bool) result {
	if x.kind == bid.KindInf {
		return resNaN()
	}
	neg := x.neg
	if x.isZero() {
		switch {
		case !acos:
			return resZero(neg, 0)
		case pi:
			return f.arcExact(false, 5, -1)
		}
		return arcHalfPi(false)
	}
	c, q := x.c, x.e
	n := digitsU(c)
	sci := q + n
	if sci >= 1 { // |x| at least 1
		if sci > 1 || q > 0 || cmpU(pow10U(n-1), c) < 0 {
			return resNaN()
		}
		switch {
		case !acos: // ±1
			if pi {
				return f.arcExact(neg, 5, -1)
			}
			return arcHalfPi(neg)
		case !neg:
			return resZero(false, 0) // 9.2.1
		case pi:
			return f.arcExact(false, 1, 0)
		}
		return arcFullPi(false)
	}
	switch {
	case acos:
		if sci <= -36 { // pi/2 less x, x below a thousandth of a unit of pi/2's last digit
			if pi {
				return fixedNudge(false, u128{Lo: 5}, -1, neg)
			}
			return arcHalfPi(false)
		}
	case !pi && sci <= -20:
		return fixedNudge(neg, c, q, true) // x + x³/6
	case pi && sci <= -40: // x / pi: as atanPi, the terms in x³ below 10^-78 of it
		qs := -40 - n
		e10 := q - qs
		if r, ok := fixedPointAngle(true, neg, false, c, u128{Lo: 1}, qs, e10); ok {
			return r
		}
		return wideAngle(wideAsin, true, neg, false, c, q, u128{}, 0)
	}
	if r, ok := fixedPointArcSinCos(acos, pi, neg, c, q); ok {
		return r
	}
	if !acos && !pi && sci <= -3 {
		if r, ok := fixedPointArcNearZero(true, neg, c, u128{Lo: 1}, q); ok {
			return r
		}
	}
	if acos {
		return wideAngle(wideAcos, pi, false, neg, u128{}, 0, c, q)
	}
	return wideAngle(wideAsin, pi, neg, false, c, q, u128{}, 0)
}

// scaleTen returns c × 10^k, below 10^34.
func scaleTen(c u128, k int) u128 {
	for ; k > 0; k -= 19 {
		t := pow10Word[min(k, 19)]
		hi, lo := bits.Mul64(c.Lo, t)
		c = u128{Hi: hi + c.Hi*t, Lo: lo}
	}
	return c
}

// atan2Dec returns atan2(y, x), or atan2Pi(y, x) if pi. Neither is a
// NaN.
func (f *format) atan2Dec(y, x dec, pi bool) result {
	neg, left := y.neg, x.neg
	yinf, xinf := y.kind == bid.KindInf, x.kind == bid.KindInf
	// 9.2.1's special cases: constants, inexact unless 0 in radians,
	// exact in half-revolutions
	switch {
	case y.isZero(), xinf && !yinf:
		switch {
		case !left:
			return resZero(neg, 0)
		case pi:
			return f.arcExact(neg, 1, 0)
		}
		return arcFullPi(neg)
	case yinf && xinf:
		switch {
		case pi && left:
			return f.arcExact(neg, 75, -2)
		case pi:
			return f.arcExact(neg, 25, -2)
		case left:
			return arcConstant(neg, trigDec3PiOver4, -33)
		}
		return arcConstant(neg, trigDecPiOver4, -34)
	case yinf, x.isZero():
		if pi {
			return f.arcExact(neg, 5, -1)
		}
		return arcHalfPi(neg)
	}
	yc, xc, yq, xq := y.c, x.c, y.e, x.e
	if pi { // |y| = |x|: ±1/4 or ±3/4
		if yq+digitsU(yc) == xq+digitsU(xc) {
			// aligned: the one with the larger exponent times 10^(the
			// difference), below 10^34
			k := yq - xq
			a, b := yc, xc
			if k > 0 {
				a = scaleTen(yc, k)
			}
			if k < 0 {
				b = scaleTen(xc, -k)
			}
			if a == b {
				if left {
					return f.arcExact(neg, 75, -2)
				}
				return f.arcExact(neg, 25, -2)
			}
		}
	}
	return arcAngle(pi, neg, left, yc, yq, xc, xq)
}
