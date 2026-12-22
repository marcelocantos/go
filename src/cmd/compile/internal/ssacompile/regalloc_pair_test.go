// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssacompile

import (
	"fmt"
	"math/rand"
	"testing"

	"cmd/compile/internal/ssa"
	"cmd/compile/internal/ssa/ssabase"
	"cmd/compile/internal/ssa/ssaop"
	"cmd/compile/internal/types"
)

// Tests of register allocation with pair registers, which hold a whole
// decimal128: ppc64le's P0-P15, where Pn is the FPR pair F2n:F2n+1, and
// s390x's P0, P1, P4, P5, P8, P9, P12 and P13, where Pn is Fn:Fn+2, so
// that its pairs interleave (P0 = F0:F2, P1 = F1:F3).
//
// The tests give a few existing ops the register specs of decimal128
// operations for the duration of a test (pairTest.spec). A decimal128
// value may live only in a pair register (Decimal128RegMask = the pairs).
// Each test runs on both targets (forEachPairArch), naming registers by
// their ppc64le roles, which pairArch.names maps to s390x's.

// A pairArch is a target with pair registers and the ops the tests use.
type pairArch struct {
	arch string
	// Ops whose register specs the tests replace.
	opDecLoad  ssaop.Op // (ptr, mem) -> decimal128
	opDecOp    ssaop.Op // (decimal128, decimal128) -> decimal128
	opDecStore ssaop.Op // (ptr, decimal128, mem)
	opF64Load  ssaop.Op // (ptr, mem) -> float64, in a register the test names
	opF64Store ssaop.Op // (ptr, float64, mem)
	opClobber  ssaop.Op // (float64) -> float64, clobbering registers the test names
	opVecLoad  ssaop.Op // (ptr, idx, mem) -> vecType in an FPR's register
	opVecStore ssaop.Op // (ptr, idx, vecType, mem)
	// vector says opVecLoad makes a vec128, in the VSR that contains
	// the FPR; on s390x, whose SSA has no vector values, it makes a
	// float64 (pairTest.vecType).
	vector      bool
	names       map[string]string // ppc64le register name -> this target's
	highestPair string
}

var pairArchs = []*pairArch{
	{
		arch:      "ppc64le",
		opDecLoad: ssaop.OpPPC64FMOVDload, opDecOp: ssaop.OpPPC64FADD, opDecStore: ssaop.OpPPC64FMOVSstore,
		opF64Load: ssaop.OpPPC64FMOVSload, opF64Store: ssaop.OpPPC64FMOVDstore, opClobber: ssaop.OpPPC64FNEG,
		opVecLoad: ssaop.OpPPC64FMOVSloadidx, opVecStore: ssaop.OpPPC64FMOVSstoreidx,
		vector:      true,
		highestPair: "P15",
	},
	{
		// P1 = F2:F3 on ppc64le plays P4 = F4:F6 here, and P2 = F4:F5
		// plays P5 = F5:F7, which interleaves with P4.
		arch:      "s390x",
		opDecLoad: ssaop.OpS390XFMOVDload, opDecOp: ssaop.OpS390XCPSDR, opDecStore: ssaop.OpS390XFMOVSstore,
		opF64Load: ssaop.OpS390XFMOVSload, opF64Store: ssaop.OpS390XFMOVDstore, opClobber: ssaop.OpS390XLPDFR,
		opVecLoad: ssaop.OpS390XFMOVSloadidx, opVecStore: ssaop.OpS390XFMOVSstoreidx,
		names: map[string]string{
			"P1": "P4", "F2": "F4", "F3": "F6",
			"P2": "P5", "F4": "F5", "F5": "F7",
		},
		highestPair: "P13",
	},
}

// forEachPairArch runs f as a subtest on each target with pair registers.
func forEachPairArch(t *testing.T, f func(t *testing.T, a *pairArch)) {
	for _, a := range pairArchs {
		t.Run(a.arch, func(t *testing.T) { f(t, a) })
	}
}

type pairTest struct {
	*pairArch
	t    *testing.T
	c    *Conf
	reg  map[string]ssaop.Register
	pmsk ssaop.RegMask // the pair registers
	fmsk ssaop.RegMask // the FPRs
	gp   ssaop.RegMask // pointer registers
}

// name returns this target's register for the ppc64le register name n.
func (p *pairTest) name(n string) string {
	if m, ok := p.names[n]; ok {
		return m
	}
	return n
}

