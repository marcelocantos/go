// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal

import "math/bits"

// This file holds the first path of the exponentials, logarithms and
// powers: their values in fixed point (fixedpoint.go), as the 34 digits
// and whether the rest is above or below a half. Each function returns
// ok false when that does not decide the rounding, or when the operand is
// outside the range it covers (near the ends of decimal128's range, or so
// near 0 or 1 that the result is a short number nudged, but for the
// logarithm of 1 + x, which nudges a tiny x itself); the caller then
// computes the result in multiple precision (ziv). The callers decide the
// exact results first, so a result here is never exact.
//
// It is the method of decimal128-c (FixedPointElementary.c and
// D128PowFixedPoint.c, 7cc87a7), from decimal128-c-libbid's d128bid_exp,
// d128bid_exp10, d128bid_expm1, d128bid_log, d128bid_log1p and
// d128bid_pow. The functions of base 2 are those of base e on x ln 2, as
// 10^x - 1 is e^x - 1 on x ln 10, and the logarithms of base 2 are those
// of base e divided by ln 2, as decimal128-c's log2p1 is.

// The bases. Base e is 0, as for the functions of exponential.go.
const (
	baseE  = 0
	base2  = 2
	base10 = 10
)

// fixedResult returns z × 10^e10, a fraction after it that is neither 0
// nor a half, and above a half when aboveHalf is set, as a result: the
// digit after z is 6 or 4. Every rounding of z.6 or z.4 to 34 digits or
// fewer, or to a subnormal, is that of the value, as its boundaries are
// multiples of half a unit of z.
func fixedResult(neg bool, z u128, aboveHalf bool, e10 int) result {
	d := uint64(4)
	if aboveHalf {
		d = 6
	}
	c, _ := mulU(z, u128{Lo: 10})
	c = addU(c, u128{Lo: d})
	return result{dec: dec{neg: neg, c: c, e: e10 - 1}, sticky: true}
}

// fixedNudge returns a result very slightly above, or when !above below,
// c × 10^q (c not zero) in magnitude, by less than a tenth of a unit in
// the 34th digit: for an f(x) that differs from x by far less than that.
// decimal128-c's fixedNudge (00b09dc), from decimal128-c-libbid's
// d128bid_nudge (src/bid_wide.c).
func fixedNudge(neg bool, c u128, q int, above bool) result {
	pad := 34 - digitsU(c)
	for k := pad; k > 0; k -= 19 { // c × 10^pad < 10^34, so no step overflows
		t := pow10Word[min(k, 19)]
		hi, lo := bits.Mul64(c.Lo, t)
		c = u128{Hi: hi + c.Hi*t, Lo: lo}
	}
	q -= pad
	if above {
		return fixedResult(neg, c, false, q)
	}
	// 10^33 less a little is 10^34 - 1 tenths and a little.
	if c == pow10U(33) {
		c = pow10U(34)
		q--
	}
	return fixedResult(neg, subU(c, u128{Lo: 1}), true, q)
}

// fixedRound is fixedDecimal, then fixedResult.
func fixedRound(m []uint64, sh, guess int, neg bool, window int) (result, bool) {
	z, aboveHalf, d, ok := fixedDecimal(m, sh, guess, window)
	if !ok {
		return result{}, false
	}
	return fixedResult(neg, z, aboveHalf, d-33), true
}

// sciExp returns the power of ten of the first digit of c × 10^e.
func sciExp(c u128, e int) int { return e + digitsU(c) - 1 }

// timesLnBase sets o = o ln base, for base 2 or 10, o having 256 fraction
// bits and an integer word. It is low by less than 2^-240.
func timesLnBase(o *[5]uint64, base int) {
	var p [9]uint64
	if base == base2 {
		wordsMul(p[:], o[:], fixedLn2[:])
		copy(o[:], p[4:])
		return
	}
	wordsMul(p[:], o[:], fixedLn10[:])
	var carry uint64
	for i := range 5 { // fixedLn10 is ln 10 - 2; the integer word stays below 2^15
		lo, c1 := bits.Add64(o[i]<<1, p[i+4], 0)
		lo, c2 := bits.Add64(lo, carry, 0)
		carry = o[i]>>63 + c1 + c2
		o[i] = lo
	}
}

