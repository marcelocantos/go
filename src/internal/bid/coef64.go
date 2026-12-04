// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid

import "math/bits"

// The coefficient vocabulary at 64 bits, in which decimal64's arithmetic
// is written (see "Width-specific code" in the package documentation, rule
// 2). The same vocabulary at 128 bits, with matching signatures, is in
// coef128.go. Every function here must inline: the decimal64 operations
// stay within noise of hand-written code only if they do. After changing
// one, check that
//
//	go build -gcflags=-m=2 internal/bid 2>&1 | grep 'cannot inline c.*64'
//
// prints nothing. The level matters: plain -m does not print the
// "cannot inline" lines at all, so the same command with -m is empty
// whatever the helpers do.
//
// Each name is the width-independent name with the width appended, so
// cMulPow10 at 64 bits is cMulPow1064 and cPow10 is cPow1064. The names
// read badly; one rule for every name is worth more.
//
// Where a function has a precondition it says so. A precondition that is
// cheap to test is tested and violated by a panic, never by a silently
// wrong answer; the callers establish each one from the format's
// precision.

type coef64 = uint64
type wide64 = Uint128

// cIsZero64 reports whether c is zero.
func cIsZero64(c coef64) bool {
	return c == 0
}

// cCmp64 returns -1, 0 or +1 as a is less than, equal to or greater than b.
func cCmp64(a, b coef64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// cCmpFinite64 compares two finite values, returning -1, 0 or +1: a zero of
// either sign is below every positive value, above every negative one and
// equal to every zero; then the signs decide, and within one sign the
// magnitudes, reversed for negative values. A decimal64 coefficient is a
// word, so this is compareWords, which see.
func cCmpFinite64(xneg bool, xc coef64, xe int, yneg bool, yc coef64, ye int) int {
	return compareWords(xneg, xc, xe, yneg, yc, ye)
}

// cSel64 returns a if m is zero and b if m is all ones: a choice by a
// mask, for the choices that depend on the operands' values.
func cSel64(m uint64, a, b coef64) coef64 {
	return a ^ (a^b)&m
}

// cLt64 reports whether a < b.
func cLt64(a, b coef64) bool {
	return a < b
}

// cEq64 reports whether a == b.
func cEq64(a, b coef64) bool {
	return a == b
}

// cClass64 returns the class of the fraction r / (r + rest), for a
// non-zero r: classBelowHalf, classHalf or classAboveHalf as r is below,
// equal to or above rest. It is class64, whose half is rest here.
func cClass64(r, rest coef64) digitClass {
	return class64(r, rest)
}

// cAdd64 returns a + b modulo 2^64 and whether the sum carried out of the
// type, in which case the true sum is 2^64 + sum.
func cAdd64(a, b coef64) (sum coef64, carry bool) {
	sum, c := bits.Add64(a, b, 0)
	return sum, c != 0
}

// cSub64 returns a - b modulo 2^64 and whether b exceeded a, in which case
// the true difference is sum - 2^64.
func cSub64(a, b coef64) (diff coef64, borrow bool) {
	diff, b2 := bits.Sub64(a, b, 0)
	return diff, b2 != 0
}

// cOdd64 reports whether c is odd.
func cOdd64(c coef64) bool {
	return c&1 != 0
}

// cZeroOrFive64 reports whether the last decimal digit of c is 0 or 5, the
// digits after which Round05Up rounds away from zero.
func cZeroOrFive64(c coef64) bool {
	return c%5 == 0
}

// cDigits64 returns the number of decimal digits of c: 0 for zero.
//
// The bit length b of c gives t = ⌊b × 1233 / 4096⌋ ≈ ⌊b × log10 2⌋, and
// c has t digits if c < 10^t and t+1 otherwise. (1233/4096 is just below
// log10 2, which is why the comparison is needed and why t is never too
// large.)
func cDigits64(c coef64) int {
	t := bits.Len64(c) * 1233 >> 12
	if c < pow10tab64[t] {
		return t
	}
	return t + 1
}

// cMulPow1064 returns c × 10^k. Precondition: 0 <= k <= 19 and the product
// fits 64 bits; a product that does not panics rather than wrap.
func cMulPow1064(c coef64, k int) coef64 {
	hi, lo := bits.Mul64(c, pow10tab64[k])
	if hi != 0 {
		panic("internal/bid: coefficient overflow")
	}
	return lo
}

// cDivPow1064 returns the quotient and remainder of c / 10^k, so that
// c = q × 10^k + r with 0 <= r < 10^k. Precondition: 0 <= k <= 19.
func cDivPow1064(c coef64, k int) (q, r coef64) {
	p := pow10tab64[k]
	return c / p, c % p
}

// cGtMax64 reports whether c exceeds the largest decimal64 coefficient.
func cGtMax64(c coef64) bool {
	return c > MaxCoeff64
}

// cPow1064 returns 10^k. Precondition: 0 <= k <= 19.
func cPow1064(k int) coef64 {
	return pow10tab64[k]
}

// cMulFull64 returns the exact product a × b.
func cMulFull64(a, b coef64) wide64 {
	hi, lo := bits.Mul64(a, b)
	return wide64{Hi: hi, Lo: lo}
}

// cReduce64 returns ⌊p / 10^k⌋ and whether the division left a remainder
// (the sticky bit of the discarded digits). Precondition: 0 <= k <= 19 and
// the quotient fits 64 bits; a quotient that does not panics rather than
// truncate. Both hold for the product of two decimal64 coefficients
// reduced to Precision64+1 digits.
func cReduce64(p wide64, k int) (q coef64, sticky bool) {
	q, r := bits.Div64(p.Hi, p.Lo, pow10tab64[k])
	return q, r != 0
}

// cLenFull64 returns the number of decimal digits of p: 0 for zero. It is
// cDigits128, whose body is repeated here because a call to it would not
// inline: see its comment.
func cLenFull64(p wide64) int {
	t := u128Len(p) * 1233 >> 12
	q := &pow10tab128[t]
	_, b := bits.Sub64(p.Lo, q.Lo, 0)
	_, b = bits.Sub64(p.Hi, q.Hi, b)
	return t + 1 - int(b)
}

// cAddFull64 returns a + b modulo 2^128 and whether the sum carried out of
// the type, in which case the true sum is 2^128 + sum.
func cAddFull64(a, b wide64) (sum wide64, carry bool) {
	sum, c := u128Add(a, b)
	return sum, c != 0
}

// cSubFull64 returns a - b modulo 2^128 and whether b exceeded a, in which
// case the true difference is diff - 2^128.
func cSubFull64(a, b wide64) (diff wide64, borrow bool) {
	diff, b2 := u128Sub(a, b)
	return diff, b2 != 0
}

// cIncFull64 returns p + 1. Precondition: p is below the largest value of the
// type, which holds for a value of at most 38 digits.
func cIncFull64(p wide64) wide64 {
	s, _ := u128Add(p, wide64{Lo: 1})
	return s
}

// cShift64 returns ⌊c / 10^k⌋ and the class of the discarded part. Any
// k >= 0 is allowed; see "Decimal-digit primitives" in digits.go for what
// the caller may assume.
func cShift64(c coef64, k int) (q coef64, class digitClass) {
	if k >= len(pow10tab64) {
		if c == 0 {
			return 0, classZero
		}
		return 0, classBelowHalf
	}
	d := pow10tab64[k]
	q = c / d
	return q, class64(c-q*d, d>>1)
}

// cDivExactPow1064 returns c / 10^k and true when 10^k divides c, and false
// otherwise. Precondition: 0 <= k <= 19. The division is the hardware's: the
// inverse method of cDivExactPow10128 measured slower for a word.
func cDivExactPow1064(c coef64, k int) (q coef64, ok bool) {
	p := pow10tab64[k]
	return c / p, c%p == 0
}

// cShiftFull64 is cShift64 for a double-width value, which may keep a
// quotient too large for a coefficient.
func cShiftFull64(p wide64, k int) (q wide64, class digitClass) {
	return cShift128(p, k)
}

// cReduceClass64 is cShiftFull64 for a quotient known to fit a coefficient.
// A quotient that does not fit panics rather than truncates. It holds
// whenever the caller chose k to leave at most 19 digits of p.
func cReduceClass64(p wide64, k int) (q coef64, class digitClass) {
	return reduceClass64(p, k)
}

// cScale64 returns c × 10^k, or zero and true if that does not fit a
// coefficient. Any k >= 0 is allowed; a negative k panics.
func cScale64(c coef64, k int) (r coef64, overflow bool) {
	if k >= len(pow10tab64) {
		return 0, c != 0
	}
	return cScaleTab64(c, k)
}

// cScaleTab64 is cScale64 for a k within the table of powers, 0 <= k <= 19.
func cScaleTab64(c coef64, k int) (r coef64, overflow bool) {
	hi, lo := bits.Mul64(c, pow10tab64[k])
	if hi != 0 {
		return 0, true
	}
	return lo, false
}

// cScaleFull64 is cScale64 for a double-width value.
func cScaleFull64(p wide64, k int) (r wide64, overflow bool) {
	return cScale128(p, k)
}

// cMulPow10Full64 returns c × 10^k as a double-width value. Precondition:
// 0 <= k <= 38 and the product fits 128 bits, which holds for a coefficient
// scaled by at most 2×Precision64 places (33 digits); a product that does
// not panics rather than wrap. The power comes from the 128-bit table so
// that one 128-by-64 multiply, whose third word is the overflow check,
// serves every k; a branch on k and a second path cost more than the
// inlining budget allows.
func cMulPow10Full64(c coef64, k int) wide64 {
	p, hi := u128Mul64(pow10tab128[k], c)
	if hi != 0 {
		panic("internal/bid: coefficient overflow")
	}
	return p
}

// cDivFull64 returns the quotient and remainder of n / d, so that
// n = q × d + r with 0 <= r < d. Precondition: d is non-zero and the
// quotient fits 64 bits, that is, n.Hi < d; bits.Div64 panics on either
// violation rather than truncate. The quotient of a decimal64 division
// scaled to Precision64+2 digits at most always fits.
func cDivFull64(n wide64, d coef64) (q, r coef64) {
	return bits.Div64(n.Hi, n.Lo, d)
}

// cNaN64 returns the canonical quiet NaN.
func cNaN64() coef64 {
	return NaN64
}

// cQuiet64 returns the NaN x made quiet, the result an operation delivers
// for it (see "NaN results" in the package documentation): the sign and
// the payload of x, with the signaling bit and the reserved bits of the
// combination field clear. A payload of 10^(Precision64-1) or more is
// non-canonical and becomes zero. Precondition: x is a NaN.
func cQuiet64(x coef64) coef64 {
	payload := x & nanPayloadMask64
	if payload >= maxNaNPayload64 {
		payload = 0
	}
	return x&SignMask64 | NaN64 | payload
}

// cPayload64 returns the payload of the NaN x, the integer in its trailing
// significand field, or zero when that integer is 10^(Precision64-1) or more
// and so not canonical (see "NaN results" in the package documentation).
// Precondition: x is a NaN.
func cPayload64(x coef64) coef64 {
	payload := x & nanPayloadMask64
	if payload >= maxNaNPayload64 {
		payload = 0
	}
	return payload
}

// cNaNPayload64 returns the positive NaN with payload p, signaling when
// signaling is set and quiet otherwise. Precondition: p is below
// 10^(Precision64-1).
func cNaNPayload64(p coef64, signaling bool) coef64 {
	x := NaN64 | p
	if signaling {
		x |= SignalingBit64
	}
	return x
}

// cModFull64 returns p mod m. Precondition: m is not zero; a zero m panics
// with the math/bits divide error.
func cModFull64(p wide64, m coef64) coef64 {
	return bits.Rem64(p.Hi, p.Lo, m)
}

// cModulus64 is cModulus128 for a word: the modulus, and where the target
// has no division instruction for two words by one, the modulus normalised
// and its reciprocal, as divisor128 holds them.
type cModulus64 struct {
	m    coef64
	d, v uint64 // m << s and reciprocal2by1(d)
	s    uint
}

// cModPrepare64 returns m prepared. Precondition: m is not zero.
func cModPrepare64(m coef64) cModulus64 {
	if div64Native {
		return cModulus64{m: m}
	}
	s := uint(bits.LeadingZeros64(m)) & 63
	d := m << s
	return cModulus64{m: m, d: d, v: reciprocal2by1(d), s: s}
}

// cModEnter64 returns c mod m for a prepared modulus, in the form that
// cMulMod64 takes and returns and cModLeave64 undoes: the residue shifted
// as the modulus is normalised, as u128ModEnter's is.
func cModEnter64(c coef64, pm *cModulus64) coef64 { return c % pm.m << pm.s }

// cMulMod64 returns a × b mod m for a prepared modulus, a, b and the
// result in the form of cModEnter64. Precondition, not checked: a and b
// are such residues. It is one division instruction where there is one,
// and elsewhere div2by1 for the remainder alone, its first correction a
// selection and its last a loop of one trip, as in u128MulMod.
func cMulMod64(a, b coef64, pm *cModulus64) coef64 {
	if div64Native {
		hi, lo := bits.Mul64(a, b)
		return bits.Rem64(hi, lo, pm.m)
	}
	d, v := pm.d, pm.v
	u1, u0 := bits.Mul64(a, b>>(pm.s&63))
	q, q0 := bits.Mul64(v, u1)
	q0, c := bits.Add64(q0, u0, 0)
	q += u1 + c + 1
	r := u0 - q*d
	if p := r + d; r > q0 {
		r = p
	}
	for r >= d {
		r -= d
	}
	return r
}

// cModLeave64 returns the residue itself.
func cModLeave64(a coef64, pm *cModulus64) coef64 { return a >> (pm.s & 63) }

// cLo64 returns the coefficient held in the low word of p. Precondition:
// the high word is zero, that is, p fits a coefficient; a p that does not
// panics rather than truncates.
func cLo64(p wide64) coef64 {
	if p.Hi != 0 {
		panic(errQuotientOverflow)
	}
	return p.Lo
}

// cHalf64 returns ⌊c / 2⌋.
func cHalf64(c coef64) coef64 {
	return c >> 1
}

// cEven64 returns c with its low bit clear: c itself if even, c - 1 if odd.
func cEven64(c coef64) coef64 {
	return c &^ 1
}

// cAddU6464 returns c + u modulo 2^64.
func cAddU6464(c coef64, u uint64) coef64 {
	return c + u
}

// cInc64 returns c + 1. Precondition: c is below the largest value of the
// type, which holds for every coefficient of at most Precision64 digits.
func cInc64(c coef64) coef64 {
	return c + 1
}

// cMax64 returns the largest decimal64 coefficient, 10^Precision64 - 1.
func cMax64() coef64 {
	return MaxCoeff64
}

// cInf64 returns the canonical encoding of the infinity of sign neg.
func cInf64(neg bool) coef64 {
	if neg {
		return Inf64 | SignMask64
	}
	return Inf64
}

// cWords64 returns c as the two words that packWord64 encodes, most
// significant first: the high word of a coefficient is always zero.
func cWords64(c coef64) (hi, lo uint64) {
	return 0, c
}

// cFromU6464 returns the coefficient with the value m.
func cFromU6464(m uint64) coef64 {
	return m
}

// cToU6464 returns the value of c as a uint64, and whether it fits one,
// which every decimal64 coefficient does.
func cToU6464(c coef64) (m uint64, ok bool) {
	return c, true
}

// cFromU12864 returns a 128-bit value as a wide64, which is the value
// itself: the binary-to-decimal conversion generates its digits into a
// Uint128 and hands them to the rounding routine through
// this function.
func cFromU12864(q Uint128) wide64 {
	return q
}

// cSplit64 returns c split into the words hi and lo with
// c = hi × 10^19 + lo and lo < 10^19, the form writeDigits renders.
// Precondition: c is at most MaxCoeff64, which is below 10^19, so hi is
// zero.
func cSplit64(c coef64) (hi, lo uint64) {
	return 0, c
}

// cWide64 returns the 128-bit value m as a wide64, which it is.
func cWide64(m Uint128) wide64 {
	return m
}

// cCoef64 returns the 128-bit value m as a coef64. Precondition: m fits
// in 64 bits.
func cCoef64(m Uint128) coef64 {
	return m.Lo
}
