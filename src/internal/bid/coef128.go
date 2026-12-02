// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid

import "math/bits"

// The coefficient vocabulary (see "Width-specific code" in the package
// documentation, rule 2) at 128 bits, with the signatures of coef64.go.
// The UBD kernel (ubd_*.go) writes decimal64's algorithms at 128 bits in
// these functions, and the layout-free helpers it shares with nothing else
// (strip128, remScaled128, addDigits128, fmaDigits128) are here too. These
// functions may call any of the unexported Uint128 and Uint256 arithmetic
// freely; unlike their decimal64 counterparts they are not required to
// inline.
//
// Preconditions are as in coef64.go: stated, and a cheap one is checked by
// a panic rather than answered wrongly.

type coef128 = Uint128
type wide128 = Uint256

// cIsZero128 reports whether c is zero.
func cIsZero128(c coef128) bool {
	return c == coef128{}
}

// cCmp128 returns -1, 0 or +1 as a is less than, equal to or greater than b.
func cCmp128(a, b coef128) int {
	return u128Cmp(a, b)
}

// cCmpFinite128 is cCmpFinite64 for decimal128: the comparison of two
// finite values with coefficients of two words, at most MaxCoeff128.
//
// The coefficient with the larger exponent is scaled by the difference of
// the exponents, which aligns the two at the smaller exponent, and the
// aligned coefficients compare. The scaled coefficient is a product of
// four words, of which the upper two are only tested for zero: if they are
// not, it exceeds every coefficient. A difference beyond the table of
// powers is taken as its last power, 10^38, which already puts any
// non-zero coefficient above every other. A zero coefficient needs no
// case: its product is zero. One multiplication and one comparison decide
// every pair, with no digit count, however far apart the exponents are.
//
// Nothing here is a call, and one thing is a branch: whether the power is
// a word, which it is for exponents within 19 of each other. Then the
// product is two word products where the general one is four, and how far
// apart the exponents of a program's values lie goes with the kind of its
// data, which a predictor learns, and not with their digits (a comparison
// of two 34-digit values four places apart, through the operator on an
// Apple M4 Max: 138 instructions and 16.8 cycles to 127 and 14.6;
// 2026-11-12). Which operand has the
// larger exponent, whether the scaled one then exceeds the other, and the
// signs are in the operands' values: comparing values with no pattern, a
// branch on any of them is a coin toss ("Operands without a pattern" in
// the package documentation). The operands are swapped by a mask, the
// comparison is borrows, and the signs are arithmetic.
//
// The compiler calls this function directly for two finite operands it has
// decoded, with the exponents as stored (only their difference counts), so
// its parameters and result are a contract with it: see the end of "Inline
// fast paths" in the package documentation.
func cCmpFinite128(xneg bool, xc coef128, xe int, yneg bool, yc coef128, ye int) int {
	// The sign that counts: a zero is not negative.
	xs := int(b2u(xneg) &^ b2u(xc == coef128{}))
	ys := int(b2u(yneg) &^ b2u(yc == coef128{}))
	gap := xe - ye
	m := gap >> intSign // all ones if x has the smaller exponent, and y is scaled
	dLo, dHi := (xc.Lo^yc.Lo)&uint64(m), (xc.Hi^yc.Hi)&uint64(m)
	aLo, aHi := xc.Lo^dLo, xc.Hi^dHi
	bLo, bHi := yc.Lo^dLo, yc.Hi^dHi
	g := uint((gap ^ m) - m) // unsigned: no bounds checks below, and no frame
	var l00, w1, over uint64
	if g < uint(len(pow10tab64)) {
		// The power is a word, as it is for values of one kind, whose
		// exponents are near: half the products, and how far apart the
		// exponents are goes with the data's kind, not its digits.
		pw := pow10tab64[g]
		var h00, h10, l10, c1 uint64
		h00, l00 = bits.Mul64(aLo, pw)
		h10, l10 = bits.Mul64(aHi, pw)
		w1, c1 = bits.Add64(h00, l10, 0)
		over = h10 | c1
	} else {
		p := &pow10tab128[min(g, uint(len(pow10tab128)-1))]
		var h00, h01, l01, h10, l10, h11, l11, c1, c2 uint64
		h00, l00 = bits.Mul64(aLo, p.Lo)
		h01, l01 = bits.Mul64(aLo, p.Hi)
		h10, l10 = bits.Mul64(aHi, p.Lo)
		h11, l11 = bits.Mul64(aHi, p.Hi)
		w1, c1 = bits.Add64(h00, l01, 0)
		w1, c2 = bits.Add64(w1, l10, 0)
		// The upper two words are a sum of these terms, zero only if all
		// are.
		over = h01 | h10 | l11 | h11 | c1 | c2
	}
	_, lt := bits.Sub64(l00, bLo, 0)
	_, lt = bits.Sub64(w1, bHi, lt)
	_, gt := bits.Sub64(bLo, l00, 0)
	_, gt = bits.Sub64(bHi, w1, gt)
	h := (over | -over) >> 63
	c := int(gt|h) - int(lt&^h)
	c = (c ^ m) - m    // reversed if the operands were swapped
	c = (c ^ -xs) + xs // reversed for a negative x
	if d := ys - xs; d != 0 {
		c = d // signs differ: the negative one is the lesser
	}
	return c
}

