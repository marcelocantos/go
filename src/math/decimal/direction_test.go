// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.decimal

package decimal_test

import (
	"math/big"
	"math/bits"
	"math/decimal"
	"math/rand/v2"
	"strconv"
	"testing"
)

// Tests of the RoundingDirection methods against exact rational arithmetic.

func rdRat[D decimal.Decimal](x D) *big.Rat {
	neg, hi, lo, exp, ok := decimal.Decompose(x)
	if !ok {
		panic("not finite")
	}
	c := new(big.Int).Lsh(new(big.Int).SetUint64(hi), 64)
	c.Or(c, new(big.Int).SetUint64(lo))
	r := new(big.Rat).SetInt(c)
	p := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(rdAbs(exp))), nil))
	if exp >= 0 {
		r.Mul(r, p)
	} else {
		r.Quo(r, p)
	}
	if neg {
		r.Neg(r)
	}
	return r
}

func rdAbs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func rdStr[D decimal.Decimal](x D) string {
	return strconv.FormatDecimal(decimal128(x), 'e', -1, int(8*rdSizeof(x)))
}

func rdSizeof[D decimal.Decimal](x D) int {
	var z any = x
	if _, ok := z.(decimal64); ok {
		return 8
	}
	return 16
}

func TestExamples(t *testing.T) {
	// The punch-list example: TiesToEven ...456, TiesToAway ...457.
	x := decimal64(2469135780246913)
	t.Logf("decimal64 2469135780246913*0.5: operator %s, TTE %s, TTA %s",
		rdStr(x*0.5), rdStr(decimal.RoundTiesToEven.Mul(x, 0.5)), rdStr(decimal.RoundTiesToAway.Mul(x, 0.5)))
	// Sums needing more than 16 (decimal64) or 34 (decimal128) digits.
	a64, b64 := decimal64(1), decimal64(1e-20)
	a128, b128 := decimal128(1), decimal128(1e-40)
	for _, rd := range []decimal.RoundingDirection{decimal.RoundTiesToEven, decimal.RoundTiesToAway, decimal.RoundTowardZero,
		decimal.RoundAwayFromZero, decimal.RoundTowardNegative, decimal.RoundTowardPositive, decimal.Round05Up} {
		t.Logf("%-20v 1+1e-20 (d64) = %-22s  -1-1e-40 (d128) = %s", rd, rdStr(rd.Add(a64, b64)), rdStr(rd.Add(-a128, -b128)))
	}
}

var rdDirs = []decimal.RoundingDirection{decimal.RoundTiesToEven, decimal.RoundTiesToAway, decimal.RoundTowardZero,
	decimal.RoundAwayFromZero, decimal.RoundTowardNegative, decimal.RoundTowardPositive, decimal.Round05Up}

func rdCheck[D decimal.Decimal](t *testing.T, digits int, op string, x, y D, exact *big.Rat, f func(decimal.RoundingDirection) D, tteOp D) {
	t.Helper()
	r := map[decimal.RoundingDirection]D{}
	for _, rd := range rdDirs {
		r[rd] = f(rd)
	}
	dn, up := r[decimal.RoundTowardNegative], r[decimal.RoundTowardPositive]
	rdn, rup := rdRat(dn), rdRat(up)
	bad := func(why string) {
		t.Errorf("%s %s %s: %s; RTN %s RTP %s", rdStr(x), op, rdStr(y), why, rdStr(dn), rdStr(up))
	}
	if rdn.Cmp(exact) > 0 || rup.Cmp(exact) < 0 {
		bad("not bracketing")
		return
	}
	if r[decimal.RoundTiesToEven] != tteOp {
		bad("TTE != operator " + rdStr(tteOp))
	}
	inexact := rdn.Cmp(exact) != 0
	if inexact != (rup.Cmp(exact) != 0) {
		bad("exactness disagrees")
	}
	if inexact && decimal.Nextafter(dn, up) != up {
		bad("not adjacent")
	}
	if !inexact {
		for _, rd := range rdDirs {
			if rdRat(r[rd]).Cmp(exact) != 0 {
				bad(rd.String() + " not exact")
			}
		}
		return
	}
	// Nearest.
	mid := new(big.Rat).Add(rdn, rup)
	mid.Quo(mid, big.NewRat(2, 1))
	c := exact.Cmp(mid)
	near := func(rd decimal.RoundingDirection, tie D) D {
		switch {
		case c < 0:
			return dn
		case c > 0:
			return up
		}
		return tie
	}
	pos := exact.Sign() > 0
	zero, away := dn, up
	if !pos {
		zero, away = up, dn
	}
	// TiesToEven tie: the one with an even last digit.
	_, _, lo, _, _ := decimal.Decompose(dn)
	even := up
	if lo%2 == 0 {
		even = dn
	}
	_, hz, lz, _, _ := decimal.Decompose(zero)
	last := (hz%10*6 + lz%10) % 10 // 2^64 ≡ 6 (mod 10)
	r05 := zero
	if last == 0 || last == 5 {
		r05 = away
	}
	want := map[decimal.RoundingDirection]D{
		decimal.RoundTiesToEven: near(decimal.RoundTiesToEven, even),
		decimal.RoundTiesToAway: near(decimal.RoundTiesToAway, away),
		decimal.RoundTowardZero: zero, decimal.RoundAwayFromZero: away, decimal.Round05Up: r05,
	}
	for rd, w := range want {
		if r[rd] != w {
			bad(rd.String() + " = " + rdStr(r[rd]) + ", want " + rdStr(w))
		}
	}
}

