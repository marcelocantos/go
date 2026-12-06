// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssacompile

import (
	"internal/bid"

	"cmd/compile/internal/ir"
	"cmd/compile/internal/ssa"
	"cmd/compile/internal/ssa/block"
	"cmd/compile/internal/ssa/ssaop"
	"cmd/compile/internal/types"
)

// The conversions of decimal128: to and from decimal64 (Cvt64Dto128D,
// Cvt128Dto64D), int64 and uint64 (CvtInt64to128D, CvtUint64to128D,
// Cvt128DtoInt64, Cvt128DtoUint64), and float32 and float64 (Cvt32Fto128D,
// Cvt64Fto128D, Cvt128Dto32F, Cvt128Dto64F). ssagen widens a narrower
// integer operand to 64 bits first and truncates a narrower integer result
// after. Conversions to integers truncate toward zero, give 0 for a NaN and
// saturate; the others round ties to even.

// convRuntime names the runtime function of each conversion, the one every
// target without a lowering of its own calls.
var convRuntime = map[ssaop.Op]string{
	ssaop.OpCvt64Dto128D:    "dd64tod128",
	ssaop.OpCvt128Dto64D:    "dd128tod64",
	ssaop.OpCvtInt64to128D:  "di64tod128",
	ssaop.OpCvtUint64to128D: "du64tod128",
	ssaop.OpCvt128DtoInt64:  "dd128toi64",
	ssaop.OpCvt128DtoUint64: "dd128tou64",
	ssaop.OpCvt32Fto128D:    "df32tod128",
	ssaop.OpCvt64Fto128D:    "df64tod128",
	ssaop.OpCvt128Dto32F:    "dd128tof32",
	ssaop.OpCvt128Dto64F:    "dd128tof64",
}

// conv128 expands the conversion op of x.
func (d *dexp) conv128(op ssaop.Op, x *ssa.Value) *ssa.Value {
	rt := d.v.Type
	if ir.DecimalDPD() {
		if r := d.dpdConv128(op, x, rt); r != nil {
			return r
		}
	} else if ubdKernelDirect(d.f) {
		if r := d.ubdWidthConv(op, x, rt); r != nil {
			return r
		}
		if r := d.ubdIntConv(op, x, rt); r != nil {
			return r
		}
	}
	return d.softConv128(convRuntime[op], rt, x)
}

// softConv128 calls the runtime's conversion fn of x, passing a decimal
// operand and returning a decimal result as BID bit patterns: a decimal
// value in SSA and in memory is its native encoding XORed with the native
// encoding of 0E+0, so XORing again converts between the two (ssagen's
// softDecimalCall128).
func (d *dexp) softConv128(fn string, rt *types.Type, x *ssa.Value) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	var args []*ssa.Value
	switch x.Type.Kind() {
	case types.TDECIMAL64:
		zero64 := d.constInt64(u64, int64(ir.DecimalZero64()))
		args = append(args, d.newValue2(ssaop.OpXor64, u64, d.newValue1(ssaop.OpCopy, u64, x), zero64))
	case types.TDECIMAL128:
		zero128Hi := d.constInt64(u64, int64(ir.DecimalZero128Hi()))
		hi := d.newValue2(ssaop.OpXor64, u64, d.newValue1(ssaop.OpDecimal128Hi, u64, x), zero128Hi)
		args = append(args, hi, d.newValue1(ssaop.OpDecimal128Lo, u64, x))
	default:
		args = append(args, x)
	}
	sym := d.f.Fe.Syslook(fn)
	switch rt.Kind() {
	case types.TDECIMAL64:
		zero64 := d.constInt64(u64, int64(ir.DecimalZero64()))
		res := d.rtcall(sym, []*types.Type{u64}, args...)
		return d.newValue1(ssaop.OpCopy, rt, d.newValue2(ssaop.OpXor64, u64, res[0], zero64))
	case types.TDECIMAL128:
		zero128Hi := d.constInt64(u64, int64(ir.DecimalZero128Hi()))
		res := d.rtcall(sym, []*types.Type{u64, u64}, args...)
		return d.newValue2(ssaop.OpDecimal128Make, rt, res[1], d.newValue2(ssaop.OpXor64, u64, res[0], zero128Hi))
	}
	return d.rtcall(sym, []*types.Type{rt}, args...)[0]
}

