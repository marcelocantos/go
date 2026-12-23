// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid

import "math/bits"

// Where decimal128 is stored as DPD (NativeDPD), strconv parses text
// straight to DPD when no rounding is needed (DPDParse128): the digits
// become declets in the DFP unit, with no binary coefficient between, so
// that nothing divides by powers of ten. On s390x the digits, right-aligned
// in 32 bytes of '0', are converted by CONVERT FROM ZONED (CXZT), which
// takes ASCII digits as unsigned zoned decimal; on ppc64le they are packed
// to BCD in registers and converted by DFP Encode BCD To DPD Quad
// (DENBCDQ). Both take 32 digits: the 33rd and 34th go into the top declet
// and the combination field in software. The exponent goes in with Insert
// Biased Exponent (IEXTR, DIEXQ). On a z17, CXZT was up to 20% faster than
// packing to BCD for CONVERT FROM UNSIGNED PACKED (CXUTR), and both faster
// than software declets from 16 digits up; on POWER9, DENBCDQ was faster
// than software declets for every length.

// DPDParse128 returns the canonical decimal128 DPD encoding (without the
// zero mask) of s and true when s is a finite decimal numeral that needs
// no rounding: an optional sign, digits with at most one point among
// them, an optional exponent part, at most 34 digits after the leading
// zeros, and a quantum inside the format. For any other s it returns
// false, and the caller parses s another way.
func DPDParse128(s string) (Uint128, bool) {
	if len(s) > 0 && len(s) <= 9 && s[0] <= '9' {
		// The short form of UBDParse128: up to eight digits and a point,
		// as eight ASCII digits in a word, first lowest, '0' on the left.
		i := 0
		if s[0] == '+' || s[0] == '-' {
			i = 1
		}
		if m := len(s) - i; m >= 1 && m <= 8 {
			b := s[i:]
			var w uint64
			if m >= 4 {
				t := b[m-4:]
				w = uint64(b[0]) | uint64(b[1])<<8 | uint64(b[2])<<16 | uint64(b[3])<<24
				w |= (uint64(t[0]) | uint64(t[1])<<8 | uint64(t[2])<<16 | uint64(t[3])<<24) << (8 * (m - 4))
			} else {
				w = uint64(b[0]) | uint64(b[m-1])<<(8*(m-1))
				if m == 3 {
					w |= uint64(b[1]) << 8
				}
			}
			w = w<<(8*(8-m)) | asciiZeros>>(8*m)
			if (w-0x2E2E_2E2E_2E2E_2E2E|0x3939_3939_3939_3939-w)&0x8080_8080_8080_8080 == 0 {
				exp := 0
				const points = 0x2E2E_2E2E_2E2E_2E2E
				p := w ^ points
				if z := (p - 0x0101_0101_0101_0101) &^ p & 0x8080_8080_8080_8080; z != 0 {
					if m == 1 {
						return Uint128{}, false // a point alone
					}
					k := uint(bits.TrailingZeros64(z) / 8)
					below := uint64(1)<<(8*k) - 1
					w = (w&below)<<8 | w&^(uint64(1)<<(8*(k+1))-1) | '0'
					exp = -int(7 - k)
				}
				if eightDigits(w) {
					x := dpdFromEightASCII(w, exp+Bias128)
					if s[0] == '-' {
						x.Hi |= SignMask128Hi
					}
					return x, true
				}
			}
		}
	}
	return dpdParseLong128(s)
}

// dpdParseBase is where the digits start in the scanner's buffer: 40
// bytes of '0' before them cover the 34-digit window of any count.
const dpdParseBase = 40

// dpdParseLong128 is DPDParse128 for the numerals its short form leaves:
// the digits, leading zeros skipped, are copied to a buffer after 40
// bytes of '0', eight at a time where they run, and converted from there.
func dpdParseLong128(s string) (Uint128, bool) {
	var buf [dpdParseBase + 40]byte
	putLE64(buf[0:8], asciiZeros)
	putLE64(buf[8:16], asciiZeros)
	putLE64(buf[16:24], asciiZeros)
	putLE64(buf[24:32], asciiZeros)
	putLE64(buf[32:40], asciiZeros)

	i := 0
	neg := false
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		neg = s[0] == '-'
		i = 1
	}
	n, frac := 0, 0 // digits kept; digits after the point, leading zeros too
	point, any := false, false
	for i < len(s) {
		if n > 0 && i+8 <= len(s) && n+8 <= Precision128 {
			// Eight digits at once where they run.
			if w := le64(s[i:]); eightDigits(w) {
				putLE64(buf[dpdParseBase+n:dpdParseBase+n+8], w)
				n += 8
				if point {
					frac += 8
				}
				i += 8
				continue
			}
		}
		c := s[i]
		if c-'0' <= 9 {
			any = true
			if point {
				frac++
			}
			if n == 0 && c == '0' {
				i++
				continue
			}
			if n == Precision128 {
				return Uint128{}, false
			}
			buf[dpdParseBase+n] = c
			n++
			i++
			continue
		}
		if c == '.' && !point {
			point = true
			i++
			continue
		}
		break
	}
	if !any {
		return Uint128{}, false
	}
	exp := 0
	if i < len(s) {
		if s[i] != 'e' && s[i] != 'E' {
			return Uint128{}, false
		}
		i++
		eneg := false
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			eneg = s[i] == '-'
			i++
		}
		if i == len(s) || len(s)-i > 5 {
			return Uint128{}, false
		}
		for ; i < len(s); i++ {
			c := s[i]
			if c-'0' > 9 {
				return Uint128{}, false
			}
			exp = exp*10 + int(c-'0')
		}
		if eneg {
			exp = -exp
		}
	}
	q := exp - frac
	if q < MinExp128 || q > MaxExp128 {
		return Uint128{}, false
	}
	x := dpdFromDigits(&buf, n, q+Bias128)
	if neg {
		x.Hi |= SignMask128Hi
	}
	return x, true
}

