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
)

const (
	bidMaxWordPower = 19
	bidWordBytes    = 8
)

// pow10tab64 is internal/bid's table of the powers of ten that fit a word,
// 10^0 to 10^bidMaxWordPower, one uint64 each in the target's byte order:
// the fast paths load from it rather than from a table of their own. It is
// set before parallel SSA workers start, so that they only read it.
var pow10tab64 *obj.LSym

func initPow10tab64() {
	pow10tab64 = base.PkgLinksym("internal/bid", "pow10tab64", obj.ABI0)
}

// bidConstZero64 is ubdConstZero128 for a decimal64 x.
func bidConstZero64(x *ssa.Value) bool {
	for x.Op == ssaop.OpCopy {
		x = x.Args[0]
	}
	if x.Op == ssaop.OpConst64D || x.Op == ssaop.OpConst64 {
		return bid.IsZero64(uint64(x.AuxInt) ^ bid.Zero64)
	}
	return false
}

// bidIsZero64 is ubdIsZero128 for a decimal64 x, BID-native. Every finite
// noncanonical encoding also denotes zero; decimal64's second form can be
// canonical and needs its coefficient bound.
func (s *state) bidIsZero64(x *ssa.Value) *ssa.Value {
	u64, boolT := types.Types[types.TUINT64], types.Types[types.TBOOL]
	zero := s.constInt64(u64, 0)
	hi := s.newValue2(ssaop.OpXor64, u64, s.newValue1(ssaop.OpCopy, u64, x), s.constInt64(u64, int64(bid.Zero64)))
	mask := s.constInt64(u64, int64(bid.Form2Mask64))
	form2 := s.newValue2(ssaop.OpEq64, boolT, s.newValue2(ssaop.OpAnd64, u64, hi, mask), mask)
	coeff := s.newValue2(ssaop.OpAnd64, u64, hi, s.constInt64(u64, 1<<bid.CoeffBits64-1))
	second := s.newValue2(ssaop.OpAnd64, u64, hi, s.constInt64(u64, 1<<bid.Form2CoeffBits64-1))
	// The implicit 2^53 bit is above the stored coefficient bits.
	limit := s.constInt64(u64, int64(bid.MaxCoeff64-(1<<bid.CoeffBits64)))
	noncanonical := s.newValue2(ssaop.OpAndB, boolT, form2, s.newValue2(ssaop.OpLess64U, boolT, limit, second))
	coeff = s.newValue2(ssaop.OpEq64, boolT, coeff, zero)
	coeff = s.newValue2(ssaop.OpAndB, boolT, s.newValue1(ssaop.OpNot, boolT, form2), coeff)
	special := s.constInt64(u64, int64(bid.SpecialMask64))
	finite := s.newValue2(ssaop.OpNeq64, boolT, s.newValue2(ssaop.OpAnd64, u64, hi, special), special)
	return s.newValue2(ssaop.OpAndB, boolT, finite, s.newValue2(ssaop.OpOrB, boolT, coeff, noncanonical))
}

// bidCompareZero64 is ubdCompareZero128 for a decimal64 x.
func (s *state) bidCompareZero64(op ir.Op, x *ssa.Value, zeroOnLeft bool) *ssa.Value {
	isZero := s.bidIsZero64(x)
	boolT, u64 := types.Types[types.TBOOL], types.Types[types.TUINT64]
	if op == ir.OEQ {
		return isZero
	}
	if op == ir.ONE {
		return s.newValue1(ssaop.OpNot, boolT, isZero)
	}
	if zeroOnLeft {
		switch op {
		case ir.OLT:
			op = ir.OGT
		case ir.OLE:
			op = ir.OGE
		case ir.OGT:
			op = ir.OLT
		case ir.OGE:
			op = ir.OLE
		}
	}
	hi := s.newValue2(ssaop.OpXor64, u64, s.newValue1(ssaop.OpCopy, u64, x), s.constInt64(u64, int64(bid.Zero64)))
	mask := s.constInt64(u64, int64(bid.SpecialMask64|bid.NaNBit64))
	ordered := s.newValue2(ssaop.OpNeq64, boolT, s.newValue2(ssaop.OpAnd64, u64, hi, mask), mask)
	negative := s.newValue2(ssaop.OpLess64, boolT, hi, s.constInt64(u64, 0))
	var result *ssa.Value
	switch op {
	case ir.OLT:
		result = s.newValue2(ssaop.OpAndB, boolT, negative, s.newValue1(ssaop.OpNot, boolT, isZero))
	case ir.OLE:
		result = s.newValue2(ssaop.OpOrB, boolT, negative, isZero)
	case ir.OGT:
		result = s.newValue2(ssaop.OpAndB, boolT, s.newValue1(ssaop.OpNot, boolT, negative), s.newValue1(ssaop.OpNot, boolT, isZero))
	case ir.OGE:
		result = s.newValue2(ssaop.OpOrB, boolT, s.newValue1(ssaop.OpNot, boolT, negative), isZero)
	default:
		s.Fatalf("unexpected decimal zero comparison %v", op)
	}
	return s.newValue2(ssaop.OpAndB, boolT, ordered, result)
}