func newPairTest(t *testing.T, a *pairArch) *pairTest {
	c := testConfigArch(t, a.arch)
	p := &pairTest{pairArch: a, t: t, c: c, reg: map[string]ssaop.Register{}}
	for i := range c.config.Registers {
		r := &c.config.Registers[i]
		p.reg[r.Name] = ssaop.Register(r.Num)
	}
	for _, pr := range c.config.RegPairs {
		p.pmsk = p.pmsk.AddReg(ssaop.Register(pr.Reg))
	}
	p.fmsk = c.config.FpRegMask
	p.gp = c.config.GpRegMask.AddReg(p.reg["SP"]).AddReg(p.reg["SB"])
	c.config.Decimal128RegMask = p.pmsk

	save := checkEnabled
	checkEnabled = true
	t.Cleanup(func() { checkEnabled = save })

	p.spec(p.opDecLoad, []ssaop.RegMask{p.gp}, p.pmsk, ssaop.RegMask{})
	p.spec(p.opDecOp, []ssaop.RegMask{p.pmsk, p.pmsk}, p.pmsk, ssaop.RegMask{})
	p.spec(p.opDecStore, []ssaop.RegMask{p.gp, p.pmsk}, ssaop.RegMask{}, ssaop.RegMask{})
	p.spec(p.opF64Load, []ssaop.RegMask{p.gp}, p.fmsk, ssaop.RegMask{})
	p.spec(p.opClobber, []ssaop.RegMask{p.fmsk}, p.fmsk, ssaop.RegMask{})
	p.spec(p.opVecLoad, []ssaop.RegMask{p.gp, p.gp}, p.fmsk, ssaop.RegMask{})
	p.spec(p.opVecStore, []ssaop.RegMask{p.gp, p.gp, p.fmsk}, ssaop.RegMask{}, ssaop.RegMask{})
	return p
}

// spec replaces op's register spec until the end of the test.
func (p *pairTest) spec(op ssaop.Op, in []ssaop.RegMask, out, clobbers ssaop.RegMask) {
	ri := ssaop.RegInfo{Clobbers: clobbers}
	for i, m := range in {
		ri.Inputs = append(ri.Inputs, ssaop.InputInfo{Idx: i, Regs: m})
	}
	if !out.Empty() {
		ri.Outputs = []ssaop.OutputInfo{{Idx: 0, Regs: out}}
	}
	save := ssaop.OpcodeTable[op].Reg
	ssaop.OpcodeTable[op].Reg = ri
	p.t.Cleanup(func() { ssaop.OpcodeTable[op].Reg = save })
}

func (p *pairTest) mask(names ...string) ssaop.RegMask {
	var m ssaop.RegMask
	for _, n := range names {
		r, ok := p.reg[p.name(n)]
		if !ok {
			p.t.Fatalf("no register %s", n)
		}
		m = m.AddReg(r)
	}
	return m
}

func (p *pairTest) dec() *types.Type { return types.Types[types.TDECIMAL128] }
func (p *pairTest) f64() *types.Type { return p.c.config.Types.Float64 }

// vecType is the type opVecLoad makes: a second kind of value in an FPR.
func (p *pairTest) vecType() *types.Type {
	if p.vector {
		return types.TypeVec128
	}
	return p.f64()
}

// run allocates registers for f, checks the function, and replays the
// allocated code (simulate).
func (p *pairTest) run(f fun) {
	p.t.Helper()
	n := f.f.NumValues()
	regalloc(f.f)
	checkFunc(f.f)
	simulate(p.t, f.f, n)
}

func (p *pairTest) home(v *ssa.Value) *ssabase.Register {
	r, ok := v.Block.Func.GetHome(v.ID).(*ssabase.Register)
	if !ok {
		p.t.Fatalf("%s is not in a register", v.LongString())
	}
	return r
}

// simState is the machine state of simulate: for each register and
// stack slot, the original value it holds.
type simState struct {
	regs  map[ssaop.Register]*ssa.Value
	slots map[slotKey]*ssa.Value
}

type slotKey struct {
	n   any
	off int64
}

func (s simState) clone() simState {
	c := simState{map[ssaop.Register]*ssa.Value{}, map[slotKey]*ssa.Value{}}
	for k, v := range s.regs {
		c.regs[k] = v
	}
	for k, v := range s.slots {
		c.slots[k] = v
	}
	return c
}

