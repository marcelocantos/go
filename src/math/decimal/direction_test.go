// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.decimal

package decimal_test

import (
	"math"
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

// The examples of the Quantize and QuoQuantize doc comments.
func TestQuantizeMethods(t *testing.T) {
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

// TestToIntegral checks rd.ToIntegral in every direction against the
// floor and ceiling of the exact value: the value, the exponent
// max(Q(x), 0), the sign of x, and that the five directions math has
// functions for give those functions' bits.
func TestToIntegral(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for i := range rdTrials() {
		x64 := rdMk[decimal64](rdRand(rng, 16, 20))
		x128 := rdMk[decimal128](rdRand(rng, 19, 40))
		if i%2 == 0 { // 34-digit operands
			x128 = x128*1e15 + rdMk[decimal128](rdRand(rng, 19, 40))
		}
		rdIntegralCheck(t, x64, rdBits64)
		rdIntegralCheck(t, x128, rdBits128)
	}
	for _, s := range []string{"0", "-0", "0.000", "-0.000", "0E+5", "-0.4", "0.5", "-0.5", "1.5", "2.5", "-2.5", "9.5", "99.99", "1.2E+3", "123456789012345678901234567890123.5"} {
		x, err := strconv.ParseDecimal(s, 128)
		if err != nil {
			t.Fatal(err)
		}
		rdIntegralCheck(t, x, rdBits128)
		if x64 := decimal64(x); decimal128(x64) == x {
			rdIntegralCheck(t, x64, rdBits64)
		}
	}
	for _, rd := range rdDirs {
		for _, x := range []decimal128{decimal.Inf[decimal128](1), decimal.Inf[decimal128](-1)} {
			if got := rd.ToIntegral(x); got != x {
				t.Errorf("%v.ToIntegral(%s) = %s", rd, rdStr(x), rdStr(got))
			}
		}
		if got := rd.ToIntegral(decimal.NaN[decimal128]()); !decimal.IsNaN(got) {
			t.Errorf("%v.ToIntegral(NaN) = %s", rd, rdStr(got))
		}
		if got := rd.ToIntegral(decimal.SignalingNaNWithPayload[decimal128](7)); !decimal.IsNaN(got) || decimal.IsSignaling(got) {
			t.Errorf("%v.ToIntegral(sNaN) = %s, want a quiet NaN", rd, rdStr(got))
		}
	}
}

func rdIntegralCheck[D decimal.Decimal, B comparable](t *testing.T, x D, bitsOf func(D) B) {
	t.Helper()
	exact := rdRat(x)
	fl := new(big.Int).Div(exact.Num(), exact.Denom()) // Euclidean: the floor, the denominator being positive
	ce := new(big.Int).Set(fl)
	inexact := new(big.Rat).SetInt(fl).Cmp(exact) != 0
	if inexact {
		ce.Add(ce, big.NewInt(1))
	}
	zero, away := fl, ce
	if exact.Sign() < 0 {
		zero, away = ce, fl
	}
	frac := new(big.Rat).Sub(exact, new(big.Rat).SetInt(fl))
	c := frac.Cmp(big.NewRat(1, 2))
	near := func(tie *big.Int) *big.Int {
		switch {
		case c < 0:
			return fl
		case c > 0:
			return ce
		}
		return tie
	}
	even := ce
	if fl.Bit(0) == 0 {
		even = fl
	}
	r05 := zero
	if d := new(big.Int).Abs(zero); new(big.Int).Rem(d, big.NewInt(5)).Sign() == 0 {
		r05 = away
	}
	want := map[decimal.RoundingDirection]*big.Int{
		decimal.RoundTiesToEven: near(even), decimal.RoundTiesToAway: near(away),
		decimal.RoundTowardZero: zero, decimal.RoundAwayFromZero: away,
		decimal.RoundTowardNegative: fl, decimal.RoundTowardPositive: ce, decimal.Round05Up: r05,
	}
	if !inexact {
		for rd := range want {
			want[rd] = fl
		}
	}
	_, _, _, qx, _ := decimal.Decompose(x)
	for _, rd := range rdDirs {
		got := rd.ToIntegral(x)
		_, _, _, q, _ := decimal.Decompose(got)
		if rdRat(got).Cmp(new(big.Rat).SetInt(want[rd])) != 0 || q != max(qx, 0) || decimal.Signbit(got) != decimal.Signbit(x) {
			t.Errorf("%v.ToIntegral(%s) = %s, want %s with exponent %d and the sign of x", rd, rdStr(x), rdStr(got), want[rd], max(qx, 0))
		}
	}
	for _, p := range []struct {
		rd decimal.RoundingDirection
		f  func(D) D
	}{
		{decimal.RoundTowardZero, decimal.Trunc[D]}, {decimal.RoundTowardNegative, decimal.Floor[D]},
		{decimal.RoundTowardPositive, decimal.Ceil[D]}, {decimal.RoundTiesToAway, decimal.Round[D]},
		{decimal.RoundTiesToEven, decimal.RoundToEven[D]},
	} {
		if g, w := p.rd.ToIntegral(x), p.f(x); bitsOf(g) != bitsOf(w) {
			t.Errorf("%v.ToIntegral(%s) = %s, not the bits of the function's %s", p.rd, rdStr(x), rdStr(g), rdStr(w))
		}
	}
}

// TestDecimal64From checks the conversions to decimal64 in every
// direction against the exact value of the operand, as TestDirected does
// for the arithmetic: decimal128 operands of up to 34 digits over
// decimal64's exponent range (subnormal results included), and int64 and
// uint64 operands of every length. RoundTiesToEven must give Go's
// conversion, and an exact result its bits in every direction.
func TestDecimal64From(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	for i := range rdTrials() {
		x := rdMk[decimal128](rdRand(rng, 19, 410))
		if i%2 == 0 { // 34-digit operands
			x = x*1e15 + rdMk[decimal128](rdRand(rng, 19, 410))
		}
		if decimal.IsInf(x, 0) || decimal.Abs(x) >= decimal.MaxDecimal64 {
			continue // overflow: TestDecimal64FromOverflow
		}
		rdConvCheck(t, "Decimal64FromDecimal128("+rdStr(x)+")", rdRat(x), decimal64(x),
			func(rd decimal.RoundingDirection) decimal64 { return rd.Decimal64FromDecimal128(x) })

		n := int64(rng.Uint64() >> rng.IntN(64))
		if rng.IntN(2) == 0 {
			n = -n
		}
		rdConvCheck(t, "Decimal64FromInt64("+strconv.FormatInt(n, 10)+")", new(big.Rat).SetInt64(n), decimal64(n),
			func(rd decimal.RoundingDirection) decimal64 { return rd.Decimal64FromInt64(n) })
		u := rng.Uint64() >> rng.IntN(64)
		rdConvCheck(t, "Decimal64FromUint64("+strconv.FormatUint(u, 10)+")", new(big.Rat).SetUint64(u), decimal64(u),
			func(rd decimal.RoundingDirection) decimal64 { return rd.Decimal64FromUint64(u) })
	}
	for _, n := range []int64{0, 1, -1, 9999999999999999, 10000000000000000, 12345678901234565, -12345678901234565, 1<<63 - 1, -1 << 63} {
		rdConvCheck(t, "Decimal64FromInt64("+strconv.FormatInt(n, 10)+")", new(big.Rat).SetInt64(n), decimal64(n),
			func(rd decimal.RoundingDirection) decimal64 { return rd.Decimal64FromInt64(n) })
	}
	for _, u := range []uint64{0, 1 << 63, 1<<64 - 1, 12345678901234565000} {
		rdConvCheck(t, "Decimal64FromUint64("+strconv.FormatUint(u, 10)+")", new(big.Rat).SetUint64(u), decimal64(u),
			func(rd decimal.RoundingDirection) decimal64 { return rd.Decimal64FromUint64(u) })
	}
}

// rdConvCheck is rdCheck for a conversion to decimal64, adding that an
// exact result has the bits of Go's conversion, conv, in every direction.
func rdConvCheck(t *testing.T, op string, exact *big.Rat, conv decimal64, f func(decimal.RoundingDirection) decimal64) {
	t.Helper()
	rdCheck(t, 16, op, conv, conv, exact, f, conv)
	if rdRat(conv).Cmp(exact) == 0 {
		for _, rd := range rdDirs {
			if got := f(rd); rdBits64(got) != rdBits64(conv) {
				t.Errorf("%v.%s = %s, want the bits of the conversion, %s", rd, op, rdStr(got), rdStr(conv))
			}
		}
	}
}

// TestDecimal64FromOverflow checks the results beyond decimal64's range,
// which IEEE 754-2019 clause 7.4 gives by direction, and the special values.
func TestDecimal64FromOverflow(t *testing.T) {
	inf, maxv := decimal.Inf[decimal64](1), decimal64(decimal.MaxDecimal64)
	for _, x := range []decimal128{1e385, 9.9999999999999995e384, decimal.MaxDecimal128} {
		for _, neg := range []bool{false, true} {
			v, big, max := x, inf, maxv
			if neg {
				v, big, max = -x, -inf, -maxv
			}
			want := map[decimal.RoundingDirection]decimal64{
				decimal.RoundTiesToEven: big, decimal.RoundTiesToAway: big, decimal.RoundAwayFromZero: big,
				decimal.RoundTowardZero: max, decimal.Round05Up: max,
				decimal.RoundTowardPositive: big, decimal.RoundTowardNegative: max,
			}
			if neg {
				want[decimal.RoundTowardPositive], want[decimal.RoundTowardNegative] = max, big
			}
			for rd, w := range want {
				if got := rd.Decimal64FromDecimal128(v); rdBits64(got) != rdBits64(w) {
					t.Errorf("%v.Decimal64FromDecimal128(%s) = %s, want %s", rd, rdStr(v), rdStr(got), rdStr(w))
				}
			}
		}
	}
	for _, rd := range rdDirs {
		for _, x := range []decimal128{decimal.Inf[decimal128](1), decimal.Inf[decimal128](-1)} {
			if got := rd.Decimal64FromDecimal128(x); !decimal.IsInf(got, 0) || decimal.Signbit(got) != decimal.Signbit(x) {
				t.Errorf("%v.Decimal64FromDecimal128(%s) = %s", rd, rdStr(x), rdStr(got))
			}
		}
		if got := rd.Decimal64FromDecimal128(decimal.SignalingNaNWithPayload[decimal128](7)); !decimal.IsNaN(got) || decimal.IsSignaling(got) {
			t.Errorf("%v.Decimal64FromDecimal128(sNaN) = %s, want a quiet NaN", rd, rdStr(got))
		}
	}
}

// TestDecimalFromFloat checks the conversions from binary floating point
// in every direction against the exact binary value, as TestDirected does
// for the arithmetic: random float64 and float32 bit patterns (subnormals
// included) and edge cases, to both widths. RoundTiesToEven must give Go's
// conversion.
func TestDecimalFromFloat(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	f64s := []float64{0, 1, 0.1, 0.5, 1.0 / 3, 1e16, 1e17 + 8, 123456789012345680000, math.MaxFloat64, math.SmallestNonzeroFloat64, 0x1p-1022, 2.5, 9007199254740993}
	f32s := []float32{0, 1, 0.1, 0.5, 1.0 / 3, 16777217, math.MaxFloat32, math.SmallestNonzeroFloat32, 0x1p-126}
	for range rdTrials() {
		if f := math.Float64frombits(rng.Uint64()); !math.IsNaN(f) && !math.IsInf(f, 0) {
			f64s = append(f64s, f)
		}
		if f := math.Float32frombits(rng.Uint32()); !math.IsNaN(float64(f)) && !math.IsInf(float64(f), 0) {
			f32s = append(f32s, f)
		}
	}
	for _, f := range f64s {
		for _, f := range []float64{f, -f} {
			s, exact := strconv.FormatFloat(f, 'g', -1, 64), new(big.Rat).SetFloat64(f)
			rdCheck(t, 16, "Decimal64FromFloat64("+s+")", 0, 0, exact,
				func(rd decimal.RoundingDirection) decimal64 { return rd.Decimal64FromFloat64(f) }, decimal64(f))
			rdCheck(t, 34, "Decimal128FromFloat64("+s+")", 0, 0, exact,
				func(rd decimal.RoundingDirection) decimal128 { return rd.Decimal128FromFloat64(f) }, decimal128(f))
			rdFloatBits(t, s, decimal64(f), decimal128(f), decimal.RoundTiesToEven.Decimal64FromFloat64(f), decimal.RoundTiesToEven.Decimal128FromFloat64(f))
		}
	}
	for _, f := range f32s {
		for _, f := range []float32{f, -f} {
			s, exact := strconv.FormatFloat(float64(f), 'g', -1, 32), new(big.Rat).SetFloat64(float64(f))
			rdCheck(t, 16, "Decimal64FromFloat32("+s+")", 0, 0, exact,
				func(rd decimal.RoundingDirection) decimal64 { return rd.Decimal64FromFloat32(f) }, decimal64(f))
			rdCheck(t, 34, "Decimal128FromFloat32("+s+")", 0, 0, exact,
				func(rd decimal.RoundingDirection) decimal128 { return rd.Decimal128FromFloat32(f) }, decimal128(f))
			rdFloatBits(t, s, decimal64(f), decimal128(f), decimal.RoundTiesToEven.Decimal64FromFloat32(f), decimal.RoundTiesToEven.Decimal128FromFloat32(f))
			for _, rd := range rdDirs {
				if a, b := rd.Decimal64FromFloat32(f), rd.Decimal64FromFloat64(float64(f)); rdBits64(a) != rdBits64(b) {
					t.Errorf("%v.Decimal64FromFloat32(%s) = %s, Decimal64FromFloat64 of it %s", rd, s, rdStr(a), rdStr(b))
				}
				if a, b := rd.Decimal128FromFloat32(f), rd.Decimal128FromFloat64(float64(f)); rdBits128(a) != rdBits128(b) {
					t.Errorf("%v.Decimal128FromFloat32(%s) = %s, Decimal128FromFloat64 of it %s", rd, s, rdStr(a), rdStr(b))
				}
			}
		}
	}
	for _, rd := range rdDirs {
		for _, f := range []float64{math.Inf(1), math.Inf(-1)} {
			if g, h := rd.Decimal64FromFloat64(f), rd.Decimal128FromFloat64(f); !decimal.IsInf(g, int(f/math.Abs(f))) || !decimal.IsInf(h, int(f/math.Abs(f))) {
				t.Errorf("%v from %v = %s, %s", rd, f, rdStr(g), rdStr(h))
			}
		}
		if g, h := rd.Decimal64FromFloat64(math.NaN()), rd.Decimal128FromFloat32(float32(math.NaN())); !decimal.IsNaN(g) || !decimal.IsNaN(h) || decimal.IsSignaling(g) || decimal.IsSignaling(h) {
			t.Errorf("%v from NaN = %s, %s, want quiet NaNs", rd, rdStr(g), rdStr(h))
		}
	}
}

// rdFloatBits checks that RoundTiesToEven gives the bits of Go's
// conversions, quantum included.
func rdFloatBits(t *testing.T, s string, c64 decimal64, c128 decimal128, m64 decimal64, m128 decimal128) {
	t.Helper()
	if rdBits64(m64) != rdBits64(c64) {
		t.Errorf("RoundTiesToEven.Decimal64From(%s) = %s, conversion %s", s, rdStr(m64), rdStr(c64))
	}
	if rdBits128(m128) != rdBits128(c128) {
		t.Errorf("RoundTiesToEven.Decimal128From(%s) = %s, conversion %s", s, rdStr(m128), rdStr(c128))
	}
}

// TestComposeDir checks RoundingDirection.Compose in every direction
// against the exact value: random coefficients of up to 39 digits (128
// bits) and exponents down into the subnormal range, for both widths. An
// exact result must have the bits of Compose in every direction, exponent
// exp included.
func TestComposeDir(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 10))
	if got, want := decimal.RoundTowardZero.Compose[decimal64](false, 0, 12345678901234567, 0), decimal64(1234567890123456e1); rdBits64(got) != rdBits64(want) {
		t.Errorf("RoundTowardZero.Compose[decimal64](12345678901234567) = %s, want %s", rdStr(got), rdStr(want))
	}
	for range rdTrials() {
		neg := rng.IntN(2) == 0
		hi, lo := rng.Uint64(), rng.Uint64()
		if s := rng.IntN(128); s >= 64 {
			hi, lo = 0, lo>>(s-64)
		} else {
			hi >>= s
		}
		// Keep the value below each format's largest: 39 digits at most.
		composeCheck[decimal64](t, neg, hi, lo, rng.IntN(345+430)-430, 16)
		composeCheck[decimal128](t, neg, hi, lo, rng.IntN(6105+6220)-6220, 34)
	}
	for _, rd := range rdDirs {
		for _, neg := range []bool{false, true} {
			x := rd.Compose[decimal64](neg, 0, 1, 385)
			y := rd.Compose[decimal128](neg, 0, 1, 6145)
			wantInf := rd == decimal.RoundTiesToEven || rd == decimal.RoundTiesToAway || rd == decimal.RoundAwayFromZero ||
				(rd == decimal.RoundTowardPositive && !neg) || (rd == decimal.RoundTowardNegative && neg)
			if decimal.IsInf(x, 0) != wantInf || decimal.IsInf(y, 0) != wantInf || decimal.Signbit(x) != neg || decimal.Signbit(y) != neg {
				t.Errorf("%v.Compose(neg=%v, 1E+385 / 1E+6145) = %s, %s; want infinity %v", rd, neg, rdStr(x), rdStr(y), wantInf)
			}
			if !wantInf && (x != decimal64(decimal.MaxDecimal64)*decimal64(rdSign(neg)) || y != decimal.MaxDecimal128*decimal128(rdSign(neg))) {
				t.Errorf("%v.Compose(neg=%v) overflow = %s, %s; want the largest finite value", rd, neg, rdStr(x), rdStr(y))
			}
		}
	}
}