// The kernel's general paths, which the compiler calls directly on the
// targets where it lowers the decimal128 operators to integer fast paths
// (ir.SoftwareDecimalFastPaths). The runtime's functions for these
// operators are wrappers there: they pass the same four words on, add the
// rounding direction, and return what the kernel returns, at the cost of a
// frame and a second call on every operand pair the fast paths refuse. The UBD
// entries take each decimal128 as internal/bid.UBD128, its two words low
// first, the order in which it is passed in registers, so the operands go
// to the kernel where they already are, and the result comes back where
// it is returned. The operator entries take no rounding direction (the
// operators round ties to even); quantize and integral rounding pass the
// caller's as a fifth argument. The comparisons' and the arithmetic
// operators' entries are looked up by ssacompile's decimal expand pass,
// through decimalExpandSyms.
var (
	// Quantize and integral rounding: the entries that take the caller's
	// rounding direction, and those that round ties to even and take none.
	ubdKernelQuantize, ubdKernelIntegral       *obj.LSym
	ubdKernelQuantizeTTE, ubdKernelIntegralTTE *obj.LSym
)

func initBIDKernelSyms() {
	if !ir.SoftwareDecimalFastPaths() {
		return
	}
	initBIDKernelSyms64()
	// The entries decimal expand calls: the comparisons' predicates and
	// the arithmetic operators', which round ties to even and take no
	// rounding direction.
	for _, name := range []string{"ubdEqual128", "ubdLess128", "ubdLessEqual128", "ubdAddTTE128", "ubdSubTTE128", "ubdMulTTE128", "ubdDivTTE128", "ubdMin128", "ubdMax128",
		"ubdInt64From128", "ubdUint64From128", "ubdWiden128", "ubdNarrowTTE128"} {
		decimalExpandSyms[name] = base.PkgLinksym("internal/bid", name, obj.ABIInternal)
	}
	ubdKernelQuantize = base.PkgLinksym("internal/bid", "ubdQuantizeRnd128", obj.ABIInternal)
	ubdKernelIntegral = base.PkgLinksym("internal/bid", "ubdRoundToIntegralRnd128", obj.ABIInternal)
	ubdKernelQuantizeTTE = base.PkgLinksym("internal/bid", "ubdQuantizeTTE128", obj.ABIInternal)
	ubdKernelIntegralTTE = base.PkgLinksym("internal/bid", "ubdRoundToIntegralTTE128", obj.ABIInternal)
}

// ubdLevel is the -d=decimalinline setting (base.DecimalInline*), which
// chooses the fast paths of decimal128 operations on a UBD target:
//
//	1  every operation is its kernel call, with nothing inline: the
//	   smallest code at each call site; comparisons call the predicate
//	   entries
//	2  the narrowed inline paths in front of those calls (the default):
//	   x + y and x - y with one-word coefficients, x * y with one-word
//	   coefficients, comparisons with a constant zero with no call, and
//	   comparisons of two values with one-word coefficients
//	3  level 2's paths, unchanged, then the kernel's own first paths
//	   promoted inline behind them, for one-word coefficients: add and
//	   subtract at exponents up to 14 apart, comparisons, min and max,
//	   integral rounding and quantize to a coarser exponent
//	   (multiply's, one-word coefficients, is level 2's). Every operand
//	   pair level 2 decides inline runs level 2's code; the inline
//	   results are the kernel's by construction.
//
// The decimal128 operators, comparisons and min and max are expanded by
// ssacompile's decimal expand pass, which reads the same setting; the
// rounding here (bidRounding) follows it, and so does decimal64
// (bid64BelowFull). base.ParseFlags rejects any other value.
func ubdLevel() int { return base.Debug.DecimalInline }

// ubdLevel3 reports whether ubdLevel is 3: level 2's lowering, with the
// kernel's first paths promoted inline behind level 2's.
func ubdLevel3() bool { return ubdLevel() == base.DecimalInlineFull }

// ubdLowered reports whether the decimal128 operation on x is lowered as
// the kernel call, with the fast paths of ubdLevel in front of it: every
// decimal128 operation on a target of ir.SoftwareDecimalFastPaths.
func ubdLowered(x *ssa.Value) bool {
	return x.Type.Kind() == types.TDECIMAL128 && ir.SoftwareDecimalFastPaths()
}

// ubdEarlyExit is the value val where fast holds, else what slow builds (a
// kernel call): one of the kernel entry's first paths, at the call site.
// val is computed before the branch, so it must be cheap and safe for any
// operand.
func (s *state) ubdEarlyExit(rt *types.Type, fast, val *ssa.Value, slow func() *ssa.Value) *ssa.Value {
	res := ssaMarker("ubdexit")
	bSlow := s.f.NewBlock(block.BlockPlain)
	bAfter := s.f.NewBlock(block.BlockPlain)
	b := s.endBlock()
	b.Kind = block.BlockIf
	b.SetControl(fast)
	bFast := s.f.NewBlock(block.BlockPlain)
	b.AddEdgeTo(bFast)
	b.AddEdgeTo(bSlow)
	s.startBlock(bFast)
	s.vars[res] = val
	s.endBlock().AddEdgeTo(bAfter)
	s.startBlock(bSlow)
	s.vars[res] = slow()
	s.endBlock().AddEdgeTo(bAfter)
	s.startBlock(bAfter)
	r := s.variable(res, rt)
	delete(s.vars, res)
	return r
}
