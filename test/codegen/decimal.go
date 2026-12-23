// asmcheck
//go:build goexperiment.decimal && !goexperiment.decimalsoft

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package codegen

import "math/decimal"

// On linux/ppc64le and linux/s390x the decimal operators are the decimal
// floating-point instructions, not runtime calls (see
// cmd/compile/internal/ssagen/dpd.go). BID targets use integer fast paths
// where proved exact, with runtime calls into the kernel for general cases.
// On linux/s390x a decimal changes between its memory form and the native
// encoding in its FPR, by VX with the mask in an FPR: never through a GPR.

func Add64(x, y decimal64) decimal64 {
	// ppc64le:"DADD" -"CALL"
	// s390x:"ADTRA" "VX" -"LGDR" -"LDGR" -"XIHF" -"CALL"
	// amd64:"CALL internal/bid.addSlow64" -"CALL runtime.dadd64"
	// arm64:"CALL internal/bid.addSlow64" -"CALL runtime.dadd64"
	return x + y
}

func MulAdd64(x, y, z decimal64) decimal64 {
	// ppc64le:"DMUL" "DADD" -"CALL"
	// s390x:"MDTRA" "ADTRA" -"LGDR" -"LDGR" -"XIHF" -"CALL"
	return x*y + z
}

// A decimal64 read from memory is loaded straight into an FPR and stored
// from one.
func AddPtr64(p, q, r *decimal64) {
	// ppc64le:"DADD" "FMOVD [(]R[0-9]+[)], F[0-9]+" "FMOVD F[0-9]+, [(]R[0-9]+[)]" -"MTVSRD" -"MFVSRD" -"CALL"
	// s390x:"ADTRA" "FMOVD [(]R[0-9]+[)], F[0-9]+" "FMOVD F[0-9]+, [(]R[0-9]+[)]" -"LGDR" -"LDGR" -"XIHF" -"CALL"
	*r = *p + *q
}

func Sub64(x, y decimal64) decimal64 {
	// ppc64le:"DSUB" -"CALL"
	// s390x:"SDTRA" -"CALL"
	// amd64:"CALL internal/bid.subSlow64" -"CALL runtime.dsub64"
	// arm64:"CALL internal/bid.subSlow64" -"CALL runtime.dsub64"
	return x - y
}

func Mul64(x, y decimal64) decimal64 {
	// ppc64le:"DMUL" -"CALL"
	// s390x:"MDTRA" -"CALL"
	// amd64:"CALL internal/bid.mulSlow64" -"CALL runtime.dmul64"
	// arm64:"CALL internal/bid.mulSlow64" -"CALL runtime.dmul64"
	return x * y
}

func Div64(x, y decimal64) decimal64 {
	// ppc64le:"DDIV" -"CALL"
	// s390x:"DDTRA" -"CALL"
	// amd64:"CALL internal/bid.div64" -"CALL runtime.ddiv64"
	// arm64:"CALL internal/bid.div64" -"CALL runtime.ddiv64"
	return x / y
}

func Less64(x, y decimal64) bool {
	// ppc64le:"DCMPU" -"CALL"
	// s390x:"CDTR" -"CALL"
	// arm64:"CALL internal/bid.quietCmpSlow64" -"UMULH" -"CALL runtime.dlt64"
	// amd64:"CALL internal/bid.quietCmpSlow64" -"MULX?Q" -"CALL runtime.dlt64"
	return x < y
}

func Add128(x, y decimal128) decimal128 {
	// ppc64le:"DADDQ" -"CALL"
	// s390x:"AXTRA" -"CALL"
	// UBD (the default, ubdLevel 2): decimal128-go's first-level add path
	// narrowed to one-word coefficients, one guard ((xh^yh) | xh<<15 == 0),
	// in front of the kernel's ties-to-even entry; operands of opposite
	// signs go to the kernel.
	// amd64:"SHLQ [$]15" "ADCQ [$]0" "CALL internal/bid.ubdAddTTE128" -"NEGQ" -"CALL runtime.dadd128"
	// arm64:"ORR R[0-9]+<<15" "ADC" "CALL internal/bid.ubdAddTTE128" -"CSNEG" -"CALL runtime.dadd128"
	return x + y
}

