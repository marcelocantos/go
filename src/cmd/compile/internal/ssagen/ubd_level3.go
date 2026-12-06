// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssagen

import (
	"internal/bid"

	"cmd/compile/internal/ir"
	"cmd/compile/internal/ssa"
	"cmd/compile/internal/ssa/block"
	"cmd/compile/internal/ssa/ssaop"
	"cmd/compile/internal/types"
)

// ubdLevel 3: the kernel's own first paths, promoted inline one at a time
// behind level 2's, for 64-bit coefficients. Each is the kernel leaf's
// code for the operand pairs it settles, so that it gives the kernel's
// result by construction, and every other pair is the kernel call.

// ubd3 holds the blocks of one level-3 lowering: the kernel call that
// every refused pair reaches, and the join where the result is read.
type ubd3 struct {
	s           *state
	res         *ir.Name
	call, after *ssa.Block
}

func (s *state) newUBD3(name string) *ubd3 {
	return &ubd3{s: s, res: ssaMarker(name), call: s.f.NewBlock(block.BlockPlain), after: s.f.NewBlock(block.BlockPlain)}
}

// guard continues in a new block where cond holds and sends the rest to
// otherwise.
func (u *ubd3) guard(cond *ssa.Value, otherwise *ssa.Block) {
	s := u.s
	b := s.endBlock()
	b.Kind = block.BlockIf
	b.SetControl(cond)
	next := s.f.NewBlock(block.BlockPlain)
	b.AddEdgeTo(next)
	b.AddEdgeTo(otherwise)
	s.startBlock(next)
}

// branch ends the current block in a two-way branch on cond and returns
// the blocks for true and false.
func (u *ubd3) branch(cond *ssa.Value) (yes, no *ssa.Block) {
	return u.branchLikely(cond, ssa.BranchUnknown)
}

// branchLikely is branch with the prediction for cond.
func (u *ubd3) branchLikely(cond *ssa.Value, likely ssa.BranchPrediction) (yes, no *ssa.Block) {
	s := u.s
	b := s.endBlock()
	b.Kind = block.BlockIf
	b.SetControl(cond)
	b.Likely = likely
	yes, no = s.f.NewBlock(block.BlockPlain), s.f.NewBlock(block.BlockPlain)
	b.AddEdgeTo(yes)
	b.AddEdgeTo(no)
	return yes, no
}

// done makes v the result of the current block and ends it at the join.
func (u *ubd3) done(v *ssa.Value) {
	u.s.vars[u.res] = v
	u.s.endBlock().AddEdgeTo(u.after)
}

// finish emits the kernel call, built by call, and returns the result at
// the join.
func (u *ubd3) finish(rt *types.Type, call func() *ssa.Value) *ssa.Value {
	s := u.s
	s.startBlock(u.call)
	u.done(call())
	s.startBlock(u.after)
	r := s.variable(u.res, rt)
	delete(s.vars, u.res)
	return r
}

