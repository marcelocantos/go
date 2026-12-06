// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal

import "internal/bid"

// The non-computational operations of IEEE 754-2019 clause 5.7.2 that the
// functions above do not already give. decimal128 reads the predicates on
// its stored encoding: the UBD ones where it is stored as UBD, the DPD ones
// of internal/bid's dpd_class.go where it is stored as DPD (bid.NativeDPD,
// a constant, so each concrete function below is one of its two
// branches); decimal64 reads the BID predicates.

// IsFinite reports whether x is neither an infinity nor a NaN.
func IsFinite[D Decimal](x D) bool {
	if is64(x) {
		return bid.IsFinite64(BID64bits(decimal64(x)))
	}
	return isFinite128(decimal128(x))
}

func isFinite128(x decimal128) bool {
	if bid.NativeDPD {
		return bid.DPDIsFinite128(dpdWords(x))
	}
	return bid.UBDIsFinite128(ubdWords(x))
}

// IsZero reports whether x is a zero of either sign.
func IsZero[D Decimal](x D) bool {
	if is64(x) {
		return bid.IsZero64(BID64bits(decimal64(x)))
	}
	return isZero128(decimal128(x))
}

func isZero128(x decimal128) bool {
	if bid.NativeDPD {
		return bid.DPDIsZero128(dpdWords(x))
	}
	return bid.UBDIsZero128(ubdWords(x))
}

// IsSubnormal reports whether x is finite, non-zero and smaller in magnitude
// than the smallest normal value of its type.
func IsSubnormal[D Decimal](x D) bool {
	if is64(x) {
		return bid.IsSubnormal64(BID64bits(decimal64(x)))
	}
	return isSubnormal128(decimal128(x))
}

func isSubnormal128(x decimal128) bool {
	if bid.NativeDPD {
		return bid.DPDIsSubnormal128(dpdWords(x))
	}
	return bid.UBDIsSubnormal128(ubdWords(x))
}

// IsNormal reports whether x is finite, non-zero and not subnormal.
func IsNormal[D Decimal](x D) bool {
	if !is64(x) {
		return isNormal128(decimal128(x))
	}
	return IsFinite(x) && !IsZero(x) && !IsSubnormal(x)
}

func isNormal128(x decimal128) bool {
	if bid.NativeDPD {
		return bid.DPDIsNormal128(dpdWords(x))
	}
	return bid.UBDIsNormal128(ubdWords(x))
}

// IsSignaling reports whether x is a signaling NaN.
func IsSignaling[D Decimal](x D) bool {
	if is64(x) {
		return bid.IsSignaling64(BID64bits(decimal64(x)))
	}
	return isSignaling128(decimal128(x))
}

// IsCanonical reports whether x is stored in its canonical encoding.
func IsCanonical[D Decimal](x D) bool {
	if is64(x) {
		return bid.IsCanonical64(BID64bits(decimal64(x)))
	}
	// Every stored decimal128 is canonical: BID128frombits and
	// DPD128frombits store the canonical encoding of the value a
	// non-canonical one reads as, and every operation returns a canonical
	// result.
	return true
}

// Class returns the class of x, one of internal/bid's Class constants.
func Class[D Decimal](x D) int {
	if !is64(x) {
		return class128(decimal128(x))
	}
	neg := Signbit(x)
	switch {
	case bid.IsSignaling64(BID64bits(decimal64(x))):
		return bid.ClassSignalingNaN
	case IsNaN(x):
		return bid.ClassQuietNaN
	case IsInf(x, 0):
		return signedClass(neg, bid.ClassPositiveInfinity, bid.ClassNegativeInfinity)
	case IsZero(x):
		return signedClass(neg, bid.ClassPositiveZero, bid.ClassNegativeZero)
	case IsSubnormal(x):
		return signedClass(neg, bid.ClassPositiveSubnormal, bid.ClassNegativeSubnormal)
	}
	return signedClass(neg, bid.ClassPositiveNormal, bid.ClassNegativeNormal)
}

func signedClass(neg bool, pos, negClass int) int {
	if neg {
		return negClass
	}
	return pos
}

func class128(x decimal128) int {
	if bid.NativeDPD {
		return bid.DPDClass128(dpdWords(x))
	}
	return bid.UBDClass128(ubdWords(x))
}