func rdRand(rng *rand.Rand, digits, emax int) (neg bool, coef uint64, exp int) {
	n := rng.IntN(digits) + 1
	if n > 19 {
		n = 19
	}
	p := uint64(1)
	for range n {
		p *= 10
	}
	coef = rng.Uint64N(p)
	if rng.IntN(4) == 0 { // ties and carries
		coef = coef/10*10 + []uint64{0, 5, 9}[rng.IntN(3)]
	}
	return rng.IntN(2) == 0, coef, rng.IntN(2*emax+1) - emax
}

func rdMk[D decimal.Decimal](neg bool, coef uint64, exp int) D {
	x := decimal.Compose[D](neg, 0, coef, exp)
	return x
}

func TestDirected(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range rdTrials() {
		x64 := rdMk[decimal64](rdRand(rng, 16, 25))
		y64 := rdMk[decimal64](rdRand(rng, 16, 25))
		x128 := rdMk[decimal128](rdRand(rng, 19, 45))
		y128 := rdMk[decimal128](rdRand(rng, 19, 45))
		if i%2 == 0 { // 34-digit operands
			x128 = x128*1e15 + y128
		}
		rdCheck(t, 16, "+", x64, y64, new(big.Rat).Add(rdRat(x64), rdRat(y64)), func(rd decimal.RoundingDirection) decimal64 { return rd.Add(x64, y64) }, x64+y64)
		rdCheck(t, 16, "-", x64, y64, new(big.Rat).Sub(rdRat(x64), rdRat(y64)), func(rd decimal.RoundingDirection) decimal64 { return rd.Sub(x64, y64) }, x64-y64)
		rdCheck(t, 16, "*", x64, y64, new(big.Rat).Mul(rdRat(x64), rdRat(y64)), func(rd decimal.RoundingDirection) decimal64 { return rd.Mul(x64, y64) }, x64*y64)
		rdCheck(t, 34, "+", x128, y128, new(big.Rat).Add(rdRat(x128), rdRat(y128)), func(rd decimal.RoundingDirection) decimal128 { return rd.Add(x128, y128) }, x128+y128)
		rdCheck(t, 34, "-", x128, y128, new(big.Rat).Sub(rdRat(x128), rdRat(y128)), func(rd decimal.RoundingDirection) decimal128 { return rd.Sub(x128, y128) }, x128-y128)
		rdCheck(t, 34, "*", x128, y128, new(big.Rat).Mul(rdRat(x128), rdRat(y128)), func(rd decimal.RoundingDirection) decimal128 { return rd.Mul(x128, y128) }, x128*y128)
		if y64 != 0 {
			rdCheck(t, 16, "/", x64, y64, new(big.Rat).Quo(rdRat(x64), rdRat(y64)), func(rd decimal.RoundingDirection) decimal64 { return rd.Quo(x64, y64) }, x64/y64)
		}
		if y128 != 0 {
			rdCheck(t, 34, "/", x128, y128, new(big.Rat).Quo(rdRat(x128), rdRat(y128)), func(rd decimal.RoundingDirection) decimal128 { return rd.Quo(x128, y128) }, x128/y128)
		}
		z64 := rdMk[decimal64](rdRand(rng, 16, 25))
		z128 := rdMk[decimal128](rdRand(rng, 19, 45))
		if i%3 == 0 { // cancellation
			z64, z128 = -x64*y64, -x128*y128
		}
		fx64 := new(big.Rat).Mul(rdRat(x64), rdRat(y64))
		fx64.Add(fx64, rdRat(z64))
		rdCheck(t, 16, "fma", x64, y64, fx64, func(rd decimal.RoundingDirection) decimal64 { return rd.FMA(x64, y64, z64) }, decimal.FMA(x64, y64, z64))
		fx128 := new(big.Rat).Mul(rdRat(x128), rdRat(y128))
		fx128.Add(fx128, rdRat(z128))
		rdCheck(t, 34, "fma", x128, y128, fx128, func(rd decimal.RoundingDirection) decimal128 { return rd.FMA(x128, y128, z128) }, decimal.FMA(x128, y128, z128))
		if t.Failed() && i > 10 {
			t.FailNow()
		}
	}
}