// cSel128 is cSel64 for a 128-bit coefficient.
func cSel128(m uint64, a, b coef128) coef128 {
	return coef128{Hi: a.Hi ^ (a.Hi^b.Hi)&m, Lo: a.Lo ^ (a.Lo^b.Lo)&m}
}

// cLt128 reports whether a < b, without a branch (u128Lt).
func cLt128(a, b coef128) bool {
	return u128Lt(a, b)
}

// cEq128 reports whether a == b.
func cEq128(a, b coef128) bool {
	return a == b
}

// cClass128 is cClass64 for a 128-bit fraction.
func cClass128(r, rest coef128) digitClass {
	return class128(r, rest)
}

// cAdd128 returns a + b modulo 2^128 and whether the sum carried out of the
// type, in which case the true sum is 2^128 + sum.
func cAdd128(a, b coef128) (sum coef128, carry bool) {
	sum, c := u128Add(a, b)
	return sum, c != 0
}

// cSub128 returns a - b modulo 2^128 and whether b exceeded a, in which
// case the true difference is diff - 2^128.
func cSub128(a, b coef128) (diff coef128, borrow bool) {
	diff, b2 := u128Sub(a, b)
	return diff, b2 != 0
}

// cOdd128 reports whether c is odd.
func cOdd128(c coef128) bool {
	return c.Lo&1 != 0
}

// cZeroOrFive128 is cZeroOrFive64 for coef128. As 2^64 leaves 1 modulo 5,
// c is a multiple of 5 exactly when the sum of its words' residues is.
func cZeroOrFive128(c coef128) bool {
	return (c.Hi%5+c.Lo%5)%5 == 0
}

// cDigits128 returns the number of decimal digits of c: 0 for zero. See
// cDigits64 for the method; here the table has 39 entries, 10^0 to 10^38,
// the powers of ten below 2^128.
func cDigits128(c coef128) int {
	// The estimate is one short unless c is below 10^t, and that is the
	// borrow of c - 10^t: no branch, which for coefficients of one length
	// would be taken about half the time. The branch in u128Len, on the
	// magnitude, stays: operands of one kind take it one way.
	// t is at most 128 × 1233 >> 12 = 38; as an unsigned index bounded by
	// min it needs no bounds check, whose panic gave the function a frame.
	t := uint(u128Len(c)) * 1233 >> 12
	p := &pow10tab128[min(t, uint(len(pow10tab128)-1))]
	_, b := bits.Sub64(c.Lo, p.Lo, 0)
	_, b = bits.Sub64(c.Hi, p.Hi, b)
	return int(t) + 1 - int(b)
}

// cMulPow10128 returns c × 10^k. Precondition: 0 <= k <= 38 and the product
// fits 128 bits; a product that does not panics rather than wrap.
//
// It is u128MulFits written out so that it inlines (a call cost addition
// and rounding a call each): a product that fits 128 bits has a factor
// below 2^64, which is taken as a, and the product is a.Lo times both
// words of b.
func cMulPow10128(c coef128, k int) coef128 {
	a, b := c, pow10tab128[k]
	if a.Hi != 0 {
		a, b = b, a
	}
	h0, lo := bits.Mul64(a.Lo, b.Lo)
	h1, l1 := bits.Mul64(a.Lo, b.Hi)
	hi, carry := bits.Add64(h0, l1, 0)
	if a.Hi|h1|carry != 0 {
		panic("internal/bid: coefficient overflow")
	}
	return coef128{Hi: hi, Lo: lo}
}

