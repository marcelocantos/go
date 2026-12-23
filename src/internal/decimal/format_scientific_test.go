// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.decimal

package decimal_test

import (
	. "internal/decimal"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
)

// sciModel is the to-scientific-string of the General Decimal Arithmetic
// specification (version 1.70, page 19), and C23's %DDA (ISO/IEC
// 9899:2024, 7.23.6.1), written from their text: the value
// (-1)^neg × coeff × 10^q, coeff its digits with no leading zeros ("0" for
// zero).
func sciModel(neg bool, coeff string, q int) string {
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	n := len(coeff)
	adj := q + n - 1
	switch {
	case q <= 0 && adj >= -6: // -(n+5) <= q <= 0
		switch {
		case q == 0:
			b.WriteString(coeff)
		case n > -q:
			b.WriteString(coeff[:n+q] + "." + coeff[n+q:])
		default:
			b.WriteString("0." + strings.Repeat("0", -q-n) + coeff)
		}
	default:
		b.WriteString(coeff[:1])
		if n > 1 {
			b.WriteString("." + coeff[1:])
		}
		b.WriteString("E")
		if adj < 0 {
			b.WriteString("-" + strconv.Itoa(-adj))
		} else {
			b.WriteString("+" + strconv.Itoa(adj))
		}
	}
	return b.String()
}

// TestFormatScientificSpec checks 'A' on the to-scientific-string examples
// of the General Decimal Arithmetic specification (version 1.70, page 19),
// [sign, coefficient, exponent] on the left of each, and 'a', which is the
// same with "e".
func TestFormatScientificSpec(t *testing.T) {
	for _, tt := range []struct {
		in   string // the value, as strconv.ParseDecimal reads it
		want string
	}{
		{"123", "123"},            // [0,123,0]
		{"-123", "-123"},          // [1,123,0]
		{"123E1", "1.23E+3"},      // [0,123,1]
		{"123E3", "1.23E+5"},      // [0,123,3]
		{"123E-1", "12.3"},        // [0,123,-1]
		{"123E-5", "0.00123"},     // [0,123,-5]
		{"123E-10", "1.23E-8"},    // [0,123,-10]
		{"-123E-12", "-1.23E-10"}, // [1,123,-12]
		{"0", "0"},                // [0,0,0]
		{"0E-2", "0.00"},          // [0,0,-2]
		{"0E2", "0E+2"},           // [0,0,2]
		{"-0", "-0"},              // [1,0,0]
		{"5E-6", "0.000005"},      // [0,5,-6]
		{"50E-7", "0.0000050"},    // [0,50,-7]
		{"5E-7", "5E-7"},          // [0,5,-7]
		{"Inf", "Infinity"},       // [0,inf]
		{"-Inf", "-Infinity"},     // [1,inf]
		{"NaN", "NaN"},            // [0,qNaN]
		{"1E+6111", "1E+6111"},    // the largest exponent
		{"1E-6176", "1E-6176"},    // the least
		{"12345678", "12345678"},  // no magnitude limit, unlike 'g'
		{"1.50", "1.50"},          // the quantum kept
		{"0.0000001", "1E-7"},     // a leading digit below 10^-6
		{"0E-7", "0E-7"},          // a zero's own exponent
	} {
		x, err := strconv.ParseDecimal(tt.in, 128)
		if err != nil {
			t.Fatalf("ParseDecimal(%q): %v", tt.in, err)
		}
		if got := FormatDecimal(x, 'A', -1, 128); got != tt.want {
			t.Errorf("FormatDecimal(%s, 'A', -1) = %q, want %q", tt.in, got, tt.want)
		}
		if got, want := FormatDecimal(x, 'a', -1, 128), strings.Replace(tt.want, "E", "e", 1); got != want {
			t.Errorf("FormatDecimal(%s, 'a', -1) = %q, want %q", tt.in, got, want)
		}
	}
	// [0,qNaN,123], [1,sNaN] and a negative quiet NaN, which ParseDecimal
	// does not read.
	for _, tt := range []struct {
		x    decimal128
		want string
	}{
		{NaNWithPayload[decimal128](123), "NaN123"},
		{-SignalingNaNWithPayload[decimal128](0), "-sNaN"},
		{-NaN[decimal128](), "-NaN"},
		{SignalingNaNWithPayload[decimal128](42), "sNaN42"},
	} {
		for _, f := range []byte{'a', 'A'} {
			if got := FormatDecimal(tt.x, f, -1, 128); got != tt.want {
				t.Errorf("FormatDecimal(%c) = %q, want %q", f, got, tt.want)
			}
			if got := FormatDecimal(tt.x, f, 3, 128); got != tt.want {
				t.Errorf("FormatDecimal(%c, 3) = %q, want %q", f, got, tt.want)
			}
		}
	}
}

