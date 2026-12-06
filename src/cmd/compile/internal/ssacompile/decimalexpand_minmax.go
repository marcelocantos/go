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

// The language's min and max of two decimal128 values: Min128D and
// Max128D. ssagen folds min and max of more operands into pairs.

// minMax128 expands min(x, y), or max(x, y) when isMax.
func (d *dexp) minMax128(isMax bool, x, y *ssa.Value) *ssa.Value {
	rt := d.v.Type
	if ir.DecimalDPD() {
		return d.dpdMinMax128(isMax, rt, x, y)
	}
	if !ubdKernelDirect(d.f) {
		name := "dmin128"
		if isMax {
			name = "dmax128"
		}
		return d.softOp128(name, x, y)
	}
	if ubdLevel3() {
		return d.ubdMinMax3(isMax, rt, x, y)
	}
	return d.ubdMinMaxCall(isMax, x, y)
}

// ubdMinMaxCall calls the kernel's ubdMin128 or ubdMax128.
func (d *dexp) ubdMinMaxCall(isMax bool, x, y *ssa.Value) *ssa.Value {
	if isMax {
		return d.ubdKernelOp128("ubdMax128", x, y)
	}
	return d.ubdKernelOp128("ubdMin128", x, y)
}

// ubdMinMax3 is the language's min (or max, if isMax) of x and y at
// ubdLevel 3: one exponent and one sign, as level 2 compares them, and
// then the kernel's ubdMin128 and ubdMax128 for a pair of one-word
// coefficients at most 19 places apart (ubdWordOrder) that are not equal:
// the lesser or the greater operand, chosen by selects. Equal values (-0
// and +0, members of one cohort, one pattern twice) and every other pair
// are the kernel call, whose totalOrder decides them.
func (d *dexp) ubdMinMax3(isMax bool, rt *types.Type, x, y *ssa.Value) *ssa.Value {
	u := d.newUBD3("ubdminmax3")
	u64, boolT := types.Types[types.TUINT64], types.Types[types.TBOOL]
	zero := d.constInt64(u64, 0)
	xh, yh := d.newValue1(ssaop.OpDecimal128Hi, u64, x), d.newValue1(ssaop.OpDecimal128Hi, u64, y)
	xl, yl := d.newValue1(ssaop.OpDecimal128Lo, u64, x), d.newValue1(ssaop.OpDecimal128Lo, u64, y)
	c := func(v int64) *ssa.Value { return d.constInt64(u64, v) }
	// One exponent, one sign, one-word coefficients (level 2's comparison
	// guard): the low words order the values, reversed for a negative
	// sign by XORing both with the sign mask; equal low words are one
	// pattern, and the result is x.
	sameGuard := d.newValue2(ssaop.OpOr64, u64, d.newValue2(ssaop.OpXor64, u64, xh, yh),
		d.newValue2(ssaop.OpLsh64x64, u64, xh, c(64-bid.UBDExpShift+1)))
	bSame, bGeneral := u.branchLikely(d.newValue2(ssaop.OpEq64, boolT, sameGuard, zero), ssa.BranchLikely)
	d.startBlock(bSame)
	m := d.newValue2(ssaop.OpRsh64x64, u64, d.newValue2(ssaop.OpLsh64x64, u64, xh, c(64-bid.UBDExpShift)), c(63))
	xo, yo := d.newValue2(ssaop.OpXor64, u64, xl, m), d.newValue2(ssaop.OpXor64, u64, yl, m)
	takeY := d.newValue2(ssaop.OpLess64U, boolT, yo, xo) // min: y < x
	if isMax {
		takeY = d.newValue2(ssaop.OpLess64U, boolT, xo, yo)
	}
	u.done(d.newValue2(ssaop.OpDecimal128Make, rt, d.newValue3(ssaop.OpCondSelect, u64, yl, xl, takeY), xh))
	d.startBlock(bGeneral)
	less, _ := d.ubdWordOrder(u, xh, yh, xl, yl)
	lt, gt := less(true), less(false)
	u.guard(d.newValue2(ssaop.OpNeq64, boolT, d.newValue2(ssaop.OpOr64, u64, lt, gt), zero), u.call)
	takeX := lt // min: x when x < y
	if isMax {
		takeX = gt
	}
	pick := d.newValue2(ssaop.OpNeq64, boolT, takeX, zero)
	lo := d.newValue3(ssaop.OpCondSelect, u64, xl, yl, pick)
	hi := d.newValue3(ssaop.OpCondSelect, u64, xh, yh, pick)
	u.done(d.newValue2(ssaop.OpDecimal128Make, rt, lo, hi))
	return u.finish(rt, func() *ssa.Value { return d.ubdMinMaxCall(isMax, x, y) })
}

