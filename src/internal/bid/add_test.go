// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid_test

import (
	"internal/bid"
	"testing"
)

// addTests are the audit reproducers and the cases where an aligned sum can
// go wrong: a gap too large to scale, a smaller operand reduced to a sticky
// bit, a borrow from that bit, a tie found after a shift, and a zero whose
// exponent is far from the other operand's. Each want was worked out by hand
// from "Exponent of a result" and "Sign of a result" in the package
// documentation, and is checked against the kernel and the reference. A want
// is compared as an encoding, so it names the quantum however it is written:
// 1.000000000000000000000000000000000E+20 is the same member of its cohort as
// the character form 100000000000000000000.0000000000000.
var addTests = []struct {
	name string
	f    *format
	x, y string
	mode bid.RoundingDirection
	want string
}{
	// Audit R5: the smaller operand is not dropped, and the result has
	// Precision digits because it is inexact.
	{"R5/128", dec128, "1E+20", "1E-20", bid.RoundTiesToEven, "1.000000000000000000000000000000000E+20"},
	{"R5/64", dec64, "1", "1E-20", bid.RoundTiesToEven, "1.000000000000000"},

	// A positive smaller operand below the sticky threshold.
	{"sticky/up", dec64, "1", "1E-20", bid.RoundTowardPositive, "1.000000000000001"},
	{"sticky/down", dec64, "1", "1E-20", bid.RoundTowardNegative, "1.000000000000000"},
	{"sticky/zero", dec64, "1", "1E-20", bid.RoundTowardZero, "1.000000000000000"},
	{"sticky/away", dec64, "1", "1E-20", bid.RoundTiesToAway, "1.000000000000000"},
	{"sticky/negative up", dec64, "-1", "-1E-20", bid.RoundTowardPositive, "-1.000000000000000"},
	{"sticky/negative down", dec64, "-1", "-1E-20", bid.RoundTowardNegative, "-1.000000000000001"},
	{"sticky/128 up", dec128, "1E+20", "1E-20", bid.RoundTowardPositive, "1.000000000000000000000000000000001E+20"},

	// x - ε lands on the neighbour below x in the modes that truncate, and
	// the round digit rounds it back up in the others. The neighbour below
	// a power of ten is one place finer.
	{"borrow/even", dec64, "1", "-1E-20", bid.RoundTiesToEven, "1.000000000000000"},
	{"borrow/away", dec64, "1", "-1E-20", bid.RoundTiesToAway, "1.000000000000000"},
	{"borrow/up", dec64, "1", "-1E-20", bid.RoundTowardPositive, "1.000000000000000"},
	{"borrow/down", dec64, "1", "-1E-20", bid.RoundTowardNegative, "0.9999999999999999"},
	{"borrow/zero", dec64, "1", "-1E-20", bid.RoundTowardZero, "0.9999999999999999"},
	{"borrow/negative up", dec64, "-1", "1E-20", bid.RoundTowardPositive, "-0.9999999999999999"},
	{"borrow/negative down", dec64, "-1", "1E-20", bid.RoundTowardNegative, "-1.000000000000000"},
	{"borrow/not a power", dec64, "2", "-1E-20", bid.RoundTowardZero, "1.999999999999999"},
	{"borrow/128 even", dec128, "1E+20", "-1E-20", bid.RoundTiesToEven, "1.000000000000000000000000000000000E+20"},
	{"borrow/128 zero", dec128, "1E+20", "-1E-20", bid.RoundTowardZero, "9.999999999999999999999999999999999E+19"},
	{"borrow/128 not a power", dec128, "3", "-1E-6000", bid.RoundTowardNegative, "2.999999999999999999999999999999999"},
	{"borrow/smaller first", dec64, "-1E-20", "1", bid.RoundTowardZero, "0.9999999999999999"},
	{"borrow/negative result", dec64, "1", "-1E+20", bid.RoundTiesToEven, "-1.000000000000000E+20"},

	// The whole exponent range.
	{"range/64 up", dec64, "1E+369", "1E-398", bid.RoundTowardPositive, "1.000000000000001E+369"},
	{"range/64 zero", dec64, "1E+369", "-1E-398", bid.RoundTowardZero, "9.999999999999999E+368"},
	{"range/128 up", dec128, "1E+6111", "1E-6176", bid.RoundTowardPositive, "1.000000000000000000000000000000001E+6111"},
	{"range/128 zero", dec128, "1E+6111", "-1E-6176", bid.RoundTowardZero, "9.999999999999999999999999999999999E+6110"},

	// At the edges of addDigits64 and addDigits128, the digits that the
	// general paths scale an operand up to. The first exact case keeps its
	// digits; the first shifted ones decide the same way.
	{"edge/64 scaled", dec64, "1E+19", "1", bid.RoundTowardPositive, "1.000000000000001E+19"},
	{"edge/64 shifted", dec64, "1E+20", "1", bid.RoundTowardPositive, "1.000000000000001E+20"},
	{"edge/128 scaled", dec128, "1E+38", "1", bid.RoundTowardPositive, "1.000000000000000000000000000000001E+38"},
	{"edge/128 shifted", dec128, "1E+39", "1", bid.RoundTowardPositive, "1.000000000000000000000000000000001E+39"},

	// The shifted operand still overlaps the larger one, so the sum has to
	// be right in the kept digits and at a tie.
	{"overlap/tie even", dec64, "1E+36", "5000000000000000E+5", bid.RoundTiesToEven, "1.000000000000000E+36"},
	{"overlap/tie away", dec64, "1E+36", "5000000000000000E+5", bid.RoundTiesToAway, "1.000000000000001E+36"},
	{"overlap/above tie", dec64, "1E+36", "5000000000000001E+5", bid.RoundTiesToEven, "1.000000000000001E+36"},
	{"overlap/exact", dec64, "1E+36", "1000000000000000E+6", bid.RoundTiesToEven, "1.000000000000001E+36"},
	{"overlap/exact difference", dec64, "1E+36", "-5000000000000000E+5", bid.RoundTiesToEven, "9.999999999999995E+35"},
	{"overlap/difference", dec64, "1E+36", "-5000000000000001E+5", bid.RoundTiesToEven, "9.999999999999995E+35"},
	{"overlap/difference zero", dec64, "1E+36", "-5000000000000001E+5", bid.RoundTowardZero, "9.999999999999994E+35"},

	// A zero operand: the sum is the other operand at the preferred
	// exponent, or at the member of its cohort nearest that.
	{"zero/larger exponent", dec64, "0E+300", "1", bid.RoundTiesToEven, "1"},
	{"zero/larger exponent 16 digits", dec64, "0E+369", "1234567890123456E-398", bid.RoundTiesToEven, "1.234567890123456E-383"},
	{"zero/larger exponent 34 digits", dec128, "0E+6111", "1234567890123456789012345678901234E-6176", bid.RoundTiesToEven, "1.234567890123456789012345678901234E-6143"},
	{"zero/smaller exponent", dec64, "1E+300", "0E-300", bid.RoundTiesToEven, "1.000000000000000E+300"},
	{"zero/smaller exponent 128", dec128, "1E+3000", "0E-3000", bid.RoundTiesToEven, "1.000000000000000000000000000000000E+3000"},
	{"zero/near", dec64, "1E+2", "0", bid.RoundTiesToEven, "100"},
	{"zero/range", dec64, "0E-398", "1E+369", bid.RoundTiesToEven, "1.000000000000000E+369"},
	{"zero/two far", dec64, "0E+369", "-0E-398", bid.RoundTiesToEven, "0E-398"},
	{"zero/two far down", dec64, "0E+369", "-0E-398", bid.RoundTowardNegative, "-0E-398"},
	{"zero/two negative", dec64, "-0E+369", "-0E-398", bid.RoundTiesToEven, "-0E-398"},

	// The sign of an exact cancellation, in each mode, and at the preferred
	// exponent however the operands are written.
	{"cancel/even", dec64, "1E+3", "-1E+3", bid.RoundTiesToEven, "0E+3"},
	{"cancel/away", dec64, "1E+3", "-1E+3", bid.RoundTiesToAway, "0E+3"},
	{"cancel/zero", dec64, "1E+3", "-1E+3", bid.RoundTowardZero, "0E+3"},
	{"cancel/up", dec64, "1E+3", "-1E+3", bid.RoundTowardPositive, "0E+3"},
	{"cancel/down", dec64, "1E+3", "-1E+3", bid.RoundTowardNegative, "-0E+3"},
	{"cancel/negative first", dec64, "-1E+3", "1E+3", bid.RoundTowardPositive, "0E+3"},
	{"cancel/cohort", dec64, "1000", "-1E+3", bid.RoundTiesToEven, "0"},
	{"cancel/128 down", dec128, "1E+3", "-1000", bid.RoundTowardNegative, "-0"},

	// An exact sum that borrows: the operand with the larger exponent is the
	// smaller one.
	{"exact/borrow", dec64, "1E+1", "-11.00", bid.RoundTiesToEven, "-1.00"},
	{"exact/128 borrow", dec128, "1E+1", "-11.00", bid.RoundTiesToEven, "-1.00"},
	{"exact/preferred", dec64, "1.0", "2.00", bid.RoundTiesToEven, "3.00"},
	{"exact/subnormal", dec64, "1E-398", "1E-398", bid.RoundTiesToEven, "2E-398"},
	{"exact/fold-down", dec64, "1.0E+370", "1.0E+370", bid.RoundTiesToEven, "2.0E+370"},

	// Overflow decided after a sticky bit moves the rounding.
	{"overflow/up", dec64, "9.999999999999999E+384", "1E-398", bid.RoundTowardPositive, "Infinity"},
	{"overflow/even", dec64, "9.999999999999999E+384", "1E-398", bid.RoundTiesToEven, "9.999999999999999E+384"},
	{"overflow/borrow", dec64, "9.999999999999999E+384", "-1E-398", bid.RoundTowardZero, "9.999999999999998E+384"},
	{"overflow/128 down", dec128, "-9.999999999999999999999999999999999E+6144", "-1E-6176", bid.RoundTowardNegative, "-Infinity"},

	// Infinity and NaN.
	{"inf/cancel", dec64, "Infinity", "-Infinity", bid.RoundTiesToEven, "NaN"},
	{"inf/cancel 128", dec128, "-Infinity", "Infinity", bid.RoundTowardNegative, "NaN"},
	{"inf/same", dec64, "-Infinity", "-Infinity", bid.RoundTiesToEven, "-Infinity"},
	{"inf/first", dec64, "-Infinity", "1E+300", bid.RoundTiesToEven, "-Infinity"},
	{"inf/second", dec128, "1E+300", "-Infinity", bid.RoundTiesToEven, "-Infinity"},
	{"nan/first", dec64, "NaN", "1", bid.RoundTiesToEven, "NaN"},
	{"nan/second", dec128, "1", "sNaN", bid.RoundTiesToEven, "NaN"},
	{"nan/with inf", dec64, "Infinity", "-NaN", bid.RoundTiesToEven, "-NaN"},
}

