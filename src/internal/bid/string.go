// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid

import "math/bits"

// Conversion between decimal values and character sequences
// (IEEE 754-2019 clause 5.4.2 and 5.12, convertFromDecimalCharacter and
// convertToDecimalCharacter). Two character forms are written, and Parse
// reads both:
//
//   - Go's canonical form (Append64, Append128), which println, fmt's %v
//     and strconv's 'g' at precision -1 write, and which follows the
//     shortest form of a float64 there: plain notation unless the exponent
//     of the leading digit is below -4 or at least 6, exponential notation
//     with a lowercase "e" and at least two exponent digits ("1.5e+06",
//     "1.2e-07"), and "NaN", "+Inf" and "-Inf". The one difference from a
//     float is the quantum: every coefficient digit is written, and a
//     quantum above the units digit, which plain notation cannot show,
//     forces exponential notation (1e+02 is not 100).
//   - The to-scientific-string form of the General Decimal Arithmetic
//     specification (AppendSci64, AppendSci128), which the standard
//     adopts and in which the published conformance suites are written;
//     it is defined in "Values, cohorts and the character form" in the
//     package documentation. It differs in its thresholds (-6, and none
//     above), its uppercase "E" with no exponent padding ("1E+2"),
//     "Infinity", and a NaN's sign, "sNaN" and payload ("-sNaN42").
//
// The exponent and Status rules of Parse are in "Character conversions".
// Both forms preserve the quantum, so a string converts back to the same
// bit pattern.

// MaxLen64 and MaxLen128 bound the number of bytes Append64 and Append128
// write. The longest forms are the plain notation of a full-precision
// coefficient with the smallest adjusted exponent that avoids exponential
// notation, "-0.00000ddd…d" (a sign, "0.", five zeros and Precision
// digits), and the exponential notation "-d.ddd…dE-dddd" (a sign,
// Precision digits, a point, "E", a sign and the exponent digits), which
// is never longer.
const (
	MaxLen64  = 1 + len("0.") + 5 + Precision64
	MaxLen128 = 1 + len("0.") + 5 + Precision128
)

// Append64 appends Go's canonical form of x to dst and returns the
// extended buffer (IEEE 754-2019 clause 5.12, convertToDecimalCharacter).
// It does not allocate when dst has MaxLen64 bytes of spare capacity. The
// output is exactly what Parse64 reads back to the canonical encoding of x.
func Append64(dst []byte, x uint64) []byte {
	// A coefficient of nine digits or more is formatted as the decimal128
	// with the same sign, coefficient and exponent, which has the same
	// form. Those of eight digits or fewer stay with the digit loop of
	// append64: this width has no 8-digit path of its own.
	if _, c, _, ok := unpackWordCanon64(x); ok && c >= coeffBound8Digits {
		w := Widen(x)
		c, _ := generalCoeff128(w)
		sign, exp := generalParts128(w)
		if i := len(dst); cap(dst)-i >= DecimalGeneralLen128 {
			return dst[:i+RenderDecimalGeneral128((*[DecimalGeneralLen128]byte)(dst[i:i+DecimalGeneralLen128]), sign, exp, c)]
		}
		var buf [DecimalGeneralLen128]byte
		return append(dst, buf[:RenderDecimalGeneral128(&buf, sign, exp, c)]...)
	}
	return append64(dst, x, false)
}

// Append128 is Append64 for decimal128; it needs MaxLen128 bytes of spare
// capacity to avoid allocating.
func Append128(dst []byte, x Uint128) []byte {
	return UBDAppend128(dst, toUBD(x))
}

// UnpackDigits128 is UnpackDigits64 for decimal128.
func UnpackDigits128(buf *[Precision128]byte, x Uint128) (kind Kind, neg bool, n, exp int) {
	return UBDUnpackDigits128(buf, toUBD(x))
}

// AppendSci64 is Append64 for the to-scientific-string form of the General
// Decimal Arithmetic specification, in which the published conformance
// suites are written.
func AppendSci64(dst []byte, x uint64) []byte {
	return append64(dst, x, true)
}

// AppendSci128 is AppendSci64 for decimal128. The values on the 8-digit
// path have the same plain notation in both forms.
func AppendSci128(dst []byte, x Uint128) []byte {
	return ubdAppendSci128(dst, toUBD(x))
}

// The values on the 8-digit path, which dominate formatting (money and
// quantities): a coefficient below coeffBound8Digits, of at most eight
// digits, which ascii8DigitsByTable converts as one word, at an exponent
// from minExp8Digits to 0, and a magnitude below 10^canonicalMaxExp. Their
// character form is plain notation in both forms ("Values, cohorts and the
// character form"): the digits, with a point inside them or after a leading
// "0." and zeros. The magnitude bound excludes only coefficients of seven
// and eight digits at an exponent of -1 or 0, which the canonical form
// writes in exponential notation (1.2345678e+07); every coefficient below
// coeffBound8Digits with two places or more after the point is below it.
const (
	coeffBound8Digits = 100_000_000
	minExp8Digits     = -4

	// Decimal8DigitsLen128 is the room RenderDecimal8Digits128 is given.
	// The longest canonical form it writes has ten bytes, a sign, eight
	// digits and a point; the longest nonexponential form sixteen, a sign,
	// "0." and thirteen digits.
	Decimal8DigitsLen128 = 16
)

// IsDecimal8Digits128 reports whether x is finite with a coefficient below
// 10^8, an exponent from -4 to 0 and a magnitude below 10^6: a value
// RenderDecimal8Digits128 formats. Its leading digit is then at an exponent
// from -4 to 5, so both character forms write it in plain notation.
func IsDecimal8Digits128(x Uint128) bool {
	k := exp8Digits128(x)
	return k <= -minExp8Digits && x.Lo < coeffLimit8Digits[k]
}

