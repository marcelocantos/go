// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssacompile

import (
	"cmd/compile/internal/base"
	"cmd/compile/internal/ir"
	"cmd/compile/internal/ssa"
	"cmd/compile/internal/ssa/block"
	"cmd/compile/internal/ssa/ssaop"
	"cmd/compile/internal/types"
	"cmd/internal/obj"
	"cmd/internal/src"
)

// decimalExpand replaces the generic decimal128 operations, which ssagen
// emits on every target, with the target's code for them:
//
//   - arm64 and amd64 (BID targets with the integer fast paths): the inline
//     UBD fast paths of the ubdLevel setting, in front of a call to the
//     kernel's entry in internal/bid;
//   - linux/ppc64le (ir.DecimalDPD): the DPD ops, which become POWER's
//     decimal floating-point instructions;
//   - every other target: a call to the runtime.
//
// The generic ops are pure, so an expansion that calls a function has no
// memory state of its own to thread the call through. It takes the memory
// at the point where the op's block is split, and repairMemory then
// rebuilds the memory flow between blocks for the calls.
//
// The pass runs after generic CSE and its deadcode, so that equal
// decimal128 operations have been merged and dead ones removed before
// they grow into fast paths and calls, and before middle opt, which
// simplifies what the expansions build.
func decimalExpand(f *ssa.Func) {
	var work []*ssa.Value
	for _, b := range f.Blocks {
		for _, v := range b.Values {
			if isDecimal128Op(v.Op) {
				work = append(work, v)
			}
		}
	}
	if len(work) == 0 {
		return
	}
	d := &dexp{f: f, integral: map[ssa.ID]bool{}}
	for _, v := range work {
		d.expand(v)
	}
	if d.calls {
		repairMemory(f)
	}
	if d.branched {
		// The expansions build their boolean results and fast paths as
		// diamonds with phis, for short circuit to thread a result that
		// controls a branch into the branch and phiopt to make the rest
		// branch-free. Both ran before the pass, and run again here.
		// deadcode removes what they leave, and the unused copy the
		// memory repair makes of a trivial phi.
		shortcircuit(f)
		phiopt(f)
		deadcode(f)
	}
}

// isDecimal128Op reports whether op is one of the generic decimal128 ops
// the pass expands.
func isDecimal128Op(op ssaop.Op) bool {
	switch op {
	case ssaop.OpEq128D, ssaop.OpLess128D, ssaop.OpLeq128D,
		ssaop.OpAdd128D, ssaop.OpSub128D, ssaop.OpMul128D, ssaop.OpDiv128D,
		ssaop.OpMin128D, ssaop.OpMax128D:
		return true
	}
	_, ok := convRuntime[op]
	return ok
}

// ubdLevel is the -d=decimalinline setting (base.DecimalInline*), which
// chooses the fast paths of decimal128 operations on a UBD target.
func ubdLevel() int { return base.Debug.DecimalInline }

// ubdLevel3 reports whether ubdLevel is 3: level 2's lowering, with the
// kernel's first paths promoted inline behind level 2's.
func ubdLevel3() bool { return ubdLevel() == base.DecimalInlineFull }

// ubdKernelDirect reports whether f's target takes decimal128 operations
// straight to internal/bid, with the UBD fast paths in front: the BID
// targets with the integer fast paths, where the native encoding is the
// kernel's.
func ubdKernelDirect(f *ssa.Func) bool {
	return !ir.DecimalDPD() && (f.Config.Arch == "arm64" || f.Config.Arch == "amd64")
}