// cDivPow10128 returns the quotient and remainder of c / 10^k, so that
// c = q × 10^k + r with 0 <= r < 10^k. Precondition: 0 <= k <= 38.
func cDivPow10128(c coef128, k int) (q, r coef128) {
	return divPow10Recip128(c, k)
}

// cGtMax128 reports whether c exceeds the largest decimal128 coefficient.
func cGtMax128(c coef128) bool {
	return u128GtMaxCoeff(c)
}

// cPow10128 returns 10^k. Precondition: 0 <= k <= 38.
func cPow10128(k int) coef128 {
	return pow10tab128[k]
}

// cMulFull128 returns the exact product a × b.
func cMulFull128(a, b coef128) wide128 {
	return u128Mul(a, b)
}

// cReduce128 returns ⌊p / 10^k⌋ and whether the division left a remainder
// (the sticky bit of the discarded digits). Precondition: k >= 0 and the
// quotient fits 128 bits; a quotient that does not panics rather than
// truncate. Both hold for the product of two decimal128 coefficients
// reduced to Precision128+1 digits.
func cReduce128(p wide128, k int) (q coef128, sticky bool) {
	q, class := cReduceClass128(p, k)
	return q, class != classZero
}

// cLenFull128 returns the number of decimal digits of p: 0 for zero. The
// method is that of cDigits64, with a table of the 78 powers of ten below
// 2^256, except that the comparison with the table is the borrow of
// p - 10^t, which needs no branch: the comparison is data-dependent, and
// as a branch it mispredicted often enough to cost about as much again.
func cLenFull128(p wide128) int {
	t := u256Len(p) * 1233 >> 12
	_, borrow := u256Sub(p, pow10tab256[t])
	return t + 1 - int(borrow)
}

// cAddFull128 returns a + b modulo 2^256 and whether the sum carried out of
// the type, in which case the true sum is 2^256 + sum.
func cAddFull128(a, b wide128) (sum wide128, carry bool) {
	sum, c := u256Add(a, b)
	return sum, c != 0
}

// cSubFull128 returns a - b modulo 2^256 and whether b exceeded a, in which
// case the true difference is diff - 2^256.
func cSubFull128(a, b wide128) (diff wide128, borrow bool) {
	diff, b2 := u256Sub(a, b)
	return diff, b2 != 0
}

// cIncFull128 returns p + 1. Precondition: p is below the largest value of the
// type, which holds for a value of at most 77 digits.
func cIncFull128(p wide128) wide128 {
	s, _ := u256Add(p, wide128{Lo: Uint128{Lo: 1}})
	return s
}

// cShift128 returns ⌊c / 10^k⌋ and the class of the discarded part. Any
// k >= 0 is allowed; see "Decimal-digit primitives" in digits.go for what
// the caller may assume.
func cShift128(c coef128, k int) (q coef128, class digitClass) {
	if c.Hi == 0 {
		// The word-sized primitive accepts every uint64, including the
		// 20-digit values that do not fit a decimal64 coefficient.
		lo, class := cShift64(c.Lo, k)
		return coef128{Lo: lo}, class
	}
	if k >= len(pow10tab128) {
		if c == (coef128{}) {
			return coef128{}, classZero
		}
		return coef128{}, classBelowHalf
	}
	d := pow10tab128[k]
	q, r := divPow10Recip128(c, k)
	return q, class128(r, u128Shr(d, 1))
}

// cDivExactPow10128 returns c / 10^k and true when 10^k divides c, and false
// otherwise. Any k >= 0 is allowed; recip128.go gives the method.
func cDivExactPow10128(c coef128, k int) (q coef128, ok bool) {
	return divExactPow10Recip128(c, k)
}

