// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssagen

import (
	"internal/bid"

	"cmd/compile/internal/base"
	"cmd/compile/internal/ir"
	"cmd/compile/internal/ssa"
	"cmd/compile/internal/ssa/block"
	"cmd/compile/internal/ssa/ssaop"
	"cmd/compile/internal/types"
	"cmd/internal/obj"
	"cmd/internal/sys"
)

// Decimal operators on targets whose native decimal encoding is DPD
// (ir.DecimalDPD, linux/ppc64le). There the operators and most conversions
// become the generic DPD ops, which the back end lowers to the decimal
// floating-point instructions; the rest stay runtime calls (softDecimalOp64,
// softDecimalOp128, softDecimalCall64, softDecimalCall128). A DPD op takes
// and returns native encodings, so the only work around it is the XOR with
// the zero mask between the memory form and the native encoding, the same
// XOR the runtime calls have on BID targets;
// the optimizer cancels the pair of XORs between two operations. Every
// lowering below gives the result internal/bid's contract fixes, bit for bit
// once converted to BID; internal/bid's TestHardware checks that on the
// target. The contract's rules that the hardware meets by itself:
//
//   - the value, quantum, overflow, underflow and signed zeros of +, -, *
//     and / under round-half-even, which is FPSCR[DRN] = 0 (see below);
//   - NaN propagation: the first signaling NaN, else the first NaN, made
//     quiet with its sign and payload, and the canonical quiet NaN for an
//     invalid operation (decNumber's rule, which the POWER unit implements);
//   - Sub propagating a NaN y with y's own sign;
//   - comparisons by value with NaN unordered, -0 == +0;
//   - Widen, and Narrow of every operand but a NaN.
//
// What the hardware does differently, and the code here adds:
//
//   - DCTFIX converts a NaN to math.MinInt64, the contract to 0: a select
//     on the operand's NaN bits.
//   - DRDPQ keeps the low digits of a decimal128 NaN payload that does not
//     fit decimal64, the contract makes it zero: dpdNarrow narrows a NaN
//     in GPRs.
//   - There is no unsigned convert-from-fixed before ISA 3.1: uint64 to
//     decimal goes through decimal128 (see dpdFromUint64).
//   - Go's min and max are not instructions: dpdMinMax.
//
// Rounding. The arithmetic instructions round by FPSCR[DRN] and have no
// rounding-mode operand. Go relies on DRN being 0, round to nearest with
// ties to even, as it relies on FPSCR[RN] being 0 for float64: the kernel
// zeroes the FPSCR at exec, a new thread inherits its creator's, Go code
// never writes either field (the one FPSCR write in the tree, MOVFL F0,
// FPSCR in runtime/preempt_ppc64x.s, restores the value asynchronous
// preemption saved), and cgo callees that change the rounding mode and
// return without restoring it break float64 arithmetic just as they break
// decimal. internal/bid's TestDecimalRoundingMode reads FPSCR[DRN] on the
// target. Where an instruction has an explicit rounding-mode
// control, the conversions to integer use it (DRINTN with R=0, RMC=01,
// toward zero) because the language truncates there.

// dpdMask64 and dpdMask128 are the masks between the memory form and the
// native encoding (of the high word, for decimal128).
func (s *state) dpdMask64() *ssa.Value {
	return s.constInt64(types.Types[types.TUINT64], int64(bid.DPDZero64))
}

func (s *state) dpdMask128() *ssa.Value {
	return s.constInt64(types.Types[types.TUINT64], int64(bid.DPDZero128Hi))
}

// dpdIn64 returns the native encoding of the decimal64 a.
func (s *state) dpdIn64(a *ssa.Value) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	return s.newValue2(ssaop.OpXor64, u64, s.newValue1(ssaop.OpCopy, u64, a), s.dpdMask64())
}

// dpdIn128 returns the native encoding of the decimal128 a, a value of
// type decimal128.
func (s *state) dpdIn128(a *ssa.Value) *ssa.Value {
	return s.newValue1(ssaop.OpDPDNative128, types.Types[types.TDECIMAL128], a)
}

// dpdOut64 returns the decimal64 of type t whose native encoding is x.
func (s *state) dpdOut64(t *types.Type, x *ssa.Value) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	return s.newValue1(ssaop.OpCopy, t, s.newValue2(ssaop.OpXor64, u64, x, s.dpdMask64()))
}

// dpdOut128 returns the decimal128 of type t whose native encoding is x.
func (s *state) dpdOut128(t *types.Type, x *ssa.Value) *ssa.Value {
	return s.newValue1(ssaop.OpDPDMemory128, t, x)
}

// dpdWords returns the high and low words of the decimal128 x.
func (s *state) dpdWords(x *ssa.Value) (hi, lo *ssa.Value) {
	u64 := types.Types[types.TUINT64]
	return s.newValue1(ssaop.OpDecimal128Hi, u64, x), s.newValue1(ssaop.OpDecimal128Lo, u64, x)
}

// dpdMake returns the native decimal128 with the words hi and lo.
func (s *state) dpdMake(hi, lo *ssa.Value) *ssa.Value {
	return s.newValue2(ssaop.OpDecimal128Make, types.Types[types.TDECIMAL128], lo, hi)
}

