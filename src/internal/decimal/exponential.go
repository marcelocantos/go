// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal

import (
	"internal/bid"
	"math/bits"
)

// This file holds the exponential, logarithm and power operations of
// IEEE 754-2019 clause 9.2 beyond those of elementary.go: expm1, exp2,
// exp2m1, exp10, exp10m1, log2, logp1, log2p1, log10p1, hypot, rSqrt and
// powr. They are built as elementary.go's are: the special cases and the
// exact results from the operands, and the rest through ziv.

// mpLnBase returns ln 2 or ln 10 to n words, for a base of 2 or 10.
func mpLnBase(a *arena, n, base int) mpf {
	if base == 2 {
		return mpLn2(a, n)
	}
	return mpLn10(a, n)
}

// mpExpm1 returns |e^t - 1| with a relative error below 2^-(64n-30),
// provided t is within 2^-(64n-14) of the exact argument, in relative
// terms. t must not be zero. For a t so far below zero that e^t is less
// than the working precision can show, the value is 1 less a bit:
// evBelow.
func mpExpm1(a *arena, n int, t mpf) (mpf, int) {
	switch {
	case t.top() > 15:
		// |t| is 2^15 or more: e^t is beyond decimal128, or e^t - 1 is
		// -1 to far more digits than any format has.
		if t.neg {
			return mpf{}, evBelow
		}
		return mpf{}, evOverflow
	case t.top() < -1:
		return mpExpm1Small(a, n, t), evValue // |t| < 1/4
	}
	// |t| is at least 1/4, where e^t - 1 loses at most three bits to the
	// cancellation, |e^t / (e^t - 1)| being 4.6 at most: e^t at a word
	// more than asked for covers that.
	m := a.mark()
	x, ev := mpExp(a, n+1, t)
	switch {
	case ev == evUnderflow, ev == evValue && t.neg && x.top() < -(64*n-50):
		// e^t is below what n words can separate from 1, and below
		// one unit of any decimal precision this is used for.
		a.release(m)
		return mpf{}, evBelow
	case ev != evValue:
		a.release(m)
		return mpf{}, ev
	}
	r := mpSub(a, n, x, mpWord(a, n+1, 1))
	r.neg = false
	return a.ret(m, r), evValue
}

// mpExpm1Small returns |e^t - 1| for |t| below 1/4.
func mpExpm1Small(a *arena, n int, t mpf) mpf {
	// e^r - 1 for r = t/2^j below 2^-8 by its series, which gains a byte
	// a term, and then e^(2r) - 1 = u(u+2) for u = e^r - 1, j times. No
	// step cancels: u+2 is above 1. A step makes the relative error of u
	// at most 1.13 times what it was and a unit or two more, so the at
	// most 6 steps leave it within a few units of the series' own.
	j := max(0, t.top()+8)
	m0 := a.mark()
	sumSlot, termSlot := a.words(n), a.words(n)
	r := mpShift(t, -j)
	sum := mpNormTo(sumSlot, r.m, r.exp, r.neg)
	term := r
	for i := uint64(2); ; i++ {
		m := a.mark()
		// The terms are relative to the sum, which is about r.
		ni := termWords(n, term.top()+r.top()-sum.top())
		term = mpKeep(termSlot, mpDivWord(a, ni, mpMul(a, ni, mpTop(term, ni), mpTop(r, ni)), i))
		if term.m == nil || term.top() < sum.top()-(64*n+2) {
			break
		}
		sum = mpKeep(sumSlot, mpAdd(a, n, sum, term))
		a.release(m)
	}
	for i := 0; i < j; i++ {
		m := a.mark()
		u := mpAdd(a, n, sum, mpWord(a, 1, 2))
		sum = mpKeep(sumSlot, mpMul(a, n, sum, u))
		a.release(m)
	}
	sum.neg = false
	return a.ret(m0, sum)
}

