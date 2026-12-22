// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal

import "internal/bid"

// FormatDecimal and AppendDecimal rounded in a direction: math/decimal's
// RoundingDirection.FormatDecimal and AppendDecimal. The default forms in
// format.go round to nearest even and take no direction, so that
// strconv.FormatDecimal's paths carry none; the functions here are the
// rounding ones of format.go with the direction passed to the kernel's
// Quantize, and they lay out the result with format.go's code. Nothing
// rounds at the precision -1, and a value quantized for 'f' is laid out at
// full precision, as format.go does it.

// FormatDecimalDir is FormatDecimal rounded in direction rd.
func FormatDecimalDir(d decimal128, fmt byte, prec, bitSize int, rd RoundingDirection) string {
	if prec < 0 || rd == RoundTiesToEven {
		return FormatDecimal(d, fmt, prec, bitSize)
	}
	var buf [bid.MaxLen128]byte
	return string(AppendDecimalDir(buf[:0], d, fmt, prec, bitSize, rd))
}

// AppendDecimalDir is AppendDecimal rounded in direction rd.
func AppendDecimalDir(dst []byte, d decimal128, fmt byte, prec, bitSize int, rd RoundingDirection) []byte {
	if prec < 0 || rd == RoundTiesToEven {
		return AppendDecimal(dst, d, fmt, prec, bitSize)
	}
	switch fmt {
	case 'f':
		if q, ok := quantizeNonexponentialDir(d, prec, rd); ok {
			return AppendDecimal(dst, q, 'f', -1, bitSize)
		}
		return appendRoundedDir(dst, d, 'f', prec, rd)
	case 'e', 'E', 'g', 'G':
		return appendRoundedDir(dst, d, fmt, prec, rd)
	case 'a', 'A':
		return appendScientificDir(dst, d, fmt, prec, rd)
	}
	// 'b' and the verbs that are not formats do not round.
	return AppendDecimal(dst, d, fmt, prec, bitSize)
}

// quantizeNonexponentialDir is quantizeNonexponential rounded in
// direction rd.
func quantizeNonexponentialDir(d decimal128, prec int, rd RoundingDirection) (decimal128, bool) {
	if prec > -bid.MinExp128 {
		return d, false // 10^-prec is not a decimal128; d has fewer places
	}
	q := QuantizeMode(d, quantum(-prec), rd)
	return q, !IsNaN(q)
}

// appendRoundedDir is appendRounded rounded in direction rd.
func appendRoundedDir(dst []byte, d decimal128, fmt byte, prec int, rd RoundingDirection) []byte {
	var digs [bid.Precision128]byte
	kind, neg, n, exp := decimalDigits(&digs, d)
	switch kind {
	case bid.KindNaN:
		return append(dst, "NaN"...)
	case bid.KindInf:
		if neg {
			return append(dst, "-Inf"...)
		}
		return append(dst, "+Inf"...)
	}
	v := finite{neg: neg, n: n, exp: exp, digs: &digs}
	if v.n > 0 {
		v.roundDir(d, normalFormat(fmt), prec, rd)
	}
	if v.n == 0 {
		return appendZero(dst, v.neg, fmt, prec)
	}
	return formatDigits(dst, v.neg, v.exp, v.digs[len(v.digs)-v.n:], normalFormat(fmt), prec)
}

// roundDir is round in direction rd. Unlike round it does not take a value
// below a tenth of the last place kept as zero: in a direction that rounds
// up it is one unit of that place, which Quantize gives.
func (v *finite) roundDir(d decimal128, format byte, prec int, rd RoundingDirection) {
	var keep int // significant digits to keep, or -1 for none in particular
	var exp int  // the exponent of the least significant digit kept
	switch format {
	case 'e', 'E':
		keep = prec + 1
		exp = v.exp + v.n - keep
	case 'g', 'G':
		keep = max(prec, 1)
		exp = v.exp + v.n - keep
	default: // 'f'
		keep = -1
		exp = -prec
	}
	drop := exp - v.exp // digits to discard
	if drop <= 0 {
		return
	}

	// Round the value with Quantize to the exponent of the last digit kept
	// (a hardware quantize where decimal128 has one) and take the digits
	// of the result. A quantum above the largest exponent (the exponent of
	// a decimal with 34 digits is 6111 at most; the quantum may be 6144)
	// is not a decimal128: then quantize the coefficient alone, at
	// exponent zero, and put the exponent back afterwards.
	if exp <= bid.MaxExp128 {
		r := QuantizeMode(d, quantum(exp), rd)
		_, _, n, qexp := decimalDigits(v.digs, r)
		v.n, v.exp = n, qexp
		v.trimCarry(keep)
		return
	}
	_, neg, coeff, _ := unpackDecimal(decimalWords(d))
	// The sign and the coefficient at exponent zero, and the quantum's
	// exponent, are UBD fields; nothing packs.
	c := bid.UBD128{Lo: coeff.Lo, Hi: coeff.Hi}
	if neg {
		c.Hi |= bid.UBDSignHi
	}
	r := bid.UBDQuantizeMode128(c, bid.UBD128{Lo: 1, Hi: uint64(drop) << bid.UBDExpShift}, rd.direction())
	q := bid.Uint128{Hi: r.Hi, Lo: r.Lo}

	_, _, n, qexp := unpackDigitsDecimal(v.digs, q)
	v.n = n
	v.exp += qexp
	v.trimCarry(keep)
}
