// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid

// dpdFormatZoned selects CONVERT TO ZONED (CZXT, dpdToAscii32Digits128)
// for the coefficient digits that DPDUnpackDigits128 and
// dpdRenderGeneral128 format: the rightmost 32 stored as ASCII digits by
// one instruction, the two leading ones from the declets in software. On
// a z17, against the BCD of CUXTR spread to ASCII digits in registers, it
// took 17-39% off every value of nine digits or more; CZXT of all 34
// digits cost some 60 ns more, as the Principles of Operation warns that
// 33 or 34 digits may (page 20-37, programming note 3).
const dpdFormatZoned = true
