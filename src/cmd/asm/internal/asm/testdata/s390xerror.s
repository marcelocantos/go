// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

TEXT errors(SB),$0
	AXTR	F2, F0, F4                    // ERROR "F2 is not the first register of a floating-point-register pair"
	ADTR	F2, F3, F6                    // no pair rule for long operands
	DXTRA	$9, F12, F10, F0              // ERROR "F10 is not the first register of a floating-point-register pair"
	ADTRA	$16, F3, F2, F1               // ERROR "immediate 16 not in range [0, 15]"
	CXTR	F1, F3                        // ERROR "F3 is not the first register of a floating-point-register pair"
	LTXTR	F6, F4                        // ERROR "F6 is not the first register of a floating-point-register pair"
	LXDTR	$0, F2, F4                    // the long source of LXDTR need not be a pair
	LXDTR	$0, F2, F6                    // ERROR "F6 is not the first register of a floating-point-register pair"
	LDXTR	$0, F14, F1                   // ERROR "F14 is not the first register of a floating-point-register pair"
	CUXTR	F4, R3                        // ERROR "R3 is not the even register of an even-odd register pair"
	CXSTR	R5, F4                        // ERROR "R5 is not the even register of an even-odd register pair"
	CSXTR	$0, F4, R7                    // ERROR "R7 is not the even register of an even-odd register pair"
	CXUTR	R2, F11                       // ERROR "F11 is not the first register of a floating-point-register pair"
	RRXTR	$8, R3, F7, F0                // ERROR "F7 is not the first register of a floating-point-register pair"
	CXGTR	R3, F3                        // ERROR "F3 is not the first register of a floating-point-register pair"
	TDCDT	F1, $4096                     // ERROR "immediate 4096 not in range [0, 4095]"
	CDZT	$0, $17, (R5), F1             // ERROR "length 17 not in range [1, 16]"
	CXZT	$0, $0, (R5), F4              // ERROR "length 0 not in range [1, 34]"
	CDPT	$0, $10, (R5), F1             // ERROR "length 10 not in range [1, 9]"
	CPXT	$0, $19, F4, (R5)             // ERROR "length 19 not in range [1, 18]"
	CZDT	$0, $16, F1, 4096(R5)         // ERROR "displacement 4096 not in range [0, 4095]"
	CZXT	$0, $4, F6, (R5)              // ERROR "F6 is not the first register of a floating-point-register pair"
	SRNMT	$8                            // ERROR "immediate 8 not in range [0, 7]"
	RET
