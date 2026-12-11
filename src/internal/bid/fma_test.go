// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid_test

import (
	"internal/bid"
	"math/big"
	"math/rand/v2"
	"testing"
)

// fmaTests are the cases where a fused multiply-add can go wrong: a result
// that a rounded product would change, a tail that only a sticky bit carries, a
// borrow from that tail, the first gap that no longer scales, a zero on either
// side, and a sum back in range from a product that is not. Each want was
// worked out by hand from the package documentation and is checked against the
// kernel and the reference.
var fmaTests = []struct {
	name    string
	f       *format
	x, y, z string
	mode    bid.RoundingDirection
	want    string
}{
	// The rounding error of a product: all that is left of it. (10^16-1)^2 is
	// 9999999999999998|0000000000000001.
	{"cancel/error", dec64, "9999999999999999", "9999999999999999", "-9999999999999998E+16", bid.RoundTiesToEven, "1"},
	{"cancel/error negative", dec64, "-9999999999999999", "9999999999999999", "9999999999999998E+16", bid.RoundTiesToEven, "-1"},
	{"cancel/error 128", dec128, "9999999999999999999999999999999999", "9999999999999999999999999999999999", "-9999999999999999999999999999999998E+34", bid.RoundTiesToEven, "1"},
	{"cancel/contract", dec64, "1.000000000000001", "1.000000000000001", "-1", bid.RoundTiesToEven, "2.000000000000001E-15"},

	// An exact cancellation: the sign by mode, the preferred exponent.
	{"cancel/even", dec64, "1E+8", "1E+8", "-1E+16", bid.RoundTiesToEven, "0E+16"},
	{"cancel/away", dec64, "1E+8", "1E+8", "-1E+16", bid.RoundTiesToAway, "0E+16"},
	{"cancel/zero", dec64, "1E+8", "1E+8", "-1E+16", bid.RoundTowardZero, "0E+16"},
	{"cancel/up", dec64, "1E+8", "1E+8", "-1E+16", bid.RoundTowardPositive, "0E+16"},
	{"cancel/down", dec64, "1E+8", "1E+8", "-1E+16", bid.RoundTowardNegative, "-0E+16"},
	{"cancel/negative product down", dec64, "-1E+8", "1E+8", "1E+16", bid.RoundTowardNegative, "-0E+16"},
	{"cancel/negative product up", dec64, "-1E+8", "1E+8", "1E+16", bid.RoundTowardPositive, "0E+16"},
	{"cancel/smaller product exponent", dec64, "1.5", "2", "-3", bid.RoundTiesToEven, "0.0"},
	{"cancel/smaller z exponent", dec64, "2.0", "3", "-6.00", bid.RoundTiesToEven, "0.00"},
	{"cancel/128 down", dec128, "1E+8", "1E+8", "-1E+16", bid.RoundTowardNegative, "-0E+16"},
	{"cancel/at MinExp", dec64, "1E-199", "1E-199", "-1E-398", bid.RoundTiesToEven, "0E-398"},
	{"cancel/at MinExp down", dec64, "1E-199", "1E-199", "-1E-398", bid.RoundTowardNegative, "-0E-398"},

	// A rounded product would decide these differently. The product of the
	// first ends in a tie at the digit below the 16 kept, and the addend, far
	// below it, breaks the tie.
	{"fused/tie alone even", dec64, "1000000000000001", "25", "0", bid.RoundTiesToEven, "2.500000000000002E+16"},
	{"fused/tie alone away", dec64, "1000000000000001", "25", "0", bid.RoundTiesToAway, "2.500000000000003E+16"},
	{"fused/tie broken up", dec64, "1000000000000001", "25", "1E-300", bid.RoundTiesToEven, "2.500000000000003E+16"},
	{"fused/tie broken down", dec64, "1000000000000001", "25", "-1E-300", bid.RoundTiesToEven, "2.500000000000002E+16"},
	{"fused/tie broken down away", dec64, "1000000000000001", "25", "-1E-300", bid.RoundTiesToAway, "2.500000000000002E+16"},
	{"fused/tail just below a tie", dec64, "1000000000000001", "4999999999999995E-46", "1", bid.RoundTiesToAway, "1.000000000000000"},
	{"fused/tail just above a tie", dec64, "-1000000000000001", "4999999999999995E-46", "1.000000000000001", bid.RoundTiesToEven, "1.000000000000001"},
	{"fused/tail above a tie, zero", dec64, "-1000000000000001", "4999999999999995E-46", "1.000000000000001", bid.RoundTowardZero, "1.000000000000000"},
	{"fused/128 tail just below a tie", dec128, "1000000000000000000000000000000001", "4999999999999999999999999999999995E-100", "1", bid.RoundTiesToAway, "1.000000000000000000000000000000000"},
	{"fused/128 tail just above a tie", dec128, "-1000000000000000000000000000000001", "4999999999999999999999999999999995E-100", "1.000000000000000000000000000000001", bid.RoundTiesToEven, "1.000000000000000000000000000000001"},

	// The product far above the addend, which is a sticky bit and no more.
	{"above/up", dec64, "1E+200", "1E+100", "1E-398", bid.RoundTowardPositive, "1.000000000000001E+300"},
	{"above/even", dec64, "1E+200", "1E+100", "1E-398", bid.RoundTiesToEven, "1.000000000000000E+300"},
	{"above/borrow zero", dec64, "1E+200", "1E+100", "-1E-398", bid.RoundTowardZero, "9.999999999999999E+299"},
	{"above/borrow even", dec64, "1E+200", "1E+100", "-1E-398", bid.RoundTiesToEven, "1.000000000000000E+300"},
	{"above/not a power", dec64, "3", "1E+300", "-1E-398", bid.RoundTowardZero, "2.999999999999999E+300"},
	{"above/negative", dec64, "-3", "1E+300", "1E-398", bid.RoundTowardNegative, "-3.000000000000000E+300"},
	{"above/negative toward zero", dec64, "-3", "1E+300", "1E-398", bid.RoundTowardZero, "-2.999999999999999E+300"},
	{"above/full product even", dec64, "9999999999999999", "9999999999999999", "1E-100", bid.RoundTiesToEven, "9.999999999999998E+31"},
	{"above/full product up", dec64, "9999999999999999", "9999999999999999", "1E-100", bid.RoundTowardPositive, "9.999999999999999E+31"},
	{"above/128 up", dec128, "1E+3000", "1E+3000", "1E-6176", bid.RoundTowardPositive, "1.000000000000000000000000000000001E+6000"},
	{"above/128 borrow", dec128, "1E+3000", "1E+3000", "-1E-6176", bid.RoundTowardZero, "9.999999999999999999999999999999999E+5999"},

	// The addend far above the product.
	{"below/up", dec64, "1E-200", "1E-198", "1E+369", bid.RoundTowardPositive, "1.000000000000001E+369"},
	{"below/even", dec64, "1E-200", "1E-198", "1E+369", bid.RoundTiesToEven, "1.000000000000000E+369"},
	{"below/borrow zero", dec64, "-1E-200", "1E-198", "1E+369", bid.RoundTowardZero, "9.999999999999999E+368"},
	{"below/borrow even", dec64, "-1E-200", "1E-198", "1E+369", bid.RoundTiesToEven, "1.000000000000000E+369"},
	{"below/full product up", dec64, "9999999999999999E-398", "9999999999999999E-398", "1", bid.RoundTowardPositive, "1.000000000000001"},
	{"below/full product down", dec64, "9999999999999999E-398", "9999999999999999E-398", "1", bid.RoundTowardNegative, "1.000000000000000"},
	{"below/128 up", dec128, "1E-6176", "1E-6176", "1E+6111", bid.RoundTowardPositive, "1.000000000000000000000000000000001E+6111"},
	{"below/128 borrow", dec128, "-1E-6176", "1E-6176", "1E+6111", bid.RoundTowardZero, "9.999999999999999999999999999999999E+6110"},
	{"below/tie exact", dec64, "5E-8", "1E-8", "1", bid.RoundTiesToEven, "1.000000000000000"},
	{"below/tie exact away", dec64, "5E-8", "1E-8", "1", bid.RoundTiesToAway, "1.000000000000001"},
	{"below/above tie exact", dec64, "5000000000000001E-23", "1E-8", "1", bid.RoundTiesToEven, "1.000000000000001"},

	// The first gap that no longer scales: 35 digits for decimal64, from one
	// digit in either direction and from a whole product.
	{"edge/z scaled", dec64, "1", "1", "1E+34", bid.RoundTowardPositive, "1.000000000000001E+34"},
	{"edge/z shifted", dec64, "1", "1", "1E+35", bid.RoundTowardPositive, "1.000000000000001E+35"},
	{"edge/z shifted even", dec64, "1", "1", "1E+35", bid.RoundTiesToEven, "1.000000000000000E+35"},
	{"edge/product scaled", dec64, "1E+17", "1E+17", "1", bid.RoundTowardPositive, "1.000000000000001E+34"},
	{"edge/product shifted", dec64, "1E+17", "1E+18", "1", bid.RoundTowardPositive, "1.000000000000001E+35"},
	{"edge/whole product", dec64, "9999999999999999E+2", "9999999999999999E+2", "1", bid.RoundTowardPositive, "9.999999999999999E+35"},
	{"edge/whole product even", dec64, "9999999999999999E+2", "9999999999999999E+2", "1", bid.RoundTiesToEven, "9.999999999999998E+35"},
	{"edge/whole product borrow", dec64, "9999999999999999E+2", "9999999999999999E+2", "-1", bid.RoundTowardZero, "9.999999999999998E+35"},
	{"edge/128 z scaled", dec128, "1", "1", "1E+70", bid.RoundTowardPositive, "1.000000000000000000000000000000001E+70"},
	{"edge/128 z shifted", dec128, "1", "1", "1E+71", bid.RoundTowardPositive, "1.000000000000000000000000000000001E+71"},

	// A zero product: the sum is z, at the preferred exponent or as near it as
	// the cohort goes.
	{"zero product/z exponent", dec64, "0", "5", "7.50", bid.RoundTiesToEven, "7.50"},
	{"zero product/larger exponent", dec64, "0E+10", "5", "7", bid.RoundTiesToEven, "7"},
	{"zero product/smaller exponent", dec64, "0E-10", "5", "7", bid.RoundTiesToEven, "7.0000000000"},
	{"zero product/far smaller", dec64, "0E-300", "5", "7", bid.RoundTiesToEven, "7.000000000000000"},
	{"zero product/far smaller 128", dec128, "0E-6000", "5", "7", bid.RoundTiesToEven, "7.000000000000000000000000000000000"},
	{"zero product/out of range", dec64, "0E-398", "1E-398", "1E+369", bid.RoundTiesToEven, "1.000000000000000E+369"},
	{"zero product/a whole z", dec64, "0E+300", "1", "1234567890123456E-398", bid.RoundTiesToEven, "1.234567890123456E-383"},
	{"zero product/opposite sign", dec64, "-0", "5", "7", bid.RoundTiesToEven, "7"},

	// Two zeros: the sign of a sum, the exponent clamped.
	{"zeros/like", dec64, "-0", "5", "-0", bid.RoundTiesToEven, "-0"},
	{"zeros/like positive down", dec64, "0", "5", "0", bid.RoundTowardNegative, "0"},
	{"zeros/unlike", dec64, "-0", "5", "0", bid.RoundTiesToEven, "0"},
	{"zeros/unlike down", dec64, "0", "5", "-0", bid.RoundTowardNegative, "-0"},
	{"zeros/both negative factors", dec64, "-0", "-5", "-0", bid.RoundTiesToEven, "0"},
	{"zeros/smaller of the exponents", dec64, "-0E+3", "5", "-0E+1", bid.RoundTiesToEven, "-0E+1"},
	{"zeros/product smaller", dec64, "0E-3", "5", "0E+1", bid.RoundTiesToEven, "0.000"},
	{"zeros/clamped high", dec64, "0E+369", "1E+369", "0E+369", bid.RoundTiesToEven, "0E+369"},
	{"zeros/clamped low", dec64, "0E-398", "1E-398", "0", bid.RoundTiesToEven, "0E-398"},
	{"zeros/128 clamped low", dec128, "0E-6176", "1E-6176", "0", bid.RoundTiesToEven, "0E-6176"},

	// A zero addend: the product, rounded or scaled to the preferred exponent.
	{"zero z/same exponent", dec64, "2", "3", "0", bid.RoundTiesToEven, "6"},
	{"zero z/smaller exponent", dec64, "2", "3", "0.00", bid.RoundTiesToEven, "6.00"},
	{"zero z/larger exponent", dec64, "2", "3", "0E+5", bid.RoundTiesToEven, "6"},
	{"zero z/far smaller", dec64, "2", "3", "0E-300", bid.RoundTiesToEven, "6.000000000000000"},
	{"zero z/negative", dec64, "2", "3", "-0", bid.RoundTowardNegative, "6"},
	{"zero z/negative product", dec64, "-2", "3", "0", bid.RoundTiesToEven, "-6"},
	{"zero z/inexact", dec64, "1234567890123456", "11", "0", bid.RoundTiesToEven, "1.358024679135802E+16"},
	{"zero z/inexact zero", dec64, "1234567890123456", "11", "0", bid.RoundTowardZero, "1.358024679135801E+16"},
	{"zero z/overflow", dec64, "1E+200", "1E+200", "0", bid.RoundTiesToEven, "Infinity"},

	// The product alone is outside the format; only the sum says whether the
	// result is.
	{"range/overflow", dec64, "1E+200", "1E+200", "-1E+300", bid.RoundTiesToEven, "Infinity"},
	{"range/overflow zero", dec64, "1E+200", "1E+200", "-1E+300", bid.RoundTowardZero, "9.999999999999999E+384"},
	{"range/back in range", dec64, "1E+192", "1E+193", "-9.999999999999999E+384", bid.RoundTiesToEven, "1E+369"},
	{"range/128 back in range", dec128, "1E+3000", "1E+3145", "-9.999999999999999999999999999999999E+6144", bid.RoundTiesToEven, "1E+6111"},
	{"range/large sum", dec64, "1E+192", "1E+192", "-9.999999999999999E+384", bid.RoundTiesToEven, "-8.999999999999999E+384"},
	{"range/fold-down", dec64, "1E+185", "1E+185", "0E+369", bid.RoundTiesToEven, "1.0E+370"},
	{"range/tiny sum", dec64, "1E-200", "1E-199", "1E-398", bid.RoundTiesToEven, "1E-398"},
	{"range/tiny sum up", dec64, "1E-200", "1E-199", "1E-398", bid.RoundTowardPositive, "2E-398"},
	{"range/tiny difference", dec64, "-1E-200", "1E-199", "1E-398", bid.RoundTiesToEven, "1E-398"},
	{"range/tiny difference zero", dec64, "-1E-200", "1E-199", "1E-398", bid.RoundTowardZero, "0E-398"},
	{"range/far below subnormal even", dec64, "-1E-398", "1E-398", "1E-398", bid.RoundTiesToEven, "1E-398"},
	{"range/far below subnormal down", dec64, "-1E-398", "1E-398", "1E-398", bid.RoundTowardNegative, "0E-398"},
	{"range/product underflows alone", dec64, "1E-398", "1E-398", "0", bid.RoundTiesToEven, "0E-398"},
	{"range/product underflows up", dec64, "1E-398", "1E-398", "0", bid.RoundTowardPositive, "1E-398"},
	{"range/product underflows negative", dec64, "-1E-398", "1E-398", "0", bid.RoundTiesToEven, "-0E-398"},
	{"range/128 underflows", dec128, "1E-6176", "1E-6176", "0", bid.RoundTowardPositive, "1E-6176"},

	// Invalid and infinite cases.
	{"inv/zero × ∞", dec64, "0", "Infinity", "1", bid.RoundTiesToEven, "NaN"},
	{"inv/∞ × zero", dec64, "Infinity", "0E+5", "1", bid.RoundTiesToEven, "NaN"},
	{"inv/∞ × zero × NaN", dec64, "Infinity", "0", "NaN", bid.RoundTiesToEven, "NaN"},
	{"inv/zero × ∞ + ∞", dec128, "-0", "Infinity", "Infinity", bid.RoundTiesToEven, "NaN"},
	{"inv/cancel", dec64, "Infinity", "1", "-Infinity", bid.RoundTiesToEven, "NaN"},
	{"inv/cancel negative", dec128, "Infinity", "-1", "Infinity", bid.RoundTowardNegative, "NaN"},
	{"inv/cancel two infinities", dec64, "-Infinity", "-Infinity", "-Infinity", bid.RoundTiesToEven, "NaN"},
	{"inf/same", dec64, "Infinity", "-1", "-Infinity", bid.RoundTiesToEven, "-Infinity"},
	{"inf/finite z", dec128, "-Infinity", "Infinity", "1E+300", bid.RoundTiesToEven, "-Infinity"},
	{"inf/z", dec64, "1E+200", "1E+200", "-Infinity", bid.RoundTiesToEven, "-Infinity"},
	{"inf/z with zero product", dec64, "0", "1", "Infinity", bid.RoundTiesToEven, "Infinity"},
	{"nan/x", dec64, "NaN", "1", "1", bid.RoundTiesToEven, "NaN"},
	{"nan/y", dec128, "1", "sNaN", "1", bid.RoundTiesToEven, "NaN"},
	{"nan/z", dec64, "1", "1", "-NaN", bid.RoundTiesToEven, "-NaN"},
	{"nan/z with ∞", dec64, "Infinity", "1", "NaN", bid.RoundTiesToEven, "NaN"},
}

