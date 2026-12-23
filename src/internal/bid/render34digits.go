// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid

import "math/bits"

// The values on the general path: a finite canonical decimal128 with a
// coefficient of nine digits or more, which is every coefficient
// RenderDecimal8Digits128 does not take. RenderDecimalGeneral128 writes
// Go's canonical form of one straight into the caller's buffer; see "Digit
// conversion" in the package documentation.

// DecimalGeneralLen128 is the room RenderDecimalGeneral128 is given: the
// longest form it writes, a sign, 34 digits, a point and "e+6111", which is
// MaxLen128.
const DecimalGeneralLen128 = 42

// generalBodyLen is the form after its sign, and generalDigitsLen the room
// for the digits before they are laid out: forty ASCII digits, and slack
// that lets an offset of six bits be a proof.
const (
	generalBodyLen   = DecimalGeneralLen128 - 1
	generalDigitsLen = 72
)

// IsDecimalGeneral128 reports whether x is finite and canonical with a
// coefficient of at least 10^8: a value RenderDecimalGeneral128 formats.
func IsDecimalGeneral128(x Uint128) bool {
	c, first := generalCoeff128(x)
	if !first {
		return false
	}
	if c.Hi == 0 {
		return c.Lo >= coeffBound8Digits
	}
	return !u128GtMaxCoeff(c)
}

// RenderDecimalGeneral128 writes the character form of x, as Append128
// gives it, to the start of buf and returns its length, for an x that
// IsDecimalGeneral128 (or UBDIsDecimalGeneral128 on UBD) accepts, given as
// its parts: the sign, 0 or 1; the exponent; and the coefficient. The
// caller decodes them from its own encoding (generalParts128 and
// generalCoeff128 for BID), so both encodings share this layout without a
// call between. For parts of any other x what it writes is unspecified. It
// writes exactly the bytes of the result, none after them, so buf may be
// the spare capacity of a buffer whose later bytes are in use.
//
// Three branches depend on the value, and operands of one kind take each
// one way: whether the coefficient fits sixteen digits, whether the form is
// exponential, and then whether the exponent has two digits. The work is in
// three parts.
//
// Digits. The coefficient is cut into five lanes of eight digits, the first
// holding at most two, and ascii8DigitsByTable converts each: the forty
// ASCII digits of the coefficient with zeros on its left, stored in d. A
// coefficient of n digits is the last n of them, so its ASCII digit i is
// d[40-n+i], and any eight consecutive ASCII digits are one load. A
// coefficient of sixteen digits or fewer is the last two lanes alone.
//
// Layout. The form is a sign, in plain notation below one a lead of "0."
// and zeros, the digits with a point after the first p of them, and in
// exponential notation an exponent: p is 1 in exponential notation, the
// count of digits before the point when it falls inside the coefficient,
// and 0, with no point, for an integer and after a lead. The count after
// the point is f.
//
// Stores. The form after its sign is laid out from the start of a view of
// buf one byte on when the sign is set. Every store of digits is a whole
// word and lies inside the result. The digits before the point are stored
// from the left, as the words of the coefficient from its start; those
// after it from the right, as the lanes themselves, which end where the
// digits end, and the eight that follow the point. A word that would cross
// an end of its part is not stored there: it goes to a scratch buffer by a
// selected address, and the bytes it would have supplied come from the last
// word stored, the final eight bytes of the digits, which holds the end of
// each part that reaches it: the last lane's ASCII digits after the point,
// and the same lane a byte further on before it. The point is stored after
// the words it overlaps.
func RenderDecimalGeneral128(buf *[DecimalGeneralLen128]byte, sign uint, exp int, c Uint128) int {
	return renderGeneral128(buf, sign, exp, c, false)
}

// RenderNonexponentialGeneral128 is RenderDecimalGeneral128 for the
// nonexponential form at full precision, strconv's 'f' with a precision of
// -1: all the digits in plain notation, with no exponent. It writes the
// form of a value whose exponent is zero or negative and whose leading
// digit's exponent is -4 or more, and returns its length; for any other
// value it writes nothing and returns 0, and the caller formats it another
// way. In the window of RenderDecimalGeneral128's plain notation the two
// forms are the same; above it, a point after the sixth digit or further
// on, only RenderNonexponentialGeneral128 writes plain notation.
func RenderNonexponentialGeneral128(buf *[DecimalGeneralLen128]byte, sign uint, exp int, c Uint128) int {
	return renderGeneral128(buf, sign, exp, c, true)
}

