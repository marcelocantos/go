// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid

import "math/bits"

// The decimal64 operations that fix or inspect the exponent of a result
// rather than compute a new value, namely RoundToIntegral, Quantize,
// QuoQuantize, Reduce, SameQuantum and Quantum. Nothing here rounds by
// itself: the first two hand their bounded coefficient to roundFinite64,
// with its floor parameter set to the fixed exponent of the result, which
// is why they need no second rounding routine.

// roundToIntegral64 rounds the decimal x to an integral value in mode. The
// result exponent is max(Q(x), 0) whether or not a fraction was discarded
// (see "Exponent of a result"), which is exactly what roundFinite64 produces with
// floor 0: for Q(x) < 0 the value has fewer than Precision64 integer digits,
// so the least exponent at which the coefficient fits is the floor, and the
// digits below it are dropped and rounded; for Q(x) >= 0 nothing is
// dropped and the exact value is re-encoded at its own exponent, which also
// canonicalizes a non-canonical finite encoding. A zero keeps its sign and
// takes exponent max(Q(x), 0). A NaN gives that NaN made quiet and an
// infinity is returned unchanged.
func roundToIntegral64(x coef64, mode RoundingDirection) coef64 {
	neg, c, exp, xok := unpackFirst64(x)
	kind := KindFinite
	if !xok {
		kind, neg, c, exp = unpackRest64(x)
	}
	switch kind {
	case KindNaN:
		return cQuiet64(x)
	case KindInf:
		return cInf64(neg)
	}
	r, _ := roundFinite64(neg, c, exp, mode, 0)
	return r
}

// quantize64 returns x with the exponent of y, rounded in mode. A word x
// with the exponent of y is x itself, decided inline by quantizeSame64, and
// every other operand takes quantizeSlow64 (below), which hands it to
// quantizeLong64; see "Inline fast paths" in the package documentation.
func quantize64(x, y coef64, mode RoundingDirection) coef64 {
	if quantizeSame64(x, y) {
		return x
	}
	return quantizeSlow64(x, y, mode)
}

// quantizeLong64 returns x with the exponent of y, rounded in mode, or the
// canonical NaN when the coefficient at that exponent has more than
// Precision64 digits. The exponent of y is in range, so a finite result
// never needs its exponent adjusted.
//
// When x has the larger exponent its coefficient is scaled up by the
// difference; roundFinite64 has nothing to round then (a coefficient padded to
// Precision64 digits or fewer at the exponent of y is already the result)
// and the shared rounding helper encodes the result. When x has the smaller
// exponent, roundFinite64 drops the digits below the exponent of y, with floor
// that exponent. Dropping at least one digit leaves at most Precision64-1
// digits, so rounding up cannot carry out of the coefficient, and
// an x so small that every digit is dropped rounds to zero or to one unit,
// whatever the distance. An exact zero takes the exponent of y.
//
// A finite x whose coefficient fits a word, with an exponent at or above
// that of a finite y by less than the table of powers, takes a fast path
// first: the coefficient scaled to the exponent of y, exactly, by one word
// multiply across a gap of at most maxWordGap places (the scaled value
// always fits the two words) and by cScaleTab64 beyond that, and packWord64
// encodes it if it fits the format, which is the exact packing exception
// round64's comment allows. The general path computes the same scaled
// coefficient and roundFinite64, with nothing to drop, encodes it unchanged,
// a zero with the sign of x included. A coefficient that does not fit is
// the NaN of the general path, which the fast path returns itself: ye is
// the exponent of a finite operand, so packWord64 refuses nothing else, and
// a word multiply that overflows two words cannot happen. A word x below
// the exponent of y, which needs rounding, or beyond the table above it,
// takes the general path from x as the fast path decoded it.
func quantizeLong64(x, y coef64, mode RoundingDirection) coef64 {
	xneg, xw, xe, xok := unpackWordCanon64(x)
	yk, ye := kindExp64(y)
	var xc coef64
	xk := KindFinite
	if xok {
		xe -= Bias64
		if gap := xe - ye; gap >= 0 && gap < len(pow10tab64) && yk == KindFinite {
			if uint(gap) <= maxWordGap {
				hi, lo := bits.Mul64(xw, pow10tab64[gap])
				if r, ok := packWord64(xneg, hi, lo, ye); ok {
					return r
				}
			} else if s, overflow := cScaleTab64(cFromU6464(xw), gap); !overflow {
				hi, lo := cWords64(s)
				if r, ok := packWord64(xneg, hi, lo, ye); ok {
					return r
				}
			}
			return cNaN64()
		}
		xc = cFromU6464(xw)
	} else {
		xneg, xc, xe, xok = unpackFirst64(x)
		if !xok {
			xk, xneg, xc, xe = unpackRest64(x)
		}
	}
	switch {
	case xk == KindNaN || yk == KindNaN:
		return nan64(x, y, y)
	case xk == KindInf && yk == KindInf:
		return cInf64(xneg)
	case xk == KindInf || yk == KindInf:
		return cNaN64()
	}
	if gap := xe - ye; gap > 0 {
		// The scaled coefficient has Precision64 digits or fewer exactly
		// when the coefficient is below 10^(Precision64-gap), which one
		// comparison decides before any multiply: the refusal, a NaN,
		// does not wait for a product, and the product that is taken
		// needs no test of its own. From Precision64 places up only a
		// zero fits, and a zero stays a zero.
		if gap >= Precision64 {
			if !cIsZero64(xc) {
				return cNaN64()
			}
		} else {
			if !cLt64(xc, cPow1064(Precision64-gap)) {
				return cNaN64()
			}
			xc = cMulPow1064(xc, gap)
		}
		xe = ye
	}
	r, _ := roundFinite64(xneg, xc, xe, mode, ye)
	return r
}

