// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build (ppc64le || s390x) && !goexperiment.decimalsoft

package bid_test

import (
	. "internal/bid"
	"math/rand/v2"
	"testing"
)

// TestNativeFromUBD128 checks the conversion of a finite UBD with an int64
// coefficient in the DFP unit (dpdFromInt64Exp128, an intrinsic here)
// against the software encoding, at every exponent, both signs, the
// coefficients at the edges of the range it takes and past it, and random
// ones.
func TestNativeFromUBD128(t *testing.T) {
	coeffs := []uint64{0, 1, 9, 10, 999, 1000, 123456789, 999999999999999999, 1000000000000000000,
		1<<63 - 1, 1 << 63, 1<<64 - 1}
	r := rand.New(rand.NewPCG(1, 2))
	for range 64 {
		coeffs = append(coeffs, r.Uint64()>>uint(r.IntN(64)))
	}
	check := func(x Uint128) {
		t.Helper()
		if got, want := NativeFromUBD128(x), DPDFromUBD128(x); got != want {
			t.Fatalf("NativeFromUBD128(%#x) = %#x, want %#x", x, got, want)
		}
	}
	for e := int64(MinExp128); e <= MaxExp128; e++ {
		for _, c := range coeffs {
			for _, sign := range []uint64{0, UBDSignHi} {
				check(Uint128{Hi: uint64(e)<<UBDExpShift | sign, Lo: c})
			}
		}
	}
	// Coefficients past a word, and the specials, take the software path.
	check(Uint128{Hi: 1, Lo: 0})
	check(Uint128{Hi: UBDCoeffMaskHi, Lo: 1<<64 - 1})
}