// cShiftFull128 is cShift128 for a 256-bit value.
//
// Only 10^k up to k = 38 has a 128-bit divisor, so a larger k first removes
// the low digits 10^38 at a time, at most twice since k < 78. Those steps
// are exact and can only contribute a sticky bit, because the half point of
// the whole shift lies in the digits that remain. The last step, whose k is
// at least 1 if an earlier step ran, classifies, and withSticky applies the
// earlier remainders to that class. An intermediate quotient may need more
// than 128 bits, which is why each step is the full 256-bit division.
func cShiftFull128(p wide128, k int) (q wide128, class digitClass) {
	if k >= len(pow10tab256) {
		if p == (wide128{}) {
			return wide128{}, classZero
		}
		return wide128{}, classBelowHalf
	}
	const maxStep = len(pow10tab128) - 1 // 10^38, the last power below 2^128
	sticky := false
	for k > maxStep {
		var r Uint128
		p, r = u256DivMod128(p, pow10tab128[maxStep])
		sticky = sticky || r != (Uint128{})
		k -= maxStep
	}
	d := pow10tab128[k]
	if ql, r, ok := u256DivPow10(p, k); ok {
		// The quotient has at most 120 bits, which holds for every
		// quotient that the rounding routine keeps (see recip.go).
		return wide128{Lo: ql}, class128(r, u128Shr(d, 1)).withSticky(sticky)
	}
	q, r := u256DivMod128(p, d)
	return q, class128(r, u128Shr(d, 1)).withSticky(sticky)
}

// cReduceClass128 is cShiftFull128 for a quotient known to fit a
// coefficient. A quotient that does not fit panics rather than truncates. It
// holds whenever the caller chose k to leave at most 38 digits of p.
func cReduceClass128(p wide128, k int) (q coef128, class digitClass) {
	if p.Hi == (Uint128{}) {
		return cShift128(p.Lo, k) // a sum never needs the high half
	}
	wq, class := cShiftFull128(p, k)
	if wq.Hi != (Uint128{}) {
		panic(errQuotientOverflow)
	}
	return wq.Lo, class
}

// cScale128 returns c × 10^k, or zero and true if that does not fit a
// coefficient. Any k >= 0 is allowed; a negative k panics.
func cScale128(c coef128, k int) (r coef128, overflow bool) {
	if k >= len(pow10tab128) {
		return coef128{}, c != coef128{}
	}
	return cScaleTab128(c, k)
}

// cScaleTab128 is cScale128 for a k within the table of powers, 0 <= k <= 38,
// which inlines (cScale128's test of the table bound puts it over the
// budget). It is u128MulFits written out, as cMulPow10128 is: a product
// that fits 128 bits has a factor below 2^64, which is taken as a, and the
// product is a.Lo times both words of b. If both factors have a high word
// the product is at least 2^128, which a.Hi reports after the swap.
func cScaleTab128(a coef128, k int) (r coef128, overflow bool) {
	b := pow10tab128[k]
	if a.Hi != 0 {
		a, b = b, a
	}
	h0, lo := bits.Mul64(a.Lo, b.Lo)
	h1, l1 := bits.Mul64(a.Lo, b.Hi)
	hi, carry := bits.Add64(h0, l1, 0)
	if a.Hi|h1|carry != 0 {
		return r, true
	}
	return coef128{Hi: hi, Lo: lo}, false
}

// cScaleFull128 is cScale128 for a 256-bit value. If both factors exceed
// 128 bits the product is at least 2^256, so otherwise one of them fits 128
// bits and the product is one 256-by-128 multiply.
func cScaleFull128(p wide128, k int) (r wide128, overflow bool) {
	if k >= len(pow10tab256) {
		return wide128{}, p != wide128{}
	}
	m := pow10tab256[k]
	if m.Hi != (Uint128{}) {
		if p.Hi != (Uint128{}) {
			return wide128{}, true
		}
		p, m = m, p
	}
	lo := u128Mul(p.Lo, m.Lo)
	hi := u128Mul(p.Hi, m.Lo)
	r.Lo = lo.Lo
	var c uint64
	r.Hi, c = u128Add(lo.Hi, hi.Lo)
	if c != 0 || hi.Hi != (Uint128{}) {
		return wide128{}, true
	}
	return r, false
}

