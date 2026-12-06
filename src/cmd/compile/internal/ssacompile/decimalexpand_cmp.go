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

// The decimal128 comparisons: Eq128D, Less128D and Leq128D. ssagen gives
// x != y as Not (Eq128D x y), and x > y and x >= y as Less128D and Leq128D
// with the operands swapped.

// A dcmp is a comparison of x with y. dcmpGT and dcmpGE arise only for a
// comparison with zero, where x is the operand that is not the zero.
type dcmp uint8

const (
	dcmpEQ dcmp = iota
	dcmpLT
	dcmpLE
	dcmpGT
	dcmpGE
)

const (
	bidMaxWordPower = 19
	bidWordBytes    = 8
)

// compare128 expands the decimal128 comparison op of x and y.
func (d *dexp) compare128(op dcmp, x, y *ssa.Value) *ssa.Value {
	if ir.DecimalDPD() {
		return d.dpdCompare128(op, x, y)
	}
	// On a UBD target, the comparisons with zero are inline from
	// ubdLevel 2, with no call (ubdIsZero128, ubdCompareZeroOrdered).
	// This also recognizes simple locals initialized to zero, at any
	// quantum, without assuming anything about loads.
	direct := ubdKernelDirect(d.f)
	if !direct || ubdLevel() >= 2 {
		if ubdConstZero128(x) {
			return d.ubdCompareZero128(op, y, true)
		}
		if ubdConstZero128(y) {
			return d.ubdCompareZero128(op, x, false)
		}
	}
	if direct {
		u64 := types.Types[types.TUINT64]
		xhi, yhi := d.newValue1(ssaop.OpDecimal128Hi, u64, x), d.newValue1(ssaop.OpDecimal128Hi, u64, y)
		xlo, ylo := d.newValue1(ssaop.OpDecimal128Lo, u64, x), d.newValue1(ssaop.OpDecimal128Lo, u64, y)
		if ubdLevel() >= 2 {
			return d.ubdCompareNarrow(op, xlo, xhi, ylo, yhi)
		}
		return d.ubdComparePredCall(op, xlo, xhi, ylo, yhi)
	}
	return d.softCompare128(op, x, y)
}

// dpdCompare128 is the comparison as the DPD op of the native encodings.
func (d *dexp) dpdCompare128(op dcmp, x, y *ssa.Value) *ssa.Value {
	dop := map[dcmp]ssaop.Op{dcmpEQ: ssaop.OpDPDEq128, dcmpLT: ssaop.OpDPDLess128, dcmpLE: ssaop.OpDPDLeq128}[op]
	d128 := types.Types[types.TDECIMAL128]
	xn, yn := d.newValue1(ssaop.OpDPDNative128, d128, x), d.newValue1(ssaop.OpDPDNative128, d128, y)
	return d.newValue2(dop, types.Types[types.TBOOL], xn, yn)
}

// softCompare128 calls the runtime's comparison, passing each operand as
// its two words, high first, the high word XORed with that of the native
// encoding of 0E+0 (ssagen's softDecimalCall128).
func (d *dexp) softCompare128(op dcmp, x, y *ssa.Value) *ssa.Value {
	name := map[dcmp]string{dcmpEQ: "deq128", dcmpLT: "dlt128", dcmpLE: "dle128"}[op]
	u64 := types.Types[types.TUINT64]
	zero128Hi := d.constInt64(u64, int64(ir.DecimalZero128Hi()))
	var args []*ssa.Value
	for _, a := range []*ssa.Value{x, y} {
		hi := d.newValue2(ssaop.OpXor64, u64, d.newValue1(ssaop.OpDecimal128Hi, u64, a), zero128Hi)
		args = append(args, hi, d.newValue1(ssaop.OpDecimal128Lo, u64, a))
	}
	return d.rtcall(d.f.Fe.Syslook(name), []*types.Type{types.Types[types.TBOOL]}, args...)[0]
}

// ubdConstZero128 recognizes exact constant storage of a decimal128 zero.
// Copies preserve bits; loads, phis and unresolved forward references
// remain unknown. Decode the storage XOR before checking numeric zero,
// including noncanonical encodings. The caller has excluded DPD targets.
func ubdConstZero128(x *ssa.Value) bool {
	for x.Op == ssaop.OpCopy {
		x = x.Args[0]
	}
	if x.Op == ssaop.OpDecimal128Make {
		lo, hi := x.Args[0], x.Args[1]
		if lo.Op == ssaop.OpConst64 && hi.Op == ssaop.OpConst64 {
			return bid.IsZero128(bid.BIDFromUBD128(bid.Uint128{Hi: uint64(hi.AuxInt), Lo: uint64(lo.AuxInt)}))
		}
	}
	return false
}