// fixedExp returns base^x for x = ±c × 10^e, not zero and not an integer
// for base 2 or 10.
func fixedExp(neg bool, c u128, e, base int) (result, bool) {
	sci := sciExp(c, e)
	if sci > 4 || sci < -35 || base == base10 && sci > 3 {
		return result{}, false
	}
	var o [5]uint64
	toFixed(&o, c, e)
	n := 0
	switch base {
	case base2:
		timesLnBase(&o, base2)
	case base10:
		// x = n + the fraction, which is then at least 0: 10^x is 10^n
		// e^(the fraction × ln 10).
		n = int(o[4])
		if neg {
			n = -n
			if o[0]|o[1]|o[2]|o[3] != 0 {
				n--
			}
			wordsNeg(o[:4])
		}
		o[4] = 0
		neg = false
		timesLnBase(&o, base10)
	}
	if o[4] > 14200 {
		return result{}, false
	}
	z, aboveHalf, e10, ok := expFixed(&o, neg, n, false, 74)
	if !ok {
		return result{}, false
	}
	return fixedResult(false, z, aboveHalf, e10), true
}

// expm1Near0 returns e^u - 1 for |u| = p / 2^sh below 2^-16 (p has at
// most 12 words): the series, with 192 bits kept after the leading zeros.
// The error is below 2^-187 of the result.
func expm1Near0(neg bool, p []uint64, sh, guess int) (result, bool) {
	top := len(p) - 1
	for p[top] == 0 {
		top--
	}
	cut := 64*top + bits.Len64(p[top]) - 192
	var z, f fixed192 // |u| = z / 2^(192 + g), and the same as a fraction
	wordsShr(z[:], p, cut)
	g := sh - cut - 192
	wordsShr(f[:], z[:], g)
	h := fixedInvFact[13]
	for k := 12; k >= 2; k-- {
		t := fixedMul(&h, &f)
		if neg {
			h = fixedSub(&fixedInvFact[k], &t)
		} else {
			h, _ = fixedAdd(&fixedInvFact[k], &t)
		}
	}
	fh := fixedMul(&f, &h)
	t := fixedMul(&z, &fh)
	var carry uint64
	var y fixed192
	if neg {
		y = fixedSub(&z, &t)
	} else {
		y, carry = fixedAdd(&z, &t)
	}
	m := [4]uint64{y[0], y[1], y[2], carry}
	return fixedRound(m[:], 192+g, guess, neg, 70)
}

