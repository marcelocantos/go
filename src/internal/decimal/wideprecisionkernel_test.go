// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal_test

import (
	"fmt"
	"internal/bid"
	. "internal/decimal"
	"math/bits"
	"math/rand/v2"
	"testing"
)

// TestWideKernel checks the fixed-point paths of the trigonometric and
// hyperbolic functions and the wide-precision kernel against each other,
// as decimal128-c checks its fixed point against a wide-only build: on
// random operands of every kind each takes, every result that both
// decide must be the same, digit for digit, and so must the kernel's at
// 6 and at 12 words. The two share only the final rounding test of
// fixedDecimal and wideRound's own, and the operands' decoding; a few
// operands near 10^34 units of each function's result keep them from
// agreeing by accident. TestTrigVectors in math/decimal checks both
// against decimal128-go.
func TestWideKernel(t *testing.T) {
	n := 3000
	if testing.Short() {
		n = 300
	}
	r := rand.New(rand.NewPCG(5, 6))
	var checked, declined [5]int
	check := func(kind int, what string, fixed TrigResult, fixedOK bool, wide func(bn int) (TrigResult, bool)) {
		t.Helper()
		w6, ok6 := wide(6)
		w12, ok12 := wide(12)
		if !ok12 {
			t.Fatalf("%s: 12 words did not decide", what)
		}
		if ok6 && w6 != w12 {
			t.Fatalf("%s: 6 words give %+v, 12 give %+v", what, w6, w12)
		}
		if !fixedOK {
			declined[kind]++
			return
		}
		checked[kind]++
		if fixed != w12 {
			t.Fatalf("%s: fixed point gives %+v, the kernel %+v", what, fixed, w12)
		}
	}
	// coeff returns a random coefficient of 1 to 34 digits, and its digit
	// count.
	coeff := func() (bid.Uint128, int) {
		d := 1 + r.IntN(34)
		if r.IntN(2) == 0 {
			d = 34
		}
		var c bid.Uint128
		for i := range d {
			digit := uint64(r.IntN(10))
			if i == 0 {
				digit = 1 + uint64(r.IntN(9))
			}
			hi, lo := bits.Mul64(c.Lo, 10)
			lo, carry := bits.Add64(lo, digit, 0)
			c = bid.Uint128{Hi: c.Hi*10 + hi + carry, Lo: lo}
		}
		return c, d
	}
	for range n {
		// sinh, cosh and tanh of |x| from 10^-19 to below 10^4 (above
		// 14200 the fixed point overflows; tanh below 100); asinh of |x| from 10^-19 to 10^40; acosh of x above
		// 1; atanh of |x| below 1.
		fn := r.IntN(6)
		c, d := coeff()
		var sci int
		switch fn {
		case 0, 1:
			sci = -19 + r.IntN(23)
		case 2:
			sci = -19 + r.IntN(21)
		case 3:
			sci = -19 + r.IntN(60)
		case 4:
			sci = r.IntN(40)
		default:
			sci = -19 + r.IntN(19)
		}
		q := sci - d + 1
		if fn == 4 && sci == 0 && c.Hi == 0 && c.Lo == 1 {
			continue // acosh(1)
		}
		neg := r.IntN(2) == 0 && fn != 1 && fn != 4
		fixed, ok := FixedPointHyperbolic(fn, neg, c, q)
		check(0, fmt.Sprintf("hyperbolic %d of %v × 10^%d", fn, c, q), fixed, ok, func(bn int) (TrigResult, bool) {
			return WideHyperbolicAt(bn, fn, neg, c, q)
		})

		// sin, cos and tan of |x| from 10^-19 to below 10^38.
		fn = r.IntN(3)
		c, d = coeff()
		q = -19 + r.IntN(57) - d + 1
		neg = r.IntN(2) == 0
		fixed, ok = FixedPointTrig(fn, neg, c, q)
		check(1, fmt.Sprintf("trig %d of %v × 10^%d", fn, c, q), fixed, ok, func(bn int) (TrigResult, bool) {
			return WideTrigAt(bn, fn, neg, c, q)
		})

		// sin, cos, tan and cot of pi g, g = c × 10^-k / 2^a in (0, 1/4],
		// for cos at least 10^-18.
		fn = r.IntN(4)
		c, d = coeff()
		a := r.IntN(2)
		k := d + 1 + r.IntN(40)
		if fn == 1 {
			k = d + 1 + r.IntN(17)
		}
		if k > 34+d {
			k = 34 + d
		}
		fixed, ok = FixedPointTrigPi(fn, neg, c, k, a)
		check(2, fmt.Sprintf("trigPi %d of %v × 10^-%d / 2^%d", fn, c, k, a), fixed, ok, func(bn int) (TrigResult, bool) {
			return WideTrigPiAt(bn, fn, neg, c, k, a)
		})

		// the angle of (±x, y), x a coefficient and y one times 10^q.
		pi, left := r.IntN(2) == 0, r.IntN(2) == 0
		yc, _ := coeff()
		xc, _ := coeff()
		q = -40 + r.IntN(81)
		fixed, ok = FixedPointAngle(pi, neg, left, yc, xc, q)
		check(3, fmt.Sprintf("angle(%v, %v × 10^%d) pi %v left %v", xc, yc, q, pi, left), fixed, ok, func(bn int) (TrigResult, bool) {
			return WideAngleAt(bn, 0, pi, neg, left, yc, q, xc, 0)
		})

		// asin and acos of |a| from 10^-40 to below 1.
		acos := r.IntN(2) == 0
		c, d = coeff()
		q = -1 - r.IntN(40) - d + 1
		fixed, ok = FixedPointArcSinCos(acos, pi, neg, c, q)
		check(4, fmt.Sprintf("arc acos %v pi %v of %v × 10^%d", acos, pi, c, q), fixed, ok, func(bn int) (TrigResult, bool) {
			if acos {
				return WideAngleAt(bn, 2, pi, false, neg, bid.Uint128{}, 0, c, q)
			}
			return WideAngleAt(bn, 1, pi, neg, false, c, q, bid.Uint128{}, 0)
		})
	}
	t.Logf("checked %v, declined by the fixed point %v", checked, declined)
	for i, c := range checked {
		if c < n/2 {
			t.Errorf("kind %d: only %d of %d operands checked", i, c, n)
		}
	}
}
