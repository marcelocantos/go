// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal

import (
	"internal/bid"
	"math/bits"
)

// This file holds a fixed-point evaluation of e^x and ln x, the first
// path of the exponentials, logarithms and powers (fixedpointelementary.go).
// e^x is 10^k e^r, with e^r from tables and a short series in 192 bits;
// ln x is k ln 10 + e ln 2 + ln(1 + v), with ln(1 + v) from tables and a
// short series in 256 bits. The error is far below a unit in the 34th
// digit, so the 34 digits and whether the rest is above or below a half
// decide the rounding of nearly every result. When they do not, the
// functions report it, and the caller computes the result in multiple
// precision (ziv), as for the values the fixed point does not cover.
//
// It is the method of decimal128-c-libbid (src/bid_fixed.h,
// src/bid_explog.h, src/bid_fixed.c), as decimal128-c and decimal128-go
// have it (FixedPointExpLog.h, fixed_point_exp_log.go). Words are least
// significant first. Products keep the high words and drop the rest, so
// each is low by less than one last bit.

// A fixed192 has 192 fraction bits unless said otherwise (C's F3).
type fixed192 = [3]uint64

// mulAddAdd returns a × b + x + y, which always fits in 128 bits.
func mulAddAdd(a, b, x, y uint64) (hi, lo uint64) {
	hi, lo = bits.Mul64(a, b)
	var c uint64
	lo, c = bits.Add64(lo, x, 0)
	hi += c
	lo, c = bits.Add64(lo, y, 0)
	hi += c
	return hi, lo
}

// fixedTop returns the top two words of p.
func fixedTop(p *fixed192) u128 { return u128{Hi: p[2], Lo: p[1]} }

// fixedOf returns a in the top two words.
func fixedOf(a u128) fixed192 { return fixed192{0, a.Lo, a.Hi} }

// fixedAdd returns a + b and the carry out.
func fixedAdd(a, b *fixed192) (fixed192, uint64) {
	var r fixed192
	var c uint64
	r[0], c = bits.Add64(a[0], b[0], 0)
	r[1], c = bits.Add64(a[1], b[1], c)
	r[2], c = bits.Add64(a[2], b[2], c)
	return r, c
}

// fixedSub returns a - b, modulo 2^192.
func fixedSub(a, b *fixed192) fixed192 {
	var r fixed192
	var c uint64
	r[0], c = bits.Sub64(a[0], b[0], 0)
	r[1], c = bits.Sub64(a[1], b[1], c)
	r[2], _ = bits.Sub64(a[2], b[2], c)
	return r
}

// fixedMul returns the high 192 bits of a × b.
func fixedMul(a, b *fixed192) fixed192 {
	t, _ := bits.Mul64(a[0], b[0])
	c, r1 := mulAddAdd(a[0], b[1], t, 0)
	r3, r2 := mulAddAdd(a[0], b[2], c, 0)
	c, _ = mulAddAdd(a[1], b[0], r1, 0)
	c, r2 = mulAddAdd(a[1], b[1], r2, c)
	r4, r3 := mulAddAdd(a[1], b[2], r3, c)
	c, _ = mulAddAdd(a[2], b[0], r2, 0)
	c, r3 = mulAddAdd(a[2], b[1], r3, c)
	hi, lo := mulAddAdd(a[2], b[2], r4, c)
	return fixed192{r3, lo, hi}
}

// fixedSqr returns the high 192 bits of a × a, as fixedMul(a, a) does:
// the products of two different words once, doubled, then the squares of
// the words. decimal128-c's f3_sqr (6ac464c).
func fixedSqr(a *fixed192) fixed192 {
	h, c1 := bits.Mul64(a[0], a[1])
	h, c2 := mulAddAdd(a[0], a[2], h, 0)
	c4, c3 := mulAddAdd(a[1], a[2], h, 0)
	s0h, _ := bits.Mul64(a[0], a[0])
	s1h, s1l := bits.Mul64(a[1], a[1])
	s2h, s2l := bits.Mul64(a[2], a[2])
	var r fixed192
	_, c := bits.Add64(c1<<1, s0h, 0)
	_, c = bits.Add64(c2<<1|c1>>63, s1l, c)
	r[0], c = bits.Add64(c3<<1|c2>>63, s1h, c)
	r[1], c = bits.Add64(c4<<1|c3>>63, s2l, c)
	r[2] = s2h + c4>>63 + c
	return r
}