// IsNonexponential8Digits128 reports whether x is finite with a coefficient
// below 10^8 and an exponent from -13 to 0, of any magnitude: a value
// RenderDecimal8Digits128 formats in the nonexponential form ('f' at full
// precision), which writes plain notation where the canonical form is
// exponential, at a magnitude of 10^6 or more or below 10^-4. It accepts
// what IsDecimal8Digits128 does, and besides coefficients of seven and
// eight digits at an exponent of -1 or 0, and every coefficient at five to
// thirteen places: every such form that fits Decimal8DigitsLen128 with its
// sign.
func IsNonexponential8Digits128(x Uint128) bool {
	return expNonexponential8Digits128(x) <= -minExpNonexponential8Digits && x.Lo < coeffBound8Digits
}

// minExpNonexponential8Digits is the least exponent of a value on the
// 8-digit path in the nonexponential form: thirteen places, whose form
// below one, "0." and thirteen digits, is fifteen bytes,
// Decimal8DigitsLen128 with a sign.
const minExpNonexponential8Digits = -13

// coeffLimit8Digits[k] bounds the coefficient of a value on the 8-digit
// path at the exponent minExp8Digits + k: coeffBound8Digits, or less where
// the lower bound is 10^canonicalMaxExp, 10^(canonicalMaxExp -
// minExp8Digits - k).
var coeffLimit8Digits = [1 - minExp8Digits]uint64{coeffBound8Digits, coeffBound8Digits, coeffBound8Digits, 10_000_000, 1_000_000}

// RenderDecimal8Digits128 writes the character form of x, as Append128
// gives it, to the start of buf and returns its length, for an x that
// IsDecimal8Digits128 (or UBDIsDecimal8Digits128 on UBD) accepts, given as
// its parts: the sign, 0 or 1; the places after the point, minus the
// exponent, 0 to 4 (to 7 for the nonexponential form;
// AsciiNonexponential8Digits128 lays out 8 to 13); and the coefficient. The
// caller decodes them from its own encoding (decimal8DigitsParts128 for
// BID), so both encodings share this layout without a call between. For
// parts of any other x what it writes is unspecified. It writes exactly the
// bytes of the result, none after them, so buf may be the spare capacity of
// a buffer whose later bytes are in use.
//
// Every notation that keeps all the digits of the coefficient and does not
// ask for an exponent agrees on the form of these values, so strconv calls
// this for its canonical and its nonexponential forms. For the
// nonexponential form it also takes the values IsNonexponential8Digits128
// (UBDIsNonexponential8Digits128) adds, which it writes in plain notation,
// as that form does, to seven places: every digit shown lies within the
// word ascii8DigitsByTable gives. The caller takes the values at eight
// places or more to AsciiNonexponential8Digits128.
//
// The digits are laid out in a register, and no branch depends on the
// value. ascii8DigitsByTable gives all eight digits, zeros on the left,
// with the last in the top byte of a word. The tail of the output, its last
// eight bytes right-aligned, is the word with the digits before the point
// moved down a byte to open its place; the head, its first bytes
// left-aligned, is the word shifted down past the digits not shown, with
// the digits after the point moved up a byte. A value without a point moves
// nothing: the distance is the count of points, 0 or 1. The stores write
// exactly the bytes of the result: three single bytes at the start, the
// middle and the end cover every length up to three, and three words of
// four bytes at the same places every length from four to nine. Both sets
// are always stored; a result too short for words sends them to a scratch
// buffer instead, by a selected address. The masks on the offsets change no
// value; they bound each store for the compiler, which then needs no check.
// See "Digit conversion" in the package documentation.
func RenderDecimal8Digits128(buf *[Decimal8DigitsLen128]byte, sign, frac uint, c uint64) int {
	return renderDecimal8Digits128(buf, sign, frac, c, false)
}

// DPDRenderDecimal8Digits128 is RenderDecimal8Digits128 for the parts
// DPDDecimal8DigitsParts128 gives, whose coefficient is BCD where
// decimal128 is stored as DPD (NativeDPD).
func DPDRenderDecimal8Digits128(buf *[Decimal8DigitsLen128]byte, sign, frac uint, c uint64) int {
	return renderDecimal8Digits128(buf, sign, frac, c, true)
}

// renderDecimal8Digits128 is RenderDecimal8Digits128, and
// DPDRenderDecimal8Digits128 when isDPD.
func renderDecimal8Digits128(buf *[Decimal8DigitsLen128]byte, sign, frac uint, c uint64, isDPD bool) int {
	var w uint64
	var n uint
	if NativeDPD && isDPD {
		w, n = ascii8BCDDigits(uint32(c)), ascii8BCDDigitRenderWidth(uint32(c))
	} else {
		w, n = ascii8Digits(c), ascii8DigitRenderWidth(c)
	}
	// Digits shown: the significant ones, and zeros up to the units place
	// when the point is to the left of them (0.05, 0.00).
	shown := max(n, frac+1)
	dot := (frac + 7) >> 3 // points in the output: 1 if frac is not zero
	total := shown + dot
	pt := uint64('.') * uint64(dot)

	// Tail: the fraction digits stay in the top bytes, the point goes
	// below them, the digits before it move down.
	m := ^uint64(0) >> (8 * frac & 63) // the bytes of the digits before the point
	tail := w&^m | w&m>>(8*dot&63) | pt<<(8*(7-frac)&63)

	// Head: the shown digits from the bottom byte, the point after the
	// first shown-frac of them, the rest moved up.
	hw := w >> (8 * (8 - shown) & 63)
	before := shown - frac
	lm := ^uint64(0) >> ((64 - 8*before) & 63)
	head := hw&lm | hw&^lm<<8 | pt<<(8*before&63)

	buf[0] = '-' // overwritten by the first digit unless the sign is set
	half := total / 2
	buf[sign] = byte(head)
	buf[(sign+half)&7] = byte(head >> (8 * half & 63))
	buf[(sign+total-1)&15] = byte(tail >> 56)
	var scratch [Decimal8DigitsLen128]byte
	q := buf
	if total < 4 {
		q = &scratch
	}
	t := (total - 4) & 7
	store4Bytes(q, sign, uint32(head))
	store4Bytes(q, sign+t/2, uint32(head>>(8*(t/2))))
	store4Bytes(q, sign+t, uint32(tail>>32))
	return int(sign + total)
}

