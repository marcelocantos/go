// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssacompile

import (
	"internal/bid"

	"cmd/compile/internal/ir"
	"cmd/compile/internal/ssa"
	"cmd/compile/internal/ssa/rewrite/dec64"
	"cmd/compile/internal/ssa/ssaop"
	"cmd/compile/internal/types"
)

// softdecimal removes the decimal64 and decimal128 types from the values that
// remain after ssagen, which has already lowered the decimal operators and
// conversions: to calls of the runtime or of internal/bid, to inline integer
// code for the common cases of decimal128 on arm64 and amd64 (ssagen's bid
// files), or, on linux/ppc64le, to the DPD operations that become POWER's
// decimal instructions (ssagen's dpd.go). Unlike softfloat, this pass always
// runs: on every target what is left of a decimal value is its words.
//
// For decimal64 (8 bytes), values are retyped to uint64.
// For decimal128 (16 bytes), decomposition into two uint64 halves is handled
// by expand_calls (Decimal128Make/Lo/Hi ops) and the decomposeBuiltin pass
// (dec.rules). This pass handles Neg128D for decimal128, and splits the
// whole-value decimal128 DPD ops into their word forms (splitDPD128).
// Where types.Decimal128Whole (linux/ppc64le), decomposeBuiltin leaves
// decimal128 values whole; the back end keeps each in an FPR pair register
// and lowers Decimal128Make/Hi/Lo to moves between it and other registers.
func softdecimal(f *ssa.Func) {
	for _, b := range f.Blocks {
		for _, v := range b.Values {
			if splitDPD128(f, v) {
				continue
			}
			if v.Type.IsDecimal() {
				if v.Type.Size() == 8 {
					// decimal64: retype to uint64
					f.UnCache(v)
					switch v.Op {
					case ssaop.OpPhi, ssaop.OpLoad, ssaop.OpArg:
						v.Type = f.Config.Types.UInt64
					case ssaop.OpConst64D:
						v.Op = ssaop.OpConst64
						v.Type = f.Config.Types.UInt64
					case ssaop.OpNeg64D:
						arg0 := v.Args[0]
						if ir.DecimalDPD() {
							// Floating Negate, as for decimal128.
							v.Reset(ssaop.OpDPDNegWord)
							v.Type = f.Config.Types.UInt64
							v.AddArg(arg0)
							break
						}
						v.Reset(ssaop.OpXor64)
						v.Type = f.Config.Types.UInt64
						v.AddArg(arg0)
						mask := v.Block.NewValue0(v.Pos, ssaop.OpConst64, v.Type)
						mask.AuxInt = -0x8000000000000000
						v.AddArg(mask)
					}
				} else {
					// decimal128: only Neg128D needs handling here.
					// Decomposition (Phi/Load/Arg/Store) is handled by
					// expand_calls + decomposeBuiltin (dec.rules).
					switch v.Op {
					case ssaop.OpNeg128D:
						f.UnCache(v)
						arg0 := v.Args[0]
						lo := v.Block.NewValue1(v.Pos, ssaop.OpDecimal128Lo, f.Config.Types.UInt64, arg0)
						hi := v.Block.NewValue1(v.Pos, ssaop.OpDecimal128Hi, f.Config.Types.UInt64, arg0)
						var newHi *ssa.Value
						if ir.DecimalDPD() {
							// Floating Negate on the high word, whose
							// sign bit the memory form shares.
							newHi = v.Block.NewValue1(v.Pos, ssaop.OpDPDNegWord, f.Config.Types.UInt64, hi)
						} else {
							mask := v.Block.NewValue0(v.Pos, ssaop.OpConst64, f.Config.Types.UInt64)
							mask.AuxInt = -0x8000000000000000
							if ir.DecimalUBD128() {
								mask.AuxInt = bid.UBDSignHi
							}
							newHi = v.Block.NewValue2(v.Pos, ssaop.OpXor64, f.Config.Types.UInt64, hi, mask)
						}
						v.Reset(ssaop.OpDecimal128Make)
						v.AddArg(lo)
						v.AddArg(newHi)
					}
				}
			} else if (v.Op == ssaop.OpStore || v.Op == ssaop.OpZero || v.Op == ssaop.OpMove) && v.Aux.(*types.Type).IsDecimal() && v.Aux.(*types.Type).Size() == 8 {
				// decimal64 Store/Zero/Move: retype Aux to uint64
				v.Aux = f.Config.Types.UInt64
			}
		}
	}

	if f.Config.RegSize == 4 {
		// On 32-bit architectures, decompose the uint64 values introduced
		// above, as softfloat does. This has to run now: the dec64 rule for
		// Arg does not fire during the decompose builtin pass.
		decomposeBuiltin(f)
		applyRewrite(f, dec64.RewriteBlock, dec64.RewriteValue, ssa.RemoveDeadValues)
	}
}

