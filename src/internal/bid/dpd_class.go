// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid

import "math/bits"

// The non-computational operations of IEEE 754-2019 clauses 5.3.2, 5.5.1,
// 5.7.2 and 9.7 on the decimal128 DPD encoding, read from its bits as the
// UBD versions (ubd_class.go, ubd_misc.go) read UBD's. On a DPD target, where
// decimal128 is stored as DPD (native_dpd.go), they spare the conversion
// to UBD and back. Each takes the canonical encoding that every stored
// decimal128 is, and returns, bit for bit, what the UBD version gives on
// UBDFromDPD128(x), converted back with DPDFromUBD128. On ppc64le the
// compiler replaces the predicates DPDIsFinite128, DPDIsInf128,
// DPDIsNaN128, DPDIsSignaling128, DPDIsZero128, DPDIsSubnormal128,
// DPDIsNormal128 and DPDSignbit128 with DFP Test Data Class,
// DPDSameQuantum128 and dpdExpLess128 with DFP Test Exponent, dpdLess128
// and dpdEqual128 with DFP Compare Unordered, dpdQuantumFinite128 with
// DFP Extract and Insert Biased Exponent, dpdBiasedExp128 and
// dpdWithBiasedExp128 with each of those, DPDLogb128 with DFP Insert
// Biased Exponent, Reround and Extract Biased Exponent,
// DPDIsNonzeroFinite128 with DFP Test Data Class, dpdBCD128 with DFP
// Decode DPD To BCD, and dpdQuantizeExact128 with DFP Insert Biased
// Exponent and Quantize, and DPDAbsWord and DPDCopysignWord with the
// Floating-Point Move instructions (cmd/compile/internal/ssagen's dpd.go);
// their bodies here define them.
//
// A DPD high word holds the sign in bit 63, the 5-bit combination field in
// bits 62 to 58 (11110 an infinity, 11111 a NaN, with bit 57 the signaling
// bit), the exponent continuation in bits 57 to 46, and the top 46 bits of
// the trailing significand field, eleven declets, below. The only declet
// that decodes to 000 is 0x000, so a declet is zero exactly when its bits
// are, canonical or not.

// dpdIsSpecial128 reports whether the DPD high word hi is an infinity's or
// a NaN's: combination bits 62 to 59 are 1111.
func dpdIsSpecial128(hi uint64) bool { return hi>>59&0xF == 0xF }

// DPDIsFinite128 reports whether x is neither an infinity nor a NaN
// (isFinite).
func DPDIsFinite128(x Uint128) bool { return !dpdIsSpecial128(x.Hi) }

// DPDIsInf128 reports whether x is an infinity of either sign.
func DPDIsInf128(x Uint128) bool { return x.Hi>>58&0x1F == 0x1E }

// DPDSignbit128 reports whether the sign of x is negative.
func DPDSignbit128(x Uint128) bool { return x.Hi&SignMask128Hi != 0 }

// DPDIsNaN128 reports whether x is a NaN.
func DPDIsNaN128(x Uint128) bool { return x.Hi>>58&0x1F == 0x1F }

// DPDIsSignaling128 reports whether x is a signaling NaN (isSignaling).
func DPDIsSignaling128(x Uint128) bool { return x.Hi>>57&0x3F == 0x3F }

// DPDIsZero128 reports whether x is a zero of either sign (isZero): finite,
// with a leading digit 0 (the combination field's low three bits, when its
// top two are not 11) and every declet zero.
func DPDIsZero128(x Uint128) bool {
	comb := x.Hi >> dpdCombShift & 0x1F
	return comb>>3 != 3 && comb&7 == 0 && x.Hi&dpdTrailingMask128Hi|x.Lo == 0
}

// dpdExp128 returns the unbiased exponent of the finite DPD x.
func dpdExp128(x Uint128) int {
	_, top := dpdSplitComb(x.Hi >> dpdCombShift & 0x1F)
	return int(top<<12|x.Hi>>dpdExpContShift128&dpdExpContMask128) - Bias128
}

