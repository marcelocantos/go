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

// BenchmarkTrigonometric measures the trigonometric, inverse
// trigonometric and hyperbolic functions of IEEE 754-2019 clause 9.2 on
// angles and ratios of every 34 digits, which take the fixed-point paths,
// and one row, Sin/128/huge, on arguments far beyond 10^38, which take
// the wide-precision kernel's reduction.
func BenchmarkTrigonometric(b *testing.B) {
	const m = 7
	third := decimal128(1) / 3
	angles := []decimal128{third, 1.2 * third, 0.1 + third, 2.5 * third, 4 * third, 0.05 * third, 3.5 * third, 1.9 * third}
	ratios := []decimal128{third, -0.6 * third, 0.9 * third, 1.5 * third, -2.1 * third, 0.3 * third, 2.7 * third, -0.15 * third}
	above1 := []decimal128{1 + third, 2 + third, 1.5 + third, 10 + third, 3 + third, 1.01 + third, 7 + third, 100 + third}
	huge := []decimal128{1e100 * third, 7e300 * third, 3e1000 * third, 1e6000 * third, 5e50 * third, 9e200 * third, 2e4000 * third, 8e80 * third}
	unary := []struct {
		name string
		f    func(decimal128) decimal128
		xs   []decimal128
	}{
		{"Sin/128", decimal.Sin[decimal128], angles},
		{"Sin/128/huge", decimal.Sin[decimal128], huge},
		{"Cos/128", decimal.Cos[decimal128], angles},
		{"Tan/128", decimal.Tan[decimal128], angles},
		{"SinPi/128", decimal.SinPi[decimal128], ratios},
		{"CosPi/128", decimal.CosPi[decimal128], ratios},
		{"TanPi/128", decimal.TanPi[decimal128], ratios},
		{"Asin/128", decimal.Asin[decimal128], ratios},
		{"Acos/128", decimal.Acos[decimal128], ratios},
		{"Atan/128", decimal.Atan[decimal128], angles},
		{"AsinPi/128", decimal.AsinPi[decimal128], ratios},
		{"AcosPi/128", decimal.AcosPi[decimal128], ratios},
		{"AtanPi/128", decimal.AtanPi[decimal128], angles},
		{"Sinh/128", decimal.Sinh[decimal128], angles},
		{"Cosh/128", decimal.Cosh[decimal128], angles},
		{"Tanh/128", decimal.Tanh[decimal128], angles},
		{"Asinh/128", decimal.Asinh[decimal128], angles},
		{"Acosh/128", decimal.Acosh[decimal128], above1},
		{"Atanh/128", decimal.Atanh[decimal128], ratios},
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
	b.Run("Atan2/128", func(b *testing.B) {
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Atan2(ratios[i&m], angles[(i+3)&m])
		}
		moneySink128 = s
	})
	b.Run("Atan2Pi/128", func(b *testing.B) {
		var s decimal128
		for i := 0; i < b.N; i++ {
			s = decimal.Atan2Pi(ratios[i&m], angles[(i+3)&m])
		}
		moneySink128 = s
	})
	b.Run("Sin/64", func(b *testing.B) {
		var s decimal64
		for i := 0; i < b.N; i++ {
			s = decimal.Sin(decimal64(angles[i&m]))
		}
		moneySink64 = s
	})
}
