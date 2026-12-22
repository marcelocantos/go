// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.decimal

package decimal_test

import (
	"bufio"
	"math/decimal"
	"os"
	"strconv"
	"strings"
	"testing"
)

// The trigonometric, inverse trigonometric and hyperbolic functions are
// checked against results that decimal128-go computes (the Go port of
// decimal128-c, whose algorithms these are): for decimal128, its result
// rounded to nearest with ties to even; for decimal64, its results
// rounded toward zero and away from zero, both of which round to the
// same decimal64. The inputs are special values, values near the points
// where the functions are exact or change form (multiples of pi/2, ±1,
// 10^-20, the overflow threshold), and random ones of every size.
// testdata/trigonometric.txt holds a sample: on each line the function,
// the width, the operands and the result, as strconv.FormatDecimal writes
// them with all their digits, so that the quantum is checked too.

var trig128 = map[string]func(decimal128) decimal128{
	"Sin": decimal.Sin[decimal128], "Cos": decimal.Cos[decimal128], "Tan": decimal.Tan[decimal128],
	"SinPi": decimal.SinPi[decimal128], "CosPi": decimal.CosPi[decimal128], "TanPi": decimal.TanPi[decimal128],
	"Asin": decimal.Asin[decimal128], "Acos": decimal.Acos[decimal128], "Atan": decimal.Atan[decimal128],
	"AsinPi": decimal.AsinPi[decimal128], "AcosPi": decimal.AcosPi[decimal128], "AtanPi": decimal.AtanPi[decimal128],
	"Sinh": decimal.Sinh[decimal128], "Cosh": decimal.Cosh[decimal128], "Tanh": decimal.Tanh[decimal128],
	"Asinh": decimal.Asinh[decimal128], "Acosh": decimal.Acosh[decimal128], "Atanh": decimal.Atanh[decimal128],
}

var trig64 = map[string]func(decimal64) decimal64{
	"Sin": decimal.Sin[decimal64], "Cos": decimal.Cos[decimal64], "Tan": decimal.Tan[decimal64],
	"SinPi": decimal.SinPi[decimal64], "CosPi": decimal.CosPi[decimal64], "TanPi": decimal.TanPi[decimal64],
	"Asin": decimal.Asin[decimal64], "Acos": decimal.Acos[decimal64], "Atan": decimal.Atan[decimal64],
	"AsinPi": decimal.AsinPi[decimal64], "AcosPi": decimal.AcosPi[decimal64], "AtanPi": decimal.AtanPi[decimal64],
	"Sinh": decimal.Sinh[decimal64], "Cosh": decimal.Cosh[decimal64], "Tanh": decimal.Tanh[decimal64],
	"Asinh": decimal.Asinh[decimal64], "Acosh": decimal.Acosh[decimal64], "Atanh": decimal.Atanh[decimal64],
}

var trig2_128 = map[string]func(decimal128, decimal128) decimal128{
	"Atan2": decimal.Atan2[decimal128], "Atan2Pi": decimal.Atan2Pi[decimal128],
}

var trig2_64 = map[string]func(decimal64, decimal64) decimal64{
	"Atan2": decimal.Atan2[decimal64], "Atan2Pi": decimal.Atan2Pi[decimal64],
}

// parseTrig returns s as a decimal of the size, with every digit.
func parseTrig(t *testing.T, s string, bits int) decimal128 {
	t.Helper()
	d, err := strconv.ParseDecimal(s, bits)
	if err != nil && !strings.Contains(err.Error(), "range") {
		t.Fatalf("ParseDecimal(%q, %d): %v", s, bits, err)
	}
	return d
}

// sameTrig reports whether got is want, quantum included, or both are
// NaNs.
func sameTrig[D decimal.Decimal](got, want D) bool {
	if decimal.IsNaN(got) || decimal.IsNaN(want) {
		return decimal.IsNaN(got) && decimal.IsNaN(want)
	}
	return decimal.TotalOrder(got, want) && decimal.TotalOrder(want, got)
}