// simulate replays the allocated code of f along every path from the
// entry, entering each block at most twice per path, and checks that
// every argument, and every phi argument on each edge, is where its
// location says it is. Registers that share storage are modelled:
// writing a register destroys what its aliases held, and an
// instruction's clobbers destroy the aliases of the clobbered registers
// too. Values with IDs >= norig were created by register allocation.
func simulate(t *testing.T, f *ssa.Func, norig int) {
	t.Helper()
	aliases := f.Config.RegAliases
	var orig func(v *ssa.Value) *ssa.Value
	orig = func(v *ssa.Value) *ssa.Value {
		for {
			switch {
			case v.Op == ssaop.OpCopy || v.Op == ssaop.OpLoadReg || v.Op == ssaop.OpStoreReg:
				v = v.Args[0]
			case v.Op == ssaop.OpPhi && int(v.ID) >= norig:
				// A phi of copies of one value (reestablishSSA).
				v = v.Args[0]
			default:
				return v
			}
		}
	}
	type where struct {
		reg   ssaop.Register
		slot  slotKey
		isReg bool
	}
	locOf := func(v *ssa.Value) (where, bool) {
		switch h := f.GetHome(v.ID).(type) {
		case *ssabase.Register:
			if h.Name == "SP" || h.Name == "SB" {
				return where{}, false
			}
			return where{reg: ssaop.Register(h.Num), isReg: true}, true
		case ssa.LocalSlot:
			return where{slot: slotKey{h.N, h.Off}}, true
		}
		return where{}, false
	}
	get := func(st simState, w where) *ssa.Value {
		if w.isReg {
			return st.regs[w.reg]
		}
		return st.slots[w.slot]
	}
	write := func(st simState, r ssaop.Register, v *ssa.Value) {
		if aliases != nil {
			for m := aliases[r]; !m.Empty(); {
				a := m.PickReg()
				m = m.RemoveReg(a)
				delete(st.regs, a)
			}
		}
		if v == nil {
			delete(st.regs, r)
		} else {
			st.regs[r] = v
		}
	}
	paths := 0
	var walk func(b *ssa.Block, predIdx int, st simState, visits map[*ssa.Block]int, trail string)
	walk = func(b *ssa.Block, predIdx int, st simState, visits map[*ssa.Block]int, trail string) {
		trail += " " + b.String()
		// Phis read their arguments in parallel.
		var phiDefs []func()
		for _, v := range b.Values {
			if v.Op != ssaop.OpPhi {
				break
			}
			w, ok := locOf(v)
			if !ok || v.Type.IsMemory() {
				continue
			}
			a := v.Args[predIdx]
			if got, want := get(st, w), orig(a); got != want {
				t.Fatalf("path%s: %s: arg %d in %v holds %v, want %v\n%s", trail, v.LongString(), predIdx, f.GetHome(v.ID), got, want, f)
			}
			o := orig(v)
			phiDefs = append(phiDefs, func() {
				if w.isReg {
					write(st, w.reg, o)
				} else {
					st.slots[w.slot] = o
				}
			})
		}
		for _, d := range phiDefs {
			d()
		}
		for _, v := range b.Values {
			if v.Op == ssaop.OpPhi {
				continue
			}
			for i, a := range v.Args {
				if a.Type.IsMemory() || a.Type.IsFlags() {
					continue
				}
				if v.Op == ssaop.OpLoadReg && a.Op == ssaop.OpArg {
					continue
				}
				w, ok := locOf(a)
				if !ok {
					continue
				}
				if got, want := get(st, w), orig(a); got != want {
					t.Fatalf("path%s: %s: arg %d in %v holds %v, want %v\n%s", trail, v.LongString(), i, f.GetHome(a.ID), got, want, f)
				}
			}
			if !ssaop.OpcodeTable[v.Op].Generic {
				for m := ssaop.OpcodeTable[v.Op].Reg.Clobbers; !m.Empty(); {
					c := m.PickReg()
					m = m.RemoveReg(c)
					write(st, c, nil)
				}
			}
			if v.Type.IsMemory() || v.Type.IsFlags() {
				continue
			}
			if w, ok := locOf(v); ok {
				if w.isReg {
					write(st, w.reg, orig(v))
				} else {
					st.slots[w.slot] = orig(v)
				}
			}
		}
		if len(b.Succs) == 0 {
			paths++
			return
		}
		for _, e := range b.Succs {
			if visits[e.B] >= 2 {
				paths++
				continue
			}
			visits[e.B]++
			walk(e.B, e.I, st.clone(), visits, trail)
			visits[e.B]--
		}
	}
	visits := map[*ssa.Block]int{f.Entry: 1}
	walk(f.Entry, -1, simState{map[ssaop.Register]*ssa.Value{}, map[slotKey]*ssa.Value{}}, visits, "")
	if paths == 0 {
		t.Fatalf("simulate: no paths")
	}
}

// pairName returns the pair register holding v.
func (p *pairTest) pairOf(v *ssa.Value) string {
	r := p.home(v)
	if !r.Pair {
		p.t.Fatalf("decimal128 %s in %s, not a pair register", v.LongString(), r)
	}
	return r.Name
}