// dpdDigits128 returns the number of digits of the coefficient of the
// finite DPD x, 0 for a zero: 34 if the leading digit is not 0, and
// otherwise three for each declet below the highest non-zero one, plus that
// declet's own digits.
func dpdDigits128(x Uint128) int {
	if lead, _ := dpdSplitComb(x.Hi >> dpdCombShift & 0x1F); lead != 0 {
		return Precision128
	}
	th := x.Hi & dpdTrailingMask128Hi
	var p int // one past the highest set bit of the trailing field
	switch {
	case th != 0:
		p = 128 - bits.LeadingZeros64(th)
	case x.Lo != 0:
		p = 64 - bits.LeadingZeros64(x.Lo)
	default:
		return 0
	}
	k := (p - 1) / 10 // the highest non-zero declet
	d := uint64(dpd2bin[u128Shr(Uint128{Hi: th, Lo: x.Lo}, uint(10*k)).Lo&dpdDecletMask])
	n := 3*k + 1
	if d >= 10 {
		n++
	}
	if d >= 100 {
		n++
	}
	return n
}

// DPDIsSubnormal128 reports whether x is finite, non-zero and below the
// smallest normal magnitude 10^Emin128 (isSubnormal): its most significant
// digit, at exponent Q(x) + digits - 1, is below Emin128. Only an exponent
// below Emin128 can give that, so the digits are counted only then.
func DPDIsSubnormal128(x Uint128) bool {
	if dpdIsSpecial128(x.Hi) {
		return false
	}
	e := dpdExp128(x)
	if e >= Emin128 {
		return false
	}
	n := dpdDigits128(x)
	return n != 0 && e+n-1 < Emin128
}

// DPDIsNormal128 reports whether x is finite, non-zero and not subnormal
// (isNormal).
func DPDIsNormal128(x Uint128) bool {
	if dpdIsSpecial128(x.Hi) || DPDIsZero128(x) {
		return false
	}
	e := dpdExp128(x)
	return e >= Emin128 || e+dpdDigits128(x)-1 >= Emin128
}

// DPDClass128 returns the class of x (class), one of the Class constants.
// The classes are tested commonest first, so that a normal x takes one DFP
// test on ppc64le and a zero two.
func DPDClass128(x Uint128) int {
	neg := x.Hi&SignMask128Hi != 0
	switch {
	case DPDIsNormal128(x):
		return signedClass(neg, ClassPositiveNormal, ClassNegativeNormal)
	case DPDIsZero128(x):
		return signedClass(neg, ClassPositiveZero, ClassNegativeZero)
	case DPDIsSignaling128(x):
		return ClassSignalingNaN
	case DPDIsNaN128(x):
		return ClassQuietNaN
	case dpdIsSpecial128(x.Hi):
		return signedClass(neg, ClassPositiveInfinity, ClassNegativeInfinity)
	}
	return signedClass(neg, ClassPositiveSubnormal, ClassNegativeSubnormal)
}

// DPDSameQuantum128 reports whether x and y have the same quantum
// (sameQuantum): both finite with one exponent, both infinities, or both
// NaNs.
func DPDSameQuantum128(x, y Uint128) bool {
	if dpdIsSpecial128(x.Hi) || dpdIsSpecial128(y.Hi) {
		return x.Hi>>58&0x1F == y.Hi>>58&0x1F
	}
	return dpdExp128(x) == dpdExp128(y)
}

// DPDQuantum128 returns the quantum of x (quantum): 1 × 10^Q(x) for a
// finite x, +∞ for an infinity, and a NaN made quiet.
func DPDQuantum128(x Uint128) Uint128 {
	switch {
	case DPDIsNaN128(x):
		return Uint128{Hi: x.Hi &^ SignalingBit128Hi, Lo: x.Lo}
	case dpdIsSpecial128(x.Hi):
		return Uint128{Hi: Inf128Hi}
	}
	return dpdQuantumFinite128(x)
}

// dpdQuantumFinite128 returns 1 × 10^Q(x) for the finite x: the exponent's
// two leading bits with a leading digit 0, the continuation, and the
// declet 001.
func dpdQuantumFinite128(x Uint128) Uint128 {
	_, top := dpdSplitComb(x.Hi >> dpdCombShift & 0x1F)
	return Uint128{Hi: dpdComb(0, top)<<dpdCombShift | x.Hi&(dpdExpContMask128<<dpdExpContShift128), Lo: 1}
}

// dpdExpZero128 is the high word of the DPD +0E+0, and so of every
// non-negative coefficient below 10^33 at exponent 0.
const dpdExpZero128 = DPDZero128Hi

// DPDPayload128 returns the payload of the NaN x (getPayload) as a finite
// value with exponent 0, or -1 if x is not a NaN. A canonical NaN's payload
// is its trailing significand field, which is the trailing field of the
// payload at exponent 0, whose leading digit is 0.
func DPDPayload128(x Uint128) Uint128 {
	if !DPDIsNaN128(x) {
		return Uint128{Hi: SignMask128Hi | dpdExpZero128, Lo: 1}
	}
	return dpdPayloadValue128(x)
}

