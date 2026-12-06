// run
//go:build goexperiment.decimal

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Pass decimals mixed with floats and integers through every kind of call,
// in more of them than there are registers, so that on linux/ppc64le, which
// passes decimals in floating-point registers and aligns a decimal128 to an
// even/odd pair, every alignment, a skipped register, and the spill to the
// stack occur. Each value must arrive with every bit, NaN payloads included.
package main

import (
	"fmt"
	"reflect"
	"unsafe"
)

type d64 = decimal64
type d128 = decimal128

func bits64(x d64) uint64 { return *(*uint64)(unsafe.Pointer(&x)) }

func bits128(x d128) [2]uint64 { return *(*[2]uint64)(unsafe.Pointer(&x)) }

func mk64(b uint64) d64 { return *(*d64)(unsafe.Pointer(&b)) }

func mk128(lo, hi uint64) d128 {
	w := [2]uint64{lo, hi}
	return *(*d128)(unsafe.Pointer(&w))
}

var (
	a128 = mk128(0x0123456789abcdef, 0x7e00000000000123) // a bit pattern, perhaps a NaN in memory form
	b128 = d128(-12.5)
	c128 = mk128(^uint64(0), 0x8000000000000001)
	e128 = d128(3)
	f128 = mk128(1, 2)
	g128 = d128(-0.0)
	h128 = mk128(0xfeedface, 0xcafebabe)
	a64  = mk64(0x7e000000000000ff)
	b64  = d64(2.5)
	c64  = mk64(0x8000000000000001)
	ff   = 1.25
	gg   = -7.5
)

var failed bool

func check(what string, got, want any) {
	if g, w := fmt.Sprintf("%x", got), fmt.Sprintf("%x", want); g != w {
		fmt.Printf("%s: got %s, want %s\n", what, g, w)
		failed = true
	}
}

func c128s(xs ...d128) [][2]uint64 {
	var r [][2]uint64
	for _, x := range xs {
		r = append(r, bits128(x))
	}
	return r
}

//go:noinline
func floatThen128(f float64, x d128, g float64, y d128) (d128, float64, d128, float64) {
	return y, g, x, f
}

//go:noinline
func d64Then128(p d64, x d128, q d64, y d128, r d64) (d64, d128, d64, d128, d64) {
	return r, y, q, x, p
}

//go:noinline
func many128(a, b, c, d, e, f, g, h d128) (d128, d128, d128, d128, d128, d128, d128, d128) {
	return h, g, f, e, d, c, b, a
}

//go:noinline
func mixedInts(i int, x d128, f float64, s string, y d64, z d128) (string, d128, int, d64, float64, d128) {
	return s, z, i, y, f, x
}

type pair struct {
	F float64
	X d128
	Y d64
}

//go:noinline
func structArg(p pair, q pair) (pair, pair) { return q, p }

//go:noinline
func deep(n int, x d128, f float64, y d64) (d128, float64, d64) {
	var pad [64]byte
	pad[n%64] = byte(n)
	if n == 0 {
		return x, f, y
	}
	r, g, z := deep(n-1, x, f, y)
	_ = pad
	return r, g, z
}

type T struct{ k d128 }

//go:noinline
func (t T) M(f float64, x d128) (d128, d128, float64) { return x, t.k, f }

type I interface {
	M(float64, d128) (d128, d128, float64)
}

func main() {
	{
		x, f, y, g := floatThen128(ff, a128, gg, b128)
		check("floatThen128", []any{c128s(x, y), f, g}, []any{c128s(b128, a128), gg, ff})
	}
	{
		p, x, q, y, r := d64Then128(a64, a128, b64, c128, c64)
		check("d64Then128", []any{bits64(p), bits64(q), bits64(r), c128s(x, y)},
			[]any{bits64(c64), bits64(b64), bits64(a64), c128s(c128, a128)})
	}
	{
		a, b, c, d, e, f, g, h := many128(a128, b128, c128, e128, f128, g128, h128, a128)
		check("many128", c128s(a, b, c, d, e, f, g, h), c128s(a128, h128, g128, f128, e128, c128, b128, a128))
	}
	{
		s, z, i, y, f, x := mixedInts(42, a128, ff, "s", a64, c128)
		check("mixedInts", []any{s, c128s(z, x), i, bits64(y), f}, []any{"s", c128s(c128, a128), 42, bits64(a64), ff})
	}
	{
		p, q := pair{ff, a128, a64}, pair{gg, c128, c64}
		r, s := structArg(p, q)
		check("structArg", []any{r.F, s.F, c128s(r.X, s.X), bits64(r.Y), bits64(s.Y)},
			[]any{gg, ff, c128s(c128, a128), bits64(c64), bits64(a64)})
	}
	{
		x, f, y := deep(10000, a128, ff, a64) // grows the stack: morestack spills and reloads
		check("deep", []any{c128s(x), f, bits64(y)}, []any{c128s(a128), ff, bits64(a64)})
	}
	{
		var i I = T{c128}
		x, k, f := i.M(gg, a128)
		check("interface", []any{c128s(x, k), f}, []any{c128s(a128, c128), gg})
		mv := T{h128}.M
		x, k, f = mv(ff, b128)
		check("method value", []any{c128s(x, k), f}, []any{c128s(b128, h128), ff})
	}
	{
		k := c128
		cl := func(f float64, x d128, y d64) (d128, d128, d64, float64) { return k, x, y, f }
		x, y, z, f := cl(ff, a128, b64)
		check("closure", []any{c128s(x, y), bits64(z), f}, []any{c128s(c128, a128), bits64(b64), ff})
	}
	{
		done := make(chan [2]uint64)
		go func(f float64, x d128) { done <- bits128(x) }(ff, a128)
		check("go", <-done, bits128(a128))
		var got [2]uint64
		func() {
			defer func(x d128, f float64, y d128) { got = bits128(y) }(a128, ff, c128)
		}()
		check("defer", got, bits128(c128))
	}
	{
		out := reflect.ValueOf(floatThen128).Call([]reflect.Value{
			reflect.ValueOf(ff), reflect.ValueOf(a128), reflect.ValueOf(gg), reflect.ValueOf(b128)})
		check("reflect.Call", []any{c128s(out[0].Interface().(d128), out[2].Interface().(d128)), out[1].Float(), out[3].Float()},
			[]any{c128s(b128, a128), gg, ff})
		out = reflect.ValueOf(many128).Call([]reflect.Value{
			reflect.ValueOf(a128), reflect.ValueOf(b128), reflect.ValueOf(c128), reflect.ValueOf(e128),
			reflect.ValueOf(f128), reflect.ValueOf(g128), reflect.ValueOf(h128), reflect.ValueOf(a128)})
		var got []d128
		for _, v := range out {
			got = append(got, v.Interface().(d128))
		}
		check("reflect.Call many", c128s(got...), c128s(a128, h128, g128, f128, e128, c128, b128, a128))

		var fn func(d64, d128, d64, d128, d64) (d64, d128, d64, d128, d64)
		reflect.ValueOf(&fn).Elem().Set(reflect.MakeFunc(reflect.TypeOf(fn), func(in []reflect.Value) []reflect.Value {
			return []reflect.Value{in[4], in[3], in[2], in[1], in[0]}
		}))
		p, x, q, y, r := fn(a64, a128, b64, c128, c64)
		check("reflect.MakeFunc", []any{bits64(p), bits64(q), bits64(r), c128s(x, y)},
			[]any{bits64(c64), bits64(b64), bits64(a64), c128s(c128, a128)})
	}
	if failed {
		panic("FAIL")
	}
}