func TestTrigVectors(t *testing.T) {
	f, err := os.Open("testdata/trigonometric.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		line := sc.Text()
		w := strings.Fields(line)
		if len(w) < 4 {
			t.Fatalf("bad line %q", line)
		}
		name, width, args, want := w[0], w[1], w[2:len(w)-1], w[len(w)-1]
		n++
		switch width {
		case "128":
			var got decimal128
			x := parseTrig(t, args[0], 128)
			if len(args) == 2 {
				got = trig2_128[name](x, parseTrig(t, args[1], 128))
			} else {
				got = trig128[name](x)
			}
			if !sameTrig(got, parseTrig(t, want, 128)) {
				t.Errorf("%s(%s) = %s, want %s (decimal128)", name, strings.Join(args, ", "), strconv.FormatDecimal(got, 'e', -1, 128), want)
			}
		case "64":
			var got decimal64
			x := decimal64(parseTrig(t, args[0], 64))
			if len(args) == 2 {
				got = trig2_64[name](x, decimal64(parseTrig(t, args[1], 64)))
			} else {
				got = trig64[name](x)
			}
			if !sameTrig(got, decimal64(parseTrig(t, want, 64))) {
				t.Errorf("%s(%s) = %s, want %s (decimal64)", name, strings.Join(args, ", "), strconv.FormatDecimal(decimal128(got), 'e', -1, 64), want)
			}
		default:
			t.Fatalf("bad width in %q", line)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if n < 1000 {
		t.Fatalf("read %d vectors, want at least 1000", n)
	}
}

// TestTrigSpecial checks the special values of IEEE 754-2019 clause
// 9.2.1, the exact results and their quanta, in both widths.
func TestTrigSpecial(t *testing.T) {
	type ex struct{ op, x, y, want string }
	examples := []ex{
		{"Sin", "0.00", "", "0"}, {"Sin", "-0", "", "-0"}, {"Sin", "Inf", "", "NaN"}, {"Sin", "-Inf", "", "NaN"},
		{"Cos", "0", "", "1"}, {"Cos", "-0E+5", "", "1"}, {"Cos", "Inf", "", "NaN"},
		{"Tan", "-0.0", "", "-0"}, {"Tan", "-Inf", "", "NaN"},
		{"SinPi", "3", "", "0"}, {"SinPi", "-3", "", "-0"}, {"SinPi", "2.0", "", "0"}, {"SinPi", "0.5", "", "1"},
		{"SinPi", "-0.50", "", "-1"}, {"SinPi", "1.5", "", "-1"}, {"SinPi", "1E+40", "", "0"}, {"SinPi", "Inf", "", "NaN"},
		{"CosPi", "0", "", "1"}, {"CosPi", "1", "", "-1"}, {"CosPi", "-3.0", "", "-1"}, {"CosPi", "2", "", "1"},
		{"CosPi", "0.5", "", "0"}, {"CosPi", "-1.5", "", "0"}, {"CosPi", "-Inf", "", "NaN"},
		{"TanPi", "0", "", "0"}, {"TanPi", "-0", "", "-0"}, {"TanPi", "2", "", "0"}, {"TanPi", "1", "", "-0"},
		{"TanPi", "-1", "", "0"}, {"TanPi", "-2", "", "-0"}, {"TanPi", "0.25", "", "1"}, {"TanPi", "-0.25", "", "-1"},
		{"TanPi", "0.75", "", "-1"}, {"TanPi", "0.5", "", "Inf"}, {"TanPi", "1.5", "", "-Inf"}, {"TanPi", "-0.5", "", "-Inf"},
		{"TanPi", "Inf", "", "NaN"},
		{"Asin", "-0", "", "-0"}, {"Asin", "1.0000000001", "", "NaN"}, {"Asin", "-2", "", "NaN"}, {"Asin", "Inf", "", "NaN"},
		{"Acos", "1", "", "0"}, {"Acos", "1.000", "", "0"}, {"Acos", "1.1", "", "NaN"}, {"Acos", "-Inf", "", "NaN"},
		{"Atan", "0", "", "0"}, {"Atan", "-0", "", "-0"},
		{"AsinPi", "1", "", "0.5"}, {"AsinPi", "-1", "", "-0.5"}, {"AsinPi", "0", "", "0"}, {"AsinPi", "2", "", "NaN"},
		{"AcosPi", "1", "", "0"}, {"AcosPi", "-1", "", "1"}, {"AcosPi", "0", "", "0.5"}, {"AcosPi", "-0", "", "0.5"},
		{"AcosPi", "-1.5", "", "NaN"},
		{"AtanPi", "1", "", "0.25"}, {"AtanPi", "-1.000", "", "-0.25"}, {"AtanPi", "Inf", "", "0.5"}, {"AtanPi", "-Inf", "", "-0.5"},
		{"AtanPi", "-0", "", "-0"},
		{"Sinh", "-0", "", "-0"}, {"Sinh", "Inf", "", "Inf"}, {"Sinh", "-Inf", "", "-Inf"}, {"Sinh", "1E+6", "", "Inf"},
		{"Sinh", "-1E+6", "", "-Inf"},
		{"Cosh", "0", "", "1"}, {"Cosh", "-Inf", "", "Inf"}, {"Cosh", "-1E+6", "", "Inf"},
		{"Tanh", "-0", "", "-0"}, {"Tanh", "Inf", "", "1"}, {"Tanh", "-Inf", "", "-1"},
		{"Asinh", "0", "", "0"}, {"Asinh", "-Inf", "", "-Inf"},
		{"Acosh", "1", "", "0"}, {"Acosh", "1.00", "", "0"}, {"Acosh", "Inf", "", "Inf"}, {"Acosh", "0.5", "", "NaN"},
		{"Acosh", "-Inf", "", "NaN"}, {"Acosh", "0", "", "NaN"},
		{"Atanh", "1", "", "Inf"}, {"Atanh", "-1.0", "", "-Inf"}, {"Atanh", "-0", "", "-0"}, {"Atanh", "1.5", "", "NaN"},
		{"Atanh", "Inf", "", "NaN"},
		{"Atan2", "0", "1", "0"}, {"Atan2", "-0", "1", "-0"}, {"Atan2", "0", "0", "0"}, {"Atan2", "-0", "0", "-0"},
		{"Atan2", "1", "Inf", "0"}, {"Atan2", "-1", "Inf", "-0"}, {"Atan2", "NaN", "1", "NaN"}, {"Atan2", "1", "NaN", "NaN"},
		{"Atan2Pi", "0", "-1", "1"}, {"Atan2Pi", "-0", "-0", "-1"}, {"Atan2Pi", "0", "-Inf", "1"}, {"Atan2Pi", "-0", "Inf", "-0"},
		{"Atan2Pi", "2", "0", "0.5"}, {"Atan2Pi", "-2", "-0", "-0.5"}, {"Atan2Pi", "Inf", "Inf", "0.25"},
		{"Atan2Pi", "-Inf", "Inf", "-0.25"}, {"Atan2Pi", "Inf", "-Inf", "0.75"}, {"Atan2Pi", "-Inf", "-Inf", "-0.75"},
		{"Atan2Pi", "Inf", "3", "0.5"}, {"Atan2Pi", "-Inf", "3", "-0.5"}, {"Atan2Pi", "3", "-Inf", "1"}, {"Atan2Pi", "-3", "-Inf", "-1"},
		{"Atan2Pi", "5", "5.0", "0.25"}, {"Atan2Pi", "-5E+3", "-5000", "-0.75"}, {"Atan2Pi", "0.07", "-7E-2", "0.75"},
	}
	for _, e := range examples {
		for _, bits := range []int{64, 128} {
			want := parseTrig(t, e.want, bits)
			x := parseTrig(t, e.x, bits)
			var got decimal128
			switch {
			case e.y != "" && bits == 64:
				got = decimal128(trig2_64[e.op](decimal64(x), decimal64(parseTrig(t, e.y, 64))))
			case e.y != "":
				got = trig2_128[e.op](x, parseTrig(t, e.y, 128))
			case bits == 64:
				got = decimal128(trig64[e.op](decimal64(x)))
			default:
				got = trig128[e.op](x)
			}
			if !sameTrig(got, want) {
				args := e.x
				if e.y != "" {
					args += ", " + e.y
				}
				t.Errorf("%s(%s) = %s, want %s (decimal%d)", e.op, args, strconv.FormatDecimal(got, 'e', -1, bits), e.want, bits)
			}
		}
	}
}

// TestTrigSignaling checks that a signaling NaN operand gives a quiet
// NaN with its payload.
func TestTrigSignaling(t *testing.T) {
	p := decimal128(42)
	s, q := decimal.SignalingNaNWithPayload(p), decimal.NaNWithPayload(p)
	for name, f := range trig128 {
		for _, x := range []decimal128{s, q} {
			got := f(x)
			if !decimal.IsNaN(got) || decimal.IsSignaling(got) || decimal.Payload(got) != p {
				t.Errorf("%s(%v) = %v, want NaN(42)", name, x, got)
			}
		}
	}
	for name, f := range trig2_128 {
		for _, got := range []decimal128{f(s, 1), f(1, s), f(q, decimal.Inf[decimal128](1))} {
			if !decimal.IsNaN(got) || decimal.IsSignaling(got) || decimal.Payload(got) != p {
				t.Errorf("%s with NaN(42) = %v, want NaN(42)", name, got)
			}
		}
	}
}

// TestTrigAllocs checks that no function allocates, on the first paths,
// the wide-precision kernel (a huge or a nearly exact argument) and the
// special values.
func TestTrigAllocs(t *testing.T) {
	trigAllocs(t, trig64, trig2_64)
	trigAllocs(t, trig128, trig2_128)
}

func trigAllocs[D decimal.Decimal](t *testing.T, unary map[string]func(D) D, binary map[string]func(D, D) D) {
	var sink D
	xs := []D{0, 1, -1, 0.5, 0.75, 2.5, 1e-25, -3e-10, 0.999999, 1.000001, 42, 1e30, -1e300, 1e40,
		decimal.Inf[D](1), decimal.NaN[D]()}
	if _, ok := any(sink).(decimal128); ok {
		// a multiple of pi/2 to 34 digits, which the fixed point cannot
		// decide
		xs = append(xs, D(1.570796326794896619231321691639751e+20))
	}
	for name, f := range unary {
		for _, x := range xs {
			if n := testing.AllocsPerRun(5, func() { sink = f(x) }); n != 0 {
				t.Errorf("%T %s(%v): %v allocations, want 0", sink, name, x, n)
			}
		}
	}
	for name, f := range binary {
		for _, y := range xs {
			for _, x := range xs[:6] {
				if n := testing.AllocsPerRun(5, func() { sink = f(y, x) }); n != 0 {
					t.Errorf("%T %s(%v, %v): %v allocations, want 0", sink, name, y, x, n)
				}
			}
		}
	}
}