// runExpm1 is eval.run for evalExpm1.
func (v *eval) runExpm1(a *arena, n int) (mpf, int) {
	t := mpDec(a, n, v.neg, v.c, v.e)
	if v.base == 0 && t.top() < -(64*n-50) {
		// e^x - 1 = x + x²/2 + ..., which differs from x by less than
		// n words can show, and less than a unit of any decimal
		// precision this is used for: x itself, near, and a bit more
		// in magnitude for a positive x, less for a negative one.
		if v.neg {
			return mpf{}, evBelow
		}
		return mpf{}, evAbove
	}
	if v.base != 0 {
		t = mpMul(a, n, t, mpLnBase(a, n, v.base))
	}
	return mpExpm1(a, n, t)
}

// runLog1p is eval.run for evalLog1p.
func (v *eval) runLog1p(a *arena, n int) (mpf, int) {
	if v.base == 0 {
		if t := mpDec(a, n, v.neg, v.c, v.e); t.top() < -(64*n - 50) {
			// ln(1+x) = x - x²/2 + ...: x, near, less a bit in
			// magnitude for a positive x and more for a negative one;
			// see runExpm1.
			if v.neg {
				return mpf{}, evAbove
			}
			return mpf{}, evBelow
		}
	}
	r := mpLn1p(a, n, v.x)
	if v.base != 0 {
		r = mpDiv(a, n, r, mpLnBase(a, n, v.base))
	}
	r.neg = false
	return r, evValue
}

// runHypot is eval.run for evalHypot: √(c² + (c2 × 10^e2)²), with c the
// coefficient of the larger operand and e2 at most 76 in magnitude.
func (v *eval) runHypot(a *arena, n int) mpf {
	m := a.mark()
	x := mpInt(a, n, v.c.Hi, v.c.Lo)
	y := mpDec(a, n, false, v.c2, v.e2)
	s := mpAdd(a, n, mpMul(a, n, x, x), mpMul(a, n, y, y))
	return a.ret(m, mpSqrt(a, n, s))
}

// The functions. As in elementary.go, each takes operands that are not
// NaNs, except where it says so.

// expBaseDec returns base^x, for a base of 2 or 10.
func (f *format) expBaseDec(x dec, base int) result {
	switch {
	case x.kind == bid.KindInf:
		if x.neg {
			return resZero(false, 0)
		}
		return resInf(false)
	case x.isZero():
		return resOne()
	}
	// base^x is rational only for an integer x: 2^(p/q) and 10^(p/q) are
	// not for q > 1.
	if isInt, _, n, fits := x.integer(); isInt && fits {
		if base == 2 {
			return f.pownDec(dec{c: u128{Lo: 2}}, n)
		}
		return f.exact(false, u128{Lo: 1}, n, 0)
	}
	c, e := strip(x)
	if r, ok := fixedExp(x.neg, c, e, base); ok {
		return r
	}
	return f.ziv(false, 0, dec{}, &eval{op: evalExp, c: c, e: e, neg: x.neg, base: base})
}

// expm1Dec returns base^x - 1, for a base of 2 or 10, or of e for base 0.
func (f *format) expm1Dec(x dec, base int) result {
	switch {
	case x.kind == bid.KindInf:
		if x.neg {
			return f.exact(true, u128{Lo: 1}, 0, 0)
		}
		return resInf(false)
	case x.isZero():
		return resZero(x.neg, 0)
	}
	// e^x - 1 is irrational for x not zero, and 2^x - 1 and 10^x - 1 are
	// rational only for an integer x. Those are exact if they are short
	// enough; if not, they have more digits than ziv takes, with no
	// trailing zeros: 2^n - 1 is odd and 10^-n - 2^-n ends in a 5.
	if isInt, _, n, fits := x.integer(); base != 0 && isInt && fits {
		switch {
		case base == 10 && n > 0 && n <= 38:
			return f.exact(false, subU(pow10U(int(n)), u128{Lo: 1}), 0, 0)
		case base == 10 && n < 0 && n >= -38:
			return f.exact(true, subU(pow10U(int(-n)), u128{Lo: 1}), n, 0)
		case base == 10 && n > 38:
			// 10^n - 1 is n nines: 37 of them and a fraction 1 - 10^(37-n)
			// after them, which ziv could not tell from 10^n without
			// about n digits.
			nines := subU(pow10U(37), u128{Lo: 1})
			return result{dec: dec{c: nines, e: clampExp(n - 37)}, sticky: true}
		case base == 2:
			// 2^n is N × 10^exp, with exp = n for n < 0: N = 5^-n.
			N, exp, ok := powExact(u128{Lo: 2}, 0, n)
			switch {
			case ok && n > 0:
				return f.exact(false, subU(N, u128{Lo: 1}), 0, 0)
			case ok && exp >= -38:
				return f.exact(true, subU(pow10U(int(-exp)), N), exp, 0)
			}
		}
	}
	c, e := strip(x)
	if r, ok := fixedExpm1(x.neg, c, e, base); ok {
		return r
	}
	// The value is known to be near x for a tiny x of base e, and near
	// -1 for an x far below zero (runExpm1, mpExpm1). The first needs
	// |x| below 2^-142, the second e^x below that, so that an x below
	// 0.1 is never the second.
	var near dec
	if digitsU(c)+e <= -1 {
		near = dec{c: c, e: e}
	}
	return f.ziv(x.neg, 0, near, &eval{op: evalExpm1, c: c, e: e, neg: x.neg, base: base})
}