func TestPairEveryPair(t *testing.T) {
	forEachPairArch(t, func(t *testing.T, a *pairArch) {
		// As many live decimals as pairs take every pair, the highest included.
		p := newPairTest(t, a)
		N := len(p.c.config.RegPairs)
		entry := []any{
			Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
			Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
		}
		for i := 0; i < N; i++ {
			entry = append(entry, Valu(fmt.Sprintf("d%d", i), p.opDecLoad, p.dec(), int64(16*i), nil, "ptr", "mem"))
		}
		prev := "mem"
		for i := 0; i < N; i++ {
			name := fmt.Sprintf("st%d", i)
			entry = append(entry, Valu(name, p.opDecStore, types.TypeMem, int64(16*i), nil, "ptr", fmt.Sprintf("d%d", i), prev))
			prev = name
		}
		entry = append(entry, Exit(prev))
		f := p.c.Fun("entry", Bloc("entry", entry...))
		p.run(f)
		seen := map[string]bool{}
		for i := 0; i < N; i++ {
			seen[p.pairOf(f.values[fmt.Sprintf("d%d", i)])] = true
		}
		if len(seen) != N || !seen[p.highestPair] {
			t.Errorf("pairs used: %v, want all %d through %s", seen, N, p.highestPair)
		}
		if n := numSpills(f.blocks["entry"]); n != 0 {
			t.Errorf("%d spills, want 0\n%s", n, f.f)
		}
	})
}

func TestPairMoreDecimalsThanPairs(t *testing.T) {
	forEachPairArch(t, func(t *testing.T, a *pairArch) {
		// Four more live decimals than pairs: four must spill, and every use still reads
		// the right value.
		p := newPairTest(t, a)
		N := len(p.c.config.RegPairs) + 4
		entry := []any{
			Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
			Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
		}
		for i := 0; i < N; i++ {
			entry = append(entry, Valu(fmt.Sprintf("d%d", i), p.opDecLoad, p.dec(), int64(16*i), nil, "ptr", "mem"))
		}
		prev := "mem"
		for i := 0; i < N; i++ {
			name := fmt.Sprintf("st%d", i)
			entry = append(entry, Valu(name, p.opDecStore, types.TypeMem, int64(16*i), nil, "ptr", fmt.Sprintf("d%d", i), prev))
			prev = name
		}
		entry = append(entry, Exit(prev))
		f := p.c.Fun("entry", Bloc("entry", entry...))
		p.run(f)
		if n := numSpills(f.blocks["entry"]); n < 4 {
			t.Errorf("%d spills, want at least 4\n%s", n, f.f)
		}
	})
}

func TestPairOddFPREvictsPair(t *testing.T) {
	forEachPairArch(t, func(t *testing.T, a *pairArch) {
		// d is in P1 = F2:F3. A float64 that must go in F3 evicts it.
		p := newPairTest(t, a)
		p.spec(p.opF64Load, []ssaop.RegMask{p.gp}, p.mask("F3"), ssaop.RegMask{})
		p.spec(p.opDecLoad, []ssaop.RegMask{p.gp}, p.mask("P1"), ssaop.RegMask{})
		f := p.c.Fun("entry",
			Bloc("entry",
				Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
				Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
				Valu("d", p.opDecLoad, p.dec(), 0, nil, "ptr", "mem"),
				Valu("x", p.opF64Load, p.f64(), 16, nil, "ptr", "mem"),
				Valu("st1", p.opF64Store, types.TypeMem, 32, nil, "ptr", "x", "mem"),
				Valu("st2", p.opDecStore, types.TypeMem, 0, nil, "ptr", "d", "st1"),
				Exit("st2")))
		p.run(f)
		if got := p.home(f.values["x"]).Name; got != p.name("F3") {
			t.Errorf("x in %s, want F3", got)
		}
		if got := p.pairOf(f.values["d"]); got != p.name("P1") {
			t.Errorf("d in %s, want P1", got)
		}
	})
}

func TestPairEvictsTwoScalars(t *testing.T) {
	forEachPairArch(t, func(t *testing.T, a *pairArch) {
		// x is in F2 and y in F3; a decimal that must go in P1 evicts both.
		for _, both := range []bool{true, false} {
			t.Run(fmt.Sprint("both=", both), func(t *testing.T) {
				p := newPairTest(t, a)
				p.spec(p.opF64Load, []ssaop.RegMask{p.gp}, p.mask("F2"), ssaop.RegMask{})
				p.spec(p.opVecLoad, []ssaop.RegMask{p.gp, p.gp}, p.mask("F3"), ssaop.RegMask{})
				p.spec(p.opDecLoad, []ssaop.RegMask{p.gp}, p.mask("P1"), ssaop.RegMask{})
				vals := []any{
					Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
					Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
					Valu("x", p.opF64Load, p.f64(), 0, nil, "ptr", "mem"),
				}
				last := "x"
				if both {
					// y is a VSX value in VS3: evicting it keeps the whole vector.
					vals = append(vals, Valu("y", p.opVecLoad, p.vecType(), 0, nil, "ptr", "ptr", "mem"))
					last = "y"
				}
				vals = append(vals,
					Valu("d", p.opDecLoad, p.dec(), 0, nil, "ptr", "mem"),
					Valu("st1", p.opDecStore, types.TypeMem, 0, nil, "ptr", "d", "mem"),
					Valu("st2", p.opF64Store, types.TypeMem, 32, nil, "ptr", "x", "st1"),
					Valu("st3", p.opVecStore, types.TypeMem, 0, nil, "ptr", "ptr", last, "st2"),
					Exit("st3"))
				f := p.c.Fun("entry", Bloc("entry", vals...))
				p.run(f)
				if got := p.pairOf(f.values["d"]); got != p.name("P1") {
					t.Errorf("d in %s, want P1", got)
				}
			})
		}
	})
}

