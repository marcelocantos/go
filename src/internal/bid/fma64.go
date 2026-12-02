// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid

import "math/bits"

// The fused multiply-add of decimal64.

// fmaDigits64 is the number of digits fmaLong64 scales a value up to. Three
// facts fix it.
//
// Fit. The aligned values and their sum must fit the wide type: 35 digits
// do, since 2×10^35 < 2^128 (10^38 is the largest power of ten below it).
//
// Reach. No value may start above it, or the scale count would be negative:
// the product has at most 2×Precision64 digits and the addend Precision64.
//
// The tail. A value is shifted, and leaves a fraction, only when the other has
// been scaled to exactly this many digits. What is shifted has at most
// 2×Precision64 digits and loses at least one, so with the borrow of a
// difference it is at most 10^(2×Precision64-1). What remains therefore has at
// least 2×Precision64+2 digits, more than the Precision64 that round64 requires
// of a value with a discarded tail. 2×Precision64+1 is the least that keeps a
// non-zero difference; the two digits above it are the margin add64 also keeps.
const fmaDigits64 = 2*Precision64 + 3

// fmaLong64 returns x × y + z rounded once in mode, for every operand.
//
// Three finite operands whose coefficients fit a word, and whose product
// fits a word too, take a fast path first, and if it refuses them the
// general path starts from the operands as the fast path decoded them, with
// the exact product it already holds. The path is the word fast path of
// addSlow64 over the product, at the sum of the exponents, and z: the operand
// with the larger exponent is scaled across a gap of at most maxWordGap
// places, the exact sum or difference is formed in two words at the smaller
// exponent, which is the preferred one min(Q(x)+Q(y), Q(z)), and packWord64
// encodes it if it fits the format. That is the exact packing exception
// round64's comment allows, and the general path gives the same encoding.
// With the product below 2^64 and the gap at most 19 the scaled operand has
// at most 39 digits. One of at most fmaDigits64 digits the general path
// scales by the whole gap, shifting nothing, and it rounds the same exact
// sum at the same exponent, which round64 packs unchanged when it fits. One
// of more than fmaDigits64 digits is above 10^35, and no sum or difference
// with a word is below 10^16, so packWord64 refuses every pair on which the
// general path shifts. The sign is the general path's: that of
// the operands when they agree, that of the larger magnitude when they
// differ, and for an exact cancellation the zero of "Sign of a result",
// negative only in RoundTowardNegative. A sum whose exponent lies outside the
// format is refused too, and the general path clamps or folds it.
// TestFMAWordPath drives the bounds against the reference.
//
// A product of two words that the path above does not finish, because z
// is more than maxWordGap places away or the sum does not fit, is still
// exact whenever it fits the format, and then the result is the sum of
// the product and z by addSlow64: every rule of the sum of two values,
// the preferred exponent min(Q(x)+Q(y), Q(z)) and the signs of zeros
// included, is the rule for x × y + z with an exact product. A product
// that does not fit the format takes the general path.
//
// The general path is add64 over the wide type. The product is computed
// exactly and is one operand; the other is z. Whichever has the larger
// exponent, the product or z, is scaled up towards the exponent of the
// other, as far as fmaDigits64 allows. If that reaches it the sum is exact
// and its exponent is the preferred one. If it does not, the gap's remainder
// shifts the other operand right, leaving a fraction f of one unit whose
// class is known exactly, and the sum still reaches round64 as an exact value
// and that class, so nothing is rounded before round64 rounds.
//
// A value of more than Precision64 digits at an exponent above the preferred
// one is not a loss: if it turns out exact, it has the digits it needs, and
// round64 takes the member of the cohort nearest the preferred exponent, which
// is the one with Precision64 digits.
//
// A difference with a fraction is hi - (lo + f), and it reaches round64 as the
// integer hi - (lo + 1) and the fraction 1 - f, for the reason given at add64.
//
// A zero product or a zero z has nothing to scale, so the sum is the other
// operand at the exponent of the smaller, and two zeros are a zero at the
// preferred exponent; the signs follow "Sign of a result".
func fmaLong64(x, y, z coef64, mode RoundingDirection) coef64 {
	var yneg, zneg, yok, zok bool
	var yw, zw uint64
	var ye, ze int
	xneg, xw, xe, xok := unpackWordCanon64(x)
	if xok {
		yneg, yw, ye, yok = unpackWordCanon64(y)
	}
	if yok {
		zneg, zw, ze, zok = unpackWordCanon64(z)
	}
	// a is the operand with the larger exponent, and b the other.
	var a wide64
	var aneg, bneg bool
	var ae, be int
	var zc coef64
	if zok {
		phi, plo := bits.Mul64(xw, yw)
		pneg, pe := xneg != yneg, xe+ye-Bias64
		if phi == 0 {
			// h is the operand with the larger exponent, and l the other.
			hneg, hw, he, lneg, lw, le := pneg, plo, pe, zneg, zw, ze
			if he < le {
				hneg, hw, he, lneg, lw, le = lneg, lw, le, hneg, hw, he
			}
			if gap := uint(he - le); gap <= maxWordGap {
				hi, lo := bits.Mul64(hw, pow10tab64[gap])
				neg := hneg
				if hneg == lneg {
					var carry uint64
					lo, carry = bits.Add64(lo, lw, 0)
					hi += carry
				} else if hi == 0 && lo < lw {
					neg, lo = lneg, lw-lo
				} else {
					var borrow uint64
					lo, borrow = bits.Sub64(lo, lw, 0)
					hi -= borrow
					if hi|lo == 0 {
						neg = mode == RoundTowardNegative
					}
				}
				if r, ok := packWord64(neg, hi, lo, le-Bias64); ok {
					return r
				}
			}
		}
		// A product that is itself a value of the format, a coefficient of
		// at most Precision64 digits at an exponent in range, is exact,
		// and then x × y + z rounded once is the sum of that value and z:
		// addLong64, with its one shift and its face-value rounding, where
		// the general path below scales the product to fmaDigits64 digits
		// and divides a double-width sum back. The words of the product
		// encode by the exact packing exception, as the sum above does.
		if p, ok := packWord64(pneg, phi, plo, pe-Bias64); ok {
			// Both are of one word here, which addLong64 takes first;
			// addSlow64's own path is for coefficients of two.
			return addLong64(p, z, mode)
		}
		a, aneg, ae = cFromU12864(Uint128{Hi: phi, Lo: plo}), pneg, pe-Bias64
		zc, bneg, be = cFromU6464(zw), zneg, ze-Bias64
	} else {
		var xc, yc coef64
		xneg, xc, xe, xok = unpackFirst64(x)
		xk := KindFinite
		if !xok {
			xk, xneg, xc, xe = unpackRest64(x)
		}
		yneg, yc, ye, yok = unpackFirst64(y)
		yk := KindFinite
		if !yok {
			yk, yneg, yc, ye = unpackRest64(y)
		}
		zneg, zc, ze, zok = unpackFirst64(z)
		zk := KindFinite
		if !zok {
			zk, zneg, zc, ze = unpackRest64(z)
		}
		pneg := xneg != yneg
		if xk != KindFinite || yk != KindFinite || zk != KindFinite {
			switch {
			case xk == KindNaN || yk == KindNaN || zk == KindNaN:
				return nan64(x, y, z)
			case xk == KindFinite && yk == KindFinite:
				return cInf64(zneg) // a finite product and an infinite z
			case xk == KindFinite && cIsZero64(xc) || yk == KindFinite && cIsZero64(yc):
				return cNaN64() // 0 × ∞, of any exponent
			case zk == KindInf && zneg != pneg:
				return cNaN64() // the infinities cancel
			}
			return cInf64(pneg)
		}
		a, aneg, ae = cMulFull64(xc, yc), pneg, xe+ye
		bneg, be = zneg, ze
	}
	b := wide64{Lo: zc}
	if ae < be {
		a, aneg, ae, b, bneg, be = b, bneg, be, a, aneg, ae
	}
	exp, class := be, classZero
	if gap := ae - be; gap > 0 && a != (wide64{}) {
		k := min(gap, fmaDigits64-cLenFull64(a))
		a, _ = cScaleFull64(a, k)
		if k < gap {
			exp = ae - k
			b, class = cShiftFull64(b, gap-k)
		}
	}

	neg := aneg
	var sum wide64
	if aneg == bneg {
		sum, _ = cAddFull64(a, b)
	} else {
		if class != classZero {
			b, class = cIncFull64(b), class.complement()
		}
		var borrow bool
		sum, borrow = cSubFull64(a, b)
		switch {
		case borrow:
			// Only an exact sum can borrow: a shifted operand is the smaller
			// by at least two places.
			sum, _ = cSubFull64(wide64{}, sum)
			neg = !aneg
		case sum == (wide64{}):
			neg = mode == RoundTowardNegative // an exact cancellation
		}
	}
	r, _ := round64(neg, sum, exp, class, mode, MinExp64)
	return r
}
