// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal

import "internal/bid"

// The formats 'a' and 'A' write a decimal exactly as stored, its quantum
// included, in the to-scientific-string form of the General Decimal
// Arithmetic specification (M. F. Cowlishaw, version 1.70, "to-scientific-
// string"). C23 gives its decimal floating types the same form as the a
// and A conversions (ISO/IEC 9899:2024, 7.23.6.1, with the length
// modifiers H, D and DD): for a value (s, c, q) whose coefficient c has n
// significant digits,
//
//   - if -(n + 5) <= q <= 0, style f with -q digits after the point:
//     "1.50", "0.000001", "12345678";
//   - otherwise style e with n - 1 digits after the point, the exponent
//     "in as few digits as it needs" and that of a zero coefficient q
//     itself: "1E+3", "1.2E-7", "0E+3".
//
// -(n + 5) <= q <= 0 is the specification's test: an exponent of at most
// 0 and a leading digit at 10^-6 or above. 'A' writes "E", as the
// specification does, and 'a' writes "e", as C23's a does.
//
// A precision P from 1 to one below the precision of the format first
// rounds the value to P digits, as C23 does, and then lays the result out
// by the same test, with a coefficient of P digits; a precision of 0, or
// of at least the precision of the format, is as if there were none. The
// default forms round to nearest, ties to even, by Quantize, as 'e', 'f'
// and 'g' do; FormatDecimalDir and AppendDecimalDir round in a direction.
//
// Unlike C23's a, which writes "inf", "infinity" and "nan" in the style of
// f, the specials are the specification's: "Infinity", "-Infinity", and a
// NaN with its sign, "NaN" or "sNaN", and its payload ("-NaN", "sNaN42").

// appendScientific appends d in format 'a' or 'A' at precision prec,
// rounding to nearest, ties to even.
func appendScientific(dst []byte, d decimal128, fmt byte, prec int) []byte {
	start := len(dst)
	switch {
	case prec <= 0 && bid.NativeDPD:
		// From the BCD of its declets, with no conversion to UBD.
		dst = bid.DPDAppendSci128(dst, dpdWords(d))
	case prec <= 0:
		dst = bid.UBDAppendSci128(dst, fmtUBD(decimalWords(d)))
	default:
		dst = appendScientificRounded(dst, d, prec, RoundTiesToEven)
	}
	return lowerExponent(dst, start, fmt)
}

// appendScientificDir is appendScientific rounding in direction rd.
func appendScientificDir(dst []byte, d decimal128, fmt byte, prec int, rd RoundingDirection) []byte {
	if prec <= 0 || rd == RoundTiesToEven {
		return appendScientific(dst, d, fmt, prec)
	}
	start := len(dst)
	dst = appendScientificRounded(dst, d, prec, rd)
	return lowerExponent(dst, start, fmt)
}

// appendScientificRounded appends d rounded in direction rd to prec
// significant digits, prec at least 1, in the to-scientific-string form
// with "E". A coefficient of prec digits or fewer is not rounded; the
// result of rounding has a coefficient of exactly prec digits ("1.00E+3"
// for 999.6 at three digits), as C23 asks.
func appendScientificRounded(dst []byte, d decimal128, prec int, rd RoundingDirection) []byte {
	var digs [bid.Precision128]byte
	kind, neg, n, exp := decimalDigits(&digs, d)
	if kind != bid.KindFinite {
		return bid.UBDAppendSci128(dst, fmtUBD(decimalWords(d)))
	}
	v := finite{neg: neg, n: n, exp: exp, digs: &digs}
	if v.n > prec {
		// The significant digits of 'g' at precision prec are the ones
		// kept here.
		if rd == RoundTiesToEven {
			v.round(d, 'g', prec)
		} else {
			v.roundDir(d, 'g', prec, rd)
		}
	}
	digits := v.digs[len(v.digs)-v.n:]
	if v.n == 0 {
		digits = []byte{'0'}
	}
	return appendScientificDigits(dst, v.neg, digits, v.exp)
}

// appendScientificDigits lays out (-1)^neg × digits × 10^exp, digits
// holding at least one digit, in the to-scientific-string form with "E".
func appendScientificDigits(dst []byte, neg bool, digits []byte, exp int) []byte {
	if neg {
		dst = append(dst, '-')
	}
	n := len(digits)
	adj := exp + n - 1 // the exponent of the leading digit
	if exp <= 0 && adj >= -6 {
		// -(n + 5) <= exp <= 0: plain notation, -exp places.
		switch {
		case exp == 0:
			return append(dst, digits...)
		case n > -exp:
			dst = append(dst, digits[:n+exp]...)
			dst = append(dst, '.')
			return append(dst, digits[n+exp:]...)
		}
		dst = append(dst, '0', '.')
		for range -exp - n {
			dst = append(dst, '0')
		}
		return append(dst, digits...)
	}
	dst = append(dst, digits[0])
	if n > 1 {
		dst = append(dst, '.')
		dst = append(dst, digits[1:]...)
	}
	dst = append(dst, 'E', '+')
	if adj < 0 {
		dst[len(dst)-1] = '-'
		adj = -adj
	}
	var tmp [8]byte // an exponent has at most five digits, even after rounding
	i := len(tmp)
	for {
		i--
		tmp[i] = byte('0' + adj%10)
		adj /= 10
		if adj == 0 {
			break
		}
	}
	return append(dst, tmp[i:]...)
}

// lowerExponent writes the exponent mark of the form appended from start
// as 'e' when fmt is 'a'. A finite form holds at most one 'E', and the
// specials ("Infinity", "NaN", "sNaN") none.
func lowerExponent(dst []byte, start int, fmt byte) []byte {
	if fmt == 'a' {
		for i := start; i < len(dst); i++ {
			if dst[i] == 'E' {
				dst[i] = 'e'
				break
			}
		}
	}
	return dst
}
