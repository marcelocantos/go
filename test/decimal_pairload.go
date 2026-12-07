// compile -d=ssa/check/on
//go:build goexperiment.decimal

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// On linux/ppc64le the two word loads of a decimal128 become one pair
// load. When the loads are in one block and the decimal128 is made in
// another, the pair load must stay in the loads' block, where their memory
// state is current; placed in the later block it gave an inconsistent
// memory phi.

package p

import "math/decimal"

var sink func(string, ...any)

func f() {
	tests := []struct {
		x, y decimal128
		want decimal128
	}{
		{5, 3, 2},
		{3, 5, 0},
		{0, 0, 0},
	}
	for _, tt := range tests {
		got := decimal.Dim[decimal128](tt.x, tt.y)
		if got != tt.want {
			sink("%v %v %v %v", tt.x, tt.y, got, tt.want)
		}
	}
}