func TestFMADirected(t *testing.T) {
	for _, tt := range fmaTests {
		t.Run(tt.name, func(t *testing.T) {
			x, y, z := addOperand(t, tt.f, tt.x), addOperand(t, tt.f, tt.y), addOperand(t, tt.f, tt.z)
			want := addOperand(t, tt.f, tt.want)
			if got := (kernel{}).fma(tt.f, x, y, z, tt.mode); got != want {
				t.Errorf("FMA(%s, %s, %s, %s) = %s, want %s", tt.x, tt.y, tt.z, modeName(tt.mode), display(tt.f, got), tt.want)
			}
			if ref := (reference{}).fma(tt.f, x, y, z, tt.mode); ref != want {
				t.Errorf("reference FMA(%s, %s, %s, %s) = %s, want %s", tt.x, tt.y, tt.z, modeName(tt.mode), display(tt.f, ref), tt.want)
			}
		})
	}
}

// TestFMAAllModesAgainstReference runs every triple of fmaTests in every mode,
// whatever mode the table gave it.
func TestFMAAllModesAgainstReference(t *testing.T) {
	for _, tt := range fmaTests {
		x, y, z := addOperand(t, tt.f, tt.x), addOperand(t, tt.f, tt.y), addOperand(t, tt.f, tt.z)
		for _, m := range modes {
			if got, ref := (kernel{}).fma(tt.f, x, y, z, m), (reference{}).fma(tt.f, x, y, z, m); got != ref {
				t.Errorf("%s: FMA(%s, %s, %s, %s): kernel %s, reference %s", tt.name, tt.x, tt.y, tt.z, modeName(m), display(tt.f, got), display(tt.f, ref))
			}
		}
	}
}