// sciValue is a random finite decimal128 as a string strconv.ParseDecimal
// reads, its coefficient's digits and its exponent: every coefficient
// length, with zeros and coefficients of all nines, at exponents around the
// window of plain notation and across the whole range.
func sciValue(rng *rand.Rand, i int) (s string, neg bool, coeff string, q int) {
	n := 1 + rng.IntN(34)
	var c strings.Builder
	switch i % 13 {
	case 0:
		c.WriteByte('0')
	case 1:
		c.WriteString(strings.Repeat("9", n))
	default:
		c.WriteByte(byte('1' + rng.IntN(9)))
		for range n - 1 {
			c.WriteByte(byte('0' + rng.IntN(10)))
		}
	}
	coeff = c.String()
	q = rng.IntN(50) - 45
	if i%7 == 0 {
		q = rng.IntN(6144+6176+1) - 6176
	}
	neg = rng.IntN(2) == 0
	s = coeff + "E" + strconv.Itoa(q)
	if neg {
		s = "-" + s
	}
	return s, neg, coeff, q
}

// TestFormatScientific checks 'a' and 'A' at full precision against the
// model, AppendDecimal against FormatDecimal, and that ParseDecimal reads
// the result back as the same value with the same quantum. At a precision
// P from 1 up it checks the digits against 'E' at precision P-1, which
// rounds to P significant digits the same way, laid out by the model; a
// coefficient that has P digits or fewer is not rounded.
func TestFormatScientific(t *testing.T) {
	rng := rand.New(rand.NewPCG(23, 24))
	trials := 200000
	if testing.Short() {
		trials = 20000
	}
	for i := range trials {
		s, _, _, _ := sciValue(rng, i)
		x, err := strconv.ParseDecimal(s, 128)
		if err != nil {
			continue // a coefficient of 34 digits beyond the largest exponent
		}
		neg, coeff, q := storedParts(t, x)
		want := sciModel(neg, coeff, q)
		got := FormatDecimal(x, 'A', -1, 128)
		if got != want {
			t.Fatalf("FormatDecimal(%s, 'A', -1) = %q, want %q", s, got, want)
		}
		if g := FormatDecimal(x, 'a', -1, 128); g != strings.Replace(want, "E", "e", 1) {
			t.Fatalf("FormatDecimal(%s, 'a', -1) = %q, want %q with e", s, g, want)
		}
		if app := string(AppendDecimal([]byte("x"), x, 'A', -1, 128)); app != "x"+got {
			t.Fatalf("AppendDecimal(%s, 'A', -1) = %q, FormatDecimal %q", s, app, got)
		}
		back, err := strconv.ParseDecimal(got, 128)
		bh, bl := UBD128bits(back)
		xh, xl := UBD128bits(x)
		if err != nil || bh != xh || bl != xl {
			t.Fatalf("ParseDecimal(FormatDecimal(%s, 'A', -1) = %q) is not the same value and quantum", s, got)
		}
		for _, p := range []int{0, 1 + rng.IntN(34), 34, 40} {
			got := FormatDecimal(x, 'A', p, 128)
			want := sciRounded(t, x, neg, coeff, q, p)
			if got != want {
				t.Fatalf("FormatDecimal(%s, 'A', %d) = %q, want %q", s, p, got, want)
			}
			if g := FormatDecimal(x, 'a', p, 128); g != strings.Replace(want, "E", "e", 1) {
				t.Fatalf("FormatDecimal(%s, 'a', %d) = %q, want %q with e", s, p, g, want)
			}
		}
	}
}

