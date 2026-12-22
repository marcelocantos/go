// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.decimal

package decimal_test

import (
	"math/decimal"
	"testing"
)

// BenchmarkElementary measures the square root, the powers, the
// exponential and the logarithms on the operands a program has: amounts,
// rates and counts. A row named exact has a result that is found from the
// coefficients; the others go through the multiple-precision arithmetic
// once.
func BenchmarkElementary(b *testing.B) {
	const m = 7
	rates := []decimal128{0.0125, 0.0450, 0.0001, 0.0875, 0.0025, 0.0650, 0.1200, 0.0399}
	amounts := money128
	squares := []decimal128{2.25, 6.25, 1.5625, 0.0625, 144, 1.21, 10000, 0.81}
	b.Run("Sqrt/128", func(b *testing.B) {
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Sqrt(amounts[i&m])
		}
		moneySink128 = s
	})
	b.Run("Sqrt/128/exact", func(b *testing.B) {
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Sqrt(squares[i&m])
		}
		moneySink128 = s
	})
	b.Run("Sqrt/64", func(b *testing.B) {
		var s decimal64
		for i := 0; i < b.N; i++ {
			s = decimal.Sqrt(money64[i&m])
		}
		moneySink64 = s
	})
	b.Run("Exp/128", func(b *testing.B) {
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Exp(rates[i&m])
		}
		moneySink128 = s
	})
	b.Run("Log/128", func(b *testing.B) {
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Log(amounts[i&m])
		}
		moneySink128 = s
	})
	b.Run("Log10/128", func(b *testing.B) {
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Log10(amounts[i&m])
		}
		moneySink128 = s
	})
	b.Run("Pow/128", func(b *testing.B) {
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Pow(amounts[i&m], rates[(i+3)&m])
		}
		moneySink128 = s
	})
	b.Run("Pown/128", func(b *testing.B) { // a growth factor over 30 years of months
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Pown(1+rates[i&m], 360)
		}
		moneySink128 = s
	})
	b.Run("Pown/128/exact", func(b *testing.B) {
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Pown(squares[i&m], 3)
		}
		moneySink128 = s
	})
	b.Run("Compound/128", func(b *testing.B) {
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Compound(rates[i&m], 360)
		}
		moneySink128 = s
	})
	b.Run("Compound/64", func(b *testing.B) {
		var s decimal64
		for i := 0; i < b.N; i++ {
			s = decimal.Compound(decimal64(rates[i&m]), 360)
		}
		moneySink64 = s
	})
	// The three rows below have the operands of the UW-Madison risk
	// and banking benchmarks: a base or a rate that is a quotient, with
	// all 34 digits.
	b.Run("Pown/128/quotient", func(b *testing.B) { // a growth factor over five years
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Pown(1+rates[i&m]/7, 5)
		}
		moneySink128 = s
	})
	b.Run("Pow/128/twelfth", func(b *testing.B) { // a monthly factor from a yearly one
		var s decimal128
		twelfth := decimal128(1) / 12
		for i := 0; i < b.N; i++ {
			s = decimal.Pow(1+rates[i&m], twelfth)
		}
		moneySink128 = s
	})
	b.Run("Compound/128/quotient", func(b *testing.B) { // a discount factor at a monthly rate
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Compound(rates[i&m]/12, -360+(i&m)*40)
		}
		moneySink128 = s
	})
	b.Run("Rootn/128", func(b *testing.B) { // a monthly factor from a yearly one
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Rootn(1+rates[i&m], 12)
		}
		moneySink128 = s
	})
	b.Run("Ldexp/128", func(b *testing.B) {
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Ldexp(amounts[i&m], 2)
		}
		moneySink128 = s
	})
	b.Run("Logb/128", func(b *testing.B) {
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Logb(amounts[i&m])
		}
		moneySink128 = s
	})
	b.Run("Nextafter/128", func(b *testing.B) {
		var s decimal128
		inf := decimal.Inf[decimal128](1)
		for i := 0; i < b.N; i++ {
			s = decimal.Nextafter(amounts[i&m], inf)
		}
		moneySink128 = s
	})
}

// BenchmarkExponential measures the exponentials, logarithms and powers
// of IEEE 754-2019 clause 9.2 that follow Exp and Log, on rates and
// amounts. A row named exact has a result that is found from the
// operands.
func BenchmarkExponential(b *testing.B) {
	const m = 7
	rates := []decimal128{0.0125, 0.0450, 0.0001, 0.0875, 0.0025, 0.0650, 0.1200, 0.0399}
	amounts := money128
	ints := []decimal128{3, 10, -2, 7, 12, -5, 1, 20}
	legs := []decimal128{3, 4, 5, 12, 8, 15, 7, 24}
	// Below 10^-35, where ln(1 + x) is x nudged toward zero.
	tiny := []decimal128{1e-40, -3.5e-50, 7.25e-36, 1e-300, -2e-100, 9.99e-37, 4.2e-6000, -1e-38}
	unary := []struct {
		name string
		f    func(decimal128) decimal128
		xs   []decimal128
	}{
		{"Expm1/128", decimal.Expm1[decimal128], rates},
		{"Exp2/128", decimal.Exp2[decimal128], rates},
		{"Exp2/128/exact", decimal.Exp2[decimal128], ints},
		{"Exp2m1/128", decimal.Exp2m1[decimal128], rates},
		{"Exp10/128", decimal.Exp10[decimal128], rates},
		{"Exp10/128/exact", decimal.Exp10[decimal128], ints},
		{"Exp10m1/128", decimal.Exp10m1[decimal128], rates},
		{"Log2/128", decimal.Log2[decimal128], amounts},
		{"Log1p/128", decimal.Log1p[decimal128], rates},
		{"Log1p/128/tiny", decimal.Log1p[decimal128], tiny},
		{"Log2p1/128", decimal.Log2p1[decimal128], rates},
		{"Log10p1/128", decimal.Log10p1[decimal128], rates},
		{"RSqrt/128", decimal.RSqrt[decimal128], amounts},
	}
	for _, u := range unary {
		b.Run(u.name, func(b *testing.B) {
			var s decimal128
			for i := 0; i < b.N; i++ {
				s = u.f(u.xs[i&m])
			}
			moneySink128 = s
		})
	}
	b.Run("Hypot/128", func(b *testing.B) {
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Hypot(amounts[i&m], amounts[(i+3)&m])
		}
		moneySink128 = s
	})
	b.Run("Hypot/128/exact", func(b *testing.B) {
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Hypot(legs[i&6], legs[i&6|1]) // (3, 4), (5, 12), (8, 15), (7, 24)
		}
		moneySink128 = s
	})
	b.Run("Powr/128", func(b *testing.B) {
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Powr(amounts[i&m], rates[(i+3)&m])
		}
		moneySink128 = s
	})
}