// dpdPayloadValue128 returns the payload of the canonical NaN x as a
// finite value: x's trailing significand field at exponent 0.
func dpdPayloadValue128(x Uint128) Uint128 {
	return Uint128{Hi: dpdExpZero128 | x.Hi&dpdTrailingMask128Hi, Lo: x.Lo}
}

// DPDNaNWithPayload128 returns the positive NaN (signaling if signaling is
// set) whose payload is the value of p, an integer in [0, 10^33) at any
// exponent, or +0 for any other p (setPayload, setPayloadSignaling). A zero
// p of either sign and any exponent and a positive p at exponent 0 with a
// leading digit 0 are read from the bits; any other p takes the UBD route.
func DPDNaNWithPayload128(p Uint128, signaling bool) Uint128 {
	hi := NaN128Hi
	if signaling {
		hi = SNaN128Hi
	}
	switch {
	case DPDIsZero128(p):
		return Uint128{Hi: hi}
	case p.Hi&^dpdTrailingMask128Hi == dpdExpZero128:
		return Uint128{Hi: hi | p.Hi&dpdTrailingMask128Hi, Lo: p.Lo}
	}
	u := UBDFromDPD128(p)
	r := UBDNaNWithPayload128(UBD128{Lo: u.Lo, Hi: u.Hi}, signaling)
	return DPDFromUBD128(Uint128{Hi: r.Hi, Lo: r.Lo})
}

// dpdUBD returns the UBD encoding of the DPD x.
func dpdUBD(x Uint128) UBD128 {
	u := UBDFromDPD128(x)
	return UBD128{Lo: u.Lo, Hi: u.Hi}
}

// dpdLess128 reports whether the value of x is less than the value of y,
// neither a NaN.
func dpdLess128(x, y Uint128) bool { return UBDLess128(dpdUBD(x), dpdUBD(y)) }

// dpdEqual128 reports whether x and y have the same value, neither a NaN.
func dpdEqual128(x, y Uint128) bool { return UBDEqual128(dpdUBD(x), dpdUBD(y)) }

// dpdExpLess128 reports whether x and y are finite and the exponent of x
// is less than the exponent of y.
func dpdExpLess128(x, y Uint128) bool {
	return !dpdIsSpecial128(x.Hi) && !dpdIsSpecial128(y.Hi) && dpdExp128(x) < dpdExp128(y)
}

// DPDTotalCompare128 returns -1, 0 or +1 as x precedes, is, or follows y in
// the total order of IEEE 754-2019 clause 5.10, as UBDTotalCompare128 does:
// the sign first, then the magnitude, reversed for a negative sign.
func DPDTotalCompare128(x, y Uint128) int {
	xneg, yneg := DPDSignbit128(x), DPDSignbit128(y)
	if xneg != yneg {
		if xneg {
			return -1
		}
		return 1
	}
	c := dpdTotalCompareMag128(x, y)
	if xneg {
		return -c
	}
	return c
}

// DPDTotalOrder128 is totalOrder: whether x precedes or is y in the total
// order.
func DPDTotalOrder128(x, y Uint128) bool { return DPDTotalCompare128(x, y) <= 0 }

// DPDTotalCompareMag128 is DPDTotalCompare128 on the magnitudes of x and y.
func DPDTotalCompareMag128(x, y Uint128) int { return dpdTotalCompareMag128(x, y) }

// DPDTotalOrderMag128 is totalOrderMag: totalOrder(abs(x), abs(y)).
func DPDTotalOrderMag128(x, y Uint128) bool { return dpdTotalCompareMag128(x, y) <= 0 }

// dpdTotalCompareMag128 orders the magnitudes of x and y as
// ubdTotalCompareMag128 does: two numbers by value, then members of one
// cohort by exponent, the smaller first, and an infinity is the infinity;
// every number before every NaN; signaling NaNs before quiet ones; and two
// NaNs of one kind by payload, compared as the finite values with those
// coefficients at exponent 0.
func dpdTotalCompareMag128(x, y Uint128) int {
	x.Hi &^= SignMask128Hi
	y.Hi &^= SignMask128Hi
	if xn, yn := DPDIsNaN128(x), DPDIsNaN128(y); xn || yn {
		switch {
		case !yn:
			return 1
		case !xn:
			return -1
		}
		if xs, ys := DPDIsSignaling128(x), DPDIsSignaling128(y); xs != ys {
			if xs {
				return -1
			}
			return 1
		}
		x, y = dpdPayloadValue128(x), dpdPayloadValue128(y)
		switch {
		case dpdLess128(x, y):
			return -1
		case dpdEqual128(x, y):
			return 0
		}
		return 1
	}
	switch {
	case dpdLess128(x, y):
		return -1
	case !dpdEqual128(x, y):
		return 1
	case dpdExpLess128(x, y):
		return -1
	case DPDSameQuantum128(x, y):
		return 0
	}
	return 1
}