// dpdConst128 returns the native decimal128 with the words hi and lo.
func (s *state) dpdConst128(hi, lo uint64) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	return s.dpdMake(s.constInt64(u64, int64(hi)), s.constInt64(u64, int64(lo)))
}

func (s *state) dpdTupleType() *types.Type {
	u64 := types.Types[types.TUINT64]
	return types.NewTuple(u64, u64)
}

var dpdArith = map[opAndType]ssaop.Op{
	{ir.OADD, types.TDECIMAL64}:  ssaop.OpDPDAdd64,
	{ir.OSUB, types.TDECIMAL64}:  ssaop.OpDPDSub64,
	{ir.OMUL, types.TDECIMAL64}:  ssaop.OpDPDMul64,
	{ir.ODIV, types.TDECIMAL64}:  ssaop.OpDPDDiv64,
	{ir.OADD, types.TDECIMAL128}: ssaop.OpDPDAdd128,
	{ir.OSUB, types.TDECIMAL128}: ssaop.OpDPDSub128,
	{ir.OMUL, types.TDECIMAL128}: ssaop.OpDPDMul128,
	{ir.ODIV, types.TDECIMAL128}: ssaop.OpDPDDiv128,
	{ir.OEQ, types.TDECIMAL64}:   ssaop.OpDPDEq64,
	{ir.ONE, types.TDECIMAL64}:   ssaop.OpDPDEq64,
	{ir.OLT, types.TDECIMAL64}:   ssaop.OpDPDLess64,
	{ir.OLE, types.TDECIMAL64}:   ssaop.OpDPDLeq64,
	{ir.OEQ, types.TDECIMAL128}:  ssaop.OpDPDEq128,
	{ir.ONE, types.TDECIMAL128}:  ssaop.OpDPDEq128,
	{ir.OLT, types.TDECIMAL128}:  ssaop.OpDPDLess128,
	{ir.OLE, types.TDECIMAL128}:  ssaop.OpDPDLeq128,
}

// decimalOp is the operator op on decimal operands of a common type, with
// result type rt: on a DPD target the hardware's instructions, elsewhere
// integer fast paths with runtime calls for the general case. decimal64 and
// decimal128 are lowered independently (decimalOp64, decimalOp128).
func (s *state) decimalOp(op ir.Op, rt *types.Type, args ...*ssa.Value) *ssa.Value {
	if args[0].Type.Kind() == types.TDECIMAL128 {
		return s.decimalOp128(op, rt, args[0], args[1])
	}
	return s.decimalOp64(op, rt, args[0], args[1])
}

// decimalOp128 is decimalOp on decimal128 operands.
func (s *state) decimalOp128(op ir.Op, rt *types.Type, x, y *ssa.Value) *ssa.Value {
	if ubdLowered(x) {
		if ubdLevel() >= 2 && (op == ir.OADD || op == ir.OSUB) {
			return s.ubdAddNarrow(op, rt, x, y)
		}
		if ubdLevel() >= 2 && op == ir.OMUL {
			return s.ubdMulFast(rt, x, y)
		}
		if ubdLevel3() && (op == ir.OMIN || op == ir.OMAX) {
			return s.ubdMinMax3(op, rt, x, y)
		}
		return s.softDecimalOp128(op, rt, x, y)
	}
	if !ir.DecimalDPD() {
		return s.softDecimalOp128(op, rt, x, y)
	}
	if op == ir.OMIN || op == ir.OMAX {
		return s.dpdMinMax128(op == ir.OMAX, rt, x, y)
	}
	dop, ok := dpdArith[opAndType{op, types.TDECIMAL128}]
	if !ok {
		s.Fatalf("unhandled decimal operator %v on %v", op, x.Type)
	}
	xn, yn := s.dpdIn128(x), s.dpdIn128(y)
	if !rt.IsBoolean() {
		return s.dpdOut128(rt, s.newValue2(dop, types.Types[types.TDECIMAL128], xn, yn))
	}
	r := s.newValue2(dop, rt, xn, yn)
	if op == ir.ONE {
		return s.newValue1(ssaop.OpNot, rt, r)
	}
	return r
}

// decimalOp64 is decimalOp on decimal64 operands.
func (s *state) decimalOp64(op ir.Op, rt *types.Type, x, y *ssa.Value) *ssa.Value {
	if !ir.DecimalDPD() {
		if bidKernelDirect() &&
			base.Debug.DecimalInline != base.DecimalInlineFull && op != ir.OMIN && op != ir.OMAX {
			if r := s.bid64BelowFull(op, rt, x, y); r != nil {
				return r
			}
		}
		if rt.IsBoolean() && (Arch.LinkArch.Family == sys.ARM64 || Arch.LinkArch.Family == sys.AMD64) {
			return s.bidCompare(op, x, y)
		}
		if rt.Kind() == types.TDECIMAL64 && bidKernelDirect() {
			switch op {
			case ir.OADD, ir.OSUB:
				return s.bidAddSub64(op, rt, x, y)
			case ir.OMUL:
				return s.bidMul64(rt, x, y)
			case ir.ODIV:
				return s.bidKernelOp64(op, rt, x, y)
			}
		}
		return s.softDecimalOp64(op, rt, x, y)
	}
	if op == ir.OMIN || op == ir.OMAX {
		return s.dpdMinMax64(op == ir.OMAX, rt, x, y)
	}
	dop, ok := dpdArith[opAndType{op, types.TDECIMAL64}]
	if !ok {
		s.Fatalf("unhandled decimal operator %v on %v", op, x.Type)
	}
	t := types.Types[types.TUINT64]
	if rt.IsBoolean() {
		t = rt
	}
	r := s.newValue2(dop, t, s.dpdIn64(x), s.dpdIn64(y))
	switch {
	case op == ir.ONE:
		return s.newValue1(ssaop.OpNot, rt, r)
	case rt.IsBoolean():
		return r
	}
	return s.dpdOut64(rt, r)
}

