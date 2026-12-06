// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssacompile

import (
	"fmt"
	"testing"

	"cmd/compile/internal/ssa"
	"cmd/compile/internal/ssa/ssabase"
	"cmd/compile/internal/ssa/ssaop"
	"cmd/compile/internal/types"
)

// Tests of register allocation with pair registers: ppc64le's P0-P15,
// where Pn is the FPR pair F2n:F2n+1 and holds a whole decimal128.
//
// No ppc64le op allocates a P register yet, so these tests give a few
// existing ops the register specs of decimal128 operations for the
// duration of a test (pairTest.spec). A decimal128 value may live only
// in a P register (Decimal128RegMask = P0-P15).

// Ops whose register specs the tests replace.
const (
	opDecLoad  = ssaop.OpPPC64FMOVDload     // (ptr, mem) -> decimal128
	opDecOp    = ssaop.OpPPC64FADD          // (decimal128, decimal128) -> decimal128
	opDecStore = ssaop.OpPPC64FMOVSstore    // (ptr, decimal128, mem)
	opF64Load  = ssaop.OpPPC64FMOVSload     // (ptr, mem) -> float64, in a register the test names
	opClobber  = ssaop.OpPPC64FNEG          // (float64) -> float64, clobbering registers the test names
	opVecLoad  = ssaop.OpPPC64FMOVSloadidx  // (ptr, idx, mem) -> vec128 in VS0-VS31
	opVecStore = ssaop.OpPPC64FMOVSstoreidx // (ptr, idx, vec128, mem)
)

type pairTest struct {
	t    *testing.T
	c    *Conf
	reg  map[string]ssaop.Register
	pmsk ssaop.RegMask // P0-P15
	fmsk ssaop.RegMask // F0-F31
	gp   ssaop.RegMask // pointer registers
}

func newPairTest(t *testing.T) *pairTest {
	c := testConfigArch(t, "ppc64le")
	p := &pairTest{t: t, c: c, reg: map[string]ssaop.Register{}}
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

	p.spec(opDecLoad, []ssaop.RegMask{p.gp}, p.pmsk, ssaop.RegMask{})
	p.spec(opDecOp, []ssaop.RegMask{p.pmsk, p.pmsk}, p.pmsk, ssaop.RegMask{})
	p.spec(opDecStore, []ssaop.RegMask{p.gp, p.pmsk}, ssaop.RegMask{}, ssaop.RegMask{})
	p.spec(opF64Load, []ssaop.RegMask{p.gp}, p.fmsk, ssaop.RegMask{})
	p.spec(opClobber, []ssaop.RegMask{p.fmsk}, p.fmsk, ssaop.RegMask{})
	p.spec(opVecLoad, []ssaop.RegMask{p.gp, p.gp}, p.fmsk, ssaop.RegMask{})
	p.spec(opVecStore, []ssaop.RegMask{p.gp, p.gp, p.fmsk}, ssaop.RegMask{}, ssaop.RegMask{})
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
		r, ok := p.reg[n]
		if !ok {
			p.t.Fatalf("no register %s", n)
		}
		m = m.AddReg(r)
	}
	return m
}

func (p *pairTest) dec() *types.Type { return types.Types[types.TDECIMAL128] }
func (p *pairTest) f64() *types.Type { return p.c.config.Types.Float64 }

// run allocates registers for f, checks the function, and replays the
// allocated code (simulate).
func (p *pairTest) run(f fun) {
	p.t.Helper()
	regalloc(f.f)
	checkFunc(f.f)
	simulate(p.t, f.f)
}

func (p *pairTest) home(v *ssa.Value) *ssabase.Register {
	r, ok := v.Block.Func.GetHome(v.ID).(*ssabase.Register)
	if !ok {
		p.t.Fatalf("%s is not in a register", v.LongString())
	}
	return r
}

