// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package s390x

import "cmd/internal/obj"

// Decimal floating point (DFP), as described in chapter 20 of the
// z/Architecture Principles of Operation (SA22-7832-14). The long forms
// (D) operate on decimal64, the extended forms (X) on decimal128.
//
// The operands are written as for the rest of s390x: immediates first,
// then the registers in the reverse of the order in the Principles of
// Operation, so that the destination is last. For example, IBM's
// ADTRA R1,R2,R3,M4 (R1 = R2 + R3, rounded as M4 says) is written
// ADTRA $M4, R3, R2, R1, and QADTR R1,R3,R2,M4 (R1 = R3 with R2's
// quantum) is written QADTR $M4, R2, R3, R1. The forms whose rounding
// field is not written leave it zero.

// dfpOpcodes maps each DFP mnemonic to its operation code.
var dfpOpcodes = map[obj.As]uint32{
	AADTR:   op_ADTR,
	AAXTR:   op_AXTR,
	ASDTR:   op_SDTR,
	ASXTR:   op_SXTR,
	AMDTR:   op_MDTR,
	AMXTR:   op_MXTR,
	ADDTR:   op_DDTR,
	ADXTR:   op_DXTR,
	AADTRA:  op_ADTRA,
	AAXTRA:  op_AXTRA,
	ASDTRA:  op_SDTRA,
	ASXTRA:  op_SXTRA,
	AMDTRA:  op_MDTRA,
	AMXTRA:  op_MXTRA,
	ADDTRA:  op_DDTRA,
	ADXTRA:  op_DXTRA,
	ACDTR:   op_CDTR,
	ACXTR:   op_CXTR,
	AKDTR:   op_KDTR,
	AKXTR:   op_KXTR,
	ACEDTR:  op_CEDTR,
	ACEXTR:  op_CEXTR,
	ALTDTR:  op_LTDTR,
	ALTXTR:  op_LTXTR,
	ALXR:    op_LXR,
	AEEDTR:  op_EEDTR,
	AEEXTR:  op_EEXTR,
	AESDTR:  op_ESDTR,
	AESXTR:  op_ESXTR,
	ACUDTR:  op_CUDTR,
	ACUXTR:  op_CUXTR,
	ACDGTR:  op_CDGTR,
	ACXGTR:  op_CXGTR,
	ACDSTR:  op_CDSTR,
	ACXSTR:  op_CXSTR,
	ACDUTR:  op_CDUTR,
	ACXUTR:  op_CXUTR,
	AQADTR:  op_QADTR,
	AQAXTR:  op_QAXTR,
	ARRDTR:  op_RRDTR,
	ARRXTR:  op_RRXTR,
	AIEDTR:  op_IEDTR,
	AIEXTR:  op_IEXTR,
	AFIDTR:  op_FIDTR,
	AFIXTR:  op_FIXTR,
	ALDXTR:  op_LDXTR,
	ACGDTR:  op_CGDTR,
	ACGXTR:  op_CGXTR,
	ACFDTR:  op_CFDTR,
	ACFXTR:  op_CFXTR,
	ACLGDTR: op_CLGDTR,
	ACLGXTR: op_CLGXTR,
	ACLFDTR: op_CLFDTR,
	ACLFXTR: op_CLFXTR,
	ACDGTRA: op_CDGTRA,
	ACDFTR:  op_CDFTR,
	ACXFTR:  op_CXFTR,
	ACDLGTR: op_CDLGTR,
	ACXLGTR: op_CXLGTR,
	ACDLFTR: op_CDLFTR,
	ACXLFTR: op_CXLFTR,
	ALXDTR:  op_LXDTR,
	ACSDTR:  op_CSDTR,
	ACSXTR:  op_CSXTR,
	ASLDT:   op_SLDT,
	ASLXT:   op_SLXT,
	ASRDT:   op_SRDT,
	ASRXT:   op_SRXT,
	ATDCDT:  op_TDCDT,
	ATDCXT:  op_TDCXT,
	ATDGDT:  op_TDGDT,
	ATDGXT:  op_TDGXT,
	ACDZT:   op_CDZT,
	ACXZT:   op_CXZT,
	ACDPT:   op_CDPT,
	ACXPT:   op_CXPT,
	ACZDT:   op_CZDT,
	ACZXT:   op_CZXT,
	ACPDT:   op_CPDT,
	ACPXT:   op_CPXT,
	ASRNMT:  op_SRNMT,
}