// mulHighU returns the high 128 bits of a × b.
func mulHighU(a, b u128) u128 {
	xh, xl := bits.Mul64(a.Lo, b.Hi)
	yh, yl := bits.Mul64(a.Hi, b.Lo)
	ph, _ := bits.Mul64(a.Lo, b.Lo)
	m0, c0 := bits.Add64(ph, xl, 0) // ph + xl + yl, below 3 × 2^64
	_, c1 := bits.Add64(m0, yl, 0)
	hi, lo := bits.Mul64(a.Hi, b.Hi)
	r := addU(u128{Hi: hi, Lo: lo}, u128{Lo: xh})
	r = addU(r, u128{Lo: yh})
	return addU(r, u128{Lo: c0 + c1})
}

// wordsMul sets r[:len(a)+len(b)] to a × b.
func wordsMul(r, a, b []uint64) {
	r = r[:len(a)+len(b)]
	clear(r)
	for i, ai := range a {
		var c uint64
		for j, bj := range b {
			c, r[i+j] = mulAddAdd(ai, bj, r[i+j], c)
		}
		r[i+len(b)] = c
	}
}

// wordsShr sets r to a >> s, for s >= 0.
func wordsShr(r, a []uint64, s int) {
	ws, bs := s>>6, uint(s&63)
	for i := range r {
		var lo, hi uint64
		if i+ws < len(a) {
			lo = a[i+ws]
		}
		if i+ws+1 < len(a) {
			hi = a[i+ws+1]
		}
		if bs == 0 {
			r[i] = lo
		} else {
			r[i] = lo>>bs | hi<<(64-bs)
		}
	}
}

// wordsNeg sets a to -a, modulo 2^(64 len(a)).
func wordsNeg(a []uint64) {
	var b uint64
	for i := range a {
		a[i], b = bits.Sub64(0, a[i], b)
	}
}

// pow10Fixed returns 10^t, t in [0, 77], in four words.
func pow10Fixed(t int) [4]uint64 { return pow10Words[t] }

// wordsDecimal sets p to c × 10^q, for c < 10^34 and -80 <= q < 0, as
// p / 2^(the result).
func wordsDecimal(p *[7]uint64, c u128, q int) int {
	j := (15 - q) >> 4
	m := pow10Word[16*j+q]
	var cw [3]uint64
	var t uint64
	t, cw[0] = bits.Mul64(c.Lo, m)
	cw[2], cw[1] = mulAddAdd(c.Hi, m, t, 0)
	wordsMul(p[:], cw[:], fixedPow10[j][:])
	return int(fixedPow10Shift[j])
}

// toFixed sets o to c × 10^q with 256 fraction bits and an integer word,
// for c × 10^q below 2^64 and q at least -80: exactly for q >= 0, and
// otherwise low by less than a last bit.
func toFixed(o *[5]uint64, c u128, q int) {
	if q >= 0 {
		*o = [5]uint64{4: c.Lo * pow10Word[q]}
		return
	}
	var p [7]uint64
	sh := wordsDecimal(&p, c, q)
	wordsShr(o[:], p[:], sh-256)
}