// dexp builds the expansion of one generic decimal op, v. Its methods
// follow ssagen's state, so that code written against one reads the same
// against the other: values go into the current block, endBlock and
// startBlock move between blocks, and variable joins the values a dvar
// was given on each incoming edge.
//
// The expansion starts in v's block. The first time it ends that block or
// needs memory, the block is split at v (split): v, and every value of the
// block that depends on it, move to a new block, tail, which takes over
// the block's successors and control. When the expansion is done, its last
// block jumps to tail, and v becomes a copy of the result.
type dexp struct {
	f        *ssa.Func
	v        *ssa.Value // the op being expanded
	pos      src.XPos   // the position of the values built: v's, not a statement
	head     *ssa.Block // v's block when the expansion started
	tail     *ssa.Block // the rest of head, once split; nil before
	cur      *ssa.Block // the block being built; nil between blocks
	mem      *ssa.Value // the memory in cur
	calls    bool       // some expansion inserted a call
	branched bool       // some expansion split a block

	// The values of the dvars in cur, and at the end of each block the
	// expansion has ended.
	vars    map[*dvar]*ssa.Value
	defvars map[*ssa.Block]map[*dvar]*ssa.Value

	headMem    *ssa.Value // the last memory in head after the split
	foreignMem *ssa.Value // a memory value from outside the block being built
	sb         *ssa.Value

	// The integer conversions to decimal128 expanded so far, whose
	// results are never NaNs (isIntegral).
	integral map[ssa.ID]bool
}

// A dvar names a value that differs between the paths an expansion joins
// (ssagen's ssaMarker).
type dvar struct{ name string }

func (d *dexp) expand(v *ssa.Value) {
	// v, which becomes a copy of the result, keeps its statement mark; the
	// values that compute the result are not statements ("number lines"
	// has run).
	d.v, d.pos, d.head, d.tail = v, v.Pos.WithNotStmt(), v.Block, nil
	d.vars = map[*dvar]*ssa.Value{}
	d.defvars = map[*ssa.Block]map[*dvar]*ssa.Value{}
	d.cur, d.mem = v.Block, nil
	var r *ssa.Value
	switch v.Op {
	case ssaop.OpEq128D:
		r = d.compare128(dcmpEQ, v.Args[0], v.Args[1])
	case ssaop.OpLess128D:
		r = d.compare128(dcmpLT, v.Args[0], v.Args[1])
	case ssaop.OpLeq128D:
		r = d.compare128(dcmpLE, v.Args[0], v.Args[1])
	case ssaop.OpAdd128D:
		r = d.add128(false, v.Args[0], v.Args[1])
	case ssaop.OpSub128D:
		r = d.add128(true, v.Args[0], v.Args[1])
	case ssaop.OpMul128D:
		r = d.mul128(v.Args[0], v.Args[1])
	case ssaop.OpDiv128D:
		r = d.div128(v.Args[0], v.Args[1])
	case ssaop.OpMin128D:
		r = d.minMax128(false, v.Args[0], v.Args[1])
	case ssaop.OpMax128D:
		r = d.minMax128(true, v.Args[0], v.Args[1])
	default:
		if !isDecimal128Op(v.Op) {
			d.Fatalf("decimalExpand: unexpected %v", v.LongString())
		}
		r = d.conv128(v.Op, v.Args[0])
	}
	if d.tail != nil {
		d.endBlock().AddEdgeTo(d.tail)
	}
	v.Reset(ssaop.OpCopy)
	v.AddArg(r)
}

