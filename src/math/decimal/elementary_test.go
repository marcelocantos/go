// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.decimal

package decimal_test

import (
	"flag"
	"fmt"
	"internal/bid"
	"math/big"
	"math/decimal"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
)

// These tests check Sqrt, Exp, Log, Log10, Pow, Pown, Compound, Rootn,
// Expm1, Exp2, Exp2m1, Exp10, Exp10m1, Log2, Log1p, Log2p1, Log10p1,
// Hypot, RSqrt, Powr, Ldexp, Logb and Nextafter toward each infinity (IEEE 754-2019's nextUp
// and nextDown, which the reference names) against a reference that shares
// nothing with their implementation.
//
// The reference computes each function in math/big floating point at
// refPrec bits, by methods the implementation does not use (square roots
// down to 1 for the logarithm, halving and squaring from 2^-100 for the
// exponential, no stored constants), and rounds the value to the format
// with integer arithmetic. It decides whether a result is exact from the
// value alone: a result that agrees with a number of 60 digits to more
// than 400 places is that number. The implementation decides the same thing from
// the factors of the operands, so the two can only agree by both being
// right.

var elemCases = flag.Int("decimal.cases", 0, "cases per elementary function and width (default 400, or 60 with -short)")

func caseCount() int {
	switch {
	case *elemCases > 0:
		return *elemCases
	case testing.Short():
		return 60
	}
	return 400
}

const refPrec = 1100

func newf() *big.Float { return new(big.Float).SetPrec(refPrec) }

func fint(n int64) *big.Float { return newf().SetInt64(n) }

// ffrom returns the finite v as a float; it is exact to refPrec bits.
func ffrom(v dval) *big.Float {
	r := new(big.Rat).SetInt(v.coeff)
	if v.exp >= 0 {
		r.Mul(r, new(big.Rat).SetInt(pow10(v.exp)))
	} else {
		r.Quo(r, new(big.Rat).SetInt(pow10(-v.exp)))
	}
	f := newf().SetRat(r)
	if v.neg {
		f.Neg(f)
	}
	return f
}

// small reports whether |x| < 2^e.
func small(x *big.Float, e int) bool {
	return x.Sign() == 0 || x.MantExp(nil) <= e
}

// refSlack is the number of bits by which a reference value may be wrong:
// the methods here lose about 120 of refPrec.
const refSlack = 250

// refExp returns e^t. tiny is the sign of t if e^t differs from 1 by less
// than the reference can tell from an error of its own, and the result
// is infinite or zero beyond e^±40000.
func refExp(t *big.Float) (v *big.Float, tiny int) {
	switch {
	case small(t, -(refPrec - refSlack - 50)):
		return fint(1), t.Sign()
	case !small(t, 16):
		if t.Sign() < 0 {
			return newf(), 0
		}
		return newf().SetInf(false), 0
	}
	m := 100 + max(t.MantExp(nil), 0)
	r := newf().SetMantExp(t, -m)
	sum, term := fint(1), fint(1)
	for i := int64(1); ; i++ {
		term.Mul(term, r)
		term.Quo(term, fint(i))
		if small(term, -(refPrec + 20)) {
			break
		}
		sum.Add(sum, term)
	}
	for ; m > 0; m-- {
		sum.Mul(sum, sum)
	}
	return sum, 0
}

// refLog returns ln x for a positive x.
func refLog(x *big.Float) *big.Float {
	one := fint(1)
	y, k := newf().Set(x), 0
	for !small(newf().Sub(y, one), -30) {
		y.Sqrt(y)
		k++
	}
	return newf().SetMantExp(refAtanh2(newf().Quo(newf().Sub(y, one), newf().Add(y, one))), k)
}

// refAtanh2 returns 2 atanh(z) for a small z.
func refAtanh2(z *big.Float) *big.Float {
	if z.Sign() == 0 {
		return newf()
	}
	z2 := newf().Mul(z, z)
	sum, term := newf(), newf().Set(z)
	for i := int64(1); ; i += 2 {
		sum.Add(sum, newf().Quo(term, fint(i)))
		term.Mul(term, z2)
		if small(newf().Quo(term, z), -(refPrec + 20)) {
			break
		}
	}
	return sum.Mul(sum, fint(2))
}

// refLog1p returns ln(1+x) for the finite x > -1.
func refLog1p(x dval) *big.Float {
	f := ffrom(x)
	if small(f, -64) {
		return refAtanh2(newf().Quo(f, newf().Add(fint(2), f)))
	}
	// 1+x exactly, as a rational: the sum in floating point would drop
	// digits of a small x.
	r := new(big.Rat).SetInt(x.coeff)
	if x.exp >= 0 {
		r.Mul(r, new(big.Rat).SetInt(pow10(x.exp)))
	} else {
		r.Quo(r, new(big.Rat).SetInt(pow10(-x.exp)))
	}
	if x.neg {
		r.Neg(r)
	}
	r.Add(r, big.NewRat(1, 1))
	return refLog(newf().SetRat(r))
}

// A dfmt is the part of a dwidth the reference rounds to.
type dfmt struct{ prec, minExp, maxExp int }

// roundRat returns the positive rational r rounded to the format, to
// nearest with ties to even, with the least exponent the format allows.
func (w dfmt) roundRat(r *big.Rat, neg bool) dval {
	n, d := r.Num(), r.Denom()
	// e is the exponent at which r has prec digits, or one more.
	e := len(n.String()) - len(d.String()) - w.prec
	for {
		e = max(e, w.minExp)
		var c *big.Int
		if e >= 0 {
			c = roundQuo(n, new(big.Int).Mul(d, pow10(e)), neg, bid.RoundTiesToEven)
		} else {
			c = roundQuo(new(big.Int).Mul(n, pow10(-e)), d, neg, bid.RoundTiesToEven)
		}
		if c.Cmp(pow10(w.prec)) >= 0 {
			e++ // a digit too many: round again from the exact value
			continue
		}
		if e > w.maxExp {
			return dval{kind: bid.KindInf, neg: neg}
		}
		return dval{neg: neg, coeff: c, exp: e}
	}
}

// snap returns the decimal of at most 60 digits that v equals, if it
// agrees with one to all the bits the reference vouches for: its digits
// without trailing zeros and its exponent.
func snap(v *big.Float) (c *big.Int, e int, ok bool) {
	s := v.Text('e', 59) // d.ddd...de±xx
	mant, expStr, _ := strings.Cut(s, "e")
	var x int
	fmt.Sscanf(expStr, "%d", &x)
	digits := strings.TrimRight(strings.Replace(mant, ".", "", 1), "0")
	c, _ = new(big.Int).SetString(digits, 10)
	e = x - (len(digits) - 1)
	back := ffrom(dval{coeff: c, exp: e})
	diff := newf().Sub(v, back)
	if diff.Sign() == 0 {
		return c, e, true
	}
	return c, e, diff.MantExp(nil)-v.MantExp(nil) < -(refPrec - refSlack)
}

// finish returns the result of a function whose value is the positive v,
// with the sign neg. If the value is exact its exponent is the nearest
// to pref that holds it.
func (w dfmt) finish(v *big.Float, tiny int, neg bool, pref int) dval {
	switch {
	case tiny != 0:
		// 1 and a bit, or 1 less a bit: 1.000...0 either way.
		return dval{neg: neg, coeff: pow10(w.prec - 1), exp: -(w.prec - 1)}
	case v.IsInf():
		return dval{kind: bid.KindInf, neg: neg}
	case v.Sign() == 0:
		return dval{neg: neg, coeff: new(big.Int), exp: w.minExp} // underflow to zero
	}
	if c, e, ok := snap(v); ok {
		if d := len(c.String()); d <= w.prec && e >= w.minExp && e-(w.prec-d) <= w.maxExp {
			if e > pref {
				k := min(e-pref, w.prec-d, e-w.minExp)
				c, e = new(big.Int).Mul(c, pow10(k)), e-k
			}
			if e > w.maxExp {
				c, e = new(big.Int).Mul(c, pow10(e-w.maxExp)), w.maxExp
			}
			return dval{neg: neg, coeff: c, exp: e}
		}
		// Exact but too long, or out of range: round the exact value.
		r := new(big.Rat).SetInt(c)
		if e >= 0 {
			r.Mul(r, new(big.Rat).SetInt(pow10(e)))
		} else {
			r.Quo(r, new(big.Rat).SetInt(pow10(-e)))
		}
		return w.roundRat(r, neg)
	}
	r, _ := v.Rat(nil)
	return w.roundRat(r, neg)
}

func inf(neg bool) dval { return dval{kind: bid.KindInf, neg: neg} }

func zero(neg bool, e int) dval { return dval{neg: neg, coeff: new(big.Int), exp: e} }

func (w dfmt) one() dval { return dval{coeff: big.NewInt(1)} }

