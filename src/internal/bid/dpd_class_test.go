// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid_test

import (
	"internal/bid"
	"testing"
)

// TestDPDClass128 checks each DPD operation of dpd_class.go against its UBD
// version on the same value, bit for bit: on canonical DPD encodings of
// operands of every kind from the oracle's generator, on both sides of the
// smallest normal magnitude at every exponent where it is in reach, and,
// for the payload operations, on integers at exponents around 0.
func TestDPDClass128(t *testing.T) {
	g := newGen(dec128, "dpdclass")
	var xs []bid.Uint128
	for i := range numCases() {
		x := g.next(i)
		xs = append(xs, bid.DPDFromBID128(bid.Uint128{Hi: x.Hi, Lo: x.Lo}))
	}
	// c × 10^e with c = 10^k - 1 and 10^k, around adjusted exponent Emin.
	for k := 0; k < bid.Precision128; k++ {
		for _, d := range []int{-2, -1, 0, 1} {
			e := bid.Emin128 - k + d
			if e < bid.MinExp128 {
				continue
			}
			for _, c := range []bid.Uint128{pow10u128(k), sub1(pow10u128(k + 1))} {
				for _, neg := range []bool{false, true} {
					b, _ := bid.Pack128(neg, c, e)
					xs = append(xs, bid.DPDFromBID128(b))
				}
			}
		}
	}
	// Coefficients ending in k zeros, for Reduce, k up to 33, at exponents
	// that let Reduce remove them all, some and none.
	for k := 0; k < bid.Precision128; k++ {
		for _, e := range []int{0, -k, bid.MaxExp128 - k/2, bid.MaxExp128, bid.MinExp128} {
			for _, d := range []uint64{1, 7, 12345} {
				c := bid.Uint128{Lo: d}
				for range k {
					c = mul10u128(c)
				}
				if !less128(c, pow10u128(bid.Precision128)) {
					continue
				}
				b, _ := bid.Pack128(k%2 == 1, c, e)
				xs = append(xs, bid.DPDFromBID128(b))
			}
		}
	}
	// Payload candidates: integers below and at 10^33 at exponents -2 to 2.
	for _, c := range []bid.Uint128{{}, {Lo: 1}, {Lo: 42}, {Lo: 4200}, sub1(pow10u128(33)), pow10u128(33), sub1(pow10u128(32))} {
		for e := -2; e <= 2; e++ {
			for _, neg := range []bool{false, true} {
				b, _ := bid.Pack128(neg, c, e)
				xs = append(xs, bid.DPDFromBID128(b))
			}
		}
	}

	ubd := func(x bid.Uint128) bid.UBD128 { u := bid.UBDFromDPD128(x); return bid.UBD128{Lo: u.Lo, Hi: u.Hi} }
	dpd := func(u bid.UBD128) bid.Uint128 { return bid.DPDFromUBD128(bid.Uint128{Hi: u.Hi, Lo: u.Lo}) }
	for i, x := range xs {
		if !bid.IsCanonicalDPD128(x) {
			t.Fatalf("operand %#016x%016x is not canonical", x.Hi, x.Lo)
		}
		u := ubd(x)
		for _, c := range []struct {
			name      string
			got, want bool
		}{
			{"IsFinite", bid.DPDIsFinite128(x), bid.UBDIsFinite128(u)},
			{"IsInf", bid.DPDIsInf128(x), u.Hi>>59 == bid.UBDInfTag},
			{"Signbit", bid.DPDSignbit128(x), u.Hi&bid.UBDSignHi != 0},
			{"IsNaN", bid.DPDIsNaN128(x), u.Hi>>59 == bid.UBDNaNTag},
			{"IsSignaling", bid.DPDIsSignaling128(x), u.Hi>>58 == bid.UBDSNaNTag},
			{"IsZero", bid.DPDIsZero128(x), bid.UBDIsZero128(u)},
			{"IsSubnormal", bid.DPDIsSubnormal128(x), bid.UBDIsSubnormal128(u)},
			{"IsNormal", bid.DPDIsNormal128(x), bid.UBDIsNormal128(u)},
		} {
			if c.got != c.want {
				t.Fatalf("DPD%s128(%#016x%016x) = %v, want %v", c.name, x.Hi, x.Lo, c.got, c.want)
			}
		}
		checkScale128(t, x, u, i)
		checkReduce128(t, x, u)
		if got, want := bid.DPDClass128(x), bid.UBDClass128(u); got != want {
			t.Fatalf("DPDClass128(%#016x%016x) = %d, want %d", x.Hi, x.Lo, got, want)
		}
		y := xs[(i*7+3)%len(xs)]
		checkTotalOrder128(t, x, y)
		if got, want := bid.DPDSameQuantum128(x, y), bid.UBDSameQuantum128(u, ubd(y)); got != want {
			t.Fatalf("DPDSameQuantum128(%#016x%016x, %#016x%016x) = %v, want %v", x.Hi, x.Lo, y.Hi, y.Lo, got, want)
		}
		for _, c := range []struct {
			name      string
			got, want bid.Uint128
		}{
			{"Quantum", bid.DPDQuantum128(x), dpd(bid.UBDQuantum128(u))},
			{"Payload", bid.DPDPayload128(x), dpd(bid.UBDPayload128(u))},
			{"NaNWithPayload", bid.DPDNaNWithPayload128(x, false), dpd(bid.UBDNaNWithPayload128(u, false))},
			{"SignalingNaNWithPayload", bid.DPDNaNWithPayload128(x, true), dpd(bid.UBDNaNWithPayload128(u, true))},
		} {
			if c.got != c.want {
				t.Fatalf("DPD%s128(%#016x%016x) = %#016x%016x, want %#016x%016x", c.name, x.Hi, x.Lo, c.got.Hi, c.got.Lo, c.want.Hi, c.want.Lo)
			}
		}
	}
	// Every pair of a set with equal values in several encodings: cohort
	// members, zeros of both signs at several exponents, infinities and
	// NaNs of both kinds, signs and some payloads.
	var es []bid.Uint128
	for _, v := range []struct {
		c    uint64
		e, n int // c × 10^e, then n more members of its cohort
	}{{1, 0, 3}, {0, 0, 2}, {0, bid.MinExp128, 0}, {0, bid.MaxExp128, 0}, {7, -3, 2}, {12, 5, 1}, {1, bid.MinExp128, 0}} {
		c, e := bid.Uint128{Lo: v.c}, v.e
		for range v.n + 1 {
			for _, neg := range []bool{false, true} {
				b, _ := bid.Pack128(neg, c, e)
				es = append(es, bid.DPDFromBID128(b))
			}
			c, e = mul10u128(c), e-1
		}
	}
	for _, hi := range []uint64{bid.Inf128Hi, bid.NaN128Hi, bid.SNaN128Hi} {
		for _, lo := range []uint64{0, 1, 0x3FF} {
			if hi == bid.Inf128Hi && lo != 0 {
				continue
			}
			es = append(es, bid.Uint128{Hi: hi, Lo: lo}, bid.Uint128{Hi: hi | bid.SignMask128Hi, Lo: lo})
		}
	}
	for _, x := range es {
		for _, y := range es {
			checkTotalOrder128(t, x, y)
		}
	}
	t.Logf("%d operands, %d total-order pairs", len(xs), len(es)*len(es))
}