// DPDRenderDecimalGeneral128 is RenderDecimalGeneral128 for x given as its
// DPD encoding, without the zero mask (decimal.DPD128bits): on a target
// where decimal128 is stored as DPD (NativeDPD), strconv formats the values
// on the general path from it with no conversion to UBD. It writes the form
// of a finite x whose coefficient has nine digits or more and returns its
// length; for any other x it writes nothing and returns 0, and the caller
// formats it another way.
func DPDRenderDecimalGeneral128(buf *[DecimalGeneralLen128]byte, x Uint128) int {
	if dpdUnderNineDigits128(x) {
		return 0
	}
	return dpdRenderGeneral128(buf, x, false)
}

// DPDRenderNonexponentialGeneral128 is RenderNonexponentialGeneral128 for x
// given as its DPD encoding, as DPDRenderDecimalGeneral128 is
// RenderDecimalGeneral128: it returns 0 for what either refuses.
func DPDRenderNonexponentialGeneral128(buf *[DecimalGeneralLen128]byte, x Uint128) int {
	if dpdUnderNineDigits128(x) {
		return 0
	}
	return dpdRenderGeneral128(buf, x, true)
}

// dpdUnderNineDigits128 reports whether x is finite with a coefficient of
// eight digits or fewer: under ten digits, and the high digit of the third
// declet, the ninth, zero. It is a test of the bits and a table, before
// any DFP instruction.
func dpdUnderNineDigits128(x Uint128) bool {
	return DPDUnderTenDigits128(x) && dpd2bin[x.Lo>>20&dpdDecletMask] < 100
}

// DPDUnderTenDigits128 reports whether x is finite with a coefficient of
// nine digits or fewer: its leading digit is zero, which the combination
// field gives as 000 in its low three bits under leading bits other than
// 11, and so is every declet above the third. It is the test that sends the
// values on the 8-digit path on in strconv before it calls anything: they
// are most of what is formatted. An infinity or a NaN, with leading bits
// 11, is not under ten digits here; dpdRenderGeneral128 refuses it.
func DPDUnderTenDigits128(x Uint128) bool {
	return x.Hi&(7<<dpdCombShift|dpdTrailingMask128Hi) == 0 && x.Hi>>(dpdCombShift+3)&3 != 3 && x.Lo>>30 == 0
}