// fixedExpm1 returns base^x - 1 for x = ±c × 10^e not zero, and not an
// integer for base 2 or 10.
func fixedExpm1(neg bool, c u128, e, base int) (result, bool) {
	sci := sciExp(c, e)
	if sci > 4 || sci < -35 || base == base10 && sci > 3 {
		return result{}, false
	}
	var o [5]uint64
	toFixed(&o, c, e)
	if base != baseE {
		timesLnBase(&o, base)
	}
	if o[4] == 0 && o[3]>>48 == 0 {
		// |u| below 2^-16, which makes x below 1, so e < 0: |x| = p / 2^sh
		// exactly, and for base 2 or 10, |u| = |x| ln base = p (ln base) /
		// 2^(sh + 256).
		var p [7]uint64
		sh := wordsDecimal(&p, c, e)
		if base == baseE {
			return expm1Near0(neg, p[:], sh, sci)
		}
		ln := [5]uint64{fixedLn2[0], fixedLn2[1], fixedLn2[2], fixedLn2[3], 0}
		if base == base10 {
			ln = [5]uint64{fixedLn10[0], fixedLn10[1], fixedLn10[2], fixedLn10[3], 2}
		}
		var w [12]uint64
		wordsMul(w[:], p[:], ln[:])
		return expm1Near0(neg, w[:], sh+256, sci)
	}
	if neg && o[4] >= 85 {
		// e^-85 < 10^-36: -1, and less than a half unit above it.
		return fixedResult(true, subU(pow10U(34), u128{Lo: 1}), true, -34), true
	}
	if !neg && o[4] >= 77 {
		if o[4] > 14200 {
			return result{}, false
		}
		z, aboveHalf, e10, ok := expFixed(&o, false, 0, true, 74)
		if !ok {
			return result{}, false
		}
		return fixedResult(false, z, aboveHalf, e10), true
	}
	y, k, ok := expCore(&o, neg)
	if !ok {
		return result{}, false
	}
	// |e^u - 1|, 192 fraction bits. The error is below 2^-185 (e^u), and
	// |u| is at least 2^-16, so that is below 2^-55 of a unit in the last
	// place.
	var m [6]uint64
	var guess int
	if k >= 0 {
		ten := pow10U(k)
		var w [5]uint64
		wordsMul(w[:], y[:], []uint64{ten.Lo, ten.Hi})
		for i := range 6 {
			var hi, lo uint64
			if i < 5 {
				hi = w[i] << 4
			}
			if i > 0 {
				lo = w[i-1] >> 60
			}
			m[i] = hi | lo
		}
		whole := subU(u128{Hi: m[4], Lo: m[3]}, u128{Lo: 1})
		m[3], m[4] = whole.Lo, whole.Hi
		switch {
		case k > 0:
			guess = k
		case sci < 0:
			guess = sci
		}
	} else {
		j := (15 - k) >> 4
		var scaled [4]uint64
		var w [8]uint64
		wordsMul(scaled[:], y[:], []uint64{pow10Word[16*j+k]})
		wordsMul(w[:], scaled[:], fixedPow10[j][:])
		wordsShr(m[:3], w[:], 188+int(fixedPow10Shift[j])-192)
		wordsNeg(m[:3])
		guess = -1
		if sci < 0 {
			guess = sci
		}
	}
	return fixedRound(m[:], 192, guess, neg, 55)
}

// divideByLnBase sets s = s / ln base, for s with 192 fraction bits.
func divideByLnBase(s *[4]uint64, base int) {
	switch base {
	case base10:
		divideByLn10(s)
	case base2:
		divideByLn2(s)
		s[3] = s[3]<<1 | s[2]>>63 // and not half as large
		s[2] = s[2]<<1 | s[1]>>63
		s[1] = s[1]<<1 | s[0]>>63
		s[0] <<= 1
	}
}

// logNear1 returns the logarithm of 1 + d × 10^q or, when neg, of
// 1 - d × 10^q, both below 2^-16: the series, with 192 bits kept after
// the leading zeros. The error is below 2^-187 of the result.
func logNear1(base int, d u128, q int, neg bool) (result, bool) {
	var m [4]uint64
	sh := lnNear1(d, q, neg, &m)
	switch base {
	case base2:
		divideByLn2(&m)
		sh--
	case base10:
		divideByLn10(&m)
	}
	return fixedRound(m[:], sh, sciExp(d, q), neg, 70)
}

// roundLog returns s, the logarithm, as a result. The error is below 6
// last bits, and 10 in base 2. |ln x| >= 2^-17 here, so that is below
// 2^-62 of a unit in the last place. In base 10 both are smaller by ln
// 10, but for the last bit lost by the division.
func roundLog(s *[4]uint64, base int) (result, bool) {
	neg := int64(s[3]) < 0
	if neg {
		wordsNeg(s[:])
	}
	divideByLnBase(s, base)
	return fixedRound(s[:], 192, firstDigit(s), neg, 58)
}