func TestPairClobberOddFPR(t *testing.T) {
	forEachPairArch(t, func(t *testing.T, a *pairArch) {
		// An instruction that writes F3 destroys the decimal in P1.
		p := newPairTest(t, a)
		p.spec(p.opDecLoad, []ssaop.RegMask{p.gp}, p.mask("P1"), ssaop.RegMask{})
		p.spec(p.opClobber, []ssaop.RegMask{p.fmsk}, p.fmsk, p.mask("F3"))
		f := p.c.Fun("entry",
			Bloc("entry",
				Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
				Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
				Valu("x", p.opF64Load, p.f64(), 16, nil, "ptr", "mem"),
				Valu("d", p.opDecLoad, p.dec(), 0, nil, "ptr", "mem"),
				Valu("y", p.opClobber, p.f64(), 0, nil, "x"),
				Valu("st1", p.opF64Store, types.TypeMem, 32, nil, "ptr", "y", "mem"),
				Valu("st2", p.opDecStore, types.TypeMem, 0, nil, "ptr", "d", "st1"),
				Exit("st2")))
		p.run(f)
		// d survives the clobber only by a copy to another pair or a spill.
		if numCopies(f.blocks["entry"])+numSpills(f.blocks["entry"]) == 0 {
			t.Errorf("no copy or spill of d around the clobber of F3\n%s", f.f)
		}
	})
}

func TestPairMixedPressure(t *testing.T) {
	forEachPairArch(t, func(t *testing.T, a *pairArch) {
		// Twelve decimals (24 FPRs) and twelve float64s (12 FPRs) live at
		// once: more than the 32 FPRs.
		p := newPairTest(t, a)
		const D, X = 12, 12
		entry := []any{
			Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
			Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
		}
		for i := 0; i < D || i < X; i++ {
			if i < X {
				entry = append(entry, Valu(fmt.Sprintf("x%d", i), p.opF64Load, p.f64(), int64(8*i), nil, "ptr", "mem"))
			}
			if i < D {
				entry = append(entry, Valu(fmt.Sprintf("d%d", i), p.opDecLoad, p.dec(), int64(16*i), nil, "ptr", "mem"))
			}
		}
		prev := "mem"
		for i := 0; i < D || i < X; i++ {
			if i < D {
				name := fmt.Sprintf("sd%d", i)
				entry = append(entry, Valu(name, p.opDecStore, types.TypeMem, int64(16*i), nil, "ptr", fmt.Sprintf("d%d", i), prev))
				prev = name
			}
			if i < X {
				name := fmt.Sprintf("sx%d", i)
				entry = append(entry, Valu(name, p.opF64Store, types.TypeMem, int64(8*i), nil, "ptr", fmt.Sprintf("x%d", i), prev))
				prev = name
			}
		}
		entry = append(entry, Exit(prev))
		f := p.c.Fun("entry", Bloc("entry", entry...))
		p.run(f)
		if numSpills(f.blocks["entry"]) == 0 {
			t.Errorf("no spills with 36 FPRs of live values\n%s", f.f)
		}
	})
}

func TestPairRepeatedOperand(t *testing.T) {
	forEachPairArch(t, func(t *testing.T, a *pairArch) {
		// x + x, and the result may take the dying operand's pair.
		p := newPairTest(t, a)
		f := p.c.Fun("entry",
			Bloc("entry",
				Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
				Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
				Valu("d", p.opDecLoad, p.dec(), 0, nil, "ptr", "mem"),
				Valu("e", p.opDecOp, p.dec(), 0, nil, "d", "d"),
				Valu("st", p.opDecStore, types.TypeMem, 0, nil, "ptr", "e", "mem"),
				Exit("st")))
		p.run(f)
		p.pairOf(f.values["e"])
	})
}