// dpdRenderGeneral128 is DPDRenderDecimalGeneral128, and
// DPDRenderNonexponentialGeneral128 when nonexponential, for an x that
// dpdUnderNineDigits128 refuses. Where decimal128 is not stored as DPD it
// converts x to UBD and formats that with renderGeneral128, which only its
// tests do. Where it is (NativeDPD), it is renderGeneral128 with the DPD
// form of the generator: it decodes the declets to BCD (DFP Decode DPD To
// BCD) and spreads the BCD digits to ASCII digits, with no division.
//
// The layout is renderGeneral128's, repeated, not shared: a call between
// the generator and the layout costs every value on the general path, and
// one function with both generators takes which one as an argument, which
// every binary caller pays (2.8% on sixteen digits on arm64) and, on
// ppc64le, a branch. The tests check that the two give the same characters.
func dpdRenderGeneral128(buf *[DecimalGeneralLen128]byte, x Uint128, nonexponential bool) int {
	be := dpdBiasedExp128(x) // negative for an infinity or a NaN
	if be < 0 {
		return 0
	}
	sign := uint(x.Hi >> 63)
	if !NativeDPD {
		u := UBDFromDPD128(x)
		return renderGeneral128(buf, sign, be-Bias128, Uint128{Hi: u.Hi & UBDCoeffMaskHi, Lo: u.Lo}, nonexponential)
	}
	exp, c := be-Bias128, x
	// allDigitsASCII: the digits of x, from its BCD.
	var d [generalDigitsLen]byte
	var n int
	var last uint64
	var wide bool
	if dpdFormatZoned {
		// The rightmost 32 digits as ASCII digits, stored by CZXT in
		// the last four lanes, the two before them from the declets,
		// and the count from ESXTR.
		dpdToAscii32Digits128((*[32]byte)(d[8:40]), c)
		n = dpdCoeffDigitLen128(c)
		wide = n > 16
		if n > 32 {
			first, _ := dpdSplitComb(c.Hi >> dpdCombShift & 0x1F)
			top := first*10 + uint64(dpd2bin[c.Hi>>36&dpdDecletMask])/100
			storeAscii8Digits(&d, 0, 0x3030_3030_3030|uint64(ascii2DigitTable[top&127])<<48)
		}
		last = load8BytesAt(&d, 32)
		goto layout
	}
	{
		// The rightmost 32 digits as BCD, sixteen to a word, and the two
		// before them: the first digit, from the combination field,
		// and the high digit of the eleventh declet. The lanes are the
		// words' halves, and ascii2DigitTable the two digits.
		bh, bl := dpdBCD128(c)
		first, _ := dpdSplitComb(c.Hi >> dpdCombShift & 0x1F)
		top := first*10 + uint64(dpd2bin[c.Hi>>36&dpdDecletMask])/100
		wide = top|bh != 0
		if !wide {
			n = (bits.Len64(bl) + 3) / 4
		} else {
			storeAscii8Digits(&d, 0, 0x3030_3030_3030|uint64(ascii2DigitTable[top&127])<<48)
			storeAscii8Digits(&d, 8, ascii8BCDDigits(uint32(bh>>32)))
			storeAscii8Digits(&d, 16, ascii8BCDDigits(uint32(bh)))
			switch {
			case first != 0:
				n = 34
			case top != 0:
				n = 33
			default:
				n = 16 + (bits.Len64(bh)+3)/4
			}
		}
		storeAscii8Digits(&d, 24, ascii8BCDDigits(uint32(bl>>32)))
		last = ascii8BCDDigits(uint32(bl))
		storeAscii8Digits(&d, 32, last)
	}

	// The layout of d, n, last and wide.
layout:
	z := uint(40 - n) // where the digits start in d
	e := exp + n - 1  // the exponent of the leading digit
	if nonexponential && (e < canonicalMinExp || exp > 0) {
		return 0
	}
	// Everything after the sign is laid out from the start of b, in which
	// an index of five bits is a proof for a word.
	buf[0] = '-' // overwritten unless the sign is set
	b := (*[generalBodyLen]byte)(buf[sign&1:])
	var scratch [generalBodyLen]byte

	if !nonexponential && (e < canonicalMinExp || e >= canonicalMaxExp || exp > 0) {
		// d.ddd…e±dd: the first digit and the point, the rest from
		// the right, and the exponent: "e", a sign and two digits or
		// more.
		f := uint(n - 1)
		s1 := 2 + f
		store2BytesAt(b, 0, uint16(d[z&63])|'.'<<8)
		// The eight characters after the first, from the two lanes
		// they lie in: each is loaded as it was stored, and so
		// forwarded from its store, where one load across both would
		// wait for them to reach the cache.
		o := z + 1
		sh := 8 * (o & 7)
		g := load8BytesAt(&d, o&^7)>>(sh&63) | load8BytesAt(&d, o&^7+8)<<1<<((63-sh)&63)
		store8BytesAt(b, 2, g)
		if wide {
			store8BytesAt(pick(b, &scratch, f >= 32), s1-32, load8BytesAt(&d, 8))
			store8BytesAt(pick(b, &scratch, f >= 24), s1-24, load8BytesAt(&d, 16))
		}
		store8BytesAt(pick(b, &scratch, f >= 16), s1-16, load8BytesAt(&d, 24))
		store8BytesAt(b, s1-8, last)
		neg := uint(e) >> intSign
		ae := (uint(e) ^ -neg) + neg
		if ae < 100 {
			// Two digits, which is every exponent a coefficient
			// meets unless its value is far from one: a pair.
			store4BytesAt(b, s1, 'e'|uint32('+'+2*neg)<<8|uint32(ascii2DigitTable[ae&127])<<16)
			return int(sign + s1 + 4)
		}
		k := 3 + (999-ae)>>intSign // its digits, three or four
		eh := ae * 5243 >> 19      // ae / 100: ae is below 43699
		sfx := uint64('e') | uint64('+'+2*neg)<<8 |
			(uint64(ascii2DigitTable[eh&127])|uint64(ascii2DigitTable[(ae-eh*100)&127])<<16)>>(8*(4-k)&63)<<16
		store4BytesAt(b, s1, uint32(sfx))
		store2BytesAt(b, s1+k, uint16(sfx>>(8*k&63)))
		return int(sign + s1 + 2 + k)
	}

	// Plain notation: exp is zero or negative and e from -4 to 5, or to
	// 33 in the nonexponential form. Each condition is a sign bit.
	below := uint(e) >> intSign             // below one: a lead
	inside := uint(exp) >> intSign &^ below // the point within the digits
	p := uint(e+1) & -inside
	lead := uint(1-e) & -below
	f := uint(n) - p
	m := uint(n) + inside // the digits and their point, which start at lead
	s1 := lead + m        // and end here
	// The final eight bytes: the lane where it lies after the point,
	// and the lane a byte on where it lies before.
	hi := ^uint64(0) << ((64 - 8*min(f, 8)) & 63)
	store8BytesAt(b, 0, 0x3030_3030_3030_2E30)
	store8BytesAt(b, lead, load8BytesAt(&d, z))
	store8BytesAt(pick(b, &scratch, m >= 16), lead+8, load8BytesAt(&d, z+8))
	if wide {
		store8BytesAt(pick(b, &scratch, m >= 24), lead+16, load8BytesAt(&d, z+16))
		// The nonexponential form puts the point as far as 33 digits in:
		// the digits before it reach here, unless the last word holds them.
		store8BytesAt(pick(b, &scratch, m >= 32), lead+24, load8BytesAt(&d, z+24))
		store8BytesAt(pick(b, &scratch, f >= 32), s1-32, load8BytesAt(&d, 8))
		store8BytesAt(pick(b, &scratch, f >= 24), s1-24, load8BytesAt(&d, 16))
	}
	// After every word stored from the left, which it overlaps.
	store8BytesAt(pick(b, &scratch, f >= 8), lead+p+inside, load8BytesAt(&d, z+p))
	store8BytesAt(pick(b, &scratch, f >= 16), s1-16, load8BytesAt(&d, 24))
	store8BytesAt(b, s1-8, last&hi|last>>8&^hi)
	pick(b, &scratch, inside != 0)[min(lead+p, generalBodyLen-1)] = '.'
	return int(sign + s1)
}