// dpd128Words maps each decimal128 DPD op on whole values to its word form.
var dpd128Words = map[ssaop.Op]ssaop.Op{
	ssaop.OpDPDAdd128:             ssaop.OpDPDAdd128W,
	ssaop.OpDPDSub128:             ssaop.OpDPDSub128W,
	ssaop.OpDPDMul128:             ssaop.OpDPDMul128W,
	ssaop.OpDPDDiv128:             ssaop.OpDPDDiv128W,
	ssaop.OpDPDEq128:              ssaop.OpDPDEq128W,
	ssaop.OpDPDLess128:            ssaop.OpDPDLess128W,
	ssaop.OpDPDLeq128:             ssaop.OpDPDLeq128W,
	ssaop.OpDPDWiden:              ssaop.OpDPDWidenW,
	ssaop.OpDPDNarrow:             ssaop.OpDPDNarrowW,
	ssaop.OpDPDFromInt64To128:     ssaop.OpDPDFromInt64To128W,
	ssaop.OpDPDToInt64From128:     ssaop.OpDPDToInt64From128W,
	ssaop.OpDPDRoundToIntegral128: ssaop.OpDPDRoundToIntegral128W,
	ssaop.OpDPDQuantize128:        ssaop.OpDPDQuantize128W,
	ssaop.OpDPDQuantizeDRN128:     ssaop.OpDPDQuantizeDRN128W,
	ssaop.OpDPDQuantizeVarDRN128:  ssaop.OpDPDQuantizeVarDRN128W,
	ssaop.OpDPDTestDataClass128:   ssaop.OpDPDTestDataClass128W,
	ssaop.OpDPDSameQuantum128:     ssaop.OpDPDSameQuantum128W,
	ssaop.OpDPDTestSign128:        ssaop.OpDPDTestSign128W,
	ssaop.OpDPDExpLess128:         ssaop.OpDPDExpLess128W,
	ssaop.OpDPDInsertExp128:       ssaop.OpDPDInsertExp128W,
	ssaop.OpDPDExtractExp128:      ssaop.OpDPDExtractExp128W,
	ssaop.OpDPDInsertBiasedExp128: ssaop.OpDPDInsertBiasedExp128W,
	ssaop.OpDPDLogb128:            ssaop.OpDPDLogb128W,
	ssaop.OpDPDDecodeBCD128:       ssaop.OpDPDDecodeBCD128W,
}

// splitDPD128 splits v if it is a decimal128 DPD op on whole values, and
// reports whether it was one. Each decimal128 operand becomes its two
// words, high first, and a decimal128 result is rebuilt with
// Decimal128Make from the (hi, lo) tuple of the word op; the
// decomposeBuiltin pass then folds the Decimal128Hi and Decimal128Lo of
// each Decimal128Make. DPDNative128 and DPDMemory128 are the XOR of the
// high word with the zero mask.
func splitDPD128(f *ssa.Func, v *ssa.Value) bool {
	u64 := f.Config.Types.UInt64
	switch v.Op {
	case ssaop.OpDPDNative128, ssaop.OpDPDMemory128:
		f.UnCache(v)
		x := v.Args[0]
		lo := v.Block.NewValue1(v.Pos, ssaop.OpDecimal128Lo, u64, x)
		hi := v.Block.NewValue1(v.Pos, ssaop.OpDecimal128Hi, u64, x)
		hi = v.Block.NewValue2(v.Pos, ssaop.OpXor64, u64, hi, f.ConstInt64(u64, int64(bid.DPDZero128Hi)))
		v.Reset(ssaop.OpDecimal128Make)
		v.AddArg2(lo, hi)
		return true
	}
	wop, ok := dpd128Words[v.Op]
	if !ok {
		return false
	}
	f.UnCache(v)
	var args []*ssa.Value
	for _, a := range v.Args {
		if a.Type.IsDecimal() && a.Type.Size() == 16 {
			args = append(args,
				v.Block.NewValue1(v.Pos, ssaop.OpDecimal128Hi, u64, a),
				v.Block.NewValue1(v.Pos, ssaop.OpDecimal128Lo, u64, a))
		} else {
			args = append(args, a)
		}
	}
	if !v.Type.IsDecimal() {
		aux := v.AuxInt
		v.Reset(wop)
		v.AuxInt = aux
		v.AddArgs(args...)
		return true
	}
	w := v.Block.NewValue0I(v.Pos, wop, types.NewTuple(u64, u64), v.AuxInt)
	w.AddArgs(args...)
	v.Reset(ssaop.OpDecimal128Make)
	v.AddArg2(
		v.Block.NewValue1(v.Pos, ssaop.OpSelect1, u64, w),
		v.Block.NewValue1(v.Pos, ssaop.OpSelect0, u64, w))
	return true
}