// quoQuantize64 returns x / y rounded once, in mode, to the exponent of q: the
// exact quotient quantized, with no rounding to the precision first. The
// result has the exponent of q, as Quantize's does, or is the canonical NaN
// when the rounded coefficient at that exponent has more than Precision64
// digits. The special cases are those of dividing and then quantizing:
// Inf / Inf, 0 / 0 and a finite non-zero x / 0 quantized to a finite q are
// invalid; x / Inf is a zero, which a finite q gives its exponent; and a
// finite quotient quantized to an infinite q is invalid. A NaN operand
// gives the NaN result of nan64(x, y, q), as for FMA.
//
// The finite case divides once. With s = Q(x) - Q(y) - Q(q), the
// coefficient at the exponent of q is xc × 10^s / yc. For s >= 0 the
// dividend is scaled up by s places: if xc × 10^s / yc is at least
// 10^Precision64, which the digit counts decide before any multiply
// (xc × 10^s >= 10^(dx-1+s) and yc < 10^dy), the result does not fit;
// otherwise s <= Precision64 + dy - dx, the scaled dividend has at most
// 2×Precision64 digits and the quotient at most Precision64+1, the bounds of
// cMulPow10Full64 and cDivFull64. For s < 0 the divisor is scaled up by
// t = -s places instead: if t > dx - dy + 1 the quotient is below a tenth,
// a zero with a fraction below one half; otherwise yc × 10^t has at most
// dx + 1 <= Precision64+1 digits and fits a coefficient. Either way the
// remainder is exact and so is the class of the discarded fraction, rem
// against the divisor less rem, which round64 takes at face value at the
// fixed exponent, its floor, as Quantize's rounding does. A quotient that
// rounds to 10^Precision64, or that had Precision64+1 digits, comes back one
// place up, which is the NaN of a coefficient that does not fit; at the
// largest exponent it overflows instead, and in a directed mode round64 then
// delivers the largest finite value, at that very exponent, so the
// overflow is tested as well as the exponent.
func quoQuantize64(x, y, q coef64, mode RoundingDirection) coef64 {
	xneg, xc, xe, xok := unpackFirst64(x)
	xk := KindFinite
	if !xok {
		xk, xneg, xc, xe = unpackRest64(x)
	}
	yneg, yc, ye, yok := unpackFirst64(y)
	yk := KindFinite
	if !yok {
		yk, yneg, yc, ye = unpackRest64(y)
	}
	qk, e := kindExp64(q)
	neg := xneg != yneg
	switch {
	case xk == KindNaN || yk == KindNaN || qk == KindNaN:
		return nan64(x, y, q)
	case xk == KindInf && yk == KindInf:
		return cNaN64()
	case xk == KindInf:
		if qk == KindInf {
			return cInf64(neg)
		}
		return cNaN64()
	case yk == KindInf:
		if qk == KindInf {
			return cNaN64()
		}
		r, _ := round64(neg, wide64{}, e, classZero, mode, e)
		return r
	case cIsZero64(yc):
		if !cIsZero64(xc) && qk == KindInf {
			return cInf64(neg)
		}
		return cNaN64()
	case qk == KindInf:
		return cNaN64()
	case cIsZero64(xc):
		r, _ := round64(neg, wide64{}, e, classZero, mode, e)
		return r
	}
	dx, dy := cDigits64(xc), cDigits64(yc)
	var c, rem, d coef64
	class := classZero
	if s := xe - ye - e; s >= 0 {
		if dx-1+s-dy >= Precision64 {
			return cNaN64()
		}
		c, rem = cDivFull64(cMulPow10Full64(xc, s), yc)
		d = yc
	} else if t := -s; t > dx-dy+1 {
		class = classBelowHalf
	} else {
		d = cMulPow1064(yc, t)
		c, rem = cDivFull64(wide64{Lo: xc}, d)
	}
	if !cIsZero64(rem) {
		other, _ := cSub64(d, rem)
		class = cClass64(rem, other)
	}
	r, st := round64(neg, wide64{Lo: c}, e, class, mode, e)
	if rk, re := kindExp64(r); st&Overflow != 0 || rk != KindFinite || re != e {
		return cNaN64()
	}
	return r
}