// TestFMAGapSweep walks z through every alignment around the scaling limit,
// from each side, in every mode and with every sign, for coefficients chosen to
// make a difference: one digit, a whole format, a power of ten, and a run of
// nines that a borrow carries through. It is what a random draw reaches only by
// luck, since the limit is one exponent among thousands.
func TestFMAGapSweep(t *testing.T) {
	for _, f := range []*format{dec64, dec128} {
		nines := new(big.Int).Sub(pow10(f.prec), bigOne)
		half := new(big.Int).Mul(big.NewInt(5), pow10(f.prec-1))
		coeffs := []*big.Int{bigOne, big.NewInt(25), pow10(f.prec - 1), half, nines}
		limit := 2*f.prec + 6
		for _, xc := range coeffs {
			for _, yc := range coeffs {
				for _, zc := range coeffs {
					for gap := -limit; gap <= limit; gap++ {
						for _, neg := range []bool{false, true} {
							x := f.encode(value{kind: finite, coeff: xc, exp: 0})
							y := f.encode(value{kind: finite, coeff: yc, exp: 0})
							z := f.encode(value{kind: finite, neg: neg, coeff: zc, exp: gap})
							for _, m := range modes {
								if got, ref := (kernel{}).fma(f, x, y, z, m), (reference{}).fma(f, x, y, z, m); got != ref {
									t.Fatalf("%s: FMA(%s, %s, %s, %s): kernel %s, reference %s", f.name, display(f, x), display(f, y), display(f, z), modeName(m), display(f, got), display(f, ref))
								}
							}
						}
					}
				}
			}
		}
	}
}

