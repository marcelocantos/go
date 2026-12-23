// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.decimal

package strconv_test

import (
	. "strconv"
	"testing"
)

// BenchmarkAppendDecimal128 appends decimal128 values at full precision
// into a buffer with room: values on the 8-digit path (a coefficient below
// 10^8), which every target formats from the coefficient in a register,
// among them the nonexponential form below one at eight places or more, and
// values on the general path, of nine digits or more, in the canonical
// form ('g') and the nonexponential form ('f'). A target that stores
// decimal128 as DPD formats both from the encoding's BCD.
func BenchmarkAppendDecimal128(b *testing.B) {
	benchmarks := []struct {
		name string
		d    decimal128
		fmt  byte
	}{
		{"Digits5/g", decimal128(339.78), 'g'},
		{"Digits5/f", decimal128(339.78), 'f'},
		{"Digits5Int/g", decimal128(33909), 'g'},
		{"Nonexponential9Places/f", decimal128(0.000001234), 'f'},
		{"Digits9/g", decimal128(1234.56789), 'g'},
		{"Digits9/f", decimal128(1234.56789), 'f'},
		{"Digits11/g", decimal128(123456789.01), 'g'},
		{"Digits11/f", decimal128(123456789.01), 'f'},
		{"Digits16/g", decimal128(1234567890.123456), 'g'},
		{"Digits16/f", decimal128(1234567890.123456), 'f'},
		{"Digits20Exp/g", decimal128(1.2345678901234567890e30), 'g'},
		{"Digits34/g", decimal128(1234567890123456789012345.678901234), 'g'},
		{"Digits34/f", decimal128(1234567890123456789012345.678901234), 'f'},
	}
	var buf [64]byte
	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				AppendDecimal(buf[:0], bm.d, bm.fmt, -1, 128)
			}
		})
	}
}
