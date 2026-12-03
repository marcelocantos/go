// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !compiler_bootstrap

package bid

import (
	"internal/strconv"
	"unsafe"
)

// Conversions between the decimal formats and the binary formats float32
// and float64 (IEEE 754-2019 clause 5.4.2, convertFormat between radices).
// Each is correctly rounded from the exact value of its operand (language
// proposal design decision 5); the exponent and special-value rules are in
// "Binary floating-point conversions" in the package documentation.
//
// Decimal to binary: the value of an unpacked operand is exactly an integer
// coefficient times a power of ten, which is what strconv.ParseFloat reduces a
// string to before it does anything else, so strconv.Float64FromCoeff and
// strconv.Float32FromCoeff are the same code fed directly. In the default mode:
//
//   - A coefficient of up to 19 digits, which is every decimal64 and any
//     short decimal128, goes straight to strconv's fast unrounded scaling
//     (parseFloat64 and parseFloat32), which is correctly rounded.
//   - A longer decimal128 is scaled whole: its coefficient times the
//     128-bit power of ten is a product of 256 bits that brackets the exact
//     value to within 2^128, which decides the rounding unless the bits
//     under the significand are within that of a half (strconv's
//     coeffScale). That is one value in 2^74, and a value that is a tie
//     exactly. Before this the coefficient was cut to 19 digits and decided
//     when the prefix and its successor rounded alike, which left about one
//     random 34-digit coefficient in a few hundred to the exact path: 19 ns
//     a conversion on average at ordinary exponents against 12 now, and
//     200 ns against 12 at an exponent of 270, where the exact path takes
//     tens of microseconds (Apple M4 Max, 2026-11-11).
//   - The rest, and everything beyond the exponent bounds of atof64 and
//     atof32, takes the exact path: the
//     value is written into strconv's multiprecision decimal and shifted until
//     the significand is an integer, and the fraction left over is the exact
//     remainder. Values plainly out of range are decided first from the size
//     of the coefficient, so decimal128's exponents far outside float64's cost
//     nothing. The 800-digit decimal lives on the stack and is enough for any
//     128-bit coefficient: see coeffFloatBits in internal/strconv. Nothing
//     allocates.
//
// The other four modes always take the exact path. Scaling returns only the
// nearest value, not which side of the exact value it fell on, so it cannot
// decide a directed rounding or a tie without the same exact comparison.
// Those modes are unreachable from the language operators, which use
// RoundTiesToEven, so this costs them nothing.
//
// float32 rounds once on both paths: scaling and the decimal each extract 24
// bits from the exact value directly.
//
// None of the decimal-to-binary direction is width-specific code (see
// "Width-specific code" in the package documentation). The core
// mentions no constant of a decimal format and lives in internal/strconv; a
// decimal64 passes a zero high word, which costs it one test. What depends
// on the width is the call to Unpack, in each wrapper below.
//
// Binary to decimal: the exact value m × 2^e is scaled to an integer of
// Precision+1 or more digits with an exact sticky bit by bounded-stack
// integer arithmetic, and handed to the rounding routine with preferred
// exponent 0. The arithmetic and the argument for its exactness are in
// fromfloat.go; decimal64's driver is fromFloat64 in fromfloat64.go, and
// decimal128's is ubdFromFloat128 in ubd_float.go. The wrappers below only
// take the float apart. That direction needs nothing from internal/strconv,
// and fromfloat.go and fromfloat64.go are compiled in the bootstrap build;
// only the exported functions below are excluded with this file.
//
// This file is excluded from the compiler bootstrap build. The compiler
// never converts between binary and decimal at run time: constants are
// exact and are encoded through Round64 and Round128. Keeping these
// declarations out of the bootstrap build leaves the implementation free
// to use internal/strconv's exact decimal-to-binary machinery, which the
// minimum bootstrap toolchain does not have. cmd/dist rejects an import of
// an internal package outside its bootstrapDirs in any file it copies,
// regardless of build constraints, so internal/strconv is listed there
// (it depends only on math/bits and internal/goarch). Nothing in the
// bootstrap build imports it, so it is copied and not compiled.

