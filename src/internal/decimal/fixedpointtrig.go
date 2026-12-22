// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal

import (
	"math"
	"math/bits"
)

// This file holds the first path of the trigonometric functions and their
// inverses, in fixed point. The half-revolution kernels are sin and cos
// of pi g from a table of step 1/1024 and short series in 192 bits; for
// g below 2^-12 the series alone, on pi g normalized; tan and cot as sin
// times a Newton reciprocal of cos, and the reverse. sin, cos and tan of
// x reduce |x| / pi with 512 bits of 1/pi to the same kernels. The
// inverse functions take the angle of a point (x, y) from a table of
// atan((2j + 1)/128), j from 0 to 63, one division and a short series;
// for y/x below 2^-11 the series alone; asin and acos go through the root
// of 1 - a² by a Newton reciprocal root. A 4-word binary floating point
// (wideprecisionarithmetic.go) and a window of 130 bits are behind them
// for short arguments near 0.
//
// As in fixedpointelementary.go, each function returns the result as its
// 34 digits and whether the rest is above a half, with ok true, when its
// error bound decides the rounding, and ok false when it does not; the
// caller then takes the wide-precision kernel (wideprecisionkernel.go).
//
// It is decimal128-c's (core/src/FixedPointTrig.c and
// core/include/FixedPointTrig.h; c8ddff1, 4c4a943, 853412f, e54a7fb,
// 6ac464c).

// trigRoundValue returns v × 10^e10 as a result, v at least 10^-42 and
// below 2^128, its relative error below 2^-(window + 114) (a 34-digit
// value is below 2^113 units). decimal128-c's roundValue in
// FixedPointTrig.c.
func trigRoundValue(v wideFloat, e10, window int, neg bool) (result, bool) {
	m := [5]uint64{0, v.w[0], v.w[1], v.w[2], v.w[3]} // v = m / 2^(320 - v.e)
	guess := int(math.Floor((float64(v.e) - 1) * 0.30102999566398120))
	z, aboveHalf, d, ok := fixedDecimal(m[:], 320-v.e, guess, window)
	if !ok {
		return result{}, false
	}
	return fixedResult(neg, z, aboveHalf, d-33+e10), true
}

// sinOverT returns sin t / t = 1 - t²/3! + t⁴/5! - ..., for t below
// 2^-9.9: ten terms leave out less than 2^-250.
func sinOverT(t2 wideFloat) wideFloat {
	one := wideOf(4, 1)
	s := one
	for n := uint64(10); n >= 1; n-- {
		s = wideSub(4, one, wideDivWord(4, wideMul(4, t2, s), (2*n)*(2*n+1)))
	}
	return s
}

// cosSeries returns cos t = 1 - t²/2! + t⁴/4! - ...
func cosSeries(t2 wideFloat) wideFloat {
	one := wideOf(4, 1)
	s := one
	for n := uint64(10); n >= 1; n-- {
		s = wideSub(4, one, wideDivWord(4, wideMul(4, t2, s), (2*n-1)*(2*n)))
	}
	return s
}

// fixedShl2 returns a shifted left by 2, its top 2 bits being 0.
func fixedShl2(a fixed192) fixed192 {
	return fixed192{a[0] << 2, a[1]<<2 | a[0]>>62, a[2]<<2 | a[1]>>62}
}

// fixedShl1 returns a shifted left by 1, its top bit being 0.
func fixedShl1(a fixed192) fixed192 {
	return fixed192{a[0] << 1, a[1]<<1 | a[0]>>63, a[2]<<1 | a[1]>>63}
}

// fixedShl returns a shifted left by z, 0 <= z < 64, its top z bits being
// 0.
func fixedShl(a fixed192, z int) fixed192 {
	if z == 0 {
		return a
	}
	s := uint(z)
	return fixed192{a[0] << s, a[1]<<s | a[0]>>(64-s), a[2]<<s | a[1]>>(64-s)}
}

// fixedShr returns a shifted right by s, s at least 0.
func fixedShr(a fixed192, s int) fixed192 {
	var r fixed192
	wordsShr(r[:], a[:], s)
	return r
}