func Sub128(x, y decimal128) decimal128 {
	// ppc64le:"DSUBQ" -"CALL"
	// s390x:"SXTRA" -"CALL"
	// UBD (the default, ubdLevel 2): the second-level add path narrowed to
	// one-word coefficients: one borrow, the difference negated by the
	// borrow's mask, +0 for an exact zero; in front of the kernel's
	// ties-to-even entry.
	// arm64:"ORR R[0-9]+<<15" "NGC" "CSEL" -"SBCS" "CALL internal/bid.ubdSubTTE128" -"CALL runtime.dsub128"
	// amd64:"SHLQ [$]15" "SBBQ" "CMOVQEQ" "CALL internal/bid.ubdSubTTE128" -"CALL runtime.dsub128"
	return x - y
}

func Mul128(x, y decimal128) decimal128 {
	// ppc64le:"DMULQ" -"CALL"
	// s390x:"MXTRA" -"CALL"
	// UBD (the default, ubdLevel 2): decimal128-go's first-level
	// multiply path, one-word coefficients and a product below 2^112 (its
	// high word shifted right by 48), in front of the kernel's ties-to-even
	// entry.
	// arm64:"UMULH" "LSR [$]48" "CALL internal/bid.ubdMulTTE128" -"CALL runtime.dmul128"
	// amd64:"MULX?Q" "SHRQ [$]48" "CALL internal/bid.ubdMulTTE128" -"CALL runtime.dmul128"
	return x * y
}

func Div128(x, y decimal128) decimal128 {
	// ppc64le:"DDIVQ" -"CALL"
	// s390x:"DXTRA" -"CALL"
	// UBD: the kernel's ties-to-even entry at every level, nothing inline.
	// arm64:"CALL internal/bid.ubdDivTTE128" -"CALL runtime.ddiv128"
	// amd64:"CALL internal/bid.ubdDivTTE128" -"CALL runtime.ddiv128"
	// riscv64:"JAL X1, runtime.ddiv128"
	return x / y
}

func Eq128(x, y decimal128) bool {
	// ppc64le:"DCMPUQ" -"CALL"
	// s390x:"CXTR" -"CALL"
	// UBD (the default, ubdLevel 2): operands of one qExp and one sign and
	// one-word coefficients compared inline, with no NaN tag test (a NaN's
	// coefficient prefix is in the high word), in front of the kernel's
	// predicate entry.
	// arm64:"ORR R[0-9]+<<15" -"LSR [$]59" "CALL internal/bid.ubdEqual128" -"ubdCompare128" -"UMULH" -"CALL runtime.deq128"
	// amd64:"SHLQ [$]15" -"SHRQ [$]59" "CALL internal/bid.ubdEqual128" -"ubdCompare128" -"MULX?Q" -"CALL runtime.deq128"
	return x == y
}

func Less128(x, y decimal128) bool {
	// UBD (the default, ubdLevel 2): the low words XORed with the sign
	// mask and compared once, no borrow chain, in front of the kernel's
	// predicate entry. (In the deleted two-word path the borrow was read from the
	// flags by an ARM64.rules rule: CSET LO, not NGC; CMN.)
	// arm64:"ORR R[0-9]+<<15" "CSET HI" -"SBCS" -"NGC" "CALL internal/bid.ubdLess128" -"ubdCompare128"
	// amd64:"SHLQ [$]15" "SETHI" -"SBBQ" "CALL internal/bid.ubdLess128" -"ubdCompare128"
	return x < y
}

func Greater128(x, y decimal128) bool {
	// UBD: y < x, the less-than entry with the operands swapped.
	// arm64:"ORR R[0-9]+<<15" -"SBCS" "CALL internal/bid.ubdLess128" -"ubdGreater128"
	// amd64:"SHLQ [$]15" -"SBBQ" "CALL internal/bid.ubdLess128" -"ubdGreater128"
	return x > y
}

func Zero64(x decimal64) bool {
	// arm64:-"CALL"
	// amd64:-"CALL"
	return x == 0
}

func Nonzero64(x decimal64) bool {
	// arm64:-"CALL"
	// amd64:-"CALL"
	return 0.00 != x
}

