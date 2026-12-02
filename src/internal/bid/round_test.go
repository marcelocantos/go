// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"internal/bid"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The boundary cases of the rounding routine, each a named entry with the
// result derived by hand from the contract and checked, in addition,
// against the reference model. The differential test TestKernel and the
// conformance vectors cover the bulk; these are the places where an
// implementation error passes ordinary tests: the fold-down edge at Emax,
// Emin minus the precision, ties in every mode, a carry out of the top
// digit, the overflow that a tie produces, and the sign of a zero under a
// directed mode.
var roundBoundaryTests = []struct {
	name   string
	f      *format
	neg    bool
	coeff  string // decimal digits of the coefficient
	exp    int
	sticky bool
	mode   bid.RoundingDirection
	want   string // the character form of the result
	status bid.Status
}{
	// Emax with fold-down room: the exponent exceeds MaxExp and the
	// coefficient has room for the zeros that bring it back.
	{"emax/fold-down room", dec64, false, "1", 370, false, bid.RoundTiesToEven, "1.0E+370", bid.Exact},
	{"emax/fold-down fills precision", dec64, false, "1", 384, false, bid.RoundTiesToEven, "1.000000000000000E+384", bid.Exact},
	{"emax/fold-down 15 zeros", dec64, false, "9", 384, false, bid.RoundTowardZero, "9.000000000000000E+384", bid.Exact},
	{"emax/largest finite exact", dec64, false, "9999999999999999", 369, false, bid.RoundTiesToEven, "9.999999999999999E+384", bid.Exact},
	// Emax without fold-down room: a full coefficient one place too high,
	// and a one-digit coefficient one place beyond the room.
	{"emax/no room even", dec64, false, "9999999999999999", 370, false, bid.RoundTiesToEven, "Infinity", bid.Inexact | bid.Overflow},
	{"emax/no room zero", dec64, false, "9999999999999999", 370, false, bid.RoundTowardZero, "9.999999999999999E+384", bid.Inexact | bid.Overflow},
	{"emax/no room negative up", dec64, true, "9999999999999999", 370, false, bid.RoundTowardPositive, "-9.999999999999999E+384", bid.Inexact | bid.Overflow},
	{"emax/no room negative down", dec64, true, "9999999999999999", 370, false, bid.RoundTowardNegative, "-Infinity", bid.Inexact | bid.Overflow},
	{"emax/one beyond fold-down", dec64, false, "1", 385, false, bid.RoundTiesToEven, "Infinity", bid.Inexact | bid.Overflow},
	{"emax/one beyond fold-down zero", dec64, false, "1", 385, false, bid.RoundTowardZero, "9.999999999999999E+384", bid.Inexact | bid.Overflow},
	{"emax/one beyond fold-down down", dec64, false, "1", 385, false, bid.RoundTowardNegative, "9.999999999999999E+384", bid.Inexact | bid.Overflow},
	{"emax/inexact lands on MaxExp", dec64, false, "12345678901234567", 368, false, bid.RoundTiesToEven, "1.234567890123457E+384", bid.Inexact},
	{"emax/inexact one past MaxExp", dec64, false, "12345678901234567", 369, false, bid.RoundTiesToEven, "Infinity", bid.Inexact | bid.Overflow},
	{"emax/far exponent", dec64, false, "1", math.MaxInt, false, bid.RoundTowardZero, "9.999999999999999E+384", bid.Inexact | bid.Overflow},
	// Emin minus the precision: exponent MinExp - Precision, where a
	// coefficient of exactly Precision+1 digits is an exact shift.
	{"emin-prec/one digit", dec64, false, "1", -414, false, bid.RoundTiesToEven, "0E-398", bid.Inexact | bid.Underflow},
	{"emin-prec/one digit up", dec64, false, "1", -414, false, bid.RoundTowardPositive, "1E-398", bid.Inexact | bid.Underflow},
	{"emin-prec/exact shift", dec64, false, "10000000000000000", -414, false, bid.RoundTiesToEven, "1E-398", bid.Exact},
	{"emin-prec/exact shift to three digits", dec64, false, "10000000000000000000", -414, false, bid.RoundTiesToEven, "1.000E-395", bid.Exact},
	{"emin-prec/inexact shift", dec64, false, "10000000000000001", -414, false, bid.RoundTiesToEven, "1E-398", bid.Inexact | bid.Underflow},
	{"emin-prec/inexact shift up", dec64, false, "10000000000000001", -414, false, bid.RoundTowardPositive, "2E-398", bid.Inexact | bid.Underflow},
	{"emin-prec/half of the smallest", dec64, false, "50000000000000000", -415, false, bid.RoundTiesToEven, "0E-398", bid.Inexact | bid.Underflow},
	{"emin-prec/half of the smallest away", dec64, false, "50000000000000000", -415, false, bid.RoundTiesToAway, "1E-398", bid.Inexact | bid.Underflow},
	{"emin-prec/far exponent", dec64, false, "1", math.MinInt, false, bid.RoundTowardPositive, "1E-398", bid.Inexact | bid.Underflow},
	{"emin-prec/far exponent even", dec64, false, "18446744073709551615", math.MinInt, false, bid.RoundTiesToEven, "0E-398", bid.Inexact | bid.Underflow},
	// Ties in each mode, both signs.
	{"tie/even", dec64, false, "12345678901234565", 0, false, bid.RoundTiesToEven, "1.234567890123456E+16", bid.Inexact},
	{"tie/away", dec64, false, "12345678901234565", 0, false, bid.RoundTiesToAway, "1.234567890123457E+16", bid.Inexact},
	{"tie/zero", dec64, false, "12345678901234565", 0, false, bid.RoundTowardZero, "1.234567890123456E+16", bid.Inexact},
	{"tie/up", dec64, false, "12345678901234565", 0, false, bid.RoundTowardPositive, "1.234567890123457E+16", bid.Inexact},
	{"tie/down", dec64, false, "12345678901234565", 0, false, bid.RoundTowardNegative, "1.234567890123456E+16", bid.Inexact},
	{"tie/even negative", dec64, true, "12345678901234565", 0, false, bid.RoundTiesToEven, "-1.234567890123456E+16", bid.Inexact},
	{"tie/away negative", dec64, true, "12345678901234565", 0, false, bid.RoundTiesToAway, "-1.234567890123457E+16", bid.Inexact},
	{"tie/zero negative", dec64, true, "12345678901234565", 0, false, bid.RoundTowardZero, "-1.234567890123456E+16", bid.Inexact},
	{"tie/up negative", dec64, true, "12345678901234565", 0, false, bid.RoundTowardPositive, "-1.234567890123456E+16", bid.Inexact},
	{"tie/down negative", dec64, true, "12345678901234565", 0, false, bid.RoundTowardNegative, "-1.234567890123457E+16", bid.Inexact},
	{"tie/even to odd neighbour above", dec64, false, "12345678901234575", 0, false, bid.RoundTiesToEven, "1.234567890123458E+16", bid.Inexact},
	{"tie/broken by sticky", dec64, false, "12345678901234565", 0, true, bid.RoundTiesToEven, "1.234567890123457E+16", bid.Inexact},
	{"tie/two digits dropped", dec64, false, "1234567890123456500", 0, false, bid.RoundTiesToEven, "1.234567890123456E+18", bid.Inexact},
	{"tie/two digits dropped above", dec64, false, "1234567890123456501", 0, false, bid.RoundTiesToEven, "1.234567890123457E+18", bid.Inexact},
	// Subnormal ties.
	{"subnormal tie/even up", dec64, false, "15", -399, false, bid.RoundTiesToEven, "2E-398", bid.Inexact | bid.Underflow},
	{"subnormal tie/even down", dec64, false, "25", -399, false, bid.RoundTiesToEven, "2E-398", bid.Inexact | bid.Underflow},
	{"subnormal tie/away", dec64, false, "25", -399, false, bid.RoundTiesToAway, "3E-398", bid.Inexact | bid.Underflow},
	{"subnormal tie/zero", dec64, false, "25", -399, false, bid.RoundTowardZero, "2E-398", bid.Inexact | bid.Underflow},
	{"subnormal tie/up", dec64, false, "25", -399, false, bid.RoundTowardPositive, "3E-398", bid.Inexact | bid.Underflow},
	{"subnormal tie/down", dec64, false, "25", -399, false, bid.RoundTowardNegative, "2E-398", bid.Inexact | bid.Underflow},
	{"subnormal tie/down negative", dec64, true, "25", -399, false, bid.RoundTowardNegative, "-3E-398", bid.Inexact | bid.Underflow},
	{"subnormal tie/smallest even", dec64, false, "5", -399, false, bid.RoundTiesToEven, "0E-398", bid.Inexact | bid.Underflow},
	{"subnormal tie/smallest away", dec64, false, "5", -399, false, bid.RoundTiesToAway, "1E-398", bid.Inexact | bid.Underflow},
	{"subnormal/rounds up to normal", dec64, false, "9999999999999999", -399, false, bid.RoundTiesToEven, "1.000000000000000E-383", bid.Inexact | bid.Underflow},
	{"subnormal/truncates below normal", dec64, false, "9999999999999999", -399, false, bid.RoundTowardZero, "9.99999999999999E-384", bid.Inexact | bid.Underflow},
	{"subnormal/exact", dec64, false, "123456789", -398, false, bid.RoundTiesToEven, "1.23456789E-390", bid.Exact},
	{"subnormal/exact at exp above MinExp", dec64, false, "5", -397, false, bid.RoundTiesToEven, "5E-397", bid.Exact},
	{"subnormal/sticky pads to MinExp", dec64, false, "5", -397, true, bid.RoundTowardPositive, "5.1E-397", bid.Inexact | bid.Underflow},
	// A carry out of the top digit.
	{"carry/9999999999999999.5", dec64, false, "99999999999999995", -1, false, bid.RoundTiesToEven, "1.000000000000000E+16", bid.Inexact},
	{"carry/9999999999999999.5 away", dec64, false, "99999999999999995", -1, false, bid.RoundTiesToAway, "1.000000000000000E+16", bid.Inexact},
	{"carry/9999999999999999.5 zero", dec64, false, "99999999999999995", -1, false, bid.RoundTowardZero, "9999999999999999", bid.Inexact},
	{"carry/9999999999999999.4 even", dec64, false, "99999999999999994", -1, false, bid.RoundTiesToEven, "9999999999999999", bid.Inexact},
	{"carry/sticky up", dec64, false, "9999999999999999", 0, true, bid.RoundTowardPositive, "1.000000000000000E+16", bid.Inexact},
	{"carry/subnormal to full precision", dec64, false, "9999999999999995", -399, false, bid.RoundTiesToEven, "1.000000000000000E-383", bid.Inexact | bid.Underflow},
	// The overflow that a tie produces: 9999999999999999E369 + 5E353.
	{"overflow at tie/even", dec64, false, "99999999999999995", 368, false, bid.RoundTiesToEven, "Infinity", bid.Inexact | bid.Overflow},
	{"overflow at tie/away", dec64, false, "99999999999999995", 368, false, bid.RoundTiesToAway, "Infinity", bid.Inexact | bid.Overflow},
	{"overflow at tie/zero", dec64, false, "99999999999999995", 368, false, bid.RoundTowardZero, "9.999999999999999E+384", bid.Inexact},
	{"overflow at tie/up", dec64, false, "99999999999999995", 368, false, bid.RoundTowardPositive, "Infinity", bid.Inexact | bid.Overflow},
	{"overflow at tie/down", dec64, false, "99999999999999995", 368, false, bid.RoundTowardNegative, "9.999999999999999E+384", bid.Inexact},
	{"overflow at tie/even negative", dec64, true, "99999999999999995", 368, false, bid.RoundTiesToEven, "-Infinity", bid.Inexact | bid.Overflow},
	{"overflow at tie/up negative", dec64, true, "99999999999999995", 368, false, bid.RoundTowardPositive, "-9.999999999999999E+384", bid.Inexact},
	{"overflow at tie/below tie", dec64, false, "99999999999999994", 368, false, bid.RoundTiesToEven, "9.999999999999999E+384", bid.Inexact},
	{"overflow at tie/sticky", dec64, false, "9999999999999999", 369, true, bid.RoundTowardPositive, "Infinity", bid.Inexact | bid.Overflow},
	// The sign of a zero: exact zeros keep it; inexact results that round
	// to zero keep the sign of the exact value in every mode.
	{"zero sign/exact negative", dec64, true, "0", 5, false, bid.RoundTowardPositive, "-0E+5", bid.Exact},
	{"zero sign/exact negative down", dec64, true, "0", 5, false, bid.RoundTowardNegative, "-0E+5", bid.Exact},
	{"zero sign/exact positive down", dec64, false, "0", 5, false, bid.RoundTowardNegative, "0E+5", bid.Exact},
	{"zero sign/negative tiny up", dec64, true, "1", -399, false, bid.RoundTowardPositive, "-0E-398", bid.Inexact | bid.Underflow},
	{"zero sign/negative tiny down", dec64, true, "1", -399, false, bid.RoundTowardNegative, "-1E-398", bid.Inexact | bid.Underflow},
	{"zero sign/negative tiny zero", dec64, true, "1", -399, false, bid.RoundTowardZero, "-0E-398", bid.Inexact | bid.Underflow},
	{"zero sign/negative tiny even", dec64, true, "1", -399, false, bid.RoundTiesToEven, "-0E-398", bid.Inexact | bid.Underflow},
	{"zero sign/positive tiny down", dec64, false, "1", -399, false, bid.RoundTowardNegative, "0E-398", bid.Inexact | bid.Underflow},
	{"zero sign/negative sticky zero up", dec64, true, "0", 0, true, bid.RoundTowardPositive, "-0E-398", bid.Inexact | bid.Underflow},
	{"zero sign/negative sticky zero down", dec64, true, "0", 0, true, bid.RoundTowardNegative, "-1E-398", bid.Inexact | bid.Underflow},
	{"zero sign/sticky zero at huge exponent", dec64, false, "0", 1000, true, bid.RoundTowardPositive, "1E-398", bid.Inexact | bid.Underflow},
	{"zero sign/sticky zero at huge exponent even", dec64, false, "0", 1000, true, bid.RoundTiesToEven, "0E-398", bid.Inexact | bid.Underflow},
	// Exponent of exact zeros: clamped into the format.
	{"zero exp/above", dec64, false, "0", 400, false, bid.RoundTiesToEven, "0E+369", bid.Exact},
	{"zero exp/below", dec64, true, "0", -500, false, bid.RoundTiesToEven, "-0E-398", bid.Exact},
	{"zero exp/max int", dec64, false, "0", math.MaxInt, false, bid.RoundTiesToEven, "0E+369", bid.Exact},
	{"zero exp/min int", dec64, false, "0", math.MinInt, false, bid.RoundTiesToEven, "0E-398", bid.Exact},
	// Sticky with no digit discarded: the arbitrarily small fraction.
	{"sticky/even pads", dec64, false, "1", 0, true, bid.RoundTiesToEven, "1.000000000000000", bid.Inexact},
	{"sticky/up moves", dec64, false, "1", 0, true, bid.RoundTowardPositive, "1.000000000000001", bid.Inexact},
	{"sticky/down negative moves", dec64, true, "1", 0, true, bid.RoundTowardNegative, "-1.000000000000001", bid.Inexact},
	{"sticky/full precision up", dec64, false, "1234567890123456", 0, true, bid.RoundTowardPositive, "1234567890123457", bid.Inexact},
	// A 64-bit coefficient wider than the precision.
	{"wide/max uint64 even", dec64, false, "18446744073709551615", 0, false, bid.RoundTiesToEven, "1.844674407370955E+19", bid.Inexact},
	{"wide/max uint64 up", dec64, false, "18446744073709551615", 0, false, bid.RoundTowardPositive, "1.844674407370956E+19", bid.Inexact},
	// decimal128 at the same edges.
	{"128/emax fold-down room", dec128, false, "1", 6112, false, bid.RoundTiesToEven, "1.0E+6112", bid.Exact},
	{"128/emax fold-down fills precision", dec128, false, "1", 6144, false, bid.RoundTiesToEven, "1.000000000000000000000000000000000E+6144", bid.Exact},
	{"128/emax one beyond", dec128, false, "1", 6145, false, bid.RoundTiesToEven, "Infinity", bid.Inexact | bid.Overflow},
	{"128/emax one beyond zero", dec128, false, "1", 6145, false, bid.RoundTowardZero, "9.999999999999999999999999999999999E+6144", bid.Inexact | bid.Overflow},
	{"128/emax no room", dec128, false, "9999999999999999999999999999999999", 6112, false, bid.RoundTowardNegative, "9.999999999999999999999999999999999E+6144", bid.Inexact | bid.Overflow},
	{"128/emin-prec one digit", dec128, false, "1", -6210, false, bid.RoundTiesToEven, "0E-6176", bid.Inexact | bid.Underflow},
	{"128/emin-prec one digit up", dec128, false, "1", -6210, false, bid.RoundTowardPositive, "1E-6176", bid.Inexact | bid.Underflow},
	{"128/emin-prec exact shift", dec128, false, "10000000000000000000000000000000000", -6210, false, bid.RoundTiesToEven, "1E-6176", bid.Exact},
	{"128/tie even", dec128, false, "12345678901234567890123456789012345", 0, false, bid.RoundTiesToEven, "1.234567890123456789012345678901234E+34", bid.Inexact},
	{"128/tie away", dec128, false, "12345678901234567890123456789012345", 0, false, bid.RoundTiesToAway, "1.234567890123456789012345678901235E+34", bid.Inexact},
	{"128/tie down negative", dec128, true, "12345678901234567890123456789012345", 0, false, bid.RoundTowardNegative, "-1.234567890123456789012345678901235E+34", bid.Inexact},
	{"128/carry", dec128, false, "99999999999999999999999999999999995", -1, false, bid.RoundTiesToEven, "1.000000000000000000000000000000000E+34", bid.Inexact},
	{"128/overflow at tie even", dec128, false, "99999999999999999999999999999999995", 6110, false, bid.RoundTiesToEven, "Infinity", bid.Inexact | bid.Overflow},
	{"128/overflow at tie zero", dec128, false, "99999999999999999999999999999999995", 6110, false, bid.RoundTowardZero, "9.999999999999999999999999999999999E+6144", bid.Inexact},
	{"128/subnormal tie", dec128, false, "25", -6177, false, bid.RoundTiesToEven, "2E-6176", bid.Inexact | bid.Underflow},
	{"128/subnormal tie away", dec128, false, "25", -6177, false, bid.RoundTiesToAway, "3E-6176", bid.Inexact | bid.Underflow},
	{"128/negative tiny up", dec128, true, "1", -6177, false, bid.RoundTowardPositive, "-0E-6176", bid.Inexact | bid.Underflow},
	{"128/full 128-bit coefficient", dec128, false, "340282366920938463463374607431768211455", 0, false, bid.RoundTiesToEven, "3.402823669209384634633746074317682E+38", bid.Inexact},
	{"128/full 128-bit coefficient up", dec128, false, "340282366920938463463374607431768211455", 0, false, bid.RoundTowardPositive, "3.402823669209384634633746074317683E+38", bid.Inexact},
	{"128/zero exp clamp", dec128, true, "0", -7000, false, bid.RoundTiesToEven, "-0E-6176", bid.Exact},
}