// TestFMANonCanonical checks that a coefficient field above the largest reads
// as a zero of its sign and exponent, in each operand.
func TestFMANonCanonical(t *testing.T) {
	// The largest coefficient field that the second form can hold, above the
	// largest coefficient, at exponent 0.
	const bad64 = bid.Form2Mask64 | bid.Bias64<<bid.Form2ExpShift64 | (1<<bid.Form2CoeffBits64 - 1)
	one64, _ := bid.Pack64(false, 1, 0)
	seven64, _ := bid.Pack64(false, 7, 0)
	if got := bid.FMA64(bad64, one64, seven64, bid.RoundTiesToEven); got != seven64 {
		t.Errorf("FMA64(non-canonical, 1, 7) = %s, want 7", display(dec64, lo(got)))
	}
	if got := bid.FMA64(bad64, bid.Inf64, one64, bid.RoundTiesToEven); got != bid.NaN64 {
		t.Errorf("FMA64(non-canonical, Infinity, 1) = %s, want NaN", display(dec64, lo(got)))
	}
	if got, want := bid.FMA64(seven64, one64, bad64, bid.RoundTiesToEven), seven64; got != want {
		t.Errorf("FMA64(7, 1, non-canonical) = %s, want 7", display(dec64, lo(got)))
	}
}