// maxBiasedExp128 is the largest biased exponent of a decimal128.
const maxBiasedExp128 = MaxExp128 + Bias128

// DPDIsNonzeroFinite128 reports whether x is finite and not a zero: normal
// or subnormal.
func DPDIsNonzeroFinite128(x Uint128) bool { return !dpdIsSpecial128(x.Hi) && !DPDIsZero128(x) }

// dpdBiasedExp128 returns what DFP Extract Biased Exponent Quad gives for
// x: the biased exponent of a finite x, -1 for an infinity, -2 for a quiet
// NaN and -3 for a signaling NaN (Power ISA v3.1C, Book I, section 5.6.6).
func dpdBiasedExp128(x Uint128) int {
	switch x.Hi >> dpdCombShift & 0x1F {
	case 0x1E:
		return -1
	case 0x1F:
		if x.Hi&SignalingBit128Hi != 0 {
			return -3
		}
		return -2
	}
	return dpdExp128(x) + Bias128
}

// dpdWithBiasedExp128 returns the finite x with the biased exponent e,
// 0 <= e <= maxBiasedExp128: its sign and coefficient at another exponent,
// as DFP Insert Biased Exponent Quad gives it.
func dpdWithBiasedExp128(x Uint128, e int) Uint128 {
	lead, _ := dpdSplitComb(x.Hi >> dpdCombShift & 0x1F)
	hi := x.Hi&(SignMask128Hi|dpdTrailingMask128Hi) | dpdComb(lead, uint64(e)>>12)<<dpdCombShift |
		uint64(e)&dpdExpContMask128<<dpdExpContShift128
	return Uint128{Hi: hi, Lo: x.Lo}
}

// dpdFromInt64Exp128 returns the decimal128 DPD encoding of c×10^(e-Bias128),
// 0 <= e <= maxBiasedExp128, with coefficient |c|: what DFP Convert From
// Fixed Quad and Insert Biased Exponent Quad give (DCFFIXQ and DIEXQ on
// ppc64le, CXGTR and IEXTR on s390x), as which the compiler lowers it.
func dpdFromInt64Exp128(c int64, e int) Uint128 {
	var sign uint64
	m := uint64(c)
	if c < 0 {
		sign, m = UBDSignHi, -m
	}
	return dpdWithBiasedExp128(DPDFromUBD128(Uint128{Hi: sign, Lo: m}), e)
}

// DPDLogb128 returns the exponent of the most significant digit of the
// finite non-zero x, the integer part of log10(|x|) (logB, IEEE 754-2019
// clause 5.3.3): Q(x) plus the number of digits of its coefficient, less
// one. On ppc64le it is the sequence of the ISA's programming note on DFP
// Reround: the coefficient is moved to a fixed exponent, rerounded to one
// digit toward zero, and the exponent of that is the digit count's.
func DPDLogb128(x Uint128) int { return dpdExp128(x) + dpdDigits128(x) - 1 }

// DPDScaleB128 returns x × 10^n with the exponent Q(x) + n, exactly, and
// true, when x is finite and that exponent is one of decimal128's
// (scaleB, IEEE 754-2019 clause 5.3.3, without rounding); otherwise it
// returns false, and the result needs the general scaleB.
func DPDScaleB128(x Uint128, n int) (Uint128, bool) {
	e := dpdBiasedExp128(x)
	if e < 0 || n < -maxBiasedExp128 || n > maxBiasedExp128 {
		return x, false
	}
	if e += n; e < 0 || e > maxBiasedExp128 {
		return x, false
	}
	return dpdWithBiasedExp128(x, e), true
}