// dfpExtended reports whether as operates on extended (128-bit) DFP
// operands, which occupy a floating-point-register pair.
func dfpExtended(as obj.As) bool {
	switch as {
	case AAXTR, ASXTR, AMXTR, ADXTR, AAXTRA, ASXTRA, AMXTRA, ADXTRA,
		ACXTR, AKXTR, ACEXTR, ALTXTR, ALXR, AEEXTR, AESXTR, ACUXTR,
		ACXGTR, ACXSTR, ACXUTR, AQAXTR, ARRXTR, AIEXTR, AFIXTR, ALDXTR,
		ACGXTR, ACFXTR, ACLGXTR, ACLFXTR, ACXFTR, ACXLGTR, ACXLFTR,
		ALXDTR, ACSXTR, ASLXT, ASRXT, ATDCXT, ATDGXT,
		ACXZT, ACXPT, ACZXT, ACPXT:
		return true
	}
	return false
}

// checkDFPRegisters diagnoses register operands that the instruction
// would reject with a specification exception. An extended operand must
// be in a floating-point-register pair (n, n+2), named by its
// lower-numbered register: 0, 1, 4, 5, 8, 9, 12 or 13. The 128-bit
// packed operand of CUXTR, CSXTR, CXSTR and CXUTR is in an even-odd
// pair of general registers, named by the even one.
func (c *ctxtz) checkDFPRegisters(p *obj.Prog) {
	if !dfpExtended(p.As) {
		return
	}
	check := func(reg int16) {
		switch {
		case REG_F0 <= reg && reg <= REG_F15:
			// LXDTR lengthens a long source into an extended result.
			if p.As == ALXDTR && reg != p.To.Reg {
				return
			}
			if (reg-REG_F0)&2 != 0 {
				c.ctxt.Diag("%v is not the first register of a floating-point-register pair (F0, F1, F4, F5, F8, F9, F12 or F13): %v", obj.Rconv(int(reg)), p)
			}
		case REG_R0 <= reg && reg <= REG_R15:
			switch p.As {
			case ACUXTR, ACSXTR, ACXSTR, ACXUTR:
				if (reg-REG_R0)&1 != 0 {
					c.ctxt.Diag("%v is not the even register of an even-odd register pair: %v", obj.Rconv(int(reg)), p)
				}
			}
		}
	}
	if p.From.Type == obj.TYPE_REG {
		check(p.From.Reg)
	}
	if p.Reg != 0 {
		check(p.Reg)
	}
	for _, a := range p.RestArgs {
		if a.Addr.Type == obj.TYPE_REG {
			check(a.Addr.Reg)
		}
	}
	if p.To.Type == obj.TYPE_REG {
		check(p.To.Reg)
	}
}

// dfpMask returns the value of an immediate mask field, diagnosing
// values that do not fit in limit.
func (c *ctxtz) dfpMask(p *obj.Prog, a *obj.Addr, limit int64) uint32 {
	v := c.vregoff(a)
	if v < 0 || v > limit {
		c.ctxt.Diag("immediate %v not in range [0, %v]: %v", v, limit, p)
	}
	return uint32(v)
}

// dfpStorageLength returns the encoded length field (the number of
// bytes less one) of a zoned or packed operand of n bytes.
func (c *ctxtz) dfpStorageLength(p *obj.Prog, n int64) uint32 {
	var max int64
	switch p.As {
	case ACDZT, ACZDT:
		max = 16
	case ACXZT, ACZXT:
		max = 34
	case ACDPT, ACPDT:
		max = 9
	case ACXPT, ACPXT:
		max = 18
	}
	if n < 1 || n > max {
		c.ctxt.Diag("length %v not in range [1, %v]: %v", n, max, p)
	}
	return uint32(n - 1)
}

// dfpStorageOperand returns the base register and displacement of the
// zoned or packed operand, which has no index register and a 12-bit
// unsigned displacement.
func (c *ctxtz) dfpStorageOperand(p *obj.Prog, a *obj.Addr) (b, d uint32) {
	if a.Index != 0 {
		c.ctxt.Diag("cannot use an index register: %v", p)
	}
	reg := a.Reg
	if reg == 0 {
		reg = REGSP
	}
	disp := c.regoff(a)
	if disp < 0 || disp >= DISP12 {
		c.ctxt.Diag("displacement %v not in range [0, %v]: %v", disp, DISP12-1, p)
	}
	return uint32(reg), uint32(disp)
}

// zRXF appends an RXF-format instruction: R3, X2, B2 and D2, then R1.
func zRXF(op, r3, x2, b2, d2, r1 uint32, asm *[]byte) {
	*asm = append(*asm,
		uint8(op>>8),
		(uint8(r3)<<4)|uint8(x2&0x0F),
		(uint8(b2)<<4)|uint8((d2>>8)&0x0F),
		uint8(d2),
		uint8(r1)<<4,
		uint8(op))
}

