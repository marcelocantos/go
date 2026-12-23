// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package abi

import "testing"

// TestLowestFreeFloat checks the s390x float register rule that keeps
// pairs Fn:Fn+2 whole: the lowest free register whose partner (n^2) is
// taken, else the lowest free one.
func TestLowestFreeFloat(t *testing.T) {
	// Taking registers one at a time from none gives F0, F2, F1, F3, F4,
	// F6, F5, F7, …, then -1.
	var used uint64
	want := []int{0, 2, 1, 3, 4, 6, 5, 7, 8, 10, 9, 11, 12, 14, 13, 15, -1}
	for i, w := range want {
		got := lowestFreeFloat(used, 16, true)
		if got != w {
			t.Fatalf("step %d (used %#x): got %d, want %d", i, used, got, w)
		}
		if got >= 0 {
			used |= 1 << got
		}
	}
	for _, c := range []struct {
		used uint64
		want int
	}{
		{1<<1 | 1<<3, 0},               // P1 taken: F0
		{1<<0 | 1<<2 | 1<<1 | 1<<3, 4}, // P0 and P1 taken: F4
		{1<<1 | 1<<4 | 1<<6, 3},        // F1 and P4 taken: F3, F1's partner
		{1 << 5, 7},                    // F5 taken: F7, below F0 in preference
		{1<<0 | 1<<5, 2},               // F0 and F5 taken: F2, the lower of F2 and F7
	} {
		if got := lowestFreeFloat(c.used, 16, true); got != c.want {
			t.Errorf("used %#x: got %d, want %d", c.used, got, c.want)
		}
	}
}