// dpdIsNaN reports whether the native word w holding the combination field
// is a NaN's: bits 58 to 62 are 11111 in DPD as in BID.
func (s *state) dpdIsNaN(w *ssa.Value) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	m := s.constInt64(u64, int64(bid.NaN64))
	return s.newValue2(ssaop.OpEq64, types.Types[types.TBOOL], s.newValue2(ssaop.OpAnd64, u64, w, m), m)
}

func (s *state) dpdSignbit(w *ssa.Value) *ssa.Value {
	return s.newValue2(ssaop.OpLess64, types.Types[types.TBOOL], s.newValue1(ssaop.OpCopy, types.Types[types.TINT64], w), s.constInt64(types.Types[types.TINT64], 0))
}

// dpdExponent128 and dpdExponent64 return the biased exponent of the
// finite DPD decimal128 (decimal64) whose high (only) word is w: the two leading bits from the combination field (bits
// 62 to 58), from its first two bits unless those are 11 and then from its
// next two, and the exponent continuation below it, 8 bits for decimal64
// and 12 for decimal128 (IEEE 754-2019 clause 3.5.2).
func (s *state) dpdExponent128(w *ssa.Value) *ssa.Value {
	u64, i64 := types.Types[types.TUINT64], types.Types[types.TINT64]
	boolT := types.Types[types.TBOOL]
	shr := func(v *ssa.Value, n int64) *ssa.Value {
		return s.newValue2(ssaop.OpRsh64Ux64, u64, v, s.constInt64(u64, n))
	}
	and := func(v *ssa.Value, m int64) *ssa.Value {
		return s.newValue2(ssaop.OpAnd64, u64, v, s.constInt64(u64, m))
	}
	const combShift = 58
	g := and(shr(w, combShift), 31)
	first, second := shr(g, 3), and(shr(g, 1), 3)
	lead := s.newValue3(ssaop.OpCondSelect, u64, second, first,
		s.newValue2(ssaop.OpEq64, boolT, first, s.constInt64(u64, 3)))
	contBits := int64(12)
	cont := and(shr(w, combShift-contBits), 1<<contBits-1)
	e := s.newValue2(ssaop.OpOr64, u64, s.newValue2(ssaop.OpLsh64x64, u64, lead, s.constInt64(u64, contBits)), cont)
	return s.newValue1(ssaop.OpCopy, i64, e)
}

func (s *state) dpdExponent64(w *ssa.Value) *ssa.Value {
	u64, i64 := types.Types[types.TUINT64], types.Types[types.TINT64]
	boolT := types.Types[types.TBOOL]
	shr := func(v *ssa.Value, n int64) *ssa.Value {
		return s.newValue2(ssaop.OpRsh64Ux64, u64, v, s.constInt64(u64, n))
	}
	and := func(v *ssa.Value, m int64) *ssa.Value {
		return s.newValue2(ssaop.OpAnd64, u64, v, s.constInt64(u64, m))
	}
	const combShift = 58
	g := and(shr(w, combShift), 31)
	first, second := shr(g, 3), and(shr(g, 1), 3)
	lead := s.newValue3(ssaop.OpCondSelect, u64, second, first,
		s.newValue2(ssaop.OpEq64, boolT, first, s.constInt64(u64, 3)))
	contBits := int64(8)
	cont := and(shr(w, combShift-contBits), 1<<contBits-1)
	e := s.newValue2(ssaop.OpOr64, u64, s.newValue2(ssaop.OpLsh64x64, u64, lead, s.constInt64(u64, contBits)), cont)
	return s.newValue1(ssaop.OpCopy, i64, e)
}