// fixedLog returns the logarithm of x = c × 10^e, above zero and not 1.
func fixedLog(c u128, e, base int) (result, bool) {
	if e <= 0 && e >= -34 {
		one := pow10U(-e)
		below := cmpU(c, one) < 0
		d := subU(c, one)
		if below {
			d = subU(one, c)
		}
		if d.Hi|d.Lo == 0 {
			return result{}, false // x = 1
		}
		if cmpU(d, u128{Hi: one.Hi >> 16, Lo: one.Lo>>16 | one.Hi<<48}) < 0 {
			return logNear1(base, d, e, below)
		}
	}
	// x = 10^e 2^k (1 + v)
	k := lenU(c) - 1
	var v fixed192
	if s := uint(128 - k); s < 128 { // the bits of c below its leading one, at the top
		if s >= 64 {
			v[2] = c.Lo << (s - 64)
		} else {
			v[1] = c.Lo << s
			v[2] = c.Hi<<s | c.Lo>>(64-s)
		}
	}
	var s [4]uint64
	addMultiple(&s, &fixedLn10, 2, e)
	addMultiple(&s, &fixedLn2, 0, k)
	lnCore(&v, &s)
	return roundLog(&s, base)
}

// fixedLog1p returns the logarithm of 1 + x for x = ±c × 10^e, not zero
// and above -1.
func fixedLog1p(neg bool, c u128, e, base int) (result, bool) {
	sci := sciExp(c, e)
	if sci < -35 {
		// ln(1 + x) is x - x^2/2 and less: x nudged toward zero by less
		// than a tenth of a unit in the 34th digit. In base 2 or 10 it is
		// not x, and the caller computes it.
		if base != baseE {
			return result{}, false
		}
		return fixedNudge(neg, c, e, neg), true
	}
	q := e
	w := [7]uint64{c.Lo, c.Hi} // 1 + x = w × 10^q, exactly
	switch {
	case q < -38: // so |x| is below 10^-5
		return logNear1(base, c, q, neg)
	case q < 0:
		one := pow10U(-q)
		if cmpU(c, u128{Hi: one.Hi >> 16, Lo: one.Lo>>16 | one.Hi<<48}) < 0 {
			return logNear1(base, c, q, neg)
		}
		if neg && cmpU(c, one) >= 0 {
			return result{}, false // x <= -1: the caller's
		}
		if neg {
			one = subU(one, c)
		} else {
			one = addU(one, c)
		}
		w[0], w[1] = one.Lo, one.Hi
	case neg:
		return result{}, false // x <= -1: the caller's
	case sci < 57: // and beyond that, 1 is too small to matter
		t := pow10Fixed(q)
		wordsMul(w[:6], []uint64{c.Lo, c.Hi}, t[:])
		b := uint64(1)
		for i := range 3 {
			w[i], b = bits.Add64(w[i], 0, b)
		}
		q = 0
	}
	// w = 2^k (1 + v), w below 2^192
	top := 2
	for w[top] == 0 {
		top--
	}
	k := 64*top + bits.Len64(w[top]) - 1
	var v fixed192
	wide := [6]uint64{0, 0, 0, w[0], w[1], w[2]}
	wordsShr(v[:], wide[:], k)
	var s [4]uint64
	addMultiple(&s, &fixedLn10, 2, q)
	addMultiple(&s, &fixedLn2, 0, k)
	lnCore(&v, &s)
	return roundLog(&s, base) // the error is as for the logarithm of x
}

// ldexp returns f × 2^k, exactly for a result in the normal range.
func ldexp(f float64, k int) float64 {
	for ; k > 60; k -= 60 {
		f *= 0x1p60
	}
	for ; k < -60; k += 60 {
		f *= 0x1p-60
	}
	if k >= 0 {
		return f * float64(uint64(1)<<uint(k))
	}
	return f / float64(uint64(1)<<uint(-k))
}