func roundCoeff(t testing.TB, digits string) bid.Uint128 {
	c, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		t.Fatalf("bad coefficient %q", digits)
	}
	return toUint128(c)
}

func TestRoundBoundaries(t *testing.T) {
	for _, tt := range roundBoundaryTests {
		t.Run(tt.f.name+"/"+tt.name, func(t *testing.T) {
			c := roundCoeff(t, tt.coeff)
			got, st := kernel{}.round(tt.f, tt.neg, c, tt.exp, tt.sticky, tt.mode)
			if s := display(tt.f, got); s != tt.want || st != tt.status {
				t.Errorf("Round(%t, %s, %d, %t, %s) = %s, %v; want %s, %v", tt.neg, tt.coeff, tt.exp, tt.sticky, modeName(tt.mode), s, st, tt.want, tt.status)
			}
			ref, rst := reference{}.round(tt.f, tt.neg, c, tt.exp, tt.sticky, tt.mode)
			if ref != got || rst != st {
				t.Errorf("Round(%t, %s, %d, %t, %s): kernel %s, %v; reference %s, %v", tt.neg, tt.coeff, tt.exp, tt.sticky, modeName(tt.mode), display(tt.f, got), st, display(tt.f, ref), rst)
			}
			if tt.f == dec64 && !bid.IsCanonical64(got.Lo) || tt.f == dec128 && !bid.IsCanonical128(got) {
				t.Errorf("Round(%t, %s, %d, %t, %s) = %#x is not canonical", tt.neg, tt.coeff, tt.exp, tt.sticky, modeName(tt.mode), got)
			}
		})
	}
}

