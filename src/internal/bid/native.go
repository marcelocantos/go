// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !(ppc64le || s390x) || goexperiment.decimalsoft

package bid

// The native encoding of the target this package is compiled for: the
// encoding that a decimal value in memory holds once the zero mask is
// removed. It is BID on every target but linux/ppc64le and linux/s390x (see
// native_dpd.go), and there too with GOEXPERIMENT=decimalsoft, which
// makes them software targets like arm64 and amd64. The names are for code compiled for the target, the
// runtime and math; cmd/compile, which runs on one target and compiles for
// another, chooses by its target instead (cmd/compile/internal/ir).

// NativeEncoding identifies the encoding before the zero mask is applied.
const NativeEncoding = EncodingBID

// NativeDPD reports whether the native encoding is DPD.
const NativeDPD = NativeEncoding == EncodingDPD

// NativeZero64 and NativeZero128Hi are the native encodings of 0E+0, the
// masks that make all bits clear the zero value in memory.
//
// decimal128 is stored in the UBD layout (ubd.go), whose all-bits-clear
// pattern is already +0E+0, so its mask is zero.
const (
	NativeZero64           = Zero64
	NativeZero128Hi uint64 = 0
)

// NativeUBD128 reports whether the native decimal128 encoding is UBD.
const NativeUBD128 = true

// FromNative64 returns the BID encoding of the native encoding x.
func FromNative64(x uint64) uint64 { return x }

// ToNative64 returns the native encoding of the BID encoding x. On a DPD
// target it is the canonical encoding of the value x reads as.
func ToNative64(x uint64) uint64 { return x }

// FromNative128 is FromNative64 for decimal128.
func FromNative128(x Uint128) Uint128 { return BIDFromUBD128(x) }

// ToNative128 is ToNative64 for decimal128.
func ToNative128(x Uint128) Uint128 { return UBDFromBID128(x) }

// UBDFromNative128 returns the UBD encoding of the native decimal128
// encoding x, and NativeFromUBD128 the native encoding of the well-formed
// UBD x: the identity where decimal128 is stored as UBD, and on a DPD
// target the direct conversions of dpd.go, with no BID between.
func UBDFromNative128(x Uint128) Uint128 { return x }

// NativeFromUBD128 is the inverse of UBDFromNative128.
func NativeFromUBD128(x Uint128) Uint128 { return x }