// AsciiNonexponential8Digits128 is AsciiDecimal8Digits128 for the
// nonexponential form of a value on the 8-digit path at frac places from 8
// to 13, which IsNonexponential8Digits128 accepts and
// AsciiDecimal8Digits128 and RenderDecimal8Digits128 do not lay out: the
// value is below one, and the form, ten to fifteen bytes after the sign, is
// "0.", frac-8 zeros and the eight digits of c (zeros on the left). The
// tail, its last eight bytes, is those digits; the head, its first eight,
// is the lead with the first digits after it. Its stores are '-' at 0
// (overwritten by the first digit unless the sign is set), the head at sign
// and the tail at sign+total-8, which overlap and cover every such length.
func AsciiNonexponential8Digits128(frac uint, c uint64) (head, tail uint64, total uint) {
	w := ascii8Digits(c)
	lead := (frac - 6) & 7 // "0." and the zeros, 2 to 7 bytes
	head = 0x3030_3030_3030_2E30&(1<<(8*lead)-1) | w<<(8*lead)
	return head, w, frac + 2
}

// DPDAsciiNonexponential8Digits128 is AsciiNonexponential8Digits128 for the
// parts DPDDecimal8DigitsParts128 gives, with the BCD generator: its own
// body, not a call of one function by both, so that each stays within the
// inlining budget.
func DPDAsciiNonexponential8Digits128(frac uint, c uint64) (head, tail uint64, total uint) {
	var w uint64
	if NativeDPD {
		w = ascii8BCDDigits(uint32(c))
	} else {
		w = ascii8Digits(c)
	}
	lead := (frac - 6) & 7
	head = 0x3030_3030_3030_2E30&(1<<(8*lead)-1) | w<<(8*lead)
	return head, w, frac + 2
}

// AsciiDecimal8Digits128 is RenderDecimal8Digits128 without its stores, for
// a caller that allocates the result at its exact length and stores it
// itself: the head and the tail words, as RenderDecimal8Digits128 lays them
// out, and total, the length of the form after the sign. The form is
// sign+total bytes. Its stores are RenderDecimal8Digits128's: '-' at 0
// (overwritten by the first digit unless the sign is set), the low byte of
// head at sign, byte half = total/2 of head at sign+half, the top byte of
// tail at sign+total-1, and, for a total of four or more, the low four
// bytes of head at sign, of head >> 8*(t/2) at sign+t/2 and of tail >> 32
// at sign+t, t = total-4. Every one lies inside the form. Those stores
// cover a total of up to nine: frac from 0 to 7. The nonexponential form at
// eight places or more is AsciiNonexponential8Digits128's.
func AsciiDecimal8Digits128(frac uint, c uint64) (head, tail uint64, total uint) {
	return asciiDecimal8Digits128(frac, c, false)
}

// DPDAsciiDecimal8Digits128 is AsciiDecimal8Digits128 for the parts
// DPDDecimal8DigitsParts128 gives.
func DPDAsciiDecimal8Digits128(frac uint, c uint64) (head, tail uint64, total uint) {
	return asciiDecimal8Digits128(frac, c, true)
}

// asciiDecimal8Digits128 is AsciiDecimal8Digits128, and
// DPDAsciiDecimal8Digits128 when isDPD.
func asciiDecimal8Digits128(frac uint, c uint64, isDPD bool) (head, tail uint64, total uint) {
	var w uint64
	var n uint
	if NativeDPD && isDPD {
		w, n = ascii8BCDDigits(uint32(c)), ascii8BCDDigitRenderWidth(uint32(c))
	} else {
		w, n = ascii8Digits(c), ascii8DigitRenderWidth(c)
	}
	shown := max(n, frac+1)
	dot := (frac + 7) >> 3
	total = shown + dot
	pt := uint64('.') * uint64(dot)
	m := ^uint64(0) >> (8 * frac & 63)
	tail = w&^m | w&m>>(8*dot&63) | pt<<(8*(7-frac)&63)
	hw := w >> (8 * (8 - shown) & 63)
	before := shown - frac
	lm := ^uint64(0) >> ((64 - 8*before) & 63)
	head = hw&lm | hw&^lm<<8 | pt<<(8*before&63)
	return head, tail, total
}