// powerOfTwo returns k if c × 10^e, with c stripped, is 2^k.
func powerOfTwo(c u128, e int) (k int, ok bool) {
	switch {
	case e == 0 && (c.Hi == 0 && c.Lo&(c.Lo-1) == 0 || c.Lo == 0 && c.Hi&(c.Hi-1) == 0):
		return lenU(c) - 1, true
	case e < 0 && e >= -55:
		// 2^e = 5^-e × 10^e
		if p, ok := powU(u128{Lo: 5}, uint(-e)); ok && p == c {
			return e, true
		}
	}
	return 0, false
}

// intResult returns the exact result for the integer k.
func (f *format) intResult(k int) result {
	a := int64(k)
	if a < 0 {
		a = -a
	}
	return f.exact(k < 0, u128{Lo: uint64(a)}, 0, 0)
}

// log2Dec returns the base-2 logarithm of x.
func (f *format) log2Dec(x dec) result {
	switch {
	case x.isZero():
		return resInf(true)
	case x.neg:
		return resNaN()
	case x.kind == bid.KindInf:
		return resInf(false)
	}
	c, e := strip(x)
	// log2 x is rational only for x a power of two: 2^(p/q) is
	// irrational for q > 1.
	if k, ok := powerOfTwo(c, e); ok {
		return f.intResult(k)
	}
	if r, ok := fixedLog(c, e, base2); ok {
		return r
	}
	return f.ziv(belowOne(c, e), 0, dec{}, &eval{op: evalLog2, c: c, e: e})
}

// logp1Far is the least exponent of a power of ten x for which
// log10(1+x) is just above the exponent: the fraction, below 10^-40, is
// lost below the 37 digits ziv takes of an exponent of 40 or more.
const logp1Far = 40

// logp1Dec returns the logarithm of 1+x, to a base of 2 or 10, or of e
// for base 0.
func (f *format) logp1Dec(x dec, base int) result {
	switch {
	case x.kind == bid.KindInf:
		if x.neg {
			return resNaN()
		}
		return resInf(false)
	case x.isZero():
		return resZero(x.neg, 0)
	}
	c, e := strip(x)
	if x.neg && !belowOne(c, e) {
		if isOne(c, e) {
			return resInf(true) // the logarithm of 0
		}
		return resNaN() // x < -1
	}
	// ln(1+x) is irrational, and log2(1+x) and log10(1+x) are rational
	// only for 1+x a power of the base. 1+x is then short: x has at most
	// 34 digits, and 2^k - 1 is odd and 1 - 2^-k ends in a 5.
	if b, eb, ok := onePlus(x); ok && base != 0 {
		if base == 10 && isOneU(b) {
			return f.intResult(eb)
		}
		if k, ok := powerOfTwo(b, eb); ok && base == 2 {
			return f.intResult(k)
		}
	}
	if base == 10 && isOneU(c) && e >= logp1Far {
		// x is 10^e, and log10(1+x) is e and less than 10^-e more, as
		// ln(1 + 1/x) < 1/x: far below a unit of the digits ziv takes of
		// e, which it could not tell from e without about e digits.
		return f.ziv(false, 0, dec{c: u128{Lo: uint64(e)}}, &eval{op: evalJustAbove})
	}
	if r, ok := fixedLog1p(x.neg, c, e, base); ok {
		return r
	}
	return f.ziv(x.neg, 0, dec{c: c, e: e}, &eval{op: evalLog1p, c: c, e: e, neg: x.neg, x: x, base: base})
}