func TestPairOutputIsInputPair(t *testing.T) {
	forEachPairArch(t, func(t *testing.T, a *pairArch) {
		// a dies at a + b, so the result may reuse a's pair.
		p := newPairTest(t, a)
		f := p.c.Fun("entry",
			Bloc("entry",
				Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
				Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
				Valu("a", p.opDecLoad, p.dec(), 0, nil, "ptr", "mem"),
				Valu("b", p.opDecLoad, p.dec(), 16, nil, "ptr", "mem"),
				Valu("c", p.opDecOp, p.dec(), 0, nil, "a", "b"),
				Valu("st1", p.opDecStore, types.TypeMem, 0, nil, "ptr", "c", "mem"),
				Valu("st2", p.opDecStore, types.TypeMem, 16, nil, "ptr", "b", "st1"),
				Exit("st2")))
		p.run(f)
		if pa, pc := p.pairOf(f.values["a"]), p.pairOf(f.values["c"]); pa != pc {
			t.Errorf("c in %s, a in %s: want the dying operand's pair", pc, pa)
		}
	})
}

func TestPairNotAllocatableWithoutHalves(t *testing.T) {
	forEachPairArch(t, func(t *testing.T, a *pairArch) {
		// The allocator drops a pair register when either half is not
		// allocatable, and never places a value in it.
		p := newPairTest(t, a)
		f := p.c.Fun("entry",
			Bloc("entry",
				Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
				Exit("mem")))
		var s regAllocState
		s.init(f.f)
		defer s.close()
		for _, pr := range p.c.config.RegPairs {
			r, e, o := ssaop.Register(pr.Reg), ssaop.Register(pr.High), ssaop.Register(pr.Low)
			if want := s.allocatable.HasReg(e) && s.allocatable.HasReg(o); s.allocatable.HasReg(r) != want {
				t.Errorf("%s allocatable = %v, want %v", &s.registers[r], s.allocatable.HasReg(r), want)
			}
		}
	})
}

// Merge edges.

func (p *pairTest) entryVals() []any {
	return []any{
		Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
		Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
		Valu("cond", ssaop.OpArg, p.c.config.Types.Bool, 0, p.c.Temp(p.c.config.Types.Bool)),
	}
}

// stores returns stores of the named values, decimal or float64 by
// their first letter, chained from mem, and an Exit.
func (p *pairTest) stores(names ...string) []any {
	var vals []any
	prev := "mem"
	for i, n := range names {
		st := fmt.Sprintf("st_%s", n)
		op := p.opDecStore
		if n[0] != 'd' {
			op = p.opF64Store
		}
		vals = append(vals, Valu(st, op, types.TypeMem, int64(16*i), nil, "ptr", n, prev))
		prev = st
	}
	return append(vals, Exit(prev))
}

func TestPairDiamond(t *testing.T) {
	forEachPairArch(t, func(t *testing.T, a *pairArch) {
		// The two sides leave the merged decimal in different pairs, and d
		// is live across both.
		p := newPairTest(t, a)
		p.spec(p.opDecOp, []ssaop.RegMask{p.pmsk, p.pmsk}, p.mask("P2"), ssaop.RegMask{})
		p.spec(p.opF64Load, []ssaop.RegMask{p.gp}, p.mask("F5"), ssaop.RegMask{})
		f := p.c.Fun("entry",
			Bloc("entry", append(p.entryVals(),
				Valu("d", p.opDecLoad, p.dec(), 0, nil, "ptr", "mem"),
				If("cond", "left", "right"))...),
			Bloc("left",
				Valu("da", p.opDecOp, p.dec(), 0, nil, "d", "d"),
				Goto("merge")),
			Bloc("right",
				Valu("db", p.opDecLoad, p.dec(), 16, nil, "ptr", "mem"),
				Valu("x", p.opF64Load, p.f64(), 32, nil, "ptr", "mem"),
				Valu("db2", p.opDecOp, p.dec(), 0, nil, "db", "db"),
				Goto("merge")),
			Bloc("merge", append([]any{
				Valu("dm", ssaop.OpPhi, p.dec(), 0, nil, "da", "db2")},
				p.stores("dm", "d")...)...))
		p.run(f)
	})
}

// loop builds entry -> header -> (body -> header | exit), where the
// header's phis take init[i] from the entry and next[i] from the body.
// pre are values for the entry, body values for the body; the exit
// stores the phis.
func (p *pairTest) loop(pre []any, phis, init, next []string, body []any) fun {
	var hdr []any
	for i, ph := range phis {
		typ := p.f64()
		if ph[0] == 'd' {
			typ = p.dec()
		}
		hdr = append(hdr, Valu(ph, ssaop.OpPhi, typ, 0, nil, init[i], next[i]))
	}
	hdr = append(hdr, If("cond", "body", "exit"))
	return p.c.Fun("entry",
		Bloc("entry", append(append(p.entryVals(), pre...), Goto("header"))...),
		Bloc("header", hdr...),
		Bloc("body", append(body, Goto("header"))...),
		Bloc("exit", p.stores(phis...)...))
}

