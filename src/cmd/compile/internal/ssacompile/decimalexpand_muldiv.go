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

// The decimal128 multiplication and division: Mul128D and Div128D.

// mul128 expands x * y.
func (d *dexp) mul128(x, y *ssa.Value) *ssa.Value {
	if ir.DecimalDPD() {
		return d.dpdArith128(ssaop.OpDPDMul128, x, y)
	}
	if !ir.SoftwareDecimalFastPaths() {
		return d.softOp128("dmul128", x, y)
	}
	if ubdLevel() >= 2 {
		return d.ubdMulFast(d.v.Type, x, y)
	}
	return d.ubdKernelOp128("ubdMulTTE128", x, y)
}

// div128 expands x / y. On arm64 and amd64 it is the kernel call at every
// ubdLevel: no division is decided inline.
func (d *dexp) div128(x, y *ssa.Value) *ssa.Value {
	if ir.DecimalDPD() {
		return d.dpdArith128(ssaop.OpDPDDiv128, x, y)
	}
	if !ir.SoftwareDecimalFastPaths() {
		return d.softOp128("ddiv128", x, y)
	}
	return d.ubdKernelOp128("ubdDivTTE128", x, y)
}

// ubdMulFast lowers x * y on decimal128 to decimal128-go's first-level
// multiply path (d128_multiply_rnd_ctxnull's fast entry) in front of the
// kernel call (ubdLevel 2): both coefficients of one word, the sum of the
// exponents in the format, and the 64×64 product below 2^112, so below
// 10^34: the exact result at the sum of the exponents, the preferred one,
// with the sign the XOR of the operands' (a zero's included). Every other
// pair, the kernel call.
//
// The three tests are one unsigned comparison with 12287, after an
// unconditional multiply: the sum of the exponents biased by 6176, in the
// format when it is at most 12287 (below 2^14; an underflow wraps above
// it), ORed with the product's bits from 2^112 up (its high word shifted
// right by 48) moved to 2^14 and up, and with the OR of the high words
// shifted left past qExp and sign, the one-word test every level-2 path
// uses, whose bits land at 2^15 and up (it also rules out the special
// values, whose coefficients begin 0x1F there). A product of operands that
// fail the test is discarded. The sum itself goes into the result's header.
//
// One branch, not three: with the tests as guards (one before the
// multiply, one or two after), the extra blocks changed the register
// assignment at the merge, and a caller's loop (microbench's
// Mul/128/cents and d16) reloaded its loop-carried state from the stack
// each iteration, 40-60% slower.
//
// Until 2026-11-27 this path took factors below 2^56, which needed no test
// of the product, and sent to the kernel the products of word factors of
// 2^56 (about 7.2e16) or more that still fit, which level 3 then took
// inline (research/ubd-size, "Multiply's 2^56 bound, reviewed"). This form
// is 20 instructions a site on arm64, as that one was, and 27 on amd64
// against 28.
func (d *dexp) ubdMulFast(rt *types.Type, x, y *ssa.Value) *ssa.Value {
	result := &dvar{"ubdmul1"}
	u64, boolT := types.Types[types.TUINT64], types.Types[types.TBOOL]
	c := func(v int64) *ssa.Value { return d.constInt64(u64, v) }
	xh, yh := d.newValue1(ssaop.OpDecimal128Hi, u64, x), d.newValue1(ssaop.OpDecimal128Hi, u64, y)
	xl, yl := d.newValue1(ssaop.OpDecimal128Lo, u64, x), d.newValue1(ssaop.OpDecimal128Lo, u64, y)
	shift := c(bid.UBDExpShift)
	exp := d.newValue2(ssaop.OpAdd64, u64, d.newValue2(ssaop.OpRsh64x64, u64, xh, shift), d.newValue2(ssaop.OpRsh64x64, u64, yh, shift))
	product := d.newValue2(ssaop.OpMul64uhilo, types.NewTuple(u64, u64), xl, yl)
	phi, plo := d.newValue1(ssaop.OpSelect0, u64, product), d.newValue1(ssaop.OpSelect1, u64, product)
	// One unsigned comparison: the exponent sum biased by 6176, in the
	// format when it is at most 12287 (below 2^14; an underflow wraps
	// above it), ORed with the product's bits from 2^112 up moved to 2^14
	// and up, and with the high coefficient bits of both operands moved
	// to 2^15 and up.
	const expBits = 14
	if bid.MaxExp128-bid.MinExp128 >= 1<<expBits || 64-bid.UBDExpShift+1 <= expBits {
		d.Fatalf("ubdMulFast: the exponent range needs more than %d bits", expBits)
	}
	check := d.newValue2(ssaop.OpAdd64, u64, exp, c(-bid.MinExp128))
	check = d.newValue2(ssaop.OpOr64, u64, check, d.newValue2(ssaop.OpLsh64x64, u64, d.newValue2(ssaop.OpRsh64Ux64, u64, phi, c(48)), c(expBits)))
	check = d.newValue2(ssaop.OpOr64, u64, check, d.newValue2(ssaop.OpLsh64x64, u64, d.newValue2(ssaop.OpOr64, u64, xh, yh), c(64-bid.UBDExpShift+1)))

	fits := d.newValue2(ssaop.OpLeq64U, boolT, check, c(bid.MaxExp128-bid.MinExp128))

	bSlow := d.f.NewBlock(block.BlockPlain)
	bAfter := d.f.NewBlock(block.BlockPlain)
	b := d.endBlock()
	b.Kind = block.BlockIf
	b.SetControl(fits)
	bFast := d.f.NewBlock(block.BlockPlain)
	b.AddEdgeTo(bFast)
	b.AddEdgeTo(bSlow)
	d.startBlock(bFast)
	sign := d.newValue2(ssaop.OpAnd64, u64, d.newValue2(ssaop.OpXor64, u64, xh, yh), c(bid.UBDSignHi))
	header := d.newValue2(ssaop.OpOr64, u64, sign, d.newValue2(ssaop.OpLsh64x64, u64, exp, shift))
	d.vars[result] = d.newValue2(ssaop.OpDecimal128Make, rt, plo, d.newValue2(ssaop.OpOr64, u64, header, phi))
	d.endBlock().AddEdgeTo(bAfter)

	d.startBlock(bSlow)
	// Level 3 has nothing more inline here: its word path (ubdMulWord3,
	// the kernel's ubdMulShort128) took the products of one-word
	// coefficients below 2^112, which this path now takes.
	d.vars[result] = d.ubdKernelOp128("ubdMulTTE128", x, y)
	d.endBlock().AddEdgeTo(bAfter)
	d.startBlock(bAfter)
	return d.variable(result, rt)
}
