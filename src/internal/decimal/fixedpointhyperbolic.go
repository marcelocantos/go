// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal

import (
	"math"
	"math/bits"
)

// This file holds the first path of the hyperbolic functions: sinh, cosh
// and tanh on the fixed-point e^x of fixedpoint.go (expCore), asinh,
// acosh and atanh on its ln(1 + v) (lnCore), with short series near 0 and
// a 4-word binary floating point (wideprecisionarithmetic.go) between
// them. As in fixedpointelementary.go, each function returns the result
// as its 34 digits and whether the rest is above a half, with ok true,
// when its error bound decides the rounding, and ok false when it does
// not; the caller then takes the wide-precision kernel
// (wideprecisionkernel.go).
//
// It is decimal128-c's (core/src/FixedPointHyperbolic.c, e8ef54e,
// 6ac464c).
//
// Error bounds. A value v with a relative error below 2^-R, rounded to 34
// digits (v below 10^34 units, 10^34 < 2^113), is off by less than
// 2^(113 - R) of a unit: fixedDecimal's window is R - 114. expCore's
// e^|x| = y × 10^k has y in [1, 10) and an error below 6 of its 188
// fraction bits, a relative error below 2^-185.4; the 4-word arithmetic
// adds a few in 2^-250 at each step. lnCore's s = ln v has an absolute
// error below 6 of its 192 fraction bits, 2^-189.4, all told.

// decimalValue returns c × 10^q as a 4-word number, from c times or
// divided by 19 digits at a time: |q| is at most 76.
func decimalValue(c u128, q int) wideFloat { return widePow10(4, wideOfU(4, c), q) }

// expValue returns y × 10^k from expCore: y has 188 fraction bits.
func expValue(y *fixed192, k int) wideFloat {
	w := [5]uint64{0, 0, y[0], y[1], y[2]}
	return widePow10(4, wideNorm(4, w[:], 4, false), k)
}

// roundValue returns v, at least 10^-42 and below 2^128, as a result, its
// error being below 2^-window of a unit.
func roundValue(v wideFloat, window int, neg bool) (result, bool) {
	if window < 20 {
		return result{}, false
	}
	return trigRoundValue(v, 0, window, neg)
}

// lnOfValue sets s = ln v, for v at least 1: 192 fraction bits and a
// whole word.
func lnOfValue(v wideFloat, s *[4]uint64) {
	// v = 2^(e - 1) (1 + f), f being the 192 bits after the first
	f := fixed192{v.w[1]<<1 | v.w[0]>>63, v.w[2]<<1 | v.w[1]>>63, v.w[3]<<1 | v.w[2]>>63}
	*s = [4]uint64{}
	addMultiple(s, &fixedLn2, 0, v.e-1)
	lnCore(&f, s)
}

// lnOfTwice sets s = ln 2|x| for |x| = c × 10^q at least 10^30, which is
// asinh |x| and acosh |x| but for 1/(4x²), below 2^-199.
func lnOfTwice(c u128, q int, s *[4]uint64) {
	e := lenU(c) - 1
	var cf u128 // c = 2^e (1 + v)
	if e != 0 {
		cf = shlU(c, 128-e)
	}
	v := fixed192{0, cf.Lo, cf.Hi}
	*s = [4]uint64{}
	addMultiple(s, &fixedLn10, 2, q)
	addMultiple(s, &fixedLn2, 0, e+1)
	lnCore(&v, s)
}

// shlU returns a << s, for 0 <= s < 128.
func shlU(a u128, s int) u128 {
	switch {
	case s >= 64:
		return u128{Hi: a.Lo << uint(s-64)}
	case s == 0:
		return a
	}
	return u128{Hi: a.Hi<<uint(s) | a.Lo>>uint(64-s), Lo: a.Lo << uint(s)}
}

// hyperbolicRoundLog returns s, a logarithm with an absolute error below
// 2^-189.4 and at least 2^-190, or, when halve, half of it, as a result.
// decimal128-c's roundLog in FixedPointHyperbolic.c.
func hyperbolicRoundLog(s *[4]uint64, halve, neg bool) (result, bool) {
	top := 3
	for top > 0 && s[top] == 0 {
		top--
	}
	b := 64*top + bits.Len64(s[top]) // s is in [2^(b - 193), 2^(b - 192)): R = b - 4
	if halve {
		for i := range 3 {
			s[i] = s[i]>>1 | s[i+1]<<63
		}
		s[3] >>= 1
		b--
	}
	window := b - 118
	if window < 20 {
		return result{}, false
	}
	window = min(window, 100)
	guess := int(math.Floor(float64(b-193) * 0.30102999566398120))
	z, aboveHalf, d, ok := fixedDecimal(s[:], 192, guess, window)
	if !ok {
		return result{}, false
	}
	return fixedResult(neg, z, aboveHalf, d-33), true
}

