// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal

import "internal/bid"

// totalOrder of IEEE 754-2019 clause 5.10 and totalOrderMag of clause
// 5.7.2. Both widths order NaNs as clause 5.10 d) does: decimal128 through
// UBDTotalOrder128 on its UBD encoding, decimal64 through TotalOrder64.

// TotalOrder reports whether x precedes or is y in the total order.
func TotalOrder[D Decimal](x, y D) bool {
	if is64(x) {
		return bid.TotalOrder64(BID64bits(decimal64(x)), BID64bits(decimal64(y)))
	}
	return totalOrder128(decimal128(x), decimal128(y))
}

// The decimal128 total order: on DPD, DFP Compare Unordered, Test Exponent
// and Test Data Class (internal/bid's dpd_class.go), and on UBD, the UBD
// order.
func totalOrder128(x, y decimal128) bool {
	if bid.NativeDPD {
		return bid.DPDTotalOrder128(dpdWords(x), dpdWords(y))
	}
	return bid.UBDTotalOrder128(ubdWords(x), ubdWords(y))
}

func totalCompare128(x, y decimal128) int {
	if bid.NativeDPD {
		return bid.DPDTotalCompare128(dpdWords(x), dpdWords(y))
	}
	return bid.UBDTotalCompare128(ubdWords(x), ubdWords(y))
}

func totalOrderMag128(x, y decimal128) bool {
	if bid.NativeDPD {
		return bid.DPDTotalOrderMag128(dpdWords(x), dpdWords(y))
	}
	return bid.UBDTotalOrderMag128(ubdWords(x), ubdWords(y))
}

func totalCompareMag128(x, y decimal128) int {
	if bid.NativeDPD {
		return bid.DPDTotalCompareMag128(dpdWords(x), dpdWords(y))
	}
	return bid.UBDTotalCompareMag128(ubdWords(x), ubdWords(y))
}

// TotalCompare returns -1, 0 or +1 as x precedes, is, or follows y in the
// total order.
func TotalCompare[D Decimal](x, y D) int {
	if !is64(x) {
		return totalCompare128(decimal128(x), decimal128(y))
	}
	xy, yx := TotalOrder(x, y), TotalOrder(y, x)
	switch {
	case xy && yx:
		return 0
	case xy:
		return -1
	}
	return 1
}

// TotalOrderMag reports whether the magnitude of x precedes or is the
// magnitude of y in the total order: TotalOrder(Abs(x), Abs(y)).
func TotalOrderMag[D Decimal](x, y D) bool {
	if !is64(x) {
		return totalOrderMag128(decimal128(x), decimal128(y))
	}
	return TotalOrder(Abs(x), Abs(y))
}

// TotalCompareMag returns -1, 0 or +1 as the magnitude of x precedes, is, or
// follows the magnitude of y in the total order: TotalCompare(Abs(x), Abs(y)).
func TotalCompareMag[D Decimal](x, y D) int {
	if !is64(x) {
		return totalCompareMag128(decimal128(x), decimal128(y))
	}
	return TotalCompare(Abs(x), Abs(y))
}