// zRSLb appends an RSL-b-format instruction: an 8-bit length, B2 and
// D2, then R1 and M3.
func zRSLb(op, l2, b2, d2, r1, m3 uint32, asm *[]byte) {
	*asm = append(*asm,
		uint8(op>>8),
		uint8(l2),
		(uint8(b2)<<4)|uint8((d2>>8)&0x0F),
		uint8(d2),
		(uint8(r1)<<4)|uint8(m3&0x0F),
		uint8(op))
}

// asmoutDFP assembles the decimal-floating-point instructions.
func (c *ctxtz) asmoutDFP(p *obj.Prog, o *Optab, asm *[]byte) {
	op, ok := dfpOpcodes[p.As]
	if !ok {
		c.ctxt.Diag("not a decimal-floating-point instruction: %v", p)
		return
	}
	c.checkDFPRegisters(p)
	reg := func(r int16) uint32 { return uint32(r) & 0x0F }
	switch o.i {
	case 130: // R3, R2, R1 (RRF-a)
		zRRF(op, reg(p.From.Reg), 0, reg(p.To.Reg), reg(p.Reg), asm)

	case 131: // $M4, R3, R2, R1 (RRF-a)
		m4 := c.dfpMask(p, &p.From, 15)
		zRRF(op, reg(p.Reg), m4, reg(p.To.Reg), reg(p.GetFrom3().Reg), asm)

	case 132: // compare R1, R2 (RRE)
		zRRE(op, reg(p.From.Reg), reg(p.To.Reg), asm)

	case 133: // R2, R1 (RRE)
		zRRE(op, reg(p.To.Reg), reg(p.From.Reg), asm)

	case 134: // $M4, R2, R3, R1 (RRF-b)
		m4 := c.dfpMask(p, &p.From, 15)
		zRRF(op, reg(p.GetFrom3().Reg), m4, reg(p.To.Reg), reg(p.Reg), asm)

	case 135: // R2, R3, R1 (RRF-b)
		zRRF(op, reg(p.Reg), 0, reg(p.To.Reg), reg(p.From.Reg), asm)

	case 136: // $M3, R2, R1 (RRF-e)
		m3 := c.dfpMask(p, &p.From, 15)
		zRRF(op, m3, 0, reg(p.To.Reg), reg(p.Reg), asm)

	case 137: // $M4, R2, R1 (RRF-d)
		m4 := c.dfpMask(p, &p.From, 15)
		zRRF(op, 0, m4, reg(p.To.Reg), reg(p.Reg), asm)

	case 138: // $D2 or B2, R3, R1 (RXF)
		var b2, d2 uint32
		if p.From.Type == obj.TYPE_REG {
			b2 = reg(p.From.Reg)
		} else {
			d2 = c.dfpMask(p, &p.From, DISP12-1)
		}
		zRXF(op, reg(p.Reg), 0, b2, d2, reg(p.To.Reg), asm)

	case 139: // R1, $D2 (RXE)
		d2 := c.dfpMask(p, &p.To, DISP12-1)
		zRXE(op, reg(p.From.Reg), 0, 0, d2, 0, asm)

	case 140: // $M3, $L, D2(B2), R1 (RSL-b)
		m3 := c.dfpMask(p, &p.From, 15)
		l2 := c.dfpStorageLength(p, c.vregoff(&p.RestArgs[0].Addr))
		b2, d2 := c.dfpStorageOperand(p, &p.RestArgs[1].Addr)
		zRSLb(op, l2, b2, d2, reg(p.To.Reg), m3, asm)

	case 141: // $M3, $L, R1, D2(B2) (RSL-b)
		m3 := c.dfpMask(p, &p.From, 15)
		l2 := c.dfpStorageLength(p, c.vregoff(&p.RestArgs[0].Addr))
		b2, d2 := c.dfpStorageOperand(p, &p.To)
		zRSLb(op, l2, b2, d2, reg(p.RestArgs[1].Addr.Reg), m3, asm)

	case 142: // $mode or D2(B2) (S): the mode is bits 61-63 of the address
		if p.From.Type == obj.TYPE_MEM {
			b2, d2 := c.dfpStorageOperand(p, &p.From)
			zS(op, b2, d2, asm)
			break
		}
		d2 := c.dfpMask(p, &p.From, 7)
		zS(op, 0, d2, asm)
	}
}
