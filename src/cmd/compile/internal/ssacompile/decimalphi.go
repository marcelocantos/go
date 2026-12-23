// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssacompile

import (
	"cmd/compile/internal/ssa"
	"cmd/compile/internal/ssa/ssaop"
	ctypes "cmd/compile/internal/types"
	"internal/bid"
)

// decimalPhiForm keeps a decimal variable that a loop carries in the
// native encoding, on a target that lowers decimals to DFP instructions
// (types.DecimalDFP). A decimal variable holds the memory form, the
// native encoding XORed with the encoding of 0E+0, so a running sum is
// changed to the native encoding at the top of each iteration and back
// at the bottom: the two conversions cancel between operations, but not
// across the phi that joins the iterations.
//
// A phi whose arguments are conversions (or constants) and some of whose
// uses are conversions is replaced by a phi of the arguments before
// their conversion, and the old phi becomes the conversion of the new
// one, for its other uses and for the debug information of the
// variable. Late opt then cancels the conversions in the loop. The
// conversion is the same XOR in both directions: DPDNative128 and
// DPDMemory128 on a whole decimal128, an Xor64 with DPDZero64 or
// DPDZero128Hi on a word.
func decimalPhiForm(f *ssa.Func) {
	if !ctypes.DecimalDFP() {
		return
	}
	for range 4 { // a phi that takes another's result goes next round
		uses := make(map[*ssa.Value][]phiUse)
		var phis []*ssa.Value
		for _, b := range f.Blocks {
			for _, v := range b.Values {
				if v.Op == ssaop.OpPhi {
					phis = append(phis, v)
				}
				for i, a := range v.Args {
					if a.Op != ssaop.OpPhi {
						continue
					}
					u := phiUse{v: v, i: i, b: b}
					if v.Op == ssaop.OpPhi {
						u.b = b.Preds[i].Block()
					}
					uses[a] = append(uses[a], u)
				}
			}
			for i, c := range b.ControlValues() {
				if c.Op == ssaop.OpPhi {
					uses[c] = append(uses[c], phiUse{i: i, b: b})
				}
			}
		}
		changed := false
		for _, v := range phis {
			if decimalPhiNative(f, v, uses[v]) {
				changed = true
			}
		}
		if !changed {
			return
		}
	}
}

// phiUse is a use of a phi: argument i of v, or control i of b if v is
// nil. b is the block where the value is needed: v's block, or for a phi
// v the predecessor it comes from.
type phiUse struct {
	v *ssa.Value
	i int
	b *ssa.Block
}

// phiConversion describes the memory-form conversion of a phi's values.
type phiConversion struct {
	whole bool  // DPDNative128/DPDMemory128 on a decimal128
	mask  int64 // else Xor64 with this
}

// of reports whether w converts a value, and which.
func (c *phiConversion) of(w *ssa.Value) (*ssa.Value, bool) {
	if c.whole {
		if w.Op == ssaop.OpDPDNative128 || w.Op == ssaop.OpDPDMemory128 {
			return w.Args[0], true
		}
		return nil, false
	}
	if w.Op != ssaop.OpXor64 {
		return nil, false
	}
	for i, a := range w.Args {
		if a.Op == ssaop.OpConst64 && a.AuxInt == c.mask {
			return w.Args[1-i], true
		}
	}
	return nil, false
}

// constant returns the conversion of the constant a, or nil if a is not
// one this pass folds.
func (c *phiConversion) constant(f *ssa.Func, a *ssa.Value) *ssa.Value {
	if c.whole {
		// Decimal128Make lo hi: the conversion changes the high word.
		if a.Op != ssaop.OpDecimal128Make || a.Args[0].Op != ssaop.OpConst64 || a.Args[1].Op != ssaop.OpConst64 {
			return nil
		}
		hi := f.ConstInt64(a.Args[1].Type, a.Args[1].AuxInt^int64(bid.DPDZero128Hi))
		return f.Entry.NewValue2(a.Pos, ssaop.OpDecimal128Make, a.Type, a.Args[0], hi)
	}
	if a.Op != ssaop.OpConst64 {
		return nil
	}
	return f.ConstInt64(a.Type, a.AuxInt^c.mask)
}