// dpdMinMax128 and dpdMinMax64 are the built-in min (or max, if isMax) of
// the decimal128s, or decimal64s, x and y,
// as internal/bid's Min64 and Max64 define it. If either is a NaN the result
// is the NaN that "NaN results" chooses, made quiet, which is what DADD of
// the two operands gives; that path is a branch, since NaNs are rare.
// Otherwise the result is the lesser (greater) by value with -0 below +0,
// and of two equal in value and sign, members of one cohort, the one
// totalOrder puts first (last): for positive values the smaller exponent
// first, for negative values the larger. Divergence: Min64 also
// canonicalizes x, but every DPD encoding is canonical in value, and a
// redundant declet survives only from unsafe memory, so the result is the
// operand's encoding as it is.
func (s *state) dpdMinMax128(isMax bool, rt *types.Type, x, y *ssa.Value) *ssa.Value {
	result := ssaMarker("dpdminmax") // one per lowering; see ubdAddNarrow
	boolT := types.Types[types.TBOOL]
	xn, yn := s.dpdIn128(x), s.dpdIn128(y)
	xh, xl := s.dpdWords(xn)
	yh, yl := s.dpdWords(yn)
	nan := s.newValue2(ssaop.OpOrB, boolT, s.dpdIsNaN(xh), s.dpdIsNaN(yh))

	b := s.endBlock()
	b.Kind = block.BlockIf
	b.SetControl(nan)
	b.Likely = ssa.BranchUnlikely
	bNaN := s.f.NewBlock(block.BlockPlain)
	bNum := s.f.NewBlock(block.BlockPlain)
	bAfter := s.f.NewBlock(block.BlockPlain)

	b.AddEdgeTo(bNaN)
	s.startBlock(bNaN)
	s.vars[result] = s.dpdOut128(rt, s.newValue2(ssaop.OpDPDAdd128, types.Types[types.TDECIMAL128], xn, yn))
	s.endBlock()
	bNaN.AddEdgeTo(bAfter)

	b.AddEdgeTo(bNum)
	s.startBlock(bNum)
	// For min, take y when y < x, or when they are equal and y is -0 and
	// x is +0. For max, swap the roles in both tests.
	eq := s.newValue2(ssaop.OpDPDEq128, boolT, xn, yn)
	var below, signs *ssa.Value
	sx, sy := s.dpdSignbit(xh), s.dpdSignbit(yh)
	if isMax {
		below = s.newValue2(ssaop.OpDPDLess128, boolT, xn, yn)
		signs = s.newValue2(ssaop.OpAndB, boolT, sx, s.newValue1(ssaop.OpNot, boolT, sy))
	} else {
		below = s.newValue2(ssaop.OpDPDLess128, boolT, yn, xn)
		signs = s.newValue2(ssaop.OpAndB, boolT, sy, s.newValue1(ssaop.OpNot, boolT, sx))
	}
	// Members of one cohort: equal, of one sign, with y's exponent the one
	// totalOrder wants. The exponents are read from the DPD words; two
	// infinities of one sign, whose words hold no exponent, give either.
	ex, ey := s.dpdExponent128(xh), s.dpdExponent128(yh)
	and2 := func(a, b *ssa.Value) *ssa.Value { return s.newValue2(ssaop.OpAndB, boolT, a, b) }
	or2 := func(a, b *ssa.Value) *ssa.Value { return s.newValue2(ssaop.OpOrB, boolT, a, b) }
	pos, neg := s.newValue1(ssaop.OpNot, boolT, sx), sx
	ySmaller := s.newValue2(ssaop.OpLess64, boolT, ey, ex)
	yLarger := s.newValue2(ssaop.OpLess64, boolT, ex, ey)
	// For min, y wins if totalOrder puts it first: the smaller exponent of
	// positive values, the larger of negative ones. For max, if it puts it
	// last.
	yWins := or2(and2(pos, ySmaller), and2(neg, yLarger))
	if isMax {
		yWins = or2(and2(pos, yLarger), and2(neg, ySmaller))
	}
	sameSign := s.newValue2(ssaop.OpEqB, boolT, sx, sy)
	cohort := and2(eq, and2(sameSign, yWins))
	pickY := s.newValue2(ssaop.OpOrB, boolT, below, s.newValue2(ssaop.OpOrB, boolT, s.newValue2(ssaop.OpAndB, boolT, eq, signs), cohort))
	u64 := types.Types[types.TUINT64]
	hi := s.newValue3(ssaop.OpCondSelect, u64, yh, xh, pickY)
	lo := s.newValue3(ssaop.OpCondSelect, u64, yl, xl, pickY)
	s.vars[result] = s.dpdOut128(rt, s.dpdMake(hi, lo))
	s.endBlock()
	bNum.AddEdgeTo(bAfter)

	s.startBlock(bAfter)
	r := s.variable(result, rt)
	delete(s.vars, result)
	return r
}