func Zero128(x decimal128) bool {
	// UBD (the default, ubdLevel 2): the coefficient bits, (hi<<15)|lo,
	// tested inline; a special's coefficient prefix makes it nonzero.
	// arm64:"ORR" -"CALL"
	// amd64:"SHLQ" -"CALL"
	return 0 == x
}

func Nonzero128(x decimal128) bool {
	// UBD (the default, ubdLevel 2): the coefficient bits, (hi<<15)|lo,
	// tested inline; a special's coefficient prefix makes it nonzero.
	// arm64:"ORR" -"CALL"
	// amd64:"SHLQ" -"CALL"
	return x != 0.00
}

func LessZero64(x decimal64) bool {
	// arm64:-"CALL"
	// amd64:-"CALL"
	return x < 0
}

func LessEqualZero64(x decimal64) bool {
	// arm64:-"CALL"
	// amd64:-"CALL"
	return x <= 0
}

func GreaterZero64(x decimal64) bool {
	// arm64:-"CALL"
	// amd64:-"CALL"
	return 0.00 < x
}

func GreaterEqualZero64(x decimal64) bool {
	// arm64:-"CALL"
	// amd64:-"CALL"
	return 0.00 <= x
}

func LessZero128(x decimal128) bool {
	// UBD (the default, ubdLevel 2): inline, with no call.
	// arm64:"ORR" -"CALL"
	// amd64:"SHLQ" -"CALL"
	return 0.00 > x
}

func LessEqualZero128(x decimal128) bool {
	// UBD (the default, ubdLevel 2): inline, with no call.
	// arm64:"ORR" -"CALL"
	// amd64:"SHLQ" -"CALL"
	return 0.00 >= x
}

func GreaterZero128(x decimal128) bool {
	// UBD (the default, ubdLevel 2): inline, with no call.
	// arm64:"ORR" -"CALL"
	// amd64:"SHLQ" -"CALL"
	return x > 0
}

func GreaterEqualZero128(x decimal128) bool {
	// UBD (the default, ubdLevel 2): inline, with no call.
	// arm64:"ORR" -"CALL"
	// amd64:"SHLQ" -"CALL"
	return x >= 0
}

func LocalZero64(x decimal64) bool {
	var zero decimal64
	// arm64:-"CALL"
	// amd64:-"CALL"
	return x < zero
}

func LocalZero128(x decimal128) bool {
	zero := decimal128(0.00)
	// arm64:"ORR" -"CALL"
	// amd64:"SHLQ" -"CALL"
	return zero <= x
}

func Widen(x decimal64) decimal128 {
	// ppc64le:"DCTQPQ" -"CALL"
	// s390x:"LXDTR" -"CALL"
	return decimal128(x)
}

func Narrow(x decimal128) decimal64 {
	// ppc64le:"DRDPQ" -"CALL"
	// s390x:"LDXTR [$]8," -"CALL"
	return decimal64(x)
}

func FromInt(x int) decimal64 {
	// ppc64le:"DCFFIX" -"CALL"
	// s390x:"CDGTRA" -"CALL"
	return decimal64(x)
}

func ToInt(x decimal64) int64 {
	// ppc64le:"DRINTN" "DCTFIX" -"CALL"
	// s390x:"CGDTR [$]9," -"CALL"
	return int64(x)
}

func Min64(x, y decimal64) decimal64 {
	// ppc64le:"DCMPU" -"CALL"
	// s390x:"CDTR" -"CALL"
	return min(x, y)
}

func Min128(x, y decimal128) decimal128 {
	// ppc64le:"DCMPUQ" -"CALL"
	// s390x:"CXTR" -"CALL"
	// UBD (level 2): the kernel's entry, nothing inline.
	// arm64:"CALL internal/bid.ubdMin128" -"CALL runtime.dmin128"
	// amd64:"CALL internal/bid.ubdMin128" -"CALL runtime.dmin128"
	// riscv64:"JAL X1, runtime.dmin128"
	return min(x, y)
}

func Max128(x, y decimal128) decimal128 {
	// ppc64le:"DCMPUQ" -"CALL"
	// s390x:"CXTR" -"CALL"
	// arm64:"CALL internal/bid.ubdMax128" -"CALL runtime.dmax128"
	// amd64:"CALL internal/bid.ubdMax128" -"CALL runtime.dmax128"
	// riscv64:"JAL X1, runtime.dmax128"
	return max(x, y)
}