func addOperand(t *testing.T, f *format, s string) bits {
	t.Helper()
	x, st := f.parse(s, bid.RoundTiesToEven)
	if st != bid.Exact {
		t.Fatalf("operand %q is not exact in %s: %v", s, f.name, st)
	}
	return x
}

func TestAddDirected(t *testing.T) {
	for _, tt := range addTests {
		t.Run(tt.name, func(t *testing.T) {
			x, y := addOperand(t, tt.f, tt.x), addOperand(t, tt.f, tt.y)
			want := addOperand(t, tt.f, tt.want)
			check := func(op string, got, ref, want bits) {
				t.Helper()
				if got != want {
					t.Errorf("%s(%s, %s, %s) = %s, want %s", op, tt.x, tt.y, modeName(tt.mode), display(tt.f, got), display(tt.f, want))
				}
				if ref != want {
					t.Errorf("reference %s(%s, %s, %s) = %s, want %s", op, tt.x, tt.y, modeName(tt.mode), display(tt.f, ref), display(tt.f, want))
				}
			}
			check("Add", kernel{}.add(tt.f, x, y, tt.mode), reference{}.add(tt.f, x, y, tt.mode), want)
			// x - (-y) is x + y, except that a NaN y is not negated by Sub
			// ("NaN results"): the result is then -y made quiet.
			neg := tt.f.withSign(y, !tt.f.signbit(y))
			wantSub := want
			if tt.f.decode(x).kind != notANumber && tt.f.decode(y).kind == notANumber {
				wantSub = tt.f.withSign(want, !tt.f.signbit(want))
			}
			check("Sub", kernel{}.sub(tt.f, x, neg, tt.mode), reference{}.sub(tt.f, x, neg, tt.mode), wantSub)
		})
	}
}