// expCore returns e^x for |x| = o, at most 14200, as y × 10^k: y has 188
// fraction bits, its error is below 6 of the last, and it is 1, or a last
// bit less, to 10. ok is false, never in practice, when r is not below
// ln 10 as computed. It overwrites o's fraction words.
func expCore(o *[5]uint64, neg bool) (y fixed192, k int, ok bool) {
	f := o[:4]
	whole := int64(o[4])
	if neg { // x, rounded down
		whole = -whole
		if f[0]|f[1]|f[2]|f[3] != 0 {
			whole--
		}
		wordsNeg(f)
	}
	// k, then r in [0, ln 10). The estimate of k is off by at most 1.
	t := (float64(whole) + float64(f[3])*0x1p-64) * 0.43429448190325182765
	k64 := int64(t)
	if float64(k64) > t {
		k64--
	}
	ak := uint64(k64)
	if k64 < 0 {
		ak = -ak
	}
	var kl [5]uint64
	var r [4]uint64
	var b uint64
	wordsMul(kl[:], []uint64{ak}, fixedLn10[:])
	ki := int64(2*ak + kl[4])
	if k64 >= 0 {
		for i := range 4 {
			r[i], b = bits.Sub64(f[i], kl[i], b)
		}
		whole -= ki + int64(b)
	} else {
		for i := range 4 {
			r[i], b = bits.Add64(f[i], kl[i], b)
		}
		whole += ki + int64(b)
	}
	if whole < 0 {
		k64--
		b = 0
		for i := range 4 {
			r[i], b = bits.Add64(r[i], fixedLn10[i], b)
		}
		whole += 2 + int64(b)
	} else if whole > 2 || whole == 2 && r[3] > fixedLn10[3] {
		k64++
		b = 0
		for i := range 4 {
			r[i], b = bits.Sub64(r[i], fixedLn10[i], b)
		}
		whole -= 2 + int64(b)
	}
	// r = i1/4 + i2/32 + i3/256 + s, the s < 2^-8 being low by at most
	// 1.1 last bits.
	i1 := uint32(whole)<<2 | uint32(r[3]>>62)
	i2, i3 := uint32(r[3]>>59)&7, uint32(r[3]>>56)&7
	if i1 > 9 {
		return y, 0, false
	}
	s := fixed192{r[1], r[2], r[3] & (1<<56 - 1)}
	// e = e^s - 1 = s + s^2 (1/2! + s/3! + ... + s^18/20!). The high
	// terms need only 128 bits.
	s2, h := u128{Hi: s[2], Lo: s[1]}, fixedTop(&fixedInvFact[20])
	for n := 19; n >= 9; n-- {
		h = addU(fixedTop(&fixedInvFact[n]), mulHighU(h, s2))
	}
	p := fixedOf(h)
	for n := 8; n >= 2; n-- {
		ps := fixedMul(&p, &s)
		p, _ = fixedAdd(&fixedInvFact[n], &ps)
	}
	ss := fixedSqr(&s)
	ssp := fixedMul(&ss, &p)
	e, _ := fixedAdd(&s, &ssp)
	// Last bits of error, all told: e below 2.7, m below 4.5 (2^-192); a
	// below 1.9, and y below 6 (2^-188). Times 10^33, that is below 2^-75
	// of a unit in the last place.
	m := expTable3[i3]
	me := fixedMul(&m, &e)
	m, _ = fixedAdd(&m, &e)
	m, _ = fixedAdd(&m, &me)
	a := expTable1[i1]
	at := fixedMul(&a, &expTable2[i2])
	a, _ = fixedAdd(&a, &at)
	am := fixedMul(&a, &m)
	y, _ = fixedAdd(&a, &am)
	return y, int(k64), true
}

// unitOverTen returns floor((2^128 - 1) / 10^m), m in [1, 38]: 10^-m in
// 128 fraction bits, low by less than a bit.
func unitOverTen(m int) u128 {
	a, _ := divPow10U(u128{Hi: ^uint64(0), Lo: ^uint64(0)}, m)
	return a
}

// pow2U returns 2^k, for k in [0, 127].
func pow2U(k int) u128 {
	if k >= 64 {
		return u128{Hi: 1 << uint(k-64)}
	}
	return u128{Lo: 1 << uint(k)}
}

