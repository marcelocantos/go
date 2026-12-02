// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid

// The payload operations of IEEE 754-2019 clause 9.7 for decimal64,
// getPayload, setPayload and setPayloadSignaling ("NaN results" in the
// package documentation). A payload is an integer value, as everywhere in
// this package: the integer in a NaN's trailing significand field,
// canonical when it is below 10^(Precision64-1). Every finite result is
// exact and goes through round64, which encodes it at the exponent it is
// given.

// payload64 returns the payload of the NaN x as a finite value: the positive
// integer the payload is, with exponent 0, or +0 when the payload is not
// canonical and so reads as zero. The signaling bit and the sign of x do not
// matter. For an x that is not a NaN it returns -1, with exponent 0.
func payload64(x coef64) coef64 {
	kind, _, _, _ := Unpack64(x)
	if kind != KindNaN {
		r, _ := round64(true, wide64{Lo: cPow1064(0)}, 0, classZero, RoundTiesToEven, MinExp64)
		return r
	}
	r, _ := round64(false, wide64{Lo: cPayload64(x)}, 0, classZero, RoundTiesToEven, MinExp64)
	return r
}

// nanWithPayload64 returns the positive NaN, signaling when signaling is set
// and quiet otherwise, whose payload is the value of p, when p is a canonical
// payload: an integer in [0, 10^(Precision64-1)), whatever its exponent, so
// that 5E+1, 50 and 50.0 all give payload 50, and a zero of either sign gives
// payload 0. For any other p, a non-integer, a negative non-zero value, an
// integer of 10^(Precision64-1) or more, an infinity or a NaN, it returns +0
// with exponent 0. A non-canonical finite encoding reads as a zero and gives
// payload 0.
func nanWithPayload64(p coef64, signaling bool) coef64 {
	kind, neg, c, exp := Unpack64(p)
	var zero coef64
	plusZero, _ := round64(false, wide64{Lo: zero}, 0, classZero, RoundTiesToEven, MinExp64)
	if kind != KindFinite {
		return plusZero
	}
	if cIsZero64(c) {
		return cNaNPayload64(zero, signaling)
	}
	if neg {
		return plusZero
	}
	switch {
	case exp > 0:
		// c × 10^exp is below 10^(Precision64-1) exactly when it has at most
		// Precision64-1 digits.
		if cDigits64(c)+exp > Precision64-1 {
			return plusZero
		}
		c = cMulPow1064(c, exp)
	case exp < 0:
		// The value is an integer exactly when the -exp low digits of c are
		// zeros. A non-zero c has at most Precision64 digits and is not a
		// multiple of 10^Precision64.
		if -exp >= Precision64 {
			return plusZero
		}
		q, r := cDivPow1064(c, -exp)
		if !cIsZero64(r) {
			return plusZero
		}
		c = q
	}
	if !cLt64(c, cPow1064(Precision64-1)) {
		return plusZero
	}
	return cNaNPayload64(c, signaling)
}