// TestAddAllModesAgainstReference runs every pair of operands of addTests
// through both operations in every mode, whatever mode the table gave it.
func TestAddAllModesAgainstReference(t *testing.T) {
	for _, tt := range addTests {
		x, y := addOperand(t, tt.f, tt.x), addOperand(t, tt.f, tt.y)
		for _, m := range modes {
			if got, ref := (kernel{}).add(tt.f, x, y, m), (reference{}).add(tt.f, x, y, m); got != ref {
				t.Errorf("%s: Add(%s, %s, %s): kernel %s, reference %s", tt.name, tt.x, tt.y, modeName(m), display(tt.f, got), display(tt.f, ref))
			}
			if got, ref := (kernel{}).sub(tt.f, x, y, m), (reference{}).sub(tt.f, x, y, m); got != ref {
				t.Errorf("%s: Sub(%s, %s, %s): kernel %s, reference %s", tt.name, tt.x, tt.y, modeName(m), display(tt.f, got), display(tt.f, ref))
			}
		}
	}
}

// FuzzAdd64 and FuzzAdd128 compare the kernel with the reference on operands
// that are raw encodings, non-canonical ones included. Most raw pairs are far
// apart, so a non-zero near moves y to within near places of x, which is
// where the sum has digits of both operands.
func FuzzAdd64(f *testing.F) {
	enc := func(s string) uint64 { x, _ := dec64.parse(s, bid.RoundTiesToEven); return x.Lo }
	for _, s := range addTests {
		if s.f == dec64 {
			f.Add(enc(s.x), enc(s.y), int16(0), uint8(0), false)
		}
	}
	f.Add(enc("1"), enc("1"), int16(20), uint8(4), true)
	f.Add(enc("9999999999999999"), enc("9999999999999999"), int16(-19), uint8(3), true)
	f.Fuzz(func(t *testing.T, x, y uint64, near int16, mode uint8, sub bool) {
		m := bid.RoundingDirection(mode)
		if xk, _, _, xe := bid.Unpack64(x); near != 0 && xk == bid.KindFinite {
			if yk, yneg, yc, _ := bid.Unpack64(y); yk == bid.KindFinite {
				if r, ok := bid.Pack64(yneg, yc, xe+int(near%64)); ok {
					y = r
				}
			}
		}
		got, want := bid.Add64(x, y, m), reference{}.add(dec64, lo(x), lo(y), m).Lo
		if sub {
			got, want = bid.Sub64(x, y, m), reference{}.sub(dec64, lo(x), lo(y), m).Lo
		}
		if got != want {
			t.Errorf("x=%s y=%s %s sub=%t: kernel %s, reference %s", display(dec64, lo(x)), display(dec64, lo(y)), modeName(m), sub, display(dec64, lo(got)), display(dec64, lo(want)))
		}
	})
}