// dpdMinMax128 is the built-in min (or max, if isMax) of the decimal128s x
// and y, as internal/bid's Min128 and Max128 define it. If either is a NaN the result
// is the NaN that "NaN results" chooses, made quiet, which is what DADD of
// the two operands gives; that path is a branch, since NaNs are rare.
// Otherwise the result is the lesser (greater) by value with -0 below +0,
// and of two equal in value and sign, members of one cohort, the one
// totalOrder puts first (last): for positive values the smaller exponent
// first, for negative values the larger. Divergence: Min64 also
// canonicalizes x, but every DPD encoding is canonical in value, and a
// redundant declet survives only from unsafe memory, so the result is the
// operand's encoding as it is.
func (d *dexp) dpdMinMax128(isMax bool, rt *types.Type, x, y *ssa.Value) *ssa.Value {
	result := &dvar{"dpdminmax"}
	boolT := types.Types[types.TBOOL]
	xn, yn := d.dpdIn128(x), d.dpdIn128(y)
	xh, xl := d.dpdWords(xn)
	yh, yl := d.dpdWords(yn)
	nan := d.newValue2(ssaop.OpOrB, boolT, d.dpdIsNaN(xh), d.dpdIsNaN(yh))

	b := d.endBlock()
	b.Kind = block.BlockIf
	b.SetControl(nan)
	b.Likely = ssa.BranchUnlikely
	bNaN := d.f.NewBlock(block.BlockPlain)
	bNum := d.f.NewBlock(block.BlockPlain)
	bAfter := d.f.NewBlock(block.BlockPlain)

	b.AddEdgeTo(bNaN)
	d.startBlock(bNaN)
	d.vars[result] = d.dpdOut128(rt, d.newValue2(ssaop.OpDPDAdd128, types.Types[types.TDECIMAL128], xn, yn))
	d.endBlock()
	bNaN.AddEdgeTo(bAfter)

	b.AddEdgeTo(bNum)
	d.startBlock(bNum)
	// For min, take y when y < x, or when they are equal and y is -0 and
	// x is +0. For max, swap the roles in both tests.
	eq := d.newValue2(ssaop.OpDPDEq128, boolT, xn, yn)
	var below, signs *ssa.Value
	sx, sy := d.dpdSignbit(xh), d.dpdSignbit(yh)
	if isMax {
		below = d.newValue2(ssaop.OpDPDLess128, boolT, xn, yn)
		signs = d.newValue2(ssaop.OpAndB, boolT, sx, d.newValue1(ssaop.OpNot, boolT, sy))
	} else {
		below = d.newValue2(ssaop.OpDPDLess128, boolT, yn, xn)
		signs = d.newValue2(ssaop.OpAndB, boolT, sy, d.newValue1(ssaop.OpNot, boolT, sx))
	}
	// Members of one cohort: equal, of one sign, with y's exponent the one
	// totalOrder wants. The exponents are read from the DPD words; two
	// infinities of one sign, whose words hold no exponent, give either.
	ex, ey := d.dpdExponent128(xh), d.dpdExponent128(yh)
	and2 := func(a, b *ssa.Value) *ssa.Value { return d.newValue2(ssaop.OpAndB, boolT, a, b) }
	or2 := func(a, b *ssa.Value) *ssa.Value { return d.newValue2(ssaop.OpOrB, boolT, a, b) }
	pos, neg := d.newValue1(ssaop.OpNot, boolT, sx), sx
	ySmaller := d.newValue2(ssaop.OpLess64, boolT, ey, ex)
	yLarger := d.newValue2(ssaop.OpLess64, boolT, ex, ey)
	// For min, y wins if totalOrder puts it first: the smaller exponent of
	// positive values, the larger of negative ones. For max, if it puts it
	// last.
	yWins := or2(and2(pos, ySmaller), and2(neg, yLarger))
	if isMax {
		yWins = or2(and2(pos, yLarger), and2(neg, ySmaller))
	}
	sameSign := d.newValue2(ssaop.OpEqB, boolT, sx, sy)
	cohort := and2(eq, and2(sameSign, yWins))
	pickY := d.newValue2(ssaop.OpOrB, boolT, below, d.newValue2(ssaop.OpOrB, boolT, d.newValue2(ssaop.OpAndB, boolT, eq, signs), cohort))
	u64 := types.Types[types.TUINT64]
	hi := d.newValue3(ssaop.OpCondSelect, u64, yh, xh, pickY)
	lo := d.newValue3(ssaop.OpCondSelect, u64, yl, xl, pickY)
	d.vars[result] = d.dpdOut128(rt, d.dpdMake(hi, lo))
	d.endBlock()
	bNum.AddEdgeTo(bAfter)

	d.startBlock(bAfter)
	return d.variable(result, rt)
}

