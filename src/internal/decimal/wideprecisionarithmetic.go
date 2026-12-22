// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal

import (
	"math"
	"math/bits"
)

// This file holds a binary floating point of bn 64-bit words: add,
// multiply, divide, square root and times a power of ten, each right to a
// few last bits. The wide-precision kernel (wideprecisionkernel.go) uses
// it at 6 and 12 words, and the fixed-point trigonometric and hyperbolic
// functions (fixedpointtrig.go, fixedpointhyperbolic.go) at 4. A number
// is (-1)^neg × 0.w × 2^e, with the top bit of w set, or zero, with w all
// 0.
//
// It is decimal128-c's (core/src/WidePrecisionArithmeticBody.h, 6ac464c,
// 7cc87a7), from decimal128-c-libbid 648b420 (src/bid_wide_impl.h). C
// includes the body once for each word count and names its functions
// name_wBN; here each function takes the word count bn (4, 6 or 12), and
// a wideFloat keeps room for 12 words, of which it uses the low bn.

// A wideFloat is (-1)^neg × 0.w[0:bn] × 2^e (C's wf).
type wideFloat struct {
	w   [12]uint64
	e   int
	neg bool
}

// wideIsZero reports whether a is zero.
func wideIsZero(bn int, a *wideFloat) bool { return a.w[bn-1] == 0 }

// wideNorm returns w, at least bn+1 words, times 2^e, normalized. A shift
// by 64 gives 0, so a shift of 0 needs no case of its own.
func wideNorm(bn int, w []uint64, e int, neg bool) wideFloat {
	var r wideFloat
	n := len(w)
	top := n - 1
	for top >= 0 && w[top] == 0 {
		top--
	}
	if top < 0 {
		return r
	}
	sh := uint(bits.LeadingZeros64(w[top]))
	i := 0
	for ; i < bn && top-i-1 >= 0; i++ {
		r.w[bn-1-i] = w[top-i]<<sh | w[top-i-1]>>(64-sh)
	}
	if i < bn {
		r.w[bn-1-i] = w[top-i] << sh // the last word; any below it are 0
	}
	r.e = e - 64*(n-1-top) - int(sh)
	r.neg = neg
	return r
}

// wideOf returns v.
func wideOf(bn int, v int64) wideFloat {
	var w [13]uint64
	if v < 0 {
		w[bn] = uint64(0) - uint64(v)
	} else {
		w[bn] = uint64(v)
	}
	return wideNorm(bn, w[:bn+1], 64, v < 0)
}

// wideOfU returns c.
func wideOfU(bn int, c u128) wideFloat {
	var w [13]uint64
	w[bn] = c.Hi
	w[bn-1] = c.Lo
	return wideNorm(bn, w[:bn+1], 128, false)
}

// wideLoad returns the top bn of the 12 words c, times 2^e.
func wideLoad(bn int, c *[12]uint64, e int) wideFloat {
	r := wideFloat{e: e}
	for i := 0; i < bn; i++ {
		r.w[i] = c[12-bn+i]
	}
	return r
}

// wideMul returns a × b.
func wideMul(bn int, a, b wideFloat) wideFloat {
	var p [24]uint64
	wordsMul(p[:2*bn], a.w[:bn], b.w[:bn])
	return wideNorm(bn, p[:2*bn], a.e+b.e, a.neg != b.neg)
}

// wideSqr returns a², as wideMul(bn, a, a) does: the exact square,
// normalized.
func wideSqr(bn int, a wideFloat) wideFloat {
	var p [24]uint64
	wordsSqr(p[:2*bn], a.w[:bn])
	return wideNorm(bn, p[:2*bn], 2*a.e, false)
}

// wideMulWord returns a × m.
func wideMulWord(bn int, a wideFloat, m uint64) wideFloat {
	var p [13]uint64
	mw := [1]uint64{m}
	wordsMul(p[:bn+1], mw[:], a.w[:bn])
	return wideNorm(bn, p[:bn+1], a.e+64, a.neg)
}

// wideDivWord returns a / d. A d below 2^32 takes two machine divisions a
// word (divSmall), where bits.Div64 is many steps: the same quotient.
func wideDivWord(bn int, a wideFloat, d uint64) wideFloat {
	var q [14]uint64
	var r uint64
	if d>>32 == 0 {
		for i := bn + 1; i >= 2; i-- {
			q[i], r = divSmall(r, a.w[i-2], d)
		}
		q[1], r = divSmall(r, 0, d)
		q[0], _ = divSmall(r, 0, d)
		return wideNorm(bn, q[:bn+2], a.e, a.neg)
	}
	for i := bn + 1; i >= 0; i-- {
		var lo uint64
		if i >= 2 {
			lo = a.w[i-2]
		}
		q[i], r = bits.Div64(r, lo, d)
	}
	return wideNorm(bn, q[:bn+2], a.e, a.neg)
}

// wideDivPow10Word returns a / 10^k, k from 0 to 19: wideDivWord by 10^k
// with reciprocal multiplies, no divide.
func wideDivPow10Word(bn int, a wideFloat, k int) wideFloat {
	var q [14]uint64
	copy(q[2:bn+2], a.w[:bn])
	wordsDivPow10(q[:bn+2], k, 0)
	return wideNorm(bn, q[:bn+2], a.e, a.neg)
}

// wideNeg returns -a.
func wideNeg(a wideFloat) wideFloat {
	a.neg = !a.neg
	return a
}

