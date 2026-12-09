// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssacompile

import (
	"internal/bid"

	"cmd/compile/internal/ssa"
	"cmd/compile/internal/ssa/ssaop"
	"cmd/compile/internal/types"
)

// The helpers of the expansions on a DPD target (ir.DecimalDPD): between
// the memory form of a decimal value and its native encoding, and the
// fields of a native word.

// dpdIn128 returns the native encoding of the decimal128 a.
func (d *dexp) dpdIn128(a *ssa.Value) *ssa.Value {
	return d.newValue1(ssaop.OpDPDNative128, types.Types[types.TDECIMAL128], a)
}

// dpdOut128 returns the decimal128 of type t whose native encoding is x.
func (d *dexp) dpdOut128(t *types.Type, x *ssa.Value) *ssa.Value {
	return d.newValue1(ssaop.OpDPDMemory128, t, x)
}

// dpdIn64 returns the native encoding of the decimal64 a.
func (d *dexp) dpdIn64(a *ssa.Value) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	return d.newValue2(ssaop.OpXor64, u64, d.newValue1(ssaop.OpCopy, u64, a), d.constInt64(u64, int64(bid.DPDZero64)))
}

// dpdOut64 returns the decimal64 of type t whose native encoding is x.
func (d *dexp) dpdOut64(t *types.Type, x *ssa.Value) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	return d.newValue1(ssaop.OpCopy, t, d.newValue2(ssaop.OpXor64, u64, x, d.constInt64(u64, int64(bid.DPDZero64))))
}

// dpdWords returns the high and low words of the decimal128 x.
func (d *dexp) dpdWords(x *ssa.Value) (hi, lo *ssa.Value) {
	u64 := types.Types[types.TUINT64]
	return d.newValue1(ssaop.OpDecimal128Hi, u64, x), d.newValue1(ssaop.OpDecimal128Lo, u64, x)
}

// dpdMake returns the decimal128 whose words are hi and lo.
func (d *dexp) dpdMake(hi, lo *ssa.Value) *ssa.Value {
	return d.newValue2(ssaop.OpDecimal128Make, types.Types[types.TDECIMAL128], lo, hi)
}

// dpdConst128 returns the native decimal128 whose words are hi and lo.
func (d *dexp) dpdConst128(hi, lo uint64) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	return d.dpdMake(d.constInt64(u64, int64(hi)), d.constInt64(u64, int64(lo)))
}

// dpdIsNaN reports whether the native word w holding the combination field
// is a NaN's: bits 58 to 62 are 11111 in DPD as in BID.
func (d *dexp) dpdIsNaN(w *ssa.Value) *ssa.Value {
	u64 := types.Types[types.TUINT64]
	m := d.constInt64(u64, int64(bid.NaN64))
	return d.newValue2(ssaop.OpEq64, types.Types[types.TBOOL], d.newValue2(ssaop.OpAnd64, u64, w, m), m)
}

// dpdSignbit reports whether the native word w holding the sign is
// negative.
func (d *dexp) dpdSignbit(w *ssa.Value) *ssa.Value {
	return d.newValue2(ssaop.OpLess64, types.Types[types.TBOOL], d.newValue1(ssaop.OpCopy, types.Types[types.TINT64], w), d.constInt64(types.Types[types.TINT64], 0))
}

// dpdExponent128 returns the biased exponent of the finite DPD decimal128
// whose high word is w: the two leading bits from the combination field
// (bits 62 to 58), from its first two bits unless those are 11 and then
// from its next two, and the 12-bit exponent continuation below it (IEEE
// 754-2019 clause 3.5.2).
func (d *dexp) dpdExponent128(w *ssa.Value) *ssa.Value {
	u64, i64 := types.Types[types.TUINT64], types.Types[types.TINT64]
	boolT := types.Types[types.TBOOL]
	shr := func(v *ssa.Value, n int64) *ssa.Value {
		return d.newValue2(ssaop.OpRsh64Ux64, u64, v, d.constInt64(u64, n))
	}
	and := func(v *ssa.Value, m int64) *ssa.Value {
		return d.newValue2(ssaop.OpAnd64, u64, v, d.constInt64(u64, m))
	}
	const combShift = 58
	g := and(shr(w, combShift), 31)
	first, second := shr(g, 3), and(shr(g, 1), 3)
	lead := d.newValue3(ssaop.OpCondSelect, u64, second, first,
		d.newValue2(ssaop.OpEq64, boolT, first, d.constInt64(u64, 3)))
	contBits := int64(12)
	cont := and(shr(w, combShift-contBits), 1<<contBits-1)
	e := d.newValue2(ssaop.OpOr64, u64, d.newValue2(ssaop.OpLsh64x64, u64, lead, d.constInt64(u64, contBits)), cont)
	return d.newValue1(ssaop.OpCopy, i64, e)
}

// dpdRoundTowardZero is the R<<2 | RMC of Round To FP Integer Without
// Inexact (DRINTN) for RoundTowardZero (Power ISA v3.1C, Book I, section
// 5.5.2, Figure 5.15).
const dpdRoundTowardZero = 0<<2 | 0b01