func Neg64(x decimal64) decimal64 {
	// ppc64le:"FNEG" -"CALL" -"DADD"
	// s390x:"FNEG" -"CALL" -"ADTRA"
	return -x
}

func Abs64(x decimal64) decimal64 {
	// ppc64le:"FABS" -"CALL"
	// s390x:"LPDFR" -"CALL"
	return decimal.Abs(x)
}

func ToFloat(x decimal64) float64 {
	// No instruction converts between the radices: a runtime call.
	// ppc64le:"CALL runtime.dd64tof64"
	// s390x:"CALL runtime.dd64tof64"
	return float64(x)
}

// A constant quantum and mode must reach the typed intrinsic through both
// generic API layers. Only the guarded fallback may call the portable helper.
func QuantizeCent64(x decimal64) decimal64 {
	// arm64:"UDIV" "CALL internal/decimal.quantize64" -"CALL .*[.]Quantize"
	// amd64:"DIVQ" "CALL internal/decimal.quantize64" -"CALL .*[.]Quantize"
	return decimal.Quantize(x, decimal64(0.01), decimal.RoundTiesToEven)
}
func QuantizeCent128(x decimal128) decimal128 {
	// A word finer than cents by 1 to 19 places is divided inline; the
	// rest call the kernel's ties-to-even entry.
	// arm64:"UDIV" "CALL internal/bid.ubdQuantizeTTE128" -"CALL .*[.]Quantize"
	// amd64:"DIVQ" "CALL internal/bid.ubdQuantizeTTE128" -"CALL .*[.]Quantize"
	return decimal.Quantize(x, decimal128(0.01), decimal.RoundTiesToEven)
}
func IntegralEven128(x decimal128) decimal128 {
	// arm64:"CALL internal/bid.ubdRoundToIntegralTTE128" -"UDIV" -"CALL .*RoundToEven"
	// amd64:"CALL internal/bid.ubdRoundToIntegralTTE128" -"DIVQ" -"CALL .*RoundToEven"
	return decimal.RoundToEven(x)
}
func IntegralTrunc64(x decimal64) decimal64 {
	// arm64:"UDIV" "CALL internal/decimal.integral64" -"CALL .*Trunc"
	// amd64:"DIVQ" "CALL internal/decimal.integral64" -"CALL .*Trunc"
	return decimal.Trunc(x)
}

func integralDispatch128(x decimal128, mode decimal.RoundingDirection) decimal128 {
	switch mode {
	case decimal.RoundTiesToEven:
		return decimal.RoundToEven(x)
	case decimal.RoundTiesToAway:
		return decimal.Round(x)
	case decimal.RoundTowardZero:
		return decimal.Trunc(x)
	case decimal.RoundTowardPositive:
		return decimal.Ceil(x)
	case decimal.RoundTowardNegative:
		return decimal.Floor(x)
	default:
		panic("invalid rounding mode")
	}
}

func TruncThroughDispatch128(x decimal128) decimal128 {
	// arm64:"CALL internal/bid.ubdRoundToIntegralRnd128" -"UDIV" -"CALL .*integralDispatch128"
	// amd64:"CALL internal/bid.ubdRoundToIntegralRnd128" -"DIVQ" -"CALL .*integralDispatch128"
	return integralDispatch128(x, decimal.RoundTowardZero)
}

// On linux/ppc64le, decimal128 integral rounding is one DRINTNQ, and
// Quantize is one DQUAQ (with a constant y, no NaN test): in a direction
// its RMC encodes, with that RMC, and in any other or a variable one, with
// RMC 3 between setting FPSCR[DRN] and clearing it.
func Trunc128(x decimal128) decimal128 {
	// ppc64le:"DRINTNQ [$]0, F[0-9]*[02468], [$]1, F[0-9]*[02468]" -"CALL"
	// s390x:"FIXTR [$]9," -"CALL"
	return decimal.Trunc(x)
}

func Floor128(x decimal128) decimal128 {
	// ppc64le:"DRINTNQ [$]1, F[0-9]*[02468], [$]1, F[0-9]*[02468]" -"CALL"
	// s390x:"FIXTR [$]11," -"CALL"
	return decimal.Floor(x)
}