// halfReciprocal returns 1/(2d) for d in [1/2, 1), in (1/2, 1]: two
// Newton steps from a float64, 53, 106, 212 bits. Each step is at most
// the true value (1/d (1 - (1 - dY)²)), and the products are low, so Y
// never passes 1. The result is low by below 4 last bits.
func halfReciprocal(d fixed192) fixed192 {
	y := 0.5 / (float64(d[2])*0x1p-64 + float64(d[1])*0x1p-128)
	r := fixed192{0, 0, ^uint64(0)}
	if y < 1 {
		r[2] = uint64(y * 0x1p64)
	}
	half := fixed192{0, 0, 1 << 63}
	for range 2 { // r += 2 r (1/2 - d r)
		p := fixedMul(&d, &r)
		if p[2]>>63 != 0 {
			e := fixedSub(&p, &half)
			t := fixedShl1(fixedMul(&r, &e))
			r = fixedSub(&r, &t)
		} else {
			e := fixedSub(&half, &p)
			t := fixedShl1(fixedMul(&r, &e))
			r, _ = fixedAdd(&r, &t)
		}
	}
	return r
}

// sinVersSeries returns, from s2 = s² below 2^-16.7, p = 1/3! - s²/5! + ...
// + s¹⁴/17! and q = 1/2! - s²/4! + ... + s¹⁴/16!, so that sin s = s - s
// s² p and vers s = 1 - cos s = s² q. They leave out s¹⁹/19! and s¹⁸/18!,
// below 2^-215 and 2^-202, and are low by below 4 last bits.
func sinVersSeries(s2 fixed192) (p, q fixed192) {
	p = fixedInvFact[17]
	q = fixedInvFact[16]
	for i := 15; i >= 3; i -= 2 {
		t := fixedMul(&s2, &p)
		p = fixedSub(&fixedInvFact[i], &t)
	}
	for i := 14; i >= 2; i -= 2 {
		t := fixedMul(&s2, &q)
		q = fixedSub(&fixedInvFact[i], &t)
	}
	return p, q
}

// sinTimesSeries returns s - s (s2 p), sin s from sinVersSeries's p.
func sinTimesSeries(s, s2, p fixed192) fixed192 {
	t := fixedMul(&s2, &p)
	t = fixedMul(&s, &t)
	return fixedSub(&s, &t)
}

// rotate is the rotation by an angle A of the table: from sin s and vers
// s = 1 - cos s to sin(A + s) and vers(A + s), with sin A and vers A from
// the table.
//
//	sin(A + s) = sin A - sin A vers s + sin s - vers A sin s
//	vers(A + s) = vers A + vers s - vers A vers s + sin A sin s
//
// Every term is in [0, 1), and the sums are too; fixed192 arithmetic
// wraps, so the order is free.
func rotate(sinA, versA *fixed192, sn, vs *fixed192) {
	sa, va := *sinA, *versA
	m1 := fixedMul(&sa, vs)
	a := fixedSub(&sa, &m1)
	m2 := fixedMul(&va, sn)
	b := fixedSub(sn, &m2)
	s, _ := fixedAdd(&a, &b)
	c, _ := fixedAdd(&va, vs)
	m3 := fixedMul(&va, vs)
	c = fixedSub(&c, &m3)
	m4 := fixedMul(&sa, sn)
	v, _ := fixedAdd(&c, &m4)
	*sn = s
	*vs = v
}

// roundWords returns m / 2^sh × 10^e10 as a result, m three words: sh at
// least 0 is made at least 192 by three words below m. A negative sh
// (from a large tan or cot) leaves m / 2^sh a whole number, with no
// fraction bits to round by: fixedDecimal, which cannot take that shift,
// would decline it, below 10^34 as within any window of 0 and above it as
// more than 34 digits. It is declined here.
func roundWords(m fixed192, sh, e10, window int, neg bool) (result, bool) {
	if sh < 0 {
		return result{}, false
	}
	var top int
	switch {
	case m[2] != 0:
		top = 128 + bits.Len64(m[2])
	case m[1] != 0:
		top = 64 + bits.Len64(m[1])
	default:
		top = bits.Len64(m[0])
	}
	guess := int(math.Floor(float64(top-sh-1) * 0.30102999566398120))
	w := [6]uint64{0, 0, 0, m[0], m[1], m[2]}
	z, aboveHalf, d, ok := fixedDecimal(w[:], sh+192, guess, window)
	if !ok {
		return result{}, false
	}
	return fixedResult(neg, z, aboveHalf, d-33+e10), true
}