// simulate replays the allocated code of a single-block function and
// checks that every register argument holds the value it stands for.
// Registers that share storage are modelled: writing a register
// destroys what its aliases held, and an instruction's clobbers
// destroy the aliases of the clobbered registers too.
func simulate(t *testing.T, f *ssa.Func) {
	t.Helper()
	if len(f.Blocks) != 1 {
		t.Fatalf("simulate handles straight-line code only")
	}
	aliases := f.Config.RegAliases
	orig := func(v *ssa.Value) *ssa.Value {
		for v.Op == ssaop.OpCopy || v.Op == ssaop.OpLoadReg || v.Op == ssaop.OpStoreReg {
			v = v.Args[0]
		}
		return v
	}
	regs := map[ssaop.Register]*ssa.Value{}
	slots := map[string]*ssa.Value{}
	write := func(r ssaop.Register, v *ssa.Value) {
		if aliases != nil {
			for m := aliases[r]; !m.Empty(); {
				a := m.PickReg()
				m = m.RemoveReg(a)
				delete(regs, a)
			}
		}
		regs[r] = v
	}
	for _, v := range f.Blocks[0].Values {
		// Arguments in registers must hold what they stand for.
		for i, a := range v.Args {
			if a.Type.IsMemory() || a.Type.IsFlags() {
				continue
			}
			r, ok := f.GetHome(a.ID).(*ssabase.Register)
			if !ok {
				continue
			}
			if r.Name == "SP" || r.Name == "SB" {
				continue
			}
			if got, want := regs[ssaop.Register(r.Num)], orig(a); got != want {
				t.Fatalf("%s: arg %d in %s holds %v, want %v\n%s", v.LongString(), i, r, got, want, f)
			}
		}
		switch v.Op {
		case ssaop.OpStoreReg:
			slots[f.GetHome(v.ID).String()] = orig(v)
			continue
		case ssaop.OpLoadReg:
			a := v.Args[0]
			if a.Op != ssaop.OpArg {
				if got, want := slots[f.GetHome(a.ID).String()], orig(a); got != want {
					t.Fatalf("%s: slot %s holds %v, want %v", v.LongString(), f.GetHome(a.ID), got, want)
				}
			}
		}
		// Clobbers, closed under aliases.
		if !ssaop.OpcodeTable[v.Op].Generic {
			for m := ssaop.OpcodeTable[v.Op].Reg.Clobbers; !m.Empty(); {
				c := m.PickReg()
				m = m.RemoveReg(c)
				write(c, nil)
				delete(regs, c)
			}
		}
		if r, ok := f.GetHome(v.ID).(*ssabase.Register); ok {
			write(ssaop.Register(r.Num), orig(v))
		}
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
	// Sixteen live decimals take all sixteen pairs, the highest included.
	p := newPairTest(t)
	const N = 16
	entry := []any{
		Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
		Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
	}
	for i := 0; i < N; i++ {
		entry = append(entry, Valu(fmt.Sprintf("d%d", i), opDecLoad, p.dec(), int64(16*i), nil, "ptr", "mem"))
	}
	prev := "mem"
	for i := 0; i < N; i++ {
		name := fmt.Sprintf("st%d", i)
		entry = append(entry, Valu(name, opDecStore, types.TypeMem, int64(16*i), nil, "ptr", fmt.Sprintf("d%d", i), prev))
		prev = name
	}
	entry = append(entry, Exit(prev))
	f := p.c.Fun("entry", Bloc("entry", entry...))
	p.run(f)
	seen := map[string]bool{}
	for i := 0; i < N; i++ {
		seen[p.pairOf(f.values[fmt.Sprintf("d%d", i)])] = true
	}
	if len(seen) != N || !seen["P15"] {
		t.Errorf("pairs used: %v, want all of P0-P15", seen)
	}
	if n := numSpills(f.blocks["entry"]); n != 0 {
		t.Errorf("%d spills, want 0\n%s", n, f.f)
	}
}

func TestPairMoreDecimalsThanPairs(t *testing.T) {
	// Twenty live decimals: four must spill, and every use still reads
	// the right value.
	p := newPairTest(t)
	const N = 20
	entry := []any{
		Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
		Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
	}
	for i := 0; i < N; i++ {
		entry = append(entry, Valu(fmt.Sprintf("d%d", i), opDecLoad, p.dec(), int64(16*i), nil, "ptr", "mem"))
	}
	prev := "mem"
	for i := 0; i < N; i++ {
		name := fmt.Sprintf("st%d", i)
		entry = append(entry, Valu(name, opDecStore, types.TypeMem, int64(16*i), nil, "ptr", fmt.Sprintf("d%d", i), prev))
		prev = name
	}
	entry = append(entry, Exit(prev))
	f := p.c.Fun("entry", Bloc("entry", entry...))
	p.run(f)
	if n := numSpills(f.blocks["entry"]); n < N-16 {
		t.Errorf("%d spills, want at least %d\n%s", n, N-16, f.f)
	}
}

func TestPairOddFPREvictsPair(t *testing.T) {
	// d is in P1 = F2:F3. A float64 that must go in F3 evicts it.
	p := newPairTest(t)
	p.spec(opF64Load, []ssaop.RegMask{p.gp}, p.mask("F3"), ssaop.RegMask{})
	p.spec(opDecLoad, []ssaop.RegMask{p.gp}, p.mask("P1"), ssaop.RegMask{})
	f := p.c.Fun("entry",
		Bloc("entry",
			Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
			Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
			Valu("d", opDecLoad, p.dec(), 0, nil, "ptr", "mem"),
			Valu("x", opF64Load, p.f64(), 16, nil, "ptr", "mem"),
			Valu("st1", ssaop.OpPPC64FMOVDstore, types.TypeMem, 32, nil, "ptr", "x", "mem"),
			Valu("st2", opDecStore, types.TypeMem, 0, nil, "ptr", "d", "st1"),
			Exit("st2")))
	p.run(f)
	if got := p.home(f.values["x"]).Name; got != "F3" {
		t.Errorf("x in %s, want F3", got)
	}
	if got := p.pairOf(f.values["d"]); got != "P1" {
		t.Errorf("d in %s, want P1", got)
	}
}

func TestPairEvictsTwoScalars(t *testing.T) {
	// x is in F2 and y in F3; a decimal that must go in P1 evicts both.
	for _, both := range []bool{true, false} {
		t.Run(fmt.Sprint("both=", both), func(t *testing.T) {
			p := newPairTest(t)
			p.spec(opF64Load, []ssaop.RegMask{p.gp}, p.mask("F2"), ssaop.RegMask{})
			p.spec(opVecLoad, []ssaop.RegMask{p.gp, p.gp}, p.mask("F3"), ssaop.RegMask{})
			p.spec(opDecLoad, []ssaop.RegMask{p.gp}, p.mask("P1"), ssaop.RegMask{})
			vals := []any{
				Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
				Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
				Valu("x", opF64Load, p.f64(), 0, nil, "ptr", "mem"),
			}
			last := "x"
			if both {
				// y is a VSX value in VS3: evicting it keeps the whole vector.
				vals = append(vals, Valu("y", opVecLoad, types.TypeVec128, 0, nil, "ptr", "ptr", "mem"))
				last = "y"
			}
			vals = append(vals,
				Valu("d", opDecLoad, p.dec(), 0, nil, "ptr", "mem"),
				Valu("st1", opDecStore, types.TypeMem, 0, nil, "ptr", "d", "mem"),
				Valu("st2", ssaop.OpPPC64FMOVDstore, types.TypeMem, 32, nil, "ptr", "x", "st1"),
				Valu("st3", opVecStore, types.TypeMem, 0, nil, "ptr", "ptr", last, "st2"),
				Exit("st3"))
			f := p.c.Fun("entry", Bloc("entry", vals...))
			p.run(f)
			if got := p.pairOf(f.values["d"]); got != "P1" {
				t.Errorf("d in %s, want P1", got)
			}
		})
	}
}

func TestPairClobberOddFPR(t *testing.T) {
	// An instruction that writes F3 destroys the decimal in P1.
	p := newPairTest(t)
	p.spec(opDecLoad, []ssaop.RegMask{p.gp}, p.mask("P1"), ssaop.RegMask{})
	p.spec(opClobber, []ssaop.RegMask{p.fmsk}, p.fmsk, p.mask("F3"))
	f := p.c.Fun("entry",
		Bloc("entry",
			Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
			Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
			Valu("x", opF64Load, p.f64(), 16, nil, "ptr", "mem"),
			Valu("d", opDecLoad, p.dec(), 0, nil, "ptr", "mem"),
			Valu("y", opClobber, p.f64(), 0, nil, "x"),
			Valu("st1", ssaop.OpPPC64FMOVDstore, types.TypeMem, 32, nil, "ptr", "y", "mem"),
			Valu("st2", opDecStore, types.TypeMem, 0, nil, "ptr", "d", "st1"),
			Exit("st2")))
	p.run(f)
	// d survives the clobber only by a copy to another pair or a spill.
	if numCopies(f.blocks["entry"])+numSpills(f.blocks["entry"]) == 0 {
		t.Errorf("no copy or spill of d around the clobber of F3\n%s", f.f)
	}
}

func TestPairMixedPressure(t *testing.T) {
	// Twelve decimals (24 FPRs) and twelve float64s (12 FPRs) live at
	// once: more than the 32 FPRs.
	p := newPairTest(t)
	const D, X = 12, 12
	entry := []any{
		Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
		Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
	}
	for i := 0; i < D || i < X; i++ {
		if i < X {
			entry = append(entry, Valu(fmt.Sprintf("x%d", i), opF64Load, p.f64(), int64(8*i), nil, "ptr", "mem"))
		}
		if i < D {
			entry = append(entry, Valu(fmt.Sprintf("d%d", i), opDecLoad, p.dec(), int64(16*i), nil, "ptr", "mem"))
		}
	}
	prev := "mem"
	for i := 0; i < D || i < X; i++ {
		if i < D {
			name := fmt.Sprintf("sd%d", i)
			entry = append(entry, Valu(name, opDecStore, types.TypeMem, int64(16*i), nil, "ptr", fmt.Sprintf("d%d", i), prev))
			prev = name
		}
		if i < X {
			name := fmt.Sprintf("sx%d", i)
			entry = append(entry, Valu(name, ssaop.OpPPC64FMOVDstore, types.TypeMem, int64(8*i), nil, "ptr", fmt.Sprintf("x%d", i), prev))
			prev = name
		}
	}
	entry = append(entry, Exit(prev))
	f := p.c.Fun("entry", Bloc("entry", entry...))
	p.run(f)
	if numSpills(f.blocks["entry"]) == 0 {
		t.Errorf("no spills with 36 FPRs of live values\n%s", f.f)
	}
}

func TestPairRepeatedOperand(t *testing.T) {
	// x + x, and the result may take the dying operand's pair.
	p := newPairTest(t)
	f := p.c.Fun("entry",
		Bloc("entry",
			Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
			Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
			Valu("d", opDecLoad, p.dec(), 0, nil, "ptr", "mem"),
			Valu("e", opDecOp, p.dec(), 0, nil, "d", "d"),
			Valu("st", opDecStore, types.TypeMem, 0, nil, "ptr", "e", "mem"),
			Exit("st")))
	p.run(f)
	p.pairOf(f.values["e"])
}

func TestPairOutputIsInputPair(t *testing.T) {
	// a dies at a + b, so the result may reuse a's pair.
	p := newPairTest(t)
	f := p.c.Fun("entry",
		Bloc("entry",
			Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
			Valu("ptr", ssaop.OpArg, p.dec().PtrTo(), 0, p.c.Temp(p.dec().PtrTo())),
			Valu("a", opDecLoad, p.dec(), 0, nil, "ptr", "mem"),
			Valu("b", opDecLoad, p.dec(), 16, nil, "ptr", "mem"),
			Valu("c", opDecOp, p.dec(), 0, nil, "a", "b"),
			Valu("st1", opDecStore, types.TypeMem, 0, nil, "ptr", "c", "mem"),
			Valu("st2", opDecStore, types.TypeMem, 16, nil, "ptr", "b", "st1"),
			Exit("st2")))
	p.run(f)
	if pa, pc := p.pairOf(f.values["a"]), p.pairOf(f.values["c"]); pa != pc {
		t.Errorf("c in %s, a in %s: want the dying operand's pair", pc, pa)
	}
}

func TestPairNotAllocatableWithoutHalves(t *testing.T) {
	// The allocator drops a pair register when either half is not
	// allocatable, and never places a value in it.
	p := newPairTest(t)
	f := p.c.Fun("entry",
		Bloc("entry",
			Valu("mem", ssaop.OpInitMem, types.TypeMem, 0, nil),
			Exit("mem")))
	var s regAllocState
	s.init(f.f)
	defer s.close()
	for _, pr := range p.c.config.RegPairs {
		r, e, o := ssaop.Register(pr.Reg), ssaop.Register(pr.Even), ssaop.Register(pr.Odd)
		if want := s.allocatable.HasReg(e) && s.allocatable.HasReg(o); s.allocatable.HasReg(r) != want {
			t.Errorf("%s allocatable = %v, want %v", &s.registers[r], s.allocatable.HasReg(r), want)
		}
	}
}
