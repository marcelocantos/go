// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid_test

import (
	. "internal/bid"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
)

// TestDPDParse128 checks the DPD parser against the kernel's
// (UBDParse128, then DPDFromUBD128) on generated numerals: whatever it
// accepts must be what the kernel gives, exactly; and it must accept the
// plain numerals it is meant for.
func TestDPDParse128(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	digits := func(n int) string {
		var b strings.Builder
		for range n {
			b.WriteByte(byte('0' + r.IntN(10)))
		}
		return b.String()
	}
	fixed := []string{
		"0", "-0", "+0", "5", "-5", "0.5", ".5", "5.", "-.5", ".", "-", "+", "", "e5", "1e", "1e+", "1E-5",
		"0.00", "-0.000", "00000000000000000000000000000000000000001", "1.000000000000000000000000000000000",
		"9999999999999999999999999999999999", "99999999999999999999999999999999999",
		"1234567890123456789012345678901234", "12345678901234567890123456789012.34",
		"1e6111", "1e6112", "1e-6176", "1e-6177", "0e-6176", "0e-6177", "1.5e6111",
		"33909", "339.784", "1234.56789", "1234567890.123456", "1.2345678901234567890e30",
		"1234567890123456789012.3456789012", "1234567890123456789012345.678901234", "-5.11e-95",
		"Inf", "NaN", "1_000", "0x1p3", "1..2", "1.2.3", "1e5.5", "+-1", "1e00005", "1e000005",
	}
	var cases []string
	cases = append(cases, fixed...)
	for range 200000 {
		var b strings.Builder
		switch r.IntN(3) {
		case 1:
			b.WriteByte('-')
		case 2:
			b.WriteByte('+')
		}
		b.WriteString(strings.Repeat("0", r.IntN(3)*r.IntN(4)))
		n := r.IntN(37)
		d := digits(n)
		if r.IntN(2) == 0 && n > 0 {
			p := r.IntN(n + 1)
			d = d[:p] + "." + d[p:]
		}
		b.WriteString(d)
		if r.IntN(3) == 0 {
			b.WriteByte("eE"[r.IntN(2)])
			switch r.IntN(3) {
			case 1:
				b.WriteByte('-')
			case 2:
				b.WriteByte('+')
			}
			b.WriteString(strconv.Itoa(r.IntN(7000)))
		}
		cases = append(cases, b.String())
	}
	accepted := 0
	for _, s := range cases {
		got, ok := DPDParse128(s)
		if !ok {
			continue
		}
		accepted++
		u, st := UBDParse128(s, RoundTiesToEven)
		if st != Exact {
			t.Fatalf("DPDParse128(%q) accepted a numeral the kernel parses with status %v", s, st)
		}
		if want := DPDFromUBD128(Uint128{Hi: u.Hi, Lo: u.Lo}); got != want {
			t.Fatalf("DPDParse128(%q) = %#x, want %#x", s, got, want)
		}
	}
	for _, s := range []string{"0", "-0", "5.", "0.00", "33909", "339.784", "1234.56789", "1234567890.123456",
		"1.2345678901234567890e30", "1234567890123456789012.3456789012", "1234567890123456789012345.678901234",
		"-5.11e-95", "9999999999999999999999999999999999", "1e6111", "1e-6176"} {
		if _, ok := DPDParse128(s); !ok {
			t.Errorf("DPDParse128(%q) refused a plain numeral", s)
		}
	}
	t.Logf("%d of %d accepted", accepted, len(cases))
}