// clampZero returns a zero with the exponent nearest e the format has.
func (w dfmt) clampZero(neg bool, e int) dval {
	return zero(neg, min(max(e, w.minExp), w.maxExp))
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// isInt reports whether the finite v is an integer, and whether it is
// odd.
func isInt(v dval) (integer, odd bool) {
	if v.coeff.Sign() == 0 {
		return true, false
	}
	if v.exp >= 0 {
		return true, v.exp == 0 && v.coeff.Bit(0) == 1
	}
	q, r := new(big.Int).QuoRem(v.coeff, pow10(-v.exp), new(big.Int))
	return r.Sign() == 0, r.Sign() == 0 && q.Bit(0) == 1
}

// cmpOne compares |v| with 1 for a finite v.
func cmpOne(v dval) int {
	f := ffrom(v)
	return f.Abs(f).Cmp(fint(1))
}

// The reference for each function. A NaN operand gives a NaN unless the
// function says otherwise.

func (w dfmt) wantSqrt(x dval) dval {
	switch {
	case x.kind == bid.KindNaN:
		return nanVal()
	case x.isZero():
		return w.clampZero(x.neg, floorDiv(x.exp, 2))
	case x.neg:
		return nanVal()
	case x.kind == bid.KindInf:
		return x
	}
	return w.finish(newf().Sqrt(ffrom(x)), 0, false, floorDiv(x.exp, 2))
}

func (w dfmt) wantExp(x dval) dval {
	switch {
	case x.kind == bid.KindNaN:
		return nanVal()
	case x.kind == bid.KindInf:
		if x.neg {
			return zero(false, 0)
		}
		return x
	case x.isZero():
		return w.one()
	}
	v, tiny := refExp(ffrom(x))
	return w.finish(v, tiny, false, 0)
}

func (w dfmt) wantLog(x dval, base10 bool) dval {
	switch {
	case x.kind == bid.KindNaN:
		return nanVal()
	case x.isZero():
		return inf(true)
	case x.neg:
		return nanVal()
	case x.kind == bid.KindInf:
		return x
	}
	if cmpOne(x) == 0 {
		return zero(false, 0)
	}
	v := refLog(ffrom(x))
	if base10 {
		v.Quo(v, refLog(fint(10)))
	}
	neg := v.Sign() < 0
	return w.finish(v.Abs(v), 0, neg, 0)
}

// power returns |x|^k for a real exponent k given as its logarithm
// multiplier: e^(k × ln|x|).
func (w dfmt) power(lnx *big.Float, k *big.Float, neg bool, pref int) dval {
	v, tiny := refExp(newf().Mul(k, lnx))
	return w.finish(v, tiny, neg, pref)
}

func (w dfmt) wantPown(x dval, n int) dval {
	neg := x.neg && n&1 != 0
	switch {
	case n == 0:
		return w.one()
	case x.kind == bid.KindNaN:
		return nanVal()
	case x.isZero():
		if n < 0 {
			return inf(neg)
		}
		return w.clampZero(neg, x.exp*n)
	case x.kind == bid.KindInf:
		if n < 0 {
			return zero(neg, 0)
		}
		return inf(neg)
	}
	if cmpOne(x) == 0 {
		return w.finish(fint(1), 0, neg, x.exp*n)
	}
	f := ffrom(x)
	return w.power(refLog(f.Abs(f)), fint(int64(n)), neg, x.exp*n)
}

func (w dfmt) wantCompound(x dval, n int) dval {
	switch {
	case x.kind == bid.KindNaN:
		if n == 0 {
			return w.one()
		}
		return nanVal()
	case x.kind == bid.KindInf:
		switch {
		case x.neg:
			return nanVal()
		case n == 0:
			return w.one()
		case n < 0:
			return zero(false, 0)
		}
		return x
	case x.neg && cmpOne(x) > 0:
		return nanVal()
	case x.isZero():
		return w.finish(fint(1), 0, false, n*min(x.exp, 0))
	case n == 0:
		return w.one()
	case x.neg && cmpOne(x) == 0:
		if n < 0 {
			return inf(false)
		}
		return w.clampZero(false, n*min(x.exp, 0))
	}
	if !x.neg && x.exp+len(x.coeff.String()) > 150 {
		// x is so large that 1+x is x to most or all of the bits of the
		// reference, which would then take (1+x)^n for x^n. It is x^n and
		// a little more, or a little less for a negative n: move the
		// value that way by more than the reference's own error, so
		// that it rounds as the true one does.
		v, tiny := refExp(newf().Mul(fint(int64(n)), refLog(ffrom(x))))
		nudge := newf().SetMantExp(fint(1), -(refPrec - refSlack - 40))
		if n < 0 {
			nudge.Neg(nudge)
		}
		return w.finish(v.Mul(v, nudge.Add(nudge, fint(1))), tiny, false, 0)
	}
	return w.power(refLog1p(x), fint(int64(n)), false, n*min(x.exp, 0))
}

func (w dfmt) wantRootn(x dval, n int) dval {
	neg := x.neg && n&1 != 0
	switch {
	case x.kind == bid.KindNaN || n == 0:
		return nanVal()
	case x.isZero():
		if n < 0 {
			return inf(neg)
		}
		return w.clampZero(neg, floorDiv(x.exp, n))
	case x.neg && n&1 == 0:
		return nanVal()
	case x.kind == bid.KindInf:
		if n < 0 {
			return zero(neg, 0)
		}
		return inf(neg)
	}
	pref := floorDiv(x.exp, n)
	if cmpOne(x) == 0 {
		return w.finish(fint(1), 0, neg, pref)
	}
	f := ffrom(x)
	return w.power(refLog(f.Abs(f)), newf().Quo(fint(1), fint(int64(n))), neg, pref)
}

func (w dfmt) wantPow(x, y dval) dval {
	xOne := x.kind == bid.KindFinite && !x.isZero() && cmpOne(x) == 0
	switch {
	case y.isZero():
		return w.one()
	case xOne && !x.neg && y.kind != bid.KindFinite:
		return w.one()
	case x.kind == bid.KindNaN || y.kind == bid.KindNaN:
		return nanVal()
	}
	yInt, yOdd := false, false
	if y.kind == bid.KindFinite {
		yInt, yOdd = isInt(y)
	}
	neg := x.neg && yOdd
	switch {
	case x.isZero():
		switch {
		case y.neg:
			return inf(neg)
		case y.kind == bid.KindInf:
			return zero(neg, 0)
		}
		return w.clampZero(neg, powPref(x, y))
	case y.kind == bid.KindInf:
		switch {
		case xOne:
			return w.one()
		case (x.kind == bid.KindFinite && cmpOne(x) < 0) == y.neg:
			return inf(false)
		}
		return zero(false, 0)
	case x.kind == bid.KindInf:
		if y.neg {
			return zero(neg, 0)
		}
		return inf(neg)
	case x.neg && !yInt:
		return nanVal()
	}
	pref := powPref(x, y)
	if xOne {
		return w.finish(fint(1), 0, neg, pref)
	}
	f := ffrom(x)
	return w.power(refLog(f.Abs(f)), ffrom(y), neg, pref)
}

// powPref returns floor(y × Q(x)), the preferred exponent of an exact
// power, limited to ±2^30.
func powPref(x, y dval) int {
	p := new(big.Int).Mul(y.coeff, big.NewInt(int64(x.exp)))
	if y.neg {
		p.Neg(p)
	}
	if y.exp >= 0 {
		p.Mul(p, pow10(y.exp))
	} else {
		p.Div(p, pow10(-y.exp)) // Euclidean, which floors for a positive divisor
	}
	pref := 1 << 30
	if p.IsInt64() && p.Int64() > -1<<30 && p.Int64() < 1<<30 {
		pref = int(p.Int64())
	} else if p.Sign() < 0 {
		pref = -pref
	}
	return pref
}

// refTiny is the magnitude, as a power of two, below which the reference
// takes a value that differs from a short decimal by a relative 2^refTiny
// or less to be that decimal: what snap cannot tell from it.
const refTiny = -(refPrec - refSlack - 50)

var refLn2, refLn10 *big.Float

// refLnBase returns ln 2 or ln 10.
func refLnBase(base int) *big.Float {
	if refLn2 == nil {
		refLn2, refLn10 = refLog(fint(2)), refLog(fint(10))
	}
	if base == 2 {
		return refLn2
	}
	return refLn10
}

// ratOf returns the finite v as a rational.
func ratOf(v dval) *big.Rat {
	r := new(big.Rat).SetInt(v.coeff)
	if v.exp >= 0 {
		r.Mul(r, new(big.Rat).SetInt(pow10(v.exp)))
	} else {
		r.Quo(r, new(big.Rat).SetInt(pow10(-v.exp)))
	}
	return r
}

// nudged returns the result for a value that is the finite, nonzero x
// and a little more in magnitude (up), or a little less, by far less
// than half a unit of the format: x itself, inexact, so with all the
// digits the format and its exponent range give it.
func (w dfmt) nudged(x dval, up bool) dval {
	r := ratOf(x)
	eps := new(big.Rat).SetFrac(big.NewInt(1), pow10(2*w.prec+10))
	if !up {
		eps.Neg(eps)
	}
	r.Mul(r, eps.Add(eps, big.NewRat(1, 1)))
	return w.roundRat(r, x.neg)
}

// refExpm1 returns e^t - 1 for |t| below 1, by its series.
func refExpm1(t *big.Float) *big.Float {
	sum, term := newf(), fint(1)
	for i := int64(1); ; i++ {
		term.Mul(term, t)
		term.Quo(term, fint(i))
		sum.Add(sum, term)
		if small(newf().Quo(term, t), -(refPrec + 20)) {
			return sum
		}
	}
}

func (w dfmt) wantExpBase(x dval, base int) dval {
	switch {
	case x.kind == bid.KindNaN:
		return nanVal()
	case x.kind == bid.KindInf:
		if x.neg {
			return zero(false, 0)
		}
		return x
	case x.isZero():
		return w.one()
	}
	v, tiny := refExp(newf().Mul(ffrom(x), refLnBase(base)))
	return w.finish(v, tiny, false, 0)
}

// wantExpm1 is the reference for base^x - 1, with base 0 for e.
func (w dfmt) wantExpm1(x dval, base int) dval {
	switch {
	case x.kind == bid.KindNaN:
		return nanVal()
	case x.kind == bid.KindInf:
		if x.neg {
			return dval{neg: true, coeff: big.NewInt(1)}
		}
		return x
	case x.isZero():
		return zero(x.neg, 0)
	}
	t := ffrom(x)
	if base != 0 {
		t.Mul(t, refLnBase(base))
	} else if small(t, refTiny) {
		return w.nudged(x, !x.neg) // x + x²/2
	}
	var v *big.Float
	if small(t, 0) {
		v = refExpm1(t)
	} else {
		e, _ := refExp(t)
		if x.neg && small(e, refTiny) {
			return w.finish(fint(1), -1, true, 0) // -1 and a bit
		}
		v = e.Sub(e, fint(1))
	}
	return w.finish(v.Abs(v), 0, x.neg, 0)
}

func (w dfmt) wantLog2(x dval) dval {
	switch {
	case x.kind == bid.KindNaN:
		return nanVal()
	case x.isZero():
		return inf(true)
	case x.neg:
		return nanVal()
	case x.kind == bid.KindInf:
		return x
	}
	if cmpOne(x) == 0 {
		return zero(false, 0)
	}
	v := refLog(ffrom(x))
	v.Quo(v, refLnBase(2))
	neg := v.Sign() < 0
	return w.finish(v.Abs(v), 0, neg, 0)
}

// wantLogp1 is the reference for the logarithm of 1+x to base, with base
// 0 for e.
func (w dfmt) wantLogp1(x dval, base int) dval {
	switch {
	case x.kind == bid.KindNaN:
		return nanVal()
	case x.kind == bid.KindInf:
		if x.neg {
			return nanVal()
		}
		return x
	case x.isZero():
		return zero(x.neg, 0)
	case x.neg && cmpOne(x) > 0:
		return nanVal()
	case x.neg && cmpOne(x) == 0:
		return inf(true)
	}
	if base == 0 && small(ffrom(x), refTiny) {
		return w.nudged(x, x.neg) // x - x²/2
	}
	if !x.neg && !small(ffrom(x), -refTiny) {
		// x is so large that 1+x is x to all the bits of the reference,
		// and log(1+x) is log x and a little more. Where log x is a
		// short decimal, the reference would take the sum for it.
		v := refLog(ffrom(x))
		if base != 0 {
			v.Quo(v, refLnBase(base))
		}
		if c, e, ok := snap(v); ok {
			return w.nudged(dval{coeff: c, exp: e}, true)
		}
		return w.finish(v, 0, false, 0)
	}
	v := refLog1p(x)
	if base != 0 {
		v.Quo(v, refLnBase(base))
	}
	return w.finish(v.Abs(v), 0, x.neg, 0)
}

func (w dfmt) wantRSqrt(x dval) dval {
	switch {
	case x.kind == bid.KindNaN:
		return nanVal()
	case x.isZero():
		return inf(x.neg)
	case x.neg:
		return nanVal()
	case x.kind == bid.KindInf:
		return zero(false, 0)
	}
	v := newf().Sqrt(ffrom(x))
	return w.finish(v.Quo(fint(1), v), 0, false, -floorDiv(x.exp, 2))
}

func (w dfmt) wantHypot(x, y dval) dval {
	switch {
	case x.kind == bid.KindInf || y.kind == bid.KindInf:
		return inf(false) // even with a quiet NaN
	case x.kind == bid.KindNaN || y.kind == bid.KindNaN:
		return nanVal()
	}
	pref := min(x.exp, y.exp)
	switch {
	case x.isZero() && y.isZero():
		return w.clampZero(false, pref)
	case x.isZero():
		x, y = y, x
		fallthrough
	case y.isZero():
		f := ffrom(x)
		return w.finish(f.Abs(f), 0, false, pref)
	}
	fx, fy := ffrom(x), ffrom(y)
	fx.Abs(fx)
	fy.Abs(fy)
	if fx.Cmp(fy) < 0 {
		x, fx, fy = y, fy, fx
	}
	if small(newf().Quo(fy, fx), -400) {
		// x(1 + (y/x)²/2), a difference that the reference would take
		// for its own error.
		x.neg = false
		return w.nudged(x, true)
	}
	v := newf().Mul(fx, fx)
	v.Add(v, newf().Mul(fy, fy))
	return w.finish(v.Sqrt(v), 0, false, pref)
}

func (w dfmt) wantPowr(x, y dval) dval {
	xOne := x.kind == bid.KindFinite && !x.isZero() && !x.neg && cmpOne(x) == 0
	switch {
	case x.kind == bid.KindNaN || y.kind == bid.KindNaN:
		return nanVal()
	case x.neg && !x.isZero():
		return nanVal()
	case y.isZero():
		if x.isZero() || x.kind == bid.KindInf {
			return nanVal()
		}
		return w.one()
	case x.isZero():
		switch {
		case y.neg:
			return inf(false)
		case y.kind == bid.KindInf:
			return zero(false, 0)
		}
		return w.clampZero(false, powPref(x, y))
	case y.kind == bid.KindInf:
		switch {
		case xOne:
			return nanVal()
		case (x.kind == bid.KindFinite && cmpOne(x) < 0) == y.neg:
			return inf(false)
		}
		return zero(false, 0)
	}
	return w.wantPow(x, y)
}

func (w dfmt) wantLdexp(x dval, n int) dval {
	if x.kind != bid.KindFinite {
		return x
	}
	if x.isZero() {
		return w.clampZero(x.neg, x.exp+n)
	}
	r := new(big.Rat).SetInt(x.coeff)
	e := x.exp + n
	// The exact value, at its own exponent if the format has it.
	d := len(x.coeff.String())
	if e >= w.minExp && e <= w.maxExp {
		return dval{neg: x.neg, coeff: x.coeff, exp: e}
	}
	if e > w.maxExp && e-(w.prec-d) <= w.maxExp {
		return dval{neg: x.neg, coeff: new(big.Int).Mul(x.coeff, pow10(e-w.maxExp)), exp: w.maxExp}
	}
	if e > w.maxExp {
		return inf(x.neg)
	}
	r.Quo(r, new(big.Rat).SetInt(pow10(-e)))
	return w.roundRat(r, x.neg)
}

func (w dfmt) wantLogb(x dval) dval {
	switch {
	case x.kind == bid.KindNaN:
		return nanVal()
	case x.kind == bid.KindInf:
		return inf(false)
	case x.isZero():
		return inf(true)
	}
	l := len(x.coeff.String()) - 1 + x.exp
	return dval{neg: l < 0, coeff: new(big.Int).Abs(big.NewInt(int64(l)))}
}

func (w dfmt) wantNextUp(x dval) dval {
	largest := dval{coeff: new(big.Int).Sub(pow10(w.prec), big.NewInt(1)), exp: w.maxExp}
	switch {
	case x.kind == bid.KindNaN:
		return nanVal()
	case x.kind == bid.KindInf:
		if x.neg {
			largest.neg = true
			return largest
		}
		return x
	case x.isZero():
		return dval{coeff: big.NewInt(1), exp: w.minExp}
	}
	// One unit of the last place the format can hold beside x, added to
	// x exactly.
	e := max(x.exp-(w.prec-len(x.coeff.String())), w.minExp)
	c := scaleTo(x, e)
	if x.neg {
		c.Sub(c, big.NewInt(1))
		if e > w.minExp && c.Cmp(pow10(w.prec-1)) < 0 {
			c.Mul(c, big.NewInt(10)).Add(c, big.NewInt(9))
			e--
		}
	} else {
		c.Add(c, big.NewInt(1))
		if c.Cmp(pow10(w.prec)) == 0 {
			c, e = pow10(w.prec-1), e+1
		}
		if e > w.maxExp {
			return inf(false)
		}
	}
	return dval{neg: x.neg, coeff: c, exp: e}
}

func (w dfmt) wantNextDown(x dval) dval {
	x.neg = !x.neg
	r := w.wantNextUp(x)
	if r.kind != bid.KindNaN {
		r.neg = !r.neg
	}
	return r
}

// An elem holds the functions under test at one width, on bit patterns.
type elem struct {
	w      *dwidth
	unary  map[string]func(bid.Uint128) bid.Uint128
	count  map[string]func(bid.Uint128, int) bid.Uint128
	pow    func(x, y bid.Uint128) bid.Uint128
	binary map[string]func(x, y bid.Uint128) bid.Uint128 // Pow among them
}

func elems() []*elem {
	ws := widthTable()
	f64 := func(x bid.Uint128) decimal64 { return decimal.BID64frombits(x.Lo) }
	t64 := func(x decimal64) bid.Uint128 { return u64(decimal.BID64bits(x)) }
	f128 := func(x bid.Uint128) decimal128 { return decimal.BID128frombits(x.Hi, x.Lo) }
	t128 := func(x decimal128) bid.Uint128 {
		hi, lo := decimal.BID128bits(x)
		return bid.Uint128{Hi: hi, Lo: lo}
	}
	un64 := func(f func(decimal64) decimal64) func(bid.Uint128) bid.Uint128 {
		return func(x bid.Uint128) bid.Uint128 { return t64(f(f64(x))) }
	}
	cn64 := func(f func(decimal64, int) decimal64) func(bid.Uint128, int) bid.Uint128 {
		return func(x bid.Uint128, n int) bid.Uint128 { return t64(f(f64(x), n)) }
	}
	un128 := func(f func(decimal128) decimal128) func(bid.Uint128) bid.Uint128 {
		return func(x bid.Uint128) bid.Uint128 { return t128(f(f128(x))) }
	}
	cn128 := func(f func(decimal128, int) decimal128) func(bid.Uint128, int) bid.Uint128 {
		return func(x bid.Uint128, n int) bid.Uint128 { return t128(f(f128(x), n)) }
	}
	return []*elem{
		{
			w: ws[0],
			unary: map[string]func(bid.Uint128) bid.Uint128{
				"Sqrt": un64(decimal.Sqrt[decimal64]), "Exp": un64(decimal.Exp[decimal64]),
				"Log": un64(decimal.Log[decimal64]), "Log10": un64(decimal.Log10[decimal64]),
				"Logb": un64(decimal.Logb[decimal64]), "NextUp": un64(nextUp[decimal64]),
				"NextDown": un64(nextDown[decimal64]),
				"Expm1":    un64(decimal.Expm1[decimal64]), "Exp2": un64(decimal.Exp2[decimal64]),
				"Exp2m1": un64(decimal.Exp2m1[decimal64]), "Exp10": un64(decimal.Exp10[decimal64]),
				"Exp10m1": un64(decimal.Exp10m1[decimal64]), "Log2": un64(decimal.Log2[decimal64]),
				"Log1p": un64(decimal.Log1p[decimal64]), "Log2p1": un64(decimal.Log2p1[decimal64]),
				"Log10p1": un64(decimal.Log10p1[decimal64]), "RSqrt": un64(decimal.RSqrt[decimal64]),
			},
			count: map[string]func(bid.Uint128, int) bid.Uint128{
				"Pown": cn64(decimal.Pown[decimal64]), "Compound": cn64(decimal.Compound[decimal64]),
				"Rootn": cn64(decimal.Rootn[decimal64]), "Ldexp": cn64(decimal.Ldexp[decimal64]),
			},
			pow: func(x, y bid.Uint128) bid.Uint128 { return t64(decimal.Pow(f64(x), f64(y))) },
			binary: map[string]func(x, y bid.Uint128) bid.Uint128{
				"Pow":   func(x, y bid.Uint128) bid.Uint128 { return t64(decimal.Pow(f64(x), f64(y))) },
				"Hypot": func(x, y bid.Uint128) bid.Uint128 { return t64(decimal.Hypot(f64(x), f64(y))) },
				"Powr":  func(x, y bid.Uint128) bid.Uint128 { return t64(decimal.Powr(f64(x), f64(y))) },
			},
		},
		{
			w: ws[1],
			unary: map[string]func(bid.Uint128) bid.Uint128{
				"Sqrt": un128(decimal.Sqrt[decimal128]), "Exp": un128(decimal.Exp[decimal128]),
				"Log": un128(decimal.Log[decimal128]), "Log10": un128(decimal.Log10[decimal128]),
				"Logb": un128(decimal.Logb[decimal128]), "NextUp": un128(nextUp[decimal128]),
				"NextDown": un128(nextDown[decimal128]),
				"Expm1":    un128(decimal.Expm1[decimal128]), "Exp2": un128(decimal.Exp2[decimal128]),
				"Exp2m1": un128(decimal.Exp2m1[decimal128]), "Exp10": un128(decimal.Exp10[decimal128]),
				"Exp10m1": un128(decimal.Exp10m1[decimal128]), "Log2": un128(decimal.Log2[decimal128]),
				"Log1p": un128(decimal.Log1p[decimal128]), "Log2p1": un128(decimal.Log2p1[decimal128]),
				"Log10p1": un128(decimal.Log10p1[decimal128]), "RSqrt": un128(decimal.RSqrt[decimal128]),
			},
			count: map[string]func(bid.Uint128, int) bid.Uint128{
				"Pown": cn128(decimal.Pown[decimal128]), "Compound": cn128(decimal.Compound[decimal128]),
				"Rootn": cn128(decimal.Rootn[decimal128]), "Ldexp": cn128(decimal.Ldexp[decimal128]),
			},
			pow: func(x, y bid.Uint128) bid.Uint128 { return t128(decimal.Pow(f128(x), f128(y))) },
			binary: map[string]func(x, y bid.Uint128) bid.Uint128{
				"Pow":   func(x, y bid.Uint128) bid.Uint128 { return t128(decimal.Pow(f128(x), f128(y))) },
				"Hypot": func(x, y bid.Uint128) bid.Uint128 { return t128(decimal.Hypot(f128(x), f128(y))) },
				"Powr":  func(x, y bid.Uint128) bid.Uint128 { return t128(decimal.Powr(f128(x), f128(y))) },
			},
		},
	}
}

func (el *elem) fmt() dfmt { return dfmt{el.w.prec, el.w.minExp, el.w.maxExp} }

func (el *elem) wantUnary(op string, x dval) dval {
	w := el.fmt()
	switch op {
	case "Sqrt":
		return w.wantSqrt(x)
	case "Exp":
		return w.wantExp(x)
	case "Log":
		return w.wantLog(x, false)
	case "Log10":
		return w.wantLog(x, true)
	case "Logb":
		return w.wantLogb(x)
	case "NextUp":
		return w.wantNextUp(x)
	case "NextDown":
		return w.wantNextDown(x)
	case "Expm1":
		return w.wantExpm1(x, 0)
	case "Exp2":
		return w.wantExpBase(x, 2)
	case "Exp2m1":
		return w.wantExpm1(x, 2)
	case "Exp10":
		return w.wantExpBase(x, 10)
	case "Exp10m1":
		return w.wantExpm1(x, 10)
	case "Log2":
		return w.wantLog2(x)
	case "Log1p":
		return w.wantLogp1(x, 0)
	case "Log2p1":
		return w.wantLogp1(x, 2)
	case "Log10p1":
		return w.wantLogp1(x, 10)
	case "RSqrt":
		return w.wantRSqrt(x)
	}
	panic(op)
}

func (el *elem) wantBinary(op string, x, y dval) dval {
	w := el.fmt()
	switch op {
	case "Pow":
		return w.wantPow(x, y)
	case "Hypot":
		return w.wantHypot(x, y)
	case "Powr":
		return w.wantPowr(x, y)
	}
	panic(op)
}

func (el *elem) wantCount(op string, x dval, n int) dval {
	w := el.fmt()
	switch op {
	case "Pown":
		return w.wantPown(x, n)
	case "Compound":
		return w.wantCompound(x, n)
	case "Rootn":
		return w.wantRootn(x, n)
	case "Ldexp":
		return w.wantLdexp(x, n)
	}
	panic(op)
}

func (el *elem) checkUnary(t *testing.T, op string, x dval) {
	t.Helper()
	b, ok := el.w.pack(x)
	if !ok {
		t.Fatalf("decimal%s: cannot pack %v", el.w.name, x)
	}
	check(t, el.w, fmt.Sprintf("%s(%v)", op, x), el.unary[op](b), el.wantUnary(op, x))
}

func (el *elem) checkCount(t *testing.T, op string, x dval, n int) {
	t.Helper()
	b, ok := el.w.pack(x)
	if !ok {
		t.Fatalf("decimal%s: cannot pack %v", el.w.name, x)
	}
	check(t, el.w, fmt.Sprintf("%s(%v, %d)", op, x, n), el.count[op](b, n), el.wantCount(op, x, n))
}

func (el *elem) checkPow(t *testing.T, x, y dval) {
	t.Helper()
	bx, ok1 := el.w.pack(x)
	by, ok2 := el.w.pack(y)
	if !ok1 || !ok2 {
		t.Fatalf("decimal%s: cannot pack %v, %v", el.w.name, x, y)
	}
	check(t, el.w, fmt.Sprintf("Pow(%v, %v)", x, y), el.pow(bx, by), el.fmt().wantPow(x, y))
}

func (el *elem) checkBinary(t *testing.T, op string, x, y dval) {
	t.Helper()
	bx, ok1 := el.w.pack(x)
	by, ok2 := el.w.pack(y)
	if !ok1 || !ok2 {
		t.Fatalf("decimal%s: cannot pack %v, %v", el.w.name, x, y)
	}
	check(t, el.w, fmt.Sprintf("%s(%v, %v)", op, x, y), el.binary[op](bx, by), el.wantBinary(op, x, y))
}

// A gen draws operands.
type gen struct {
	*rand.Rand
	w *dwidth
}

// coeff returns a coefficient of 1 to digits digits; one in four ends in
// zeros.
func (g gen) coeff(digits int) *big.Int {
	d := 1 + g.IntN(digits)
	c := new(big.Int)
	for i := 0; i < d; i++ {
		c.Mul(c, big.NewInt(10)).Add(c, big.NewInt(int64(g.IntN(10))))
	}
	if c.Sign() == 0 {
		c.SetInt64(1)
	}
	if z := d - len(c.String()); g.IntN(4) == 0 && z < digits-d {
		c.Mul(c, pow10(g.IntN(digits-d-z)+1))
	}
	if c.Cmp(pow10(digits)) >= 0 {
		c.Quo(c, pow10(len(c.String())-digits))
	}
	return c
}

// val returns a value with an exponent in [lo, hi], limited to the
// format's.
func (g gen) val(lo, hi int, neg bool) dval {
	lo, hi = max(lo, g.w.minExp), min(hi, g.w.maxExp)
	return dval{neg: neg, coeff: g.coeff(g.w.prec), exp: lo + g.IntN(hi-lo+1)}
}

// mag returns a value of about 10^m: a coefficient of full or short
// length placed so.
func (g gen) mag(m int, neg bool) dval {
	c := g.coeff(g.w.prec)
	return dval{neg: neg, coeff: c, exp: min(max(m-len(c.String())+1, g.w.minExp), g.w.maxExp)}
}

// nearOne returns 1 ± a value of about 10^-k.
func (g gen) nearOne(k int) dval {
	k = min(k, g.w.prec-1)
	c := pow10(k)
	d := big.NewInt(int64(1 + g.IntN(9)))
	if g.IntN(2) == 0 {
		c.Add(c, d)
	} else {
		c.Sub(c, d)
	}
	return dval{coeff: c, exp: -k}
}

func TestElementaryAgainstBig(t *testing.T) {
	for _, el := range elems() {
		t.Run(el.w.name, func(t *testing.T) {
			g := gen{rand.New(rand.NewPCG(1, uint64(el.w.prec))), el.w}
			n := caseCount()
			p := el.w.prec
			for i := 0; i < n && !t.Failed(); i++ {
				// Square roots: any magnitude, and squares.
				el.checkUnary(t, "Sqrt", g.val(el.w.minExp, el.w.maxExp, false))
				s := g.coeff(p / 2)
				el.checkUnary(t, "Sqrt", dval{coeff: s.Mul(s, s), exp: g.IntN(41) - 20})
				el.checkUnary(t, "Sqrt", g.nearOne(1+g.IntN(p)))

				// Exponentials: arguments from tiny to the edge of
				// the range, which is at about ±2.3 × the exponents.
				el.checkUnary(t, "Exp", g.mag(g.IntN(8)-4, g.IntN(2) == 0))
				el.checkUnary(t, "Exp", g.mag(-g.IntN(3*p), g.IntN(2) == 0))
				if i%8 == 0 {
					el.checkUnary(t, "Exp", g.val(el.w.minExp, el.w.minExp+3*p, g.IntN(2) == 0))
				}

				// Logarithms: any magnitude, near 1, and powers of ten.
				for _, op := range []string{"Log", "Log10"} {
					el.checkUnary(t, op, g.val(el.w.minExp, el.w.maxExp, false))
					el.checkUnary(t, op, g.mag(g.IntN(7)-3, false))
					el.checkUnary(t, op, g.nearOne(1+g.IntN(p)))
				}
				el.checkUnary(t, "Log10", dval{coeff: pow10(g.IntN(p)), exp: g.IntN(601) - 300})

				// Integer powers: small bases exactly, rates, and
				// bases near 1 to large powers.
				el.checkCount(t, "Pown", dval{neg: g.IntN(2) == 0, coeff: g.coeff(3), exp: g.IntN(9) - 6}, g.IntN(41)-20)
				el.checkCount(t, "Pown", g.mag(g.IntN(5)-2, g.IntN(2) == 0), g.IntN(801)-400)
				el.checkCount(t, "Pown", g.nearOne(1+g.IntN(p)), g.IntN(200001)-100000)
				el.checkCount(t, "Pown", g.val(el.w.minExp, el.w.maxExp, false), g.IntN(7)-3)
				el.checkCount(t, "Pown", g.nearOne(1+g.IntN(p)), g.IntN(7)-3)

				// Compound interest: rates, tiny rates, losses, and
				// short sums that are exact.
				el.checkCount(t, "Compound", g.mag(-1-g.IntN(4), g.IntN(4) == 0), g.IntN(1201)-600)
				el.checkCount(t, "Compound", g.mag(-g.IntN(el.w.maxExp), g.IntN(2) == 0), g.IntN(100001)-50000)
				el.checkCount(t, "Compound", dval{neg: g.IntN(3) == 0, coeff: g.coeff(2), exp: -2}, g.IntN(31)-15)
				el.checkCount(t, "Compound", g.mag(g.IntN(60), false), g.IntN(9)-4)
				el.checkCount(t, "Compound", dval{neg: g.IntN(2) == 0, coeff: big.NewInt(int64(1 + g.IntN(9))), exp: -(1 + g.IntN(2*p))}, g.IntN(7)-3)

				// Roots: any magnitude, and exact powers.
				el.checkCount(t, "Rootn", g.val(el.w.minExp, el.w.maxExp, false), 1+g.IntN(40))
				el.checkCount(t, "Rootn", g.mag(g.IntN(9)-4, g.IntN(2) == 0), g.IntN(41)-20)
				k := 2 + g.IntN(4)
				u := g.coeff(p / k)
				el.checkCount(t, "Rootn", dval{neg: g.IntN(2) == 0, coeff: u.Exp(u, big.NewInt(int64(k)), nil), exp: k * (g.IntN(9) - 4)}, k*(1-2*g.IntN(2)))

				// Powers: a real exponent, exact roots, and integer
				// exponents written as decimals.
				el.checkPow(t, g.mag(g.IntN(9)-4, false), g.mag(g.IntN(5)-3, g.IntN(2) == 0))
				el.checkPow(t, g.val(el.w.minExp, el.w.maxExp, false), g.mag(-g.IntN(5), g.IntN(2) == 0))
				el.checkPow(t, g.nearOne(1+g.IntN(p)), g.mag(g.IntN(2*p), g.IntN(2) == 0))
				sq := g.coeff(p / 2)
				el.checkPow(t, dval{coeff: sq.Mul(sq, sq), exp: 2 * (g.IntN(9) - 4)}, dval{neg: g.IntN(2) == 0, coeff: big.NewInt(int64(5 * (1 + 2*g.IntN(3)))), exp: -1})
				el.checkPow(t, dval{neg: g.IntN(2) == 0, coeff: g.coeff(3), exp: g.IntN(5) - 3}, dval{neg: g.IntN(2) == 0, coeff: big.NewInt(int64(g.IntN(30)) * 10), exp: -1})
				el.checkPow(t, dval{coeff: pow10(g.IntN(4)), exp: g.IntN(41) - 20}, g.mag(g.IntN(3)-1, g.IntN(2) == 0))

				// The operations on the representation.
				x := g.val(el.w.minExp, el.w.maxExp, g.IntN(2) == 0)
				el.checkUnary(t, "Logb", x)
				el.checkUnary(t, "NextUp", x)
				el.checkUnary(t, "NextDown", x)
				el.checkCount(t, "Ldexp", x, g.IntN(4*el.w.maxExp)-2*el.w.maxExp)
				el.checkCount(t, "Ldexp", g.mag(g.IntN(21)-10, g.IntN(2) == 0), g.IntN(41)-20)

				el.exponentialCases(t, g, i)
			}
		})
	}
}

// exponentialCases checks the operations of IEEE 754-2019 clause 9.2
// that follow Exp and Log: ordinary arguments, the tiny ones where the
// "m1" and "p1" forms are wanted, the ends of the range, and the exact
// results.
func (el *elem) exponentialCases(t *testing.T, g gen, i int) {
	t.Helper()
	p := el.w.prec
	sign := func() bool { return g.IntN(2) == 0 }
	// pow2 returns 2^k as a decimal of at most p digits, if there is one.
	pow2 := func(k int) (dval, bool) {
		if k >= 0 {
			c := new(big.Int).Lsh(big.NewInt(1), uint(k))
			return dval{coeff: c}, len(c.String()) <= p
		}
		c := new(big.Int).Exp(big.NewInt(5), big.NewInt(int64(-k)), nil)
		return dval{coeff: c, exp: k}, len(c.String()) <= p
	}
	minus1 := func(v dval) dval { // v - 1, for v a power of 2 or 10
		r := ratOf(v)
		r.Sub(r, big.NewRat(1, 1))
		e := min(v.exp, 0)
		c := new(big.Int).Mul(r.Num(), pow10(-e))
		c.Quo(c, r.Denom())
		return dval{neg: c.Sign() < 0, coeff: c.Abs(c), exp: e}
	}

	for _, op := range []string{"Expm1", "Exp2m1", "Exp10m1", "Exp2", "Exp10"} {
		el.checkUnary(t, op, g.mag(g.IntN(8)-4, sign()))
		el.checkUnary(t, op, g.mag(-g.IntN(3*p), sign()))
		el.checkUnary(t, op, dval{neg: sign(), coeff: big.NewInt(int64(1 + g.IntN(130)))})
		if i%8 == 0 {
			el.checkUnary(t, op, g.val(el.w.minExp, el.w.minExp+3*p, sign()))
			el.checkUnary(t, op, g.mag(3+g.IntN(3), sign())) // the ends of the range
		}
	}
	// Integers written with a point, and halves.
	el.checkUnary(t, "Exp2", dval{neg: sign(), coeff: big.NewInt(int64(10 * (1 + g.IntN(60)))), exp: -1})
	el.checkUnary(t, "Exp10", dval{neg: sign(), coeff: big.NewInt(int64(5 * (1 + g.IntN(60)))), exp: -1})
	el.checkUnary(t, "Exp2m1", dval{neg: true, coeff: big.NewInt(int64(40 + g.IntN(20)))})

	for _, op := range []string{"Log2", "Log1p", "Log2p1", "Log10p1"} {
		el.checkUnary(t, op, g.val(el.w.minExp, el.w.maxExp, false))
		el.checkUnary(t, op, g.mag(g.IntN(7)-3, false))
		el.checkUnary(t, op, g.nearOne(1+g.IntN(p)))
	}
	for _, op := range []string{"Log1p", "Log2p1", "Log10p1"} {
		el.checkUnary(t, op, g.mag(-g.IntN(3*p), sign()))
		el.checkUnary(t, op, g.mag(-1-g.IntN(3), true))
		k := 1 + g.IntN(p-1) // just above -1
		c := pow10(k)
		el.checkUnary(t, op, dval{neg: true, coeff: c.Sub(c, big.NewInt(int64(1+g.IntN(9)))), exp: -k})
		if i%8 == 0 {
			el.checkUnary(t, op, g.val(el.w.minExp, el.w.minExp+3*p, sign()))
		}
	}
	if v, ok := pow2(g.IntN(240) - 120); ok {
		el.checkUnary(t, "Log2", v)
		v.exp, v.coeff = v.exp-2, new(big.Int).Mul(v.coeff, big.NewInt(100))
		if len(v.coeff.String()) <= p {
			el.checkUnary(t, "Log2", v) // with trailing zeros
		}
	}
	if v, ok := pow2(g.IntN(240) - 120); ok {
		if x := minus1(v); len(x.coeff.String()) <= p {
			el.checkUnary(t, "Log2p1", x)
		}
	}
	if k := g.IntN(2*p+1) - p; k != 0 {
		el.checkUnary(t, "Log10p1", minus1(dval{coeff: big.NewInt(1), exp: k}))
	}

	el.checkUnary(t, "RSqrt", g.val(el.w.minExp, el.w.maxExp, false))
	el.checkUnary(t, "RSqrt", g.mag(g.IntN(9)-4, false))
	el.checkUnary(t, "RSqrt", g.nearOne(1+g.IntN(p)))
	s := g.coeff(p / 2)
	el.checkUnary(t, "RSqrt", dval{coeff: s.Mul(s, s), exp: g.IntN(41) - 20})
	if v, ok := pow2(2 * (g.IntN(80) - 40)); ok {
		v.exp += 2 * (g.IntN(9) - 4)
		el.checkUnary(t, "RSqrt", v)
	}

	// Hypot: near magnitudes, far ones, and Pythagorean triples scaled.
	el.checkBinary(t, "Hypot", g.mag(g.IntN(9)-4, sign()), g.mag(g.IntN(9)-4, sign()))
	el.checkBinary(t, "Hypot", g.val(el.w.minExp, el.w.maxExp, sign()), g.val(el.w.minExp, el.w.maxExp, sign()))
	m := g.IntN(60)
	el.checkBinary(t, "Hypot", g.mag(m, sign()), g.mag(m-30-g.IntN(30), sign()))
	if i%8 == 0 {
		el.checkBinary(t, "Hypot", g.mag(el.w.maxExp+p-1-g.IntN(3), false), g.mag(el.w.maxExp+p-1-g.IntN(3), false))
		el.checkBinary(t, "Hypot", g.mag(el.w.minExp+g.IntN(p), false), g.mag(el.w.minExp+g.IntN(p), false))
	}
	{
		a, b := int64(2+g.IntN(1000)), int64(1+g.IntN(1000))
		if a <= b {
			a, b = b+1, a
		}
		k := g.coeff(max(p-8, 1))
		x := new(big.Int).Mul(k, big.NewInt(a*a-b*b))
		y := new(big.Int).Mul(k, big.NewInt(2*a*b))
		if len(x.String()) <= p && len(y.String()) <= p {
			ex := g.IntN(21) - 10
			// Write one leg with trailing zeros at a lesser exponent.
			z := g.IntN(3)
			if len(y.String())+z <= p {
				y.Mul(y, pow10(z))
			}
			el.checkBinary(t, "Hypot", dval{neg: sign(), coeff: x, exp: ex}, dval{neg: sign(), coeff: y, exp: ex - z})
		}
	}

	// Powr: as Pow for a positive x, and the cases where it is not.
	el.checkBinary(t, "Powr", g.mag(g.IntN(9)-4, false), g.mag(g.IntN(5)-3, sign()))
	el.checkBinary(t, "Powr", g.val(el.w.minExp, el.w.maxExp, false), g.mag(-g.IntN(5), sign()))
	el.checkBinary(t, "Powr", g.nearOne(1+g.IntN(p)), g.mag(g.IntN(2*p), sign()))
	el.checkBinary(t, "Powr", dval{coeff: g.coeff(3), exp: g.IntN(5) - 3}, dval{neg: sign(), coeff: big.NewInt(int64(g.IntN(30))), exp: -1})
	el.checkBinary(t, "Powr", g.mag(g.IntN(9)-4, true), g.mag(g.IntN(5)-3, sign()))
}

// TestElementarySpecial checks the special cases the documentation lists
// and the edges of the formats, against the same reference.
func TestElementarySpecial(t *testing.T) {
	for _, el := range elems() {
		w := el.w
		p := w.prec
		one := big.NewInt(1)
		nines := new(big.Int).Sub(pow10(p), one)
		vals := []dval{
			nanVal(), inf(false), inf(true),
			zero(false, 0), zero(true, 0), zero(false, 5), zero(true, -7), zero(false, w.minExp), zero(false, w.maxExp),
			{coeff: one}, {neg: true, coeff: one}, {coeff: big.NewInt(100), exp: -2}, {neg: true, coeff: big.NewInt(10), exp: -1},
			{coeff: big.NewInt(2)}, {neg: true, coeff: big.NewInt(2)}, {coeff: big.NewInt(3)}, {neg: true, coeff: big.NewInt(3)},
			{coeff: big.NewInt(4)}, {coeff: big.NewInt(5), exp: -1}, {neg: true, coeff: big.NewInt(5), exp: -1},
			{coeff: big.NewInt(25), exp: -2}, {coeff: big.NewInt(15), exp: -1}, {neg: true, coeff: big.NewInt(15), exp: -1},
			{coeff: one, exp: 30}, {neg: true, coeff: big.NewInt(3), exp: 30}, {coeff: big.NewInt(3333), exp: -4},
			// The values above are also the exponents Pow is given.
			{coeff: big.NewInt(10)}, {coeff: one, exp: 1}, {coeff: one, exp: -1}, {coeff: one, exp: 3}, {coeff: big.NewInt(1000)},
			{coeff: big.NewInt(1024)}, {coeff: big.NewInt(625), exp: -4}, {coeff: big.NewInt(27)}, {neg: true, coeff: big.NewInt(27)},
			{coeff: big.NewInt(7)}, {coeff: big.NewInt(20)}, {coeff: big.NewInt(21)}, {coeff: big.NewInt(1000000)},
			{coeff: one, exp: w.minExp}, {neg: true, coeff: one, exp: w.minExp}, {coeff: big.NewInt(2), exp: w.minExp},
			{coeff: nines, exp: w.maxExp}, {neg: true, coeff: nines, exp: w.maxExp},
			{coeff: pow10(p - 1), exp: w.minExp}, {coeff: nines, exp: w.minExp}, {coeff: pow10(p - 1), exp: w.maxExp},
			{coeff: pow10(p - 1), exp: -(p - 1)}, {neg: true, coeff: pow10(p - 1), exp: -(p - 1)},
			{coeff: nines, exp: -p}, {coeff: new(big.Int).Add(pow10(p-1), one), exp: -(p - 1)},
			{coeff: one, exp: w.maxExp},
			{coeff: one, exp: -(p + 3)}, {neg: true, coeff: one, exp: -(p + 3)}, {coeff: one, exp: -300}, {neg: true, coeff: one, exp: -300},
			{coeff: big.NewInt(1023)}, {coeff: big.NewInt(3), exp: 40}, {coeff: big.NewInt(99999), exp: -5},
		}
		const powYs = 26
		counts := []int{0, 1, -1, 2, -2, 3, -3, 4, 10, -10, 12, 55, -55, 127, 128, -128, 1000, -1000, 1 << 30, -(1 << 30)}
		if strconv.IntSize == 64 {
			// Counts beyond a 32-bit int, made at run time so that the
			// file compiles where int is 32 bits.
			for _, c := range []int64{1 << 40, -(1 << 40), 1<<62 + 1, -(1<<62 + 1)} {
				counts = append(counts, int(c))
			}
		}
		for _, x := range vals {
			if _, ok := w.pack(x); !ok {
				t.Fatalf("decimal%s: cannot pack %v", w.name, x)
			}
			for op := range el.unary {
				el.checkUnary(t, op, x)
			}
			for op := range el.count {
				for _, n := range counts {
					if op == "Ldexp" && (n >= 1<<30 || n <= -(1<<30)) {
						continue // the reference adds the count to an exponent
					}
					if (n >= 1<<30 || n <= -(1<<30)) && x.kind == bid.KindFinite && x.exp != 0 {
						continue // the reference multiplies the exponent by the count
					}
					el.checkCount(t, op, x, n)
				}
			}
			for _, y := range vals[:powYs] {
				for op := range el.binary {
					el.checkBinary(t, op, x, y)
				}
			}
		}
	}
}

// TestElementaryExamples checks results written out by hand, quantum
// included, so that the reference's own rules are checked too.
func TestElementaryExamples(t *testing.T) {
	type ex struct{ op, x, arg, want string }
	examples := []ex{
		{"Sqrt", "2.25", "", "1.5"}, {"Sqrt", "4.00", "", "2.0"}, {"Sqrt", "4", "", "2"}, {"Sqrt", "1E+2", "", "1E+1"},
		{"Sqrt", "0.0625", "", "0.25"}, {"Sqrt", "100", "", "10"}, {"Sqrt", "1.0", "", "1.0"}, {"Sqrt", "0.00", "", "0.0"},
		{"Exp", "0", "", "1"}, {"Exp", "0.00", "", "1"}, {"Log", "1", "", "0"}, {"Log", "1.000", "", "0"},
		{"Log10", "1000", "", "3"}, {"Log10", "0.001", "", "-3"}, {"Log10", "1E+10", "", "10"}, {"Log10", "1", "", "0"},
		{"Pown", "1.5", "2", "2.25"}, {"Pown", "2", "-2", "0.25"}, {"Pown", "10", "3", "1000"}, {"Pown", "1.0", "2", "1.00"},
		{"Pown", "2", "10", "1024"}, {"Pown", "-2", "3", "-8"}, {"Pown", "0.5", "-3", "8"}, {"Pown", "5", "-1", "0.2"},
		{"Pown", "1E+1", "2", "1E+2"}, {"Pown", "4", "-1", "0.25"}, {"Pown", "1.10", "2", "1.2100"},
		{"Pow", "2.25", "0.5", "1.5"}, {"Pow", "4", "1.5", "8"}, {"Pow", "100", "0.5", "10"}, {"Pow", "0.25", "-0.5", "2"},
		{"Pow", "32", "0.2", "2"}, {"Pow", "1E+2", "0.5", "1E+1"}, {"Pow", "1.0", "3", "1.000"}, {"Pow", "10", "2.0", "100"},
		{"Pow", "1.5", "2", "2.25"}, {"Pow", "0.001", "-0.5", "31.62277660168379331998893544432719"},
		{"Pow", "0.00", "2", "0.0000"}, {"Pow", "-0.0", "3", "-0.000"}, {"Pow", "0E+3", "0.5", "0E+1"}, {"Pow", "0.000", "2.5", "0E-8"},
		{"Pow", "0E+2", "1.5", "0E+3"}, {"Pown", "0.00", "2", "0.0000"}, {"Pown", "-0.0", "3", "-0.000"}, {"Pown", "0E+3", "2", "0E+6"},
		{"Compound", "0.05", "2", "1.1025"}, {"Compound", "-0.5", "2", "0.25"}, {"Compound", "1", "10", "1024"},
		{"Compound", "0.25", "-1", "0.8"}, {"Compound", "3", "-2", "0.0625"}, {"Compound", "0.05", "1", "1.05"},
		{"Compound", "0.00", "2", "1.0000"}, {"Compound", "-0.0", "3", "1.000"}, {"Compound", "0", "5", "1"},
		{"Compound", "0E+3", "2", "1"}, {"Compound", "0.00", "-2", "1"}, {"Compound", "0.00", "0", "1"},
		{"Compound", "-1.000", "2", "0.000000"}, {"Compound", "-1.0", "3", "0E-3"}, {"Compound", "-1", "5", "0"},
		{"Rootn", "27", "3", "3"}, {"Rootn", "-27", "3", "-3"}, {"Rootn", "1E+6", "3", "1E+2"}, {"Rootn", "0.001", "3", "0.1"},
		{"Rootn", "4", "-2", "0.5"}, {"Rootn", "16", "4", "2"}, {"Rootn", "2", "1", "2"}, {"Rootn", "1000000", "3", "100"},
		{"Ldexp", "1.50", "2", "150"}, {"Ldexp", "150", "-2", "1.50"}, {"Ldexp", "0", "5", "0E+5"},
		{"Logb", "250", "", "2"}, {"Logb", "0.025", "", "-2"}, {"Logb", "1", "", "0"}, {"Logb", "9.99", "", "0"},
		{"Expm1", "0", "", "0"}, {"Expm1", "-0.00", "", "-0"},
		{"Exp2", "10", "", "1024"}, {"Exp2", "-2", "", "0.25"}, {"Exp2", "3.0", "", "8"}, {"Exp2", "0.0", "", "1"},
		{"Exp2m1", "10", "", "1023"}, {"Exp2m1", "-1", "", "-0.5"}, {"Exp2m1", "-3", "", "-0.875"}, {"Exp2m1", "-0", "", "-0"},
		{"Exp10", "3", "", "1000"}, {"Exp10", "-2", "", "0.01"}, {"Exp10", "2.0", "", "100"}, {"Exp10", "0.5", "", "3.162277660168379331998893544432719"},
		{"Exp10m1", "2", "", "99"}, {"Exp10m1", "-2", "", "-0.99"}, {"Exp10m1", "1E+1", "", "9999999999"},
		{"Log2", "1024", "", "10"}, {"Log2", "0.125", "", "-3"}, {"Log2", "1.00", "", "0"}, {"Log2", "8.000", "", "3"},
		{"Log1p", "0", "", "0"}, {"Log1p", "-0.00", "", "-0"},
		{"Log2p1", "7", "", "3"}, {"Log2p1", "-0.5", "", "-1"}, {"Log2p1", "-0.875", "", "-3"}, {"Log2p1", "1.0", "", "1"},
		{"Log10p1", "99", "", "2"}, {"Log10p1", "-0.9", "", "-1"}, {"Log10p1", "9.0", "", "1"}, {"Log10p1", "-0.999", "", "-3"},
		{"RSqrt", "0.25", "", "2"}, {"RSqrt", "400", "", "0.05"}, {"RSqrt", "4", "", "0.5"}, {"RSqrt", "0.0001", "", "1E+2"},
		{"RSqrt", "1.00", "", "1"}, {"RSqrt", "2", "", "0.7071067811865475244008443621048490"},
		{"Hypot", "3", "4.0", "5.0"}, {"Hypot", "0.3", "0.4", "0.5"}, {"Hypot", "5", "-12", "13"}, {"Hypot", "0", "-7", "7"},
		{"Hypot", "0.00", "5", "5.00"}, {"Hypot", "-0", "0", "0"}, {"Hypot", "3E+2", "4E+2", "5E+2"}, {"Hypot", "1", "1", "1.414213562373095048801688724209698"},
		{"Powr", "4", "0.5", "2"}, {"Powr", "2", "10", "1024"}, {"Powr", "0.00", "2", "0.0000"}, {"Powr", "1.5", "2", "2.25"},
	}
	for _, el := range elems() {
		for _, e := range examples {
			if el.w.prec < 34 && len(e.want) > 20 {
				continue
			}
			x := parseDval(t, e.x)
			b, _ := el.w.pack(x)
			var got bid.Uint128
			var what string
			switch {
			case el.binary[e.op] != nil:
				y := parseDval(t, e.arg)
				by, _ := el.w.pack(y)
				got, what = el.binary[e.op](b, by), fmt.Sprintf("%s(%s, %s)", e.op, e.x, e.arg)
			case e.arg != "":
				var n int
				fmt.Sscanf(e.arg, "%d", &n)
				got, what = el.count[e.op](b, n), fmt.Sprintf("%s(%s, %d)", e.op, e.x, n)
			default:
				got, what = el.unary[e.op](b), fmt.Sprintf("%s(%s)", e.op, e.x)
			}
			check(t, el.w, what, got, parseDval(t, e.want))
		}
	}
}

// TestElementarySignaling checks that a signaling NaN is an invalid
// operand even of the functions that pass a quiet NaN over, and that a
// NaN result carries the operand's payload.
func TestElementarySignaling(t *testing.T) {
	p := decimal128(42)
	s, q := decimal.SignalingNaNWithPayload(p), decimal.NaNWithPayload(p)
	one := decimal128(1)
	for name, got := range map[string]decimal128{
		"Pown(sNaN, 0)": decimal.Pown(s, 0), "Compound(sNaN, 0)": decimal.Compound(s, 0),
		"Pow(sNaN, 0)": decimal.Pow(s, 0), "Pow(1, sNaN)": decimal.Pow(one, s),
		"Sqrt(sNaN)": decimal.Sqrt(s), "Exp(NaN)": decimal.Exp(q), "Pow(NaN, 2)": decimal.Pow(q, 2),
		"Ldexp(sNaN, 3)": decimal.Ldexp(s, 3), "Rootn(NaN, 0)": decimal.Rootn(q, 0),
		"Expm1(sNaN)": decimal.Expm1(s), "Exp2(NaN)": decimal.Exp2(q), "Log2p1(sNaN)": decimal.Log2p1(s),
		"RSqrt(NaN)": decimal.RSqrt(q), "Hypot(sNaN, Inf)": decimal.Hypot(s, decimal.Inf[decimal128](1)),
		"Hypot(Inf, sNaN)": decimal.Hypot(decimal.Inf[decimal128](-1), s), "Hypot(NaN, 2)": decimal.Hypot(q, 2),
		"Powr(1, NaN)": decimal.Powr(one, q), "Powr(sNaN, 0)": decimal.Powr(s, 0),
	} {
		if !decimal.IsNaN(got) || decimal.Payload(got) != p {
			t.Errorf("%s = %v with payload %v, want a NaN with payload 42", name, got, decimal.Payload(got))
		}
		if hi, _ := decimal.BID128bits(got); bid.IsSignaling128(bid.Uint128{Hi: hi}) {
			t.Errorf("%s is a signaling NaN", name)
		}
	}
	for name, got := range map[string]decimal128{
		"Pown(NaN, 0)": decimal.Pown(q, 0), "Compound(NaN, 0)": decimal.Compound(q, 0),
		"Pow(NaN, 0)": decimal.Pow(q, 0), "Pow(1, NaN)": decimal.Pow(one, q),
	} {
		if got != 1 {
			t.Errorf("%s = %v, want 1", name, got)
		}
	}
	for name, got := range map[string]decimal128{
		"Hypot(Inf, NaN)": decimal.Hypot(decimal.Inf[decimal128](1), q), "Hypot(NaN, -Inf)": decimal.Hypot(q, decimal.Inf[decimal128](-1)),
	} {
		if !decimal.IsInf(got, 1) {
			t.Errorf("%s = %v, want +Inf", name, got)
		}
	}
}

// allocOperands returns values of D across its range: zero and one, values
// beside one, amounts, quotients with every digit, and the extremes of the
// exponent, where the powers of ten that scale a value are longest.
func allocOperands[D decimal.Decimal](maxExp int) []D {
	xs := []D{0, 1, 2, 10, 0.5, 2.25, 0.0001, 1234.56, 1.0000001, 0.9999999, D(1) / 3, D(22) / 7, D(1) / 12, 1e30}
	for _, k := range []int{maxExp / 4, maxExp / 2, maxExp - 40, maxExp} {
		xs = append(xs, decimal.Ldexp(D(22)/7, k), decimal.Ldexp(D(22)/7, -k), decimal.Ldexp(D(1), -k))
	}
	return xs
}

// allocs checks that every function, at one width, allocates nothing on
// any of the operands.
func allocs[D decimal.Decimal](t *testing.T, maxExp int) {
	var sink D
	check := func(format string, f func(), args ...any) {
		t.Helper()
		if n := testing.AllocsPerRun(5, f); n != 0 {
			t.Errorf("%T "+format+": %v allocations, want 0", append([]any{sink}, append(args, n)...)...)
		}
	}
	xs := allocOperands[D](maxExp)
	counts := []int{-2000000, -360, -5, -1, 2, 3, 5, 360, 2000000}
	roots := []int{-12, -2, 2, 3, 12, 1001}
	powers := []D{0.5, D(1) / 12, -2.75, 100.5, 1e-10, 33}
	rates := []D{0.05, D(5) / 1200, -0.5, -0.9999999, 1e-30, 2.5, 1e30, decimal.Ldexp(D(3), 40)}
	for _, x := range xs {
		check("Sqrt(%v)", func() { sink = decimal.Sqrt(x) }, x)
		check("Exp(%v)", func() { sink = decimal.Exp(x) }, x)
		check("Exp(%v)", func() { sink = decimal.Exp(-x) }, -x)
		check("Log(%v)", func() { sink = decimal.Log(x) }, x)
		check("Log10(%v)", func() { sink = decimal.Log10(x) }, x)
		check("Logb(%v)", func() { sink = decimal.Logb(x) }, x)
		check("Ldexp(%v, 3)", func() { sink = decimal.Ldexp(x, 3) }, x)
		check("Nextafter(%v, +Inf)", func() { sink = decimal.Nextafter(x, decimal.Inf[D](1)) }, x)
		check("Nextafter(%v, -Inf)", func() { sink = decimal.Nextafter(x, decimal.Inf[D](-1)) }, x)
		check("Nextafter(%v, 1)", func() { sink = decimal.Nextafter(x, 1) }, x)
		check("Ilogb(%v)", func() { sink = D(decimal.Ilogb(x)) }, x)
		for _, s := range []D{x, -x} {
			check("Expm1(%v)", func() { sink = decimal.Expm1(s) }, s)
			check("Exp2(%v)", func() { sink = decimal.Exp2(s) }, s)
			check("Exp2m1(%v)", func() { sink = decimal.Exp2m1(s) }, s)
			check("Exp10(%v)", func() { sink = decimal.Exp10(s) }, s)
			check("Exp10m1(%v)", func() { sink = decimal.Exp10m1(s) }, s)
			check("Log1p(%v)", func() { sink = decimal.Log1p(s) }, s)
			check("Log2p1(%v)", func() { sink = decimal.Log2p1(s) }, s)
			check("Log10p1(%v)", func() { sink = decimal.Log10p1(s) }, s)
		}
		check("Log2(%v)", func() { sink = decimal.Log2(x) }, x)
		check("RSqrt(%v)", func() { sink = decimal.RSqrt(x) }, x)
		for _, y := range xs {
			check("Hypot(%v, %v)", func() { sink = decimal.Hypot(x, y) }, x, y)
		}
		for _, n := range counts {
			check("Pown(%v, %d)", func() { sink = decimal.Pown(x, n) }, x, n)
			check("Pown(%v, %d)", func() { sink = decimal.Pown(-x, n) }, -x, n)
		}
		for _, n := range roots {
			check("Rootn(%v, %d)", func() { sink = decimal.Rootn(x, n) }, x, n)
		}
		for _, y := range powers {
			check("Pow(%v, %v)", func() { sink = decimal.Pow(x, y) }, x, y)
			check("Powr(%v, %v)", func() { sink = decimal.Powr(x, y) }, x, y)
		}
	}
	for _, r := range rates {
		for _, n := range counts {
			check("Compound(%v, %d)", func() { sink = decimal.Compound(r, n) }, r, n)
		}
	}
}

// TestElementaryAllocs checks that the functions do not allocate. An
// evaluation takes its words from an array on the stack that is large
// enough for the first attempt and for a second at twice the precision;
// only a result that needs a third, which none of these does, goes to
// the heap.
func TestElementaryAllocs(t *testing.T) {
	allocs[decimal64](t, bid.MaxExp64)
	allocs[decimal128](t, bid.MaxExp128)
}

// TestElementaryFar checks powers whose value is far beyond the range of
// either format: millions of digits. They are infinite or zero, and are
// found to be so without the digits being computed. (They used to reach
// the digits with an exponent estimated too coarsely for a number that
// long, and the rounding loop then gave up with a panic.)
func TestElementaryFar(t *testing.T) {
	far[decimal64](t)
	far[decimal128](t)
}

func far[D decimal.Decimal](t *testing.T) {
	inf := D(1) / D(0)
	check := func(name string, got, want D) {
		t.Helper()
		if got != want || decimal.Signbit(got) != decimal.Signbit(want) {
			t.Errorf("%T %s = %v, want %v", got, name, got, want)
		}
	}
	for _, x := range []D{1000.5, 12345.5, 3e300, D(22) / 7 * 1e200} {
		for _, n := range []int{400000, 1000000, 1048576} {
			check(fmt.Sprintf("Pown(%v, %d)", x, n), decimal.Pown(x, n), inf)
			check(fmt.Sprintf("Pown(%v, %d)", x, -n), decimal.Pown(x, -n), 0)
			check(fmt.Sprintf("Pown(%v, %d)", -x, n), decimal.Pown(-x, n), inf)
			check(fmt.Sprintf("Pown(%v, %d)", -x, n+1), decimal.Pown(-x, n+1), -inf)
			check(fmt.Sprintf("Pown(1/%v, %d)", x, n), decimal.Pown(1/x, n), 0)
			check(fmt.Sprintf("Pown(1/%v, %d)", x, -n), decimal.Pown(1/x, -n), inf)
			check(fmt.Sprintf("Compound(%v, %d)", x, n), decimal.Compound(x, n), inf)
			check(fmt.Sprintf("Compound(%v, %d)", x, -n), decimal.Compound(x, -n), 0)
			check(fmt.Sprintf("Pow(%v, %d)", x, n), decimal.Pow(x, D(n)), inf)
			check(fmt.Sprintf("Pow(%v, %d)", x, -n), decimal.Pow(x, D(-n)), 0)
			check(fmt.Sprintf("Pow(%v, %d.5)", x, n), decimal.Pow(x, D(n)+0.5), inf)
		}
	}
	// log10(1 + 10^k) is k and less than 10^-k more, and 10^k - 1 is k
	// nines: both round to a value the rounding loop could not tell them
	// from without about k digits, which takes it a second at k = 6000.
	for _, k := range []int{38, 39, 40, 100, 300, 1000, 6000} {
		x := decimal.Pown(D(10), k)
		if decimal.IsInf(x, 0) {
			continue
		}
		check(fmt.Sprintf("Log10p1(1E+%d)", k), decimal.Log10p1(x), D(k))
		check(fmt.Sprintf("Exp10m1(%d)", k), decimal.Exp10m1(D(k)), x)
	}
}

// nextUp and nextDown are IEEE 754-2019's nextUp and nextDown, which
// Nextafter toward an infinity is.
func nextUp[D decimal.Decimal](x D) D   { return decimal.Nextafter(x, decimal.Inf[D](1)) }
func nextDown[D decimal.Decimal](x D) D { return decimal.Nextafter(x, decimal.Inf[D](-1)) }

// TestNextafter checks Nextafter against math.Nextafter's special cases and
// against nextUp and nextDown, and Ilogb against Logb and math.Ilogb's
// special cases.
func TestNextafter(t *testing.T) {
	text := func(d decimal128) string { return strconv.FormatDecimal(d, 'e', -1, 128) }
	inf := decimal.Inf[decimal128](1)
	nan := decimal.NaN[decimal128]()
	tiny := decimal128(decimal.SmallestNonzeroDecimal128)
	for _, tt := range []struct{ x, y, want decimal128 }{
		{1.0, 1.00, 1.0},
		{1.00, 1.0, 1.00},
		{0, 0, 0},
		{1, 2, nextUp(decimal128(1))},
		{1, -2, nextDown(decimal128(1))},
		{1, inf, nextUp(decimal128(1))},
		{0, 1, tiny},
		{0, -1, -tiny},
		{decimal.MaxDecimal128, inf, inf},
		{inf, 0, decimal.MaxDecimal128},
		{inf, inf, inf},
	} {
		if got := decimal.Nextafter(tt.x, tt.y); text(got) != text(tt.want) {
			t.Errorf("Nextafter(%s, %s) = %s, want %s", text(tt.x), text(tt.y), text(got), text(tt.want))
		}
	}
	var negZero decimal128
	negZero = -negZero
	if got := decimal.Nextafter(0, negZero); text(got) != "0e+00" {
		t.Errorf("Nextafter(0, -0) = %s, want 0, as math.Nextafter(0, -0) is 0", text(got))
	}
	if !decimal.IsNaN(decimal.Nextafter(nan, 1)) || !decimal.IsNaN(decimal.Nextafter(1, nan)) {
		t.Errorf("Nextafter with a NaN operand is not NaN")
	}
	if got := decimal.Nextafter(decimal64(1), 2); got != nextUp(decimal64(1)) {
		t.Errorf("decimal64 Nextafter(1, 2) = %v", got)
	}

	for _, tt := range []struct {
		x    decimal128
		want int
	}{
		{250, 2}, {0.025, -2}, {1, 0}, {9.99, 0}, {-1e100, 100}, {tiny, -6176},
		{0, -1 << 31}, {inf, 1<<31 - 1}, {-inf, 1<<31 - 1}, {nan, 1<<31 - 1},
	} {
		if got := decimal.Ilogb(tt.x); got != tt.want {
			t.Errorf("Ilogb(%v) = %d, want %d", tt.x, got, tt.want)
		}
	}
}

// TestLimits checks the limit constants against the formats.
func TestLimits(t *testing.T) {
	text := func(d decimal128) string { return strconv.FormatDecimal(d, 'e', -1, 128) }
	inf64, inf128 := decimal.Inf[decimal64](1), decimal.Inf[decimal128](1)
	if got := decimal.Nextafter(decimal64(decimal.MaxDecimal64), inf64); got != inf64 {
		t.Errorf("MaxDecimal64 is not the largest decimal64: next is %v", got)
	}
	if got := decimal.Nextafter(inf128, 0); text(got) != text(decimal.MaxDecimal128) {
		t.Errorf("MaxDecimal128 = %s, the largest decimal128 is %s", text(decimal.MaxDecimal128), text(got))
	}
	if got := decimal.Nextafter(decimal64(0), 1); got != decimal.SmallestNonzeroDecimal64 {
		t.Errorf("SmallestNonzeroDecimal64 = %v, the least positive decimal64 is %v", decimal64(decimal.SmallestNonzeroDecimal64), got)
	}
	if got := decimal.Nextafter(decimal128(0), 1); got != decimal.SmallestNonzeroDecimal128 {
		t.Errorf("SmallestNonzeroDecimal128 = %v, the least positive decimal128 is %v", decimal128(decimal.SmallestNonzeroDecimal128), got)
	}
}