// dpdBCD128 returns the rightmost 32 digits of the coefficient of the
// finite x as an unsigned BCD number, sixteen digits to a word, as DFP
// Decode DPD To BCD Quad with SP 0 gives them (Power ISA v3.1C, Book I,
// section 5.6.6): all ten low declets and the two low digits of the
// eleventh. The leading digit and the eleventh declet's high digit are
// not in it.
func dpdBCD128(x Uint128) (hi, lo uint64) {
	t := Uint128{Hi: x.Hi & dpdTrailingMask128Hi, Lo: x.Lo}
	for k := range 11 {
		d := uint64(dpd2bin[u128Shr(t, uint(10*k)).Lo&dpdDecletMask])
		for j := range 3 {
			n := 3*k + j // the digit's place, 0 for the units
			v := d % 10
			d /= 10
			switch {
			case n < 16:
				lo |= v << (4 * n)
			case n < 32:
				hi |= v << (4 * (n - 16))
			}
		}
	}
	return hi, lo
}

// dpdToAscii32Digits128 stores the rightmost 32 digits of the coefficient
// of the finite x as ASCII digits in z, the first in z[0], as CONVERT TO
// ZONED (CZXT) stores them with the zone control set (zone 0011) and no
// sign (Principles of Operation, SA22-7832-14, page 20-36), as which the
// compiler lowers it on s390x; elsewhere only the tests call it. The
// leading digit and the eleventh declet's high digit are not in it; when
// either is not zero CZXT ends with condition code 3, and a program
// interruption for decimal overflow if the PSW program mask enables it,
// which Go never does.
func dpdToAscii32Digits128(z *[32]byte, x Uint128) {
	hi, lo := dpdBCD128(x)
	store8Bytes(z[0:8], ascii8BCDDigits(uint32(hi>>32)))
	store8Bytes(z[8:16], ascii8BCDDigits(uint32(hi)))
	store8Bytes(z[16:24], ascii8BCDDigits(uint32(lo>>32)))
	store8Bytes(z[24:32], ascii8BCDDigits(uint32(lo)))
}

// dpdCoeffDigitLen128 returns the number of digits of the coefficient of
// the finite x, 0 for a zero coefficient, as EXTRACT SIGNIFICANCE (ESXTR)
// gives it, as which the compiler lowers it on s390x; elsewhere only the
// tests call it.
func dpdCoeffDigitLen128(x Uint128) int {
	first, _ := dpdSplitComb(x.Hi >> dpdCombShift & 0x1F)
	hi, lo := dpdBCD128(x)
	switch {
	case first != 0:
		return 34
	case dpd2bin[x.Hi>>36&dpdDecletMask] >= 100:
		return 33
	case hi != 0:
		return 16 + (bits.Len64(hi)+3)/4
	}
	return (bits.Len64(lo) + 3) / 4
}

// DPDUnpackDigits128 is UBDUnpackDigits128 for the DPD encoding x: for a
// finite x, the digits of its coefficient as ASCII digits, right-aligned in
// buf with no leading zeros, their number (zero for a zero coefficient) and
// the exponent. They come from the BCD of its declets (dpdBCD128, DFP
// Decode DPD To BCD Quad on ppc64le), with no conversion to UBD.
func DPDUnpackDigits128(buf *[Precision128]byte, x Uint128) (kind Kind, neg bool, n, exp int) {
	neg = x.Hi>>63 != 0
	be := dpdBiasedExp128(x) // negative for an infinity or a NaN
	if be < 0 {
		if DPDIsNaN128(x) {
			return KindNaN, neg, 0, 0
		}
		return KindInf, neg, 0, 0
	}
	if dpdFormatZoned {
		// The rightmost 32 digits as ASCII digits, stored by CZXT, the
		// two before them from the declets, and the count from ESXTR.
		n = dpdCoeffDigitLen128(x)
		dpdToAscii32Digits128((*[32]byte)(buf[2:]), x)
		if n > 32 {
			first, _ := dpdSplitComb(x.Hi >> dpdCombShift & 0x1F)
			buf[0] = byte('0' + first)
			buf[1] = byte('0' + dpd2bin[x.Hi>>36&dpdDecletMask]/100)
		}
		return KindFinite, neg, n, be - Bias128
	}
	// The rightmost 32 digits as BCD, sixteen to a word, and the two
	// before them: the first digit, from the combination field, and the
	// high digit of the eleventh declet.
	bh, bl := dpdBCD128(x)
	first, _ := dpdSplitComb(x.Hi >> dpdCombShift & 0x1F)
	h := uint64(dpd2bin[x.Hi>>36&dpdDecletMask]) / 100
	switch {
	case first != 0:
		n = 34
	case h != 0:
		n = 33
	case bh != 0:
		n = 16 + (bits.Len64(bh)+3)/4
	default:
		n = (bits.Len64(bl) + 3) / 4
	}
	if n > 16 {
		buf[0] = byte('0' + first)
		buf[1] = byte('0' + h)
		store8Bytes(buf[2:10], ascii8BCDDigits(uint32(bh>>32)))
		store8Bytes(buf[10:18], ascii8BCDDigits(uint32(bh)))
	}
	store8Bytes(buf[18:26], ascii8BCDDigits(uint32(bl>>32)))
	store8Bytes(buf[26:34], ascii8BCDDigits(uint32(bl)))
	return KindFinite, neg, n, be - Bias128
}

