// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.decimal

package fmt_test

import (
	. "fmt"
	"math/decimal"
	"testing"
)

// The decimal cases of the formatting and scanning tables. They live in
// their own file because the external test package is not compiled as
// part of the standard library, so it can name decimal64 and decimal128
// only while GOEXPERIMENT=decimal is on.

type namedDecimal decimal64

var (
	decimal64Val  decimal64
	decimal128Val decimal128
)

// decimal128Inf and decimal128NaN are +Infinity and a quiet NaN, made by
// division because the decimal types have no literal for them.
var (
	decimal128Zero decimal128
	decimal128Inf  = 1 / decimal128Zero
	decimal128NaN  = decimal128Zero / decimal128Zero
	decimal64Cents = decimal64(0.00) // negated at run time: a constant has no -0
)

func init() {
	fmtTests = append(fmtTests, []struct {
		fmt string
		val any
		out string
	}{
		// decimal64
		{"%e", decimal64(1.0), "1.000000e+00"},
		{"%f", decimal64(1.0), "1.000000"},
		{"%g", decimal64(1.0), "1.0"},
		{"%v", decimal64(1.0), "1.0"},
		{"%E", decimal64(1.0), "1.000000E+00"},
		{"%G", decimal64(1.0), "1.0"},
		{"%F", decimal64(1.0), "1.000000"},
		{"%e", decimal64(0.0), "0.000000e+00"},
		{"%f", decimal64(0.0), "0.000000"},
		{"%g", decimal64(0.0), "0.0"},
		{"%e", decimal64(3.14), "3.140000e+00"},
		{"%f", decimal64(3.14), "3.140000"},
		{"%g", decimal64(3.14), "3.14"},
		{"%+.3e", decimal64(0.0), "+0.000e+00"},
		{"%+.3e", decimal64(1.0), "+1.000e+00"},
		{"%+.3f", decimal64(-1.0), "-1.000"},
		{"%+07.2f", decimal64(1.0), "+001.00"},
		{"%+07.2f", decimal64(-1.0), "-001.00"},
		{"%-07.2f", decimal64(1.0), "1.00   "},
		{"%-07.2f", decimal64(-1.0), "-1.00  "},
		{"%+10.2f", decimal64(1.0), "     +1.00"},
		{"%+10.2f", decimal64(-1.0), "     -1.00"},
		{"% .3E", decimal64(-1.0), "-1.000E+00"},
		{"% .3e", decimal64(1.0), " 1.000e+00"},
		{"%+.3g", decimal64(0.0), "+0"},
		{"%+.3g", decimal64(1.0), "+1"},
		{"%+.3g", decimal64(-1.0), "-1"},
		{"% .3g", decimal64(-1.0), "-1"},
		{"% .3g", decimal64(1.0), " 1"},
		// decimal64: exact representation (unlike float, 0.1 and 0.3 are exact)
		{"%.20f", decimal64(0.3), "0.30000000000000000000"},
		{"%.20f", decimal64(0.1), "0.10000000000000000000"},
		// decimal64 infinities and NaNs
		{"%f", decimal.Inf[decimal64](1), "+Inf"},
		{"%.1f", decimal.Inf[decimal64](-1), "-Inf"},
		{"% f", decimal.NaN[decimal64](), " NaN"},
		{"%20f", decimal.Inf[decimal64](1), "                +Inf"},
		{"%20e", decimal.NaN[decimal64](), "                 NaN"},
		{"% +20E", decimal.NaN[decimal64](), "                +NaN"},
		{"% -20g", decimal.NaN[decimal64](), " NaN                "},
		{"%+-20G", decimal.NaN[decimal64](), "+NaN                "},
		{"%+020e", decimal.Inf[decimal64](1), "                +Inf"},
		{"%-020f", decimal.Inf[decimal64](-1), "-Inf                "},
		{"%-020E", decimal.NaN[decimal64](), "NaN                 "},
		// decimal128
		{"%v", decimal64(1.50), "1.50"},
		{"%g", decimal64(1.50), "1.50"},
		{"%#g", decimal64(1.50), "1.50000"},
		{"%#v", decimal64(1.50), "1.50"},
		{"%.3f", decimal64(1.50), "1.500"},
		{"%v", decimal64(1e3), "1e+03"},
		{"%v", decimal64(100), "100"},
		{"%v", decimal64(0.00), "0.00"},
		{"%v", *new(decimal64), "0"},
		{"%v", decimal128(1.50), "1.50"},
		// %a and %A: the value exactly as stored, quantum included, as
		// C23's %DDa and %DDA write it (ISO/IEC 9899:2024, 7.23.6.1),
		// which is the General Decimal Arithmetic to-scientific-string.
		{"%a", decimal128(1.50), "1.50"},
		{"%A", decimal128(1.50), "1.50"},
		{"%a", decimal128(12345678), "12345678"},
		{"%a", decimal128(0.000001), "0.000001"},
		{"%a", decimal128(0.0000001), "1e-7"},
		{"%A", decimal128(0.0000001), "1E-7"},
		{"%a", decimal128(1e3), "1e+3"},
		{"%A", decimal128(1.20e3), "1.20E+3"},
		{"%a", -decimal64Cents, "-0.00"},
		{"%.3a", decimal128(1234.5), "1.23e+3"},
		{"%.1a", decimal128(1.50), "2"},
		{"%.10a", decimal128(1.50), "1.50"},
		{"%+a", decimal128(1.50), "+1.50"},
		{"% a", decimal128(1.50), " 1.50"},
		{"%8a", decimal128(1.50), "    1.50"},
		{"%-8a|", decimal128(1.50), "1.50    |"},
		{"%08a", decimal128(-1.50), "-0001.50"},
		{"%#a", decimal128(150), "150."},
		{"%a", decimal128Inf, "Infinity"},
		{"%A", -decimal128Inf, "-Infinity"},
		{"%+a", decimal128Inf, "+Infinity"},
		{"%08a", decimal128Inf, "Infinity"},
		{"%a", -decimal128NaN, "-NaN"},
		{"%a", decimal128NaN, "NaN"},
		{"%+a", decimal128NaN, "+NaN"},
		{"%v", -decimal128NaN, "NaN"},
		{"%v", struct{ D namedDecimal }{1.50}, "{1.50}"},
		{"%e", decimal128(1.0), "1.000000e+00"},
		{"%f", decimal128(1.0), "1.000000"},
		{"%g", decimal128(1.0), "1.0"},
		{"%v", decimal128(1.0), "1.0"},
		{"%+.3e", decimal128(1.0), "+1.000e+00"},
		{"%+.3f", decimal128(-1.0), "-1.000"},
		// The thresholds of %v and %g, which are a float64's: exponential
		// notation when the exponent of the leading digit is below -4 or at
		// least 6, or at least the precision when there is one.
		{"%v", decimal64(999999), "999999"},
		{"%v", decimal64(1000000), "1.000000e+06"},
		{"%v", decimal64(-999999), "-999999"},
		{"%v", decimal64(-1000000), "-1.000000e+06"},
		{"%v", decimal64(999999.99), "999999.99"},
		{"%v", decimal64(1234567.89), "1.23456789e+06"},
		{"%g", decimal64(-1234567.89), "-1.23456789e+06"},
		{"%v", decimal64(0.0001), "0.0001"},
		{"%v", decimal64(0.00001), "1e-05"},
		{"%v", decimal64(-0.0001), "-0.0001"},
		{"%v", decimal64(-0.00001), "-1e-05"},
		{"%v", decimal64(1e5), "1e+05"},
		{"%.3g", decimal64(1234567.89), "1.23e+06"},
		{"%.7g", decimal64(1234567.89), "1234568"},
		{"%.10g", decimal64(1234567.89), "1234567.89"},
		{"%.3g", decimal64(0.0000123), "1.23e-05"},
		{"%v", decimal128(999999), "999999"},
		{"%v", decimal128(1000000), "1.000000e+06"},
		{"%v", decimal128(-999999), "-999999"},
		{"%v", decimal128(-1000000), "-1.000000e+06"},
		{"%v", decimal128(1234567.89), "1.23456789e+06"},
		{"%v", decimal128(0.0001), "0.0001"},
		{"%v", decimal128(0.00001), "1e-05"},
		{"%v", decimal128(-0.0001), "-0.0001"},
		{"%v", decimal128(-0.00001), "-1e-05"},
		{"%v", decimal128(123456.7890123456789012345678901234), "123456.7890123456789012345678901234"},
		{"%v", decimal128(1234567.890123456789012345678901234), "1.234567890123456789012345678901234e+06"},
		{"%G", decimal128(1234567.89), "1.23456789E+06"},
		{"%.3g", decimal128(-1234567.89), "-1.23e+06"},
		// %b is the coefficient and the decimal exponent of its last
		// digit, the radix-ten form of a float's %b; the precision and #
		// do not apply, as for a float.
		{"%b", decimal64(1.50), "150e-2"},
		{"%b", decimal128(-123456e-78), "-123456e-78"},
		{"%b", decimal64(1e3), "1e+3"},
		{"%b", decimal64(0), "0e+0"},
		{"%+b", decimal64(1.5), "+15e-1"},
		{"%8b", decimal64(1.5), "   15e-1"},
		{"%-8b|", decimal64(1.5), "15e-1   |"},
		{"%08b", decimal64(-1.5), "-0015e-1"},
		{"%.2b", decimal64(1.500), "1500e-3"},
		{"%#b", decimal64(1.5), "15e-1"},
		{"%b", namedDecimal(2.5), "25e-1"},
		// %x and %X are radix-two notations and are bad verbs for decimals.
		{"%x", decimal64(1.5), "%!x(decimal64=1.5)"},
		{"%X", decimal128(1.5), "%!X(decimal128=1.5)"},
	}...)

	scanTests = append(scanTests, []ScanTest{
		// Decimals
		{"2.3\n", &decimal64Val, decimal64(2.3)},
		{"2.3e1\n", &decimal128Val, decimal128(2.3e1)},
		{"-1.5\n", &decimal64Val, decimal64(-1.5)},
		{"0\n", &decimal64Val, decimal64(0)},
		{"123.456\n", &decimal128Val, decimal128(123.456)},
		// What a float accepts: hexadecimal, underscores and the form
		// with a binary exponent that %b writes for a float.
		{"0x1p-2\n", &decimal64Val, decimal64(0.25)},
		{"0x1.8p1\n", &decimal128Val, decimal128(3)},
		{"1_000.5\n", &decimal128Val, decimal128(1000.5)},
		{"1.2p4\n", &decimal64Val, decimal64(19.2)},
		{"-3p-2\n", &decimal128Val, decimal128(-0.75)},
		{"150e-2\n", &decimal64Val, decimal64(1.50)},
	}...)

	scanfTests = append(scanfTests, []ScanfTest{
		// Decimals
		{"%f", "2.3\n", &decimal64Val, decimal64(2.3)},
		{"%e", "2.3e1\n", &decimal128Val, decimal128(2.3e1)},
		{"%g", "123.456\n", &decimal64Val, decimal64(123.456)},
		{"%v", "-1.5\n", &decimal128Val, decimal128(-1.5)},
		{"%E", "0\n", &decimal64Val, decimal64(0)},
	}...)

	eofTests = append(eofTests, []struct {
		format string
		v      any
	}{
		{"%v", &decimal64Val},
		{"%v", &decimal128Val},
	}...)
}

// TestScanDecimalLikeFloat checks that Sscan reads into a decimal what it
// reads into a float, with the value and quantum ParseDecimal gives.
func TestScanDecimalLikeFloat(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"1.50", "1.50"},
		{"1_000.50", "1000.50"},
		{"0x1p-2", "0.25"},
		{"0x10p0", "16"},
		{"1.2p4", "19.2"},
		{"1p-1", "0.5"},
		{"1_0p1", "20"},
		{"+Inf", "+Inf"},
		{"-inf", "-Inf"},
		{"nan", "NaN"},
		{"-nan", ""},
		{"snan", ""},
		{"0x", ""},
		{"1.2p", ""},
		{"1.2p_4", ""},
	} {
		var f float64
		_, ferr := Sscan(tt.in, &f)
		var d decimal64
		_, derr := Sscan(tt.in, &d)
		if (ferr == nil) != (derr == nil) {
			t.Errorf("Sscan(%q): decimal64 error %v, float64 error %v", tt.in, derr, ferr)
			continue
		}
		if derr == nil && Sprint(d) != tt.want {
			t.Errorf("Sscan(%q) into decimal64 = %v, want %s", tt.in, d, tt.want)
		}
	}
}