func (s *state) dpdMinMax64(isMax bool, rt *types.Type, x, y *ssa.Value) *ssa.Value {
	result := ssaMarker("dpdminmax") // one per lowering; see ubdAddNarrow
	boolT := types.Types[types.TBOOL]
	xh, yh := s.dpdIn64(x), s.dpdIn64(y)
	nan := s.newValue2(ssaop.OpOrB, boolT, s.dpdIsNaN(xh), s.dpdIsNaN(yh))

	b := s.endBlock()
	b.Kind = block.BlockIf
	b.SetControl(nan)
	b.Likely = ssa.BranchUnlikely
	bNaN := s.f.NewBlock(block.BlockPlain)
	bNum := s.f.NewBlock(block.BlockPlain)
	bAfter := s.f.NewBlock(block.BlockPlain)

	b.AddEdgeTo(bNaN)
	s.startBlock(bNaN)
	s.vars[result] = s.dpdOut64(rt, s.newValue2(ssaop.OpDPDAdd64, types.Types[types.TUINT64], xh, yh))
	s.endBlock()
	bNaN.AddEdgeTo(bAfter)

	b.AddEdgeTo(bNum)
	s.startBlock(bNum)
	// For min, take y when y < x, or when they are equal and y is -0 and
	// x is +0. For max, swap the roles in both tests.
	eq := s.newValue2(ssaop.OpDPDEq64, boolT, xh, yh)
	var below, signs *ssa.Value
	sx, sy := s.dpdSignbit(xh), s.dpdSignbit(yh)
	if isMax {
		below = s.newValue2(ssaop.OpDPDLess64, boolT, xh, yh)
		signs = s.newValue2(ssaop.OpAndB, boolT, sx, s.newValue1(ssaop.OpNot, boolT, sy))
	} else {
		below = s.newValue2(ssaop.OpDPDLess64, boolT, yh, xh)
		signs = s.newValue2(ssaop.OpAndB, boolT, sy, s.newValue1(ssaop.OpNot, boolT, sx))
	}
	// Members of one cohort: equal, of one sign, with y's exponent the one
	// totalOrder wants. The exponents are read from the DPD words; two
	// infinities of one sign, whose words hold no exponent, give either.
	ex, ey := s.dpdExponent64(xh), s.dpdExponent64(yh)
	and2 := func(a, b *ssa.Value) *ssa.Value { return s.newValue2(ssaop.OpAndB, boolT, a, b) }
	or2 := func(a, b *ssa.Value) *ssa.Value { return s.newValue2(ssaop.OpOrB, boolT, a, b) }
	pos, neg := s.newValue1(ssaop.OpNot, boolT, sx), sx
	ySmaller := s.newValue2(ssaop.OpLess64, boolT, ey, ex)
	yLarger := s.newValue2(ssaop.OpLess64, boolT, ex, ey)
	// For min, y wins if totalOrder puts it first: the smaller exponent of
	// positive values, the larger of negative ones. For max, if it puts it
	// last.
	yWins := or2(and2(pos, ySmaller), and2(neg, yLarger))
	if isMax {
		yWins = or2(and2(pos, yLarger), and2(neg, ySmaller))
	}
	sameSign := s.newValue2(ssaop.OpEqB, boolT, sx, sy)
	cohort := and2(eq, and2(sameSign, yWins))
	pickY := s.newValue2(ssaop.OpOrB, boolT, below, s.newValue2(ssaop.OpOrB, boolT, s.newValue2(ssaop.OpAndB, boolT, eq, signs), cohort))
	u64 := types.Types[types.TUINT64]
	s.vars[result] = s.dpdOut64(rt, s.newValue3(ssaop.OpCondSelect, u64, yh, xh, pickY))
	s.endBlock()
	bNum.AddEdgeTo(bAfter)

	s.startBlock(bAfter)
	r := s.variable(result, rt)
	delete(s.vars, result)
	return r
}

// dpdConv128 converts v from the kind fk to the kind tk, where one of them
// is decimal128 and the other decimal64 or an integer kind, an integer kind
// having been widened to TINT64 or TUINT64; smallUnsigned reports that v is
// an unsigned integer narrower than 64 bits, zero-extended, and so a
// non-negative int64. tt is the result type, or the 64-bit integer type for
// an integer result. dpdConv128 returns nil for the
// conversions that stay runtime calls on a DPD target: those between decimal
// and binary floating point, which the hardware lacks.
func (s *state) dpdConv128(v *ssa.Value, fk, tk types.Kind, smallUnsigned bool, tt *types.Type) *ssa.Value {
	i64 := types.Types[types.TINT64]
	d128 := types.Types[types.TDECIMAL128]
	switch {
	case fk == types.TDECIMAL64 && tk == types.TDECIMAL128:
		return s.dpdOut128(tt, s.newValue1(ssaop.OpDPDWiden, d128, s.dpdIn64(v)))
	case fk == types.TDECIMAL128 && tk == types.TDECIMAL64:
		return s.dpdOut64(tt, s.dpdNarrow(s.dpdIn128(v)))
	case fk == types.TINT64 || fk == types.TUINT64 && smallUnsigned:
		v = s.newValue1(ssaop.OpCopy, i64, v)
		return s.dpdOut128(tt, s.newValue1(ssaop.OpDPDFromInt64To128, d128, v))
	case fk == types.TUINT64:
		return s.dpdFromUint64(v, tk, tt)
	case tk == types.TUINT64 && fk == types.TDECIMAL128:
		return s.dpdToUint64(s.dpdIn128(v))
	case tk == types.TINT64 && fk == types.TDECIMAL128:
		// DCTFIX gives math.MinInt64 for a NaN and the contract 0.
		n := s.dpdIn128(v)
		hi, _ := s.dpdWords(n)
		r := s.newValue1(ssaop.OpDPDToInt64From128, i64, n)
		return s.newValue3(ssaop.OpCondSelect, i64, s.constInt64(i64, 0), r, s.dpdIsNaN(hi))
	}
	return nil
}