// ascii8Digits returns the eight digits of the coefficient c, below 10^8,
// as ascii8DigitsByTable packs them: zeros on the left, the last digit in
// the top byte. ascii8DigitRenderWidth gives the count of its significant digits.
//
// The two are the digit generator of the 8-digit path for a binary
// coefficient (UBD and BID); ascii8BCDDigits and ascii8BCDDigitRenderWidth are the one
// for BCD, which a target that stores decimal128 as DPD (NativeDPD) has
// from DFP Decode DPD To BCD. RenderDecimal8Digits128,
// AsciiDecimal8Digits128 and AsciiNonexponential8Digits128, and their DPD
// forms, lay out what either gives. The layout picks the generator by
// NativeDPD, a constant, and isDPD, so that elsewhere the BCD one is not
// compiled; one generator holding both forms would be costed with both,
// over the inlining budget on ppc64le. The digits and the count are two
// functions so that AsciiNonexponential8Digits128, which needs no count,
// stays within the budget too.
//
// ascii8DigitsBySWAR and ascii8DigitsByTable convert a binary value;
// ascii8Digits is the generator. It is the inverse of the parser's
// ascii8DigitsValue.
func ascii8Digits(c uint64) uint64 {
	return ascii8DigitsByTable(c)
}

// ascii8DigitRenderWidth returns the count of the significant digits of the
// coefficient c, below 10^8, one for a zero coefficient: c|1 has the digit
// count of c, because an even c is not one below a power of ten. The count
// comes from the coefficient, not from the zero bytes of ascii8Digits,
// which would cost nothing more to read: every store address of the layout
// depends on it, and the addresses must not wait for the digits.
func ascii8DigitRenderWidth(c uint64) uint {
	return uint(cDigits64(c | 1))
}

// ascii8BCDDigitRenderWidth is ascii8DigitRenderWidth for eight BCD digits: the nibbles up to
// the highest nonzero one, and one for zero.
func ascii8BCDDigitRenderWidth(c uint32) uint {
	return uint(bits.Len32(c|1)+3) / 4
}

// DPDDecimal8DigitsParts128 returns the parts of x, given as its DPD
// encoding without the zero mask (decimal.DPD128bits), that
// DPDRenderDecimal8Digits128, DPDAsciiDecimal8Digits128 and
// DPDAsciiNonexponential8Digits128 take, and true, for an x that
// IsDecimal8Digits128 accepts, or with nonexponential,
// IsNonexponential8Digits128: the sign, 0 or 1; the places after the point;
// and the coefficient, eight BCD digits in the low 32 bits where decimal128
// is stored as DPD (NativeDPD), from DFP Decode DPD To BCD, and binary
// elsewhere, where only its tests call it. For any other x it returns
// false, and the caller formats it another way. The exponent comes from DFP
// Extract Biased Exponent, which also tells an infinity or a NaN.
func DPDDecimal8DigitsParts128(x Uint128, nonexponential bool) (sign, frac uint, c uint64, ok bool) {
	be := dpdBiasedExp128(x)
	exp := be - Bias128
	minExp := minExp8Digits
	if nonexponential {
		minExp = minExpNonexponential8Digits
	}
	if be < 0 || exp < minExp || exp > 0 || !DPDUnderTenDigits128(x) {
		return 0, 0, 0, false
	}
	sign, frac = uint(x.Hi>>63), uint(-exp)
	if !NativeDPD {
		u := UBDFromDPD128(x)
		c = u.Lo
	} else {
		_, c = dpdBCD128(x)
	}
	// Eight digits, and in the canonical form a magnitude below
	// 10^canonicalMaxExp: seven digits at -1, six at 0 (coeffLimit8Digits).
	n := 8
	if !nonexponential {
		n = min(8, -exp+6)
	}
	if NativeDPD {
		ok = c>>(4*n) == 0
	} else {
		ok = c < pow10tab64[n]
	}
	return sign, frac, c, ok
}

// store4Bytes stores w little-endian in buf[i:i+4]; the caller bounds i so
// that the compiler proves the four indexes and emits one store.
func store4Bytes(buf *[Decimal8DigitsLen128]byte, i uint, w uint32) {
	i &= 7
	buf[i] = byte(w)
	buf[i+1] = byte(w >> 8)
	buf[i+2] = byte(w >> 16)
	buf[i+3] = byte(w >> 24)
}

// Parse64 converts the character sequence s to decimal64, rounded once in
// mode from the exact value s denotes (IEEE 754-2019 clause 5.4.2 and
// 5.12, convertFromDecimalCharacter).
//
// The accepted grammar is that of clause 5.12: an optional sign, then
// either a decimal numeral (digits with an optional point among them, at
// least one digit, followed by an optional exponent part "e" or "E", an
// optional sign and at least one digit), one of the words "inf" and
// "infinity", or the word "nan" or "snan" followed by an optional payload
// of decimal digits, the words case-insensitive. As in Go's literal
// syntax, an underscore may stand between two digits of the numeral, its
// exponent or a payload ("1_000", "1.000_5", "1e1_0"), and nowhere else.
// Nothing else is accepted: no surrounding space, no hexadecimal forms
// (IEEE 754-2019 defines them for binary formats only, clause 5.12.3), and
// no other characters after a special word. A NaN keeps the sign, the
// signaling bit of "snan" and the payload, or payload zero when the
// payload has Precision64 digits or more.
//
// The numeral may have any number of digits and an exponent part of any
// length; the value is rounded once. Status reports Syntax (the result is
// then NaN64), and otherwise Exact, Inexact, Overflow and Underflow as
// Round64 reports them.
func Parse64(s string, mode RoundingDirection) (uint64, Status) {
	return parse64(s, mode)
}

// Parse128 is Parse64 for decimal128.
func Parse128(s string, mode RoundingDirection) (Uint128, Status) {
	r, st := UBDParse128(s, mode)
	return fromUBD(r), st
}