// checkScale128 checks DPDIsNonzeroFinite128, DPDLogb128 and DPDScaleB128
// on x, whose UBD encoding is u, against u's coefficient and exponent, with
// shifts n that reach both ends of the exponent range and pass them.
func checkScale128(t *testing.T, x bid.Uint128, u bid.UBD128, i int) {
	t.Helper()
	kind, neg, c, e := bid.UBDUnpack128(u)
	digits := 0
	for p := (bid.Uint128{Lo: 1}); digits < bid.Precision128 && !less128(c, p); p = mul10u128(p) {
		digits++
	}
	nonzero := kind == bid.KindFinite && digits > 0
	if got := bid.DPDIsNonzeroFinite128(x); got != nonzero {
		t.Fatalf("DPDIsNonzeroFinite128(%#016x%016x) = %v, want %v", x.Hi, x.Lo, got, nonzero)
	}
	if nonzero {
		if got, want := bid.DPDLogb128(x), e+digits-1; got != want {
			t.Fatalf("DPDLogb128(%#016x%016x) = %d, want %d", x.Hi, x.Lo, got, want)
		}
	}
	for _, n := range []int{0, 1, -1, 33, -34, i%9000 - 4500, bid.MaxExp128 - e, bid.MaxExp128 - e + 1,
		bid.MinExp128 - e, bid.MinExp128 - e - 1, 1 << 40, -1 << 40} {
		got, ok := bid.DPDScaleB128(x, n)
		wantOK := kind == bid.KindFinite && e+n >= bid.MinExp128 && e+n <= bid.MaxExp128
		if ok != wantOK {
			t.Fatalf("DPDScaleB128(%#016x%016x, %d) ok = %v, want %v", x.Hi, x.Lo, n, ok, wantOK)
		}
		if !ok {
			continue
		}
		b, _ := bid.Pack128(neg, c, e+n)
		if want := bid.DPDFromBID128(b); got != want {
			t.Fatalf("DPDScaleB128(%#016x%016x, %d) = %#016x%016x, want %#016x%016x", x.Hi, x.Lo, n, got.Hi, got.Lo, want.Hi, want.Lo)
		}
	}
}

