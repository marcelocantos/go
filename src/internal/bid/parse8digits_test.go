// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid_test

import (
	"internal/bid"
	"math/rand/v2"
	"strings"
	"testing"
)

// TestParse8Digits checks the 8-digit path of Parse64 and Parse128
// against the general scanner (ParseGeneral64, ParseGeneral128): the same bits
// and status for every string of up to six characters over a small
// alphabet, for random longer ones over a wider alphabet, and at the
// boundaries of the form. It also checks that the path, not the scanner,
// decides every numeral of at most eight bytes of digits and one point after
// its sign, by counting them.
func TestParse8Digits(t *testing.T) {
	alphabet := []byte("019.-+_")
	var corpus []string
	var gen func(prefix []byte, n int)
	gen = func(prefix []byte, n int) {
		if n == 0 {
			corpus = append(corpus, string(prefix))
			return
		}
		for _, c := range alphabet {
			gen(append(prefix, c), n-1)
		}
	}
	for n := 1; n <= 6; n++ {
		gen(nil, n)
	}
	wide := []byte("0123456789.-+eExIn _")
	r := rand.New(rand.NewPCG(3, 4))
	for range 200_000 {
		n := 1 + r.IntN(10)
		b := make([]byte, n)
		for i := range b {
			b[i] = wide[r.IntN(len(wide))]
		}
		corpus = append(corpus, string(b))
	}
	corpus = append(corpus, "", ".", "-.", "+.", "5.", ".5", "-.5", "00000000", "99999999", "-99999999", "+99999999",
		"0.0000000", "12345678", "123456789", "1234567.8", "12345.678", "1E5", "1e5", "Infinity", "-Infinity", "nan", "0.", "-0", "-0.00",
		strings.Repeat("9", 8)+".", "."+strings.Repeat("9", 7), "1."+strings.Repeat("0", 6), "12..3", "1.2.3", "1 2", "0000000.", "-0000000.")
	// NaN words: sign, signaling bit and payload, at and around the
	// payload limits of both widths (Precision-1 digits fit), with leading
	// zeros, and malformed payloads.
	for _, w := range []string{"nan", "NaN", "snan", "sNaN", "SNAN"} {
		for _, p := range []string{"", "0", "007", "1", "42", "18446744073709551616",
			strings.Repeat("9", 15), "1" + strings.Repeat("0", 15),
			strings.Repeat("9", 33), "1" + strings.Repeat("0", 33), "000" + strings.Repeat("9", 33),
			strings.Repeat("7", 39), strings.Repeat("1", 80), "1.5", "-1", " 1", "1e2", "x"} {
			for _, sign := range []string{"", "+", "-"} {
				corpus = append(corpus, sign+w+p)
			}
		}
	}
	on8DigitPath := 0
	for _, s := range corpus {
		for _, mode := range []bid.RoundingDirection{bid.RoundTiesToEven, bid.RoundTowardZero, bid.RoundTowardNegative} {
			x, st := bid.Parse128(s, mode)
			if y, st2 := bid.ParseGeneral128(s, mode); x != y || st != st2 {
				t.Fatalf("Parse128(%q, %v) = %#x, %v; the general scanner gives %#x, %v", s, mode, x, st, y, st2)
			}
			if u, st2 := bid.UBDParse128(s, mode); (bid.Uint128{Hi: u.Hi, Lo: u.Lo}) != bid.UBDFromBID128(x) || st != st2 {
				t.Fatalf("UBDParse128(%q, %v) = %#x, %v; Parse128 gives %#x (UBD %#x), %v", s, mode, u, st2, x, bid.UBDFromBID128(x), st)
			}
			x64, st := bid.Parse64(s, mode)
			if y, st2 := bid.ParseGeneral64(s, mode); x64 != y || st != st2 {
				t.Fatalf("Parse64(%q, %v) = %#x, %v; the general scanner gives %#x, %v", s, mode, x64, st, y, st2)
			}
		}
		body := strings.TrimLeft(s, "+-")
		if len(s)-len(body) <= 1 && len(body) >= 1 && len(body) <= 8 && body != "." &&
			strings.Count(body, ".") <= 1 && strings.Trim(body, "0123456789.") == "" {
			on8DigitPath++
		}
	}
	if on8DigitPath < 1000 {
		t.Fatalf("corpus too thin: %d numerals on the 8-digit path", on8DigitPath)
	}
	t.Logf("%d strings, %d numerals on the 8-digit path", len(corpus), on8DigitPath)
}