// expFixed returns e^x for |x| = o (expCore) times 10^n or, when less1,
// minus 1, as its 34 digits z × 10^e10 and whether the fraction after z
// is above a half; the error is below 2^-window of a unit. With less1
// the result must be at least 10^33 (x at least 77). ok is false when
// that does not decide the rounding, or near the ends of decimal128's
// range.
func expFixed(o *[5]uint64, neg bool, n int, less1 bool, window int) (z u128, aboveHalf bool, e10 int, ok bool) {
	y, k, ok := expCore(o, neg)
	if !ok {
		return z, false, 0, false
	}
	var w [5]uint64
	ten := pow10U(33)
	wordsMul(w[:], y[:], []uint64{ten.Lo, ten.Hi})
	z = u128{Hi: w[3]>>60 | w[4]<<4, Lo: w[2]>>60 | w[3]<<4}
	fr := u128{Hi: w[2]<<4 | w[1]>>60, Lo: w[1]<<4 | w[0]>>60}
	if less1 {
		if k < 33 {
			return z, false, 0, false
		}
		// 1 is 10^(33 - k) of a unit: the whole unit at k = 33, a
		// fraction of 128 bits up to k = 71, and beyond that below the
		// error.
		var one u128
		if k == 33 {
			z = subU(z, u128{Lo: 1})
		} else if k-33 <= 38 {
			one = unitOverTen(k - 33)
		}
		if cmpU(fr, one) < 0 {
			z = subU(z, u128{Lo: 1})
		}
		fr = subU(fr, one)
	}
	gap, half := pow2U(128-window), pow2U(127)
	twoGap := addU(gap, gap)
	if cmpU(addU(fr, gap), twoGap) < 0 || cmpU(addU(subU(fr, half), gap), twoGap) < 0 {
		return z, false, 0, false
	}
	// The last exponent of decimal128's range is left out, for rounding
	// up to the next.
	e10 = k + n - 33
	if cmpU(z, pow10U(33)) < 0 || cmpU(z, pow10U(34)) >= 0 || e10 < bid.MinExp128 || e10 > bid.MaxExp128-1 {
		return z, false, 0, false
	}
	return z, cmpU(fr, half) >= 0, e10, true
}

// addFraction sets s += f.
func addFraction(s *[4]uint64, f *fixed192) {
	var b uint64
	for i := range 3 {
		s[i], b = bits.Add64(s[i], f[i], b)
	}
	s[3] += b
}

// addMultiple sets s += k × (whole + f / 2^256), to within a last bit.
func addMultiple(s *[4]uint64, f *[4]uint64, whole uint64, k int) {
	a := uint64(k)
	if k < 0 {
		a = -a
	}
	var p [5]uint64
	wordsMul(p[:], []uint64{a}, f[:])
	p[4] += whole * a
	var b uint64
	if k >= 0 {
		for i := range 4 {
			s[i], b = bits.Add64(s[i], p[i+1], b)
		}
	} else {
		for i := range 4 {
			s[i], b = bits.Sub64(s[i], p[i+1], b)
		}
	}
}

// shrink sets v = (1 + v) a / 2^shift - 1, exactly, with a / 2^shift just
// above 1 / (1 + v).
func shrink(v *fixed192, a uint64, shift uint) {
	var w [4]uint64
	wordsMul(w[:], []uint64{a}, v[:])
	w[3] += a
	for i := range 3 {
		v[i] = w[i]>>shift | w[i+1]<<(64-shift)
	}
}

// lnCore sets s += ln(1 + v), to within 3 last bits. It overwrites v.
func lnCore(v *fixed192, s *[4]uint64) {
	i := v[2] >> 61
	addFraction(s, &logTable1[i])
	shrink(v, uint64(logScale1[i]), 6)
	i = v[2] >> 58
	addFraction(s, &logTable2[i])
	shrink(v, uint64(logScale2[i]), 9)
	i = v[2] >> 55
	addFraction(s, &logTable3[i])
	shrink(v, uint64(logScale3[i]), 12)
	// ln(1 + z) = z - z^2 (1/2 - z/3 + ... - z^23/25). The high terms
	// need only 128 bits.
	z := *v
	z2, h := u128{Hi: z[2], Lo: z[1]}, fixedTop(&fixedInv[25])
	for n := 24; n >= 9; n-- {
		h = subU(fixedTop(&fixedInv[n]), mulHighU(h, z2))
	}
	p := fixedOf(h)
	for n := 8; n >= 2; n-- {
		pz := fixedMul(&p, &z)
		p = fixedSub(&fixedInv[n], &pz)
	}
	zz := fixedSqr(&z)
	zzp := fixedMul(&zz, &p)
	l := fixedSub(&z, &zzp)
	addFraction(s, &l)
}