// Float64To64 returns f converted to decimal64, rounded in mode from the
// exact binary value of f, with clause 5.4.2's preferred exponent: 0 for
// an exact result and the least possible for an inexact one.
func Float64To64(f float64, mode RoundingDirection) uint64 {
	kind, neg, m, e := float64Parts(f)
	return fromFloat64(kind, neg, m, e, mode)
}

// Float64To128 is Float64To64 with a decimal128 result.
func Float64To128(f float64, mode RoundingDirection) Uint128 {
	return fromUBD(UBDFloat64To128(f, mode))
}

// Float32To64 is Float64To64 for a float32 operand. Because float64(f) is
// exact, Float32To64(f, mode) equals Float64To64(float64(f), mode); the
// function exists so that callers holding a float32 need not widen it. The
// exact decimal expansion of a float32 can have far more than Precision64
// significant digits (float32(0.1) has 27, and the smallest subnormal more
// than a hundred), so the conversion is rounded in general.
func Float32To64(f float32, mode RoundingDirection) uint64 {
	kind, neg, m, e := float32Parts(f)
	return fromFloat64(kind, neg, m, e, mode)
}

// Float32To128 is Float32To64 with a decimal128 result.
func Float32To128(f float32, mode RoundingDirection) Uint128 {
	return fromUBD(UBDFloat32To128(f, mode))
}

// The layout of the binary formats (IEEE 754-2019 clause 3.4) and the bits
// of their specials. This package may not import math, which the runtime
// cannot; strconv's own NaN has a non-zero payload.
const (
	float64MantBits        = 52
	float64ExpBits         = 11
	float64ExpMask  uint64 = 1<<float64ExpBits - 1
	float64Bias            = 1<<(float64ExpBits-1) - 1 // 1023
	float64QNaN     uint64 = 0x7FF8000000000000
	float64Inf      uint64 = 0x7FF0000000000000
	float64Sign     uint64 = 1 << 63

	float32MantBits        = 23
	float32ExpBits         = 8
	float32ExpMask  uint32 = 1<<float32ExpBits - 1
	float32Bias            = 1<<(float32ExpBits-1) - 1 // 127
	float32QNaN     uint32 = 0x7FC00000
	float32Inf      uint32 = 0x7F800000
	float32Sign     uint32 = 1 << 31
)

func float64bits(f float64) uint64     { return *(*uint64)(unsafe.Pointer(&f)) }
func float32bits(f float32) uint32     { return *(*uint32)(unsafe.Pointer(&f)) }
func float64frombits(b uint64) float64 { return *(*float64)(unsafe.Pointer(&b)) }
func float32frombits(b uint32) float32 { return *(*float32)(unsafe.Pointer(&b)) }

// float64Parts takes f apart: its kind, its sign, and for a finite f the
// integer m and exponent e with |f| = m × 2^e exactly. The significand's
// implicit bit is restored for a normal f; a subnormal has none and the
// exponent of the smallest one, so m may have trailing zero bits, which
// fromFloat64 and ubdFromFloat128 move into e. A zero has m = 0.
func float64Parts(f float64) (kind Kind, neg bool, m uint64, e int) {
	b := float64bits(f)
	neg = b&float64Sign != 0
	biased := b >> float64MantBits & float64ExpMask
	m = b & (1<<float64MantBits - 1)
	switch biased {
	case float64ExpMask:
		if m != 0 {
			return KindNaN, false, 0, 0
		}
		return KindInf, neg, 0, 0
	case 0:
		return KindFinite, neg, m, 1 - float64Bias - float64MantBits
	}
	return KindFinite, neg, m | 1<<float64MantBits, int(biased) - float64Bias - float64MantBits
}