// renderGeneral128 is RenderDecimalGeneral128, and
// RenderNonexponentialGeneral128 when nonexponential.
//
// It is in two parts. The first, allDigitsASCII, generates the digits of
// the coefficient: it writes them to d as five lanes of eight ASCII digits,
// as ascii8DigitsByTable packs them, the coefficient right-aligned in the
// forty with zeros on its left, and sets n, the count of its digits; last,
// the lane d[32:40], which the layout reads from the register; and wide,
// whether the coefficient has more than sixteen digits, so that the three
// lanes before the last two hold digits (a coefficient of sixteen digits or
// fewer writes the last two lanes alone, and the layout reads no other).
// The second lays out what the first gives. dpdRenderGeneral128 has the
// same layout after a generator from DPD.
//
// The generator is written in place, not called: on arm64 a call to it cost
// the values on the general path 2 to 10% (amount11, eleven digits, 9.6%),
// and taking wide from n rather than from the coefficient 1.3% more.
func renderGeneral128(buf *[DecimalGeneralLen128]byte, sign uint, exp int, c Uint128, nonexponential bool) int {
	// allDigitsASCII: the digits of the binary coefficient c.
	const (
		e8  = 100_000_000
		e16 = e8 * e8
	)
	var d [generalDigitsLen]byte
	var l uint64
	var n int
	wide := c.Hi != 0 || c.Lo >= e16
	if !wide {
		// Sixteen digits or fewer: two lanes, and nothing reads the
		// three before them.
		l = c.Lo
		n = wordDigits(l)
	} else {
		// c = h × 10^16 + l by the division of two words by one of
		// Möller and Granlund ("Improved division by invariant
		// integers", algorithm 4): the divisor is 10^16 with its
		// leading bit moved to the top of a word, ten places, and c is
		// below 2^113, so the dividend moved as far has a high word
		// below the divisor. The candidate quotient is right or one
		// too large as the remainder compares with the fraction word,
		// which is a coin toss: that correction is a mask. The second
		// is rare.
		const (
			shift = 10
			dv    = e16 << shift
			v     = (1<<128-1)/dv - 1<<64
		)
		u1, u0 := c.Hi<<shift|c.Lo>>(64-shift), c.Lo<<shift
		q1, q0 := bits.Mul64(v, u1)
		q0, carry := bits.Add64(q0, u0, 0)
		q1 += u1 + carry + 1
		r := u0 - q1*dv
		_, lt := bits.Sub64(q0, r, 0) // 1 when r > q0
		q1 -= lt
		r += dv & -lt
		if r >= dv {
			q1++
			r -= dv
		}
		l = r >> shift
		// h, below 10^18, is two digits and two lanes.
		hq := q1 / e8
		h2 := hq / e8
		storeAscii8Digits(&d, 0, 0x3030_3030_3030|uint64(ascii2DigitTable[h2&127])<<48)
		storeAscii8Digits(&d, 8, ascii8DigitsByTable(hq-h2*e8))
		storeAscii8Digits(&d, 16, ascii8DigitsByTable(q1-hq*e8))
		n = cDigits128(c)
	}
	l1 := l / e8
	storeAscii8Digits(&d, 24, ascii8DigitsByTable(l1))
	last := ascii8DigitsByTable(l - l1*e8)
	storeAscii8Digits(&d, 32, last)

	// The layout of d, n, last and wide.
	z := uint(40 - n) // where the digits start in d
	e := exp + n - 1  // the exponent of the leading digit
	if nonexponential && (e < canonicalMinExp || exp > 0) {
		return 0
	}
	// Everything after the sign is laid out from the start of b, in which
	// an index of five bits is a proof for a word.
	buf[0] = '-' // overwritten unless the sign is set
	b := (*[generalBodyLen]byte)(buf[sign&1:])
	var scratch [generalBodyLen]byte

	if !nonexponential && (e < canonicalMinExp || e >= canonicalMaxExp || exp > 0) {
		// d.ddd…e±dd: the first digit and the point, the rest from
		// the right, and the exponent: "e", a sign and two digits or
		// more.
		f := uint(n - 1)
		s1 := 2 + f
		store2BytesAt(b, 0, uint16(d[z&63])|'.'<<8)
		// The eight characters after the first, from the two lanes
		// they lie in: each is loaded as it was stored, and so
		// forwarded from its store, where one load across both would
		// wait for them to reach the cache.
		o := z + 1
		sh := 8 * (o & 7)
		g := load8BytesAt(&d, o&^7)>>(sh&63) | load8BytesAt(&d, o&^7+8)<<1<<((63-sh)&63)
		store8BytesAt(b, 2, g)
		if wide {
			store8BytesAt(pick(b, &scratch, f >= 32), s1-32, load8BytesAt(&d, 8))
			store8BytesAt(pick(b, &scratch, f >= 24), s1-24, load8BytesAt(&d, 16))
		}
		store8BytesAt(pick(b, &scratch, f >= 16), s1-16, load8BytesAt(&d, 24))
		store8BytesAt(b, s1-8, last)
		neg := uint(e) >> intSign
		ae := (uint(e) ^ -neg) + neg
		if ae < 100 {
			// Two digits, which is every exponent a coefficient
			// meets unless its value is far from one: a pair.
			store4BytesAt(b, s1, 'e'|uint32('+'+2*neg)<<8|uint32(ascii2DigitTable[ae&127])<<16)
			return int(sign + s1 + 4)
		}
		k := 3 + (999-ae)>>intSign // its digits, three or four
		eh := ae * 5243 >> 19      // ae / 100: ae is below 43699
		sfx := uint64('e') | uint64('+'+2*neg)<<8 |
			(uint64(ascii2DigitTable[eh&127])|uint64(ascii2DigitTable[(ae-eh*100)&127])<<16)>>(8*(4-k)&63)<<16
		store4BytesAt(b, s1, uint32(sfx))
		store2BytesAt(b, s1+k, uint16(sfx>>(8*k&63)))
		return int(sign + s1 + 2 + k)
	}

	// Plain notation: exp is zero or negative and e from -4 to 5, or to
	// 33 in the nonexponential form. Each condition is a sign bit.
	below := uint(e) >> intSign             // below one: a lead
	inside := uint(exp) >> intSign &^ below // the point within the digits
	p := uint(e+1) & -inside
	lead := uint(1-e) & -below
	f := uint(n) - p
	m := uint(n) + inside // the digits and their point, which start at lead
	s1 := lead + m        // and end here
	// The final eight bytes: the lane where it lies after the point,
	// and the lane a byte on where it lies before.
	hi := ^uint64(0) << ((64 - 8*min(f, 8)) & 63)
	store8BytesAt(b, 0, 0x3030_3030_3030_2E30)
	store8BytesAt(b, lead, load8BytesAt(&d, z))
	store8BytesAt(pick(b, &scratch, m >= 16), lead+8, load8BytesAt(&d, z+8))
	if wide {
		store8BytesAt(pick(b, &scratch, m >= 24), lead+16, load8BytesAt(&d, z+16))
		// The nonexponential form puts the point as far as 33 digits in:
		// the digits before it reach here, unless the last word holds them.
		store8BytesAt(pick(b, &scratch, m >= 32), lead+24, load8BytesAt(&d, z+24))
		store8BytesAt(pick(b, &scratch, f >= 32), s1-32, load8BytesAt(&d, 8))
		store8BytesAt(pick(b, &scratch, f >= 24), s1-24, load8BytesAt(&d, 16))
	}
	// After every word stored from the left, which it overlaps.
	store8BytesAt(pick(b, &scratch, f >= 8), lead+p+inside, load8BytesAt(&d, z+p))
	store8BytesAt(pick(b, &scratch, f >= 16), s1-16, load8BytesAt(&d, 24))
	store8BytesAt(b, s1-8, last&hi|last>>8&^hi)
	pick(b, &scratch, inside != 0)[min(lead+p, generalBodyLen-1)] = '.'
	return int(sign + s1)
}

