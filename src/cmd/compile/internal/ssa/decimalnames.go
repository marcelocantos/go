// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssa

import "cmd/compile/internal/ssa/ssaop"

// IsDecimalBitCopy reports whether v only moves the bits of a decimal from
// one register file to the other: the generic DecimalFloatToBits and
// DecimalBitsToFloat, and the instructions they lower to (LGDR and LDGR
// on s390x, MFVSRD and MTVSRD on ppc64). Its argument holds the same
// value as v, so when v dies its names belong to the argument
// (MoveNames); a rewrite that stores a decimal straight from its FPR
// would otherwise drop the variable from the debug information.
func IsDecimalBitCopy(v *Value) bool {
	switch v.Op {
	case ssaop.OpDecimalFloatToBits, ssaop.OpDecimalBitsToFloat,
		ssaop.OpS390XLGDR, ssaop.OpS390XLDGR,
		ssaop.OpPPC64MFVSRD, ssaop.OpPPC64MTVSRD:
	default:
		return false
	}
	if len(v.Args) != 1 {
		return false
	}
	a := v.Args[0]
	return (v.Type.IsDecimal() || a.Type.IsDecimal()) && v.Type.Size() == a.Type.Size()
}

// MoveNames gives w the names of v (f.NamedValues), in v's place.
func (f *Func) MoveNames(v, w *Value) {
	for _, name := range f.Names {
		vals := f.NamedValues[name]
		for i, x := range vals {
			if x == v {
				vals[i] = w
			}
		}
	}
}