// DPDAppendSci128 is UBDAppendSci128 for the DPD encoding x: x appended in
// the to-scientific-string form of the General Decimal Arithmetic
// specification, the finite forms those of C23's %DDA. The digits come
// from the encoding with no conversion to UBD: a value on the 8-digit path
// from the BCD of DFP Decode DPD To BCD, laid out in registers, and the
// others from DPDUnpackDigits128 (CZXT on s390x). An infinity or a NaN is
// converted to UBD and named as UBDAppendSci128 names it.
func DPDAppendSci128(dst []byte, x Uint128) []byte {
	if i := len(dst); cap(dst)-i >= Decimal8DigitsLen128 && DPDUnderTenDigits128(x) {
		// The 8-digit path has the same plain notation in both forms.
		if sign, frac, c, ok := DPDDecimal8DigitsParts128(x, false); ok {
			return dst[:i+DPDRenderDecimal8Digits128((*[Decimal8DigitsLen128]byte)(dst[i:i+Decimal8DigitsLen128]), sign, frac, c)]
		}
	}
	var digs [Precision128]byte
	kind, neg, n, exp := DPDUnpackDigits128(&digs, x)
	if kind != KindFinite {
		u := UBDFromDPD128(x)
		return ubdAppendRest128(dst, UBD128{Lo: u.Lo, Hi: u.Hi}, true)
	}
	if n == 0 {
		digs[Precision128-1], n = '0', 1
	}
	return appendSciDecimal(dst, neg, digs[Precision128-n:], exp)
}

// dpdQuantizeExact128 returns the finite x at the biased exponent e, at
// least its own, when x's coefficient ends in at least that many zeros: the
// same value, exactly, as DFP Quantize Quad gives it against 1 at the
// exponent e.
func dpdQuantizeExact128(x Uint128, e int) Uint128 {
	y := dpdUBD(dpdWithBiasedExp128(Uint128{Hi: dpdExpZero128, Lo: 1}, e))
	r := UBDQuantizeMode128(dpdUBD(x), y, RoundTiesToEven)
	return DPDFromUBD128(Uint128{Hi: r.Hi, Lo: r.Lo})
}

// DPDReduce128 returns x with its trailing zeros removed, as
// UBDReduce128 does, and true, for a finite x: a zero at the exponent 0
// with its sign, and any other x at the largest exponent, up to
// MaxExp128, that keeps its value. The trailing zeros are counted in the
// BCD of the coefficient's rightmost 32 digits; when those are all zero,
// and for an infinity or a NaN, it returns false, and the result needs
// UBDReduce128.
func DPDReduce128(x Uint128) (Uint128, bool) {
	if !DPDIsNonzeroFinite128(x) {
		if DPDIsZero128(x) {
			return dpdWithBiasedExp128(x, Bias128), true
		}
		return x, false
	}
	hi, lo := dpdBCD128(x)
	var tz int
	switch {
	case lo != 0:
		tz = bits.TrailingZeros64(lo) / 4
	case hi != 0:
		tz = 16 + bits.TrailingZeros64(hi)/4
	default:
		return x, false
	}
	e := dpdBiasedExp128(x)
	if t := min(e+tz, maxBiasedExp128); t != e {
		return dpdQuantizeExact128(x, t), true
	}
	return x, true
}

// DPDAbsWord returns the word w of a DPD decimal that holds its sign (a
// decimal64, or a decimal128's high word), in DPD or in the memory form,
// which share the sign bit, with the sign cleared (abs).
func DPDAbsWord(w uint64) uint64 { return w &^ SignMask64 }

// DPDCopysignWord returns the sign word w of a DPD decimal with the sign
// of the sign word sign (copySign).
func DPDCopysignWord(w, sign uint64) uint64 { return w&^SignMask64 | sign&SignMask64 }