// dpdConv64 is dpdConv128 for the conversions between decimal64 and the
// integers. The conversions to and from uint64 go through decimal128
// (dpdToUint64, dpdFromUint64).
func (s *state) dpdConv64(v *ssa.Value, fk, tk types.Kind, smallUnsigned bool, tt *types.Type) *ssa.Value {
	i64 := types.Types[types.TINT64]
	d128 := types.Types[types.TDECIMAL128]
	switch {
	case fk == types.TINT64 || fk == types.TUINT64 && smallUnsigned:
		v = s.newValue1(ssaop.OpCopy, i64, v)
		return s.dpdOut64(tt, s.newValue1(ssaop.OpDPDFromInt64, types.Types[types.TUINT64], v))
	case fk == types.TUINT64:
		return s.dpdFromUint64(v, tk, tt)
	case tk == types.TUINT64 && fk == types.TDECIMAL64:
		return s.dpdToUint64(s.newValue1(ssaop.OpDPDWiden, d128, s.dpdIn64(v)))
	case tk == types.TINT64 && fk == types.TDECIMAL64:
		// DCTFIX gives math.MinInt64 for a NaN and the contract 0.
		hi := s.dpdIn64(v)
		r := s.newValue1(ssaop.OpDPDToInt64, i64, hi)
		return s.newValue3(ssaop.OpCondSelect, i64, s.constInt64(i64, 0), r, s.dpdIsNaN(hi))
	}
	return nil
}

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
func (s *state) dpdToUint64(x *ssa.Value) *ssa.Value {
	u64, i64 := types.Types[types.TUINT64], types.Types[types.TINT64]
	d128 := types.Types[types.TDECIMAL128]
	boolT := types.Types[types.TBOOL]
	t := s.newValue1I(ssaop.OpDPDRoundToIntegral128, d128, int64(dpdIntegralRMC[bid.RoundTowardZero]), x)
	two63, _ := bid.Pack128(false, bid.Uint128{Lo: 1 << 63}, 0)
	two63 = bid.DPDFromBID128(two63)
	sub := s.newValue2(ssaop.OpDPDSub128, d128, t, s.dpdConst128(two63.Hi, two63.Lo))
	a := s.newValue1(ssaop.OpDPDToInt64From128, i64, t)
	b := s.newValue1(ssaop.OpDPDToInt64From128, i64, sub)
	zero := s.constInt64(i64, 0)
	low := s.newValue3(ssaop.OpCondSelect, i64, a, zero, s.newValue2(ssaop.OpLeq64, boolT, zero, a))
	high := s.newValue2(ssaop.OpOr64, u64, s.newValue1(ssaop.OpCopy, u64, b), s.constInt64(u64, -1<<63))
	return s.newValue3(ssaop.OpCondSelect, u64, high, s.newValue1(ssaop.OpCopy, u64, low), s.newValue2(ssaop.OpLeq64, boolT, zero, b))
}

// dpdFromUint64 converts the uint64 x to the decimal kind tk. It converts x
// as an int64 to decimal128, exactly, and adds 2^64 when the int64 is
// negative: the sum x is exact in decimal128 and keeps the exponent 0 the
// contract gives, since the addend is 18446744073709551616E+0 or 0E+0. For
// decimal64 the exact decimal128 is then narrowed, which rounds once.
func (s *state) dpdFromUint64(x *ssa.Value, tk types.Kind, tt *types.Type) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	i64 := types.Types[types.TINT64]
	d128 := types.Types[types.TDECIMAL128]
	a := s.newValue1(ssaop.OpDPDFromInt64To128, d128, s.newValue1(ssaop.OpCopy, i64, x))
	two64, _ := bid.Pack128(false, bid.Uint128{Hi: 1}, 0)
	two64 = bid.DPDFromBID128(two64)
	// mask is all ones when x ≥ 2^63, and selects between 2^64 and 0E+0.
	mask := s.newValue2(ssaop.OpRsh64x64, i64, s.newValue1(ssaop.OpCopy, i64, x), s.constInt64(u64, 63))
	mask = s.newValue1(ssaop.OpCopy, u64, mask)
	ch := s.newValue2(ssaop.OpXor64, u64, s.dpdMask128(),
		s.newValue2(ssaop.OpAnd64, u64, mask, s.constInt64(u64, int64(two64.Hi^bid.DPDZero128Hi))))
	cl := s.newValue2(ssaop.OpAnd64, u64, mask, s.constInt64(u64, int64(two64.Lo)))
	sum := s.newValue2(ssaop.OpDPDAdd128, d128, a, s.dpdMake(ch, cl))
	if tk == types.TDECIMAL128 {
		return s.dpdOut128(tt, sum)
	}
	return s.dpdOut64(tt, s.newValue1(ssaop.OpDPDNarrow, u64, sum)) // never a NaN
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
func (s *state) dpdNarrow(x *ssa.Value) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	boolT := types.Types[types.TBOOL]
	c := func(x uint64) *ssa.Value { return s.constInt64(u64, int64(x)) }
	hi, lo := s.dpdWords(x)
	r := s.newValue1(ssaop.OpDPDNarrow, u64, x)
	high := s.newValue2(ssaop.OpOr64, u64,
		s.newValue2(ssaop.OpAnd64, u64, hi, c(1<<46-1)),
		s.newValue2(ssaop.OpRsh64Ux64, u64, lo, c(50)))
	small := s.newValue2(ssaop.OpEq64, boolT, high, c(0))
	payload := s.newValue3(ssaop.OpCondSelect, u64, s.newValue2(ssaop.OpAnd64, u64, lo, c(1<<50-1)), c(0), small)
	nan := s.newValue2(ssaop.OpOr64, u64, s.newValue2(ssaop.OpAnd64, u64, hi, c(bid.SignMask64)), c(bid.NaN64))
	nan = s.newValue2(ssaop.OpOr64, u64, nan, payload)
	return s.newValue3(ssaop.OpCondSelect, u64, nan, r, s.dpdIsNaN(hi))
}