// The width-independent half of the conversions (rule 5 of "Width-specific
// code" in the package documentation). string64.go and ubd_string.go hold
// the part that mentions a coefficient: each unpacks an operand and hands
// the digits to appendDecimal, and hands the output of scanDecimal to the
// rounding routine. Everything about the character form
// itself is here, once, for both widths.

const (
	// u64Digits is the number of decimal digits that every uint64 holds:
	// 10^19 is the largest power of ten below 2^64. A coefficient of either
	// width is split into two words of that many digits, the low one
	// holding exactly u64Digits.
	u64Digits = 19

	// digitBufLen is the room writeDigits needs: two words of u64Digits
	// digits. A decimal128 coefficient has 34 digits.
	digitBufLen = 2 * u64Digits

	// maxScanDigits bounds the number of significant digits scanDecimal
	// keeps, which are accumulated in a Uint128: 10^38 is the largest power
	// of ten below 2^128. The widths keep Precision+1 digits (at most 35).
	maxScanDigits = 38

	// expSaturate is the value at which the digits of an exponent part
	// stop counting. It is far outside any result (the exponent of a
	// finite value lies within a few thousand places of zero) and far
	// enough from the limits of an int64 that adding the length of the
	// string, which cannot approach 2^58 bytes, to it cannot overflow.
	expSaturate = 1 << 58

	// expClamp bounds the exponent scanDecimal reports, so that it is an
	// int on every platform. The digits it reports (at most 38) cannot
	// bring a value with an exponent that large back into range.
	expClamp = 1 << 30
)

// writeDigits writes the decimal digits of hi × 10^19 + lo to the end of buf,
// without leading zeros ("0" for zero), and returns the number written.
// Bytes before the digits are unchanged. buf must have room for digitBufLen
// digits, or for the digits of the value.
//
// The low word holds exactly u64Digits digits, leading zeros included: two
// chunks of eight below three digits. Each chunk converts on its own
// (ascii8DigitsBySWAR) and is stored as one word, and the high word
// converts beside them, so the dependent steps are the two divisions that
// cut the chunks out, not the nineteen that a digit at a time would take.
// The chunks pay here because the low word's length is fixed: no branch
// depends on it.
func writeDigits(buf []byte, hi, lo uint64) int {
	if hi == 0 {
		return writeWordDigits(buf, lo)
	}
	const chunk = 100_000_000 // eight digits
	i := len(buf)
	q1 := lo / chunk
	q2 := lo / (chunk * chunk) // below 1000: the top three digits of the word
	store8Bytes(buf[i-8:], ascii8DigitsBySWAR(lo-q1*chunk))
	store8Bytes(buf[i-16:], ascii8DigitsBySWAR(q1-q2*chunk))
	i -= 16
	for range 3 {
		i--
		buf[i] = byte('0' + q2%10)
		q2 /= 10
	}
	return u64Digits + writeWordDigits(buf[:i], hi)
}

// writeWordDigits writes a word backwards into the end of buf without a
// temporary buffer or a digit-counting pass. It returns the digit count.
// cSplit64 and cSplit128 establish lo < 10^19, so u64Digits bytes suffice
// even for zero. A digit at a time is the right shape here: the word
// usually has few digits (money has six), and a conversion in chunks of eight
// costs its three multiplications whatever the length and a branch on the
// length that mixed operands mispredict (see "Digit conversion" in the
// package documentation).
func writeWordDigits(buf []byte, lo uint64) int {
	i := len(buf)
	for {
		i--
		buf[i] = byte('0' + lo%10)
		lo /= 10
		if lo == 0 {
			break
		}
	}
	return len(buf) - i
}

// ascii8DigitsBySWAR returns the eight decimal digits of v, which is below
// 10^8, as ASCII bytes packed in a word with the most significant digit in
// the lowest byte, so that store8Bytes, which stores the word little-endian,
// lays them out in reading order. Leading zeros are kept.
//
// It is three multiplications instead of seven divisions: the value is
// split into halves of four digits, each half into pairs, each pair into
// digits, with the parts of one level side by side in the lanes of one
// word so that a single multiply-and-shift divides them all. At each level
// the quotient of a lane is recovered by a shift that lands it in the low
// bits of its own lane, and the bits that the lane above shifts down are
// masked off, which is sound because every quotient is below the mask and
// every product stays inside its lane:
//
//   - Halves. t = v / 10^4 and u = v - 10^4 t are below 10^4. z holds t in
//     bits 0–31 and u in bits 32–63. The quotient is (v × 109951163) >> 40:
//     109951163 = ⌈2^40 / 10^4⌉, and the error v × (109951163 × 10^4 − 2^40)
//     / 2^40 = 2224 v / 2^40 is below 1 for v < 4.9 × 10^8. The product is
//     below 2^54. A division by the constant compiles to the high half of
//     a 128-bit product with a constant of four instructions; this one is
//     a low product with a constant of two.
//   - Pairs. For q < 10^4, q / 100 = (q × 10486) >> 20: 10486 = ⌈2^20 / 100⌉,
//     and the error q × (10486 × 100 − 2^20) / 2^20 = 24 q / 2^20 is below
//     1 for q < 43691. q × 10486 < 2^27 stays inside a 32-bit lane; after
//     the shift the quotient is in bits 0–6 of the lane (it is below 100)
//     and whatever the upper lane shifted down starts at bit 12, so the
//     mask 0x7F per lane keeps the quotient alone. The remainder is
//     q − 100 × quotient, also inside the lane. y then holds the four
//     pairs in 16-bit lanes, most significant lowest: t / 100, t mod 100,
//     u / 100, u mod 100.
//   - Digits. For p < 100, p / 10 = (p × 103) >> 10: 103 = ⌈2^10 / 10⌉ and
//     the error p × (103 × 10 − 2^10) / 2^10 = 6 p / 2^10 is below 1 for
//     p < 171. p × 103 < 2^14 stays inside a 16-bit lane; after the shift
//     the tens digit is in bits 0–3 of its lane and the lane above lands at
//     bit 6, so the mask 0xF per lane keeps it. The units are p − 10 × tens.
//     Tens in the low byte of each lane, units in the high byte, plus '0'
//     in every byte, is the result.
//
// TestAscii8DigitsBySWAR checks every value below 10^8 against the division
// loop.
func ascii8DigitsBySWAR(v uint64) uint64 {
	t := v * 109951163 >> 40
	z := t | (v-t*10_000)<<32
	hundreds := ((z * 10486) >> 20) & 0x0000_007F_0000_007F
	y := hundreds | (z-hundreds*100)<<16
	tens := ((y * 103) >> 10) & 0x000F_000F_000F_000F
	return tens | (y-tens*10)<<8 | 0x3030_3030_3030_3030
}