func rdBits128(x decimal128) [2]uint64 { h, l := decimal.BID128bits(x); return [2]uint64{h, l} }
func rdBits64(x decimal64) uint64      { return decimal.BID64bits(x) }

func TestZeroSign(t *testing.T) {
	for _, x := range []decimal128{1.5, -2.25, 1e-6000, 7e6000} {
		for _, rd := range rdDirs {
			z := rd.Sub(x, x)
			z2 := rd.Add(x, -x)
			if decimal.Signbit(rd.FMA(x, 1, -x)) != (rd == decimal.RoundTowardNegative) {
				t.Errorf("d128 %v: %s FMA(x,1,-x) wrong sign", rdStr(x), rd)
			}
			want := rd == decimal.RoundTowardNegative
			if decimal.Signbit(z) != want || decimal.Signbit(z2) != want {
				t.Errorf("d128 %v: %s Sub(x,x) signbit %v, Add(x,-x) %v, want %v", rdStr(x), rd, decimal.Signbit(z), decimal.Signbit(z2), want)
			}
			// exponent of the zero: min of operand exponents
			_, _, _, e, _ := decimal.Decompose(z)
			_, _, _, ex, _ := decimal.Decompose(x)
			if e != ex {
				t.Errorf("d128 %v: %s zero exponent %d, want %d", rdStr(x), rd, e, ex)
			}
		}
	}
	for _, x := range []decimal64{1.5, -2.25} {
		for _, rd := range rdDirs {
			if decimal.Signbit(rd.Sub(x, x)) != (rd == decimal.RoundTowardNegative) {
				t.Errorf("d64 %v: %s Sub(x,x) wrong sign", rdStr(x), rd)
			}
		}
	}
}

func TestOverflow(t *testing.T) {
	// toMax reports whether a result that overflows with sign neg rounds
	// to the largest finite magnitude rather than to infinity.
	toMax := func(rd decimal.RoundingDirection, neg bool) bool {
		switch rd {
		case decimal.RoundTowardZero, decimal.Round05Up:
			return true
		case decimal.RoundTowardNegative:
			return !neg
		case decimal.RoundTowardPositive:
			return neg
		}
		return false
	}
	m128 := decimal128(decimal.MaxDecimal128)
	m64 := decimal64(decimal.MaxDecimal64)
	for _, neg := range []bool{false, true} {
		x128, x64 := m128, m64
		if neg {
			x128, x64 = -m128, -m64
		}
		for _, rd := range rdDirs {
			r128, r64 := rd.Add(x128, x128), rd.Mul(x64, 10)
			if toMax(rd, neg) {
				if r128 != x128 || r64 != x64 {
					t.Errorf("%s overflow, neg=%v: got %s and %s, want ±Max", rd, neg, rdStr(r128), rdStr(r64))
				}
			} else if !decimal.IsInf(r128, 0) || !decimal.IsInf(r64, 0) || decimal.Signbit(r128) != neg || decimal.Signbit(r64) != neg {
				t.Errorf("%s overflow, neg=%v: got %s and %s, want ±Inf", rd, neg, rdStr(r128), rdStr(r64))
			}
		}
	}
}

// Exact results must be bit-identical to the operator (same preferred exponent);
// inexact ones must have a full-precision coefficient.
func TestRepresentation(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for range rdTrials() {
		x := rdMk[decimal128](rdRand(rng, 19, 45))
		y := rdMk[decimal128](rdRand(rng, 19, 45))
		ops := []struct {
			name string
			f    func(decimal.RoundingDirection) decimal128
			op   decimal128
		}{
			{"+", func(rd decimal.RoundingDirection) decimal128 { return rd.Add(x, y) }, x + y},
			{"-", func(rd decimal.RoundingDirection) decimal128 { return rd.Sub(x, y) }, x - y},
			{"*", func(rd decimal.RoundingDirection) decimal128 { return rd.Mul(x, y) }, x * y},
			{"fma", func(rd decimal.RoundingDirection) decimal128 { return rd.FMA(x, y, x) }, decimal.FMA(x, y, x)},
		}
		if y != 0 {
			ops = append(ops, struct {
				name string
				f    func(decimal.RoundingDirection) decimal128
				op   decimal128
			}{"/", func(rd decimal.RoundingDirection) decimal128 { return rd.Quo(x, y) }, x / y})
		}
		for _, o := range ops {
			dn := o.f(decimal.RoundTowardNegative)
			up := o.f(decimal.RoundTowardPositive)
			exact := dn == up
			for _, rd := range rdDirs {
				r := o.f(rd)
				if exact && r != 0 && rdBits128(r) != rdBits128(o.op) {
					t.Fatalf("%s %s %s exact: %s gives %s, operator %s (different representation)", rdStr(x), o.name, rdStr(y), rd, rdStr(r), rdStr(o.op))
				}
				if !exact {
					_, hi, lo, _, _ := decimal.Decompose(r)
					if rdDigits(hi, lo) != 34 {
						t.Fatalf("%s %s %s inexact: %s gives %s, coefficient not 34 digits", rdStr(x), o.name, rdStr(y), rd, rdStr(r))
					}
				}
			}
		}
	}
}