// DecimalConvCalls reports whether the conversion from the type from to the
// type to calls the runtime: whether it involves a decimal type and is not
// one that dpdConv128 or dpdConv64 lowers on a DPD target.
func DecimalConvCalls(from, to *types.Type) bool {
	if !from.IsDecimal() && !to.IsDecimal() {
		return false
	}
	if !ir.DecimalDPD() {
		return true
	}
	return from.IsFloat() || to.IsFloat()
}

// dpdIntegralRMC and dpdQuantizeRMC give, for each rounding direction the
// instruction can take as an immediate, the R<<2 | RMC of Round To FP
// Integer Without Inexact (DRINTN) and the RMC of Quantize (DQUA) (Power
// ISA v3.1C, Book I, section 5.5.2, Figures 5.15 and 5.16). Quantize takes
// only the primary encoding; Round05Up is "round to prepare for shorter
// precision", which only FPSCR[DRN] selects. A direction missing here is
// left to the portable function.
var (
	dpdIntegralRMC = map[bid.RoundingDirection]int8{
		bid.RoundTiesToEven:     0<<2 | 0b00,
		bid.RoundTowardZero:     0<<2 | 0b01,
		bid.RoundTiesToAway:     0<<2 | 0b10,
		bid.RoundTowardPositive: 1<<2 | 0b00,
		bid.RoundTowardNegative: 1<<2 | 0b01,
		bid.RoundAwayFromZero:   1<<2 | 0b10,
	}
	dpdQuantizeRMC = map[bid.RoundingDirection]int8{
		bid.RoundTiesToEven: 0b00,
		bid.RoundTowardZero: 0b01,
		bid.RoundTiesToAway: 0b10,
	}
	// dpdDRN gives FPSCR[DRN] for each direction (section 5.5.2, and the
	// FPSCR's description in section 5.2.1): DRN alone selects Round05Up,
	// "round to prepare for shorter precision", and Quantize takes the
	// directions its RMC lacks from DRN.
	dpdDRN = map[bid.RoundingDirection]int8{
		bid.RoundTiesToEven:     0b000,
		bid.RoundTowardZero:     0b001,
		bid.RoundTowardPositive: 0b010,
		bid.RoundTowardNegative: 0b011,
		bid.RoundTiesToAway:     0b100,
		bid.RoundAwayFromZero:   0b110,
		bid.Round05Up:           0b111,
	}
)

// dpdDRNTable is dpdDRN as a word: the DRN of direction d in bits 3d+2 to
// 3d, and so 0, ties to even, for a d past Round05Up, as math/decimal's
// RoundingDirection.direction maps one.
var dpdDRNTable = func() (t int64) {
	for d, drn := range dpdDRN {
		t |= int64(drn) << (3 * d)
	}
	return t
}()

