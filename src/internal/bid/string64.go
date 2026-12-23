// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid

import "math/bits"

// What the conversions between decimal64 values and character sequences
// need of a coefficient or an encoding. The character form itself, its
// grammar and its notation, is width-independent and lives in string.go.

// UnpackDigits64 decodes x and writes its coefficient digits to the end of buf,
// without a sign, decimal point or exponent. It returns the same kind, sign and exponent as
// Unpack64, and the number of bytes written. Zero and non-finite values write
// no digits and return n = 0. Nonzero finite values have no leading zeros.
// The buffer must be non-nil; bytes before the last n are unchanged.
// It does not allocate.
func UnpackDigits64(buf *[Precision64]byte, x coef64) (kind Kind, neg bool, n, exp int) {
	// The common word coefficient needs neither a general decoder call nor
	// a 128-bit split. The word guard proves a finite canonical encoding;
	// the base-10 word bound is exactly the digit writer's precondition.
	if sign, word, biased, ok := unpackWord64(x); ok && word < pow10tab64[u64Digits] {
		if word != 0 {
			n = writeWordDigits(buf[:], word)
		}
		return KindFinite, sign, n, biased - Bias64
	}
	// A word-guard miss may be non-finite. Decode it directly rather than
	// paying both the guard and a general decoder call for a digitless value.
	if !IsFinite64(x) {
		kind = KindInf
		if IsNaN64(x) {
			kind = KindNaN
		}
		return kind, Signbit64(x), 0, 0
	}
	var c coef64
	kind, neg, c, exp = Unpack64(x)
	// The non-finite cases returned above; only a zero coefficient is empty.
	if cIsZero64(c) {
		return
	}
	hi, lo := cSplit64(c)
	if hi == 0 {
		n = writeWordDigits(buf[:], lo)
	} else {
		n = writeDigits(buf[:], hi, lo)
	}
	return
}

// append64 is Append64, and with sci set AppendSci64: it appends Go's
// canonical form of x to dst, or the to-scientific-string form. A NaN is
// "NaN" in Go's form, and in the to-scientific-string form its sign, "NaN"
// or "sNaN" and its payload (see appendNaN64); an infinity is "+Inf" or
// "-Inf", or "Infinity" with its sign; a finite value is its coefficient
// digits, rendered into a local buffer, and its exponent, which
// appendDecimal or appendSciDecimal places. Unpack64 reads a non-canonical
// encoding as the zero it denotes, so every bit pattern has a form.
func append64(dst []byte, x coef64, sci bool) []byte {
	neg, c, exp, xok := unpackFirst64(x)
	kind := KindFinite
	if !xok {
		kind, neg, c, exp = unpackRest64(x)
	}
	switch kind {
	case KindNaN:
		if sci {
			return appendNaN64(dst, x)
		}
		return append(dst, "NaN"...)
	case KindInf:
		switch {
		case sci && neg:
			return append(dst, "-Infinity"...)
		case sci:
			return append(dst, "Infinity"...)
		case neg:
			return append(dst, "-Inf"...)
		}
		return append(dst, "+Inf"...)
	}
	var digs [digitBufLen]byte
	hi, lo := cSplit64(c)
	var n int
	if hi == 0 {
		n = writeWordDigits(digs[:], lo)
	} else {
		n = writeDigits(digs[:], hi, lo)
	}
	if sci {
		return appendSciDecimal(dst, neg, digs[len(digs)-n:], exp)
	}
	return appendDecimal(dst, neg, digs[len(digs)-n:], exp)
}