// cMulPow10Full128 returns c × 10^k as a 256-bit value. Precondition: the
// product fits 256 bits, which holds for a coefficient scaled by at most
// 2×Precision128 places (69 digits, below 10^77); a product that does not
// panics rather than wrap. A k within the 128-bit table is one 128-by-128
// multiply, whose 256-bit product is exact by construction.
func cMulPow10Full128(c coef128, k int) wide128 {
	if k < len(pow10tab128) {
		return u128Mul(c, pow10tab128[k])
	}
	r, overflow := cScaleFull128(wide128{Lo: c}, k)
	if overflow {
		panic("internal/bid: coefficient overflow")
	}
	return r
}

// cDivFull128 returns the quotient and remainder of n / d, so that
// n = q × d + r with 0 <= r < d, by the 256-by-128 division. Precondition:
// d is non-zero and the quotient fits 128 bits, that is, n.Hi < d; a
// violation panics rather than truncates. The quotient of a decimal128
// division scaled to Precision128+2 digits at most always fits.
func cDivFull128(n wide128, d coef128) (q, r coef128) {
	if d == (coef128{}) {
		panic(errDivideByZero)
	}
	q, r, ok := u256Div128(n, d)
	if !ok {
		panic(errQuotientOverflow)
	}
	return q, r
}

// cNaN128 returns the canonical quiet NaN.
func cNaN128() coef128 {
	return Uint128{Hi: NaN128Hi}
}

// cQuiet128 is cQuiet64 for decimal128: the payload is the low 46 bits of
// the high word and the whole low word, and becomes zero at
// 10^(Precision128-1) or more.
func cQuiet128(x coef128) coef128 {
	payload := Uint128{Hi: x.Hi & nanPayloadMask128Hi, Lo: x.Lo}
	if !u128Lt(payload, maxNaNPayload128) {
		payload = Uint128{}
	}
	return Uint128{Hi: x.Hi&SignMask128Hi | NaN128Hi | payload.Hi, Lo: payload.Lo}
}

// cPayload128 is cPayload64 for decimal128: the payload is the low 46 bits
// of the high word and the whole low word, and is zero at
// 10^(Precision128-1) or more.
func cPayload128(x coef128) coef128 {
	payload := Uint128{Hi: x.Hi & nanPayloadMask128Hi, Lo: x.Lo}
	if !u128Lt(payload, maxNaNPayload128) {
		payload = Uint128{}
	}
	return payload
}

// cNaNPayload128 is cNaNPayload64 for decimal128.
func cNaNPayload128(p coef128, signaling bool) coef128 {
	hi := NaN128Hi | p.Hi
	if signaling {
		hi |= SignalingBit128Hi
	}
	return Uint128{Hi: hi, Lo: p.Lo}
}

// cModFull128 returns p mod m. Precondition: m is not zero; a zero m panics
// with errDivideByZero. A p with p.Hi < m, which is every product of two
// values below m, takes half the division steps of the general case.
func cModFull128(p wide128, m coef128) coef128 {
	if _, r, ok := u256Div128(p, m); ok {
		return r
	}
	_, r := u256DivMod128(p, m)
	return r
}

// cModulus128 is a modulus prepared for repeated reduction by
// cModPrepared128: see divisor128.
type cModulus128 = divisor128

// cModPrepare128 returns m prepared. Precondition: m is not zero; a zero m
// panics with errDivideByZero.
func cModPrepare128(m coef128) cModulus128 {
	if m == (coef128{}) {
		panic(errDivideByZero)
	}
	return prepareDivisor128(m)
}

// cModEnter128 returns c mod m for a prepared modulus, in the form that
// cMulMod128 takes and returns and cModLeave128 undoes: see u128ModEnter.
func cModEnter128(c coef128, pm *cModulus128) coef128 { return u128ModEnter(c, pm) }

// cMulMod128 returns a × b mod m for a prepared modulus, a, b and the
// result in the form of cModEnter128.
func cMulMod128(a, b coef128, pm *cModulus128) coef128 { return u128MulMod(a, b, pm) }

// cModLeave128 returns the residue itself.
func cModLeave128(a coef128, pm *cModulus128) coef128 { return u128ModLeave(a, pm) }

// cLo128 returns the coefficient held in the low half of p. Precondition:
// the high half is zero, that is, p fits a coefficient; a p that does not
// panics rather than truncates.
func cLo128(p wide128) coef128 {
	if p.Hi != (Uint128{}) {
		panic(errQuotientOverflow)
	}
	return p.Lo
}