// fmaFuzzOperands turns the raw inputs of a fuzz target into operands. Raw
// triples are nearly always far apart with a product out of range, so most
// shapes build finite operands from the raw bits and weight them to where FMA
// is hard:
//
//	0: raw, non-canonical encodings and specials included
//	1: z is about minus the product, rounded and then moved a few units
//	2: z sits a chosen distance from the product, in either direction,
//	   within or beyond the digits that scaling reaches
//	3: short factors whose product z cancels exactly or all but one unit
//
// Bit 2 of shape chooses small exponents, whose results stay in range, over
// exponents from the whole range of the format.
func fmaFuzzOperands(f *format, x, y, z bits, shape uint8, gap int16) (bits, bits, bits) {
	if shape&3 == 0 {
		return x, y, z
	}
	coeff := func(w bits, digits int) *big.Int {
		c := new(big.Int).SetUint64(w.Hi)
		c.Lsh(c, 64).Add(c, new(big.Int).SetUint64(w.Lo))
		c.Mod(c, pow10(digits))
		return c.Quo(c, pow10(int(w.Lo>>32%uint64(digits))))
	}
	exponent := func(w bits) int {
		// Both words, because a decimal64 has only the low one.
		e := w.Lo>>50 ^ w.Hi>>8
		if shape&4 != 0 {
			return int(int8(e)) % 16
		}
		return f.minExp + int(e%uint64(f.maxExp-f.minExp+1))
	}
	clamp := func(e int) int { return max(min(e, f.maxExp), f.minExp) }
	sign := func(w bits) bool { return (w.Hi^w.Lo)>>63 != 0 }

	digits := f.prec
	if shape&3 == 3 {
		digits = f.prec / 2
	}
	xv := value{kind: finite, neg: sign(x), coeff: coeff(x, digits), exp: exponent(x)}
	yv := value{kind: finite, neg: sign(y), coeff: coeff(y, digits), exp: exponent(y)}
	x, y = f.encode(xv), f.encode(yv)
	pneg := xv.neg != yv.neg
	pe := xv.exp + yv.exp

	switch shape & 3 {
	case 1:
		// The product rounded, negated and moved by a few units of its last
		// place.
		m := bid.RoundTiesToEven
		if gap&1 != 0 {
			m = bid.RoundTowardZero
		}
		p := f.decode(f.mul(x, y, m))
		if p.kind != finite {
			return x, y, f.encode(value{kind: finite, neg: !pneg, coeff: coeff(z, f.prec), exp: f.maxExp})
		}
		c := new(big.Int).Add(p.coeff, big.NewInt(int64(gap%3)))
		if c.Sign() < 0 || c.Cmp(pow10(f.prec)) >= 0 {
			c = p.coeff
		}
		return x, y, f.encode(value{kind: finite, neg: !p.neg, coeff: c, exp: p.exp})
	case 2:
		// Within the digits scaling reaches, and past them, on each side.
		d := int(gap) % (2*f.prec + 12)
		if shape&8 != 0 {
			d = int(gap)
		}
		return x, y, f.encode(value{kind: finite, neg: sign(z), coeff: coeff(z, f.prec), exp: clamp(pe + d)})
	}
	// A product short enough to scale, cancelled exactly or to within one
	// unit of the scaled product.
	p := new(big.Int).Mul(xv.coeff, yv.coeff)
	k := max(0, min(int(uint16(gap))%8, f.prec-len(p.String())))
	if p.Sign() == 0 {
		k = 0
	}
	c := new(big.Int).Mul(p, pow10(k))
	c.Add(c, big.NewInt(int64(gap%2)))
	if c.Sign() < 0 {
		c.SetInt64(0)
	}
	if c.Cmp(pow10(f.prec)) >= 0 {
		c.Quo(c, big.NewInt(10))
	}
	return x, y, f.encode(value{kind: finite, neg: !pneg, coeff: c, exp: clamp(pe - k)})
}