// fixedPointTrigPi returns fn of pi g for the g that wideTrigPiResult
// takes: for cos, at least 10^-18.
func fixedPointTrigPi(fn wideTrigPi, neg bool, n u128, k, a int) (result, bool) {
	sci := digitsU(n) - k // g is below 10^sci
	if sci <= -40 {       // the series' second term is below 10^-79 of the first
		if fn != wideSinPi && fn != wideTanPi { // not taken: see the caller
			return result{}, false
		}
		// pi n / 2^a / 100, times 10^(2 - k), below 10^33 for
		// fixedDecimal: sin a little below, tan a little above
		v := wideDivPow10Word(4, wideScale(wideMul(4, wideLoad(4, &widePi, 2), wideOfU(4, n)), -a), 2)
		return trigRoundValue(v, 2-k, 130, neg)
	}
	var o [7]uint64
	sh := wordsDecimal(&o, n, -k) + a // g = o / 2^sh, o at least 2^255
	return trigPiOfWords(fn, neg, o[:], sh, 250)
}

// trigPiOfWords returns fn of pi g, g = o / 2^sh in (0, 1/4], o of len(o)
// words (at most 10) and at least 2^255, its relative error below 2^-rel.
func trigPiOfWords(fn wideTrigPi, neg bool, o []uint64, sh, rel int) (result, bool) {
	// sin pi g = sn / 2^(192 + zs), vers pi g = vs / 2^192
	var sn, vs fixed192
	var zs int
	top := len(o) - 1
	for o[top] == 0 {
		top--
	}
	nbits := 64*top + bits.Len64(o[top]) // g in [2^(nbits - 1 - sh), 2^(nbits - sh))
	zg := sh - nbits                     // g = G 2^-zg, G in [1/2, 1)
	if fn == wideCosPi && zg >= 61 {     // 1 - (pi g)²/2, below a tenth of a unit from 1
		return fixedNudge(neg, u128{Lo: 1}, 0, false), true
	}
	if zg >= 13 { // g below 2^-12: t = pi g = T 2^(2 - zg), T = (pi/4) G in [0.39, 0.79)
		var gw, t2 fixed192
		wordsShr(gw[:], o, nbits-192) // G's 192 bits, low by below 1
		t := fixedMul(&trigPiOver4, &gw)
		tt := fixedSqr(&t) // t² = tt 2^(4 - 2 zg), 2 zg - 4 at least 22
		wordsShr(t2[:], tt[:], 2*zg-4)
		p, q := sinVersSeries(t2)
		sn = sinTimesSeries(t, t2, p)
		vs = fixedMul(&t2, &q)
		zs = zg - 2
	} else {
		// g = j/1024 + h, h below 2^-10, and s = pi h below 2^-8.3
		var f [4]uint64
		wordsShr(f[:], o, sh-256) // g's 256 fraction bits
		j := f[3] >> 54
		h := fixed192{f[1], f[2], f[3] & (1<<54 - 1)}
		h4 := fixedShl2(h)
		s := fixedMul(&trigPiOver4, &h4)
		s2 := fixedSqr(&s)
		p, q := sinVersSeries(s2)
		sn = sinTimesSeries(s, s2, p)
		vs = fixedMul(&s2, &q)
		rotate(&trigSin[j], &trigVers[j], &sn, &vs)
		zs = 0
	}
	// Error. Table: g's 192 bits are low by below 1 last bit (2^-192), so
	// s is by below 1 + pi/4 + 1; the series are low by below 4; the
	// rotation adds 0.5 for each table value and below 1 for each product:
	// sin and vers are within 16 last bits, 2^-188, and sin is at least
	// sin(pi 2^-12), above 2^-10.4: within 2^-177.6 of it. Series: T is
	// within 3 of its last bits and T at least 0.39, so sin is within
	// 2^-188 of it, vers within 2^-190. cos = 1 - vers is at least
	// cos(pi/4), above 2^-0.6: within 2^-187.4 of it. The reciprocals are
	// low by below 4 last bits of 1/2 and the products by 1: tan and cot
	// are within 2^-177.4 of them.
	//
	// Windows: R - 114, R being 177 or 187. An error of g below 2^-rel of
	// it adds below 2^(1 - rel) to each result (sin pi g, cos pi g, tan pi
	// g and cot pi g change by at most 1.6 times as much as g, relatively,
	// for g in (0, 1/4]): the windows are at most rel - 116.
	cp := rel - 116
	if cp < 20 {
		return result{}, false
	}
	// 1 - vers; for a g below about 2^-96 vers is 0 in 192 bits, and 1 -
	// 2^-192 stands for 1
	c := fixed192{^uint64(0), ^uint64(0), ^uint64(0)}
	if vs[0]|vs[1]|vs[2] != 0 {
		var zero fixed192
		c = fixedSub(&zero, &vs)
	}
	switch fn {
	case wideSinPi:
		return roundWords(sn, 192+zs, 0, min(cp, 62), neg)
	case wideCosPi:
		return roundWords(c, 192, 0, min(cp, 72), neg)
	case wideTanPi: // sin / cos = 2 sin (1/(2 cos))
		hr := halfReciprocal(c)
		return roundWords(fixedMul(&sn, &hr), 191+zs, 0, min(cp, 62), neg)
	default: // cos / sin, sin normalized to [1/2, 1) by z
		z := 64 - bits.Len64(sn[2])
		hr := halfReciprocal(fixedShl(sn, z))
		return roundWords(fixedMul(&c, &hr), 191-z-zs, 0, min(cp, 62), neg)
	}
}