func FuzzAdd128(f *testing.F) {
	enc := func(s string) bits { x, _ := dec128.parse(s, bid.RoundTiesToEven); return x }
	for _, s := range addTests {
		if s.f == dec128 {
			x, y := enc(s.x), enc(s.y)
			f.Add(x.Hi, x.Lo, y.Hi, y.Lo, int16(0), uint8(0), false)
		}
	}
	one := enc("1")
	f.Add(one.Hi, one.Lo, one.Hi, one.Lo, int16(39), uint8(4), true)
	f.Fuzz(func(t *testing.T, xh, xl, yh, yl uint64, near int16, mode uint8, sub bool) {
		x, y := bid.Uint128{Hi: xh, Lo: xl}, bid.Uint128{Hi: yh, Lo: yl}
		m := bid.RoundingDirection(mode)
		if xk, _, _, xe := bid.Unpack128(x); near != 0 && xk == bid.KindFinite {
			if yk, yneg, yc, _ := bid.Unpack128(y); yk == bid.KindFinite {
				if r, ok := bid.Pack128(yneg, yc, xe+int(near%128)); ok {
					y = r
				}
			}
		}
		got, want := bid.Add128(x, y, m), reference{}.add(dec128, x, y, m)
		if sub {
			got, want = bid.Sub128(x, y, m), reference{}.sub(dec128, x, y, m)
		}
		if got != want {
			t.Errorf("x=%s y=%s %s sub=%t: kernel %s, reference %s", display(dec128, x), display(dec128, y), modeName(m), sub, display(dec128, got), display(dec128, want))
		}
	})
}