func Ceil128(x decimal128) decimal128 {
	// ppc64le:"DRINTNQ [$]1, F[0-9]*[02468], [$]0, F[0-9]*[02468]" -"CALL"
	// s390x:"FIXTR [$]10," -"CALL"
	return decimal.Ceil(x)
}

func Round128(x decimal128) decimal128 {
	// ppc64le:"DRINTNQ [$]0, F[0-9]*[02468], [$]2, F[0-9]*[02468]" -"CALL"
	// s390x:"FIXTR [$]12," -"CALL"
	return decimal.Round(x)
}

func RoundToEven128(x decimal128) decimal128 {
	// ppc64le:"DRINTNQ [$]0, F[0-9]*[02468], [$]0, F[0-9]*[02468]" -"CALL"
	// s390x:"FIXTR [$]8," -"CALL"
	return decimal.RoundToEven(x)
}

func QuantizeCents128(x decimal128) decimal128 {
	// ppc64le:"DQUAQ F[0-9]*[02468], F[0-9]*[02468], [$]2, F[0-9]*[02468]" -"CALL" -"BNE"
	// s390x:"QAXTR [$]12," -"SRNMT" -"CALL"
	return decimal.Quantize(x, 0.01, decimal.RoundTiesToAway)
}

func QuantizeTowardZero128(x, y decimal128) decimal128 {
	// A NaN y takes x's NaN when both are quiet or both signaling, inline.
	// ppc64le:"DQUAQ F[0-9]*[02468], F[0-9]*[02468], [$]1, F[0-9]*[02468]" "ISEL" -"CALL"
	// s390x:"QAXTR [$]9," -"SRNMT" -"CALL"
	return decimal.Quantize(x, y, decimal.RoundTowardZero)
}

func QuantizeCeiling128(x decimal128) decimal128 {
	// ppc64le:"MTFSFI [$]2, [$]1, [$]7" "DQUAQ F[0-9]*[02468], F[0-9]*[02468], [$]3, F[0-9]*[02468]" "MTFSFI [$]0, [$]1, [$]7" -"CALL"
	// s390x:"QAXTR [$]10," -"SRNMT" -"CALL"
	return decimal.Quantize(x, 0.01, decimal.RoundTowardPositive)
}

func Quantize05Up128(x decimal128) decimal128 {
	// ppc64le:"MTFSFI [$]7, [$]1, [$]7" "DQUAQ F[0-9]*[02468], F[0-9]*[02468], [$]3, F[0-9]*[02468]" -"CALL"
	// s390x:"QAXTR [$]15," -"SRNMT" -"CALL"
	return decimal.Quantize(x, 0.01, decimal.Round05Up)
}

func QuantizeVarDirection128(x decimal128, d decimal.RoundingDirection) decimal128 {
	// ppc64le:"MTFSF F[0-9]+, [$]0, [$]1, [$]1" "DQUAQ F[0-9]*[02468], F[0-9]*[02468], [$]3, F[0-9]*[02468]" "MTFSFI [$]0, [$]1, [$]7" -"CALL"
	// s390x:"SRNMT [(]R[0-9]+[)]" "QAXTR [$]0," "SRNMT [$]0" -"CALL"
	return decimal.Quantize(x, 0.01, d)
}

// A constant direction that reaches Quantize through an inlined function,
// read after a branch, is not yet a constant when the call is lowered; it
// folds into the instruction's own RMC afterwards, with no FPSCR write.
func quantizeChecked(x, y decimal128, d decimal.RoundingDirection) decimal128 {
	if y != y {
		return y
	}
	return decimal.Quantize(x, y, d)
}

func QuantizeInlinedDirection128(x, y decimal128) decimal128 {
	// ppc64le:"DQUAQ F[0-9]*[02468], F[0-9]*[02468], [$]0, F[0-9]*[02468]" -"MTFSF"
	// s390x:"QAXTR [$]8," -"SRNMT"
	return quantizeChecked(x, y, decimal.RoundTiesToEven)
}