// reduce64 returns the member of the cohort of x with the fewest coefficient
// digits: the trailing zeros of the coefficient are removed and the exponent
// raised to match, as far as MaxExp64 allows. A zero becomes a zero of its
// sign with exponent 0. A NaN gives that NaN made quiet and an infinity is
// returned unchanged.
func reduce64(x coef64) coef64 {
	neg, c, exp, xok := unpackFirst64(x)
	kind := KindFinite
	if !xok {
		kind, neg, c, exp = unpackRest64(x)
	}
	switch kind {
	case KindNaN:
		return cQuiet64(x)
	case KindInf:
		return cInf64(neg)
	}
	if cIsZero64(c) {
		exp = 0
	} else if q, ok := cDivExactPow1064(c, 1); ok && exp < MaxExp64 {
		// Strip the trailing zeros by binary search on their number, as key64
		// does, but never past MaxExp64. The number to strip, n, is at most
		// Precision64-1, below twice the first step, and each step takes a
		// power of two that n still contains: it can be removed exactly when
		// the coefficient divides by 10^step and the exponent has room.
		c, exp = q, exp+1
		step := 1
		for step*2 <= Precision64 {
			step *= 2
		}
		for ; step > 0; step /= 2 {
			if exp+step > MaxExp64 {
				continue
			}
			if q, ok := cDivExactPow1064(c, step); ok {
				c, exp = q, exp+step
			}
		}
	}
	r, _ := round64(neg, wide64{Lo: c}, exp, classZero, RoundTiesToEven, MinExp64)
	return r
}

// sameQuantum64 reports whether x and y are both finite with one exponent,
// both infinities or both NaNs.
func sameQuantum64(x, y coef64) bool {
	xk, xe := kindExp64(x)
	yk, ye := kindExp64(y)
	return xk == yk && (xk != KindFinite || xe == ye)
}

// quantum64 returns the quantum of x: for a finite x the positive value
// 1 × 10^Q(x), whose exponent is Q(x) and which is therefore always
// representable; for an infinity of either sign +∞; for a NaN that NaN made
// quiet. A non-canonical finite encoding reads as a zero with its encoded
// exponent, so its quantum is that of the zero.
func quantum64(x coef64) coef64 {
	kind, exp := kindExp64(x)
	switch kind {
	case KindNaN:
		return cQuiet64(x)
	case KindInf:
		return cInf64(false)
	}
	r, _ := round64(false, wide64{Lo: cPow1064(0)}, exp, classZero, RoundTiesToEven, MinExp64)
	return r
}

// quantizeSlow64 is the quantize of decimal64 operands that quantize64
// did not decide: quantizeLong64 is all of it.
func quantizeSlow64(x, y uint64, mode RoundingDirection) uint64 {
	return quantizeLong64(x, y, mode)
}