func rdSign(neg bool) int {
	if neg {
		return -1
	}
	return 1
}

func composeCheck[D decimal.Decimal](t *testing.T, neg bool, hi, lo uint64, exp, digits int) {
	t.Helper()
	c := new(big.Int).Lsh(new(big.Int).SetUint64(hi), 64)
	c.Or(c, new(big.Int).SetUint64(lo))
	if neg {
		c.Neg(c)
	}
	exact := new(big.Rat).SetInt(c)
	p := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(max(exp, -exp))), nil))
	if exp >= 0 {
		exact.Mul(exact, p)
	} else {
		exact.Quo(exact, p)
	}
	var zero D
	op := "Compose(" + strconv.FormatBool(neg) + ", " + c.String() + "E" + strconv.Itoa(exp) + ")"
	conv := decimal.Compose[D](neg, hi, lo, exp)
	rdCheck(t, digits, op, zero, zero, exact, func(rd decimal.RoundingDirection) D { return rd.Compose[D](neg, hi, lo, exp) }, conv)
	if rdRat(conv).Cmp(exact) == 0 {
		for _, rd := range rdDirs {
			if got := rd.Compose[D](neg, hi, lo, exp); !decimal.SameQuantum(got, conv) || decimal.Signbit(got) != decimal.Signbit(conv) || got != conv {
				t.Errorf("%v.%s = %s, want the exact Compose, %s", rd, op, rdStr(got), rdStr(conv))
			}
		}
	}
}

