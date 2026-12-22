// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal

import "internal/bid"

// The generic functions of elementary.go's operations, in the shape of
// arithmetic.go: a test of the width and a call to a function of
// concrete type. The documentation is math/decimal's.

// unary64 returns op of x, or x made quiet if it is a NaN.
func unary64(x decimal64, op func(*format, dec) result) decimal64 {
	b := BID64bits(x)
	if bid.IsNaN64(b) {
		return BID64frombits(bid.Add64(b, b, bid.RoundTiesToEven))
	}
	return BID64frombits(op(&format64, unpack64(b)).pack64())
}

func unary128(x decimal128, op func(*format, dec) result) decimal128 {
	if isNaN128(x) {
		return nanResult128(x, x)
	}
	return op(&format128, unpackDec128(x)).decimal128()
}

// count64 returns op of x and n. A NaN x is returned quiet, unless n is
// zero and the operation is one that then returns 1 whatever x is; a
// signaling NaN is an invalid operand even then.
func count64(x decimal64, n int, one bool, op func(*format, dec, int64) result) decimal64 {
	b := BID64bits(x)
	if bid.IsNaN64(b) && !(one && n == 0 && !bid.IsSignaling64(b)) {
		return BID64frombits(bid.Add64(b, b, bid.RoundTiesToEven))
	}
	return BID64frombits(op(&format64, unpack64(b), int64(n)).pack64())
}

func count128(x decimal128, n int, one bool, op func(*format, dec, int64) result) decimal128 {
	if isNaN128(x) && !(one && n == 0 && !isSignaling128(x)) {
		return nanResult128(x, x)
	}
	return op(&format128, unpackDec128(x), int64(n)).decimal128()
}

func Sqrt[D Decimal](x D) D {
	if is64(x) {
		return D(sqrt64(decimal64(x)))
	}
	return D(sqrt128(decimal128(x)))
}

func sqrt64(x decimal64) decimal64    { return unary64(x, (*format).sqrtDec) }
func sqrt128(x decimal128) decimal128 { return unary128(x, (*format).sqrtDec) }

func Exp[D Decimal](x D) D {
	if is64(x) {
		return D(exp64(decimal64(x)))
	}
	return D(exp128(decimal128(x)))
}

func exp64(x decimal64) decimal64    { return unary64(x, (*format).expDec) }
func exp128(x decimal128) decimal128 { return unary128(x, (*format).expDec) }

func Log[D Decimal](x D) D {
	if is64(x) {
		return D(log64(decimal64(x)))
	}
	return D(log128(decimal128(x)))
}

func logE(f *format, x dec) result   { return f.logDec(x, false) }
func logTen(f *format, x dec) result { return f.logDec(x, true) }

func log64(x decimal64) decimal64    { return unary64(x, logE) }
func log128(x decimal128) decimal128 { return unary128(x, logE) }

func Log10[D Decimal](x D) D {
	if is64(x) {
		return D(logTen64(decimal64(x)))
	}
	return D(logTen128(decimal128(x)))
}

func logTen64(x decimal64) decimal64    { return unary64(x, logTen) }
func logTen128(x decimal128) decimal128 { return unary128(x, logTen) }

func Logb[D Decimal](x D) D {
	if is64(x) {
		return D(logB64(decimal64(x)))
	}
	return D(logB128(decimal128(x)))
}

func logB64(x decimal64) decimal64    { return unary64(x, (*format).logBDec) }
func logB128(x decimal128) decimal128 { return unary128(x, (*format).logBDec) }

// The results of Ilogb for the special cases, which are math.Ilogb's.
const (
	ilogbInfNaN = 1<<31 - 1 // math.MaxInt32
	ilogbZero   = -1 << 31  // math.MinInt32
)

func Ilogb[D Decimal](x D) int {
	switch {
	case IsNaN(x) || x-x != 0:
		return ilogbInfNaN
	case x == 0:
		return ilogbZero
	}
	return int(Logb(x))
}

func Nextafter[D Decimal](x, y D) D {
	switch {
	case IsNaN(x) || IsNaN(y):
		return x + y // the NaN that arithmetic on the two propagates
	case x == y:
		// x, canonical: the same value, sign and exponent in the encoding
		// every operation but the sign operations gives.
		return Quantize(x, x)
	case y > x:
		return nextUp(x)
	}
	return nextDown(x)
}

func nextUp[D Decimal](x D) D {
	if is64(x) {
		return D(nextUp64(decimal64(x)))
	}
	return D(nextUp128(decimal128(x)))
}

func nextUp64(x decimal64) decimal64    { return unary64(x, (*format).nextUpDec) }
func nextUp128(x decimal128) decimal128 { return unary128(x, (*format).nextUpDec) }