// dpdFromEightASCII is the encoding, positive, of the eight ASCII digits
// of w (first lowest) at the biased exponent be.
func dpdFromEightASCII(w uint64, be int) Uint128 {
	if dpdParseZoned {
		var z [32]byte
		putLE64(z[0:8], asciiZeros)
		putLE64(z[8:16], asciiZeros)
		putLE64(z[16:24], asciiZeros)
		putLE64(z[24:32], w)
		return dpdFromZonedExp128(&z, be)
	}
	return dpdFromBCDExp128(0, uint64(asciiBCD8(w)), be)
}

// dpdFromDigits is the encoding, positive, of the n ASCII digits at
// buf[dpdParseBase:] at the biased exponent be.
func dpdFromDigits(buf *[dpdParseBase + 40]byte, n, be int) Uint128 {
	end := dpdParseBase + n
	var x Uint128
	if dpdParseZoned {
		x = dpdFromZonedExp128((*[32]byte)(buf[end-32:end]), be)
	} else {
		g := buf[end-32 : end]
		hi := uint64(asciiBCD8(le64b(g[0:])))<<32 | uint64(asciiBCD8(le64b(g[8:])))
		lo := uint64(asciiBCD8(le64b(g[16:])))<<32 | uint64(asciiBCD8(le64b(g[24:])))
		x = dpdFromBCDExp128(hi, lo, be)
	}
	if n > 32 {
		// The 33rd digit into the top declet, which holds the 31st and
		// 32nd; the 34th, the leading digit, into the combination field.
		d33, lead := uint64(buf[end-33]&0xF), uint64(buf[end-34]&0xF)
		top := uint64(dpd2bin[x.Hi>>36&dpdDecletMask])
		x.Hi = x.Hi&^(dpdDecletMask<<36) | uint64(bin2dpd[d33*100+top])<<36
		e := x.Hi >> (dpdCombShift + 3) & 3
		x.Hi = x.Hi&^(0x1F<<dpdCombShift) | dpdComb(lead, e)<<dpdCombShift
	}
	return x
}

// asciiBCD8 packs the eight ASCII digits of w, first lowest, into eight
// BCD digits, first highest.
func asciiBCD8(w uint64) uint32 {
	v := w & 0x0F0F_0F0F_0F0F_0F0F
	v = (v<<4 | v>>8) & 0x00FF_00FF_00FF_00FF
	v = (v<<8 | v>>16) & 0x0000_FFFF_0000_FFFF
	return uint32(v<<16 | v>>32)
}

// dpdFromBCDExp128 is the encoding of the 32 unsigned BCD digits hi:lo at
// the biased exponent be: DENBCDQ and DIEXQ on ppc64le, CXUTR and IEXTR on
// s390x, as which the compiler lowers it.
func dpdFromBCDExp128(hi, lo uint64, be int) Uint128 {
	var t, u uint64 // the BCD as binary, 16 digits each
	for k := 15; k >= 0; k-- {
		t = t*10 + hi>>(4*k)&0xF
		u = u*10 + lo>>(4*k)&0xF
	}
	c1, c0 := bits.Mul64(t, 1e16)
	c0, carry := bits.Add64(c0, u, 0)
	return dpdWithBiasedExp128(DPDFromUBD128(Uint128{Hi: c1 + carry, Lo: c0}), be)
}

// dpdFromZonedExp128 is the encoding of the 32 ASCII digits at z at the
// biased exponent be: CXZT and IEXTR on s390x, as which the compiler
// lowers it there; elsewhere only the tests call it.
func dpdFromZonedExp128(z *[32]byte, be int) Uint128 {
	var hi, lo uint64
	for k := range 16 {
		hi = hi<<4 | uint64(z[k]&0xF)
		lo = lo<<4 | uint64(z[16+k]&0xF)
	}
	return dpdFromBCDExp128(hi, lo, be)
}

func le64(s string) uint64 {
	_ = s[7]
	return uint64(s[0]) | uint64(s[1])<<8 | uint64(s[2])<<16 | uint64(s[3])<<24 |
		uint64(s[4])<<32 | uint64(s[5])<<40 | uint64(s[6])<<48 | uint64(s[7])<<56
}

func le64b(s []byte) uint64 {
	_ = s[7]
	return uint64(s[0]) | uint64(s[1])<<8 | uint64(s[2])<<16 | uint64(s[3])<<24 |
		uint64(s[4])<<32 | uint64(s[5])<<40 | uint64(s[6])<<48 | uint64(s[7])<<56
}

func putLE64(b []byte, v uint64) {
	_ = b[7]
	b[0], b[1], b[2], b[3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
	b[4], b[5], b[6], b[7] = byte(v>>32), byte(v>>40), byte(v>>48), byte(v>>56)
}
