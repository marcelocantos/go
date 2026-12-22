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

// TestFixedPointTables recomputes the tables of fixedpointtables.go with
// math/big: each constant is its value times 2^(its fraction bits),
// rounded to nearest, but for the rows of fixedPow10, which are rounded
// down; pow10Words is exact and pow10Float rounded to nearest.
func TestFixedPointTables(t *testing.T) {
	one := func() *big.Float { return bigf().SetInt64(1) }
	ratio := func(a, b int64) *big.Float { return bigf().Quo(bigf().SetInt64(a), bigf().SetInt64(b)) }
	pow10 := func(k int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(k)), nil) }
	check := func(name string, w []uint64, v *big.Float, frac int, down bool) {
		t.Helper()
		s := bigf().SetMantExp(v, frac)
		if !down {
			s.Add(s, bigf().SetFloat64(0.5))
		}
		want, _ := s.Int(nil)
		if got := bigWords(w); got.Cmp(want) != 0 {
			t.Errorf("%s = %#x, want %#x", name, got, want)
		}
	}
	ln10, ln2 := bigLog(bigf().SetInt64(10)), bigLog(bigf().SetInt64(2))
	check("fixedLn10", FixedLn10[:], bigf().Sub(ln10, bigf().SetInt64(2)), 256, false)
	check("fixedLn2", FixedLn2[:], ln2, 256, false)
	check("fixedInvLn2", FixedInvLn2[:], bigf().Quo(one(), ln2), 511, false)
	check("fixedInvLn10", FixedInvLn10[:], bigf().Quo(one(), ln10), 512, false)
	for j := range FixedPow10 {
		v := bigf().Quo(one(), bigf().SetInt(pow10(16*j)))
		check(fmt.Sprintf("fixedPow10[%d]", j), FixedPow10[j][:], v, int(FixedPow10Shift[j]), true)
		if w := FixedPow10[j][3]; w>>63 != 1 {
			t.Errorf("fixedPow10[%d] is not normalized: top word %#x", j, w)
		}
	}
	for i := range ExpTable1 {
		check(fmt.Sprintf("expTable1[%d]", i), ExpTable1[i][:], bigExp(ratio(int64(i), 4)), 188, false)
	}
	for i := range ExpTable2 {
		check(fmt.Sprintf("expTable2[%d]", i), ExpTable2[i][:], bigf().Sub(bigExp(ratio(int64(i), 32)), one()), 192, false)
		check(fmt.Sprintf("expTable3[%d]", i), ExpTable3[i][:], bigf().Sub(bigExp(ratio(int64(i), 256)), one()), 192, false)
	}
	f := big.NewInt(1)
	for n := 2; n < len(FixedInvFact); n++ {
		f.Mul(f, big.NewInt(int64(n)))
		check(fmt.Sprintf("fixedInvFact[%d]", n), FixedInvFact[n][:], bigf().Quo(one(), bigf().SetInt(f)), 192, false)
	}
	for n := 2; n < len(FixedInv); n++ {
		check(fmt.Sprintf("fixedInv[%d]", n), FixedInv[n][:], ratio(1, int64(n)), 192, false)
	}
	// Each multiplier a / 2^bits is the least just above 1 / (1 + i/2^step),
	// and its table holds -ln(a / 2^bits).
	logs := []struct {
		scale      []uint16
		table      [][3]uint64
		bits, step int
	}{
		{LogScale1[:], LogTable1[:], 6, 3},
		{LogScale2[:], LogTable2[:], 9, 6},
		{LogScale3[:], LogTable3[:], 12, 9},
	}
	for k, l := range logs {
		for i, a := range l.scale {
			// a is the ceiling of 2^(bits+step) / (2^step + i).
			den := int64(1)<<l.step + int64(i)
			if want := (int64(1)<<(l.bits+l.step) + den - 1) / den; int64(a) != want {
				t.Errorf("logScale%d[%d] = %d, want %d", k+1, i, a, want)
			}
			v := bigf().Neg(bigLog(ratio(int64(a), int64(1)<<l.bits)))
			check(fmt.Sprintf("logTable%d[%d]", k+1, i), l.table[i][:], v, 192, false)
		}
	}
	for k := range Pow10Words {
		if got, want := bigWords(Pow10Words[k][:]), pow10(k); got.Cmp(want) != 0 {
			t.Errorf("pow10Words[%d] = %v, want %v", k, got, want)
		}
	}
	for i, got := range Pow10Float {
		k := i - 83
		v := new(big.Rat).SetInt(pow10(max(k, 0)))
		if k < 0 {
			v.SetFrac(big.NewInt(1), pow10(-k))
		}
		if want, _ := v.Float64(); got != want {
			t.Errorf("pow10Float[%d] = %g, want %g", i, got, want)
		}
	}
}