// storedParts is the sign, the coefficient's digits and the exponent of
// the finite x as stored, from 'b' ("150e-2"): ParseDecimal clamps an
// exponent beyond the range into the coefficient where it can.
func storedParts(t *testing.T, x decimal128) (neg bool, coeff string, q int) {
	b := FormatDecimal(x, 'b', -1, 128)
	neg = strings.HasPrefix(b, "-")
	b = strings.TrimPrefix(b, "-")
	k := strings.IndexByte(b, 'e')
	q, err := strconv.Atoi(b[k+1:])
	if err != nil {
		t.Fatalf("FormatDecimal('b') = %q", b)
	}
	return neg, b[:k], q
}

// sciRounded is the model's form of x at precision p: x itself if p is not
// positive or its coefficient has p digits or fewer, and otherwise the p
// digits and the exponent of 'E' at precision p-1.
func sciRounded(t *testing.T, x decimal128, neg bool, coeff string, q, p int) string {
	if p <= 0 || len(coeff) <= p || coeff == "0" {
		return sciModel(neg, coeff, q)
	}
	e := FormatDecimal(x, 'E', p-1, 128)
	e = strings.TrimPrefix(e, "-")
	k := strings.IndexByte(e, 'E')
	digits := strings.Replace(e[:k], ".", "", 1)
	adj, err := strconv.Atoi(e[k+1:])
	if err != nil || len(digits) != p {
		t.Fatalf("FormatDecimal('E', %d) = %q", p-1, e)
	}
	return sciModel(neg, digits, adj-(p-1))
}

// TestFormatScientificDir checks 'a' and 'A' at a precision in every
// direction: the digits of 'E' at precision P-1 in the same direction, laid
// out by the model, and in RoundTiesToEven FormatDecimal's.
func TestFormatScientificDir(t *testing.T) {
	rng := rand.New(rand.NewPCG(25, 26))
	trials := 20000
	if testing.Short() {
		trials = 2000
	}
	for i := range trials {
		s, _, _, _ := sciValue(rng, i)
		x, err := strconv.ParseDecimal(s, 128)
		if err != nil {
			continue
		}
		neg, coeff, _ := storedParts(t, x)
		if coeff == "0" {
			continue
		}
		p := 1 + rng.IntN(34)
		for _, rd := range fmtDirs {
			got := FormatDecimalDir(x, 'A', p, 128, rd)
			if app := string(AppendDecimalDir([]byte("x"), x, 'A', p, 128, rd)); app != "x"+got {
				t.Fatalf("%v: AppendDecimalDir(%s, 'A', %d) = %q, FormatDecimalDir %q", rd, s, p, app, got)
			}
			if g := FormatDecimalDir(x, 'a', p, 128, rd); g != strings.Replace(got, "E", "e", 1) {
				t.Fatalf("%v: FormatDecimalDir(%s, 'a', %d) = %q, 'A' %q", rd, s, p, g, got)
			}
			if len(coeff) <= p {
				if want := FormatDecimal(x, 'A', -1, 128); got != want {
					t.Fatalf("%v: FormatDecimalDir(%s, 'A', %d) = %q, want %q unrounded", rd, s, p, got, want)
				}
				continue
			}
			e := strings.TrimPrefix(FormatDecimalDir(x, 'E', p-1, 128, rd), "-")
			k := strings.IndexByte(e, 'E')
			adj, _ := strconv.Atoi(e[k+1:])
			want := sciModel(neg, strings.Replace(e[:k], ".", "", 1), adj-(p-1))
			if got != want {
				t.Fatalf("%v: FormatDecimalDir(%s, 'A', %d) = %q, want %q", rd, s, p, got, want)
			}
		}
	}
}
