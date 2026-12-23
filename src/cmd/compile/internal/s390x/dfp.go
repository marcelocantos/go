// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package s390x

import (
	"math"

	"cmd/compile/internal/ssa"
	"cmd/compile/internal/ssa/ssaop"
	"cmd/compile/internal/ssagen"
	"cmd/compile/internal/types"
	"cmd/internal/obj"
	"cmd/internal/obj/s390x"
)

// isDecimal128 reports whether t is a decimal128, held whole in a pair
// register Pn = Fn:Fn+2 (types.Decimal128Whole).
func isDecimal128(t *types.Type) bool {
	return t.IsDecimal() && t.Size() == 16
}

// The rounding methods the DFP instructions are given (the M3 or M4 field;
// see the Principles of Operation, QUANTIZE): Go leaves the FPC's DFP
// rounding mode at ties to even, but every instruction states its own.
const (
	dfpTiesToEven = 8
	dfpTowardZero = 9
)

func reg(r int16) obj.Addr      { return obj.Addr{Type: obj.TYPE_REG, Reg: r} }
func constant(c int64) obj.Addr { return obj.Addr{Type: obj.TYPE_CONST, Offset: c} }

// high returns the register that names the pair register of a: its Fn,
// which holds the high word.
func high(a *ssa.Value) int16 {
	h, _ := a.PairRegs()
	return h
}

// fmovd emits a move from the FPR from to the FPR to, unless they are the
// same register.
func fmovd(s *ssagen.State, from, to int16) {
	if from != to {
		opregreg(s, s390x.AFMOVD, to, from)
	}
}

// vx emits VX to XOR the FPRs a and b into the FPR to. An FPR is the
// left doubleword of the vector register of its number; the right
// doublewords take part too, and nothing reads them.
func vx(s *ssagen.State, a, b, to int16) {
	v := func(r int16) int16 { return r - s390x.REG_F0 + s390x.REG_V0 }
	p := s.Prog(s390x.AVX)
	p.From = reg(v(b))
	p.Reg = v(a)
	p.To = reg(v(to))
}

// decimal128Spill emits the spill (store) or restore of a decimal128 in
// the pair high:low to or from the stack slot of slot: the high word at
// +0 and the low word at +8, the decimal128's big-endian memory layout.
func decimal128Spill(s *ssagen.State, store bool, slot *ssa.Value, hi, lo int16) {
	for _, w := range [...]struct {
		off int64
		r   int16
	}{{0, hi}, {8, lo}} {
		p := s.Prog(s390x.AFMOVD)
		if store {
			p.From = reg(w.r)
			ssagen.AddrAuto(&p.To, slot)
			p.To.Offset += w.off
		} else {
			ssagen.AddrAuto(&p.From, slot)
			p.From.Offset += w.off
			p.To = reg(w.r)
		}
	}
}