// fixedFractionOfTen returns c mod 10^k, and whether c / 10^k, rounded
// down, is odd: k from 1 to 34, c below 10^34.
func fixedFractionOfTen(c u128, k int) (u128, bool) {
	j := min(k, 19)
	t := pow10Word[j]
	_, r := divPow10Word(0, c.Hi, j)
	qlo, r := divPow10Word(r, c.Lo, j)
	if k <= 19 {
		return u128{Lo: r}, qlo&1 != 0
	}
	q2, r2 := divPow10Word(0, qlo, k-19) // the quotient is below 10^15
	hi, lo := bits.Mul64(r2, t)
	var cy uint64
	lo, cy = bits.Add64(lo, r, 0)
	return u128{Hi: hi + cy, Lo: lo}, q2&1 != 0
}

// Ten-word numbers, least significant word first.

// words10Shl1 sets r = a × 2.
func words10Shl1(r, a *[10]uint64) {
	for i := 9; i > 0; i-- {
		r[i] = a[i]<<1 | a[i-1]>>63
	}
	r[0] = a[0] << 1
}

// words10Less reports whether a < b.
func words10Less(a, b *[10]uint64) bool {
	for i := 9; i >= 0; i-- {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// words10Sub sets r = a - b.
func words10Sub(r, a, b *[10]uint64) {
	var borrow uint64
	for i := range 10 {
		r[i], borrow = bits.Sub64(a[i], b[i], borrow)
	}
}

// trigPiOfFraction returns fn of pi g for g = G / (2^(512 + a) 10^k), G
// of ten words, whose error is below 2^(128 + a) of its last places: G
// scaled by 10^-k as wordsDecimal does, its relative error then 2^-250
// more.
func trigPiOfFraction(fn wideTrigPi, neg bool, g *[10]uint64, a, k int) (result, bool) {
	top := 9
	for top >= 0 && g[top] == 0 {
		top--
	}
	if top < 0 {
		return result{}, false
	}
	nbits := 64*top + bits.Len64(g[top])
	if nbits < 256 { // too near a multiple of pi/2 for 192 bits
		return result{}, false
	}
	rel := min(nbits-1-128-a, 250)
	var a4 [4]uint64
	wordsShr(a4[:], g[:], nbits-256) // the top 256 bits, low by below 2^-255 of them
	if k == 0 {
		return trigPiOfWords(fn, neg, a4[:], 768+a-nbits, rel)
	}
	j := (15 + k) >> 4
	m := [1]uint64{pow10Word[16*j-k]}
	var t5 [5]uint64
	var o [9]uint64
	wordsMul(t5[:], a4[:], m[:])
	wordsMul(o[:], t5[:], fixedPow10[j][:])
	return trigPiOfWords(fn, neg, o[:], int(fixedPow10Shift[j])+768+a-nbits, rel)
}

// fixedPointTrig returns sin, cos or tan of x = ±c × 10^q, |x| at least
// 10^-20 and, for q above 0, c × 10^q below 2^128: |x| / pi with 512 bits
// of 1/pi, its integer part split off exactly and its fraction folded as
// trigPi does, then the same kernels. The bits a fraction loses near a
// multiple of pi/2 narrow the rounding window, so that a result it cannot
// decide goes to the wide-precision kernel (wideTrigResult).
func fixedPointTrig(fn wideTrig, xneg bool, c u128, q int) (result, bool) {
	// |x| / pi = c 10^q / pi = y / (2^512 10^k): y low by below X 2^-512
	// of a unit, below 2^128 last places.
	x := c
	for i := q; i > 0; i -= 19 {
		t := pow10Word[min(i, 19)]
		hi, lo := bits.Mul64(x.Lo, t)
		x = u128{Hi: hi + x.Hi*t, Lo: lo}
	}
	k := max(-q, 0)
	var y [10]uint64
	xw := [2]uint64{x.Lo, x.Hi}
	wordsMul(y[:], trigInvPi[:], xw[:])
	if k > 34 { // |x| below 1/10: g = |x| / pi
		kn, neg := wideTanPi, xneg
		switch fn {
		case wideSin:
			kn = wideSinPi
		case wideCos:
			kn, neg = wideCosPi, false
		}
		return trigPiOfFraction(kn, neg, &y, 0, k)
	}
	// |x| / pi = m + N / D, D = 10^k 2^512, m odd or even: the integer
	// part of y, below 2^112, split exactly by 10^k
	var odd bool
	yi, ri := u128{Hi: y[9], Lo: y[8]}, u128{}
	if k == 0 {
		odd = y[8]&1 != 0
	} else {
		ri, odd = fixedFractionOfTen(yi, k)
	}
	ten := pow10U(k)
	n := [10]uint64{y[0], y[1], y[2], y[3], y[4], y[5], y[6], y[7], ri.Lo, ri.Hi}
	d := [10]uint64{8: ten.Lo, 9: ten.Hi}
	var n2, n4, g [10]uint64
	// sin pi (m + f) = (-1)^m sin pi f, cos likewise; tan has the period 1
	neg := xneg
	switch fn {
	case wideSin:
		neg = xneg != odd
	case wideCos:
		neg = odd
	}
	words10Shl1(&n2, &n)
	if words10Less(&d, &n2) { // f above 1/2: sin pi (1 - f) = sin pi f, cos and tan change sign
		words10Sub(&n, &d, &n)
		words10Shl1(&n2, &n)
		if fn != wideSin {
			neg = !neg
		}
	}
	words10Shl1(&n4, &n2)
	near := !words10Less(&d, &n4) // f at most 1/4
	var kn wideTrigPi
	switch fn {
	case wideSin:
		kn = wideCosPi
		if near {
			kn = wideSinPi
		}
	case wideCos:
		kn = wideSinPi
		if near {
			kn = wideCosPi
		}
	default:
		kn = wideCotPi
		if near {
			kn = wideTanPi
		}
	}
	if near {
		return trigPiOfFraction(kn, neg, &n, 0, k)
	}
	words10Sub(&g, &d, &n2) // 1/2 - f, times 2
	return trigPiOfFraction(kn, neg, &g, 1, k)
}

// fixedPointTrigNearZero is fixedPointTrig for |x| from 10^-20 to below
// 10^-3, in a 4-word binary floating point and a window of 130 bits, for
// the short x whose series' first terms are exact in 34 digits and so
// leave the result too near a rounding boundary for fixedPointTrig.
func fixedPointTrigNearZero(fn wideTrig, xneg bool, c u128, q int) (result, bool) {
	// The series in x itself, each 4-word step within 2^-252 of it: R
	// above 244, so the window can be 130, as for the hyperbolic functions
	// near 0. It must be that wide for a short x, whose first terms can be
	// exact in 34 digits: cos 1E-15 = 1 - 5E-31 + 4.2E-62.
	x := widePow10(4, wideOfU(4, c), q)
	x2 := wideSqr(4, x)
	var v wideFloat
	switch fn {
	case wideSin:
		v = wideMul(4, x, sinOverT(x2))
	case wideCos:
		v = cosSeries(x2)
	default:
		v = wideDiv(4, wideMul(4, x, sinOverT(x2)), cosSeries(x2))
	}
	return trigRoundValue(v, 0, 130, fn != wideCos && xneg)
}

// The inverse functions: the angle of a point (x, y), from atan((2j +
// 1)/128) and one division.

// The terms of the arctangent series: for r below 2^-6.9 (the table's
// steps), 14 leave out below r³¹/31 < 2^-216 of r; for t below 2^-11 (the
// small arguments), 9 leave out below t²⁰ < 2^-220.
const (
	atanTableTerms = 14
	atanSmallTerms = 9
)

// atanSeries returns atan r = r - r r² (1/3 - r²/5 + ...), from r and r²,
// low by below 4 last bits.
func atanSeries(r, r2 fixed192, terms int) fixed192 {
	p := trigOddInv[terms]
	for k := terms - 1; k >= 1; k-- {
		t := fixedMul(&r2, &p)
		p = fixedSub(&trigOddInv[k], &t)
	}
	return sinTimesSeries(r, r2, p)
}

// decimalToBinary returns c × 10^q, c not zero and q from -80 to 76, as m
// × 2^(e - 192), m's top bit set: within 2^-189 of it.
func decimalToBinary(c u128, q int) (m fixed192, e int) {
	if q < 0 { // c 10^q = p / 2^sh, p at least 2^255 (c at least 1, 10^q's words normalized)
		var p [7]uint64
		sh, top := wordsDecimal(&p, c, q), 6
		for p[top] == 0 {
			top--
		}
		nbits := 64*top + bits.Len64(p[top])
		wordsShr(m[:], p[:], nbits-192)
		return m, nbits - sh
	}
	if q == 0 && c.Hi == 0 && c.Lo == 1 { // 1, as atan's x
		return fixed192{0, 0, 1 << 63}, 1
	}
	var w [9]uint64 // the value is w / 2^192: three zero words, then c 10^q
	t := pow10U(min(q, 38))
	cw, tw := [2]uint64{c.Lo, c.Hi}, [2]uint64{t.Lo, t.Hi}
	wordsMul(w[3:7], cw[:], tw[:])
	if q > 38 {
		u := [4]uint64{w[3], w[4], w[5], w[6]}
		t = pow10U(q - 38)
		tw = [2]uint64{t.Lo, t.Hi}
		wordsMul(w[3:9], u[:], tw[:])
	}
	top := 8
	for w[top] == 0 {
		top--
	}
	nbits := 64*top + bits.Len64(w[top])
	wordsShr(m[:], w[:], nbits-192)
	return m, nbits - 192
}

// atanOfTable returns atan(y/x) for y/x from 2^-12 to 1 (and a little
// beyond, from a rounded y or x), x in [1/4, 1/2) and y at most x, in 192
// fraction bits: j from the float64s of y/x, c = (2j + 1)/128 and
// atan(y/x) = atan c + atan r, r = (y - c x)/(x + c y), |r| at most 1/128
// and a little.
func atanOfTable(y, x fixed192) fixed192 {
	t := (float64(y[2]) + float64(y[1])*0x1p-64) / (float64(x[2]) + float64(x[1])*0x1p-64)
	j := min(uint(t*64), 63)
	c := fixed192{0, 0, uint64(2*j+1) << 57}
	cx := fixedMul(&c, &x)
	num := fixedSub(&y, &cx)
	below := num[2]>>63 != 0 // y/x below c
	if below {
		var zero fixed192
		num = fixedSub(&zero, &num)
	}
	cy := fixedMul(&c, &y)
	den, _ := fixedAdd(&x, &cy) // in [1/4, 1)
	s := 1
	if den[2]>>63 == 0 {
		den = fixedShl1(den)
		s = 2
	}
	hr := halfReciprocal(den)
	r := fixedShl(fixedMul(&num, &hr), s)
	a := atanSeries(r, fixedSqr(&r), atanTableTerms)
	if below {
		return fixedSub(&trigAtanMid[j], &a)
	}
	sum, _ := fixedAdd(&trigAtanMid[j], &a)
	return sum
}

// angleRound returns the angle of the point (x, y) or, if left, (-x, y),
// x = xm 2^(ex - 192) and y = ym 2^(ey - 192) above 0, xm and ym with
// their top bits set, each within 2^-186 of it; in radians, or divided by
// pi if pi; times 10^e10, with the sign neg.
func angleRound(pi, neg, left bool, ym fixed192, ey int, xm fixed192, ex, e10 int) (result, bool) {
	swap := ey > ex || (ey == ex && (ym[2] > xm[2] || (ym[2] == xm[2] && (ym[1] > xm[1] ||
		(ym[1] == xm[1] && ym[0] > xm[0])))))
	if swap { // the angle is pi/2 less atan(x/y)
		ym, xm = xm, ym
		ey, ex = ex, ey
	}
	d := ey - ex // y/x below 2^(d + 1)
	var zt int
	var phi fixed192 // atan(y/x) = phi 2^-(192 + zt)
	if d <= -12 {    // below 2^-11: the series alone, on y/x normalized
		hr := halfReciprocal(xm)
		t := fixedMul(&ym, &hr) // ym / (2 xm) in (1/4, 1)
		s := 1
		if t[2]>>63 != 0 {
			s = 0
		}
		t = fixedShl(t, s)
		zt = s - d - 1 // y/x = t 2^-zt, zt at least 11
		phi = atanSeries(t, fixedShr(fixedSqr(&t), 2*zt), atanSmallTerms)
	} else {
		phi = atanOfTable(fixedShr(ym, 1-d), fixedShr(xm, 1))
		zt = 0
	}
	var v fixed192
	var sh int
	if !swap && !left {
		v = phi
		sh = 192 + zt
	} else { // 190 fraction bits: trigPiOver4 is pi in them
		pi190, p := trigPiOver4, fixedShr(phi, zt+2)
		v = p
		if swap {
			h := fixedShr(pi190, 1)
			v = fixedSub(&h, &p)
		}
		if left {
			v = fixedSub(&pi190, &v)
		}
		sh = 190
	}
	if pi { // 1/pi in 192 bits, low by below 1
		invPi := fixed192{trigInvPi[5], trigInvPi[6], trigInvPi[7]}
		v = fixedMul(&v, &invPi)
	}
	// Error. y/x is within 2^-185 of it (each part within 2^-186), and
	// atan changes relatively less than its argument; the series and the
	// reductions add below 8 last bits of 2^-192 and of the table value,
	// and phi is at least atan 2^-12 on the table: phi is within 2^-172.9
	// of it. After a subtraction from pi/2 or pi, at least pi/4, below
	// 2^-185; the product by 1/pi adds 2^-189: R is at least 172, and the
	// window, R - 114, 56 leaves a margin.
	return roundWords(v, sh, e10, 56, neg)
}

// fixedPointAngle returns the angle of the point (xc, yc × 10^q) or, if
// left, (-xc, yc × 10^q), yc and xc not zero, in radians or, if pi, in
// half-revolutions, times 10^e10, with the sign neg. q is from -73 to 73.
func fixedPointAngle(pi, neg, left bool, yc, xc u128, q, e10 int) (result, bool) {
	ym, ey := decimalToBinary(yc, q)
	xm, ex := decimalToBinary(xc, 0)
	return angleRound(pi, neg, left, ym, ey, xm, ex, e10)
}

// halfRootReciprocal returns 1/(2 sqrt v) for v in [1/4, 1), in (1/2, 1]:
// two Newton steps from a float64, 53, 106, 212 bits, s += 2 s (1/4 - v
// s²). Within 4 last bits.
func halfRootReciprocal(v fixed192) fixed192 {
	y := 0.5 / math.Sqrt(float64(v[2])*0x1p-64+float64(v[1])*0x1p-128)
	s := fixed192{0, 0, ^uint64(0)}
	if y < 1 {
		s[2] = uint64(y * 0x1p64)
	}
	quarter := fixed192{0, 0, 1 << 62}
	for range 2 {
		ss := fixedSqr(&s)
		vs := fixedMul(&v, &ss)
		e := fixedSub(&vs, &quarter) // v s² - 1/4, small
		if e[2]>>63 != 0 {
			var zero fixed192
			ne := fixedSub(&zero, &e)
			t := fixedShl1(fixedMul(&s, &ne))
			s, _ = fixedAdd(&s, &t)
		} else {
			t := fixedShl1(fixedMul(&s, &e))
			s = fixedSub(&s, &t)
		}
	}
	return s
}

// fixedPointArcSinCos returns asin (or acos, if acos) of a = ±c × 10^q,
// |a| from 10^-74 to below 1, in radians or, if pi, in half-revolutions.
func fixedPointArcSinCos(acos, pi, neg bool, c u128, q int) (result, bool) {
	am, ea := decimalToBinary(c, q)
	// 1 - a² = vm 2^(ev - 192)
	var vm fixed192
	var ev int
	if q+digitsU(c) == 0 { // a from 1/10 to 1: (1 - a)(1 + a), 1 - a exact
		one := pow10U(-q)
		um, eu := decimalToBinary(subU(one, c), q)
		wm, ew := decimalToBinary(addU(one, c), q)
		vm = fixedMul(&um, &wm)
		ev = eu + ew
		if vm[2]>>63 == 0 {
			vm = fixedShl1(vm)
			ev--
		}
	} else { // a below 1/10, a² below 1/100; for an a below about 2^-96,
		// a² is 0 in 192 bits, and 1 - 2^-192 stands for 1
		a2 := fixedShr(fixedSqr(&am), -2*ea)
		vm = fixed192{^uint64(0), ^uint64(0), ^uint64(0)}
		if a2[0]|a2[1]|a2[2] != 0 {
			var zero fixed192
			vm = fixedSub(&zero, &a2)
		}
		ev = 0
	}
	// its root, rm 2^(er - 192): v in [1/4, 1) times 2^(an even power)
	if ev&1 != 0 {
		vm = fixedShr(vm, 1)
		ev++
	}
	hr := halfRootReciprocal(vm)
	rm := fixedShl1(fixedMul(&vm, &hr)) // 2 v / (2 sqrt v), in [1/2, 1)
	er := ev / 2
	if rm[2]>>63 == 0 { // only for a v of 1/4 less its last bits
		rm = fixedShl1(rm)
		er--
	}
	// asin a = atan2(a, root), acos a = atan2(root, a)
	if acos {
		return angleRound(pi, false, neg, rm, er, am, ea, 0)
	}
	return angleRound(pi, neg, false, am, ea, rm, er, 0)
}

// fixedPointArcNearZero returns asin (if asin) or atan of t = (yc / xc) ×
// 10^q, |t| from 10^-41 to below 10^-3, with the sign neg, in a 4-word
// binary floating point and a window of 130 bits, for the short t that
// leave the result too near a rounding boundary for fixedPointAngle and
// fixedPointArcSinCos.
func fixedPointArcNearZero(asin, neg bool, yc, xc u128, q int) (result, bool) {
	// As fixedPointTrigNearZero: the series in t = y/x itself, for a short
	// t whose first terms can be exact in 34 digits (asin 6E-16 = 6E-16 +
	// 3.6E-47 + ...). t below 10^-3: 13 terms leave out below t²⁸ <
	// 2^-279 of it; each 4-word step is within 2^-252, so R is above 244
	// and the window 130.
	t := wideDiv(4, widePow10(4, wideOfU(4, yc), q), wideOfU(4, xc))
	t2, one := wideSqr(4, t), wideOf(4, 1)
	var s wideFloat
	if asin { // asin t = t (1 + t²/6 (1 + 9 t²/20 (1 + ...))), the ratios (2k - 1)² / (2k (2k + 1))
		s = one
		for k := uint64(13); k >= 1; k-- {
			s = wideAdd(4, one, wideDivWord(4, wideMulWord(4, wideMul(4, t2, s), (2*k-1)*(2*k-1)), (2*k)*(2*k+1)))
		}
	} else { // atan t = t (1 - t²/3 + t⁴/5 - ...)
		s = wideDivWord(4, one, 27)
		for k := uint64(12); ; k-- {
			s = wideSub(4, wideDivWord(4, one, 2*k+1), wideMul(4, t2, s))
			if k == 0 {
				break
			}
		}
	}
	return trigRoundValue(wideMul(4, t, s), 0, 130, neg)
}