func rdDigits(hi, lo uint64) int {
	n := 0
	for hi != 0 || lo != 0 {
		// divide 128-bit by 10
		qh := hi / 10
		r := hi % 10
		// (r<<64 + lo)/10
		ql, _ := rdDivmod(r, lo)
		hi, lo = qh, ql
		n++
	}
	return n
}

func rdDivmod(r, lo uint64) (uint64, uint64) {
	q, rem := rdBitsDiv(r, lo, 10)
	return q, rem
}

func rdBitsDiv(hi, lo, y uint64) (uint64, uint64) { return bits.Div64(hi, lo, y) }

// rdTrials is the number of random operand pairs per test.
func rdTrials() int {
	if testing.Short() {
		return 20000
	}
	return 200000
}

// The Quantize and QuoQuantize methods are the functions with the
// direction as receiver: their encodings must match, NaN results included.
func TestQuantizeMethods(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	for range rdTrials() {
		x := rdMk[decimal128](rdRand(rng, 19, 45))
		y := rdMk[decimal128](rdRand(rng, 19, 45))
		q := rdMk[decimal128](rdRand(rng, 3, 40))
		x64 := rdMk[decimal64](rdRand(rng, 16, 25))
		y64 := rdMk[decimal64](rdRand(rng, 16, 25))
		q64 := rdMk[decimal64](rdRand(rng, 3, 20))
		for _, rd := range rdDirs {
			if got, want := rd.Quantize(x, q), decimal.Quantize(x, q, rd); rdBits128(got) != rdBits128(want) {
				t.Fatalf("%s.Quantize(%s, %s) = %s, Quantize gives %s", rd, rdStr(x), rdStr(q), rdStr(got), rdStr(want))
			}
			if got, want := rd.QuoQuantize(x, y, q), decimal.QuoQuantize(x, y, q, rd); rdBits128(got) != rdBits128(want) {
				t.Fatalf("%s.QuoQuantize(%s, %s, %s) = %s, QuoQuantize gives %s", rd, rdStr(x), rdStr(y), rdStr(q), rdStr(got), rdStr(want))
			}
			if got, want := rd.Quantize(x64, q64), decimal.Quantize(x64, q64, rd); rdBits64(got) != rdBits64(want) {
				t.Fatalf("%s.Quantize(%s, %s) = %s, Quantize gives %s", rd, rdStr(x64), rdStr(q64), rdStr(got), rdStr(want))
			}
			if got, want := rd.QuoQuantize(x64, y64, q64), decimal.QuoQuantize(x64, y64, q64, rd); rdBits64(got) != rdBits64(want) {
				t.Fatalf("%s.QuoQuantize(%s, %s, %s) = %s, QuoQuantize gives %s", rd, rdStr(x64), rdStr(y64), rdStr(q64), rdStr(got), rdStr(want))
			}
		}
	}

	// The examples of the doc comments.
	cent := decimal128(0.01)
	if got := decimal.RoundTiesToAway.Quantize(decimal128(1.005), cent); got != 1.01 {
		t.Errorf("RoundTiesToAway.Quantize(1.005, 0.01) = %s, want 1.01", rdStr(got))
	}
	if got := decimal.RoundTiesToEven.Quantize(decimal128(1.005), cent); got != 1.00 {
		t.Errorf("RoundTiesToEven.Quantize(1.005, 0.01) = %s, want 1.00", rdStr(got))
	}
	if got := decimal.RoundTowardZero.QuoQuantize(decimal128(17), 5, 1); got != 3 {
		t.Errorf("RoundTowardZero.QuoQuantize(17, 5, 1) = %s, want 3", rdStr(got))
	}
}