// dfpGenValue generates the decimal floating-point and pair register ops.
// The assembler takes an instruction's immediates first and its registers
// in the reverse of the Principles of Operation's order, the target last.
func dfpGenValue(s *ssagen.State, v *ssa.Value) {
	switch v.Op {
	case ssaop.OpS390XADTRA, ssaop.OpS390XSDTRA, ssaop.OpS390XMDTRA, ssaop.OpS390XDDTRA:
		// R1 = R2 op R3: arg0 op arg1.
		p := s.Prog(v.Op.Asm())
		p.From = constant(dfpTiesToEven)
		p.Reg = v.Args[1].Reg()
		p.AddRestSourceReg(v.Args[0].Reg())
		p.To = reg(v.Reg())
	case ssaop.OpS390XAXTRA, ssaop.OpS390XSXTRA, ssaop.OpS390XMXTRA, ssaop.OpS390XDXTRA:
		p := s.Prog(v.Op.Asm())
		p.From = constant(dfpTiesToEven)
		p.Reg = high(v.Args[1])
		p.AddRestSourceReg(high(v.Args[0]))
		p.To = reg(high(v))
	case ssaop.OpS390XCDTR:
		p := s.Prog(v.Op.Asm())
		p.From = reg(v.Args[0].Reg())
		p.To = reg(v.Args[1].Reg())
	case ssaop.OpS390XCXTR, ssaop.OpS390XCEXTR:
		p := s.Prog(v.Op.Asm())
		p.From = reg(high(v.Args[0]))
		p.To = reg(high(v.Args[1]))
	case ssaop.OpS390XCDGTRA, ssaop.OpS390XCGDTR, ssaop.OpS390XCDLGTR, ssaop.OpS390XCLGDTR:
		m := int64(dfpTiesToEven)
		if v.Op == ssaop.OpS390XCGDTR || v.Op == ssaop.OpS390XCLGDTR {
			m = dfpTowardZero
		}
		p := s.Prog(v.Op.Asm())
		p.From = constant(m)
		p.Reg = v.Args[0].Reg()
		p.To = reg(v.Reg())
	case ssaop.OpS390XLXDTR:
		p := s.Prog(v.Op.Asm())
		p.From = constant(0)
		p.Reg = v.Args[0].Reg()
		p.To = reg(high(v))
	case ssaop.OpS390XLDXTR:
		p := s.Prog(v.Op.Asm())
		p.From = constant(dfpTiesToEven)
		p.Reg = high(v.Args[0])
		p.To = reg(high(v))
	case ssaop.OpS390XCXGTR:
		p := s.Prog(v.Op.Asm())
		p.From = reg(v.Args[0].Reg())
		p.To = reg(high(v))
	case ssaop.OpS390XCXLGTR:
		// Exact, so the rounding method does not matter; the instruction
		// has the field (RRF-e), which CXGTR lacks.
		p := s.Prog(v.Op.Asm())
		p.From = constant(dfpTiesToEven)
		p.Reg = v.Args[0].Reg()
		p.To = reg(high(v))
	case ssaop.OpS390XCGXTR, ssaop.OpS390XCLGXTR:
		p := s.Prog(v.Op.Asm())
		p.From = constant(dfpTowardZero)
		p.Reg = high(v.Args[0])
		p.To = reg(v.Reg())
	case ssaop.OpS390XFIXTR:
		p := s.Prog(v.Op.Asm())
		p.From = constant(v.AuxInt)
		p.Reg = high(v.Args[0])
		p.To = reg(high(v))
	case ssaop.OpS390XQAXTR, ssaop.OpS390XQAXTRVar:
		// R1 = R3 quantized to the quantum of R2: arg0 (R3) to arg1's
		// (R2). With the direction in a register, the FPC's DFP rounding
		// mode is set from its bits 61-63 before and cleared after, and
		// QUANTIZE follows the mode (M4 0).
		args, m := v.Args, v.AuxInt
		if v.Op == ssaop.OpS390XQAXTRVar {
			p := s.Prog(s390x.ASRNMT)
			p.From = obj.Addr{Type: obj.TYPE_MEM, Reg: args[0].Reg()}
			args, m = args[1:], 0
		}
		p := s.Prog(s390x.AQAXTR)
		p.From = constant(m)
		p.Reg = high(args[1])
		p.AddRestSourceReg(high(args[0]))
		p.To = reg(high(v))
		if v.Op == ssaop.OpS390XQAXTRVar {
			p := s.Prog(s390x.ASRNMT)
			p.From = constant(0)
		}
	case ssaop.OpS390XTDCXT:
		p := s.Prog(v.Op.Asm())
		p.From = reg(high(v.Args[0]))
		p.To = constant(v.AuxInt)
	case ssaop.OpS390XEEXTR, ssaop.OpS390XESXTR:
		p := s.Prog(v.Op.Asm())
		p.From = reg(high(v.Args[0]))
		p.To = reg(v.Reg())
	case ssaop.OpS390XIEXTR:
		// R1 = R3 with the biased exponent in R2: arg1 with arg0.
		p := s.Prog(v.Op.Asm())
		p.From = reg(v.Args[0].Reg())
		p.Reg = high(v.Args[1])
		p.To = reg(high(v))
	case ssaop.OpS390XCUXTR:
		// The result in the even/odd pair R2:R3, the high word in R2.
		p := s.Prog(v.Op.Asm())
		p.From = reg(high(v.Args[0]))
		p.To = reg(v.Reg0())
	case ssaop.OpS390XCXUTR:
		// The operand in the even/odd pair R2:R3, the high word in R2.
		p := s.Prog(v.Op.Asm())
		p.From = reg(v.Args[0].Reg())
		p.To = reg(high(v))
	case ssaop.OpS390XCXZT:
		// CXZT $0 (unsigned), $32, 0(arg0), Fpair.
		p := s.Prog(v.Op.Asm())
		p.From = constant(0)
		p.AddRestSourceArgs([]obj.Addr{constant(32), {Type: obj.TYPE_MEM, Reg: v.Args[0].Reg()}})
		p.To = reg(high(v))
	case ssaop.OpS390XCZXT:
		// CZXT $4 (Z: zone 0011, ASCII; unsigned), $32, Fpair, 0(arg0).
		p := s.Prog(v.Op.Asm())
		p.From = constant(4)
		p.AddRestSourceArgs([]obj.Addr{constant(32), reg(high(v.Args[1]))})
		p.To = obj.Addr{Type: obj.TYPE_MEM, Reg: v.Args[0].Reg()}
	case ssaop.OpS390XXIHF:
		p := s.Prog(v.Op.Asm())
		p.From = constant(v.AuxInt)
		p.To = reg(v.Reg())

	case ssaop.OpS390XPairMake:
		// Fn = hi, Fn+2 = lo. The inputs may sit in the result's pair.
		hi, lo := v.Args[0].Reg(), v.Args[1].Reg()
		h, l := v.PairRegs()
		switch {
		case lo == h && hi == l:
			// Swapped in place: exchange through REGTMP.
			opregreg(s, s390x.ALGDR, s390x.REGTMP, h)
			fmovd(s, l, h)
			opregreg(s, s390x.ALDGR, l, s390x.REGTMP)
		case lo == h:
			fmovd(s, lo, l)
			fmovd(s, hi, h)
		default:
			fmovd(s, hi, h)
			fmovd(s, lo, l)
		}
	case ssaop.OpS390XPairWord, ssaop.OpS390XPairLGDR:
		h, l := v.Args[0].PairRegs()
		src := h
		if v.AuxInt8() == 1 {
			src = l
		}
		if v.Op == ssaop.OpS390XPairLGDR {
			opregreg(s, s390x.ALGDR, v.Reg(), src)
			break
		}
		fmovd(s, src, v.Reg())
	case ssaop.OpS390XPairLDGR:
		h, l := v.PairRegs()
		opregreg(s, s390x.ALDGR, h, v.Args[0].Reg())
		opregreg(s, s390x.ALDGR, l, v.Args[1].Reg())
	case ssaop.OpS390XPairZero:
		h, l := v.PairRegs()
		for _, r := range [...]int16{h, l} {
			p := s.Prog(s390x.AFMOVD)
			p.From = obj.Addr{Type: obj.TYPE_FCONST, Val: math.Float64frombits(0)}
			p.To = reg(r)
		}
	case ssaop.OpS390XPairNEGHi:
		ih, il := v.Args[0].PairRegs()
		oh, ol := v.PairRegs()
		opregreg(s, s390x.AFNEG, oh, ih) // LCDFR: the sign bit alone
		fmovd(s, il, ol)
	case ssaop.OpS390XVXF:
		vx(s, v.Args[0].Reg(), v.Args[1].Reg(), v.Reg())
	case ssaop.OpS390XPairXORWord:
		h, l := v.Args[0].PairRegs()
		src := h
		if v.AuxInt8() == 1 {
			src = l
		}
		vx(s, src, v.Args[1].Reg(), v.Reg())
	case ssaop.OpS390XPairXORHi:
		ih, il := v.Args[0].PairRegs()
		oh, ol := v.PairRegs()
		vx(s, ih, v.Args[1].Reg(), oh)
		fmovd(s, il, ol)
	case ssaop.OpS390XPairLoad:
		// The memory layout: the high word at +0, the low word at +8.
		h, l := v.PairRegs()
		for _, w := range [...]struct {
			off int64
			r   int16
		}{{0, h}, {8, l}} {
			p := s.Prog(s390x.AFMOVD)
			p.From.Type = obj.TYPE_MEM
			p.From.Reg = v.Args[0].Reg()
			ssagen.AddAux(&p.From, v)
			p.From.Offset += w.off
			p.To = reg(w.r)
		}
	case ssaop.OpS390XPairStoreHi, ssaop.OpS390XPairStoreLo:
		h, l := v.Args[1].PairRegs()
		src := h
		if v.Op == ssaop.OpS390XPairStoreLo {
			src = l
		}
		p := s.Prog(s390x.AFMOVD)
		p.From = reg(src)
		p.To = obj.Addr{Type: obj.TYPE_MEM, Reg: v.Args[0].Reg()}
		ssagen.AddAux(&p.To, v)
	default:
		v.Fatalf("dfpGenValue: unexpected op %v", v.Op)
	}
}