// TestRoundAllModesAgainstReference runs every boundary coefficient and
// exponent under all five modes and both signs, with and without the
// sticky bit, against the reference: the table above fixes one mode per
// line, and this covers the rest.
func TestRoundAllModesAgainstReference(t *testing.T) {
	modes := []bid.RoundingDirection{bid.RoundTiesToEven, bid.RoundTiesToAway, bid.RoundTowardZero, bid.RoundAwayFromZero, bid.RoundTowardPositive, bid.RoundTowardNegative, bid.RoundingDirection(7)}
	for _, tt := range roundBoundaryTests {
		c := roundCoeff(t, tt.coeff)
		for _, neg := range []bool{false, true} {
			for _, sticky := range []bool{false, true} {
				for _, m := range modes {
					got, st := kernel{}.round(tt.f, neg, c, tt.exp, sticky, m)
					ref, rst := reference{}.round(tt.f, neg, c, tt.exp, sticky, m)
					if got != ref || st != rst {
						t.Errorf("%s: Round(%t, %s, %d, %t, %s): kernel %s, %v; reference %s, %v", tt.f.name, neg, tt.coeff, tt.exp, sticky, modeName(m), display(tt.f, got), st, display(tt.f, ref), rst)
					}
				}
			}
		}
	}
}

func FuzzRound64(f *testing.F) {
	f.Add(false, uint64(1), int64(0), false, uint8(0))
	f.Add(false, uint64(99999999999999995), int64(368), false, uint8(0))
	f.Add(true, uint64(25), int64(-399), false, uint8(1))
	f.Add(false, uint64(1), int64(385), false, uint8(2))
	f.Add(true, uint64(0), int64(0), true, uint8(3))
	f.Add(false, uint64(math.MaxUint64), int64(math.MinInt64), true, uint8(4))
	f.Fuzz(func(t *testing.T, neg bool, coeff uint64, exp int64, sticky bool, mode uint8) {
		m := bid.RoundingDirection(mode)
		got, st := bid.Round64(neg, coeff, int(exp), sticky, m)
		want, wst := reference{}.round(dec64, neg, bid.Uint128{Lo: coeff}, int(exp), sticky, m)
		if got != want.Lo || st != wst {
			t.Errorf("Round64(%t, %d, %d, %t, %s) = %s, %v; reference %s, %v", neg, coeff, exp, sticky, modeName(m), display(dec64, lo(got)), st, display(dec64, want), wst)
		}
	})
}