// ascii8BCDDigits returns the eight BCD digits of v, the first in the top
// nibble, as ascii8DigitsByTable packs eight digits: the first digit in the
// low byte. Each step moves the high half of every group to the low half of
// a group twice as wide and the low half to its high half, which spreads
// the nibbles to bytes in the order of the digits; '0' in every byte then
// makes them ASCII digits.
func ascii8BCDDigits(v uint32) uint64 {
	x := uint64(v>>16) | uint64(v&0xFFFF)<<32
	x = x>>8&0x0000_00FF_0000_00FF | x&0x0000_00FF_0000_00FF<<16
	x = x>>4&0x000F_000F_000F_000F | x&0x000F_000F_000F_000F<<8
	return x | 0x3030_3030_3030_3030
}

// ascii2DigitTable[p] is the two ASCII digits of p, below 100, the tens in
// the low byte: a pair as store8BytesAt stores it, for the two leading
// digits of a coefficient on the general path and for an exponent. The
// entries from 100 are never read; they make an index of seven bits a
// proof. It is a literal, not computed, so that it is data in the binary:
// the runtime prints with it before any package is initialized. TestPairTab
// recomputes it.
var ascii2DigitTable = [128]uint16{
	0x3030, 0x3130, 0x3230, 0x3330, 0x3430, 0x3530, 0x3630, 0x3730, 0x3830, 0x3930,
	0x3031, 0x3131, 0x3231, 0x3331, 0x3431, 0x3531, 0x3631, 0x3731, 0x3831, 0x3931,
	0x3032, 0x3132, 0x3232, 0x3332, 0x3432, 0x3532, 0x3632, 0x3732, 0x3832, 0x3932,
	0x3033, 0x3133, 0x3233, 0x3333, 0x3433, 0x3533, 0x3633, 0x3733, 0x3833, 0x3933,
	0x3034, 0x3134, 0x3234, 0x3334, 0x3434, 0x3534, 0x3634, 0x3734, 0x3834, 0x3934,
	0x3035, 0x3135, 0x3235, 0x3335, 0x3435, 0x3535, 0x3635, 0x3735, 0x3835, 0x3935,
	0x3036, 0x3136, 0x3236, 0x3336, 0x3436, 0x3536, 0x3636, 0x3736, 0x3836, 0x3936,
	0x3037, 0x3137, 0x3237, 0x3337, 0x3437, 0x3537, 0x3637, 0x3737, 0x3837, 0x3937,
	0x3038, 0x3138, 0x3238, 0x3338, 0x3438, 0x3538, 0x3638, 0x3738, 0x3838, 0x3938,
	0x3039, 0x3139, 0x3239, 0x3339, 0x3439, 0x3539, 0x3639, 0x3739, 0x3839, 0x3939,
}

