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

// The decimal128 addition and subtraction: Add128D and Sub128D.

// ubdAddMaxGap is the largest exponent difference ubdAddWord3 takes.
const ubdAddMaxGap = 14

// add128 expands x + y, or x - y when sub.
func (d *dexp) add128(sub bool, x, y *ssa.Value) *ssa.Value {
	rt := d.v.Type
	if ir.DecimalDPD() {
		op := ssaop.OpDPDAdd128
		if sub {
			op = ssaop.OpDPDSub128
		}
		return d.dpdArith128(op, x, y)
	}
	if !ir.SoftwareDecimalFastPaths() {
		name := "dadd128"
		if sub {
			name = "dsub128"
		}
		return d.softOp128(name, x, y)
	}
	if ubdLevel() >= 2 {
		return d.ubdAddNarrow(sub, rt, x, y)
	}
	return d.ubdAddCall(sub, x, y)
}

// ubdAddCall calls the kernel's ties-to-even entry for x + y or x - y.
// The kernel negates y for x - y unless it is a NaN, which keeps its sign.
func (d *dexp) ubdAddCall(sub bool, x, y *ssa.Value) *ssa.Value {
	if sub {
		return d.ubdKernelOp128("ubdSubTTE128", x, y)
	}
	return d.ubdKernelOp128("ubdAddTTE128", x, y)
}

// dpdArith128 is the DPD op of x and y, between their native encodings.
func (d *dexp) dpdArith128(op ssaop.Op, x, y *ssa.Value) *ssa.Value {
	d128 := types.Types[types.TDECIMAL128]
	xn, yn := d.newValue1(ssaop.OpDPDNative128, d128, x), d.newValue1(ssaop.OpDPDNative128, d128, y)
	return d.newValue1(ssaop.OpDPDMemory128, d.v.Type, d.newValue2(op, d128, xn, yn))
}

// softOp128 calls the runtime's operator fn on two decimal128 values,
// passed and returned as BID words (softArgs128).
func (d *dexp) softOp128(fn string, x, y *ssa.Value) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	args := append(d.softArgs128(x), d.softArgs128(y)...)
	res := d.rtcall(d.f.Fe.Syslook(fn), []*types.Type{u64, u64}, args...)
	return d.softResult128(d.v.Type, res)
}

// softArgs128 returns the decimal128 x as the runtime takes it: its two
// words, high first, as BID bit patterns. A decimal value in SSA and in
// memory is its native encoding XORed with the native encoding of 0E+0,
// so that all bits clear is the zero value; XORing the high word again
// gives the native encoding, and the runtime converts a native DPD
// encoding to BID itself.
func (d *dexp) softArgs128(x *ssa.Value) []*ssa.Value {
	u64 := types.Types[types.TUINT64]
	zero128Hi := d.constInt64(u64, int64(ir.DecimalZero128Hi()))
	hi := d.newValue2(ssaop.OpXor64, u64, d.newValue1(ssaop.OpDecimal128Hi, u64, x), zero128Hi)
	return []*ssa.Value{hi, d.newValue1(ssaop.OpDecimal128Lo, u64, x)}
}

// softResult128 is the decimal128 of type t whose words, high first, the
// runtime returned in res (softArgs128 in reverse).
func (d *dexp) softResult128(t *types.Type, res []*ssa.Value) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	zero128Hi := d.constInt64(u64, int64(ir.DecimalZero128Hi()))
	return d.newValue2(ssaop.OpDecimal128Make, t, res[1], d.newValue2(ssaop.OpXor64, u64, res[0], zero128Hi))
}