func FuzzRound128(f *testing.F) {
	f.Add(false, uint64(0), uint64(1), int64(0), false, uint8(0))
	f.Add(false, uint64(0x4ee2d6d415b85ac), uint64(0xef8100000000000b), int64(6110), false, uint8(0))
	f.Add(true, uint64(0), uint64(25), int64(-6177), false, uint8(1))
	f.Add(false, uint64(0), uint64(1), int64(6145), false, uint8(2))
	f.Add(true, uint64(0), uint64(0), int64(0), true, uint8(3))
	f.Add(false, uint64(math.MaxUint64), uint64(math.MaxUint64), int64(math.MaxInt64), true, uint8(4))
	f.Fuzz(func(t *testing.T, neg bool, hi, lo uint64, exp int64, sticky bool, mode uint8) {
		m := bid.RoundingDirection(mode)
		c := bid.Uint128{Hi: hi, Lo: lo}
		got, st := bid.Round128(neg, c, int(exp), sticky, m)
		want, wst := reference{}.round(dec128, neg, c, int(exp), sticky, m)
		if got != want || st != wst {
			t.Errorf("Round128(%t, %s, %d, %t, %s) = %s, %v; reference %s, %v", neg, fromUint128(c), exp, sticky, modeName(m), display(dec128, got), st, display(dec128, want), wst)
		}
	})
}