func nextDown[D Decimal](x D) D {
	if is64(x) {
		return D(nextDown64(decimal64(x)))
	}
	return D(nextDown128(decimal128(x)))
}

func nextDown64(x decimal64) decimal64    { return unary64(x, (*format).nextDownDec) }
func nextDown128(x decimal128) decimal128 { return unary128(x, (*format).nextDownDec) }

func Ldexp[D Decimal](frac D, exp int) D {
	if is64(frac) {
		return D(scaleB64(decimal64(frac), exp))
	}
	return D(scaleB128(decimal128(frac), exp))
}

func scaleB64(x decimal64, n int) decimal64 { return count64(x, n, false, (*format).scaleBDec) }
func scaleB128(x decimal128, n int) decimal128 {
	return count128(x, n, false, (*format).scaleBDec)
}

func Pown[D Decimal](x D, n int) D {
	if is64(x) {
		return D(pown64(decimal64(x), n))
	}
	return D(pown128(decimal128(x), n))
}

func pown64(x decimal64, n int) decimal64    { return count64(x, n, true, (*format).pownDec) }
func pown128(x decimal128, n int) decimal128 { return count128(x, n, true, (*format).pownDec) }

func Compound[D Decimal](x D, n int) D {
	if is64(x) {
		return D(compound64(decimal64(x), n))
	}
	return D(compound128(decimal128(x), n))
}

func compound64(x decimal64, n int) decimal64 {
	return count64(x, n, true, (*format).compoundDec)
}
func compound128(x decimal128, n int) decimal128 {
	return count128(x, n, true, (*format).compoundDec)
}

func Rootn[D Decimal](x D, n int) D {
	if is64(x) {
		return D(rootn64(decimal64(x), n))
	}
	return D(rootn128(decimal128(x), n))
}

func rootn64(x decimal64, n int) decimal64    { return count64(x, n, false, (*format).rootnDec) }
func rootn128(x decimal128, n int) decimal128 { return count128(x, n, false, (*format).rootnDec) }

func Pow[D Decimal](x, y D) D {
	if is64(x) {
		return D(pow64(decimal64(x), decimal64(y)))
	}
	return D(pow128(decimal128(x), decimal128(y)))
}

func pow64(x, y decimal64) decimal64 {
	bx, by := BID64bits(x), BID64bits(y)
	if bid.IsSignaling64(bx) || bid.IsSignaling64(by) {
		// A signaling NaN is invalid in every operation, even where a
		// quiet one is passed over: Pow(sNaN, 0) is a NaN.
		return BID64frombits(bid.Add64(bx, by, bid.RoundTiesToEven))
	}
	r := format64.powDec(unpack64(bx), unpack64(by))
	if r.kind == bid.KindNaN && (bid.IsNaN64(bx) || bid.IsNaN64(by)) {
		return BID64frombits(bid.Add64(bx, by, bid.RoundTiesToEven))
	}
	return BID64frombits(r.pack64())
}

func pow128(x, y decimal128) decimal128 {
	if isSignaling128(x) || isSignaling128(y) {
		return nanResult128(x, y)
	}
	r := format128.powDec(unpackDec128(x), unpackDec128(y))
	if r.kind == bid.KindNaN && (isNaN128(x) || isNaN128(y)) {
		return nanResult128(x, y)
	}
	return r.decimal128()
}

// ubdWords and fromUBD are UBD128bits and UBD128frombits as the kernel's
// UBD128.
func ubdWords(x decimal128) bid.UBD128 {
	hi, lo := UBD128bits(x)
	return bid.UBD128{Lo: lo, Hi: hi}
}

func fromUBD(r bid.UBD128) decimal128 { return UBD128frombits(r.Hi, r.Lo) }

func isNaN128(x decimal128) bool {
	return ubdWords(x).Hi>>59 == bid.UBDNaNTag
}

func isSignaling128(x decimal128) bool {
	return ubdWords(x).Hi>>58 == bid.UBDSNaNTag
}

// nanResult128 is the NaN result of an operation on x and y, at least one
// a NaN: the first signaling NaN, else the first NaN, made quiet, as the
// arithmetic operations propagate them. For one operand pass it twice.
func nanResult128(x, y decimal128) decimal128 {
	return fromUBD(bid.UBDNaN128(ubdWords(x), ubdWords(y)))
}

// unpackDec128 returns x as a dec.
func unpackDec128(x decimal128) dec {
	kind, neg, c, e := bid.UBDUnpack128(ubdWords(x))
	return dec{kind, neg, c, e}
}

