// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.decimal

package decimal

import impl "internal/decimal"

// BID64bits returns the IEEE 754 BID encoding of d. On ppc64le, which works
// in DPD, it converts the value to canonical BID, preserving its sign,
// quantum and NaN payload. On other targets every encoding bit that
// [BID64frombits] read is preserved.
func BID64bits(d decimal64) uint64 { return impl.BID64bits(d) }

// BID64frombits returns the decimal64 denoted by the IEEE 754 BID encoding b.
// On ppc64le, which works in DPD, non-canonical BID encodings are read as
// their IEEE values. On other targets every encoding bit is preserved.
func BID64frombits(b uint64) decimal64 { return impl.BID64frombits(b) }

// BID128bits is BID64bits for decimal128. It returns the high word first,
// independently of the target's byte order.
func BID128bits(d decimal128) (hi, lo uint64) { return impl.BID128bits(d) }

// BID128frombits is BID64frombits for decimal128, with the high word first.
// On every target but ppc64le, a non-canonical encoding is read as the value
// IEEE 754-2019 clause 3.5.2 item c.2 gives it, a significand above
// 10^34 - 1 (10^33 - 1 as a NaN's payload) being zero, so BID128bits then
// returns the canonical encoding.
func BID128frombits(hi, lo uint64) decimal128 { return impl.BID128frombits(hi, lo) }

// DPD64bits returns the IEEE 754 DPD encoding of d. On targets other than
// ppc64le, which work in BID, it converts the value to canonical DPD,
// preserving its sign, quantum and NaN payload. On ppc64le every encoding
// bit that [DPD64frombits] read is preserved.
func DPD64bits(d decimal64) uint64 { return impl.DPD64bits(d) }

// DPD64frombits returns the decimal64 denoted by the IEEE 754 DPD encoding b.
// On targets other than ppc64le, which work in BID, redundant DPD declets and
// reserved bits are read as their IEEE values. On ppc64le every encoding bit
// is preserved.
func DPD64frombits(b uint64) decimal64 { return impl.DPD64frombits(b) }

// DPD128bits is DPD64bits for decimal128. It returns the high word first,
// independently of the target's byte order.
func DPD128bits(d decimal128) (hi, lo uint64) { return impl.DPD128bits(d) }

// DPD128frombits is DPD64frombits for decimal128, with the high word first,
// except that on ppc64le too a non-canonical encoding is read as the value
// IEEE 754-2019 clause 3.5.2 gives it, so DPD128bits then returns the
// canonical encoding.
func DPD128frombits(hi, lo uint64) decimal128 { return impl.DPD128frombits(hi, lo) }

// IsCanonicalBID128 reports whether hi, lo (high word first) is a canonical
// BID encoding of a decimal128 (the isCanonical operation of IEEE 754-2019
// clause 5.7.2 on the interchange format, as clause 3.5.2 defines it). It is
// not when it is:
//
//   - a finite number whose significand is above 10^34 - 1, which is every
//     significand of the second form;
//   - an infinity with any bit set below its five-bit tag;
//   - a NaN with any bit set between the signaling bit and the trailing
//     significand field, or a payload above 10^33 - 1.
//
// [BID128frombits] reads a non-canonical encoding as the value clause
// 3.5.2 gives it. IsCanonicalBID128 is the way to tell that an encoding
// read from outside the program was not canonical, as [IsCanonical] is
// true for every decimal128.
func IsCanonicalBID128(hi, lo uint64) bool { return impl.IsCanonicalBID128(hi, lo) }

// IsCanonicalDPD128 is IsCanonicalBID128 for the DPD encoding, which is not
// canonical when it is:
//
//   - a finite number with any of the 24 non-canonical declets;
//   - an infinity with any bit set below its five-bit tag;
//   - a NaN with any bit set between the signaling bit and the trailing
//     significand field, or a non-canonical declet in its payload.
//
// [DPD128frombits] reads a non-canonical encoding as the value clause 3.5.2
// gives it, a non-canonical declet as the value of Table 3.3.
func IsCanonicalDPD128(hi, lo uint64) bool { return impl.IsCanonicalDPD128(hi, lo) }