// TestRoundIsTheOnlyPacker enforces the fourth criterion of the rounding
// routine by reading the package source: the raw encoders Pack64 and
// Pack128 are called only by pack64 and the exact fast paths; pack64 is
// called only by round64, roundFinite64, overflow64 and roundFace64; and
// the field layout constants that would let a function assemble an
// encoding by hand are referenced only in encoding.go. The exact fast
// paths that round64's comment enumerates are the allowlist here; a new
// one is added to both or the test fails. So is roundFace64, the
// face-value rounding of a swamped or aligned addend and of an inexact
// quotient, and addLong64, divLong64 and addSlow64, its only callers.
func TestRoundIsTheOnlyPacker(t *testing.T) {
	// Callers of the raw encoder.
	// Widen, the DPD decoders and the 128-bit integer conversions are exact
	// fast paths: see the end of round64's comment.
	rawPackers := map[string]bool{"pack64": true, "Widen": true,
		"BIDFromDPD64": true, "BIDFromDPD128": true,
		"Int64To128": true, "Uint64To128": true}
	// Callers of pack64, the checked encoder: the rounding routine, its
	// overflow result and the face-value rounding (no exact fast path
	// uses the checked encoder).
	checkedPackers := map[string]bool{
		"round64": true, "roundFinite64": true, "overflow64": true, "roundFace64": true,
	}
	// The face-value rounding is the one exception to round64 as the
	// rounding routine, and its proof holds only for the swamped and the
	// aligned addend of addLong64 and the quotient of divLong64 inside the
	// exponent range divLong64 tests, and for the swamped addend of
	// addSlow64, which is addLong64's: see roundFace64 and "Face-value
	// rounding" in the package documentation. It has those three callers.
	faceRounder := map[string]bool{"roundFace64": true}
	faceCallers := map[string]bool{"addLong64": true, "addSlow64": true, "divLong64": true}
	// Callers of the word packers, which encode the exact results of the
	// word fast paths of addition, multiplication, fused multiply-add,
	// quantize and division: see the comments of those functions and the
	// end of round64's.
	wordPackers := map[string]bool{
		"addLong64": true, "addSlow64": true, "addWide64": true,
		"mulLong64": true, "fmaLong64": true, "quantizeLong64": true,
		// The word path of the remainder: an exact remainder of one
		// word at the smaller exponent.
		"remainder64": true,
		// The word path of division: a quotient of exactly Precision64
		// digits rounded by its biased remainder, or an exact quotient
		// with its zeros stripped, in range or turned away.
		"div64": true, "div64Exact": true,
		// The straight path of decimal64 multiplication: an exact product,
		// or one rounded to Precision64 digits by its biased remainder,
		// in range or turned away.
		"mulSlow64": true,
	}
	// packSign64 and packWordSign64 are packWord64 with the sign as a bit.
	wordEncoder := map[string]bool{"packWord64": true, "packQuotient64": true, "packSign64": true, "packWordSign64": true}
	// Callers of the inline encoders, which encode the exact results of the
	// inline paths of addition, subtraction and multiplication in front of
	// the general paths: see "Inline fast paths" in the package
	// documentation.
	inlinePackers := map[string]bool{"add64": true, "sub64": true, "mul64": true}
	inlineEncoder := map[string]bool{"addSameQuantum64": true, "subSameQuantum64": true, "mulShort64": true}
	rawEncoder := map[string]bool{"Pack64": true, "Pack128": true}
	checkedEncoder := map[string]bool{"pack64": true}
	layout := map[string]bool{
		"ExpShift64": true, "ExpShift128": true, "Form2ExpShift64": true, "Form2ExpShift128": true,
		"Form2Mask64": true, "Form2Mask128Hi": true, "CoeffBits64": true, "Form2CoeffBits64": true,
		"Form2CoeffBits128": true, "CoeffMask128Hi": true, "Form2CoeffMask128Hi": true,
	}

	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	fset := token.NewFileSet()
	var violations []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || name == "ubd.go" { // ubd.go: the experimental UBD conversions
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				// Package-level declarations: the layout constants are
				// declared in encoding.go and may be used by its own
				// declarations (Zero64 is Bias64 << ExpShift64).
				if name != "encoding.go" {
					ast.Inspect(decl, func(n ast.Node) bool {
						if id, ok := n.(*ast.Ident); ok && layout[id.Name] {
							violations = append(violations, fset.Position(id.Pos()).String()+": "+id.Name+" referenced outside encoding.go")
						}
						return true
					})
				}
				continue
			}
			caller := fn.Name.Name
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CallExpr:
					id, ok := n.Fun.(*ast.Ident)
					if !ok {
						return true
					}
					switch {
					case rawEncoder[id.Name] && !rawPackers[caller]:
						violations = append(violations, fset.Position(n.Pos()).String()+": "+caller+" calls "+id.Name)
					case inlineEncoder[id.Name] && !inlinePackers[caller]:
						violations = append(violations, fset.Position(n.Pos()).String()+": "+caller+" calls "+id.Name)
					case wordEncoder[id.Name] && !wordPackers[caller]:
						violations = append(violations, fset.Position(n.Pos()).String()+": "+caller+" calls "+id.Name)
					case checkedEncoder[id.Name] && !checkedPackers[caller]:
						violations = append(violations, fset.Position(n.Pos()).String()+": "+caller+" calls "+id.Name)
					case faceRounder[id.Name] && !faceCallers[caller]:
						violations = append(violations, fset.Position(n.Pos()).String()+": "+caller+" calls "+id.Name)
					}
				case *ast.Ident:
					if layout[n.Name] && name != "encoding.go" {
						violations = append(violations, fset.Position(n.Pos()).String()+": "+caller+" references "+n.Name)
					}
				}
				return true
			})
		}
	}
	for _, v := range violations {
		t.Error(v)
	}
	if len(violations) > 0 {
		t.Errorf("%d call(s) reach the encoder outside the rounding routine; see round64 in arith64.go for the exact fast paths allowed", len(violations))
	}
}