// ubdWidthConv lowers a conversion between decimal64 and decimal128, or
// returns nil for any other: one call of the kernel's entry, which takes or
// gives decimal64's BID64 encoding, so the decimal64 side has its storage
// XOR removed or applied here, and decimal128's UBD words as they are.
func (d *dexp) ubdWidthConv(op ssaop.Op, v *ssa.Value, rt *types.Type) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	switch op {
	case ssaop.OpCvt64Dto128D:
		zero64 := d.constInt64(u64, int64(ir.DecimalZero64()))
		x := d.newValue2(ssaop.OpXor64, u64, d.newValue1(ssaop.OpCopy, u64, v), zero64)
		res := d.rtcall(d.f.Fe.Syslook("ubdWiden128"), []*types.Type{u64, u64}, x)
		return d.newValue2(ssaop.OpDecimal128Make, rt, res[0], res[1])
	case ssaop.OpCvt128Dto64D:
		zero64 := d.constInt64(u64, int64(ir.DecimalZero64()))
		lo, hi := d.newValue1(ssaop.OpDecimal128Lo, u64, v), d.newValue1(ssaop.OpDecimal128Hi, u64, v)
		res := d.rtcall(d.f.Fe.Syslook("ubdNarrowTTE128"), []*types.Type{u64}, lo, hi)[0]
		return d.newValue1(ssaop.OpCopy, rt, d.newValue2(ssaop.OpXor64, u64, res, zero64))
	}
	return nil
}

// ubdIntConv lowers a conversion between decimal128 and int64 or uint64,
// or returns nil for any other. From an integer it is inline: the integer
// is the coefficient at exponent 0, so the magnitude is the low word and
// the high word holds only the sign, every integer exact. To an integer it
// is one call of the kernel's entry, which truncates toward zero.
func (d *dexp) ubdIntConv(op ssaop.Op, v *ssa.Value, rt *types.Type) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	switch op {
	case ssaop.OpCvtUint64to128D:
		return d.newValue2(ssaop.OpDecimal128Make, rt, v, d.constInt64(u64, 0))
	case ssaop.OpCvtInt64to128D:
		// neg is all ones for a negative v: |v| is (v ^ neg) - neg, which
		// is right for the most negative v too, as a uint64.
		neg := d.newValue2(ssaop.OpRsh64x64, u64, v, d.constInt64(u64, 63))
		lo := d.newValue2(ssaop.OpSub64, u64, d.newValue2(ssaop.OpXor64, u64, v, neg), neg)
		hi := d.newValue2(ssaop.OpAnd64, u64, neg, d.constInt64(u64, bid.UBDSignHi))
		return d.newValue2(ssaop.OpDecimal128Make, rt, lo, hi)
	case ssaop.OpCvt128DtoInt64, ssaop.OpCvt128DtoUint64:
		fn := "ubdInt64From128"
		if op == ssaop.OpCvt128DtoUint64 {
			fn = "ubdUint64From128"
		}
		lo, hi := d.newValue1(ssaop.OpDecimal128Lo, u64, v), d.newValue1(ssaop.OpDecimal128Hi, u64, v)
		call := func() *ssa.Value { return d.rtcall(d.f.Fe.Syslook(fn), []*types.Type{rt}, lo, hi)[0] }
		if ubdLevel() < 2 {
			return call()
		}
		// From ubdLevel 2, the kernel entry's first path inline: an
		// integer coefficient at exponent 0 that fits the result. For
		// uint64 the high word is 0 (a positive sign); for int64 it holds
		// at most the sign, and the low word is below 2^63, so that the
		// value is the low word with the sign applied: (lo ^ m) - m with m
		// all ones for a negative sign.
		boolT := types.Types[types.TBOOL]
		zero := d.constInt64(u64, 0)
		var fast, val *ssa.Value
		if op == ssaop.OpCvt128DtoUint64 {
			fast = d.newValue2(ssaop.OpEq64, boolT, hi, zero)
			val = lo
		} else {
			g := d.newValue2(ssaop.OpOr64, u64, d.newValue2(ssaop.OpAnd64, u64, hi, d.constInt64(u64, ^int64(bid.UBDSignHi))),
				d.newValue2(ssaop.OpRsh64Ux64, u64, lo, d.constInt64(u64, 63)))
			fast = d.newValue2(ssaop.OpEq64, boolT, g, zero)
			m := d.newValue2(ssaop.OpSub64, u64, zero, d.newValue2(ssaop.OpRsh64Ux64, u64, hi, d.constInt64(u64, bid.UBDSignShift)))
			val = d.newValue2(ssaop.OpSub64, u64, d.newValue2(ssaop.OpXor64, u64, lo, m), m)
		}
		return d.ubdEarlyExit(rt, fast, val, call)
	}
	return nil
}