// FuzzFMA64 and FuzzFMA128 compare the kernel with the reference on the shapes
// of fmaFuzzOperands in every mode.
func FuzzFMA64(f *testing.F) {
	enc := func(s string) uint64 { x, _ := dec64.parse(s, bid.RoundTiesToEven); return x.Lo }
	for _, s := range fmaTests {
		if s.f == dec64 {
			f.Add(enc(s.x), enc(s.y), enc(s.z), uint8(0), int16(0), uint8(0))
		}
	}
	for shape := range uint8(16) {
		f.Add(uint64(0x1234567890ABCDEF), uint64(0xFEDCBA0987654321), uint64(0x0F1E2D3C4B5A6978), shape, int16(35), uint8(shape%5))
		f.Add(uint64(0x31C000000000007B), uint64(0x31C00000000001C8), uint64(0x31C0000000000315), shape, int16(-37), uint8(shape%5))
	}
	f.Fuzz(func(t *testing.T, x, y, z uint64, shape uint8, gap int16, mode uint8) {
		m := bid.RoundingDirection(mode)
		a, b, c := fmaFuzzOperands(dec64, lo(x), lo(y), lo(z), shape, gap)
		got, want := bid.FMA64(a.Lo, b.Lo, c.Lo, m), reference{}.fma(dec64, a, b, c, m).Lo
		if got != want {
			t.Errorf("x=%s y=%s z=%s %s: kernel %s, reference %s", display(dec64, a), display(dec64, b), display(dec64, c), modeName(m), display(dec64, lo(got)), display(dec64, lo(want)))
		}
	})
}