// store8Bytes stores w little-endian in b[0:8]: the compiler emits one
// store.
func store8Bytes(b []byte, w uint64) {
	_ = b[7]
	b[0] = byte(w)
	b[1] = byte(w >> 8)
	b[2] = byte(w >> 16)
	b[3] = byte(w >> 24)
	b[4] = byte(w >> 32)
	b[5] = byte(w >> 40)
	b[6] = byte(w >> 48)
	b[7] = byte(w >> 56)
}

// appendDecimal appends Go's canonical form of the finite value with the
// sign neg, the coefficient digits digs (at least one, no leading zero
// unless the coefficient is zero and then just "0") and the exponent exp:
// plain notation when the quantum is at or below the units digit and the
// exponent of the leading digit is from canonicalMinExp to below
// canonicalMaxExp, and exponential notation otherwise, with a lowercase
// "e", a sign and at least two exponent digits.
func appendDecimal(dst []byte, neg bool, digs []byte, exp int) []byte {
	if neg {
		dst = append(dst, '-')
	}
	n := len(digs)
	adj := exp + n - 1
	if exp <= 0 && adj >= canonicalMinExp && adj < canonicalMaxExp {
		return appendPlain(dst, digs, exp)
	}
	dst = append(dst, digs[0])
	if n > 1 {
		dst = append(dst, '.')
		dst = append(dst, digs[1:]...)
	}
	dst = append(dst, 'e', '+')
	if adj < 0 {
		dst[len(dst)-1] = '-'
		adj = -adj
	}
	if adj < 10 {
		dst = append(dst, '0')
	}
	return appendExpDigits(dst, adj)
}

// The thresholds of Go's canonical form: those of a float64's shortest
// form, strconv's 'g' at precision -1, which writes exponential notation
// when the exponent of the leading digit is below -4 or at least 6
// (strconv/ftoa.go: "if shortest { eprec = 6 }").
const (
	canonicalMinExp = -4
	canonicalMaxExp = 6
)

// appendPlain appends the digits digs with the point placed for the
// exponent exp, which is zero or negative.
func appendPlain(dst []byte, digs []byte, exp int) []byte {
	n := len(digs)
	switch {
	case exp == 0:
		return append(dst, digs...)
	case n > -exp:
		dst = append(dst, digs[:n+exp]...)
		dst = append(dst, '.')
		return append(dst, digs[n+exp:]...)
	}
	dst = append(dst, '0', '.')
	for range -exp - n {
		dst = append(dst, '0')
	}
	return append(dst, digs...)
}

// appendExpDigits appends the decimal digits of e, which is not negative.
func appendExpDigits(dst []byte, e int) []byte {
	var tmp [8]byte // a decimal128 adjusted exponent has at most four digits
	i := len(tmp)
	for {
		i--
		tmp[i] = byte('0' + e%10)
		e /= 10
		if e == 0 {
			break
		}
	}
	return append(dst, tmp[i:]...)
}

// appendSciDecimal is appendDecimal for the to-scientific-string form, as
// defined under "Values, cohorts and the character form".
func appendSciDecimal(dst []byte, neg bool, digs []byte, exp int) []byte {
	if neg {
		dst = append(dst, '-')
	}
	n := len(digs)
	// adj is the adjusted exponent: the power of ten of the leading digit.
	adj := exp + n - 1
	if exp <= 0 && adj >= -6 {
		return appendPlain(dst, digs, exp)
	}
	dst = append(dst, digs[0])
	if n > 1 {
		dst = append(dst, '.')
		dst = append(dst, digs[1:]...)
	}
	dst = append(dst, 'E', '+')
	if adj < 0 {
		dst[len(dst)-1] = '-'
		adj = -adj
	}
	return appendExpDigits(dst, adj)
}

// A scanKind says what scanDecimal found.
type scanKind uint8

const (
	scanSyntax  scanKind = iota // not in the grammar of Parse64
	scanInf                     // an infinity, of sign numeral.neg
	scanNaN                     // a NaN, of sign numeral.neg, with a payload
	scanNumeral                 // a decimal numeral
)

// A numeral is the outcome of scanDecimal. For kind scanNumeral the exact
// value of the string is (-1)^neg × (mant + f) × 10^exp, with f = 0 unless
// sticky and otherwise 0 < f < 1, in the form that the rounding routine
// takes. Only neg is meaningful for scanInf. For scanNaN, signaling is set
// for "snan", exp is the number of significant digits of the payload (its
// digits less its leading zeros), and mant is the payload when exp is at
// most maxScanDigits; a format holds the payload when exp is below its
// precision (IEEE 754-2019 clause 3.5.2).
type numeral struct {
	kind      scanKind
	neg       bool
	signaling bool
	mant      Uint128
	exp       int
	sticky    bool
}