// decimalPhiNative applies decimalPhiForm to the phi v with uses uses.
func decimalPhiNative(f *ssa.Func, v *ssa.Value, uses []phiUse) bool {
	var c phiConversion
	switch {
	case v.Type.IsDecimal() && v.Type.Size() == 16:
		c.whole = true
	case v.Type.Size() == 8 && !v.Type.IsFloat():
		// The mask is the one a use converts with.
		for _, u := range uses {
			if u.v == nil || u.v.Op != ssaop.OpXor64 {
				continue
			}
			for _, a := range u.v.Args {
				if a.Op == ssaop.OpConst64 && (a.AuxInt == int64(bid.DPDZero64) || a.AuxInt == int64(bid.DPDZero128Hi)) {
					c.mask = a.AuxInt
				}
			}
		}
		if c.mask == 0 {
			return false
		}
	default:
		return false
	}
	converts := func(u phiUse) bool {
		if u.v == nil || u.v.Op == ssaop.OpPhi {
			return false
		}
		x, ok := c.of(u.v)
		return ok && x == v
	}

	// What the change removes and what it adds, counted in conversions:
	// a use that converts v cancels; any other needs the memory form,
	// converted once in each block where it is needed.
	removed, added := 0, 0
	blocks := make(map[*ssa.Block]bool)
	for _, u := range uses {
		switch {
		case u.v == v:
			// its own argument: the new phi
		case converts(u):
			removed++
		case !blocks[u.b]:
			blocks[u.b] = true
			added++
		}
	}
	if removed == 0 {
		return false
	}
	args := make([]*ssa.Value, len(v.Args))
	for i, a := range v.Args {
		switch x, ok := c.of(a); {
		case a == v:
			args[i] = nil // the new phi itself
		case ok:
			args[i] = x
			if a.Uses == 1 {
				removed++
			}
		default:
			if args[i] = c.constant(f, a); args[i] == nil {
				return false
			}
		}
	}
	if removed <= added {
		return false
	}

	p := v.Block.NewValue0(v.Pos, ssaop.OpPhi, v.Type)
	for _, a := range args {
		if a == nil {
			a = p
		}
		p.AddArg(a)
	}
	memoryForm := func(b *ssa.Block) *ssa.Value {
		if c.whole {
			return b.NewValue1(v.Pos, ssaop.OpDPDMemory128, v.Type, p)
		}
		return b.NewValue2(v.Pos, ssaop.OpXor64, v.Type, p, f.ConstInt64(v.Type, c.mask))
	}
	// The other uses take the memory form in the blocks that need it,
	// not in v's block, which may be a loop's header: the value after
	// the loop is converted once.
	conv := make(map[*ssa.Block]*ssa.Value)
	for _, u := range uses {
		if u.v == v || converts(u) || u.b == v.Block {
			continue
		}
		w := conv[u.b]
		if w == nil {
			w = memoryForm(u.b)
			conv[u.b] = w
		}
		if u.v == nil {
			u.b.ReplaceControl(u.i, w)
		} else {
			u.v.SetArg(u.i, w)
		}
	}
	// v becomes the memory form of p, for the uses that convert it back,
	// which cancel, for any use in its own block, and for the
	// debug information of its variable.
	if c.whole {
		v.Reset(ssaop.OpDPDMemory128)
		v.AddArg(p)
	} else {
		v.Reset(ssaop.OpXor64)
		v.AddArg2(p, f.ConstInt64(v.Type, c.mask))
	}
	if !c.whole && c.mask == int64(bid.DPDZero64) {
		decimalPhiFloat(f, p)
	}
	if f.Pass.Debug > 0 {
		f.Warnl(v.Pos, "decimal phi %v kept native as %v", v, p)
	}
	return true
}

// decimalPhiFloat moves the native decimal64 phi p, a uint64, to the
// floating-point registers, where the decimal instructions take it: p
// becomes the bits of a float64 phi of its arguments' bits as floats.
// After lowering, the moves between the register files cancel (LDGR of
// LGDR, MTVSRD of MFVSRD), between the phi and the instructions that
// make and use its values, so that the loop variable stays in an FPR.
func decimalPhiFloat(f *ssa.Func, p *ssa.Value) {
	pf := p.Block.NewValue0(p.Pos, ssaop.OpPhi, f.Config.Types.Float64)
	for i, a := range p.Args {
		if a == p {
			pf.AddArg(pf)
			continue
		}
		pred := p.Block.Preds[i].Block()
		pf.AddArg(pred.NewValue1(p.Pos, ssaop.OpDecimalBitsToFloat, f.Config.Types.Float64, a))
	}
	p.Reset(ssaop.OpDecimalFloatToBits)
	p.AddArg(pf)
}