// split moves v and the values of its block that depend on it, directly or
// through other values of the block, to a new block that takes over the
// block's kind, control and successors. The values left behind (the head)
// are the rest; those created by the expansion so far are among them, as
// they depend only on v's operands. A memory op that depends on v is
// moved, and with it every later memory op of the block, which depends on
// it through its memory argument: the head keeps a prefix of the block's
// memory chain, and headMem is its last memory.
func (d *dexp) split() {
	b, f := d.head, d.f
	d.branched = true
	tail := f.NewBlock(b.Kind)
	tail.Pos = b.Pos
	tail.CopyControls(b)
	tail.Aux, tail.AuxInt, tail.Likely = b.Aux, b.AuxInt, b.Likely
	for _, e := range b.Succs {
		tail.Succs = append(tail.Succs, e)
		e.B.Preds[e.I].B = tail
	}
	b.Succs = b.Succs[:0]
	b.Reset(block.BlockPlain)
	b.Likely = ssa.BranchUnknown

	users := map[ssa.ID][]*ssa.Value{}
	for _, w := range b.Values {
		if w.Op == ssaop.OpPhi {
			continue
		}
		for _, a := range w.Args {
			if a.Block == b {
				users[a.ID] = append(users[a.ID], w)
			}
		}
	}
	moved := map[ssa.ID]bool{d.v.ID: true}
	for q := []*ssa.Value{d.v}; len(q) > 0; {
		w := q[len(q)-1]
		q = q[:len(q)-1]
		for _, u := range users[w.ID] {
			if !moved[u.ID] {
				moved[u.ID] = true
				q = append(q, u)
			}
		}
	}
	keep := b.Values[:0]
	for _, w := range b.Values {
		if moved[w.ID] {
			w.Block = tail
			tail.Values = append(tail.Values, w)
		} else {
			keep = append(keep, w)
		}
	}
	for i := len(keep); i < len(b.Values); i++ {
		b.Values[i] = nil
	}
	b.Values = keep
	d.tail = tail
	d.headMem = lastMem(b)
	if d.cur == b {
		d.mem = d.headMem
		if d.mem == nil {
			d.mem = d.outsideMem()
		}
	}
}

// outsideMem returns a memory value defined outside the blocks the
// expansion builds, for a block that has none of its own yet. Its uses are
// uses from another block, which repairMemory replaces with the memory
// that reaches them.
func (d *dexp) outsideMem() *ssa.Value {
	if d.foreignMem == nil {
		for _, w := range d.f.Entry.Values {
			if w.Op == ssaop.OpInitMem {
				d.foreignMem = w
			}
		}
		if d.foreignMem == nil {
			d.Fatalf("decimalExpand: no InitMem")
		}
	}
	return d.foreignMem
}

// lastMem returns the last memory state of b: its memory value that no
// other value of b takes as its memory to produce a newer one; nil if b
// has none.
func lastMem(b *ssa.Block) *ssa.Value {
	superseded := map[ssa.ID]bool{}
	for _, w := range b.Values {
		if w.Op == ssaop.OpPhi || !producesMem(w) {
			continue
		}
		for _, a := range w.Args {
			if a.Block == b && a.Type.IsMemory() {
				superseded[a.ID] = true
			}
		}
	}
	var last *ssa.Value
	for _, w := range b.Values {
		if w.Type.IsMemory() && !superseded[w.ID] {
			if last != nil {
				b.Fatalf("decimalExpand: two last memories in %v: %v and %v", b, last, w)
			}
			last = w
		}
	}
	return last
}

// producesMem reports whether w produces a memory state, directly or as
// part of its results (a call, an atomic operation).
func producesMem(w *ssa.Value) bool {
	t := w.Type
	return t.IsMemory() || t.IsResults() || t.IsTuple() && t.FieldType(1).IsMemory()
}