// scanDecimal parses s in the grammar documented at Parse64, whatever its
// length, keeping the first keep significant digits in mant (keep is at
// most maxScanDigits). The digits beyond them are not lost: each raises
// exp by one place, and if any of them is non-zero sticky is set, so that
// mant, exp and sticky describe the numeral exactly. When sticky is set
// mant has keep digits, which the caller chooses to be more than the
// precision, so that the rounding routine sees a round digit and the
// sticky bit stands only for what lies below it.
//
// An underscore between two digits, of the significand, the exponent or a
// NaN payload, is skipped where it is met (see betweenDigits); any other
// underscore is a syntax error. The check costs the scan nothing until it
// meets a byte that is not a digit.
//
// Leading zeros are not significant digits and take no room in mant, so
// "0.000…0001" with any number of zeros keeps its one digit. The exponent
// part may have any number of digits; once its value exceeds expSaturate it
// stays there. The exponent reported is exact, the written exponent less
// the digits after the point plus the digits dropped, computed in an int64
// that the saturated value cannot overflow, and then clamped to ±expClamp:
// a numeral of at most keep significant digits whose exponent lies beyond
// that is far outside both formats, so the clamp changes no result. A long
// run of digits can therefore compensate for an exponent exactly as far as
// the string is long, and no further.
func scanDecimal(s string, keep int) numeral {
	var r numeral
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		r.neg = s[i] == '-'
		i++
	}
	if i < len(s) && s[i] != '.' && s[i]-'0' > 9 {
		// A word, if anything.
		if rest := s[i:]; foldEqual(rest, "inf") || foldEqual(rest, "infinity") {
			r.kind = scanInf
		} else {
			r.readNaN(rest)
		}
		return r
	}

	// Significand: digits with at most one point, at least one digit.
	var digits, fraction, kept, dropped int
	var mant Uint128
	point, sticky := false, false
	wordKeep := min(keep, u64Digits)
	// Runs of eight digits go to scanAscii8Digits, at the three places where a
	// run of eight digits can start: the first digit, the digit after the point, and a
	// digit beyond keep, and only when eight digits follow, which costs a
	// load and is checked before the call. The byte loop leaves itself to
	// make the call (run) and is entered again after it, so that it holds
	// no call and keeps its state in registers: numerals without a run of
	// eight digits pay only the checks.
	run := i+8 <= len(s) && isAscii8Digits(loadString8Bytes(s, i))
	for {
		if run {
			j := i
			j, kept, mant, dropped, sticky = scanAscii8Digits(s, j, kept, keep, wordKeep, mant, dropped, sticky)
			digits += j - i
			if point {
				fraction += j - i
			}
			i, run = j, false
		}
	bytes:
		for ; i < len(s); i++ {
			c := s[i]
			if c == '.' {
				if point {
					return numeral{}
				}
				point = true
				if i+9 <= len(s) && isAscii8Digits(loadString8Bytes(s, i+1)) {
					i, run = i+1, true
					break
				}
				continue
			}
			d := c - '0'
			if d > 9 {
				break
			}
			digits++
			if point {
				fraction++
			}
			switch {
			case kept == 0 && d == 0:
				// A leading zero.
			case kept < wordKeep:
				// At most 19 significant digits are below 10^19 and fit
				// one word. No carry or high-word multiply is needed.
				mant.Lo = mant.Lo*10 + uint64(d)
				kept++
			case kept < keep:
				mant, _ = u128Mul64(mant, 10)
				mant, _ = u128Add(mant, Uint128{Lo: uint64(d)})
				kept++
			default:
				dropped++
				sticky = sticky || d != 0
				if i+9 <= len(s) && isAscii8Digits(loadString8Bytes(s, i+1)) {
					i, run = i+1, true
					break bytes
				}
			}
		}
		if !run {
			// An underscore between digits is skipped here, outside the
			// byte loop, which then resumes after it.
			if i < len(s) && s[i] == '_' && betweenDigits(s, i) {
				i++
				continue
			}
			break
		}
	}
	r.mant, r.sticky = mant, sticky
	if digits == 0 {
		return numeral{}
	}

	// Exponent part: e or E, an optional sign, at least one digit.
	var written int64
	if i < len(s) && s[i]|0x20 == 'e' {
		i++
		eneg := false
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			eneg = s[i] == '-'
			i++
		}
		start := i
		for ; i < len(s); i++ {
			d := s[i] - '0'
			if d > 9 {
				if s[i] == '_' && betweenDigits(s, i) {
					continue
				}
				break
			}
			if written < expSaturate {
				written = written*10 + int64(d)
			}
		}
		if i == start {
			return numeral{}
		}
		written = min(written, expSaturate)
		if eneg {
			written = -written
		}
	}
	if i != len(s) {
		return numeral{}
	}
	exp := written - int64(fraction) + int64(dropped)
	r.exp = int(min(max(exp, -expClamp), expClamp))
	r.kind = scanNumeral
	return r
}