// ubdEarlyExit is the value val where fast holds, else what slow builds (a
// kernel call): one of the kernel entry's first paths, at the call site.
// val is computed before the branch, so it must be cheap and safe for any
// operand.
func (d *dexp) ubdEarlyExit(rt *types.Type, fast, val *ssa.Value, slow func() *ssa.Value) *ssa.Value {
	res := &dvar{"ubdexit"}
	bSlow := d.f.NewBlock(block.BlockPlain)
	bAfter := d.f.NewBlock(block.BlockPlain)
	b := d.endBlock()
	b.Kind = block.BlockIf
	b.SetControl(fast)
	bFast := d.f.NewBlock(block.BlockPlain)
	b.AddEdgeTo(bFast)
	b.AddEdgeTo(bSlow)
	d.startBlock(bFast)
	d.vars[res] = val
	d.endBlock().AddEdgeTo(bAfter)
	d.startBlock(bSlow)
	d.vars[res] = slow()
	d.endBlock().AddEdgeTo(bAfter)
	d.startBlock(bAfter)
	return d.variable(res, rt)
}

// dpdConv128 is the conversion op of v on a DPD target, of result type rt,
// or nil for the conversions that stay runtime calls there: those between
// decimal and binary floating point, which the hardware lacks.
func (d *dexp) dpdConv128(op ssaop.Op, v *ssa.Value, rt *types.Type) *ssa.Value {
	i64 := types.Types[types.TINT64]
	d128 := types.Types[types.TDECIMAL128]
	switch op {
	case ssaop.OpCvt64Dto128D:
		return d.dpdOut128(rt, d.newValue1(ssaop.OpDPDWiden, d128, d.dpdIn64(v)))
	case ssaop.OpCvt128Dto64D:
		if d.isIntegral(v) {
			// An integer converted to decimal128: never a NaN.
			return d.dpdOut64(rt, d.newValue1(ssaop.OpDPDNarrow, types.Types[types.TUINT64], d.dpdIn128(v)))
		}
		return d.dpdOut64(rt, d.dpdNarrow(d.dpdIn128(v)))
	case ssaop.OpCvtInt64to128D, ssaop.OpCvtUint64to128D:
		d.integral[d.v.ID] = true
		if op == ssaop.OpCvtUint64to128D && !zeroExtended(v) {
			return d.dpdFromUint64(v, rt)
		}
		// A uint64 zero-extended from a narrower integer is a
		// non-negative int64.
		v = d.newValue1(ssaop.OpCopy, i64, v)
		return d.dpdOut128(rt, d.newValue1(ssaop.OpDPDFromInt64To128, d128, v))
	case ssaop.OpCvt128DtoUint64:
		return d.dpdToUint64(d.dpdIn128(v))
	case ssaop.OpCvt128DtoInt64:
		// DCTFIX gives math.MinInt64 for a NaN and the contract 0.
		n := d.dpdIn128(v)
		hi, _ := d.dpdWords(n)
		r := d.newValue1(ssaop.OpDPDToInt64From128, i64, n)
		return d.newValue3(ssaop.OpCondSelect, i64, d.constInt64(i64, 0), r, d.dpdIsNaN(hi))
	}
	return nil
}