// decimal128 rounds r to decimal128, to nearest with ties to even.
func (r result) decimal128() decimal128 {
	switch r.kind {
	case bid.KindNaN:
		return fromUBD(bid.UBD128{Hi: bid.UBDNaNHi})
	case bid.KindInf:
		hi := bid.UBDInfHi
		if r.neg {
			hi |= bid.UBDSignHi
		}
		return fromUBD(bid.UBD128{Hi: hi})
	}
	x, _ := bid.UBDRound128(r.neg, r.c, r.e, r.sticky, bid.RoundTiesToEven)
	return fromUBD(x)
}

// The operations of exponential.go.

func Expm1[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), expm1E))
	}
	return D(unary128(decimal128(x), expm1E))
}

func Exp2[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), exp2))
	}
	return D(unary128(decimal128(x), exp2))
}

func Exp2m1[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), expm1Two))
	}
	return D(unary128(decimal128(x), expm1Two))
}

func Exp10[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), exp10))
	}
	return D(unary128(decimal128(x), exp10))
}

func Exp10m1[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), expm1Ten))
	}
	return D(unary128(decimal128(x), expm1Ten))
}

func Log2[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), (*format).log2Dec))
	}
	return D(unary128(decimal128(x), (*format).log2Dec))
}

func Log1p[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), logp1E))
	}
	return D(unary128(decimal128(x), logp1E))
}

func Log2p1[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), logp1Two))
	}
	return D(unary128(decimal128(x), logp1Two))
}

func Log10p1[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), logp1Ten))
	}
	return D(unary128(decimal128(x), logp1Ten))
}

func RSqrt[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), (*format).rSqrtDec))
	}
	return D(unary128(decimal128(x), (*format).rSqrtDec))
}

func exp2(f *format, x dec) result     { return f.expBaseDec(x, 2) }
func exp10(f *format, x dec) result    { return f.expBaseDec(x, 10) }
func expm1E(f *format, x dec) result   { return f.expm1Dec(x, 0) }
func expm1Two(f *format, x dec) result { return f.expm1Dec(x, 2) }
func expm1Ten(f *format, x dec) result { return f.expm1Dec(x, 10) }
func logp1E(f *format, x dec) result   { return f.logp1Dec(x, 0) }
func logp1Two(f *format, x dec) result { return f.logp1Dec(x, 2) }
func logp1Ten(f *format, x dec) result { return f.logp1Dec(x, 10) }

func Hypot[D Decimal](x, y D) D {
	if is64(x) {
		return D(hypot64(decimal64(x), decimal64(y)))
	}
	return D(hypot128(decimal128(x), decimal128(y)))
}

// hypot64 is hypot, whose infinity with a quiet NaN is an infinity.
func hypot64(x, y decimal64) decimal64 {
	bx, by := BID64bits(x), BID64bits(y)
	xNaN, yNaN := bid.IsNaN64(bx), bid.IsNaN64(by)
	if xNaN || yNaN {
		ux, uy := unpack64(bx), unpack64(by)
		if !bid.IsSignaling64(bx) && !bid.IsSignaling64(by) && (ux.kind == bid.KindInf || uy.kind == bid.KindInf) {
			return BID64frombits(bid.Inf64)
		}
		return BID64frombits(bid.Add64(bx, by, bid.RoundTiesToEven))
	}
	return BID64frombits(format64.hypotDec(unpack64(bx), unpack64(by)).pack64())
}

func hypot128(x, y decimal128) decimal128 {
	ux, uy := unpackDec128(x), unpackDec128(y)
	if ux.kind == bid.KindNaN || uy.kind == bid.KindNaN {
		if !isSignaling128(x) && !isSignaling128(y) && (ux.kind == bid.KindInf || uy.kind == bid.KindInf) {
			return resInf(false).decimal128()
		}
		return nanResult128(x, y)
	}
	return format128.hypotDec(ux, uy).decimal128()
}

func Powr[D Decimal](x, y D) D {
	if is64(x) {
		return D(powr64(decimal64(x), decimal64(y)))
	}
	return D(powr128(decimal128(x), decimal128(y)))
}

func powr64(x, y decimal64) decimal64 {
	bx, by := BID64bits(x), BID64bits(y)
	if bid.IsNaN64(bx) || bid.IsNaN64(by) {
		return BID64frombits(bid.Add64(bx, by, bid.RoundTiesToEven))
	}
	return BID64frombits(format64.powrDec(unpack64(bx), unpack64(by)).pack64())
}

func powr128(x, y decimal128) decimal128 {
	if isNaN128(x) || isNaN128(y) {
		return nanResult128(x, y)
	}
	return format128.powrDec(unpackDec128(x), unpackDec128(y)).decimal128()
}

// The operations of trigonometric.go, inversetrigonometric.go and
// hyperbolic.go.