// TestRoundWideHalfBound checks round64 where it counts digits: in the
// coefficient type when the high half of the value is zero, and over the
// whole double-width value otherwise. Products reach it on both sides: the
// factor pairs below multiply to 2^n - 1, 2^n and 2^n + 1 for the width n
// of the coefficient type (64 and 128 bits), and to powers of ten and
// their neighbours below and above it, at exponents in the middle of the
// range, at the subnormal edge and at overflow, both signs and every mode,
// against the reference.
func TestRoundWideHalfBound(t *testing.T) {
	var k kernel
	pairs := map[*format][][2]string{
		dec64: {
			{"4294967295", "4294967297"},             // 2^64 - 1
			{"4294967296", "4294967296"},             // 2^64
			{"4294967297", "4294967297"},             // 2^64 + 2^33 + 1
			{"1844674407370955", "10000"},            // just below 2^64, 20 digits
			{"1844674407370956", "10000"},            // just above 2^64
			{"1000000000", "1000000000"},             // 10^18
			{"10000000000", "1000000000"},            // 10^19
			{"9999999999", "1000000001"},             // 10^19 - 1 + 10^9 - 10^10
			{"9999999999999999", "9999999999999999"}, // 32 digits
		},
		dec128: {
			{"18446744073709551615", "18446744073709551617"}, // 2^128 - 1
			{"18446744073709551616", "18446744073709551616"}, // 2^128
			{"18446744073709551617", "18446744073709551617"}, // above 2^128
			{"3402823669209384634633746074317682", "100000"}, // just below 2^128, 39 digits
			{"3402823669209384634633746074317683", "100000"}, // just above 2^128
			{"10000000000000000000", "1000000000000000000"},  // 10^37
			{"10000000000000000000", "10000000000000000000"}, // 10^38
			{"9999999999999999999999999999999999", "9999999999999999999999999999999999"},
		},
	}
	for _, f := range []*format{dec64, dec128} {
		n := 0
		for _, p := range pairs[f] {
			for _, e := range [][2]int{{0, 0}, {-10, 3}, {f.minExp, 0}, {f.minExp, 5}, {f.maxExp, 0}, {f.maxExp / 2, f.maxExp / 2}} {
				for _, neg := range []bool{false, true} {
					x, ok := wordOperand(f, neg, p[0], e[0])
					if !ok {
						t.Fatalf("%s: %s is not a coefficient", f.name, p[0])
					}
					y, ok := wordOperand(f, false, p[1], e[1])
					if !ok {
						t.Fatalf("%s: %s is not a coefficient", f.name, p[1])
					}
					for _, m := range allModes {
						n++
						if got, want := k.mul(f, x, y, m), f.mul(x, y, m); got != want {
							t.Fatalf("%s mul(%s, %s, %s) = %s, want %s", f.name, f.format(x), f.format(y), modeName(m), f.format(got), f.format(want))
						}
						if got, want := k.mul(f, y, x, m), f.mul(y, x, m); got != want {
							t.Fatalf("%s mul(%s, %s, %s) = %s, want %s", f.name, f.format(y), f.format(x), modeName(m), f.format(got), f.format(want))
						}
					}
				}
			}
		}
		t.Logf("%s: %d products", f.name, n)
	}
}