// checkReduce128 checks DPDReduce128 on x, whose UBD encoding is u,
// against UBDReduce128: the same result for every finite x but those whose
// coefficient's rightmost 32 digits are all zero, for which, and for an
// infinity or a NaN, it must decline.
func checkReduce128(t *testing.T, x bid.Uint128, u bid.UBD128) {
	t.Helper()
	kind, _, c, _ := bid.UBDUnpack128(u)
	p32 := pow10u128(32)
	wantOK := kind == bid.KindFinite && (c == bid.Uint128{} || !isMultiple128(c, p32))
	got, ok := bid.DPDReduce128(x)
	if ok != wantOK {
		t.Fatalf("DPDReduce128(%#016x%016x) ok = %v, want %v", x.Hi, x.Lo, ok, wantOK)
	}
	r := bid.UBDReduce128(u)
	if want := bid.DPDFromUBD128(bid.Uint128{Hi: r.Hi, Lo: r.Lo}); ok && got != want {
		t.Fatalf("DPDReduce128(%#016x%016x) = %#016x%016x, want %#016x%016x", x.Hi, x.Lo, got.Hi, got.Lo, want.Hi, want.Lo)
	}
}

// isMultiple128 reports whether c is a multiple of p, c below 10^34.
func isMultiple128(c, p bid.Uint128) bool {
	for m := p; !less128(c, m); m = add128(m, p) {
		if m == c {
			return true
		}
	}
	return false
}

func add128(x, y bid.Uint128) bid.Uint128 {
	lo := x.Lo + y.Lo
	var carry uint64
	if lo < x.Lo {
		carry = 1
	}
	return bid.Uint128{Hi: x.Hi + y.Hi + carry, Lo: lo}
}

func less128(x, y bid.Uint128) bool { return x.Hi < y.Hi || x.Hi == y.Hi && x.Lo < y.Lo }

func pow10u128(k int) bid.Uint128 {
	p := bid.Uint128{Lo: 1}
	for range k {
		p = mul10u128(p)
	}
	return p
}

func mul10u128(x bid.Uint128) bid.Uint128 {
	// x × 10 = x × 8 + x × 2, below 2^128 for every x used here.
	s3 := bid.Uint128{Hi: x.Hi<<3 | x.Lo>>61, Lo: x.Lo << 3}
	s1 := bid.Uint128{Hi: x.Hi<<1 | x.Lo>>63, Lo: x.Lo << 1}
	lo := s3.Lo + s1.Lo
	carry := uint64(0)
	if lo < s3.Lo {
		carry = 1
	}
	return bid.Uint128{Hi: s3.Hi + s1.Hi + carry, Lo: lo}
}