// ascii8DigitsByTable returns the eight decimal digits of v, which is below
// 10^8, packed as ascii8DigitsBySWAR packs them: v is cut once, into its
// two halves of four digits, and each half is its four ASCII digits by
// ascii4DigitTable.
//
// The quotient is that of a 32-bit division by a constant: for v below
// 2^32, v / 10^4 = (v × 3518437209) >> 45, the multiplier the ceiling of
// 2^45 / 10^4 and the product below 2^64. The halves are below 10^4 for a v
// below 10^8, which the compiler cannot see: the two bounds checks stand,
// and are never taken. TestAscii8DigitsByTable checks every value below
// 10^8 against ascii8DigitsBySWAR, and the table against the digits of each
// index.
//
// A table of pairs of digits, 200 bytes, did this with three quotients and
// four loads; ascii4DigitTable is 40 KB and takes one quotient and two
// loads. See "Digit conversion" in the package documentation for what that
// bought and where it was measured.
func ascii8DigitsByTable(v uint64) uint64 {
	a := v * 3518437209 >> 45
	return uint64(ascii4DigitTable[a]) | uint64(ascii4DigitTable[v-a*10000])<<32
}

// load8BytesAt returns the word store8BytesAt stores at d[o:o+8].
func load8BytesAt(d *[generalDigitsLen]byte, o uint) uint64 {
	o &= 63
	return load8Bytes(d[o : o+8])
}