// repairMemory rebuilds the memory flow between blocks after expansions
// have inserted calls: each memory argument taken from another block, and
// each argument of a memory phi, becomes the memory that reaches it. Within
// a block the memory chain is already right. Where paths with different
// memories meet and the block has no memory phi, one is added; a phi that
// turns out to merge one memory becomes a copy of it (Braun et al.,
// "Simple and Efficient Construction of Static Single Assignment Form").
// In the parts of the function no call changed, the memory found is the
// one already there.
func repairMemory(f *ssa.Func) {
	n := f.NumBlocks()
	last := make([]*ssa.Value, n)
	phi := make([]*ssa.Value, n)
	for _, b := range f.Blocks {
		last[b.ID] = lastMem(b)
		for _, w := range b.Values {
			if w.Op == ssaop.OpPhi && w.Type.IsMemory() {
				phi[b.ID] = w
			}
		}
	}
	entry := make([]*ssa.Value, n)
	var readEntry func(b *ssa.Block) *ssa.Value
	readExit := func(b *ssa.Block) *ssa.Value {
		if m := last[b.ID]; m != nil {
			return m
		}
		return readEntry(b)
	}
	readEntry = func(b *ssa.Block) *ssa.Value {
		if m := phi[b.ID]; m != nil {
			return m
		}
		if m := entry[b.ID]; m != nil {
			return m
		}
		switch len(b.Preds) {
		case 0:
			b.Fatalf("decimalExpand: no memory reaches %v", b)
		case 1:
			m := readExit(b.Preds[0].B)
			entry[b.ID] = m
			return m
		}
		p := b.NewValue0(b.Pos, ssaop.OpPhi, types.TypeMem)
		entry[b.ID] = p
		var same *ssa.Value
		trivial := true
		for _, e := range b.Preds {
			a := readExit(e.B)
			p.AddArg(a)
			for a.Op == ssaop.OpCopy {
				a = a.Args[0]
			}
			if a == p {
				continue
			}
			if same != nil && same != a {
				trivial = false
			}
			same = a
		}
		if trivial {
			p.Reset(ssaop.OpCopy)
			p.AddArg(same)
			entry[b.ID] = same
			return same
		}
		return p
	}

	// The memory phis there were before the repair; those it adds are
	// built with the memories that reach them.
	var phis []*ssa.Value
	for _, p := range phi {
		if p != nil {
			phis = append(phis, p)
		}
	}
	for _, p := range phis {
		for i, e := range p.Block.Preds {
			if m := readExit(e.B); p.Args[i] != m {
				p.SetArg(i, m)
			}
		}
	}
	for _, b := range f.Blocks {
		for _, w := range b.Values {
			if w.Op == ssaop.OpPhi {
				continue
			}
			for i, a := range w.Args {
				if a.Type.IsMemory() && a.Block != b {
					if m := readEntry(b); a != m {
						w.SetArg(i, m)
					}
				}
			}
		}
		for i, c := range b.ControlValues() {
			if c.Type.IsMemory() && c.Block != b {
				if m := readEntry(b); c != m {
					b.ReplaceControl(i, m)
				}
			}
		}
	}
}

// The ssagen-like interface of dexp.

func (d *dexp) Fatalf(format string, args ...any) { d.f.Fatalf(format, args...) }

func (d *dexp) newValue0A(op ssaop.Op, t *types.Type, aux ssa.Aux) *ssa.Value {
	return d.cur.NewValue0A(d.pos, op, t, aux)
}
func (d *dexp) newValue1(op ssaop.Op, t *types.Type, a *ssa.Value) *ssa.Value {
	return d.cur.NewValue1(d.pos, op, t, a)
}
func (d *dexp) newValue1A(op ssaop.Op, t *types.Type, aux ssa.Aux, a *ssa.Value) *ssa.Value {
	return d.cur.NewValue1A(d.pos, op, t, aux, a)
}
func (d *dexp) newValue1I(op ssaop.Op, t *types.Type, aux int64, a *ssa.Value) *ssa.Value {
	return d.cur.NewValue1I(d.pos, op, t, aux, a)
}
func (d *dexp) newValue2(op ssaop.Op, t *types.Type, a, b *ssa.Value) *ssa.Value {
	return d.cur.NewValue2(d.pos, op, t, a, b)
}
func (d *dexp) newValue3(op ssaop.Op, t *types.Type, a, b, c *ssa.Value) *ssa.Value {
	return d.cur.NewValue3(d.pos, op, t, a, b, c)
}
func (d *dexp) constInt64(t *types.Type, c int64) *ssa.Value { return d.f.ConstInt64(t, c) }
func (d *dexp) constBool(c bool) *ssa.Value {
	return d.f.ConstBool(types.Types[types.TBOOL], c)
}

// memory returns the memory in the current block, splitting v's block
// first if the expansion is still in it.
func (d *dexp) memory() *ssa.Value {
	if d.tail == nil {
		d.split()
	}
	return d.mem
}