// rSqrtDec returns 1/√x.
func (f *format) rSqrtDec(x dec) result {
	switch {
	case x.isZero():
		return resInf(x.neg) // a pole: the sign of the zero
	case x.neg:
		return resNaN()
	case x.kind == bid.KindInf:
		return resZero(false, 0)
	}
	c, e := strip(x)
	if e&1 != 0 {
		c, _ = mulU(c, u128{Lo: 10})
		e--
	}
	// 1/√x is rational only if √x is, and then it is exact if its
	// reciprocal is a short decimal; if not, that reciprocal does not
	// terminate or has more digits than ziv takes (powExact).
	if r, ok := rootU(c, 2); ok {
		if N, exp, ok := powExact(r, e/2, -1); ok {
			return f.exact(false, N, exp, -floorDiv(int64(x.e), 2))
		}
	}
	return f.ziv(false, int64(-e/2), dec{}, &eval{op: evalRSqrt, c: c})
}

// hypotFar is how many orders of magnitude apart two operands of hypot
// are, at least, when the smaller is lost below the digits ziv takes of
// the result. The result is then the larger operand and a relative
// 10^-80 at most. Nor is it exact: x² + y² = r² needs y² >= 2x+1, in
// units of the lesser of their exponents, which a y below 10^34 units
// cannot meet when x is 10^40 times y.
const hypotFar = 40

// hypotDec returns √(x² + y²).
func (f *format) hypotDec(x, y dec) result {
	pref := int64(min(x.e, y.e))
	switch {
	case x.kind == bid.KindInf || y.kind == bid.KindInf:
		return resInf(false)
	case x.isZero() && y.isZero():
		return resZero(false, pref)
	case x.isZero():
		return f.exact(false, y.c, int64(y.e), pref)
	case y.isZero():
		return f.exact(false, x.c, int64(x.e), pref)
	}
	ca, ea := strip(x)
	cb, eb := strip(y)
	if digitsU(ca)+ea < digitsU(cb)+eb {
		ca, ea, cb, eb = cb, eb, ca, ea
	}
	if digitsU(ca)+ea-(digitsU(cb)+eb) >= hypotFar {
		return f.ziv(false, 0, dec{c: ca, e: ea}, &eval{op: evalJustAbove})
	}
	// The operands as integers in units of 10^e: below 10^108, as the
	// larger has at most 34 digits and the other is within hypotFar
	// orders of it.
	e := min(ea, eb)
	if r, ok := hypotExact(ca, ea-e, cb, eb-e); ok {
		return f.wideResult(r, e, pref)
	}
	return f.ziv(false, int64(ea), dec{}, &eval{op: evalHypot, c: ca, c2: cb, e2: eb - ea})
}

// wideResult returns the result for the exact value r × 10^e, with the
// preferred exponent pref.
func (f *format) wideResult(r [hypotWords]uint64, e int, pref int64) result {
	sticky := false
	exp := int64(e)
	for r[2]|r[3]|r[4]|r[5] != 0 || cmpU(u128{Hi: r[1], Lo: r[0]}, pow10U(38)) >= 0 {
		// Too long for a result: drop a digit, which is not the last
		// that ziv would take.
		var rem uint64
		for i := hypotWords - 1; i >= 0; i-- {
			r[i], rem = bits.Div64(rem, r[i], 10)
		}
		sticky = sticky || rem != 0
		exp++
	}
	c := u128{Hi: r[1], Lo: r[0]}
	if sticky {
		return result{dec: dec{c: c, e: clampExp(exp)}, sticky: true}
	}
	return f.exact(false, c, exp, pref)
}

// hypotWords is the number of words of an operand of hypotExact, below
// 10^108, and of its result.
const hypotWords = 6