// TestRoundFaceValue checks round64 where it takes a coefficient of exactly
// Precision digits at an exponent inside the format without counting its
// digits: the swamped addend of add, whose class is known at face value.
// The larger operand's coefficient runs from one digit to Precision digits,
// the largest (whose increment carries to 10^(Precision-1) one place up)
// and the power of ten whose difference needs one more place included; its
// exponent runs up to the largest, where the carry overflows; the smaller
// operand is far enough below to be swamped, of either sign and of one to
// Precision digits; every mode, against the reference.
func TestRoundFaceValue(t *testing.T) {
	var k kernel
	for _, f := range []*format{dec64, dec128} {
		nines := strings.Repeat("9", f.prec)
		one := "1" + strings.Repeat("0", f.prec-1)
		xs := []string{"1", "7", "5" + strings.Repeat("0", f.prec-2), one, nines[1:], nines}
		ys := []string{"1", "5", nines}
		n := 0
		for _, xc := range xs {
			for _, xe := range []int{0, f.maxExp - 1, f.maxExp, f.minExp + 2*f.prec + 2} {
				for _, yc := range ys {
					// A gap of 2·prec+2 swamps every y below x scaled to
					// prec digits; prec+3 is the least that does for a
					// one-digit y and x of prec digits.
					for _, gap := range []int{f.prec + 3, 2*f.prec + 2, 3 * f.prec} {
						ye := xe - gap
						for _, sign := range [][2]bool{{false, false}, {false, true}, {true, false}, {true, true}} {
							x, ok1 := wordOperand(f, sign[0], xc, xe)
							y, ok2 := wordOperand(f, sign[1], yc, ye)
							if !ok1 || !ok2 {
								continue
							}
							for _, m := range allModes {
								n++
								if got, want := k.add(f, x, y, m), f.add(x, y, m); got != want {
									t.Fatalf("%s add(%s, %s, %s) = %s, want %s", f.name, f.format(x), f.format(y), modeName(m), f.format(got), f.format(want))
								}
								if got, want := k.add(f, y, x, m), f.add(y, x, m); got != want {
									t.Fatalf("%s add(%s, %s, %s) = %s, want %s", f.name, f.format(y), f.format(x), modeName(m), f.format(got), f.format(want))
								}
							}
						}
					}
				}
			}
		}
		t.Logf("%s: %d sums", f.name, n)
	}
}