// isIntegral reports whether the decimal128 v is an integer converted to
// decimal128 (and so never a NaN).
func (d *dexp) isIntegral(v *ssa.Value) bool {
	for v.Op == ssaop.OpCopy && !d.integral[v.ID] {
		v = v.Args[0]
	}
	return d.integral[v.ID] || v.Op == ssaop.OpCvtInt64to128D || v.Op == ssaop.OpCvtUint64to128D
}

// zeroExtended reports whether the uint64 v is zero-extended from a
// narrower integer.
func zeroExtended(v *ssa.Value) bool {
	switch v.Op {
	case ssaop.OpZeroExt8to64, ssaop.OpZeroExt16to64, ssaop.OpZeroExt32to64:
		return true
	}
	return false
}

// dpdIn64 returns the native encoding of the decimal64 a.
func (d *dexp) dpdIn64(a *ssa.Value) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	return d.newValue2(ssaop.OpXor64, u64, d.newValue1(ssaop.OpCopy, u64, a), d.constInt64(u64, int64(bid.DPDZero64)))
}

// dpdOut64 returns the decimal64 of type t whose native encoding is x.
func (d *dexp) dpdOut64(t *types.Type, x *ssa.Value) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	return d.newValue1(ssaop.OpCopy, t, d.newValue2(ssaop.OpXor64, u64, x, d.constInt64(u64, int64(bid.DPDZero64))))
}

// dpdConst128 returns the native decimal128 whose words are hi and lo.
func (d *dexp) dpdConst128(hi, lo uint64) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	return d.dpdMake(d.constInt64(u64, int64(hi)), d.constInt64(u64, int64(lo)))
}

// dpdRoundTowardZero is the R<<2 | RMC of Round To FP Integer Without
// Inexact (DRINTN) for RoundTowardZero (Power ISA v3.1C, Book I, section
// 5.5.2, Figure 5.15).
const dpdRoundTowardZero = 0<<2 | 0b01

// dpdToUint64 converts the native decimal128 x to
// uint64, toward zero, as internal/bid's Uint64From128 does: 0 for a NaN,
// -Inf and a value below 0 once truncated, math.MaxUint64 for +Inf and a
// value of 2^64 or more. POWER has no unsigned DFP Convert To Fixed before
// ISA 3.1, so the value t truncated toward zero (DRINTNQ) and t - 2^63
// (DSUBQ) are each converted to int64 with DCTFIXQ, which saturates and
// gives math.MinInt64 for a NaN: a non-negative second is t at or above
// 2^63, offset (and saturated at math.MaxUint64 with it), and otherwise a
// non-negative first is t below 2^63. The subtraction is exact for every
// t below 2^64, an integer of at most 20 digits; a decimal64 is widened
// to decimal128 first, where its subtraction would round.
func (d *dexp) dpdToUint64(x *ssa.Value) *ssa.Value {
	u64, i64 := types.Types[types.TUINT64], types.Types[types.TINT64]
	d128 := types.Types[types.TDECIMAL128]
	boolT := types.Types[types.TBOOL]
	t := d.newValue1I(ssaop.OpDPDRoundToIntegral128, d128, dpdRoundTowardZero, x)
	two63, _ := bid.Pack128(false, bid.Uint128{Lo: 1 << 63}, 0)
	two63 = bid.DPDFromBID128(two63)
	sub := d.newValue2(ssaop.OpDPDSub128, d128, t, d.dpdConst128(two63.Hi, two63.Lo))
	a := d.newValue1(ssaop.OpDPDToInt64From128, i64, t)
	b := d.newValue1(ssaop.OpDPDToInt64From128, i64, sub)
	zero := d.constInt64(i64, 0)
	low := d.newValue3(ssaop.OpCondSelect, i64, a, zero, d.newValue2(ssaop.OpLeq64, boolT, zero, a))
	high := d.newValue2(ssaop.OpOr64, u64, d.newValue1(ssaop.OpCopy, u64, b), d.constInt64(u64, -1<<63))
	return d.newValue3(ssaop.OpCondSelect, u64, high, d.newValue1(ssaop.OpCopy, u64, low), d.newValue2(ssaop.OpLeq64, boolT, zero, b))
}