// cHalf128 returns ⌊c / 2⌋.
func cHalf128(c coef128) coef128 {
	return coef128{Hi: c.Hi >> 1, Lo: c.Lo>>1 | c.Hi<<63}
}

// cEven128 returns c with its low bit clear: c itself if even, c - 1 if odd.
func cEven128(c coef128) coef128 {
	return coef128{Hi: c.Hi, Lo: c.Lo &^ 1}
}

// cAddU64128 returns c + u modulo 2^128.
func cAddU64128(c coef128, u uint64) coef128 {
	lo, carry := bits.Add64(c.Lo, u, 0)
	return coef128{Hi: c.Hi + carry, Lo: lo}
}

// cInc128 returns c + 1. Precondition: c is below the largest value of the
// type, which holds for every coefficient of at most Precision128 digits.
func cInc128(c coef128) coef128 {
	s, _ := u128Add(c, Uint128{Lo: 1})
	return s
}

// cMax128 returns the largest decimal128 coefficient, 10^Precision128 - 1.
func cMax128() coef128 {
	return Uint128{Hi: MaxCoeff128Hi, Lo: MaxCoeff128Lo}
}

// cInf128 returns the canonical encoding of the infinity of sign neg.
func cInf128(neg bool) coef128 {
	if neg {
		return Uint128{Hi: Inf128Hi | SignMask128Hi}
	}
	return Uint128{Hi: Inf128Hi}
}

// cFromU64128 returns the coefficient with the value m.
func cFromU64128(m uint64) coef128 {
	return Uint128{Lo: m}
}

// cWords128 returns c as its two words, most
// significant first.
func cWords128(c coef128) (hi, lo uint64) {
	return c.Hi, c.Lo
}

// cToU64128 returns the value of c as a uint64, and whether it fits one.
func cToU64128(c coef128) (m uint64, ok bool) {
	return c.Lo, c.Hi == 0
}

// cFromU128128 returns a 128-bit value as a wide128, in its low half. See
// cFromU12864.
func cFromU128128(q Uint128) wide128 {
	return wide128{Lo: q}
}

// cSplit128 returns c split into the words hi and lo with
// c = hi × 10^19 + lo and lo < 10^19, the form writeDigits renders.
// Precondition: c is at most MaxCoeff128, below 10^34, so hi is below 10^15
// and fits a word.
func cSplit128(c coef128) (hi, lo uint64) {
	const divisor = 10_000_000_000_000_000_000 // The u64Digits decimal chunk.
	if c.Hi == 0 {
		if c.Lo < divisor {
			return 0, c.Lo
		}
		// 2^64 < 2*divisor, so a word has quotient at most one.
		return 1, c.Lo - divisor
	}
	// Let R = floor(2^128/divisor). Since 2^63 < divisor < 2^64,
	// R's high word is one. The high half of c*R is the quotient estimate.
	// 0 <= c/divisor - c*R/2^128 < c/2^128 < 1, so that estimate is
	// exact or one too small. The coefficient bound makes it fit uint64.
	const reciprocalLo = uint64((1<<128)/divisor - (1 << 64))
	p0hi, _ := bits.Mul64(c.Lo, reciprocalLo)
	p1hi, p1lo := bits.Mul64(c.Hi, reciprocalLo)
	middle, carry0 := bits.Add64(p0hi, c.Lo, 0)
	_, carry1 := bits.Add64(middle, p1lo, 0)
	hi = c.Hi + p1hi + carry0 + carry1
	// The tighter bound c < 10^34 gives remainder < divisor +
	// 10^34*divisor/2^128 < 2^64. Low-word arithmetic therefore recovers
	// the full remainder even though hi*divisor itself can exceed a word.
	lo = c.Lo - hi*divisor
	if lo >= divisor {
		hi++
		lo -= divisor
	}
	return hi, lo
}

// cWide128 returns the 128-bit value m as a wide128.
func cWide128(m Uint128) wide128 {
	return wide128{Lo: m}
}

