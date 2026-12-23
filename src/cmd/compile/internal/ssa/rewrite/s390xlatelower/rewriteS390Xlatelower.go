// Code generated from _gen/S390Xlatelower.rules using 'go generate'; DO NOT EDIT.

package s390xlatelower

import "cmd/compile/internal/ssa/ssaop"
import "cmd/compile/internal/ssa"

func RewriteValue(v *ssa.Value) bool {
	switch v.Op {
	case ssaop.OpS390XFMOVDstore:
		return rewriteValue_OpS390XFMOVDstore(v)
	case ssaop.OpS390XLGDR:
		return rewriteValue_OpS390XLGDR(v)
	case ssaop.OpS390XPairMake:
		return rewriteValue_OpS390XPairMake(v)
	}
	return false
}
func rewriteValue_OpS390XFMOVDstore(v *ssa.Value) bool {
	v_2 := v.Args[2]
	v_1 := v.Args[1]
	v_0 := v.Args[0]
	// match: (FMOVDstore [off] {sym} ptr (PairWord [0] x) mem)
	// result: (PairStoreHi [off] {sym} ptr x mem)
	for {
		off := ssa.AuxIntToInt32(v.AuxInt)
		sym := ssa.AuxToSym(v.Aux)
		ptr := v_0
		if v_1.Op != ssaop.OpS390XPairWord || ssa.AuxIntToInt8(v_1.AuxInt) != 0 {
			break
		}
		x := v_1.Args[0]
		mem := v_2
		v.Reset(ssaop.OpS390XPairStoreHi)
		v.AuxInt = ssa.Int32ToAuxInt(off)
		v.Aux = ssa.SymToAux(sym)
		v.AddArg3(ptr, x, mem)
		return true
	}
	// match: (FMOVDstore [off] {sym} ptr (PairWord [1] x) mem)
	// result: (PairStoreLo [off] {sym} ptr x mem)
	for {
		off := ssa.AuxIntToInt32(v.AuxInt)
		sym := ssa.AuxToSym(v.Aux)
		ptr := v_0
		if v_1.Op != ssaop.OpS390XPairWord || ssa.AuxIntToInt8(v_1.AuxInt) != 1 {
			break
		}
		x := v_1.Args[0]
		mem := v_2
		v.Reset(ssaop.OpS390XPairStoreLo)
		v.AuxInt = ssa.Int32ToAuxInt(off)
		v.Aux = ssa.SymToAux(sym)
		v.AddArg3(ptr, x, mem)
		return true
	}
	return false
}
func rewriteValue_OpS390XLGDR(v *ssa.Value) bool {
	v_0 := v.Args[0]
	// match: (LGDR (PairWord [i] x))
	// result: (PairLGDR [i] x)
	for {
		if v_0.Op != ssaop.OpS390XPairWord {
			break
		}
		i := ssa.AuxIntToInt8(v_0.AuxInt)
		x := v_0.Args[0]
		v.Reset(ssaop.OpS390XPairLGDR)
		v.AuxInt = ssa.Int8ToAuxInt(i)
		v.AddArg(x)
		return true
	}
	return false
}
func rewriteValue_OpS390XPairMake(v *ssa.Value) bool {
	v_1 := v.Args[1]
	v_0 := v.Args[0]
	// match: (PairMake (LDGR hi) (LDGR lo))
	// result: (PairLDGR hi lo)
	for {
		if v_0.Op != ssaop.OpS390XLDGR {
			break
		}
		hi := v_0.Args[0]
		if v_1.Op != ssaop.OpS390XLDGR {
			break
		}
		lo := v_1.Args[0]
		v.Reset(ssaop.OpS390XPairLDGR)
		v.AddArg2(hi, lo)
		return true
	}
	return false
}
func RewriteBlock(b *ssa.Block) bool {
	return false
}