// ubdWordOrder emits the guards of the level-3 word comparison (the
// kernel's ubdCmpWord; decimal expand has its own copy for the
// comparisons), which send every other pair to u's call, and returns the
// orders of x and y: less(true) is 1 when x < y, else 0, less(false) the
// same for y < x, and equal() whether x == y.
func (s *state) ubdWordOrder(u *ubd3, xh, yh, xl, yl *ssa.Value) (less func(xFirst bool) *ssa.Value, equal func() *ssa.Value) {
	u64, boolT := types.Types[types.TUINT64], types.Types[types.TBOOL]
	tup := types.NewTuple(u64, u64)
	zero := s.constInt64(u64, 0)
	c := func(v int64) *ssa.Value { return s.constInt64(u64, v) }
	or := func(a, b *ssa.Value) *ssa.Value { return s.newValue2(ssaop.OpOr64, u64, a, b) }
	xor := func(a, b *ssa.Value) *ssa.Value { return s.newValue2(ssaop.OpXor64, u64, a, b) }
	sel := func(a, b, cond *ssa.Value) *ssa.Value { return s.newValue3(ssaop.OpCondSelect, u64, a, b, cond) }
	notB := func(a *ssa.Value) *ssa.Value { return s.newValue1(ssaop.OpNot, boolT, a) }
	words := s.newValue2(ssaop.OpLsh64x64, u64, or(xh, yh), c(64-bid.UBDExpShift+1))
	u.guard(s.newValue2(ssaop.OpEq64, boolT, words, zero), u.call)
	shift := c(bid.UBDExpShift)
	gap := s.newValue2(ssaop.OpSub64, u64, s.newValue2(ssaop.OpRsh64x64, u64, xh, shift), s.newValue2(ssaop.OpRsh64x64, u64, yh, shift))
	yIsA := s.newValue2(ssaop.OpLess64, boolT, gap, zero) // y has the larger exponent
	g := sel(s.newValue1(ssaop.OpNeg64, u64, gap), gap, yIsA)
	u.guard(s.newValue2(ssaop.OpLeq64U, boolT, g, c(bidMaxWordPower)), u.call)
	ptrT := types.NewPtr(u64)
	table := s.newValue1A(ssaop.OpAddr, ptrT, bidComparePowers, s.sb)
	power := s.rawLoad(u64, s.newValue2(ssaop.OpAddPtr, ptrT, table, s.newValue2(ssaop.OpMul64, u64, g, c(bidWordBytes))))
	a, b := sel(yl, xl, yIsA), sel(xl, yl, yIsA)
	prod := s.newValue2(ssaop.OpMul64uhilo, tup, a, power)
	phi, plo := s.newValue1(ssaop.OpSelect0, u64, prod), s.newValue1(ssaop.OpSelect1, u64, prod)
	// borrow is 1 when (xh, xl) < (yh, yl), else 0. The orders are kept
	// as 0 or 1 in a word and chosen by CondSelect on words, which both
	// targets lower to a conditional select; a bool is formed once, at
	// the end (a CondSelect of bools has no lowering on amd64).
	borrow := func(xh, xl, yh, yl *ssa.Value) *ssa.Value {
		d := s.newValue3(ssaop.OpSub64borrow, tup, xl, yl, zero)
		d = s.newValue3(ssaop.OpSub64borrow, tup, xh, yh, s.newValue1(ssaop.OpSelect1, u64, d))
		return s.newValue1(ssaop.OpSelect1, u64, d)
	}
	negX := s.newValue2(ssaop.OpNeq64, boolT, s.newValue2(ssaop.OpAnd64, u64, xh, c(bid.UBDSignHi)), zero)
	signsDiffer := s.newValue2(ssaop.OpNeq64, boolT, s.newValue2(ssaop.OpAnd64, u64, xor(xh, yh), c(bid.UBDSignHi)), zero)
	notBothZero := s.newValue2(ssaop.OpNeq64, boolT, or(xl, yl), zero)
	// x before y, 1 or 0, adjusted for the sign: with one sign, x < y is
	// |x| < |y| for a positive sign and |y| < |x| for a negative one, and
	// |x| < |y| is P < b when x is a, P > b when y is.
	less = func(xFirst bool) *ssa.Value { // x < y, or y < x when !xFirst
		pLess, pMore := borrow(phi, plo, zero, b), borrow(zero, b, phi, plo)
		flip := s.newValue2(ssaop.OpNeqB, boolT, yIsA, negX)
		if !xFirst {
			flip = notB(flip)
		}
		same := sel(pMore, pLess, flip)
		// Signs that differ: the negative one is less, unless both are 0.
		first := negX
		if !xFirst {
			first = notB(negX)
		}
		diff := sel(s.newValue1(ssaop.OpZeroExt8to64, u64, s.newValue1(ssaop.OpCvtBoolToUint8, types.Types[types.TUINT8],
			s.newValue2(ssaop.OpAndB, boolT, first, notBothZero))), same, signsDiffer)
		return diff
	}
	equal = func() *ssa.Value {
		// One sign and P == b, or both zero.
		eqMag := s.newValue2(ssaop.OpEq64, boolT, or(phi, xor(plo, b)), zero)
		return s.newValue2(ssaop.OpOrB, boolT, s.newValue2(ssaop.OpAndB, boolT, notB(signsDiffer), eqMag), notB(notBothZero))
	}
	return less, equal
}