// scanAscii8Digits is the eight-digit step of scanDecimal's significand loop. It
// takes digits from s[i:] eight at a time while all eight fall in one phase
// of that loop, whose counts and value it reproduces exactly: leading zeros
// (which it skips whatever their number, up to the first significant digit
// of a run of eight digits), digits kept in the word mant.Lo while kept
// stays at most wordKeep, digits kept in mant while it stays at most keep,
// and digits beyond keep, which raise dropped and set sticky if any is not
// zero. It returns the index of the first byte it did not take, which the
// byte loop takes next: a non-digit, the end of fewer than eight digits, or
// the first of eight that straddle keep. Every byte from i to that index is
// a digit, so the caller adds their number to its digit counts.
//
// It is a call and not part of the byte loop so that the loop, which numerals
// without a run of eight digits never leave, keeps its registers.
//
//go:noinline
func scanAscii8Digits(s string, i, kept, keep, wordKeep int, mant Uint128, dropped int, sticky bool) (int, int, Uint128, int, bool) {
	for i+8 <= len(s) {
		u := loadString8Bytes(s, i)
		if !isAscii8Digits(u) {
			break
		}
		switch {
		case kept == 0 && u&0xFF == '0':
			// Leading zeros: skip all eight, or up to the first other
			// digit. The bytes are digits, so one that is not '0' differs
			// from it in its low nibble, and the lowest set bit of the
			// difference lies in the first such byte.
			if u == asciiZeros {
				i += 8
			} else {
				i += bits.TrailingZeros64(u^asciiZeros) / 8
			}
			continue
		case kept < keep && kept+8 > keep:
			return i, kept, mant, dropped, sticky
		case kept+8 <= wordKeep:
			mant.Lo = mant.Lo*1e8 + ascii8DigitsValue(u)
			kept += 8
		case kept < keep:
			mant, _ = u128Mul64(mant, 1e8)
			mant, _ = u128Add(mant, Uint128{Lo: ascii8DigitsValue(u)})
			kept += 8
		default:
			dropped += 8
			sticky = sticky || u != asciiZeros
		}
		i += 8
	}
	return i, kept, mant, dropped, sticky
}

// loadString8Bytes returns s[i:i+8] as a word, s[i] in the low byte, on every
// platform; the compiler makes it one load where it can.
func loadString8Bytes(s string, i int) uint64 {
	s = s[i : i+8]
	return uint64(s[0]) | uint64(s[1])<<8 | uint64(s[2])<<16 | uint64(s[3])<<24 |
		uint64(s[4])<<32 | uint64(s[5])<<40 | uint64(s[6])<<48 | uint64(s[7])<<56
}

// asciiZeros is eight '0' bytes in one word.
const asciiZeros = 0x3030303030303030

// isAscii8Digits reports whether each byte of u is an ASCII digit (Lemire,
// "Fast number parsing", is_made_of_eight_digits_fast): a byte is a digit
// exactly when its high nibble is 3 and adding 6 to it leaves the high
// nibble 3, that is, when its low nibble is at most 9. The first term puts
// the high nibble of every byte of u in the high nibble of the result,
// unchanged by the or, so equality needs every byte below 0x40; for such
// bytes adding 6 carries out of none of them.
func isAscii8Digits(u uint64) bool {
	return u&0xF0F0F0F0F0F0F0F0|(u+0x0606060606060606)&0xF0F0F0F0F0F0F0F0>>4 == 0x3333333333333333
}

// ascii8DigitsValue returns the value of the eight ASCII digits in u, the
// first digit in the low byte, as Lemire's parse_eight_digits_unrolled:
// three multiply-and-shift steps combine pairs of digits, then pairs of
// pairs, then the two halves. Each product of a step stays within its lane.
func ascii8DigitsValue(u uint64) uint64 {
	u = (u & 0x0F0F0F0F0F0F0F0F) * (10<<8 + 1) >> 8
	u = (u & 0x00FF00FF00FF00FF) * (100<<16 + 1) >> 16
	return uint64(uint32((u & 0x0000FFFF0000FFFF) * (10000<<32 + 1) >> 32))
}

// readNaN reads w, the string after any sign, as a NaN word: "nan" or
// "snan" in any case, then a payload of any number of decimal digits,
// possibly none, with underscores between them as in a numeral. It leaves r.kind scanSyntax for anything else.
func (r *numeral) readNaN(w string) {
	signaling := len(w) > 0 && w[0]|0x20 == 's'
	if signaling {
		w = w[1:]
	}
	if len(w) < 3 || !foldEqual(w[:3], "nan") {
		return
	}
	var p Uint128
	n := 0
	for i := 3; i < len(w); i++ {
		d := uint64(w[i] - '0')
		if d > 9 {
			if w[i] == '_' && betweenDigits(w, i) {
				continue
			}
			return
		}
		if n == 0 && d == 0 {
			continue // a leading zero
		}
		if n++; n <= maxScanDigits {
			p, _ = u128Mul64(p, 10)
			p, _ = u128Add(p, Uint128{Lo: d})
		}
	}
	r.kind, r.signaling, r.mant, r.exp = scanNaN, signaling, p, n
}

// betweenDigits reports whether s[i] lies between two decimal digits, the
// one place Go's literal syntax allows an underscore: "1_000" and "1.000_5"
// but not "_1", "1_", "1__0", "1_.5" or "1e_5".
func betweenDigits(s string, i int) bool {
	return i > 0 && i+1 < len(s) && s[i-1]-'0' <= 9 && s[i+1]-'0' <= 9
}

// foldEqual reports whether s is word with each letter in either case.
// word is lower case ASCII letters only: or-ing 0x20 maps the two cases of
// a letter to one and maps no other byte to a letter.
func foldEqual(s, word string) bool {
	if len(s) != len(word) {
		return false
	}
	for i := range len(s) {
		if s[i]|0x20 != word[i] {
			return false
		}
	}
	return true
}