func sub1(x bid.Uint128) bid.Uint128 {
	if x.Lo == 0 {
		return bid.Uint128{Hi: x.Hi - 1, Lo: ^uint64(0)}
	}
	return bid.Uint128{Hi: x.Hi, Lo: x.Lo - 1}
}

// checkTotalOrder128 checks the DPD total-order functions on x and y
// against the UBD ones.
func checkTotalOrder128(t *testing.T, x, y bid.Uint128) {
	t.Helper()
	ubd := func(x bid.Uint128) bid.UBD128 { u := bid.UBDFromDPD128(x); return bid.UBD128{Lo: u.Lo, Hi: u.Hi} }
	u, v := ubd(x), ubd(y)
	for _, c := range []struct {
		name      string
		got, want int
	}{
		{"TotalCompare", bid.DPDTotalCompare128(x, y), bid.UBDTotalCompare128(u, v)},
		{"TotalCompareMag", bid.DPDTotalCompareMag128(x, y), bid.UBDTotalCompareMag128(u, v)},
	} {
		if c.got != c.want {
			t.Fatalf("DPD%s128(%#016x%016x, %#016x%016x) = %d, want %d", c.name, x.Hi, x.Lo, y.Hi, y.Lo, c.got, c.want)
		}
	}
	if got, want := bid.DPDTotalOrder128(x, y), bid.UBDTotalOrder128(u, v); got != want {
		t.Fatalf("DPDTotalOrder128(%#016x%016x, %#016x%016x) = %v, want %v", x.Hi, x.Lo, y.Hi, y.Lo, got, want)
	}
	if got, want := bid.DPDTotalOrderMag128(x, y), bid.UBDTotalOrderMag128(u, v); got != want {
		t.Fatalf("DPDTotalOrderMag128(%#016x%016x, %#016x%016x) = %v, want %v", x.Hi, x.Lo, y.Hi, y.Lo, got, want)
	}
}

// TestDPDUnpackDigits128 checks DPDUnpackDigits128 against
// UBDUnpackDigits128 on the UBD conversion of each operand: on canonical
// DPD encodings of operands of every kind, and on coefficients of every
// length, all nines and a one with zeros, at exponents across the range.
func TestDPDUnpackDigits128(t *testing.T) {
	g := newGen(dec128, "dpdunpackdigits")
	var xs []bid.Uint128
	for i := range numCases() {
		x := g.next(i)
		xs = append(xs, bid.DPDFromBID128(bid.Uint128{Hi: x.Hi, Lo: x.Lo}))
	}
	for k := 0; k <= bid.Precision128; k++ {
		for _, e := range []int{bid.MinExp128, -k, 0, 3, bid.MaxExp128} {
			for _, c := range []bid.Uint128{pow10u128(k), sub1(pow10u128(k))} {
				if !less128(c, pow10u128(bid.Precision128)) {
					continue
				}
				for _, neg := range []bool{false, true} {
					b, _ := bid.Pack128(neg, c, e)
					xs = append(xs, bid.DPDFromBID128(b))
				}
			}
		}
	}
	for _, x := range xs {
		var got, want [bid.Precision128]byte
		k, neg, n, exp := bid.DPDUnpackDigits128(&got, x)
		u := bid.UBDFromDPD128(x)
		wk, wneg, wn, wexp := bid.UBDUnpackDigits128(&want, bid.UBD128{Lo: u.Lo, Hi: u.Hi})
		if k != wk || neg != wneg || k == bid.KindFinite && (n != wn || exp != wexp || string(got[len(got)-n:]) != string(want[len(want)-wn:])) {
			t.Fatalf("DPDUnpackDigits128(%#016x%016x) = %v %v %q e%d, want %v %v %q e%d", x.Hi, x.Lo,
				k, neg, got[len(got)-n:], exp, wk, wneg, want[len(want)-wn:], wexp)
		}
	}
}

