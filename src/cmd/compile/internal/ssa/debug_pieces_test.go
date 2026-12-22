// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssa

import (
	"slices"
	"testing"
)

// TestPieceLayout checks the DWARF piece layout of a variable split into
// parts, some of which may be gone: each gone part is a gap before the
// next part or after the last, so the parts left keep their offsets.
func TestPieceLayout(t *testing.T) {
	for _, tc := range []struct {
		name           string
		offsets, sizes []int64
		varSize        int64
		order          []int
		gaps           []int64
		tail           int64
	}{
		{"both words", []int64{0, 8}, []int64{8, 8}, 16, []int{0, 1}, []int64{0, 0}, 0},
		{"both words, high first", []int64{8, 0}, []int64{8, 8}, 16, []int{1, 0}, []int64{0, 0}, 0},
		{"low word only", []int64{0}, []int64{8}, 16, []int{0}, []int64{0}, 8},
		{"high word only", []int64{8}, []int64{8}, 16, []int{0}, []int64{8}, 0},
		{"padded struct", []int64{0, 8}, []int64{1, 8}, 16, []int{0, 1}, []int64{0, 7}, 0},
		{"middle of three gone", []int64{0, 16}, []int64{8, 8}, 24, []int{0, 1}, []int64{0, 8}, 0},
	} {
		order, gaps, tail := pieceLayout(tc.offsets, tc.sizes, tc.varSize)
		if !slices.Equal(order, tc.order) || !slices.Equal(gaps, tc.gaps) || tail != tc.tail {
			t.Errorf("%s: got order %v, gaps %v, tail %d; want %v, %v, %d", tc.name, order, gaps, tail, tc.order, tc.gaps, tc.tail)
		}
	}
}