// floatU returns a as a float64, rounded to nearest: the top 64 bits,
// with a sticky bit for the rest, round as the whole does.
func floatU(a u128) float64 {
	if a.Hi == 0 {
		return float64(a.Lo)
	}
	s := uint(bits.Len64(a.Hi)) // 1 to 64: the bits below the top 64
	top, rest := a.Hi, a.Lo
	if s != 64 {
		top = a.Hi<<(64-s) | a.Lo>>s
		rest = a.Lo << (64 - s)
	}
	if rest != 0 {
		top |= 1
	}
	return ldexp(float64(top), int(s))
}

// fixedPow returns |x|^y = e^(y ln |x|) for x = cx × 10^ex not 1 and y =
// ±cy × 10^ey not zero: ln |x| in 256 bits, times y, then e^u to 34
// digits with an error below 2^-42 of a unit in the last place.
func fixedPow(cx u128, ex int, yneg bool, cy u128, ey int) (result, bool) {
	// |u| = |y ln x|. ln x is from 10^-34 to 14300 in size.
	ysci := sciExp(cy, ey)
	var m [4]uint64
	shift := 192
	var lneg bool
	var unit u128
	if ex <= 0 && ex >= -34 {
		unit = pow10U(-ex)
	}
	d := subU(unit, cx)
	if cmpU(unit, cx) < 0 {
		d = subU(cx, unit)
	}
	if d.Hi|d.Lo == 0 {
		return result{}, false // x = 1
	}
	if cmpU(d, u128{Hi: unit.Hi >> 16, Lo: unit.Lo>>16 | unit.Hi<<48}) < 0 {
		lneg = cmpU(cx, unit) < 0
		shift = lnNear1(d, ex, lneg, &m)
	} else {
		k := lenU(cx) - 1
		var v fixed192
		if s := uint(128 - k); s < 128 {
			if s >= 64 {
				v[2] = cx.Lo << (s - 64)
			} else {
				v[1] = cx.Lo << s
				v[2] = cx.Hi<<s | cx.Lo>>(64-s)
			}
		}
		addMultiple(&m, &fixedLn10, 2, ex)
		addMultiple(&m, &fixedLn2, 0, k)
		lnCore(&v, &m)
		lneg = int64(m[3]) < 0
		if lneg {
			wordsNeg(m[:])
		}
	}
	neg := lneg != yneg
	size := 0.0
	if ysci > -50 && ysci < 50 {
		l := ldexp(float64(m[3])*0x1p64+float64(m[2]), 128-shift)
		size = l * floatU(cy) * pow10Float[ey+83]
	} else if ysci >= 50 {
		size = 1e9
	}
	// Beyond the range, or so close to 1 that the result is 1 nudged: the
	// caller's.
	if size > 14300 || size < 1e-36 {
		return result{}, false
	}
	// u with 256 fraction bits. The error of ln x is below 2^-189, or
	// 2^-172 of it as ln x is at least 2^-17, and u is below 2^14, so e^u
	// is off by less than 2^-45 of a unit in the last place.
	var p [7]uint64
	var w [11]uint64
	var o [5]uint64
	wordsMul(p[1:], m[:], []uint64{cy.Lo, cy.Hi}) // and 64 more fraction bits
	shift += 64
	if ey >= 0 {
		t := pow10Fixed(ey)
		wordsMul(w[:], p[:], t[:])
	} else {
		j := (15 - ey) >> 4
		wordsMul(w[:8], p[:], []uint64{pow10Word[16*j+ey]})
		// The lowest word is 0, and the highest too: m cy < 2^240 2^113,
		// and 10^15 more fits.
		var s [7]uint64
		copy(s[:], w[1:8])
		shift -= 64
		wordsMul(w[:], s[:], fixedPow10[j][:])
		shift += int(fixedPow10Shift[j])
	}
	wordsShr(o[:], w[:], shift-256)
	z, aboveHalf, e10, ok := expFixed(&o, neg, 0, false, 42)
	if !ok {
		return result{}, false
	}
	return fixedResult(false, z, aboveHalf, e10), true
}