// ubdKernelOp128 calls the kernel's entry fn on two decimal128 values. The
// kernel's UBD entries take the stored words as they are, low first, as
// they arrive in registers (internal/bid.UBD128). One call for every
// operand: the kernel's entry tests for word coefficients itself, first,
// as cheaply as a test here, which would cost every call site a second
// call sequence. The operator entries take no rounding direction: the
// operators round to nearest, ties to even.
func (d *dexp) ubdKernelOp128(fn string, x, y *ssa.Value) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	xhi, yhi := d.newValue1(ssaop.OpDecimal128Hi, u64, x), d.newValue1(ssaop.OpDecimal128Hi, u64, y)
	xlo, ylo := d.newValue1(ssaop.OpDecimal128Lo, u64, x), d.newValue1(ssaop.OpDecimal128Lo, u64, y)
	res := d.rtcall(d.f.Fe.Syslook(fn), []*types.Type{u64, u64}, xlo, xhi, ylo, yhi)
	return d.newValue2(ssaop.OpDecimal128Make, d.v.Type, res[0], res[1])
}

// ubdAddNarrow lowers x + y and x - y at ubdLevel 2: decimal128-go's add
// fast paths, its first level for x + y (d128_add_rnd_ctxnull's fast entry)
// and its second for x - y (the first test of d128_add_slow_rnd_ctxnull),
// narrowed to operands whose coefficients fit the low word. Every other
// pair is the kernel call.
//
// The guard is one test: the high words are equal (one qExp, one sign) and
// x's holds no coefficient bits, (xh ^ yh) | xh<<15 == 0. That also
// excludes the specials, whose coefficients have the 0x1F prefix in the
// high word.
//
// x + y: the coefficients add with a carry into the high word, below 2^65
// and so below 10^34: exact. x - y of one sign is an effective subtraction:
// the low words subtract, a borrow means |y| > |x|, so the difference is
// negated and the sign flipped; an exact zero is +0 (IEEE 754-2019 clause
// 6.3, ties to even). The qExp and sign ride along in xh.
func (d *dexp) ubdAddNarrow(sub bool, rt *types.Type, x, y *ssa.Value) *ssa.Value {
	result := &dvar{"ubdadd1"}
	u64, boolT := types.Types[types.TUINT64], types.Types[types.TBOOL]
	zero := d.constInt64(u64, 0)
	xh, yh := d.newValue1(ssaop.OpDecimal128Hi, u64, x), d.newValue1(ssaop.OpDecimal128Hi, u64, y)
	xl, yl := d.newValue1(ssaop.OpDecimal128Lo, u64, x), d.newValue1(ssaop.OpDecimal128Lo, u64, y)
	guard := d.newValue2(ssaop.OpOr64, u64, d.newValue2(ssaop.OpXor64, u64, xh, yh),
		d.newValue2(ssaop.OpLsh64x64, u64, xh, d.constInt64(u64, 64-bid.UBDExpShift+1)))

	bSlow := d.f.NewBlock(block.BlockPlain)
	bAfter := d.f.NewBlock(block.BlockPlain)
	fast := d.newValue2(ssaop.OpEq64, boolT, guard, zero)
	b := d.endBlock()
	b.Kind = block.BlockIf
	b.SetControl(fast)
	if ubdLevel3() {
		// Lay level 3's promoted paths out of line, so that the fast
		// path runs as at level 2.
		b.Likely = ssa.BranchLikely
	}
	bFast := d.f.NewBlock(block.BlockPlain)
	b.AddEdgeTo(bFast)
	b.AddEdgeTo(bSlow)
	d.startBlock(bFast)
	if !sub {
		sum := d.newValue3(ssaop.OpAdd64carry, types.NewTuple(u64, u64), xl, yl, zero)
		hi := d.newValue1(ssaop.OpSelect0, u64, d.newValue3(ssaop.OpAdd64carry, types.NewTuple(u64, u64), xh, zero, d.newValue1(ssaop.OpSelect1, u64, sum)))
		d.vars[result] = d.newValue2(ssaop.OpDecimal128Make, rt, d.newValue1(ssaop.OpSelect0, u64, sum), hi)
	} else {
		diff := d.newValue3(ssaop.OpSub64borrow, types.NewTuple(u64, u64), xl, yl, zero)
		m := d.newValue2(ssaop.OpSub64, u64, zero, d.newValue1(ssaop.OpSelect1, u64, diff)) // all ones on a borrow
		lo := d.newValue2(ssaop.OpSub64, u64, d.newValue2(ssaop.OpXor64, u64, d.newValue1(ssaop.OpSelect0, u64, diff), m), m)
		hi := d.newValue2(ssaop.OpXor64, u64, xh, d.newValue2(ssaop.OpAnd64, u64, m, d.constInt64(u64, bid.UBDSignHi)))
		cancelled := d.newValue2(ssaop.OpEq64, boolT, lo, zero)
		hi = d.newValue3(ssaop.OpCondSelect, u64, d.newValue2(ssaop.OpAnd64, u64, hi, d.constInt64(u64, ^int64(bid.UBDSignHi))), hi, cancelled)
		d.vars[result] = d.newValue2(ssaop.OpDecimal128Make, rt, lo, hi)
	}
	d.endBlock().AddEdgeTo(bAfter)

	d.startBlock(bSlow)
	if ubdLevel3() {
		d.vars[result] = d.ubdAddWord3(sub, rt, x, y, xh, yh, xl, yl)
	} else {
		d.vars[result] = d.ubdAddCall(sub, x, y)
	}
	d.endBlock().AddEdgeTo(bAfter)
	d.startBlock(bAfter)
	return d.variable(result, rt)
}