// TestLdexpDir checks RoundingDirection.Ldexp in every direction against
// the exact value: random operands of every length scaled into the
// subnormal range, across the normal range (where the result is exact and
// must have Ldexp's bits in every direction) and past the largest value.
func TestLdexpDir(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 12))
	for _, rd := range []decimal.RoundingDirection{decimal.RoundTiesToEven, decimal.RoundTowardZero, decimal.RoundAwayFromZero} {
		want := map[decimal.RoundingDirection]decimal64{decimal.RoundTiesToEven: 1e-398, decimal.RoundTowardZero: 1e-398, decimal.RoundAwayFromZero: 2e-398}[rd]
		if got := rd.Ldexp(decimal64(1.234), -398); rdBits64(got) != rdBits64(want) {
			t.Errorf("%v.Ldexp(1.234, -398) = %s, want %s", rd, rdStr(got), rdStr(want))
		}
	}
	for i := range rdTrials() {
		x64 := rdMk[decimal64](rdRand(rng, 16, 30))
		x128 := rdMk[decimal128](rdRand(rng, 19, 30))
		if i%2 == 0 {
			x128 = x128*1e15 + rdMk[decimal128](rdRand(rng, 19, 30))
		}
		n64, n128 := rng.IntN(860)-440, rng.IntN(12400)-6220
		ldexpCheck(t, x64, n64, 16)
		ldexpCheck(t, x128, n128, 34)
	}
	for _, rd := range rdDirs {
		for _, x := range []decimal64{decimal.Inf[decimal64](1), decimal.Inf[decimal64](-1), decimal.NaN[decimal64]()} {
			if got, want := rd.Ldexp(x, 5), decimal.Ldexp(x, 5); rdBits64(got) != rdBits64(want) {
				t.Errorf("%v.Ldexp(%s, 5) = %s, want %s", rd, rdStr(x), rdStr(got), rdStr(want))
			}
		}
		if got := rd.Ldexp(decimal.SignalingNaNWithPayload[decimal128](7), 5); !decimal.IsNaN(got) || decimal.IsSignaling(got) {
			t.Errorf("%v.Ldexp(sNaN) = %s, want a quiet NaN", rd, rdStr(got))
		}
	}
}