func Sin[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), sinR))
	}
	return D(unary128(decimal128(x), sinR))
}

func Cos[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), cosR))
	}
	return D(unary128(decimal128(x), cosR))
}

func Tan[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), tanR))
	}
	return D(unary128(decimal128(x), tanR))
}

func SinPi[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), sinPiR))
	}
	return D(unary128(decimal128(x), sinPiR))
}

func CosPi[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), cosPiR))
	}
	return D(unary128(decimal128(x), cosPiR))
}

func TanPi[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), tanPiR))
	}
	return D(unary128(decimal128(x), tanPiR))
}

func Asin[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), asinR))
	}
	return D(unary128(decimal128(x), asinR))
}

func Acos[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), acosR))
	}
	return D(unary128(decimal128(x), acosR))
}

func Atan[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), atanR))
	}
	return D(unary128(decimal128(x), atanR))
}

func AsinPi[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), asinPiR))
	}
	return D(unary128(decimal128(x), asinPiR))
}

func AcosPi[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), acosPiR))
	}
	return D(unary128(decimal128(x), acosPiR))
}

func AtanPi[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), atanPiR))
	}
	return D(unary128(decimal128(x), atanPiR))
}

func Sinh[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), sinhR))
	}
	return D(unary128(decimal128(x), sinhR))
}

func Cosh[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), coshR))
	}
	return D(unary128(decimal128(x), coshR))
}

func Tanh[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), tanhR))
	}
	return D(unary128(decimal128(x), tanhR))
}

func Asinh[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), asinhR))
	}
	return D(unary128(decimal128(x), asinhR))
}

func Acosh[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), acoshR))
	}
	return D(unary128(decimal128(x), acoshR))
}

func Atanh[D Decimal](x D) D {
	if is64(x) {
		return D(unary64(decimal64(x), atanhR))
	}
	return D(unary128(decimal128(x), atanhR))
}

func sinR(f *format, x dec) result    { return f.trigDec(x, wideSin) }
func cosR(f *format, x dec) result    { return f.trigDec(x, wideCos) }
func tanR(f *format, x dec) result    { return f.trigDec(x, wideTan) }
func sinPiR(f *format, x dec) result  { return f.trigPiDec(x, trigSinPi) }
func cosPiR(f *format, x dec) result  { return f.trigPiDec(x, trigCosPi) }
func tanPiR(f *format, x dec) result  { return f.trigPiDec(x, trigTanPi) }
func asinR(f *format, x dec) result   { return f.asinDec(x, false, false) }
func acosR(f *format, x dec) result   { return f.asinDec(x, true, false) }
func atanR(f *format, x dec) result   { return f.atanDec(x, false) }
func asinPiR(f *format, x dec) result { return f.asinDec(x, false, true) }
func acosPiR(f *format, x dec) result { return f.asinDec(x, true, true) }
func atanPiR(f *format, x dec) result { return f.atanDec(x, true) }
func sinhR(f *format, x dec) result   { return f.hyperbolicDec(x, wideSinh) }
func coshR(f *format, x dec) result   { return f.hyperbolicDec(x, wideCosh) }
func tanhR(f *format, x dec) result   { return f.hyperbolicDec(x, wideTanh) }
func asinhR(f *format, x dec) result  { return f.hyperbolicDec(x, wideAsinh) }
func acoshR(f *format, x dec) result  { return f.hyperbolicDec(x, wideAcosh) }
func atanhR(f *format, x dec) result  { return f.hyperbolicDec(x, wideAtanh) }

func Atan2[D Decimal](y, x D) D {
	if is64(x) {
		return D(atan2Of64(decimal64(y), decimal64(x), false))
	}
	return D(atan2Of128(decimal128(y), decimal128(x), false))
}

func Atan2Pi[D Decimal](y, x D) D {
	if is64(x) {
		return D(atan2Of64(decimal64(y), decimal64(x), true))
	}
	return D(atan2Of128(decimal128(y), decimal128(x), true))
}

func atan2Of64(y, x decimal64, pi bool) decimal64 {
	by, bx := BID64bits(y), BID64bits(x)
	if bid.IsNaN64(by) || bid.IsNaN64(bx) {
		return BID64frombits(bid.Add64(by, bx, bid.RoundTiesToEven))
	}
	return BID64frombits(format64.atan2Dec(unpack64(by), unpack64(bx), pi).pack64())
}

func atan2Of128(y, x decimal128, pi bool) decimal128 {
	if isNaN128(y) || isNaN128(x) {
		return nanResult128(y, x)
	}
	return format128.atan2Dec(unpackDec128(y), unpackDec128(x), pi).decimal128()
}
