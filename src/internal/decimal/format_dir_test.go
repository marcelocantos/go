// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.decimal

package decimal_test

import (
	. "internal/decimal"
	"math/big"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
)

var fmtDirs = []RoundingDirection{
	RoundTiesToEven, RoundTiesToAway, RoundTowardZero, RoundAwayFromZero,
	RoundTowardNegative, RoundTowardPositive, Round05Up,
}

// fmtExpected is x rounded in rd to a multiple of u, worked out exactly.
func fmtExpected(x, u *big.Rat, rd RoundingDirection) *big.Rat {
	q := new(big.Rat).Quo(x, u)
	neg := q.Sign() < 0
	q.Abs(q)
	z := new(big.Int).Quo(q.Num(), q.Denom()) // toward zero, in units
	frac := new(big.Rat).Sub(q, new(big.Rat).SetInt(z))
	half := frac.Cmp(big.NewRat(1, 2))
	away := false
	if frac.Sign() != 0 {
		switch rd {
		case RoundTiesToEven:
			away = half > 0 || half == 0 && z.Bit(0) == 1
		case RoundTiesToAway:
			away = half >= 0
		case RoundAwayFromZero:
			away = true
		case RoundTowardNegative:
			away = neg
		case RoundTowardPositive:
			away = !neg
		case Round05Up:
			d := new(big.Int).Mod(z, big.NewInt(10)).Int64()
			away = d == 0 || d == 5
		}
	}
	if away {
		z.Add(z, big.NewInt(1))
	}
	r := new(big.Rat).Mul(new(big.Rat).SetInt(z), u)
	if neg {
		r.Neg(r)
	}
	return r
}

func fmtRat(t *testing.T, s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		t.Fatalf("big.Rat cannot read %q", s)
	}
	return r
}

func pow10Rat(e int) *big.Rat {
	p := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(max(e, -e))), nil)
	if e < 0 {
		return new(big.Rat).SetFrac(big.NewInt(1), p)
	}
	return new(big.Rat).SetInt(p)
}

// TestFormatDecimalDir checks FormatDecimalDir and AppendDecimalDir: in
// RoundTiesToEven and at the precision -1 they are FormatDecimal, and
// otherwise 'e' and 'f' at a precision give the value rounded in the
// direction to that many places, worked out exactly from the value, and 'g'
// the value of 'e' at the same number of significant digits.
func TestFormatDecimalDir(t *testing.T) {
	rng := rand.New(rand.NewPCG(15, 16))
	trials := 30000
	if testing.Short() {
		trials = 3000
	}
	for i := range trials {
		n := 1 + rng.IntN(34)
		var b strings.Builder
		if rng.IntN(2) == 0 {
			b.WriteByte('-')
		}
		b.WriteByte(byte('1' + rng.IntN(9)))
		for range n - 1 {
			b.WriteByte(byte('0' + rng.IntN(10)))
		}
		e := rng.IntN(60) - 30
		if i%10 == 0 {
			e = rng.IntN(12000) - 6100
		}
		b.WriteString("e" + strconv.Itoa(e))
		x, err := strconv.ParseDecimal(b.String(), 128)
		if err != nil {
			continue // beyond the range
		}
		full := FormatDecimal(x, 'e', -1, 128)
		exact := fmtRat(t, full)
		lead, _ := strconv.Atoi(full[strings.IndexByte(full, 'e')+1:])
		for _, rd := range fmtDirs {
			for _, f := range []byte{'e', 'f', 'g'} {
				prec := rng.IntN(20)
				if f == 'f' && (lead > 40 || lead < -40) {
					continue
				}
				got := FormatDecimalDir(x, f, prec, 128, rd)
				if app := string(AppendDecimalDir([]byte("x"), x, f, prec, 128, rd)); app != "x"+got {
					t.Errorf("%v: AppendDecimalDir(%s, %c, %d) = %q, FormatDecimalDir %q", rd, full, f, prec, app, got)
				}
				if rd == RoundTiesToEven {
					if want := FormatDecimal(x, f, prec, 128); got != want {
						t.Errorf("RoundTiesToEven: FormatDecimalDir(%s, %c, %d) = %q, FormatDecimal %q", full, f, prec, got, want)
					}
				}
				if f == 'g' {
					e := FormatDecimalDir(x, 'e', max(prec, 1)-1, 128, rd)
					if fmtRat(t, got).Cmp(fmtRat(t, e)) != 0 {
						t.Errorf("%v: FormatDecimalDir(%s, 'g', %d) = %q, not the value of 'e' %q", rd, full, prec, got, e)
					}
					continue
				}
				u := pow10Rat(-prec)
				if f == 'e' {
					u = pow10Rat(lead - prec)
				}
				if want := fmtExpected(exact, u, rd); fmtRat(t, got).Cmp(want) != 0 {
					t.Errorf("%v: FormatDecimalDir(%s, %c, %d) = %q, want %s", rd, full, f, prec, got, want.FloatString(prec+2))
				}
			}
		}
	}
	// The precision -1 and the specials are FormatDecimal's in every direction.
	for _, rd := range fmtDirs {
		for _, s := range []string{"1.50", "-0.00", "Inf", "-Inf", "NaN", "123456789012345678901234567890.1234"} {
			x, _ := strconv.ParseDecimal(s, 128)
			for _, f := range []byte{'e', 'f', 'g', 'b'} {
				for _, prec := range []int{-1, 0, 3} {
					if got, want := FormatDecimalDir(x, f, prec, 128, rd), FormatDecimal(x, f, prec, 128); prec < 0 && got != want || (s == "Inf" || s == "-Inf" || s == "NaN") && got != want {
						t.Errorf("%v: FormatDecimalDir(%s, %c, %d) = %q, want %q", rd, s, f, prec, got, want)
					}
				}
			}
		}
	}
	// A value below a tenth of the last place: zero, or one unit in the
	// directions that round its magnitude up.
	x, _ := strconv.ParseDecimal("0.0001", 128)
	for rd, want := range map[RoundingDirection]string{
		RoundTiesToEven: "0.00", RoundTowardZero: "0.00", RoundTowardNegative: "0.00",
		RoundAwayFromZero: "0.01", RoundTowardPositive: "0.01", Round05Up: "0.01",
	} {
		if got := FormatDecimalDir(x, 'f', 2, 128, rd); got != want {
			t.Errorf("%v: FormatDecimalDir(0.0001, 'f', 2) = %q, want %q", rd, got, want)
		}
	}
}