func FuzzFMA128(f *testing.F) {
	enc := func(s string) bits { x, _ := dec128.parse(s, bid.RoundTiesToEven); return x }
	for _, s := range fmaTests {
		if s.f == dec128 {
			x, y, z := enc(s.x), enc(s.y), enc(s.z)
			f.Add(x.Hi, x.Lo, y.Hi, y.Lo, z.Hi, z.Lo, uint8(0), int16(0), uint8(0))
		}
	}
	for shape := range uint8(16) {
		f.Add(uint64(0x123456789ABCDEF0), uint64(0xFEDCBA0987654321), uint64(0x0F1E2D3C4B5A6978), uint64(0x1122334455667788), uint64(0x8877665544332211), uint64(0xA5A5A5A55A5A5A5A), shape, int16(71), uint8(shape%5))
		f.Add(uint64(0x3040000000000000), uint64(123), uint64(0x3040000000000000), uint64(456), uint64(0x3040000000000000), uint64(789), shape, int16(-73), uint8(shape%5))
	}
	f.Fuzz(func(t *testing.T, xh, xl, yh, yl, zh, zl uint64, shape uint8, gap int16, mode uint8) {
		m := bid.RoundingDirection(mode)
		a, b, c := fmaFuzzOperands(dec128, bits{Hi: xh, Lo: xl}, bits{Hi: yh, Lo: yl}, bits{Hi: zh, Lo: zl}, shape, gap)
		got, want := bid.FMA128(a, b, c, m), reference{}.fma(dec128, a, b, c, m)
		if got != want {
			t.Errorf("x=%s y=%s z=%s %s: kernel %s, reference %s", display(dec128, a), display(dec128, b), display(dec128, c), modeName(m), display(dec128, got), display(dec128, want))
		}
	})
}

// TestFMAWordPath drives the word fast path of fmaLong64 and ubdFMALong128
// at its bounds against the reference: coefficients of x and y whose
// product sits on both sides of a word (2^32-1 squared fits, 2^32 squared
// does not), word coefficients of z up to the largest and one past it, gaps
// between the product's exponent and z's on both sides of maxWordGap and in
// both directions, exponents at both ends of each format so that the
// product's exponent leaves the format, both signs of the product and of z,
// and every mode; and, for every gap the path aligns across, the exact
// cancellation whose zero takes its sign from the mode.
func TestFMAWordPath(t *testing.T) {
	var k kernel
	xcs := []string{"1", "7", "4294967295", "4294967296", "9999999999", "9007199254740992", "9999999999999999", "18446744073709551615"}
	ycs := []string{"0", "1", "3", "4294967295", "4294967296", "9999999999"}
	zcs := []string{"0", "1", "5", "99999", "9999999999999999", "9999999999999999999", "18446744073709551615", "18446744073709551616"}
	gaps := []int{0, 1, 2, 14, 15, 18, 19, 20, 21, 40}
	for _, f := range []*format{dec64, dec128} {
		n := 0
		check := func(x, y, z bits, m bid.RoundingDirection) {
			n++
			if got, want := k.fma(f, x, y, z, m), f.fma(x, y, z, m); got != want {
				t.Fatalf("%s fma(%s, %s, %s, %s) = %s, want %s", f.name, f.format(x), f.format(y), f.format(z), modeName(m), f.format(got), f.format(want))
			}
		}
		for _, xc := range xcs {
			for _, xe := range []int{f.minExp, 0, f.maxExp - 20, f.maxExp} {
				for _, xneg := range []bool{false, true} {
					x, ok := wordOperand(f, xneg, xc, xe)
					if !ok {
						continue
					}
					for _, yc := range ycs {
						for _, ye := range []int{0, -1} {
							y, ok := wordOperand(f, false, yc, ye)
							if !ok {
								continue
							}
							pe := xe + ye
							for _, g := range gaps {
								for _, ze := range []int{pe - g, pe + g} {
									for _, zc := range zcs {
										for _, zneg := range []bool{false, true} {
											z, ok := wordOperand(f, zneg, zc, ze)
											if !ok {
												continue
											}
											for _, m := range allModes {
												check(x, y, z, m)
											}
										}
									}
									// The product, scaled to z's exponent when that is
									// the smaller, as z of either sign: an exact
									// cancellation or a doubling.
									if p := f.decode(f.mul(x, y, bid.RoundTiesToEven)); p.kind == finite && ze <= pe && pe-ze <= 19 {
										c := new(big.Int).Mul(p.coeff, pow10(pe-ze))
										if digits(c) <= f.prec && ze >= f.minExp {
											for _, zneg := range []bool{false, true} {
												z := f.encode(value{kind: finite, neg: zneg, coeff: c, exp: ze})
												for _, m := range allModes {
													check(x, y, z, m)
												}
											}
										}
									}
								}
							}
						}
					}
				}
			}
		}
		t.Logf("%s: %d cases", f.name, n)
	}
}