// dpdWords returns the high and low words of the decimal128 x.
func (d *dexp) dpdWords(x *ssa.Value) (hi, lo *ssa.Value) {
	u64 := types.Types[types.TUINT64]
	return d.newValue1(ssaop.OpDecimal128Hi, u64, x), d.newValue1(ssaop.OpDecimal128Lo, u64, x)
}

// dpdMake returns the decimal128 whose words are hi and lo.
func (d *dexp) dpdMake(hi, lo *ssa.Value) *ssa.Value {
	return d.newValue2(ssaop.OpDecimal128Make, types.Types[types.TDECIMAL128], lo, hi)
}

// dpdIn128 returns the native encoding of the decimal128 a.
func (d *dexp) dpdIn128(a *ssa.Value) *ssa.Value {
	return d.newValue1(ssaop.OpDPDNative128, types.Types[types.TDECIMAL128], a)
}

// dpdOut128 returns the decimal128 of type t whose native encoding is x.
func (d *dexp) dpdOut128(t *types.Type, x *ssa.Value) *ssa.Value {
	return d.newValue1(ssaop.OpDPDMemory128, t, x)
}

// dpdIsNaN reports whether the native word w holding the combination field
// is a NaN's: bits 58 to 62 are 11111 in DPD as in BID.
func (d *dexp) dpdIsNaN(w *ssa.Value) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	m := d.constInt64(u64, int64(bid.NaN64))
	return d.newValue2(ssaop.OpEq64, types.Types[types.TBOOL], d.newValue2(ssaop.OpAnd64, u64, w, m), m)
}

func (d *dexp) dpdSignbit(w *ssa.Value) *ssa.Value {
	return d.newValue2(ssaop.OpLess64, types.Types[types.TBOOL], d.newValue1(ssaop.OpCopy, types.Types[types.TINT64], w), d.constInt64(types.Types[types.TINT64], 0))
}

// dpdExponent128 and dpdExponent64 return the biased exponent of the
// finite DPD decimal128 (decimal64) whose high (only) word is w: the two leading bits from the combination field (bits
// 62 to 58), from its first two bits unless those are 11 and then from its
// next two, and the exponent continuation below it, 8 bits for decimal64
// and 12 for decimal128 (IEEE 754-2019 clause 3.5.2).
func (d *dexp) dpdExponent128(w *ssa.Value) *ssa.Value {
	u64, i64 := types.Types[types.TUINT64], types.Types[types.TINT64]
	boolT := types.Types[types.TBOOL]
	shr := func(v *ssa.Value, n int64) *ssa.Value {
		return d.newValue2(ssaop.OpRsh64Ux64, u64, v, d.constInt64(u64, n))
	}
	and := func(v *ssa.Value, m int64) *ssa.Value {
		return d.newValue2(ssaop.OpAnd64, u64, v, d.constInt64(u64, m))
	}
	const combShift = 58
	g := and(shr(w, combShift), 31)
	first, second := shr(g, 3), and(shr(g, 1), 3)
	lead := d.newValue3(ssaop.OpCondSelect, u64, second, first,
		d.newValue2(ssaop.OpEq64, boolT, first, d.constInt64(u64, 3)))
	contBits := int64(12)
	cont := and(shr(w, combShift-contBits), 1<<contBits-1)
	e := d.newValue2(ssaop.OpOr64, u64, d.newValue2(ssaop.OpLsh64x64, u64, lead, d.constInt64(u64, contBits)), cont)
	return d.newValue1(ssaop.OpCopy, i64, e)
}
