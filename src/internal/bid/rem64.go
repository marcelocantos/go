// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid

import "math/bits"

// The remainder family of decimal64, Rem and Mod.

// remStep64 is the exponent of the largest power of ten a coefficient word
// holds, the stride of remScaled64. The product of two such words fits wide64.
const remStep64 = len(pow10tab64) - 1

// rem64 is Rem for decimal64. See "Remainder and modulo" in the package
// documentation.
func rem64(x, y coef64) coef64 {
	return remainder64(x, y, true)
}

// mod64 is Mod for decimal64.
func mod64(x, y coef64) coef64 {
	return remainder64(x, y, false)
}

// remainder64 computes x - y × n exactly, with n the quotient |x| / |y|
// truncated, or, if nearest is set, rounded to the nearest integer with ties
// to the even one.
//
// With e = min(Q(x), Q(y)), write |x| = X × 10^e and |y| = Y × 10^e. Only one
// of X and Y is scaled up, so the arithmetic is on integers:
//
//   - If Q(x) > Q(y), X = xc × 10^k with k up to the whole exponent range of
//     the format, 767 places for decimal64, and Y = yc. X is
//     never formed; remScaled64 reduces it.
//   - Otherwise X = xc and Y = yc × 10^k. A Y that does not fit a word is more
//     than twice X, because 2 × 10^Precision64 is below the word's range, so
//     n = 0 for both operations and the result is x itself. An infinite y is
//     the limit of the same case.
//
// The quotient's parity decides a tie and cannot be read from X mod Y.
// Reducing modulo 2Y gives it: if X = 2Y × m + R with 0 <= R < 2Y, then
// R < Y means ⌊X / Y⌋ = 2m with remainder R, and R >= Y means ⌊X / Y⌋ = 2m + 1
// with remainder R - Y. The modulus fits a word: whenever it is computed, Y is
// at most MaxCoeff64, either because Y = yc or because Y <= X = xc, and twice
// that is below the word's range. Y itself may exceed MaxCoeff64 only when
// X < Y, which needs no reduction and is settled before the modulus is formed.
//
// The remainder r is below Y. Rounding the quotient up instead replaces it by
// Y - r on the other side of zero, which is the nearer one when 2r exceeds Y,
// or the even one when 2r equals Y and the truncated quotient is odd.
//
// Every result fits. Its magnitude M at exponent e is at most Y, since r < Y.
// It is also at most X: r is at most X, and Y - r is used only when 2r >= Y,
// so that Y - r <= r. Since X = xc when e = Q(x) and Y = yc when e = Q(y), M is
// at most a coefficient, and e is within the format, so round64 has nothing to
// round.
//
// The word path. Finite canonical operands whose coefficients fit a word
// each, and whose X and Y both fit one, are the amounts and counts this
// operation is mostly asked about (is 1234.56 a multiple of 0.05), and need
// one division instruction: the truncated quotient q = X / Y, its remainder
// r, and for the nearest quotient the comparison of r with Y - r, which is
// that of 2r with Y without the doubling. packWord64 encodes the result,
// which the argument above shows fits, at the exponent e; that is the
// exact packing exception round64's comment allows, and remExact64 gives the
// same encoding. A zero divisor, and an X or a Y that leaves the word, take
// the general path.
func remainder64(x, y coef64, nearest bool) coef64 {
	if xneg, X, xb, ok := unpackWordCanon64(x); ok {
		if _, Y, yb, ok := unpackWordCanon64(y); ok && Y != 0 {
			var hi uint64
			e := yb
			if k := uint(xb - yb); k < uint(len(pow10tab64)) {
				hi, X = bits.Mul64(X, pow10tab64[k])
			} else if k = uint(yb - xb); k < uint(len(pow10tab64)) {
				hi, Y = bits.Mul64(Y, pow10tab64[k])
				e = xb
			} else {
				hi = 1
			}
			if hi == 0 {
				q := X / Y
				r := X - q*Y
				if d := Y - r; nearest && (r > d || r == d && q&1 != 0) {
					r, xneg = d, !xneg
				}
				if z, ok := packWord64(xneg, 0, r, e-Bias64); ok {
					return z
				}
			}
		}
	}
	neg, xc, xe, xok := unpackFirst64(x)
	xk := KindFinite
	if !xok {
		xk, neg, xc, xe = unpackRest64(x)
	}
	_, yc, ye, yok := unpackFirst64(y)
	yk := KindFinite
	if !yok {
		yk, _, yc, ye = unpackRest64(y)
	}
	if xk == KindNaN || yk == KindNaN {
		return nan64(x, y, y)
	}
	if xk != KindFinite || (yk == KindFinite && cIsZero64(yc)) {
		return cNaN64()
	}
	if yk == KindInf {
		return remExact64(neg, xc, xe)
	}

	k, Y := xe-ye, yc
	if k < 0 {
		scaled, overflow := cScale64(yc, -k)
		if overflow {
			return remExact64(neg, xc, xe)
		}
		k, Y = 0, scaled
	}

	r, odd := xc, false
	if k > 0 || !cLt64(xc, Y) {
		m, _ := cAdd64(Y, Y)
		r = remScaled64(xc, k, m)
		if !cLt64(r, Y) {
			r, _ = cSub64(r, Y)
			odd = true
		}
	}

	if nearest {
		twice, _ := cAdd64(r, r)
		if c := cCmp64(twice, Y); c > 0 || (c == 0 && odd) {
			r, _ = cSub64(Y, r)
			neg = !neg
		}
	}
	return remExact64(neg, r, min(xe, ye))
}

// remScaled64 returns c × 10^k mod m, by repeated squaring in the base
// 10^remStep64: one multiplication and division for a gap within one stride,
// and at most 2 × log2(k / remStep64) more beyond it, which is under twelve at
// the largest gap of decimal64, 767 places. No intermediate value exceeds
// wide64, because every factor is a word.
//
// Precondition: m is not zero.
func remScaled64(c coef64, k int, m coef64) coef64 {
	if k < remStep64 {
		return cModFull64(cMulFull64(c, cPow1064(k)), m)
	}
	// Beyond one stride every reduction is by the one modulus, prepared
	// once: its reciprocals are part of every division. A gap within one
	// stride, the usual one, has the one division above and prepares
	// nothing. The residues are in the prepared modulus's own form from
	// here to the return.
	pm := cModPrepare64(m)
	r := cMulMod64(cModEnter64(c, &pm), cModEnter64(cPow1064(k%remStep64), &pm), &pm)
	b := cModEnter64(cPow1064(remStep64), &pm)
	for k /= remStep64; ; {
		if k&1 != 0 {
			r = cMulMod64(r, b, &pm)
		}
		// The square after the last bit would be computed and thrown
		// away, and the squares are the chain that sets the time.
		if k >>= 1; k == 0 {
			return cModLeave64(r, &pm)
		}
		b = cMulMod64(b, b, &pm)
	}
}

// remExact64 encodes an exact result, which remainder64 has shown fits.
func remExact64(neg bool, c coef64, exp int) coef64 {
	z, _ := round64(neg, cMulFull64(c, cPow1064(0)), exp, classZero, RoundTiesToEven, MinExp64)
	return z
}
