// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssabase

// A Register is a machine register, like AX.
// They are numbered densely from 0 (for each architecture).
type Register struct {
	Num    int32 // dense numbering
	ObjNum int16 // register number from cmd/internal/obj/$ARCH; -1 for a pair register
	Pair   bool  // an allocator-only register naming two machine registers (see RegPair)
	Name   string
}

// A RegPair describes an allocator-only pair register, such as ppc64's
// Pn, which stands for the machine registers F2n (Even) and F2n+1 (Odd).
// The allocator treats Reg as one register that shares storage with Even
// and Odd. Reg has no obj register number; code generation uses those of
// Even and Odd. All three are dense register numbers.
type RegPair struct {
	Reg int8
	// High and Low are the machine registers that hold the high and low
	// words of a decimal128 in the pair: ppc64's F2n and F2n+1, s390x's
	// Fn and Fn+2. A DFP instruction names the pair by High.
	High, Low int8
}

func (r *Register) String() string {
	return r.Name
}