// ubdIsZero128 compares a decimal128 with zero using integer SSA. The sign
// and quantum do not affect equality with zero. No memory operation or
// call is needed.
func (d *dexp) ubdIsZero128(x *ssa.Value) *ssa.Value {
	u64, boolT := types.Types[types.TUINT64], types.Types[types.TBOOL]
	zero := d.constInt64(u64, 0)
	// UBD: a well-formed finite coefficient is at most MaxCoeff128
	// (the UBD kernel contract), so a finite value is zero exactly when
	// its 113 coefficient bits are clear. Every special value has the
	// 0x1F prefix in its coefficient bits, so none is zero by this test
	// and no tag test is needed: x is zero exactly when the high word
	// shifted past qExp and the sign, ORed with the low word, is 0.
	hi := d.newValue1(ssaop.OpDecimal128Hi, u64, x)
	lo := d.newValue1(ssaop.OpDecimal128Lo, u64, x)
	coeff := d.newValue2(ssaop.OpLsh64x64, u64, hi, d.constInt64(u64, 64-bid.UBDExpShift+1))
	return d.newValue2(ssaop.OpEq64, boolT, d.newValue2(ssaop.OpOr64, u64, coeff, lo), zero)
}

// ubdCompareZero128 implements every comparison of a decimal128 with a
// constant zero; zeroOnLeft says which operand the zero was. Once NaNs and
// all encodings of zero are excluded, the sign alone determines ordering,
// including infinities. No decimal magnitude comparison or runtime call is
// needed.
func (d *dexp) ubdCompareZero128(op dcmp, x *ssa.Value, zeroOnLeft bool) *ssa.Value {
	isZero := d.ubdIsZero128(x)
	boolT, u64 := types.Types[types.TBOOL], types.Types[types.TUINT64]
	if op == dcmpEQ {
		return isZero
	}
	if zeroOnLeft {
		switch op {
		case dcmpLT:
			op = dcmpGT
		case dcmpLE:
			op = dcmpGE
		}
	}
	if ubdKernelDirect(d.f) {
		return d.ubdCompareZeroOrdered(op, x)
	}
	// UBD: a NaN's top five bits are its tag; the sign is bit 49.
	hi := d.newValue1(ssaop.OpDecimal128Hi, u64, x)
	tag := d.newValue2(ssaop.OpRsh64Ux64, u64, hi, d.constInt64(u64, 59))
	ordered := d.newValue2(ssaop.OpNeq64, boolT, tag, d.constInt64(u64, bid.UBDNaNTag))
	negative := d.newValue2(ssaop.OpNeq64, boolT, d.newValue2(ssaop.OpAnd64, u64, hi, d.constInt64(u64, bid.UBDSignHi)), d.constInt64(u64, 0))
	var result *ssa.Value
	switch op {
	case dcmpLT:
		result = d.newValue2(ssaop.OpAndB, boolT, negative, d.newValue1(ssaop.OpNot, boolT, isZero))
	case dcmpLE:
		result = d.newValue2(ssaop.OpOrB, boolT, negative, isZero)
	case dcmpGT:
		result = d.newValue2(ssaop.OpAndB, boolT, d.newValue1(ssaop.OpNot, boolT, negative), d.newValue1(ssaop.OpNot, boolT, isZero))
	case dcmpGE:
		result = d.newValue2(ssaop.OpOrB, boolT, d.newValue1(ssaop.OpNot, boolT, negative), isZero)
	}
	return d.newValue2(ssaop.OpAndB, boolT, ordered, result)
}