// load8Bytes returns the first eight bytes of b as store8Bytes stores them:
// the compiler emits one load.
func load8Bytes(b []byte) uint64 {
	_ = b[7]
	return uint64(b[0]) | uint64(b[1])<<8 | uint64(b[2])<<16 | uint64(b[3])<<24 |
		uint64(b[4])<<32 | uint64(b[5])<<40 | uint64(b[6])<<48 | uint64(b[7])<<56
}

// pick returns a if c and b otherwise: the address of a store that must
// not happen is that of a scratch buffer.
func pick(a, b *[generalBodyLen]byte, c bool) *[generalBodyLen]byte {
	if c {
		return a
	}
	return b
}

// storeAscii8Digits stores w, eight ASCII digits, at d[i:i+8].
func storeAscii8Digits(d *[generalDigitsLen]byte, i uint, w uint64) {
	i &= 63
	store8Bytes(d[i:i+8], w)
}

// store8BytesAt stores w little-endian in b[i:i+8]. The mask changes no
// index of a store inside the result, which is at most 31; it gives the
// compiler the proof of the slice, and store8Bytes one store.
func store8BytesAt(b *[generalBodyLen]byte, i uint, w uint64) {
	i &= 31
	store8Bytes(b[i:i+8], w)
}

// store4BytesAt and store2BytesAt are store8BytesAt for four bytes and two, at an
// index of at most 35 and 39: the exponent, which follows the digits.
func store4BytesAt(b *[generalBodyLen]byte, i uint, w uint32) {
	i = min(i, generalBodyLen-4)
	b[i] = byte(w)
	b[i+1] = byte(w >> 8)
	b[i+2] = byte(w >> 16)
	b[i+3] = byte(w >> 24)
}

func store2BytesAt(b *[generalBodyLen]byte, i uint, w uint16) {
	i = min(i, generalBodyLen-2)
	b[i] = byte(w)
	b[i+1] = byte(w >> 8)
}