// TestFMAWide drives ubdFMASlow128, through FMA128, the fused multiply-add
// of operands of which one at least has two words, with z at the exponent
// of the product or above it, against the reference in every mode and for
// every combination of signs:
//
//   - x, y and z of every pairing of short, word-sized and full lengths;
//   - z from two places below the product, which the path refuses, through
//     every distance it takes, to beyond the last, 38;
//   - a z that cancels the product to a few digits, to one and to nothing,
//     and one that exceeds it, so that the sum takes its sign;
//   - ties: a product with a run of zeros under its 34 digits and a z that
//     is a five in the first of them, and one unit either side of that;
//   - sums of 34 digits and fewer, which are exact, and of 73, beyond the
//     powers that divide;
//   - exponents at both ends of the range, where the path must refuse
//     rather than encode;
//   - an operand whose coefficient is not canonical, which is a zero.
func TestFMAWide(t *testing.T) {
	var k kernel
	f := dec128
	p := f.prec
	rng := rand.New(rand.NewPCG(*seedFlag, streamSeed("fmawide")))
	check := func(xc, yc, zc *big.Int, xe, ye, ze int) {
		if xc.Sign() < 0 || yc.Sign() < 0 || zc.Sign() < 0 || xc.Cmp(f.maxCoeff) > 0 || yc.Cmp(f.maxCoeff) > 0 || zc.Cmp(f.maxCoeff) > 0 ||
			xe < f.minExp || xe > f.maxExp || ye < f.minExp || ye > f.maxExp || ze < f.minExp || ze > f.maxExp {
			return
		}
		for signs := 0; signs < 8; signs++ {
			x := f.encode(value{kind: finite, neg: signs&1 != 0, coeff: xc, exp: xe})
			y := f.encode(value{kind: finite, neg: signs&2 != 0, coeff: yc, exp: ye})
			z := f.encode(value{kind: finite, neg: signs&4 != 0, coeff: zc, exp: ze})
			for _, m := range allModes {
				if got, want := k.fma(f, x, y, z, m), f.fma(x, y, z, m); got != want {
					t.Fatalf("fma(%s, %s, %s, %s) = %s, want %s", f.format(x), f.format(y), f.format(z), modeName(m), f.format(got), f.format(want))
				}
			}
		}
	}
	lengths := []int{1, 7, 19, 20, 21, 33, 34}
	gaps := []int{-2, -1, 0, 1, 2, 5, 17, 33, 34, 37, 38, 39, 40}
	rounds := 1
	if *longTest {
		rounds = 20
	}
	for range rounds {
		for _, dx := range lengths {
			for _, dy := range lengths {
				if dx < 20 && dy < 20 {
					continue // operands of one word each are not this path's
				}
				xc, yc := randDigits(rng, dx), randDigits(rng, dy)
				prod := new(big.Int).Mul(xc, yc)
				for _, g := range gaps {
					for _, dz := range lengths {
						check(xc, yc, randDigits(rng, dz), -10, -12, -22+g)
					}
					// z cancels the product, to within a few units of
					// its own last place, and exceeds it.
					if g >= 0 {
						q := new(big.Int).Quo(prod, pow10(g))
						for _, d := range []int64{-3, -1, 0, 1, 3, 1000} {
							check(xc, yc, new(big.Int).Add(q, big.NewInt(d)), -10, -12, -22+g)
						}
					}
					// The ends of the range.
					check(xc, yc, randDigits(rng, p), f.maxExp, 0, f.maxExp)
					check(xc, yc, randDigits(rng, p), f.minExp, 0, min(f.minExp+g, f.maxExp))
					check(xc, yc, randDigits(rng, p), f.maxExp-dx, dx-dy, min(f.maxExp-dy+g, f.maxExp))
				}
			}
		}
		// A z, and an x, whose coefficient is not canonical and reads
		// as zero, at the exponent of the product and above it.
		for _, g := range []int{0, 3, 20} {
			xc, yc := randDigits(rng, p), randDigits(rng, p)
			bad := toUint128(pow10(p))
			bad.Hi |= uint64(bid.Bias128-22+g) << bid.ExpShift128
			x := f.encode(value{kind: finite, coeff: xc, exp: -10})
			y := f.encode(value{kind: finite, coeff: yc, exp: -12})
			z := f.encode(value{kind: finite, coeff: randDigits(rng, p), exp: -22 + g})
			for _, m := range allModes {
				for _, ops := range [][3]bits{{x, y, bad}, {bad, y, z}, {x, bad, z}} {
					if got, want := k.fma(f, ops[0], ops[1], ops[2], m), f.fma(ops[0], ops[1], ops[2], m); got != want {
						t.Fatalf("fma(%s, %s, %s, %s) = %s, want %s", f.format(ops[0]), f.format(ops[1]), f.format(ops[2]), modeName(m), f.format(got), f.format(want))
					}
				}
			}
		}
		// Ties. x × 10^j has j zeros under the digits of x; a five in the
		// first of them is half a unit of the 34th digit when x has 34.
		for _, dx := range []int{34, 33, 30} {
			xc := randDigits(rng, dx)
			for j := p + 1 - dx; j <= 19; j++ {
				drop := dx + j - p // digits the sum loses
				half := new(big.Int).Mul(big.NewInt(5), pow10(drop-1))
				for _, d := range []int64{-1, 0, 1} {
					zc := new(big.Int).Add(half, big.NewInt(d))
					check(xc, pow10(j), zc, -5, -7, -12)
					check(new(big.Int).Add(xc, big.NewInt(1)), pow10(j), zc, -5, -7, -12)
				}
			}
		}
	}
}
