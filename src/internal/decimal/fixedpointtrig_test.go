// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal_test

import (
	"fmt"
	. "internal/decimal"
	"math/big"
	"testing"
)

// trigPrec is enough bits for every constant below, wideInvPi's 21,632
// fraction bits included, with a margin.
const trigPrec = 22000

func trigf() *big.Float { return new(big.Float).SetPrec(trigPrec) }

// bigAtanInv returns atan(1/n), by its series.
func bigAtanInv(n int64) *big.Float {
	x := trigf().Quo(trigf().SetInt64(1), trigf().SetInt64(n))
	x2 := trigf().Mul(x, x)
	sum, term := trigf().Set(x), trigf().Set(x)
	eps := trigf().SetMantExp(trigf().SetInt64(1), -trigPrec-8)
	for k := int64(1); ; k++ {
		term.Mul(term, x2)
		t := trigf().Quo(term, trigf().SetInt64(2*k+1))
		if t.Cmp(eps) < 0 {
			return sum
		}
		if k&1 == 1 {
			sum.Sub(sum, t)
		} else {
			sum.Add(sum, t)
		}
	}
}

// bigPi returns pi by Machin's formula, 16 atan(1/5) - 4 atan(1/239).
func bigPi() *big.Float {
	a := trigf().Mul(bigAtanInv(5), trigf().SetInt64(16))
	b := trigf().Mul(bigAtanInv(239), trigf().SetInt64(4))
	return a.Sub(a, b)
}

// bigSeries returns sum of (-1)^k x^(2k + odd) / (2k + odd)!, sin x for
// odd 1 and cos x for odd 0, for a small x.
func bigSeries(x *big.Float, odd int64) *big.Float {
	x2 := trigf().Mul(x, x)
	term := trigf().SetInt64(1)
	if odd == 1 {
		term.Set(x)
	}
	sum := trigf().Set(term)
	eps := trigf().SetMantExp(trigf().SetInt64(1), -1000)
	for k := int64(1); term.Sign() != 0; k++ {
		term.Mul(term, x2)
		term.Quo(term, trigf().SetInt64((2*k+odd-1)*(2*k+odd)))
		term.Neg(term)
		sum.Add(sum, term)
		if trigf().Abs(term).Cmp(eps) < 0 {
			break
		}
	}
	return sum
}

// bigAtan returns atan x for x from 0 to 1/2: atan x = 2 atan(x / (1 +
// sqrt(1 + x²))) brings it below 1/8, then the series.
func bigAtan(x *big.Float) *big.Float {
	one := trigf().SetInt64(1)
	h := trigf().Mul(x, x)
	h.Add(h, one)
	h.Sqrt(h)
	h.Add(h, one)
	y := trigf().Quo(x, h) // tan of half the angle
	y2 := trigf().Mul(y, y)
	sum, term := trigf().Set(y), trigf().Set(y)
	eps := trigf().SetMantExp(one, -1000)
	for k := int64(1); ; k++ {
		term.Mul(term, y2)
		term.Neg(term)
		t := trigf().Quo(term, trigf().SetInt64(2*k+1))
		sum.Add(sum, t)
		if trigf().Abs(t).Cmp(eps) < 0 {
			return sum.Mul(sum, trigf().SetInt64(2))
		}
	}
}

// TestTrigTables recomputes the tables of fixedpointtrigtables.go and the
// constants of wideprecisionkernel.go with math/big: each is its value
// times 2^(its fraction bits), rounded to nearest, but for the reciprocals
// of pi, which are rounded down.
func TestTrigTables(t *testing.T) {
	check := func(name string, w []uint64, v *big.Float, frac int, down bool) {
		t.Helper()
		s := trigf().SetMantExp(v, frac)
		if !down {
			s.Add(s, trigf().SetFloat64(0.5))
		}
		want, _ := s.Int(nil)
		if got := bigWords(w); got.Cmp(want) != 0 {
			t.Errorf("%s = %#x, want %#x", name, got, want)
		}
	}
	pi := bigPi()
	quarter := trigf().Quo(pi, trigf().SetInt64(4))
	invPi := trigf().Quo(trigf().SetInt64(1), pi)
	check("trigPiOver4", TrigPiOver4[:], quarter, 192, false)
	check("trigInvPi", TrigInvPi[:], invPi, 512, true)
	for j := range TrigSin {
		a := trigf().Mul(pi, trigf().SetInt64(int64(j)))
		a.Quo(a, trigf().SetInt64(1024))
		check(fmt.Sprintf("trigSin[%d]", j), TrigSin[j][:], bigSeries(a, 1), 192, false)
		vers := trigf().Sub(trigf().SetInt64(1), bigSeries(a, 0))
		check(fmt.Sprintf("trigVers[%d]", j), TrigVers[j][:], vers, 192, false)
	}
	for j := range TrigAtanMid {
		x := trigf().Quo(trigf().SetInt64(int64(2*j+1)), trigf().SetInt64(128))
		check(fmt.Sprintf("trigAtanMid[%d]", j), TrigAtanMid[j][:], bigAtan(x), 192, false)
	}
	for k := 1; k < len(TrigOddInv); k++ {
		v := trigf().Quo(trigf().SetInt64(1), trigf().SetInt64(int64(2*k+1)))
		check(fmt.Sprintf("trigOddInv[%d]", k), TrigOddInv[k][:], v, 192, false)
	}
	check("wideLn2", WideLn2[:], bigLog(trigf().SetInt64(2)), 768, false)
	check("widePi", WidePi[:], quarter, 768, false)
	check("wideInvPi", WideInvPi[:], invPi, 64*len(WideInvPi), true)

	// pi/4, pi/2, 3pi/4 and pi: their first 34 digits, and whether the
	// rest is above a half.
	c, above := TrigDecConstants()
	for i, k := range []struct {
		num, den int64
		pow      int
	}{{1, 4, 34}, {1, 2, 33}, {3, 4, 33}, {1, 1, 33}} {
		v := trigf().Mul(pi, trigf().SetInt64(k.num))
		v.Quo(v, trigf().SetInt64(k.den))
		v.Mul(v, trigf().SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(k.pow)), nil)))
		z, _ := v.Int(nil)
		frac := trigf().Sub(v, trigf().SetInt(z))
		wantAbove := frac.Cmp(trigf().SetFloat64(0.5)) > 0
		if got := new(big.Int).Lsh(new(big.Int).SetUint64(c[i].Hi), 64); got.Or(got, new(big.Int).SetUint64(c[i].Lo)).Cmp(z) != 0 || above[i] != wantAbove {
			t.Errorf("decimal constant %d: %#x %#x above %v, want %v above %v", i, c[i].Hi, c[i].Lo, above[i], z, wantAbove)
		}
	}
}
