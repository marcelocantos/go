// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal

import "internal/bid"

// This file holds sinh, cosh, tanh, asinh, acosh and atanh of IEEE
// 754-2019 clause 9.2, each correctly rounded. Each result is inexact
// except at the 9.2.1 values (0, 1, infinities); an exact zero takes the
// preferred exponent 0 (9.2.2). None of the other values is exact: each
// is a function of a nonzero algebraic number with a transcendental value
// (Lindemann–Weierstrass).
//
// For |x| below 10^-20 the result is x (or 1, for cosh) nudged by the
// next term of the series; tanh of |x| from 100 up is 1 nudged down; sinh
// and cosh of |x| from 10^5 up overflow. The rest is computed in fixed
// point (fixedpointhyperbolic.go) or, when its error bound does not
// decide the rounding, in the wide-precision kernel
// (wideprecisionkernel.go).
//
// It is decimal128-c's (core/src/D128Hyperbolic.c, a319f6e, e8ef54e),
// from decimal128-c-libbid 648b420 (src/bid128_trig.c, hyper). The
// coefficient and exponent of x are those it is stored with, as there.

// resOverflow returns a result beyond every format's range.
func resOverflow(neg bool) result {
	return result{dec: dec{neg: neg, c: u128{Lo: 1}, e: farExp}, sticky: true}
}

// hyperbolicDec returns fn of x.
func (f *format) hyperbolicDec(x dec, fn wideHyperbolic) result {
	neg := x.neg
	if x.kind == bid.KindInf {
		switch {
		case fn == wideAtanh, fn == wideAcosh && neg:
			return resNaN()
		case fn == wideTanh:
			return f.signedOne(neg)
		case fn == wideCosh:
			return resInf(false)
		}
		return resInf(neg)
	}
	if x.isZero() {
		switch fn {
		case wideCosh:
			return resOne()
		case wideAcosh:
			return resNaN()
		}
		return resZero(neg, 0)
	}
	c, q := x.c, x.e
	n := digitsU(c)
	if fn == wideAcosh || fn == wideAtanh {
		one := q+n == 1 && c == pow10U(n-1)
		below := q+n < 1
		if one && fn == wideAtanh {
			return resInf(neg) // a division by zero
		}
		if one && !neg {
			return resZero(false, 0) // acosh(1)
		}
		outside := below || neg
		if fn == wideAtanh {
			outside = !below
		}
		if outside {
			return resNaN()
		}
	}
	if q+n <= -20 { // 1 + x²/2, or x and a term in x³
		if fn == wideCosh {
			return fixedNudge(false, u128{Lo: 1}, 0, true)
		}
		return fixedNudge(neg, c, q, fn == wideSinh || fn == wideAtanh)
	}
	if fn == wideTanh && q+n > 2 { // 1 - 2e^-2|x|
		return fixedNudge(neg, u128{Lo: 1}, 0, false)
	}
	if fn == wideCosh {
		neg = false
	}
	if (fn == wideSinh || fn == wideCosh) && q+n > 5 {
		return resOverflow(neg)
	}
	if r, ok := fixedPointHyperbolic(fn, neg, c, q); ok {
		return r
	}
	return wideHyperbolicResult(fn, neg, c, q)
}