// sinhOverX returns the odd series near 0, for |x| below 2^-16: seven
// terms leave out less than 2^-224 of it. sinh x / x = 1 + x²/3! + x⁴/5!
// + ...
func sinhOverX(x2 wideFloat) wideFloat {
	one := wideOf(4, 1)
	s := one
	for n := uint64(7); n >= 1; n-- {
		s = wideAdd(4, one, wideDivWord(4, wideMul(4, x2, s), (2*n)*(2*n+1)))
	}
	return s
}

// coshSeries returns cosh x = 1 + x²/2! + x⁴/4! + ...
func coshSeries(x2 wideFloat) wideFloat {
	one := wideOf(4, 1)
	s := one
	for n := uint64(7); n >= 1; n-- {
		s = wideAdd(4, one, wideDivWord(4, wideMul(4, x2, s), (2*n-1)*(2*n)))
	}
	return s
}

// asinhOverX returns asinh x / x = 1 - x²/6 + 3x⁴/40 - ..., the ratio of
// the terms being -x² (2n - 1)² / (2n (2n + 1)).
func asinhOverX(x2 wideFloat) wideFloat {
	one := wideOf(4, 1)
	s := one
	for n := uint64(7); n >= 1; n-- {
		s = wideSub(4, one, wideDivWord(4, wideMulWord(4, wideMul(4, x2, s), (2*n-1)*(2*n-1)), (2*n)*(2*n+1)))
	}
	return s
}

// atanhOverX returns atanh x / x = 1 + x²/3 + x⁴/5 + ..., the ratio of
// the terms being x² (2n - 1) / (2n + 1).
func atanhOverX(x2 wideFloat) wideFloat {
	one := wideOf(4, 1)
	s := one
	for n := uint64(7); n >= 1; n-- {
		s = wideAdd(4, one, wideDivWord(4, wideMulWord(4, wideMul(4, x2, s), 2*n-1), 2*n+1))
	}
	return s
}

// hyperbolicNearZero returns fn of x from the series near 0. Each 4-word
// step is low by less than 2^-255 of its value, and the series leave out
// less than 2^-224: R is above 244, so the window can be 130. It must be
// that wide for a short x, whose first terms can be exact in 34 digits:
// cosh 4E-16 = 1 + 8E-32 + 6.7E-64. decimal128-c's nearZero.
func hyperbolicNearZero(fn wideHyperbolic, neg bool, x wideFloat) (result, bool) {
	x2 := wideSqr(4, x)
	var v wideFloat
	switch fn {
	case wideSinh:
		v = wideMul(4, x, sinhOverX(x2))
	case wideCosh:
		v = coshSeries(x2)
	case wideTanh:
		v = wideDiv(4, wideMul(4, x, sinhOverX(x2)), coshSeries(x2))
	case wideAsinh:
		v = wideMul(4, x, asinhOverX(x2))
	default: // atanh
		v = wideMul(4, x, atanhOverX(x2))
	}
	return roundValue(v, 130, neg)
}