// dpdFromUint64 converts the uint64 x to decimal128. It converts x as an
// int64 to decimal128, exactly, and adds 2^64 when the int64 is negative:
// the sum x is exact in decimal128 and keeps the exponent 0 the contract
// gives, since the addend is 18446744073709551616E+0 or 0E+0. decimal64
// narrows this decimal128, which rounds once.
func (d *dexp) dpdFromUint64(x *ssa.Value, tt *types.Type) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	i64 := types.Types[types.TINT64]
	d128 := types.Types[types.TDECIMAL128]
	a := d.newValue1(ssaop.OpDPDFromInt64To128, d128, d.newValue1(ssaop.OpCopy, i64, x))
	two64, _ := bid.Pack128(false, bid.Uint128{Hi: 1}, 0)
	two64 = bid.DPDFromBID128(two64)
	// mask is all ones when x ≥ 2^63, and selects between 2^64 and 0E+0.
	mask := d.newValue2(ssaop.OpRsh64x64, i64, d.newValue1(ssaop.OpCopy, i64, x), d.constInt64(u64, 63))
	mask = d.newValue1(ssaop.OpCopy, u64, mask)
	ch := d.newValue2(ssaop.OpXor64, u64, d.constInt64(u64, int64(bid.DPDZero128Hi)),
		d.newValue2(ssaop.OpAnd64, u64, mask, d.constInt64(u64, int64(two64.Hi^bid.DPDZero128Hi))))
	cl := d.newValue2(ssaop.OpAnd64, u64, mask, d.constInt64(u64, int64(two64.Lo)))
	sum := d.newValue2(ssaop.OpDPDAdd128, d128, a, d.dpdMake(ch, cl))
	return d.dpdOut128(tt, sum)
}

// dpdNarrow converts the native decimal128 x to
// decimal64, as internal/bid's Narrow does. DRDPQ does all of it but for a
// NaN whose payload is 10^15 or more, which the contract makes zero and
// decNumber, and so QEMU, truncates to its low 15 digits instead. A NaN is
// therefore narrowed here, in GPRs, whatever the hardware does with it: the
// result has the operand's sign, the quiet NaN's combination field, no
// reserved bits, and the payload's low five declets if the other six are
// zero, which they are exactly when the payload is below 10^15 (no declet
// but 0 encodes the digits 000).
func (d *dexp) dpdNarrow(x *ssa.Value) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	boolT := types.Types[types.TBOOL]
	c := func(x uint64) *ssa.Value { return d.constInt64(u64, int64(x)) }
	hi, lo := d.dpdWords(x)
	r := d.newValue1(ssaop.OpDPDNarrow, u64, x)
	high := d.newValue2(ssaop.OpOr64, u64,
		d.newValue2(ssaop.OpAnd64, u64, hi, c(1<<46-1)),
		d.newValue2(ssaop.OpRsh64Ux64, u64, lo, c(50)))
	small := d.newValue2(ssaop.OpEq64, boolT, high, c(0))
	payload := d.newValue3(ssaop.OpCondSelect, u64, d.newValue2(ssaop.OpAnd64, u64, lo, c(1<<50-1)), c(0), small)
	nan := d.newValue2(ssaop.OpOr64, u64, d.newValue2(ssaop.OpAnd64, u64, hi, c(bid.SignMask64)), c(bid.NaN64))
	nan = d.newValue2(ssaop.OpOr64, u64, nan, payload)
	return d.newValue3(ssaop.OpCondSelect, u64, nan, r, d.dpdIsNaN(hi))
}
