// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal

// The multiple-precision arithmetic of multiprecision.go and the integer
// helpers of elementary.go, for the tests.

type Mpf = mpf

// The tests take their words from the heap: an arena with no store.

func MakeMpf(m []uint64, exp int, neg bool) Mpf { return mpNorm(new(arena), len(m), m, exp, neg) }

func (x mpf) Parts() (m []uint64, exp int, neg bool) { return x.m, x.exp, x.neg }

func MpMul(n int, x, y Mpf) Mpf                      { return mpMul(new(arena), n, x, y) }
func MpAdd(n int, x, y Mpf) Mpf                      { return mpAdd(new(arena), n, x, y) }
func MpSub(n int, x, y Mpf) Mpf                      { return mpSub(new(arena), n, x, y) }
func MpDiv(n int, x, y Mpf) Mpf                      { return mpDiv(new(arena), n, x, y) }
func MpMulWord(n int, x Mpf, w uint64) Mpf           { return mpMulWord(new(arena), n, x, w) }
func MpDivWord(n int, x Mpf, w uint64) Mpf           { return mpDivWord(new(arena), n, x, w) }
func MpSqrt(n int, x Mpf) Mpf                        { return mpSqrt(new(arena), n, x) }
func MpPow10(n int, e int) Mpf                       { return mpPow10(new(arena), n, e) }
func MpLn2(n int) Mpf                                { return mpLn2(new(arena), n) }
func MpLn10(n int) Mpf                               { return mpLn10(new(arena), n) }
func MpLn2Series(n int) Mpf                          { return mpLn2Series(new(arena), n) }
func MpLn10Series(n int) Mpf                         { return mpLn10Series(new(arena), n) }
func MpAtanh2(n int, z Mpf) Mpf                      { return mpAtanh2(new(arena), n, z) }
func MpLn(n int, c u128, e int) Mpf                  { return mpLn(new(arena), n, c, e) }
func MpDec(n int, neg bool, c u128, e int) Mpf       { return mpDec(new(arena), n, neg, c, e) }
func MpScale10(n int, v Mpf, q int) Mpf              { return mpScale10(new(arena), n, v, q) }
func MpDigits(n int, v Mpf, k int) (u128, int, bool) { return mpDigits(new(arena), n, v, k) }

var (
	MpCmpAbs     = mpCmpAbs
	LnTableWords = len(ln2Words)

	DigitsU   = digitsU
	StripU    = stripU
	PowU      = powU
	RootU     = rootU
	DivPow10U = divPow10U
	PowExact  = powExact

	DivPow10Word = divPow10Word
)

// MpExp returns e^t and whether the evaluation gave a value.
func MpExp(n int, t Mpf) (Mpf, bool) {
	v, ev := mpExp(new(arena), n, t)
	return v, ev == evValue
}

// MpPowInt returns b^k and whether the evaluation gave a value.
func MpPowInt(n int, b Mpf, k int64) (Mpf, bool) {
	v, ev := mpPowInt(new(arena), n, b, k)
	return v, ev == evValue
}

// The three-word arithmetic of a first evaluation.

func MulWords3(x, y [3]uint64) [6]uint64 { return mulWords3(&x, &y) }
func SqrWords3(x [3]uint64) [6]uint64    { return sqrWords3(&x) }

func PowWords3(b [3]uint64, bexp int, u uint64) ([3]uint64, int) { return powWords3(&b, bexp, u) }

const MaxPow10Recip = maxPow10Recip

var (
	Pow10Recip   = pow10Recip
	MpPow10Recip = mpPow10Recip
)

// The tables of fixedpointtables.go.
var (
	FixedLn10, FixedLn2         = &fixedLn10, &fixedLn2
	FixedInvLn2, FixedInvLn10   = &fixedInvLn2, &fixedInvLn10
	FixedPow10, FixedPow10Shift = &fixedPow10, &fixedPow10Shift
	ExpTable1, ExpTable2        = &expTable1, &expTable2
	ExpTable3                   = &expTable3
	FixedInvFact, FixedInv      = &fixedInvFact, &fixedInv
	LogScale1, LogTable1        = &logScale1, &logTable1
	LogScale2, LogTable2        = &logScale2, &logTable2
	LogScale3, LogTable3        = &logScale3, &logTable3
	Pow10Words, Pow10Float      = &pow10Words, &pow10Float
)