// float32Parts is float64Parts for a float32.
func float32Parts(f float32) (kind Kind, neg bool, m uint64, e int) {
	b := float32bits(f)
	neg = b&float32Sign != 0
	biased := b >> float32MantBits & float32ExpMask
	frac := b & (1<<float32MantBits - 1)
	switch biased {
	case float32ExpMask:
		if frac != 0 {
			return KindNaN, false, 0, 0
		}
		return KindInf, neg, 0, 0
	case 0:
		return KindFinite, neg, uint64(frac), 1 - float32Bias - float32MantBits
	}
	return KindFinite, neg, uint64(frac | 1<<float32MantBits), int(biased) - float32Bias - float32MantBits
}

// binaryRounding returns the direction of the magnitude of a value of sign
// neg that mode selects. Round05Up's rule is about a decimal digit, and its
// binary form is round-to-odd: an inexact result takes the neighbor whose
// last bit is 1, as an inexact decimal one takes the neighbor whose last
// digit is not 0 or 5, and a second rounding is safe for the same reason. A
// RoundingDirection outside the seven behaves as RoundTiesToEven.
func binaryRounding(mode RoundingDirection, neg bool) strconv.Rounding {
	switch mode {
	case RoundTiesToAway:
		return strconv.RoundNearestAway
	case RoundTowardZero:
		return strconv.RoundTowardZero
	case Round05Up:
		return strconv.RoundToOdd
	case RoundAwayFromZero:
		return strconv.RoundAwayFromZero
	case RoundTowardPositive:
		if neg {
			return strconv.RoundTowardZero
		}
		return strconv.RoundAwayFromZero
	case RoundTowardNegative:
		if neg {
			return strconv.RoundAwayFromZero
		}
		return strconv.RoundTowardZero
	}
	return strconv.RoundNearestEven
}

// float64Special returns the float64 of a NaN or an infinity of sign neg.
func float64Special(kind Kind, neg bool) float64 {
	if kind == KindNaN {
		return float64frombits(float64QNaN)
	}
	if neg {
		return float64frombits(float64Inf | float64Sign)
	}
	return float64frombits(float64Inf)
}

// float32Special is float64Special for float32.
func float32Special(kind Kind, neg bool) float32 {
	if kind == KindNaN {
		return float32frombits(float32QNaN)
	}
	if neg {
		return float32frombits(float32Inf | float32Sign)
	}
	return float32frombits(float32Inf)
}

// Float64From64 returns x converted to float64, rounded in mode from the
// exact decimal value of x, with float64's overflow, gradual underflow and
// signed zeros. A NaN result is the quiet float64 NaN with the sign bit
// clear.
func Float64From64(x uint64, mode RoundingDirection) float64 {
	kind, neg, c, exp := Unpack64(x)
	if kind != KindFinite {
		return float64Special(kind, neg)
	}
	return strconv.Float64FromCoeff(0, c, exp, neg, binaryRounding(mode, neg))
}

// Float64From128 is Float64From64 for decimal128.
func Float64From128(x Uint128, mode RoundingDirection) float64 {
	kind, neg, c, exp := Unpack128(x)
	if kind != KindFinite {
		return float64Special(kind, neg)
	}
	return strconv.Float64FromCoeff(c.Hi, c.Lo, exp, neg, binaryRounding(mode, neg))
}

// Float32From64 is Float64From64 with a float32 result. It rounds once,
// from the exact decimal value to float32; it is not float32(Float64From64(x)),
// which would round twice.
func Float32From64(x uint64, mode RoundingDirection) float32 {
	kind, neg, c, exp := Unpack64(x)
	if kind != KindFinite {
		return float32Special(kind, neg)
	}
	return strconv.Float32FromCoeff(0, c, exp, neg, binaryRounding(mode, neg))
}

// Float32From128 is Float32From64 for decimal128.
func Float32From128(x Uint128, mode RoundingDirection) float32 {
	kind, neg, c, exp := Unpack128(x)
	if kind != KindFinite {
		return float32Special(kind, neg)
	}
	return strconv.Float32FromCoeff(c.Hi, c.Lo, exp, neg, binaryRounding(mode, neg))
}