// hyperbolicOfExp returns sinh, cosh or tanh. decimal128-c's expBased.
func hyperbolicOfExp(fn wideHyperbolic, neg bool, c u128, q int) (result, bool) {
	var o [5]uint64
	toFixed(&o, c, q)               // |x|, below 10^5 here, and at least 10^-20
	if o[4] == 0 && o[3]>>48 == 0 { // below 2^-16
		return hyperbolicNearZero(fn, neg, decimalValue(c, q))
	}
	if fn == wideTanh {
		if o[4] >= 40 { // 1 - 2e^-2|x| (1 - ...), and 2e^-80 is below half a unit below 1
			return fixedNudge(neg, u128{Lo: 1}, 0, false), true
		}
		// tanh |x| = 1 - 2 / (e^2|x| + 1). With t its value, the error is
		// below 2^-185.3 (1 - t): R = 184.3 + t.e.
		for i := 4; i > 0; i-- {
			o[i] = o[i]<<1 | o[i-1]>>63
		}
		o[0] <<= 1
		y, k, ok := expCore(&o, false)
		if !ok {
			return result{}, false
		}
		one := wideOf(4, 1)
		t := wideSub(4, one, wideScale(wideInv(4, wideAdd(4, expValue(&y, k), one)), 1))
		return roundValue(t, 69+t.e, neg)
	}
	if o[4] >= 70 { // e^|x| / 2 = e^(|x| - ln 2): e^-|x| is below 2^-89 of a unit, and expFixed's error 2^-75
		if o[4] >= 14200 { // e^14200 / 2 is above 10^6166
			return resOverflow(neg), true
		}
		var b uint64
		for i := range 4 {
			o[i], b = bits.Sub64(o[i], fixedLn2[i], b)
		}
		o[4] -= b
		z, aboveHalf, e10, ok := expFixed(&o, false, 0, false, 74)
		if !ok {
			return result{}, false
		}
		return fixedResult(neg, z, aboveHalf, e10), true
	}
	// (e^|x| -+ e^-|x|) / 2. The error of each is below 2^-185.4 of it:
	// for the difference d and the sum s, below 2^-185.4 s, so R = 184.4 -
	// (s.e - d.e).
	o2 := o
	y1, k1, ok := expCore(&o, false)
	if !ok {
		return result{}, false
	}
	y2, k2, ok := expCore(&o2, true)
	if !ok {
		return result{}, false
	}
	e1, e2 := expValue(&y1, k1), expValue(&y2, k2)
	sum := wideAdd(4, e1, e2)
	if fn == wideCosh {
		return roundValue(wideScale(sum, -1), 69, false)
	}
	d := wideSub(4, e1, e2)
	return roundValue(wideScale(d, -1), 69-(sum.e-d.e), neg)
}

// hyperbolicOfLog returns asinh, acosh or atanh. decimal128-c's lnBased.
func hyperbolicOfLog(fn wideHyperbolic, neg bool, c u128, q int) (result, bool) {
	sci := q + digitsU(c) - 1
	var s [4]uint64
	if sci >= 30 { // asinh or acosh: ln 2|x|
		lnOfTwice(c, q, &s)
		return hyperbolicRoundLog(&s, false, neg)
	}
	x, one := decimalValue(c, q), wideOf(4, 1)
	if fn != wideAcosh && x.e <= -16 { // below 2^-16
		return hyperbolicNearZero(fn, neg, x)
	}
	if fn == wideAsinh {
		lnOfValue(wideAdd(4, x, wideSqrt(4, wideAdd(4, wideSqr(4, x), one))), &s) // ln(|x| + sqrt(x² + 1))
		return hyperbolicRoundLog(&s, false, neg)
	}
	// |x - 1|, exactly when q is from -34 to 0
	var less wideFloat
	if q <= 0 && q >= -34 {
		unit := pow10U(-q)
		if cmpU(c, unit) < 0 {
			less = decimalValue(subU(unit, c), q)
		} else {
			less = decimalValue(subU(c, unit), q)
		}
	} else {
		less = wideSub(4, x, one)
	}
	less.neg = false
	if fn == wideAcosh && less.e <= -16 { // d = x - 1 below 2^-16: 2 asinh sqrt(d/2), as hyperbolicNearZero
		half := wideScale(less, -1)
		y := wideSqrt(4, half)
		return roundValue(wideScale(wideMul(4, y, asinhOverX(half)), 1), 130, false)
	}
	if fn == wideAcosh { // ln(1 + d + sqrt(d (d + 2))), d = x - 1
		lnOfValue(wideAdd(4, one, wideAdd(4, less, wideSqrt(4, wideMul(4, less, wideAdd(4, less, wideOf(4, 2)))))), &s)
		return hyperbolicRoundLog(&s, false, false)
	}
	lnOfValue(wideDiv(4, wideAdd(4, one, x), less), &s) // atanh: ln((1 + |x|) / (1 - |x|)) / 2
	return hyperbolicRoundLog(&s, true, neg)
}

// fixedPointHyperbolic returns fn of x = ±c × 10^q, for the x that
// wideHyperbolicResult takes and with |x| at least 10^-20 (hyperbolicDec
// nudges smaller ones); tanh's |x| is below 100.
func fixedPointHyperbolic(fn wideHyperbolic, neg bool, c u128, q int) (result, bool) {
	if fn == wideSinh || fn == wideCosh || fn == wideTanh {
		return hyperbolicOfExp(fn, neg, c, q)
	}
	return hyperbolicOfLog(fn, neg, c, q)
}