// endBlock ends the current block and returns it, for the caller to set
// its kind, control and successors. The first block ended is v's own,
// which is split at v.
func (d *dexp) endBlock() *ssa.Block {
	if d.tail == nil {
		d.split()
	}
	b := d.cur
	d.defvars[b] = d.vars
	d.vars = map[*dvar]*ssa.Value{}
	d.cur, d.mem = nil, nil
	return b
}

// startBlock makes b the current block. Its memory is the one from outside
// (outsideMem) until a call in b makes one.
func (d *dexp) startBlock(b *ssa.Block) {
	if d.cur != nil {
		d.Fatalf("decimalExpand: starting %v with %v unfinished", b, d.cur)
	}
	d.cur, d.mem = b, d.outsideMem()
}

// variable returns the value of x in the current block: the value it was
// given there, else the one from the blocks before, joined by a phi where
// they differ.
func (d *dexp) variable(x *dvar, t *types.Type) *ssa.Value {
	if v := d.vars[x]; v != nil {
		return v
	}
	v := d.varAtEntry(d.cur, x, t)
	d.vars[x] = v
	return v
}

func (d *dexp) varAtEntry(b *ssa.Block, x *dvar, t *types.Type) *ssa.Value {
	var args []*ssa.Value
	for _, e := range b.Preds {
		v := d.defvars[e.B][x]
		if v == nil {
			if e.B == d.head || d.defvars[e.B] == nil {
				d.Fatalf("decimalExpand: %s undefined on entry to %v", x.name, b)
			}
			v = d.varAtEntry(e.B, x, t)
			d.defvars[e.B][x] = v
		}
		args = append(args, v)
	}
	for _, a := range args[1:] {
		if a != args[0] {
			p := b.NewValue0(d.pos, ssaop.OpPhi, t)
			p.AddArgs(args...)
			return p
		}
	}
	return args[0]
}

// rtcall calls fn with args, in the current block, and returns its
// results, of types results (ssagen's rtcall, for a call that returns).
func (d *dexp) rtcall(fn *obj.LSym, results []*types.Type, args ...*ssa.Value) []*ssa.Value {
	mem := d.memory()
	off := base.Ctxt.Arch.FixedFrameSize
	var argTypes []*types.Type
	for _, a := range args {
		t := a.Type
		off = types.RoundUp(off, t.Alignment())
		off += t.Size()
		argTypes = append(argTypes, t)
	}
	off = types.RoundUp(off, int64(types.RegSize))
	aux := ssa.StaticAuxCall(fn, d.f.ABIDefault.ABIAnalyzeTypes(argTypes, results))
	call := d.newValue0A(ssaop.OpStaticLECall, aux.LateExpansionResultType(), aux)
	call.AddArgs(args...)
	call.AddArg(mem)
	d.mem = d.newValue1I(ssaop.OpSelectN, types.TypeMem, int64(len(results)), call)
	res := make([]*ssa.Value, len(results))
	for i, t := range results {
		off = types.RoundUp(off, t.Alignment())
		res[i] = d.newValue1I(ssaop.OpSelectN, t, int64(i), call)
		off += t.Size()
	}
	call.AuxInt = types.RoundUp(off, int64(types.PtrSize))
	d.calls = true
	return res
}

// rawLoad loads a value of type t from src, a read-only table, so any
// memory state serves.
func (d *dexp) rawLoad(t *types.Type, src *ssa.Value) *ssa.Value {
	return d.newValue2(ssaop.OpLoad, t, src, d.memory())
}

// sbValue returns the function's static base.
func (d *dexp) sbValue() *ssa.Value {
	if d.sb == nil {
		for _, w := range d.f.Entry.Values {
			if w.Op == ssaop.OpSB {
				d.sb = w
				break
			}
		}
		if d.sb == nil {
			d.sb = d.f.Entry.NewValue0(d.f.Entry.Pos, ssaop.OpSB, types.Types[types.TUINTPTR])
		}
	}
	return d.sb
}