func QuantizeInlinedCeiling128(x, y decimal128) decimal128 {
	// ppc64le:"MTFSFI [$]2, [$]1, [$]7" "DQUAQ F[0-9]*[02468], F[0-9]*[02468], [$]3, F[0-9]*[02468]" -"MTFSF F"
	// s390x:"QAXTR [$]10," -"SRNMT"
	return quantizeChecked(x, y, decimal.RoundTowardPositive)
}

// On linux/ppc64le the sign operations on a decimal128 are the
// Floating-Point Move instructions on its high word.
func Abs128(x decimal128) decimal128 {
	// ppc64le:"FABS" -"CALL"
	// s390x:"LPDFR" -"CALL"
	return decimal.Abs(x)
}

func Neg128(x decimal128) decimal128 {
	// ppc64le:"FNEG" -"CALL"
	// s390x:"FNEG" -"CALL"
	return -x
}

func Copysign128(x, y decimal128) decimal128 {
	// ppc64le:"FCPSGN" -"CALL"
	// s390x:"CPSDR" -"CALL"
	return decimal.Copysign(x, y)
}

// POWER has no unsigned Convert To Fixed before ISA 3.1: the conversion to
// uint64 is two signed ones, of the value truncated and of it less 2^63.
// z's CONVERT TO LOGICAL is the whole conversion, toward zero (M3 9).
func ToUint64From128(x decimal128) uint64 {
	// ppc64le:"DRINTNQ" "DSUBQ" "DCTFIXQ" -"CALL"
	// s390x:"CLGXTR [$]9," -"SXTRA" -"CGXTR" -"CALL"
	return uint64(x)
}

func ToUint64(x decimal64) uint64 {
	// ppc64le:"DCTQPQ" "DSUBQ" "DCTFIXQ" -"CALL"
	// s390x:"CLGDTR [$]9," -"LXDTR" -"CGXTR" -"CALL"
	return uint64(x)
}

// From an integer, UBD is inline: the magnitude is the low word.
func FromInt128(x int64) decimal128 {
	// ppc64le:"DCFFIXQ" -"CALL"
	// s390x:"CXGTR" -"CALL"
	// arm64:-"CALL"
	// amd64:-"CALL"
	// riscv64:"JAL X1, runtime.di64tod128"
	return decimal128(x)
}

// POWER converts a uint64 as an int64 and adds 2^64 back when the top bit
// was set; z's CONVERT FROM LOGICAL takes it as unsigned.
func FromUint128(x uint64) decimal128 {
	// ppc64le:"DCFFIXQ" "DADDQ" -"CALL"
	// s390x:"CXLGTR" -"CXGTR" -"AXTRA" -"CALL"
	// arm64:-"CALL"
	// amd64:-"CALL"
	// riscv64:"JAL X1, runtime.du64tod128"
	return decimal128(x)
}

func FromUint64To64(x uint64) decimal64 {
	// ppc64le:"DCFFIXQ" "DADDQ" "DRDPQ" -"CALL"
	// s390x:"CDLGTR [$]8," -"CXGTR" -"LDXTR" -"CALL"
	return decimal64(x)
}

func ToInt128(x decimal128) int64 {
	// ppc64le:"DCTFIXQ" -"CALL"
	// s390x:"CGXTR [$]9," -"CALL"
	// arm64:"CALL internal/bid.ubdInt64From128"
	// amd64:"CALL internal/bid.ubdInt64From128"
	// riscv64:"JAL X1, runtime.dd128toi64"
	return int64(x)
}

func WidenCall(x decimal64) decimal128 {
	// arm64:"CALL internal/bid.ubdWiden128"
	// amd64:"CALL internal/bid.ubdWiden128"
	// riscv64:"JAL X1, runtime.dd64tod128"
	return decimal128(x)
}

func NarrowCall(x decimal128) decimal64 {
	// arm64:"CALL internal/bid.ubdNarrowTTE128"
	// amd64:"CALL internal/bid.ubdNarrowTTE128"
	// riscv64:"JAL X1, runtime.dd128tod64"
	return decimal64(x)
}

func FromFloat128(x float64) decimal128 {
	// No instruction converts between the radices: a runtime call.
	// ppc64le:"CALL runtime.df64tod128"
	// s390x:"CALL runtime.df64tod128"
	// arm64:"CALL runtime.df64tod128"
	// amd64:"CALL runtime.df64tod128"
	return decimal128(x)
}