// ubdAddWord3 lowers x + y and x - y at ubdLevel 3 where level 2's guard
// has failed (ubdAddNarrow): the word path of the kernel's ubdAddTTE128,
// for a pair of one-word coefficients, the ties-to-even entries' first
// path. x - y is x + (-y): a word is not a NaN, so y's sign is flipped as
// it is.
//
//   - One exponent: level 2 took one sign (x + y) or an effective
//     subtraction (x - y), so what is left is the other: for x + y the
//     difference of the low words, the one that did not borrow chosen by
//     a select, the sign flipped by the borrow and an exact zero +0; for
//     x - y the sum, an add and its carry.
//   - Exponents 1 to 14 apart: a, the operand with the larger exponent,
//     is scaled by 10^gap, one 64×64 multiply from the table, and b added
//     or subtracted. Which operand is a goes with the data's kind (an
//     amount and a rate, a total and an amount), so it is a branch, not
//     a select: a select would put the comparison of the high words on
//     the running total's dependency chain, ahead of the multiply. A
//     difference that borrows out of the high word is b's magnitude
//     less a's, the sign flipped; an exact zero is +0. The result is at
//     b's exponent, the preferred one, and needs no test: a and b are
//     below 2^64 and 10^14 + 1 is below 2^48, so a × 10^gap + b is below
//     2^112 < 10^34, and a difference no larger. The BID-derived add of
//     the former level 3 had the same bound for the same reason
//     (ubdAddMaxGap).
//
// Every other pair (a two-word coefficient, a special, exponents more than
// 14 apart) is the kernel call.
func (d *dexp) ubdAddWord3(sub bool, rt *types.Type, x, y, xh, yh, xl, yl *ssa.Value) *ssa.Value {
	u := d.newUBD3("ubdadd3")
	u64, boolT := types.Types[types.TUINT64], types.Types[types.TBOOL]
	tup := types.NewTuple(u64, u64)
	zero := d.constInt64(u64, 0)
	c := func(v int64) *ssa.Value { return d.constInt64(u64, v) }
	signHi := c(bid.UBDSignHi)
	signBit := func(h *ssa.Value) *ssa.Value { // 0 or 1
		return d.newValue2(ssaop.OpAnd64, u64, d.newValue2(ssaop.OpRsh64Ux64, u64, h, c(bid.UBDSignShift)), c(1))
	}
	// Both coefficients one word: no coefficient bits in either high word,
	// which also excludes the specials.
	words := d.newValue2(ssaop.OpLsh64x64, u64, d.newValue2(ssaop.OpOr64, u64, xh, yh), c(64-bid.UBDExpShift+1))
	u.guard(d.newValue2(ssaop.OpEq64, boolT, words, zero), u.call)
	if sub {
		yh = d.newValue2(ssaop.OpXor64, u64, yh, signHi)
	}
	sameExp := d.newValue2(ssaop.OpEq64, boolT, d.newValue2(ssaop.OpRsh64Ux64, u64, d.newValue2(ssaop.OpXor64, u64, xh, yh), c(bid.UBDExpShift)), zero)
	bSame, bGap := u.branch(sameExp)

	d.startBlock(bSame)
	if !sub {
		// Opposite signs.
		diff := d.newValue3(ssaop.OpSub64borrow, tup, xl, yl, zero)
		lo, bw := d.newValue1(ssaop.OpSelect0, u64, diff), d.newValue1(ssaop.OpSelect1, u64, diff)
		borrowed := d.newValue2(ssaop.OpNeq64, boolT, bw, zero)
		lo = d.newValue3(ssaop.OpCondSelect, u64, d.newValue2(ssaop.OpSub64, u64, yl, xl), lo, borrowed)
		nonzero := d.newValue1(ssaop.OpZeroExt8to64, u64, d.newValue1(ssaop.OpCvtBoolToUint8, types.Types[types.TUINT8], d.newValue2(ssaop.OpNeq64, boolT, lo, zero)))
		sign := d.newValue2(ssaop.OpAnd64, u64, d.newValue2(ssaop.OpXor64, u64, signBit(xh), bw), nonzero)
		hi := d.newValue2(ssaop.OpOr64, u64, d.newValue2(ssaop.OpAnd64, u64, xh, c(^int64(bid.UBDSignHi))), d.newValue2(ssaop.OpLsh64x64, u64, sign, c(bid.UBDSignShift)))
		u.done(d.newValue2(ssaop.OpDecimal128Make, rt, lo, hi))
	} else {
		// One sign after the flip: the sum.
		sum := d.newValue3(ssaop.OpAdd64carry, tup, xl, yl, zero)
		hi := d.newValue2(ssaop.OpOr64, u64, xh, d.newValue1(ssaop.OpSelect1, u64, sum))
		u.done(d.newValue2(ssaop.OpDecimal128Make, rt, d.newValue1(ssaop.OpSelect0, u64, sum), hi))
	}

	// Exponents apart: a has the larger (qExp is the high word's top bits,
	// and the exponents differ, so the signed order of the high words is
	// theirs).
	d.startBlock(bGap)
	ah, al, bh, bl := &dvar{"ubdadd4ah"}, &dvar{"ubdadd4al"}, &dvar{"ubdadd4bh"}, &dvar{"ubdadd4bl"}
	bSwap, bKeep := u.branch(d.newValue2(ssaop.OpLess64, boolT, xh, yh))
	bOrdered := d.f.NewBlock(block.BlockPlain)
	for _, p := range []struct {
		b              *ssa.Block
		hA, lA, hB, lB *ssa.Value
	}{{bSwap, yh, yl, xh, xl}, {bKeep, xh, xl, yh, yl}} {
		d.startBlock(p.b)
		d.vars[ah], d.vars[al], d.vars[bh], d.vars[bl] = p.hA, p.lA, p.hB, p.lB
		d.endBlock().AddEdgeTo(bOrdered)
	}
	d.startBlock(bOrdered)
	aH, aL, bH, bL := d.variable(ah, u64), d.variable(al, u64), d.variable(bh, u64), d.variable(bl, u64)
	shift := c(bid.UBDExpShift)
	gap := d.newValue2(ssaop.OpSub64, u64, d.newValue2(ssaop.OpRsh64x64, u64, aH, shift), d.newValue2(ssaop.OpRsh64x64, u64, bH, shift))
	u.guard(d.newValue2(ssaop.OpLeq64U, boolT, gap, c(ubdAddMaxGap)), u.call)
	ptrT := types.NewPtr(u64)
	table := d.newValue1A(ssaop.OpAddr, ptrT, d.f.Fe.Syslook("decimalAddPowers"), d.sbValue())
	power := d.rawLoad(u64, d.newValue2(ssaop.OpAddPtr, ptrT, table, d.newValue2(ssaop.OpMul64, u64, gap, c(bidWordBytes))))
	prod := d.newValue2(ssaop.OpMul64uhilo, tup, aL, power)
	phi, plo := d.newValue1(ssaop.OpSelect0, u64, prod), d.newValue1(ssaop.OpSelect1, u64, prod)
	sameSign := d.newValue2(ssaop.OpEq64, boolT, d.newValue2(ssaop.OpAnd64, u64, d.newValue2(ssaop.OpXor64, u64, aH, bH), signHi), zero)
	rlo, rhi, rsign := &dvar{"ubdadd4lo"}, &dvar{"ubdadd4hi"}, &dvar{"ubdadd4sign"}
	bAdd, bSub := u.branch(sameSign)
	bCheck := d.f.NewBlock(block.BlockPlain)

	d.startBlock(bAdd)
	sum := d.newValue3(ssaop.OpAdd64carry, tup, plo, bL, zero)
	d.vars[rlo] = d.newValue1(ssaop.OpSelect0, u64, sum)
	d.vars[rhi] = d.newValue2(ssaop.OpAdd64, u64, phi, d.newValue1(ssaop.OpSelect1, u64, sum))
	d.vars[rsign] = signBit(aH)
	d.endBlock().AddEdgeTo(bCheck)

	d.startBlock(bSub)
	diff := d.newValue3(ssaop.OpSub64borrow, tup, plo, bL, zero)
	dlo := d.newValue1(ssaop.OpSelect0, u64, diff)
	h := d.newValue3(ssaop.OpSub64borrow, tup, phi, zero, d.newValue1(ssaop.OpSelect1, u64, diff))
	dhi, bw := d.newValue1(ssaop.OpSelect0, u64, h), d.newValue1(ssaop.OpSelect1, u64, h)
	// A borrow out of the high word: a × 10^gap is below 2^64 and below
	// b, and the difference is b's magnitude less it, with b's sign.
	under := d.newValue2(ssaop.OpNeq64, boolT, bw, zero)
	lo := d.newValue3(ssaop.OpCondSelect, u64, d.newValue1(ssaop.OpNeg64, u64, dlo), dlo, under)
	hi := d.newValue3(ssaop.OpCondSelect, u64, zero, dhi, under)
	sign := d.newValue2(ssaop.OpXor64, u64, signBit(aH), bw)
	nonzero := d.newValue1(ssaop.OpZeroExt8to64, u64, d.newValue1(ssaop.OpCvtBoolToUint8, types.Types[types.TUINT8],
		d.newValue2(ssaop.OpNeq64, boolT, d.newValue2(ssaop.OpOr64, u64, hi, lo), zero)))
	d.vars[rlo], d.vars[rhi], d.vars[rsign] = lo, hi, d.newValue2(ssaop.OpAnd64, u64, sign, nonzero)
	d.endBlock().AddEdgeTo(bCheck)

	d.startBlock(bCheck)
	Lo, Hi, Sign := d.variable(rlo, u64), d.variable(rhi, u64), d.variable(rsign, u64)
	header := d.newValue2(ssaop.OpOr64, u64, d.newValue2(ssaop.OpAnd64, u64, bH, c(^int64(bid.UBDSignHi))),
		d.newValue2(ssaop.OpOr64, u64, d.newValue2(ssaop.OpLsh64x64, u64, Sign, c(bid.UBDSignShift)), Hi))
	u.done(d.newValue2(ssaop.OpDecimal128Make, rt, Lo, header))

	return u.finish(rt, func() *ssa.Value { return d.ubdAddCall(sub, x, y) })
}