// ubdMinMax3 is the language's min (op OMIN) or max of x and y at
// ubdLevel 3: one exponent and one sign, as level 2 compares them, and
// then the kernel's ubdMin128 and ubdMax128 for a pair of one-word
// coefficients at most 19 places apart (ubdWordOrder) that are not equal:
// the lesser or the greater operand, chosen by selects. Equal values (-0
// and +0, members of one cohort, one pattern twice) and every other pair
// are the kernel call, whose totalOrder decides them.
func (s *state) ubdMinMax3(op ir.Op, rt *types.Type, x, y *ssa.Value) *ssa.Value {
	u := s.newUBD3("ubdminmax3")
	u64, boolT := types.Types[types.TUINT64], types.Types[types.TBOOL]
	zero := s.constInt64(u64, 0)
	xh, yh := s.newValue1(ssaop.OpDecimal128Hi, u64, x), s.newValue1(ssaop.OpDecimal128Hi, u64, y)
	xl, yl := s.newValue1(ssaop.OpDecimal128Lo, u64, x), s.newValue1(ssaop.OpDecimal128Lo, u64, y)
	c := func(v int64) *ssa.Value { return s.constInt64(u64, v) }
	// One exponent, one sign, one-word coefficients (level 2's comparison
	// guard): the low words order the values, reversed for a negative
	// sign by XORing both with the sign mask; equal low words are one
	// pattern, and the result is x.
	sameGuard := s.newValue2(ssaop.OpOr64, u64, s.newValue2(ssaop.OpXor64, u64, xh, yh),
		s.newValue2(ssaop.OpLsh64x64, u64, xh, c(64-bid.UBDExpShift+1)))
	bSame, bGeneral := u.branchLikely(s.newValue2(ssaop.OpEq64, boolT, sameGuard, zero), ssa.BranchLikely)
	s.startBlock(bSame)
	m := s.newValue2(ssaop.OpRsh64x64, u64, s.newValue2(ssaop.OpLsh64x64, u64, xh, c(64-bid.UBDExpShift)), c(63))
	xo, yo := s.newValue2(ssaop.OpXor64, u64, xl, m), s.newValue2(ssaop.OpXor64, u64, yl, m)
	takeY := s.newValue2(ssaop.OpLess64U, boolT, yo, xo) // min: y < x
	if op == ir.OMAX {
		takeY = s.newValue2(ssaop.OpLess64U, boolT, xo, yo)
	}
	u.done(s.newValue2(ssaop.OpDecimal128Make, rt, s.newValue3(ssaop.OpCondSelect, u64, yl, xl, takeY), xh))
	s.startBlock(bGeneral)
	less, _ := s.ubdWordOrder(u, xh, yh, xl, yl)
	lt, gt := less(true), less(false)
	u.guard(s.newValue2(ssaop.OpNeq64, boolT, s.newValue2(ssaop.OpOr64, u64, lt, gt), zero), u.call)
	takeX := lt // min: x when x < y
	if op == ir.OMAX {
		takeX = gt
	}
	pick := s.newValue2(ssaop.OpNeq64, boolT, takeX, zero)
	lo := s.newValue3(ssaop.OpCondSelect, u64, xl, yl, pick)
	hi := s.newValue3(ssaop.OpCondSelect, u64, xh, yh, pick)
	u.done(s.newValue2(ssaop.OpDecimal128Make, rt, lo, hi))
	return u.finish(rt, func() *ssa.Value { return s.softDecimalOp128(op, rt, x, y) })
}