func ToFloat128(x decimal128) float64 {
	// ppc64le:"CALL runtime.dd128tof64"
	// s390x:"CALL runtime.dd128tof64"
	// arm64:"CALL runtime.dd128tof64"
	// amd64:"CALL runtime.dd128tof64"
	return float64(x)
}

// On linux/ppc64le a decimal128 is one value in an FPR pair register
// (F2n:F2n+1), on which the decimal instructions work whole: a loop's
// running sum stays in one pair in the native encoding, from 0E+0, each
// element loaded straight into a pair (the low word at +0 into the odd
// FPR, the high word at +8 into the even one) and changed to the native
// encoding there, with no moves in the loop; the sum is changed back to
// the memory form once, after the loop. Likewise on linux/s390x
// (Fn:Fn+2, the high word at +0).
func Sum128(a []decimal128) decimal128 {
	var s decimal128
	for i := range a {
		// ppc64le:"DADDQ" "XXLXOR VS([0-9]*[02468]), VS[0-9]+, VS[0-9]+" -"XXLXOR VS([0-9]*[13579]), VS[0-9]+, VS[0-9]+" "FMOVD [(]R[0-9]+[)], F[0-9]*[13579]" "FMOVD 8[(]R[0-9]+[)], F[0-9]*[02468]" -"FMOVD F[0-9]+, F[0-9]+" -"MTVSRD" -"MFVSRD" -"XXPERMDI" -"CALL [^r]"
		// s390x:"AXTRA" "VX" "FMOVD [(]R[0-9]+[)], F[0-9]+" "FMOVD 8[(]R[0-9]+[)], F[0-9]+" -"FMOVD F[0-9]+, F[0-9]+" -"LXR" -"LGDR" -"LDGR" -"XIHF" -"CALL [^r]"
		s += a[i]
	}
	return s
}

// A decimal64 running sum stays in an FPR in the native encoding: no
// move of the sum between the register files and no change of its form
// in the loop. Each element is loaded straight into an FPR, by index.
func Sum64(a []decimal64) decimal64 {
	var s decimal64
	for i := range a {
		// ppc64le:"DADD" "FMOVD [(]R[0-9]+[)][(]R[0-9]+[)], F[0-9]+" -"MTVSRD" -"MFVSRD" -"FMOVD F[0-9]+, F[0-9]+" -"CALL"
		// s390x:"ADTRA" "FMOVD [(]R[0-9]+[)][(]R[0-9]+[*]1[)], F[0-9]+" -"LDGR" -"LGDR" -"XIHF" -"FMOVD F[0-9]+, F[0-9]+" -"CALL"
		s += a[i]
	}
	return s
}

// A chain of decimal128 operations has no moves between its
// instructions: each operand is loaded into a pair, changed to the
// native encoding there, and the result of each instruction is the next
// one's operand in place.
func Chain128(p *[5]decimal128) decimal128 {
	// ppc64le:"DADDQ" "DMULQ" "DDIVQ" "DSUBQ" -"FMOVD F[0-9]+, F[0-9]+" -"MTVSRD" -"MFVSRD" -"XXPERMDI" -"CALL"
	// s390x:"AXTRA" "MXTRA" "DXTRA" "SXTRA" "VX" -"FMOVD F[0-9]+, F[0-9]+" -"LGDR" -"LDGR" -"XIHF" -"CALL"
	r := (p[0]+p[1])*p[2]/p[3] - p[4]
	return r
}

// A loop-invariant operand is changed to the native encoding once,
// before the loop.
func MulAdd128(a []decimal128, pm *decimal128) decimal128 {
	var s decimal128
	m := *pm
	for i := range a {
		// ppc64le:"DMULQ" "DADDQ" -"FMOVD F[0-9]+, F[0-9]+" -"MTVSRD" -"MFVSRD" -"CALL"
		// s390x:"MXTRA" "AXTRA" -"FMOVD F[0-9]+, F[0-9]+" -"LGDR" -"LDGR" -"XIHF" -"CALL"
		s = s*m + a[i]
	}
	return s
}

//go:noinline
func nop128() {}