// dpdRounding is the decimal128 integral rounding (integral) or quantize
// of args, x then, for quantize, y, and the rounding direction last, on a
// DPD target: one DRINTNQ when the direction is a constant the instruction
// encodes, one DQUAQ in any direction, and otherwise a call of fallback,
// the portable function, with args. The instructions give the kernel's
// results: the value, the exponent (max(0, Q(x)) for DRINTN, Q(y) for
// DQUA), and the NaN that propagates, made quiet (sections 5.5.1 and
// 5.6.4), except DQUA's between two NaNs, below.
//
// DQUAQ takes ties to even, toward zero and ties away from zero from its
// RMC; any other direction, and one that is not a constant, from
// FPSCR[DRN] with RMC 0b11, DRN being set for that one instruction and
// cleared after (LoweredDQUAQDRN). The programming note on DFP Convert To
// Fixed (section 5.6.5.2) calls saving, modifying and restoring the FPSCR
// to change the rounding mode less efficient than an instruction's own
// rounding control; there is none for these directions, and setting DRN
// from a known 0 and clearing it saves nothing.
func (s *state) dpdRounding(n *ir.CallExpr, args []*ssa.Value, integral bool, fallback *obj.LSym) *ssa.Value {
	x, mode := args[0], args[len(args)-1]
	if x.Type.Kind() != types.TDECIMAL128 {
		return s.rtcall(fallback, true, []*types.Type{n.Type()}, args...)[0]
	}
	d128 := types.Types[types.TDECIMAL128]
	xn := s.dpdIn128(x)
	if integral {
		if rmc, ok := dpdIntegralRMC[bid.RoundingDirection(mode.AuxInt)]; ok && mode.Op == ssaop.OpConst8 {
			return s.dpdOut128(n.Type(), s.newValue1I(ssaop.OpDPDRoundToIntegral128, d128, int64(rmc), xn))
		}
		return s.rtcall(fallback, true, []*types.Type{n.Type()}, args...)[0]
	}
	// DQUA's FRA is y, and between two NaNs it propagates FRA's unless
	// only FRB's is signaling, where the kernel propagates x's unless only
	// y's is (ubdNaN2). With y not a NaN the two agree; a NaN y, rare and
	// usually ruled out by a constant y, takes the portable function.
	yn := s.dpdIn128(args[1])
	yh, _ := s.dpdWords(yn)
	var q *ssa.Value
	if mode.Op == ssaop.OpConst8 {
		d := bid.RoundingDirection(mode.AuxInt)
		if rmc, ok := dpdQuantizeRMC[d]; ok {
			q = s.newValue2I(ssaop.OpDPDQuantize128, d128, int64(rmc), xn, yn)
		} else {
			q = s.newValue2I(ssaop.OpDPDQuantizeDRN128, d128, int64(dpdDRN[d]), xn, yn)
		}
	} else {
		// DRN = dpdDRNTable >> 3d & 7, into FPSCR bits 29:31, which are
		// bits 34:32 of the doubleword MTFSF reads.
		u64 := types.Types[types.TUINT64]
		d := s.newValue1(ssaop.OpZeroExt8to64, u64, mode)
		sh := s.newValue2(ssaop.OpAdd64, u64, d, s.newValue2(ssaop.OpLsh64x64, u64, d, s.constInt64(u64, 1)))
		drn := s.newValue2(ssaop.OpAnd64, u64, s.newValue2(ssaop.OpRsh64Ux64, u64, s.constInt64(u64, dpdDRNTable), sh), s.constInt64(u64, 7))
		drn = s.newValue2(ssaop.OpLsh64x64, u64, drn, s.constInt64(u64, 32))
		q = s.newValue3(ssaop.OpDPDQuantizeVarDRN128, d128, drn, xn, yn)
	}
	u64 := types.Types[types.TUINT64]
	nanBits := s.constInt64(u64, int64(bid.NaN128Hi)) // combination 11111, in DPD as in BID
	yNotNaN := s.newValue2(ssaop.OpNeq64, types.Types[types.TBOOL], s.newValue2(ssaop.OpAnd64, u64, yh, nanBits), nanBits)
	return s.ubdEarlyExit(n.Type(), yNotNaN, s.dpdOut128(n.Type(), q), func() *ssa.Value {
		return s.rtcall(fallback, true, []*types.Type{n.Type()}, args...)[0]
	})
}

// The internal/bid functions that read a decimal128's DPD bits
// (dpd_class.go) are, on the DPD target, the DFP test instructions: their Go
// bodies are the portable definition the tests hold the instructions to.
// Each takes and returns the native DPD words as an internal/bid Uint128,
// {Hi, Lo}.

// dpdOfUint128 returns the native decimal128 in the internal/bid Uint128 v.
func (s *state) dpdOfUint128(v *ssa.Value) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	return s.dpdMake(s.newValue1I(ssaop.OpStructSelect, u64, 0, v), s.newValue1I(ssaop.OpStructSelect, u64, 1, v))
}

// dpdTestDataClass is DTSTDCQ: whether the Uint128 x is in one of the data
// classes of the mask dcm.
func (s *state) dpdTestDataClass(x *ssa.Value, dcm int8) *ssa.Value {
	return s.newValue1I(ssaop.OpDPDTestDataClass128, types.Types[types.TBOOL], int64(dcm), s.dpdOfUint128(x))
}

// dpdSameQuantum is DTSTEXQ: whether the Uint128s x and y have the same
// quantum.
func (s *state) dpdSameQuantum(x, y *ssa.Value) *ssa.Value {
	return s.newValue2(ssaop.OpDPDSameQuantum128, types.Types[types.TBOOL], s.dpdOfUint128(x), s.dpdOfUint128(y))
}

// dpdQuantumFinite is DXEXQ and DIEXQ: the Uint128 of 1 at the exponent of
// the finite Uint128 x, of type t.
func (s *state) dpdQuantumFinite(t *types.Type, x *ssa.Value) *ssa.Value {
	one := s.dpdConst128(bid.DPDZero128Hi, 1)
	return s.dpdUint128(t, s.newValue2(ssaop.OpDPDInsertExp128, types.Types[types.TDECIMAL128], s.dpdOfUint128(x), one))
}

// dpdUint128 returns the internal/bid Uint128 of type t holding the native
// decimal128 v.
func (s *state) dpdUint128(t *types.Type, v *ssa.Value) *ssa.Value {
	hi, lo := s.dpdWords(v)
	r := s.newValue0(ssaop.OpStructMake, t)
	r.AddArgs(hi, lo)
	return r
}

// dpdTestSign is the LT bit of DTSTDCQ with the mask dcm: whether the
// Uint128 x is negative.
func (s *state) dpdTestSign(x *ssa.Value, dcm int8) *ssa.Value {
	return s.newValue1I(ssaop.OpDPDTestSign128, types.Types[types.TBOOL], int64(dcm), s.dpdOfUint128(x))
}

// dpdCompare2 is op, a DCMPUQ or DTSTEXQ comparison, on the Uint128s x
// and y.
func (s *state) dpdCompare2(op ssaop.Op, x, y *ssa.Value) *ssa.Value {
	return s.newValue2(op, types.Types[types.TBOOL], s.dpdOfUint128(x), s.dpdOfUint128(y))
}
