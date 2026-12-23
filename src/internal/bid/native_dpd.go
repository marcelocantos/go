// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build (ppc64le || s390x) && !goexperiment.decimalsoft

package bid

// On linux/ppc64le and linux/s390x the native encoding is DPD, the
// encoding of POWER's and IBM Z's decimal floating-point units, so that the
// compiler can lower the decimal operators to their instructions with no
// conversion, unless GOEXPERIMENT=decimalsoft makes them software targets.
// See native.go.

// NativeEncoding identifies the encoding before the zero mask is applied.
const NativeEncoding = EncodingDPD

const NativeDPD = NativeEncoding == EncodingDPD

const NativeUBD128 = false

const (
	NativeZero64    = DPDZero64
	NativeZero128Hi = DPDZero128Hi
)

func FromNative64(x uint64) uint64 { return BIDFromDPD64(x) }

func ToNative64(x uint64) uint64 { return DPDFromBID64(x) }

func FromNative128(x Uint128) Uint128 { return BIDFromDPD128(x) }

func ToNative128(x Uint128) Uint128 { return DPDFromBID128(x) }

func UBDFromNative128(x Uint128) Uint128 { return UBDFromDPD128(x) }

// NativeFromUBD128 converts in the DFP unit a finite x whose coefficient
// fits an int64, every one of 18 digits or fewer (dpdFromInt64Exp128): the
// software encoding divides the coefficient by 10^18 and looks its
// declets up, which on a z17 is three quarters of parsing a short value.
// The sign is set after, so that it is -0's too.
func NativeFromUBD128(x Uint128) Uint128 {
	if x.Hi>>60 != UBDSpecialTag && x.Hi&UBDCoeffMaskHi == 0 && x.Lo < 1<<63 {
		r := dpdFromInt64Exp128(int64(x.Lo), int(int64(x.Hi)>>UBDExpShift+Bias128))
		if x.Hi&UBDSignHi != 0 {
			r.Hi |= SignMask128Hi
		}
		return r
	}
	return DPDFromUBD128(x)
}