// hypotExact returns √(X² + Y²) for X = ca × 10^ka and Y = cb × 10^kb,
// with each below 10^108, if it is an integer.
func hypotExact(ca u128, ka int, cb u128, kb int) (r [hypotWords]uint64, ok bool) {
	X, Y := scaledWords(ca, ka), scaledWords(cb, kb)
	var s [2*hypotWords + 1]uint64
	mulAddWords(s[:], X[:], X[:])
	mulAddWords(s[:], Y[:], Y[:])
	if sqMod64>>(s[0]&63)&1 == 0 {
		return r, false // not a square modulo 64, the usual case
	}
	// The root to 8 words, which is within a few units of their last
	// place and so well within a half of the integer nearest it, at most
	// six words long; that integer is the root if its square is s.
	var store [192]uint64
	a := arena{buf: store[:0]}
	root := mpSqrt(&a, 8, mpNorm(&a, len(s), s[:], 0, false))
	half := mpf{m: []uint64{1 << 63}, exp: -64}
	root = mpAdd(&a, 8, root, half)
	sh := uint(-root.exp)
	for i := range r {
		p := sh + 64*uint(i) // the bit of root.m that is bit 64i of r
		j, b := int(p/64), p%64
		if j < len(root.m) {
			r[i] = root.m[j] >> b
		}
		if b != 0 && j+1 < len(root.m) {
			r[i] |= root.m[j+1] << (64 - b)
		}
	}
	var t [2*hypotWords + 1]uint64
	mulAddWords(t[:], r[:], r[:])
	return r, t == s
}

// sqMod64 has bit k set for each square k modulo 64.
const sqMod64 uint64 = 1<<0 | 1<<1 | 1<<4 | 1<<9 | 1<<16 | 1<<17 | 1<<25 | 1<<33 |
	1<<36 | 1<<41 | 1<<49 | 1<<57

// scaledWords returns c × 10^k, which must be below 2^(64×hypotWords).
func scaledWords(c u128, k int) (w [hypotWords]uint64) {
	w[0], w[1] = c.Lo, c.Hi
	for k > 0 {
		j := min(k, 19)
		var carry uint64
		for i := range w {
			hi, lo := bits.Mul64(w[i], pow10Word[j])
			var cy uint64
			w[i], cy = bits.Add64(lo, carry, 0)
			carry = hi + cy
		}
		k -= j
	}
	return w
}

// mulAddWords adds x × y to z, which must be long enough to hold the sum.
func mulAddWords(z, x, y []uint64) {
	for i, xi := range x {
		if xi == 0 {
			continue
		}
		var carry uint64
		for j, yj := range y {
			hi, lo := bits.Mul64(xi, yj)
			var c1, c2 uint64
			lo, c1 = bits.Add64(lo, z[i+j], 0)
			lo, c2 = bits.Add64(lo, carry, 0)
			z[i+j] = lo
			carry = hi + c1 + c2
		}
		for k := i + len(y); carry != 0; k++ {
			z[k], carry = bits.Add64(z[k], carry, 0)
		}
	}
}

// powrDec returns x^y as e^(y ln x), whose domain has no negative x.
// Either operand may be a NaN.
func (f *format) powrDec(x, y dec) result {
	if x.kind == bid.KindNaN || y.kind == bid.KindNaN {
		return resNaN()
	}
	xOne := false
	if x.kind == bid.KindFinite && !x.isZero() {
		xOne = isOne(strip(x))
	}
	switch {
	case x.neg && !x.isZero():
		return resNaN() // x < 0, -Inf included
	case y.isZero():
		if x.isZero() || x.kind == bid.KindInf {
			return resNaN() // 0^0 and Inf^0
		}
		return resOne()
	case x.isZero():
		switch {
		case y.neg:
			return resInf(false) // a pole for a finite y
		case y.kind == bid.KindInf:
			return resZero(false, 0)
		}
		return resZero(false, prefPow(y, x.e))
	case y.kind == bid.KindInf:
		switch {
		case xOne:
			return resNaN() // 1^Inf
		case (x.kind == bid.KindFinite && belowOne(strip(x))) == y.neg:
			return resInf(false)
		}
		return resZero(false, 0)
	}
	// x is positive, and y finite and not zero: powr is pow.
	return f.powDec(x, y)
}