// ubdCompareZeroOrdered implements x < 0, x <= 0, x > 0 and x >= 0 for a
// well-formed (canonical) UBD x, at ubdLevel 2. v is the high word shifted
// past qExp, so that the sign is its top bit above the top 49 coefficient
// bits, with lo != 0 in the bits the shift cleared: v is negative exactly
// when x's sign is set, and 0 exactly when x is +0 (a canonical special
// has a nonzero coefficient, so it falls out by its sign). -0 makes v the
// least int64, which negation leaves alone. With NaN excluded by its tag:
//
//	x > 0   int64(v) > 0      x <= 0  int64(v) <= 0
//	x < 0   int64(-v) > 0     x >= 0  int64(-v) <= 0
//
// There is no slow path, so no call: the site needs no frame and spills
// nothing. Controlling a branch, x > 0 is 11 instructions on amd64 and 8
// on arm64, against 10 and 9 for the call to ubdCompare128 it replaces.
func (d *dexp) ubdCompareZeroOrdered(op dcmp, x *ssa.Value) *ssa.Value {
	boolT, u64, u8 := types.Types[types.TBOOL], types.Types[types.TUINT64], types.Types[types.TUINT8]
	hi := d.newValue1(ssaop.OpDecimal128Hi, u64, x)
	lo := d.newValue1(ssaop.OpDecimal128Lo, u64, x)
	zero := d.constInt64(u64, 0)
	nz := d.newValue1(ssaop.OpZeroExt8to64, u64, d.newValue1(ssaop.OpCvtBoolToUint8, u8, d.newValue2(ssaop.OpNeq64, boolT, lo, zero)))
	v := d.newValue2(ssaop.OpOr64, u64, d.newValue2(ssaop.OpLsh64x64, u64, hi, d.constInt64(u64, 64-bid.UBDExpShift)), nz)
	if op == dcmpLT || op == dcmpGE {
		v = d.newValue1(ssaop.OpNeg64, u64, v)
	}
	var result *ssa.Value
	if op == dcmpGT || op == dcmpLT {
		result = d.newValue2(ssaop.OpLess64, boolT, zero, v)
	} else {
		result = d.newValue2(ssaop.OpLeq64, boolT, v, zero)
	}
	tag := d.newValue2(ssaop.OpRsh64Ux64, u64, hi, d.constInt64(u64, 59))
	ordered := d.newValue2(ssaop.OpNeq64, boolT, tag, d.constInt64(u64, bid.UBDNaNTag))
	// A NaN branches to false rather than being ANDed in, so that where
	// the comparison controls a branch, the two tests are two branches.
	res := &dvar{"ubdcmpzero"}
	bNaN := d.f.NewBlock(block.BlockPlain)
	bAfter := d.f.NewBlock(block.BlockPlain)
	b := d.endBlock()
	b.Kind = block.BlockIf
	b.SetControl(ordered)
	b.Likely = ssa.BranchLikely
	bOrdered := d.f.NewBlock(block.BlockPlain)
	b.AddEdgeTo(bOrdered)
	b.AddEdgeTo(bNaN)
	d.startBlock(bOrdered)
	d.vars[res] = result
	d.endBlock().AddEdgeTo(bAfter)
	d.startBlock(bNaN)
	d.vars[res] = d.constBool(false)
	d.endBlock().AddEdgeTo(bAfter)
	d.startBlock(bAfter)
	return d.variable(res, boolT)
}

// ubdComparePredCall calls the kernel's predicate entry for op, whose bool
// result is the comparison's.
func (d *dexp) ubdComparePredCall(op dcmp, xlo, xhi, ylo, yhi *ssa.Value) *ssa.Value {
	name := map[dcmp]string{dcmpEQ: "ubdEqual128", dcmpLT: "ubdLess128", dcmpLE: "ubdLessEqual128"}[op]
	return d.rtcall(d.f.Fe.Syslook(name), []*types.Type{types.Types[types.TBOOL]}, xlo, xhi, ylo, yhi)[0]
}

