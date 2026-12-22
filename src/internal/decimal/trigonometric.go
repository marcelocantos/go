// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal

import "internal/bid"

// This file holds sin, cos and tan of IEEE 754-2019 clause 9.2: of x in
// radians, and sinPi, cosPi and tanPi, of pi x, x in half-revolutions.
// Each is correctly rounded.
//
// sin, cos and tan: only sin(±0), tan(±0) (±0) and cos(±0) (+1) are
// exact, with the preferred exponent 0 (9.2.1, 9.2.2): the sine, cosine
// and tangent of a nonzero algebraic number are transcendental
// (Lindemann–Weierstrass). For |x| below 10^-20 the result is x nudged
// toward zero (sin, x - x³/6) or away from it (tan, x + x³/3), or 1
// nudged down (cos, 1 - x²/2). The rest is computed in fixed point
// (fixedpointtrig.go) for |x| below 10^38, with a 4-word series behind it
// for |x| below 10^-3, and otherwise, or when its error bound does not
// decide the rounding, in the wide-precision kernel
// (wideprecisionkernel.go), whose reduction takes any exponent.
//
// sinPi, cosPi and tanPi: the exact results are the zeros and poles of
// 9.2.1 and the values 1 and -1, with the preferred exponent 0 (9.2.2).
// Every other result is inexact: for a rational x, sin pi x is rational
// only at 0, ±1/2 and ±1 (Niven), and ±1/2 needs an x of the form n +
// 1/6, which is not a decimal; tan pi x likewise only at 0 and ±1. x = c
// × 10^-k is reduced exactly, in integers: its fraction of a revolution
// (2 half-revolutions; 1 for tanPi) is N / 10^k, which the symmetries
// fold to g in (0, 1/4], and the result is sin, cos, tan or cot of pi g.
// An integer x (k at most 0) and the folds that land on 0, 1/4 or 1/2 are
// the exact results; the rest go to the fixed-point kernels or, when
// their error bound does not decide the rounding, to the wide-precision
// kernel.
//
// It is decimal128-c's (core/src/D128Trig.c, 4c4a943, and
// core/src/D128TrigPi.c, c8ddff1), after decimal128-c-libbid 648b420
// (src/bid128_trig.c, trig) for the special values and the tiny
// arguments. The coefficient and exponent of x are those it is stored
// with: the paths depend on them, and so does decimal128-c.

// A trigPiFunction names sinPi, cosPi or tanPi.
type trigPiFunction int

const (
	trigSinPi trigPiFunction = iota
	trigCosPi
	trigTanPi
)

// trigPiKernel returns fn of pi g, g = n × 10^-k / 2^a in (0, 1/4].
func trigPiKernel(fn wideTrigPi, neg bool, n u128, k, a int) result {
	if fn == wideCosPi && digitsU(n)-k <= -18 {
		// cos pi g = 1 - (pi g)²/2 + ..., g below 10^-18: less than a
		// tenth of a unit below 1
		return fixedNudge(neg, u128{Lo: 1}, 0, false)
	}
	if r, ok := fixedPointTrigPi(fn, neg, n, k, a); ok {
		return r
	}
	return wideTrigPiResult(fn, neg, n, k, a)
}

// signedOne returns ±1, exactly.
func (f *format) signedOne(neg bool) result { return f.exact(neg, u128{Lo: 1}, 0, 0) }

// trigPiDec returns fn of x.
func (f *format) trigPiDec(x dec, fn trigPiFunction) result {
	if x.kind == bid.KindInf {
		return resNaN()
	}
	xneg, c := x.neg, x.c
	k := -x.e
	if c.Hi|c.Lo == 0 || k <= 0 { // an integer: its multiples of 10 are even
		odd := k == 0 && c.Lo&1 != 0
		switch fn {
		case trigCosPi:
			return f.signedOne(odd)
		case trigTanPi:
			return resZero(xneg != odd, 0) // 9.2.1
		}
		return resZero(xneg, 0)
	}
	if k > 34 { // |x| below 1/10
		switch fn {
		case trigSinPi:
			return trigPiKernel(wideSinPi, xneg, c, k, 0)
		case trigCosPi:
			return trigPiKernel(wideCosPi, false, c, k, 0)
		}
		return trigPiKernel(wideTanPi, xneg, c, k, 0)
	}
	// |x| = m + lo / 10^k, m odd or even
	d := pow10U(k)
	lo, odd := fixedFractionOfTen(c, k)
	if lo.Hi|lo.Lo == 0 {
		switch fn {
		case trigCosPi:
			return f.signedOne(odd)
		case trigTanPi:
			return resZero(xneg != odd, 0)
		}
		return resZero(xneg, 0)
	}
	lo2 := addU(lo, lo)
	if fn == trigTanPi {
		if lo2 == d {
			return resInf(xneg != odd) // 9.2.1
		}
		neg := xneg
		if cmpU(d, lo2) < 0 { // tan pi (1 - f) = -tan pi f
			lo = subU(d, lo)
			lo2 = addU(lo, lo)
			neg = !neg
		}
		lo4 := addU(lo2, lo2)
		if lo4 == d {
			return f.signedOne(neg)
		}
		if cmpU(lo4, d) < 0 {
			return trigPiKernel(wideTanPi, neg, lo, k, 0)
		}
		return trigPiKernel(wideCotPi, neg, subU(d, lo2), k, 1) // tan pi f = cot pi (1/2 - f)
	}
	// sin pi (m + f) = (-1)^m sin pi f, cos pi (m + f) = (-1)^m cos pi f
	neg := odd
	if fn == trigSinPi {
		neg = xneg != odd
	}
	if cmpU(d, lo2) < 0 { // sin pi (1 - f) = sin pi f, cos pi (1 - f) = -cos pi f
		lo = subU(d, lo)
		lo2 = addU(lo, lo)
		if fn == trigCosPi {
			neg = !neg
		}
	}
	if cmpU(lo2, d) >= 0 { // f = 1/2
		if fn == trigSinPi {
			return f.signedOne(neg)
		}
		return resZero(false, 0)
	}
	lo4 := addU(lo2, lo2)
	near := cmpU(d, lo4) >= 0 // f at most 1/4: the kernel of the function itself
	kn := wideCosPi
	if (fn == trigSinPi) == near {
		kn = wideSinPi
	}
	if near {
		return trigPiKernel(kn, neg, lo, k, 0)
	}
	return trigPiKernel(kn, neg, subU(d, lo2), k, 1) // sin pi f = cos pi (1/2 - f)
}

// trigDec returns sin, cos or tan of x.
func (f *format) trigDec(x dec, fn wideTrig) result {
	if x.kind == bid.KindInf {
		return resNaN()
	}
	neg, c, q := x.neg, x.c, x.e
	if x.isZero() {
		if fn == wideCos {
			return resOne()
		}
		return resZero(neg, 0)
	}
	n := digitsU(c)
	if q+n <= -20 { // 1 - x²/2, or x and a term in x³
		if fn == wideCos {
			return fixedNudge(false, u128{Lo: 1}, 0, false)
		}
		return fixedNudge(neg, c, q, fn == wideTan)
	}
	if q+n <= 38 {
		if r, ok := fixedPointTrig(fn, neg, c, q); ok {
			return r
		}
	}
	if q+n <= -3 {
		if r, ok := fixedPointTrigNearZero(fn, neg, c, q); ok {
			return r
		}
	}
	return wideTrigResult(fn, neg, c, q)
}
