// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.decimal

package decimal_test

import (
	"internal/goarch"
	"internal/goexperiment"
	"runtime"
	"testing"
	"unsafe"
)

// dpdTarget reports whether decimals are stored as DPD: on linux/ppc64le
// and linux/s390x, unless GOEXPERIMENT=decimalsoft makes them software
// targets.
var dpdTarget = (runtime.GOARCH == "ppc64le" || runtime.GOARCH == "s390x") && !goexperiment.DecimalSoft

// The stored form of a decimal is unspecified, but the zero value must be
// all bits clear, and these tests pin the forms the implementation uses so
// that a change to one is deliberate.

func TestZeroValueStoredBits(t *testing.T) {
	var d64 decimal64
	var d128 decimal128
	if *(*uint64)(unsafe.Pointer(&d64)) != 0 || d64 != 0 {
		t.Fatal("decimal64 zero value is not all bits clear")
	}
	if *(*[2]uint64)(unsafe.Pointer(&d128)) != [2]uint64{} || d128 != 0 {
		t.Fatal("decimal128 zero value is not all bits clear")
	}
	x, y := decimal64(0), decimal128(0) // 0E+0
	if *(*uint64)(unsafe.Pointer(&x)) != 0 || *(*[2]uint64)(unsafe.Pointer(&y)) != [2]uint64{} {
		t.Fatal("0E+0 is not all bits clear")
	}
}

// TestStoredBitsFixed pins the stored bits of a few values: decimal64 is
// BID, or DPD on ppc64le, XORed with the encoding of 0E+0, and decimal128
// is UBD, or XOR-adjusted DPD on ppc64le. A big-endian target gives the same
// words as a little-endian one.
func TestStoredBitsFixed(t *testing.T) {
	type want struct {
		b64    uint64
		hi, lo uint64
	}
	cases := []struct {
		d64  decimal64
		d128 decimal128
		bid  want // XOR-BID decimal64, UBD decimal128
		dpd  want // XOR-DPD decimal64 and decimal128 (ppc64le)
	}{
		{1, 1, want{0x1, 0, 0x1}, want{0x1, 0, 0x1}},
		{-1.5, -1.5, want{0x806000000000000f, 0xfffe000000000000, 0xf}, want{0x800c000000000015, 0x800fc00000000000, 0x15}},
		{19.99, 19.99, want{0x00400000000007cf, 0xfff8000000000000, 0x7cf}, want{0x00080000000004ff, 0x000f800000000000, 0x4ff}},
	}
	for _, c := range cases {
		w := c.bid
		if dpdTarget {
			w = c.dpd
		}
		if got := *(*uint64)(unsafe.Pointer(&c.d64)); got != w.b64 {
			t.Errorf("decimal64(%v) stored as %#x, want %#x", c.d64, got, w.b64)
		}
		// A decimal128 is stored as a 128-bit integer: the low word
		// first on a little-endian target, the high word first on a
		// big-endian one.
		words := *(*[2]uint64)(unsafe.Pointer(&c.d128))
		hi, lo := words[1], words[0]
		if goarch.BigEndian {
			hi, lo = words[0], words[1]
		}
		if hi != w.hi || lo != w.lo {
			t.Errorf("decimal128(%v) stored as %#x, %#x, want %#x, %#x", c.d128, hi, lo, w.hi, w.lo)
		}
	}
}