// ubdCompareNarrow lowers the comparison op of two decimal128 values at
// ubdLevel 2: inline when the operands have one qExp, one sign and
// one-word coefficients (decimal128-go's first-level comparison guard,
// narrowed), else the predicate entry's call (ubdComparePredCall).
// The guard is ubdAddNarrow's, (xh ^ yh) | xh<<15 == 0: one qExp, one sign
// and coefficients below 2^64, which excludes NaN with no tag test. The
// values are then equal exactly when the low words are, and ordered as the
// low words are, reversed for a negative sign by XORing both with the sign
// mask m.
//
// The inline comparison is kept small on purpose, a decision taken on size
// per call site. Measured on arm64 for its two-word predecessor (since
// deleted for this path), in bytes added by each further comparison in a
// function, == and then <:
//
//	the predicate call alone (level 1)                 37   37
//	two-word fast path, then the call                 106  138
//	the BID-derived word comparison (former level 3)  282  320
//	XOR-BID's inline comparison                       586  650
//
// Operands of different exponents (1234.5678 == 2.5, 100 == 100.00) take
// the call: about 5 ns where XOR-BID decides them inline in about 2.5 ns.
// That is accepted at level 2; level 3 decides them inline (ubdCmpWord3).
// Of the two-word path's 106 bytes only 11 instructions decide; the rest
// is the cost of a call that may happen: Go's ABI saves no register across
// a call, so the values live at a comparison are spilled, on the fast path
// too, and reloaded after the call, and a function that may call needs a
// frame and a stack check. Deciding more inline would grow every
// comparison site to cut the time of some. A call that preserves
// registers, as the write barrier's does, would remove most of that cost;
// it was considered and not pursued.
func (d *dexp) ubdCompareNarrow(op dcmp, xlo, xhi, ylo, yhi *ssa.Value) *ssa.Value {
	u64, boolT := types.Types[types.TUINT64], types.Types[types.TBOOL]
	zero := d.constInt64(u64, 0)
	res := &dvar{"ubdcmp"}
	bSlow := d.f.NewBlock(block.BlockPlain)
	bAfter := d.f.NewBlock(block.BlockPlain)
	guard := d.newValue2(ssaop.OpOr64, u64, d.newValue2(ssaop.OpXor64, u64, xhi, yhi),
		d.newValue2(ssaop.OpLsh64x64, u64, xhi, d.constInt64(u64, 64-bid.UBDExpShift+1)))
	fast := d.newValue2(ssaop.OpEq64, boolT, guard, zero)
	b := d.endBlock()
	b.Kind = block.BlockIf
	b.SetControl(fast)
	b.Likely = ssa.BranchLikely
	bFast := d.f.NewBlock(block.BlockPlain)
	b.AddEdgeTo(bFast)
	b.AddEdgeTo(bSlow)
	d.startBlock(bFast)

	var r *ssa.Value
	if op == dcmpEQ {
		r = d.newValue2(ssaop.OpEq64, boolT, xlo, ylo)
	} else {
		m := d.newValue2(ssaop.OpRsh64x64, u64, d.newValue2(ssaop.OpLsh64x64, u64, xhi, d.constInt64(u64, 64-bid.UBDExpShift)), d.constInt64(u64, 63))
		xl, yl := d.newValue2(ssaop.OpXor64, u64, xlo, m), d.newValue2(ssaop.OpXor64, u64, ylo, m)
		if op == dcmpLT {
			r = d.newValue2(ssaop.OpLess64U, boolT, xl, yl)
		} else {
			r = d.newValue2(ssaop.OpLeq64U, boolT, xl, yl)
		}
	}
	d.vars[res] = r
	d.endBlock().AddEdgeTo(bAfter)

	d.startBlock(bSlow)
	if ubdLevel3() {
		d.vars[res] = d.ubdCmpWord3(op, xhi, yhi, xlo, ylo)
	} else {
		d.vars[res] = d.ubdComparePredCall(op, xlo, xhi, ylo, yhi)
	}
	d.endBlock().AddEdgeTo(bAfter)
	d.startBlock(bAfter)
	return d.variable(res, boolT)
}

// ubdLevel 3: the kernel's own first paths, promoted inline one at a time
// behind level 2's, for 64-bit coefficients. Each is the kernel leaf's
// code for the operand pairs it settles, so that it gives the kernel's
// result by construction, and every other pair is the kernel call.

// ubd3 holds the blocks of one ubdLevel 3 lowering: the kernel call that
// every refused pair reaches, and the join where the result is read.
type ubd3 struct {
	d           *dexp
	res         *dvar
	call, after *ssa.Block
}

func (d *dexp) newUBD3(name string) *ubd3 {
	return &ubd3{d: d, res: &dvar{name}, call: d.f.NewBlock(block.BlockPlain), after: d.f.NewBlock(block.BlockPlain)}
}