// lnNear1 sets m to |ln(1 + d × 10^q)| or, when neg, |ln(1 - d × 10^q)|,
// as m / 2^(the result), for d × 10^q below 2^-16. The error is below
// 2^-187 of it.
func lnNear1(d u128, q int, neg bool, m *[4]uint64) int {
	var p [7]uint64
	sh, top := wordsDecimal(&p, d, q), 6
	for p[top] == 0 {
		top--
	}
	cut := 64*top + bits.Len64(p[top]) - 192
	var z, f fixed192 // |x - 1| = z / 2^(192 + g), and the same as a fraction
	wordsShr(z[:], p[:], cut)
	g := sh - cut - 192
	wordsShr(f[:], z[:], g)
	h := fixedInv[13]
	for n := 12; n >= 2; n-- {
		t := fixedMul(&h, &f)
		if neg {
			h, _ = fixedAdd(&fixedInv[n], &t)
		} else {
			h = fixedSub(&fixedInv[n], &t)
		}
	}
	fh := fixedMul(&f, &h)
	t := fixedMul(&z, &fh)
	var carry uint64
	var y fixed192
	if neg {
		y, carry = fixedAdd(&z, &t)
	} else {
		y = fixedSub(&z, &t)
	}
	*m = [4]uint64{y[0], y[1], y[2], carry}
	return 192 + g
}

// fixedDecimal returns m / 2^sh (m has at most 9 words, sh at least 192)
// as its 34 digits z × 10^(d - 33), d being the power of ten of the first
// digit, guessed and corrected up to three times, and whether the fraction
// after z is above a half. ok is false when the fraction is within
// 2^-window of 0 or of a half, so that the error might change the
// rounding.
func fixedDecimal(m []uint64, sh, guess, window int) (z u128, aboveHalf bool, d int, ok bool) {
	d = guess
	var p [14]uint64
	var o [7]uint64 // 256 fraction bits, then 192 integer bits
	for tries := 0; ; tries++ {
		if tries == 4 || d > 33 || d < -42 {
			return z, false, 0, false
		}
		t := pow10Fixed(33 - d)
		wordsMul(p[1:], m, t[:]) // and 64 more fraction bits, so that sh + 64 >= 256
		wordsShr(o[:], p[:len(m)+5], sh-192)
		z = u128{Hi: o[5], Lo: o[4]}
		switch {
		case o[6] != 0 || cmpU(z, pow10U(34)) >= 0:
			d++
			continue
		case cmpU(z, pow10U(33)) < 0:
			d--
			continue
		}
		break
	}
	// The fraction is within the window of 0, a half or 1 when its bits
	// after the first, up to the window, are all equal.
	f := [4]uint64{o[0] << 1, o[1]<<1 | o[0]>>63, o[2]<<1 | o[1]>>63, o[3]<<1 | o[2]>>63}
	const ones = ^uint64(0)
	all0, all1 := uint64(0), ones
	for left, i := window-1, 3; left > 0; left, i = left-64, i-1 {
		mask := ones
		if left < 64 {
			mask = ^(ones >> uint(left))
		}
		all0 |= f[i] & mask
		all1 &= f[i] | ^mask
	}
	if all0 == 0 || all1 == ones {
		return z, false, 0, false
	}
	return z, o[3]>>63 != 0, d, true
}

// divideByLn2 sets s = s / ln 2, half as large: 1 / ln 2 < 2, taken with
// 255 fraction bits.
func divideByLn2(s *[4]uint64) {
	var p [8]uint64
	wordsMul(p[:], s[:], fixedInvLn2[4:])
	copy(s[:], p[4:])
}

// divideByLn10 sets s = s / ln 10.
func divideByLn10(s *[4]uint64) {
	var p [8]uint64
	wordsMul(p[:], s[:], fixedInvLn10[4:])
	copy(s[:], p[4:])
}

// firstDigit returns the power of ten of the first digit of s, which has
// 192 fraction bits; not below -6.
func firstDigit(s *[4]uint64) int {
	d := 0
	switch {
	case s[3] >= 1000:
		d = 3
	case s[3] >= 100:
		d = 2
	case s[3] >= 10:
		d = 1
	}
	for t := s[2]; s[3] == 0 && d > -6; { // after the point
		hi, lo := bits.Mul64(t, 10)
		d--
		if hi != 0 {
			break
		}
		t = lo
	}
	return d
}
