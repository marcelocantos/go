// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !s390x

package bid

// dpdParseZoned selects CONVERT FROM ZONED (CXZT) for DPDParse128's
// digits, on s390x only; elsewhere they are packed to BCD (DENBCDQ on
// ppc64le). See dpd_parse.go.
const dpdParseZoned = false