// guard continues in a new block where cond holds and sends the rest to
// otherwise.
func (u *ubd3) guard(cond *ssa.Value, otherwise *ssa.Block) {
	d := u.d
	b := d.endBlock()
	b.Kind = block.BlockIf
	b.SetControl(cond)
	next := d.f.NewBlock(block.BlockPlain)
	b.AddEdgeTo(next)
	b.AddEdgeTo(otherwise)
	d.startBlock(next)
}

// branch ends the current block in a two-way branch on cond and returns
// the blocks for true and false.
func (u *ubd3) branch(cond *ssa.Value) (yes, no *ssa.Block) {
	return u.branchLikely(cond, ssa.BranchUnknown)
}

// branchLikely is branch with the prediction for cond.
func (u *ubd3) branchLikely(cond *ssa.Value, likely ssa.BranchPrediction) (yes, no *ssa.Block) {
	d := u.d
	b := d.endBlock()
	b.Kind = block.BlockIf
	b.SetControl(cond)
	b.Likely = likely
	yes, no = d.f.NewBlock(block.BlockPlain), d.f.NewBlock(block.BlockPlain)
	b.AddEdgeTo(yes)
	b.AddEdgeTo(no)
	return yes, no
}

// done makes v the result of the current block and ends it at the join.
func (u *ubd3) done(v *ssa.Value) {
	u.d.vars[u.res] = v
	u.d.endBlock().AddEdgeTo(u.after)
}

// finish emits the kernel call, built by call, and returns the result at
// the join.
func (u *ubd3) finish(rt *types.Type, call func() *ssa.Value) *ssa.Value {
	d := u.d
	d.startBlock(u.call)
	u.done(call())
	d.startBlock(u.after)
	return d.variable(u.res, rt)
}

// ubdCmpWord3 is the comparison op of x and y at ubdLevel 3 where level
// 2's guard has failed (ubdCompareNarrow): the kernel's ubdCmpWord, the
// predicate entries' first path, for a pair of one-word coefficients
// (which excludes NaN) whose exponents are at most 19 apart, written for
// the one predicate the site asks. a, the operand with the larger
// exponent, scaled by 10^gap, is compared with b once each way, P > b and
// P < b, one borrow chain each; which of the two is x < y depends on
// whether x is a and on the sign, and one select picks it. Signs that
// differ decide by themselves, unless both values are zero. Branch-free
// past the guards, since a comparison's outcome is the data's, not its
// kind's. Every other pair is the predicate entry's call.
func (d *dexp) ubdCmpWord3(op dcmp, xh, yh, xl, yl *ssa.Value) *ssa.Value {
	u := d.newUBD3("ubdcmp3")
	u64, boolT := types.Types[types.TUINT64], types.Types[types.TBOOL]
	zero := d.constInt64(u64, 0)
	less, equal := d.ubdWordOrder(u, xh, yh, xl, yl)
	var res *ssa.Value
	switch op {
	case dcmpEQ:
		res = equal()
	case dcmpLT:
		res = d.newValue2(ssaop.OpNeq64, boolT, less(true), zero)
	case dcmpLE:
		res = d.newValue2(ssaop.OpEq64, boolT, less(false), zero)
	default:
		d.Fatalf("ubdCmpWord3: %v", op)
	}
	u.done(res)
	return u.finish(boolT, func() *ssa.Value { return d.ubdComparePredCall(op, xl, xh, yl, yh) })
}