func (p *pairTest) decLoads(names ...string) []any {
	var vals []any
	for i, n := range names {
		vals = append(vals, Valu(n, p.opDecLoad, p.dec(), int64(16*i), nil, "ptr", "mem"))
	}
	return vals
}

func TestPairLoopCarried(t *testing.T) {
	forEachPairArch(t, func(t *testing.T, a *pairArch) {
		// A decimal and a float64 carried around a loop.
		p := newPairTest(t, a)
		f := p.loop(
			[]any{
				Valu("d0", p.opDecLoad, p.dec(), 0, nil, "ptr", "mem"),
				Valu("x0", p.opF64Load, p.f64(), 16, nil, "ptr", "mem"),
			},
			[]string{"d", "x"}, []string{"d0", "x0"}, []string{"d1", "x1"},
			[]any{
				Valu("d1", p.opDecOp, p.dec(), 0, nil, "d", "d"),
				Valu("x1", p.opClobber, p.f64(), 0, nil, "x"),
			})
		p.run(f)
	})
}

func TestPairSwap(t *testing.T) {
	forEachPairArch(t, func(t *testing.T, a *pairArch) {
		// d0 and d1 trade pairs on every iteration.
		p := newPairTest(t, a)
		f := p.loop(p.decLoads("a", "b"),
			[]string{"d0", "d1"}, []string{"a", "b"}, []string{"d1", "d0"}, nil)
		p.run(f)
	})
}

func TestPairRotate(t *testing.T) {
	forEachPairArch(t, func(t *testing.T, a *pairArch) {
		// Rotations of 3 and of every pair; with every pair, breaking the
		// cycle has no free pair register and must spill.
		for _, k := range []int{3, len(newPairTest(t, a).c.config.RegPairs)} {
			t.Run(fmt.Sprint(k), func(t *testing.T) {
				p := newPairTest(t, a)
				var init, phis, next []string
				for i := 0; i < k; i++ {
					init = append(init, fmt.Sprintf("i%d", i))
					phis = append(phis, fmt.Sprintf("d%d", i))
					next = append(next, fmt.Sprintf("d%d", (i+1)%k))
				}
				f := p.loop(p.decLoads(init...), phis, init, next, nil)
				p.run(f)
			})
		}
	})
}

func TestPairMixedCycle(t *testing.T) {
	forEachPairArch(t, func(t *testing.T, a *pairArch) {
		// The header has d in P1 (F2:F3) and x in F4 (half of P2); the body
		// leaves d's next value in P2 and x's in F3. Moving d to P1 needs
		// F3, which holds x's next value; moving it to F4 needs P2, which
		// holds d's.
		p := newPairTest(t, a)
		p.spec(p.opDecLoad, []ssaop.RegMask{p.gp}, p.mask("P1"), ssaop.RegMask{})
		p.spec(p.opF64Load, []ssaop.RegMask{p.gp}, p.mask("F4"), ssaop.RegMask{})
		p.spec(p.opDecOp, []ssaop.RegMask{p.pmsk, p.pmsk}, p.mask("P2"), ssaop.RegMask{})
		p.spec(p.opClobber, []ssaop.RegMask{p.fmsk}, p.mask("F3"), ssaop.RegMask{})
		f := p.loop(
			[]any{
				Valu("d0", p.opDecLoad, p.dec(), 0, nil, "ptr", "mem"),
				Valu("x0", p.opF64Load, p.f64(), 16, nil, "ptr", "mem"),
			},
			[]string{"d", "x"}, []string{"d0", "x0"}, []string{"d1", "x1"},
			[]any{
				Valu("d1", p.opDecOp, p.dec(), 0, nil, "d", "d"),
				Valu("x1", p.opClobber, p.f64(), 0, nil, "x"),
			})
		p.run(f)
		if got := p.pairOf(f.values["d"]); got != p.name("P1") {
			t.Errorf("d in %s, want P1", got)
		}
		if got := p.home(f.values["x"]).Name; got != p.name("F4") {
			t.Errorf("x in %s, want F4", got)
		}
	})
}

