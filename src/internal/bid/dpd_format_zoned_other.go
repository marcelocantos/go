// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !s390x

package bid

// dpdFormatZoned selects CONVERT TO ZONED (CZXT) for formatting a
// coefficient, on s390x only; elsewhere the BCD of DFP Decode DPD To BCD
// is spread to ASCII digits in registers. See dpd_format_zoned_s390x.go.
const dpdFormatZoned = false