// The fixed-point products of fixedpoint.go.
func FixedMul(a, b [3]uint64) [3]uint64 { return fixedMul(&a, &b) }
func FixedSqr(a [3]uint64) [3]uint64    { return fixedSqr(&a) }

// The tables of fixedpointtrigtables.go and wideprecisionkernel.go.
var (
	TrigPiOver4, TrigInvPi = &trigPiOver4, &trigInvPi
	TrigSin, TrigVers      = &trigSin, &trigVers
	TrigAtanMid            = &trigAtanMid
	TrigOddInv             = &trigOddInv
	WideLn2, WidePi        = &wideLn2, &widePi
	WideInvPi              = &wideInvPi
)

// TrigDecConstants returns pi/4, pi/2, 3pi/4 and pi as trigDecPiOver4
// and the others hold them: the first 34 digits and whether the rest is
// above a half.
func TrigDecConstants() (c [4]u128, aboveHalf [4]bool) {
	for i, k := range []trigConstant{trigDecPiOver4, trigDecPiOver2, trigDec3PiOver4, trigDecPi} {
		c[i], aboveHalf[i] = k.c, k.aboveHalf
	}
	return c, aboveHalf
}

// The first paths and the wide-precision kernel of the trigonometric and
// hyperbolic functions, for the test that compares them. A TrigResult is
// a result's fields: the rounding of each is decided by them.
type TrigResult struct {
	Neg    bool
	C      u128
	E      int
	Sticky bool
}

func trigResult(r result) TrigResult { return TrigResult{r.neg, r.c, r.e, r.sticky} }

func trigResultOK(r result, ok bool) (TrigResult, bool) { return trigResult(r), ok }

func FixedPointHyperbolic(fn int, neg bool, c u128, q int) (TrigResult, bool) {
	return trigResultOK(fixedPointHyperbolic(wideHyperbolic(fn), neg, c, q))
}

func WideHyperbolicAt(bn, fn int, neg bool, c u128, q int) (TrigResult, bool) {
	return trigResultOK(wideHyperbolicAt(bn, wideHyperbolic(fn), neg, c, q))
}

func FixedPointTrig(fn int, neg bool, c u128, q int) (TrigResult, bool) {
	return trigResultOK(fixedPointTrig(wideTrig(fn), neg, c, q))
}

func WideTrigAt(bn, fn int, neg bool, c u128, q int) (TrigResult, bool) {
	return trigResultOK(wideTrigAt(bn, wideTrig(fn), neg, c, q))
}

func FixedPointTrigPi(fn int, neg bool, n u128, k, a int) (TrigResult, bool) {
	return trigResultOK(fixedPointTrigPi(wideTrigPi(fn), neg, n, k, a))
}

func WideTrigPiAt(bn, fn int, neg bool, n u128, k, a int) (TrigResult, bool) {
	return trigResultOK(wideTrigPiAt(bn, wideTrigPi(fn), neg, n, k, a))
}

func FixedPointAngle(pi, neg, left bool, yc, xc u128, q int) (TrigResult, bool) {
	return trigResultOK(fixedPointAngle(pi, neg, left, yc, xc, q, 0))
}

func FixedPointArcSinCos(acos, pi, neg bool, c u128, q int) (TrigResult, bool) {
	return trigResultOK(fixedPointArcSinCos(acos, pi, neg, c, q))
}

// WideAngleAt takes fn 0 for atan2, 1 for asin and 2 for acos.
func WideAngleAt(bn, fn int, pi, neg, left bool, yc u128, yq int, xc u128, xq int) (TrigResult, bool) {
	return trigResultOK(wideAngleAt(bn, wideArc(fn), pi, neg, left, yc, yq, xc, xq))
}