// wideScale returns a × 2^n.
func wideScale(a wideFloat, n int) wideFloat {
	a.e += n
	return a
}

// wideAdd returns a + b.
func wideAdd(bn int, a, b wideFloat) wideFloat {
	if wideIsZero(bn, &a) {
		return b
	}
	if wideIsZero(bn, &b) {
		return a
	}
	if a.e < b.e {
		a, b = b, a
	}
	if a.e-b.e > 64*(bn+1) {
		return a
	}
	var x, y, z [14]uint64
	var c uint64
	for i := 0; i < bn; i++ {
		x[i+1] = a.w[i]
		y[i+1] = b.w[i]
	}
	wordsShr(z[:bn+2], y[:bn+2], a.e-b.e)
	if a.neg == b.neg {
		for i := 0; i < bn+2; i++ {
			x[i], c = bits.Add64(x[i], z[i], c)
		}
		return wideNorm(bn, x[:bn+2], a.e+64, a.neg)
	}
	for i := 0; i < bn+2; i++ {
		x[i], c = bits.Sub64(x[i], z[i], c)
	}
	if c != 0 {
		wordsNeg(x[:bn+2])
	}
	return wideNorm(bn, x[:bn+2], a.e+64, a.neg != (c != 0))
}

// wideSub returns a - b.
func wideSub(bn int, a, b wideFloat) wideFloat { return wideAdd(bn, a, wideNeg(b)) }

// wideToFloat returns a as a float64, for an exponent below 1000 in size.
func wideToFloat(bn int, a wideFloat) float64 {
	d := math.Ldexp(float64(a.w[bn-1])+float64(a.w[bn-2])*0x1p-64, a.e-64)
	if a.neg {
		return -d
	}
	return d
}

// wideOfFloat returns d.
func wideOfFloat(bn int, d float64) wideFloat {
	m, e := math.Frexp(d)
	return wideScale(wideOf(bn, int64(math.Ldexp(m, 53))), e-53)
}

// wideInv returns 1 / a: Newton steps from a float64.
func wideInv(bn int, a wideFloat) wideFloat {
	e := a.e
	a.e = 0
	r := wideOfFloat(bn, 1/wideToFloat(bn, a))
	for b := 50; b < 64*bn; b *= 2 {
		r = wideAdd(bn, r, wideMul(bn, r, wideSub(bn, wideOf(bn, 1), wideMul(bn, a, r))))
	}
	return wideScale(r, -e)
}

// wideDiv returns a / b.
func wideDiv(bn int, a, b wideFloat) wideFloat { return wideMul(bn, a, wideInv(bn, b)) }

// widePow10 returns a × 10^j.
func widePow10(bn int, a wideFloat, j int) wideFloat {
	n := j
	if j < 0 {
		n = -j
	}
	if n <= 76 {
		for ; n > 0; n -= 19 {
			t := min(n, 19)
			if j < 0 {
				a = wideDivPow10Word(bn, a, t)
			} else {
				a = wideMulWord(bn, a, pow10Word[t])
			}
		}
		return a
	}
	r, p := wideOf(bn, 1), wideOf(bn, 10)
	for ; n > 0; n >>= 1 {
		if n&1 != 0 {
			r = wideMul(bn, r, p)
		}
		p = wideSqr(bn, p)
	}
	if j < 0 {
		return wideDiv(bn, a, r)
	}
	return wideMul(bn, a, r)
}

// wideSqrt returns the square root of a >= 0: Newton steps on the
// reciprocal root from a float64.
func wideSqrt(bn int, a wideFloat) wideFloat {
	if wideIsZero(bn, &a) {
		return a
	}
	half := a.e >> 1
	a.e &= 1
	r := wideOfFloat(bn, 1/math.Sqrt(wideToFloat(bn, a)))
	for b := 50; b < 64*bn; b *= 2 {
		t := wideSub(bn, wideOf(bn, 1), wideMul(bn, a, wideSqr(bn, r)))
		r = wideAdd(bn, r, wideScale(wideMul(bn, r, t), -1))
	}
	return wideScale(wideMul(bn, a, r), half)
}

// wordsSqr sets r[:2×len(a)] to a × a, as wordsMul(r, a, a) gives it: the
// products of two different words once, doubled, then the squares of the
// words. decimal128-c's words_sqr (6ac464c).
func wordsSqr(r, a []uint64) {
	n := len(a)
	r = r[:2*n]
	clear(r)
	for i := 0; i < n; i++ {
		var c uint64
		for j := i + 1; j < n; j++ {
			c, r[i+j] = mulAddAdd(a[i], a[j], r[i+j], c)
		}
		r[i+n] = c
	}
	var top, c uint64
	for i := range r {
		w := r[i]
		r[i] = w<<1 | top
		top = w >> 63
	}
	for i := 0; i < n; i++ {
		hi, lo := bits.Mul64(a[i], a[i])
		r[2*i], c = bits.Add64(r[2*i], lo, c)
		r[2*i+1], c = bits.Add64(r[2*i+1], hi, c)
	}
}

// wordsDivPow10 divides the words w, least significant first, with r
// (below 10^k) above them, by 10^k in place, k in [0, 19], and returns
// the remainder: divPow10Word down the words, as decimal128-c's
// divPow10w and turns do with udiv128_pow10 (7cc87a7).
func wordsDivPow10(w []uint64, k int, r uint64) uint64 {
	for i := len(w) - 1; i >= 0; i-- {
		w[i], r = divPow10Word(r, w[i], k)
	}
	return r
}