func TestPairRandomLoops(t *testing.T) {
	forEachPairArch(t, func(t *testing.T, a *pairArch) {
		// Loops carrying decimals and floats, permuted on the back edge,
		// with fixed registers chosen at random for where the values are
		// made and for what the body clobbers. Seed 463 once made the edge
		// shuffle trade two blockers of one pair forever.
		for seed := int64(0); seed < 1000; seed++ {
			rng := rand.New(rand.NewSource(seed))
			p := newPairTest(t, a)
			pick := func(m ssaop.RegMask, n int) ssaop.RegMask {
				var regs []ssaop.Register
				for x := m; !x.Empty(); {
					r := x.PickReg()
					x = x.RemoveReg(r)
					regs = append(regs, r)
				}
				rng.Shuffle(len(regs), func(i, j int) { regs[i], regs[j] = regs[j], regs[i] })
				var out ssaop.RegMask
				for _, r := range regs[:min(n, len(regs))] {
					out = out.AddReg(r)
				}
				return out
			}
			p.spec(p.opDecLoad, []ssaop.RegMask{p.gp}, pick(p.pmsk, 1+rng.Intn(len(p.c.config.RegPairs))), ssaop.RegMask{})
			p.spec(p.opF64Load, []ssaop.RegMask{p.gp}, pick(p.fmsk, 1+rng.Intn(countRegs(p.fmsk))), ssaop.RegMask{})
			p.spec(p.opDecOp, []ssaop.RegMask{p.pmsk, p.pmsk}, pick(p.pmsk, 1+rng.Intn(len(p.c.config.RegPairs))), ssaop.RegMask{})
			var clob ssaop.RegMask
			if rng.Intn(2) == 0 {
				clob = pick(p.fmsk, rng.Intn(6))
			}
			p.spec(p.opClobber, []ssaop.RegMask{p.fmsk}, pick(p.fmsk, 1+rng.Intn(countRegs(p.fmsk))), clob)

			nd, nx := rng.Intn(14), rng.Intn(20)
			var pre, body []any
			var phis, init, next []string
			for i := 0; i < nd; i++ {
				pre = append(pre, Valu(fmt.Sprintf("di%d", i), p.opDecLoad, p.dec(), int64(16*i), nil, "ptr", "mem"))
				phis = append(phis, fmt.Sprintf("d%d", i))
				init = append(init, fmt.Sprintf("di%d", i))
			}
			for i := 0; i < nx; i++ {
				pre = append(pre, Valu(fmt.Sprintf("xi%d", i), p.opF64Load, p.f64(), int64(8*i), nil, "ptr", "mem"))
				phis = append(phis, fmt.Sprintf("x%d", i))
				init = append(init, fmt.Sprintf("xi%d", i))
			}
			rng.Shuffle(len(pre), func(i, j int) { pre[i], pre[j] = pre[j], pre[i] })
			dperm, xperm := rng.Perm(nd), rng.Perm(nx)
			for i := 0; i < nd; i++ {
				if rng.Intn(2) == 0 {
					n := fmt.Sprintf("dn%d", i)
					body = append(body, Valu(n, p.opDecOp, p.dec(), 0, nil, fmt.Sprintf("d%d", dperm[i]), fmt.Sprintf("d%d", dperm[i])))
					next = append(next, n)
				} else {
					next = append(next, fmt.Sprintf("d%d", dperm[i]))
				}
			}
			for i := 0; i < nx; i++ {
				if rng.Intn(2) == 0 {
					n := fmt.Sprintf("xn%d", i)
					body = append(body, Valu(n, p.opClobber, p.f64(), 0, nil, fmt.Sprintf("x%d", xperm[i])))
					next = append(next, n)
				} else {
					next = append(next, fmt.Sprintf("x%d", xperm[i]))
				}
			}
			if len(phis) == 0 {
				continue
			}
			t.Run(fmt.Sprint(seed), func(t *testing.T) {
				p.t = t
				p.run(p.loop(pre, phis, init, next, body))
			})
		}
	})
}

func TestPairScalarPrefersHalfTakenPair(t *testing.T) {
	forEachPairArch(t, func(t *testing.T, a *pairArch) {
		// x is in F2, so P1 = F2:F3 cannot hold a decimal. A float64 that may
		// go in any FPR goes in F3, leaving P0 = F0:F1 whole.
		p := newPairTest(t, a)
		p.spec(p.opVecLoad, []ssaop.RegMask{p.gp, p.gp}, p.mask("F2"), ssaop.RegMask{})
		f := p.c.Fun("entry",
			Bloc("entry",
				Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
				Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
				Valu("x", p.opVecLoad, p.vecType(), 0, nil, "ptr", "ptr", "mem"),
				Valu("y", p.opF64Load, p.f64(), 16, nil, "ptr", "mem"),
				Valu("st1", p.opF64Store, types.TypeMem, 32, nil, "ptr", "y", "mem"),
				Valu("st2", p.opVecStore, types.TypeMem, 0, nil, "ptr", "ptr", "x", "st1"),
				Exit("st2")))
		p.run(f)
		if got := p.home(f.values["y"]).Name; got != p.name("F3") {
			t.Errorf("y in %s, want F3", got)
		}
	})
}
