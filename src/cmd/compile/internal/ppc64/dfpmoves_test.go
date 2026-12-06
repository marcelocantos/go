// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ppc64

import (
	"math/rand/v2"
	"testing"
)

// TestDFPMoveSteps runs the steps of random parallel moves on a register
// file of 8 registers, fan-out, chains and cycles included, and checks that
// every destination gets its source's original value and that no other
// register changes.
func TestDFPMoveSteps(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for n := 0; n < 100000; n++ {
		k := 1 + r.IntN(6)
		dsts := r.Perm(8)[:k]
		var m [][2]int16
		for _, d := range dsts {
			m = append(m, [2]int16{int16(r.IntN(8)), int16(d)})
		}
		var regs [8]int
		for i := range regs {
			regs[i] = 100 + i
		}
		want := regs
		for _, mv := range m {
			want[mv[1]] = regs[mv[0]]
		}
		for _, st := range dfpMoveSteps(m, func(int16) bool { return true }) {
			if st.swap {
				regs[st.from], regs[st.to] = regs[st.to], regs[st.from]
			} else {
				regs[st.to] = regs[st.from]
			}
		}
		if regs != want {
			t.Fatalf("moves %v: got %v, want %v", m, regs, want)
		}
	}
}