// ubdWordOrder emits ubdCmpWord3's guards, which send every other pair to
// u's call, and returns the orders of x and y: less(true) is 1 when
// x < y, else 0, less(false) the same for y < x, and equal() whether
// x == y.
func (d *dexp) ubdWordOrder(u *ubd3, xh, yh, xl, yl *ssa.Value) (less func(xFirst bool) *ssa.Value, equal func() *ssa.Value) {
	u64, boolT := types.Types[types.TUINT64], types.Types[types.TBOOL]
	tup := types.NewTuple(u64, u64)
	zero := d.constInt64(u64, 0)
	c := func(v int64) *ssa.Value { return d.constInt64(u64, v) }
	or := func(a, b *ssa.Value) *ssa.Value { return d.newValue2(ssaop.OpOr64, u64, a, b) }
	xor := func(a, b *ssa.Value) *ssa.Value { return d.newValue2(ssaop.OpXor64, u64, a, b) }
	sel := func(a, b, cond *ssa.Value) *ssa.Value { return d.newValue3(ssaop.OpCondSelect, u64, a, b, cond) }
	notB := func(a *ssa.Value) *ssa.Value { return d.newValue1(ssaop.OpNot, boolT, a) }
	words := d.newValue2(ssaop.OpLsh64x64, u64, or(xh, yh), c(64-bid.UBDExpShift+1))
	u.guard(d.newValue2(ssaop.OpEq64, boolT, words, zero), u.call)
	shift := c(bid.UBDExpShift)
	gap := d.newValue2(ssaop.OpSub64, u64, d.newValue2(ssaop.OpRsh64x64, u64, xh, shift), d.newValue2(ssaop.OpRsh64x64, u64, yh, shift))
	yIsA := d.newValue2(ssaop.OpLess64, boolT, gap, zero) // y has the larger exponent
	g := sel(d.newValue1(ssaop.OpNeg64, u64, gap), gap, yIsA)
	u.guard(d.newValue2(ssaop.OpLeq64U, boolT, g, c(bidMaxWordPower)), u.call)
	ptrT := types.NewPtr(u64)
	table := d.newValue1A(ssaop.OpAddr, ptrT, d.f.Fe.Syslook("decimalWordPowers"), d.sbValue())
	power := d.rawLoad(u64, d.newValue2(ssaop.OpAddPtr, ptrT, table, d.newValue2(ssaop.OpMul64, u64, g, c(bidWordBytes))))
	a, b := sel(yl, xl, yIsA), sel(xl, yl, yIsA)
	prod := d.newValue2(ssaop.OpMul64uhilo, tup, a, power)
	phi, plo := d.newValue1(ssaop.OpSelect0, u64, prod), d.newValue1(ssaop.OpSelect1, u64, prod)
	// borrow is 1 when (xh, xl) < (yh, yl), else 0. The orders are kept
	// as 0 or 1 in a word and chosen by CondSelect on words, which both
	// targets lower to a conditional select; a bool is formed once, at
	// the end (a CondSelect of bools has no lowering on amd64).
	borrow := func(xh, xl, yh, yl *ssa.Value) *ssa.Value {
		d1 := d.newValue3(ssaop.OpSub64borrow, tup, xl, yl, zero)
		d1 = d.newValue3(ssaop.OpSub64borrow, tup, xh, yh, d.newValue1(ssaop.OpSelect1, u64, d1))
		return d.newValue1(ssaop.OpSelect1, u64, d1)
	}
	negX := d.newValue2(ssaop.OpNeq64, boolT, d.newValue2(ssaop.OpAnd64, u64, xh, c(bid.UBDSignHi)), zero)
	signsDiffer := d.newValue2(ssaop.OpNeq64, boolT, d.newValue2(ssaop.OpAnd64, u64, xor(xh, yh), c(bid.UBDSignHi)), zero)
	notBothZero := d.newValue2(ssaop.OpNeq64, boolT, or(xl, yl), zero)
	// x before y, 1 or 0, adjusted for the sign: with one sign, x < y is
	// |x| < |y| for a positive sign and |y| < |x| for a negative one, and
	// |x| < |y| is P < b when x is a, P > b when y is.
	less = func(xFirst bool) *ssa.Value { // x < y, or y < x when !xFirst
		pLess, pMore := borrow(phi, plo, zero, b), borrow(zero, b, phi, plo)
		flip := d.newValue2(ssaop.OpNeqB, boolT, yIsA, negX)
		if !xFirst {
			flip = notB(flip)
		}
		same := sel(pMore, pLess, flip)
		// Signs that differ: the negative one is less, unless both are 0.
		first := negX
		if !xFirst {
			first = notB(negX)
		}
		diff := sel(d.newValue1(ssaop.OpZeroExt8to64, u64, d.newValue1(ssaop.OpCvtBoolToUint8, types.Types[types.TUINT8],
			d.newValue2(ssaop.OpAndB, boolT, first, notBothZero))), same, signsDiffer)
		return diff
	}
	equal = func() *ssa.Value {
		// One sign and P == b, or both zero.
		eqMag := d.newValue2(ssaop.OpEq64, boolT, or(phi, xor(plo, b)), zero)
		return d.newValue2(ssaop.OpOrB, boolT, d.newValue2(ssaop.OpAndB, boolT, notB(signsDiffer), eqMag), notB(notBothZero))
	}
	return less, equal
}