// A decimal128 live across a call spills as its two words, the low word
// from the odd FPR at the slot's offset 0 and the high word from the
// even FPR at 8: the slot has the memory layout.
func Spill128(a []decimal128) decimal128 {
	var s decimal128
	for _, v := range a { // ppc64le:"FMOVD F[0-9]*[13579], command-line-arguments..autotmp_[0-9]+-[0-9]+\\(R1\\)" -"STXVD2X" s390x:"FMOVD F[0-9]+, command-line-arguments..autotmp_[0-9]+-[0-9]+\\(SP\\)"
		nop128()
		// ppc64le:"DADDQ" "FMOVD command-line-arguments..autotmp_[0-9]+-[0-9]+\\(R1\\), F[0-9]*[13579]" -"LXVD2X"
		// s390x:"AXTRA" "FMOVD command-line-arguments..autotmp_[0-9]+-[0-9]+\\(SP\\), F[0-9]+"
		s += v
	}
	return s
}

// A word of a decimal128 in a pair moves to a GPR straight from its FPR.
func Bits128(a []decimal128) (uint64, uint64) {
	var s decimal128
	for i := range a {
		s += a[i]
	}
	// ppc64le:"MFVSRD F[0-9]*[02468], R[0-9]+" "MFVSRD F[0-9]*[13579], R[0-9]+" -"FMOVD F[0-9]+, F[0-9]+" -"XXLXOR"
	// s390x:"LGDR F[0-9]+, R[0-9]+" -"VX" -"FMOVD F[0-9]+, F[0-9]+"
	return decimal.DPD128bits(s)
}

// A decimal128 parameter or result is one value in the pair register of
// its two ABI registers, as item 10 assigns them (F2:F3 = P1 first on
// linux/ppc64le, F0:F2 = P0 first on linux/s390x), so there is no move at
// entry or return.
func ArgAdd128(x, y decimal128) decimal128 {
	// ppc64le:"DADDQ F4, F2, F2" -"FMOVD F[0-9]+, F[0-9]+" -"MTVSRD" -"MFVSRD"
	// s390x:"AXTRA [$]8, F1, F0, F0" -"FMOVD F[0-9]+, F[0-9]+" -"LXR"
	return x + y
}

// A decimal128 after a float64 starts at an even FPR, skipping one:
// a in F1, x in P1 (F2:F3), b in F4, F5 unused, y in P3 (F6:F7); the
// results are P1, then F4. On linux/s390x a decimal128 takes the first
// pair Fn:Fn+2 with both registers free and a float64 fills a register a
// pair passed over: a in F0, x in P1 (F1:F3), b in F2, y in P4 (F4:F6);
// the results are P0 (F0:F2), then F1, so the results move.
func Mixed128(a float64, x decimal128, b float64, y decimal128) (decimal128, float64) {
	// ppc64le:"DADDQ F6, F2, F2" "FADD F4, F1, F4" -"FMOVD F[0-9]+, F[0-9]+" -"MTVSRD" -"MFVSRD"
	// s390x:"AXTRA [$]8, F4, F1, F4" "FADD F2, F0" "LXR F4, F0"
	return x + y, a + b
}

// Each word of a decimal128 in a pair is stored straight from its FPR.
func Store128(p *decimal128, x, y decimal128) {
	// ppc64le:"FMOVD F[0-9]*[13579], [(]R3[)]" "FMOVD F[0-9]*[02468], 8[(]R3[)]" -"FMOVD F[0-9]+, F[0-9]+"
	// s390x:"FMOVD F[0-9]+, [(]R2[)]" "FMOVD F[0-9]+, 8[(]R2[)]" -"FMOVD F[0-9]+, F[0-9]+" -"LGDR"
	*p = x + y
}

//go:noinline
func id128(x decimal128) decimal128 { return x }

// A call takes its decimal128 argument and gives its result in P1 (P0 on
// linux/s390x), with no moves around it.
func Call128(p *decimal128) decimal128 {
	// ppc64le:"CALL command-line-arguments.id128" "DMULQ" -"FMOVD F[0-9]+, F[0-9]+" -"MTVSRD" -"MFVSRD"
	// s390x:"CALL command-line-arguments.id128" "MXTRA [$]8, F[0-9]+, F0, F0" -"FMOVD F[0-9]+, F[0-9]+" -"LXR"
	return id128(*p) * *p
}