// parse64 is Parse64. A numeral of at most eight characters
// after its sign, digits with at most one point (money and quantity
// literals as they are usually written), is read whole here, in the word
// arithmetic of the digit-run scanner. The 8-digit path is written out
// rather than called because its
// pieces exceed the inliner's budget, and a call cost the strings it turns
// away (an exponent form of nine bytes) two nanoseconds; TestParse8Digits
// checks it against the general scanner on every string of up to six characters
// over a small alphabet and on random longer ones. See "The 8-digit parse path"
// in the package documentation.
//
// Every other string is scanned once by scanDecimal, keeping the
// first Precision64+1 significant digits; the digits beyond them become a
// sticky bit and a larger exponent, so that scanDecimal's description of
// the numeral is exact. One digit beyond the precision is kept so that
// round64, which discards at least that one digit of the coefficient, sees
// the digit that decides the rounding and the sticky bit stands only for
// what lies below it (the caller contract in round64's comment). The result
// is rounded once, by round64, from that exact description.
func parse64(s string, mode RoundingDirection) (coef64, Status) {
	if len(s) > 0 && len(s) <= 9 && s[0] <= '9' { // a sign, a point or a digit first
		i := 0
		if s[0] == '+' || s[0] == '-' {
			i = 1
		}
		if m := len(s) - i; m >= 1 && m <= 8 {
			// The bytes, first lowest, left-padded with '0' to eight: two
			// overlapping fixed-size loads (one, below four bytes).
			b := s[i:]
			var w uint64
			if m >= 4 {
				t := b[m-4:]
				w = uint64(b[0]) | uint64(b[1])<<8 | uint64(b[2])<<16 | uint64(b[3])<<24
				w |= (uint64(t[0]) | uint64(t[1])<<8 | uint64(t[2])<<16 | uint64(t[3])<<24) << (8 * (m - 4))
			} else {
				w = uint64(b[0]) | uint64(b[m-1])<<(8*(m-1))
				if m == 3 {
					w |= uint64(b[1]) << 8
				}
			}
			w = w<<(8*(8-m)) | asciiZeros>>(8*m)
			// Every byte must lie in '.'..'9' (0x2E..0x39), which two
			// subtractions test at once: a byte below the range borrows in
			// w - 0x2E…, one above it in 0x39… - w, and either sets a high
			// bit (the bytes are ASCII, so a borrow is the only way one is
			// set). An exponent form such as "-1.5E+300" leaves here; '/'
			// passes and fails the digit test below.
			if (w-0x2E2E_2E2E_2E2E_2E2E|0x3939_3939_3939_3939-w)&0x8080_8080_8080_8080 == 0 {
				// A single point, found by the zero-byte test on
				// w ^ "........", is removed by shifting the bytes below it
				// up one, another '0' entering at the bottom; the digits
				// after a point at byte k of the padded word are 7 - k,
				// whatever the padding. A point alone has no digit and is a
				// syntax error.
				exp := 0
				const points = 0x2E2E_2E2E_2E2E_2E2E
				p := w ^ points
				if z := (p - 0x0101_0101_0101_0101) &^ p & 0x8080_8080_8080_8080; z != 0 {
					if m == 1 {
						return cNaN64(), Syntax // a point alone
					}
					k := bits.TrailingZeros64(z) / 8
					below := uint64(1)<<(8*k) - 1
					w = (w&below)<<8 | w&^(uint64(1)<<(8*(k+1))-1) | '0'
					exp = -(7 - k)
				}
				// All eight bytes digits proves the form: a second point or
				// a '/' fails here.
				if isAscii8Digits(w) {
					return round64(s[0] == '-', cWide64(Uint128{Lo: ascii8DigitsValue(w)}), exp, classZero, mode, MinExp64)
				}
			}
		}
	}
	n := scanDecimal(s, Precision64+1)
	switch n.kind {
	case scanSyntax:
		return cNaN64(), Syntax
	case scanNaN:
		return nanText64(n), Exact
	case scanInf:
		return cInf64(n.neg), Exact
	}
	class := classZero
	if n.sticky {
		class = classBelowHalf
	}
	return round64(n.neg, cWide64(n.mant), n.exp, class, mode, MinExp64)
}

// nanText64 is the NaN that scanDecimal read: its sign, its signaling bit and its
// payload. A payload of Precision64 digits or more is too large for the format
// and reads as zero, as a non-canonical payload in an encoding does (IEEE
// 754-2019 clause 3.5.2); the sign and the signaling bit are kept.
func nanText64(n numeral) coef64 {
	var p coef64
	if n.exp < Precision64 {
		p = cCoef64(n.mant)
	}
	x := cNaNPayload64(p, n.signaling)
	if n.neg {
		x = Neg64(x)
	}
	return x
}

// appendNaN64 appends the to-scientific-string form of the NaN x: "-" when
// its sign is negative, "sNaN" when it is signaling and "NaN" otherwise, and
// its payload in decimal digits without leading zeros when the payload is
// not zero. A non-canonical payload is zero (see cPayload64). Parse reads the
// form back to x, made canonical.
func appendNaN64(dst []byte, x coef64) []byte {
	if Signbit64(x) {
		dst = append(dst, '-')
	}
	if IsSignaling64(x) {
		dst = append(dst, 's')
	}
	dst = append(dst, "NaN"...)
	if p := cPayload64(x); !cIsZero64(p) {
		var buf [digitBufLen]byte
		hi, lo := cSplit64(p)
		n := writeDigits(buf[:], hi, lo)
		dst = append(dst, buf[len(buf)-n:]...)
	}
	return dst
}