// TestDPDToAsciiDigits128 checks dpdToAscii32Digits128 and
// dpdCoeffDigitLen128 (CZXT and ESXTR on s390x)
// against UBDUnpackDigits128: coefficients of every length, all nines and
// a one with zeros, and the cases of the generator, at their own exponents.
func TestDPDToAsciiDigits128(t *testing.T) {
	g := newGen(dec128, "dpdtoasciidigits")
	var xs []bid.Uint128
	for i := range numCases() {
		x := g.next(i)
		xs = append(xs, bid.DPDFromBID128(bid.Uint128{Hi: x.Hi, Lo: x.Lo}))
	}
	for k := 0; k <= bid.Precision128; k++ {
		for _, e := range []int{bid.MinExp128, -k, 0, bid.MaxExp128} {
			for _, c := range []bid.Uint128{pow10u128(k), sub1(pow10u128(k))} {
				if !less128(c, pow10u128(bid.Precision128)) {
					continue
				}
				for _, neg := range []bool{false, true} {
					b, _ := bid.Pack128(neg, c, e)
					xs = append(xs, bid.DPDFromBID128(b))
				}
			}
		}
	}
	for _, x := range xs {
		u := bid.UBDFromDPD128(x)
		var digits [bid.Precision128]byte
		k, _, wn, _ := bid.UBDUnpackDigits128(&digits, bid.UBD128{Lo: u.Lo, Hi: u.Hi})
		if k != bid.KindFinite {
			continue
		}
		want := [bid.Precision128]byte{}
		for i := range want {
			want[i] = '0'
		}
		copy(want[len(want)-wn:], digits[len(digits)-wn:])
		if n := bid.DPDCoeffDigitLen128(x); n != wn {
			t.Fatalf("dpdCoeffDigitLen128(%s) = %d, want %d", hex128(x), n, wn)
		}
		var z32 [32]byte
		bid.DPDToAscii32Digits128(&z32, x)
		if string(z32[:]) != string(want[2:]) {
			t.Fatalf("dpdToAscii32Digits128(%s) = %q, want %q", hex128(x), z32[:], want[2:])
		}
	}
}

// TestDPDAppendSci128 checks DPDAppendSci128 against UBDAppendSci128 on
// the UBD conversion of each operand: operands of every kind, coefficients
// of every length at exponents across the range and around the edge of
// plain notation, and a destination too short for the 8-digit path.
func TestDPDAppendSci128(t *testing.T) {
	g := newGen(dec128, "dpdappendsci")
	var xs []bid.Uint128
	for i := range numCases() {
		x := g.next(i)
		xs = append(xs, bid.DPDFromBID128(bid.Uint128{Hi: x.Hi, Lo: x.Lo}))
	}
	for k := 0; k <= bid.Precision128; k++ {
		for _, e := range []int{bid.MinExp128, -k - 6, -k - 5, -k, -1, 0, 1, bid.MaxExp128} {
			for _, c := range []bid.Uint128{pow10u128(k), sub1(pow10u128(k))} {
				if !less128(c, pow10u128(bid.Precision128)) {
					continue
				}
				for _, neg := range []bool{false, true} {
					b, _ := bid.Pack128(neg, c, e)
					xs = append(xs, bid.DPDFromBID128(b))
				}
			}
		}
	}
	var buf [64]byte
	for _, x := range xs {
		u := bid.UBDFromDPD128(x)
		want := string(bid.UBDAppendSci128(nil, bid.UBD128{Lo: u.Lo, Hi: u.Hi}))
		if got := string(bid.DPDAppendSci128(buf[:0], x)); got != want {
			t.Fatalf("DPDAppendSci128(%s) = %q, want %q", hex128(x), got, want)
		}
		if got := string(bid.DPDAppendSci128(nil, x)); got != want {
			t.Fatalf("DPDAppendSci128(nil, %s) = %q, want %q", hex128(x), got, want)
		}
	}
}