func ldexpCheck[D decimal.Decimal](t *testing.T, x D, n, digits int) {
	t.Helper()
	if x == 0 {
		return
	}
	exact := rdRat(x)
	p := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(max(n, -n))), nil))
	if n >= 0 {
		exact.Mul(exact, p)
	} else {
		exact.Quo(exact, p)
	}
	op := "Ldexp(" + rdStr(x) + ", " + strconv.Itoa(n) + ")"
	conv := decimal.Ldexp(x, n)
	if decimal.IsInf(conv, 0) || decimal.Abs(conv) == decimal.Abs(decimal.RoundTowardZero.Ldexp(x, n)) && decimal.IsInf(decimal.RoundAwayFromZero.Ldexp(x, n), 0) {
		// Overflow: checked by direction.
		for _, rd := range rdDirs {
			got := rd.Ldexp(x, n)
			inf := rd == decimal.RoundTiesToEven || rd == decimal.RoundTiesToAway || rd == decimal.RoundAwayFromZero ||
				(rd == decimal.RoundTowardPositive) == (x > 0) && (rd == decimal.RoundTowardPositive || rd == decimal.RoundTowardNegative)
			if decimal.IsInf(got, 0) != inf || decimal.Signbit(got) != decimal.Signbit(x) {
				t.Errorf("%v.%s = %s, want infinity %v", rd, op, rdStr(got), inf)
			}
		}
		return
	}
	var zero D
	rdCheck(t, digits, op, zero, zero, exact, func(rd decimal.RoundingDirection) D { return rd.Ldexp(x, n) }, conv)
	if rdRat(conv).Cmp(exact) == 0 {
		for _, rd := range rdDirs {
			if got := rd.Ldexp(x, n); !decimal.SameQuantum(got, conv) || got != conv {
				t.Errorf("%v.%s = %s, want the exact Ldexp, %s", rd, op, rdStr(got), rdStr(conv))
			}
		}
	}
}