// strip128 removes trailing zeros from the exact quotient q, which is k
// places below the preferred exponent, up to k of them, and returns the
// coefficient and the places that remain. k is positive.
//
// The first attempt is the likely count of zeros, first, by one exact
// division through the modular inverse of 10^first (cDivExactPow10128, which
// tests divisibility without a remainder and refuses by the low bits
// alone), and the binary search runs only when the attempt leaves the count
// open. A dividend over a power of ten keeps its own coefficient, which as
// a rule has no trailing zero: one place is tried, and a failure ends the
// strip. The long division's all-at-once attempt ends the strip on success.
func strip128(q coef128, k, first int) (coef128, int) {
	search := true
	if first > 0 {
		if sq, ok := cDivExactPow10128(q, first); ok {
			q, k = sq, k-first
			search = first == 1
		} else {
			search = first > 1
		}
	}
	if search && k > 0 {
		step := 1
		for step*2 <= min(k, Precision128+1) {
			step *= 2
		}
		for ; step > 0; step /= 2 {
			if step > k {
				continue
			}
			if sq, ok := cDivExactPow10128(q, step); ok {
				q, k = sq, k-step
			}
		}
	}
	return q, k
}

// remStep128 is the exponent of the largest power of ten a coefficient word
// holds, the stride of remScaled128. The product of two such words fits wide128.
const remStep128 = len(pow10tab128) - 1

// remScaled128 returns c × 10^k mod m, by repeated squaring in the base
// 10^remStep128: one multiplication and division for a gap within one stride,
// and at most 2 × log2(k / remStep128) more beyond it, which is under twenty at
// the largest gap of decimal128. No intermediate value exceeds wide128, because
// every factor is a word.
//
// Precondition: m is not zero.
func remScaled128(c coef128, k int, m coef128) coef128 {
	if k < remStep128 {
		return cModFull128(cMulFull128(c, cPow10128(k)), m)
	}
	// Beyond one stride every reduction is by the one modulus, prepared
	// once: its reciprocals are part of every division. A gap within one
	// stride, the usual one, has the one division above and prepares
	// nothing. The residues are in the prepared modulus's own form from
	// here to the return.
	pm := cModPrepare128(m)
	r := cMulMod128(cModEnter128(c, &pm), cModEnter128(cPow10128(k%remStep128), &pm), &pm)
	b := cModEnter128(cPow10128(remStep128), &pm)
	for k /= remStep128; ; {
		if k&1 != 0 {
			r = cMulMod128(r, b, &pm)
		}
		// The square after the last bit would be computed and thrown
		// away, and the squares are the chain that sets the time.
		if k >>= 1; k == 0 {
			return cModLeave128(r, &pm)
		}
		b = cMulMod128(b, b, &pm)
	}
}

// addDigits128 is the number of digits the UBD add (ubdAddLong128) scales a
// coefficient up to: 38, the exponent of the last power of ten in
// pow10tab128. Two bounds allow it. The sum of two operands aligned this
// way is below 10^38 + 10^34 < 2^128, so no addition needs the wide type.
// And an operand scaled this far keeps more than Precision128 digits when
// the other, shifted, is taken from it, which rounding a value with a
// discarded tail requires: Precision128 plus two digits would do, because
// the shifted operand is at most 10^Precision128, a borrow included, and
// addDigits128 is Precision128+4. Two operands of Precision128 digits up
// to four places apart are added exactly and rounded once, with no shift
// of the smaller.
const addDigits128 = len(pow10tab128) - 1

// fmaDigits128 is the number of digits ubdFMALong128 scales a value up to.
// Three facts fix it.
//
// Fit. The aligned values and their sum must fit the wide type: this is 71
// digits, and 2×10^71 < 2^256 (10^77 is the largest power below it).
//
// Reach. No value may start above it, or the scale count would be negative:
// the product has at most 2×Precision128 digits and the addend Precision128.
//
// The tail. A value is shifted, and leaves a fraction, only when the other
// has been scaled to exactly this many digits. What is shifted has at most
// 2×Precision128 digits and loses at least one, so with the borrow of a
// difference it is at most 10^(2×Precision128-1). What remains therefore
// has at least 2×Precision128+2 digits, more than the Precision128 that
// rounding a value with a discarded tail requires. 2×Precision128+1 is the
// least that keeps a non-zero difference; the two digits above it are the
// margin addDigits128 also keeps.
const fmaDigits128 = 2*Precision128 + 3
