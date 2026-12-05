// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid_test

// This file is a local, throwaway smoke check of the kernel and of the
// reference model against four published sets of decimal test vectors: the
// IBM decTest files (General Decimal Arithmetic test cases), the Intel
// Decimal Floating-Point Math Library's readtest.in, the decimal files of
// IBM Haifa's FPgen test suite for IEEE 754R, and Cairo University's
// decimal128 verification vectors. It is not part of the
// package's tests and nothing else depends on it: it is one self-contained
// file, run by the developer, and it is deleted before the CL series is cut
// (the ratchet that enforces this is target T1.6.2).
//
// # Where the vectors come from
//
// The vectors are not in the Go tree, in the go-decimal-proposal repository
// or in CI, and no tool copies, vendors or fetches them. They are read from
// directories on the developer's own machine named by environment
// variables:
//
//	BID_DECTEST_DIR     directory holding the *.decTest files
//	BID_INTEL_READTEST  directory holding readtest.in, or the file itself
//	BID_FPGEN_DIR       directory holding the *.fptest files
//	BID_CAIRO_DIR       directory holding the Cairo *.txt files
//
// With a variable unset the corresponding part of TestPublishedVectors
// skips, so this file does nothing in all.bash or in CI.
//
// # License of each set, and why the sets stay out of tree
//
// IBM decTest. Every *.decTest file begins with the notice "Copyright (c)
// IBM Corporation, 1981, 2008. All rights reserved." (the years vary by
// file). The header adds that the cases are experimental, offered as-is
// and may contain errors, and asks readers to send corrections to the
// author; it grants no license to copy, modify or redistribute the files.
// Source: the header comment (first twenty lines) of each file, as shipped
// in version 2.59 of the test cases, for example ddAdd.decTest. "All
// rights reserved" with no grant means the files cannot be committed to
// this repository, which must contain only material under the Go license
// or a compatible grant.
//
// Intel readtest.in. The Intel Decimal Floating-Point Math Library
// (IntelRDFPMathLib) ships the vectors as TESTS/readtest.in. Source: the
// release IntelRDFPMathLib20U2 (version 2.0 update 2), downloaded from
// https://netlib.org/misc/intel/IntelRDFPMathLib20U2.tar.gz, whose sha256
// is 93c0c78e0989df88f8540bf38d6743734804cef1e40706fd8fe5c6a03f79e173.
// The license is the file eula.txt at the top of that release, which
// begins
//
//	Copyright (c) 2018, Intel Corp.
//
//	All rights reserved.
//
//	Redistribution and use in source and binary forms, with or without modification,
//	are permitted provided that the following conditions are met:
//
// and lists three conditions: redistributions of source code retain the
// copyright notice, the list of conditions and the disclaimer;
// redistributions in binary form reproduce them in the documentation or
// other materials provided with the distribution; and the name of Intel
// Corporation and the names of its contributors may not be used to endorse
// or promote products derived from the software without specific prior
// written permission. A disclaimer of warranties and of liability follows.
// That is the three-clause BSD license. readtest.in itself carries no
// notice; the one in eula.txt covers the release. Even so permissive a
// license obliges the tree to carry Intel's notice with a copy of the
// file, and readtest.in is 127,118 lines (9.6 MB) of generated data, which
// is not wanted in the Go repository.
//
// IBM FPgen. The files are those of version 1.02 of the "Floating-Point
// Test Suite for IEEE 754R Standard" of IBM's Haifa Research Lab, in the
// archive test_suite.zip (sha256
// 381636a90a7ea0973a39e4d93fd63e510db09304a64311a75698a722fe41876f), which
// IBM offered for download after a registration form; the copy used is the
// one at publications/fptest in
// https://github.com/migueldecimal128/decimal128-resources, whose README.txt
// gives the Wayback Machine snapshots it was taken from. The second line of
// each decimal file is "Copyright of IBM Corp. 2007" (2005 for the binary
// files), and neither the files, the archive nor the download page grants a
// license, so the files cannot be committed here, for the reason that
// applies to decTest.
//
// Cairo University. The decimal128 verification vectors of Amr
// Sayed-Ahmed and Hossam A. H. Fahmy, from Fahmy's page
// http://eece.cu.edu.eg/~hfahmy/arith_debug/ (plain HTTP). That page says
// the files "are copyrighted to Amr Sayed-Ahmed and Hossam A. H. Fahmy",
// are "provided as is without any implied warranties", and that "the
// persons who download the files are free to use them for any purpose under
// their own responsibilities", and it asks: "We would appreciate if you
// reference our work and give us credit for it." The vectors and the
// coverage models they are named after are described in Amr A.-F. R.
// Sayed-Ahmed, "Verification of Decimal Floating-Point Operations", MSc
// thesis (supervisor Hossam A. H. Fahmy), Faculty of Engineering, Cairo
// University, 2011,
// http://www.eece.cu.edu.eg/~hfahmy/thesis/2011_06_vdfp.pdf. Use for any
// purpose covers redistribution, but the six decimal128 sets are 110 files
// of about 1 GB.
//
// So the four sets stay out of tree: decTest and FPgen because nothing
// licenses their redistribution, Cairo because of its size, and Intel
// readtest.in because its notice would have to travel with a very large
// generated file (the Cairo files are larger still). The runner reads them
// in place.
//
// # What runs
//
// decTest. The runner parses the directives precision, rounding,
// maxexponent, minexponent, clamp, extended (case-insensitively, as the
// files mix cases) and test lines "id op operand... -> result condition...",
// with quoted operands. Directives otherwise ignored: version and dectest
// (the runner scans the whole directory itself, so it does not follow
// includes). A vector runs only in a context that is decimal64
// (precision 16, maxexponent 384, minexponent -383) or decimal128 (34,
// 6144, -6143) with extended 1, because those are the contexts whose
// arithmetic is the kernel's. Clamp 1 is the kernel's exponent clamping; a
// clamp 0 vector differs from it only in how an exponent above the format's
// maximum is written and kept, so a clamp 0 vector runs unless an operand or
// the result names such an exponent. The dd* files are decDouble (decimal64)
// and the dq* files decQuad (decimal128); general-arithmetic files such as
// add.decTest contribute their precision 16 and 34 sections.
//
// Each vector is mapped to one kernel call (see decOps). Operands are
// converted with the reference model's codec, even when the target is the
// kernel, so that a kernel operation is not judged through a kernel Parse;
// only apply and toSci exercise the target's Parse and Append. A NaN
// operand or result keeps its sign, signaling bit and payload (see
// vectors_nan_test.go). Results are compared bit for bit, NaN payloads and
// signs included; the NaN results that diverge from the contract in a
// documented way are skipped with their reason.
//
// Conditions (the flags after the result) are not checked for arithmetic,
// because arithmetic returns no Status. For apply, which goes through
// Parse and does return one, Inexact, Overflow, Underflow and
// Conversion_syntax are checked; Rounded, Clamped, Subnormal and the other
// GDA conditions have no counterpart and are ignored.
//
// The operations squareroot, exp, ln, log10, power, logb, scaleb, nextplus,
// nextminus and nexttoward are not the kernel's: they run against
// math/decimal's Sqrt, Exp, Log, Log10, Pow, Logb, Ldexp and Nextafter
// (toward +Infinity, toward -Infinity and toward the second operand),
// which internal/decimal implements above the kernel (see the function
// elementary). Those round TiesToEven, so a vector in another
// rounding direction is skipped, and so is a scaleb whose count GDA rejects,
// since Ldexp takes an int. A nexttoward of two equal operands is skipped
// where it differs: Nextafter returns x, as math.Nextafter does, and GDA x
// with the sign of y.
//
// Skipped, with a reason counted per file: contexts other than the two
// formats, operations outside the kernel API (non-IEEE operations such as
// shift or rotate, and IEEE operations the API does not have),
// operands or results that cannot be represented or are outside the
// contract (hex encodings, Division impossible, NaN payloads in the
// character form), and rounding directions the contract does not have
// (half_down).
//
// Intel readtest.in. A line is
//
//	function rounding operand... result status [trailing field...]
//
// separated by white space, where "--" starts a comment (a whole-line
// comment or a remark such as "-- MinDen"). The function is bid32_,
// bid64_ or bid128_ and the operation, or binaryNN_to_bidNN, or bid_ and
// the name of a library function that is not an operation. A mixed-width
// function, such as bid128dd_add or bid64qq_sub, has letters d (decimal64)
// and q (decimal128) after the prefix, one for each operand, and the prefix
// gives the result's format. The rounding code is 0 TiesToEven, 1 toward
// negative, 2 toward positive, 3 toward zero, 4 nearest away. A decimal
// operand or result is a hex encoding in brackets (16 digits for
// decimal64, 32 digits or two groups of 16 separated by a comma for
// decimal128, in either case), or text that the harness converts to the
// operand's format first: a numeral ("0", "-0", "+8898.E5") or one of the
// words Inf, Infinity, NaN, QNaN and SNaN in any case, each with an
// optional sign. The runner reads text with the reference codec, rounding
// TiesToEven whatever the line's code, which is what the harness does
// (the code applies to the operation, not to reading its operands); only
// from_string hands its text to the target's Parse, in the line's rounding
// direction.
// A predicate's result is 0 or 1, an integer conversion's result a decimal
// integer, a conversion to binary a hex bit pattern in brackets (8 or 16
// digits; the operand of binaryNN_to_bidNN is one too, or text that the
// harness converts to binary first), and to_string's an Intel-style string
// such as "+55E+0" or "-Inf". The status is hex digits with an optional
// 0x: 0x01 invalid, 0x04 division by zero, 0x08 overflow, 0x10 underflow,
// 0x20 inexact (0x02 is a binary-operand flag the contract does not have).
// Trailing fields are "ulp=x" (how far the exact value is from the expected
// one, in units of its last place; the runner runs a vector with a zero
// ulp, which is exact, and for the correctly rounded functions of
// math/decimal one under half a unit, whose expected result is then the
// nearest), "underflow_before_only" (a remark on the status: the
// contract detects tininess before rounding) and "longintsize=n" (lrint
// and lround, which are skipped).
//
// The mapping, by Intel function:
//
//	add, sub, mul, div, fma         Add, Sub, Mul, Div, FMA in the line's
//	                                rounding direction
//	bid128dd_add, bid128dqd_fma ... the decimal64 operands widened (exact),
//	                                then the decimal128 operation: one rounding
//	rem, fmod                       Rem (IEEE remainder), Mod (truncated)
//	quantize                        Quantize
//	round_integral_{nearest_even,   RoundToIntegral in the rounding direction
//	  nearest_away,zero,positive,   named; _exact and nearbyint in the line's
//	  negative,exact}, nearbyint    rounding direction
//	negate, abs, copySign           Neg, Abs, CopySign
//	minnum, maxnum                  Min, Max, with the divergences of
//	                                minMaxDivergence
//	quiet_*, signaling_*            Equal, Less, LessEqual and Compare; the two
//	                                prefixes differ only in flags
//	sameQuantum, totalOrder,        SameQuantum, TotalOrder (totalOrderMag on
//	  totalOrderMag                 the absolute values)
//	quantum                         Quantum
//	quantexp                        the exponent of Quantum's result, for a
//	                                finite operand (Intel's INT_MIN for an
//	                                infinity or a NaN has no counterpart)
//	isCanonical, isFinite, isInf,   IsCanonical, IsFinite, IsInf, IsNaN,
//	  isNaN, isNormal, isSignaling, (finite, non-zero, not subnormal),
//	  isSigned, isSubnormal, isZero IsSignaling, Signbit, IsSubnormal, IsZero
//	class                           the class from the predicates
//	to_int{8,16,32,64}_*,           Int64From, with the rounding the suffix
//	  to_uint{8,16,32,64}_*,        names (int toward zero, rnint nearest
//	  llrint, llround               even, rninta nearest away, floor, ceil;
//	                                an x also expects inexact) and a range
//	                                check; Uint64From for the unsigned
//	from_{int,uint}{32,64}          Int64To, Uint64To; the status through Round
//	to_binary{32,64}                Float32From, Float64From
//	binary{32,64}_to_bid{64,128}    Float32To, Float64To
//	bid64_to_bid128, bid128_to_bid64 Widen, Narrow
//	to_string                       Unpack, written in Intel's notation
//	from_string                     Parse, with its Status
//	sqrt, exp, log, log10, pow      math/decimal's Sqrt, Exp, Log, Log10, Pow,
//	                                at rounding code 0 only: they round
//	                                TiesToEven
//	cbrt, exp10, exp2               Rootn(x, 3), Pow(10, x), Pow(2, x), likewise
//	scalbn, scalbln, ldexp          Ldexp, likewise
//	logb, ilogb                     Logb, Ilogb
//	nextup, nextdown                Nextafter(x, +Inf), Nextafter(x, -Inf)
//	nextafter, bid128_nexttoward    Nextafter(x, y)
//
// Status. A comparison of flags is made where the kernel returns a Status:
// from_string (Parse), the conversions to integers (Int64From and
// Uint64From), and the conversions from integers (Round). Every other
// operation returns no Status, so its vector passes on the result alone;
// those passes are counted under a note that says so. An integer
// conversion of a value out of range, a NaN or an infinity is expected to
// raise invalid and return the integer indefinite, where the contract
// saturates and reports Overflow, or reports Invalid and returns 0 for a
// NaN: the runner requires the kernel to report one of those and does not
// compare the value, and counts the pass under a note. A conversion whose
// name has no x raises no inexact. A few vectors print a uint32 result of
// 2^31 or more as the negative int32 with the same bits, and the runner
// reads both.
//
// Results are compared bit for bit, NaN payloads and signs included; the
// NaN divergences of vectors_nan_test.go are skipped with their reason.
// Min and Max, and
// legacy BID decimal128 TotalOrder on NaNs of one sign, are skipped where
// the vectors expect
// IEEE 754-2008's minNum and maxNum or its clause 5.10 order of NaNs and
// the target differs in the documented way and in no other. Each skip has a reason, counted. Not mapped, each with its own
// reason: the C99 functions and the transcendental functions math/decimal
// does not have, lrint, lround, fdim, frexp, modf, bid64_nexttoward (whose
// direction is a decimal128), minNumMag and maxNumMag, llquantexp, copy,
// the inf and nan constructors, the library's flag and rounding-attribute
// functions, DPD and strtod; the bid32 and binary80 and binary128 formats;
// a mixed-width function with a decimal64 result and a decimal128 operand,
// which would need one rounding from two operands of the wider format
// where the kernel would round twice; and the vectors recorded as
// erroneous in the file (the count is in the run's output, with the line
// number and the justification).
//
// FPgen. The syntax is the one in "Syntax of the Test Cases" (syntax.txt,
// linked from the suite's page ieeets.html; Wayback Machine snapshot of
// http://www.haifa.il.ibm.com/projects/verification/fpgen/syntax.txt from
// 2008, sha256
// 932ca564fe9e1cbf329c7e66399ddf8e29f90289249545ec4c54e03f06210cb7), which
// neither the archive nor the two papers next to it in that repository
// describe. Each *.fptest file begins with a title line and a copyright
// line, and every other non-blank line is a vector
//
//	operation rounding [traps] operand... -> result [flags]
//
// separated by white space. The operation is a format, b32 (binary32) or
// d64 and d128 (decimal64, decimal128), followed by the operation's symbol;
// the decimal files use + - * / only. The rounding code is =0 TiesToEven,
// =^ nearest away, 0 toward zero, > toward positive, < toward negative.
// traps is the set of enabled traps, written as letters: x inexact, u
// underflow, o overflow, z division by zero, i invalid; absent, every trap
// is disabled. An operand or result is <sign><coefficient>e<exponent>, the
// exponent being that of the coefficient's last digit (syntax.txt writes E,
// the files e), so that the spelling fixes the quantum; +inf and -inf (Inf
// in syntax.txt); Q, the quiet NaN, and S, the signaling NaN, with neither
// sign nor payload. A result of # means that no result was written, which
// happens when the invalid trap is enabled and taken. The flags are the
// exceptions the operation raises, in the trap letters, except that
// underflow has three, u, v and w, for the three definitions of underflow
// that IEEE 754-1985 allows (u tininess and extraordinary error, v
// tininess after rounding and inexact, w tininess before rounding and
// inexact). The decimal files of version 1.02 use u only, and the suite's
// page says that version generated tests "only for tininess detection
// before rounding and for loss of accuracy detection as an inexact result",
// the contract's definition.
//
// Each vector is the kernel's Add, Sub, Mul or Div in the line's rounding
// direction (the vectors of the binary files are skipped by format). A
// numeral is encoded exactly with the reference model's codec, at the
// exponent it is written with, and the result is compared bit for bit, so a
// wrong quantum fails (a numeral the format cannot hold, a coefficient of
// more than Precision digits or an exponent outside [MinExp, MaxExp], is
// skipped as not representable); Q and S are the positive quiet and
// signaling NaNs with a zero payload, and an expected Q passes on any quiet
// NaN (counted as "NaN modulo payload" when the bits differ). The contract
// has no traps (it delivers the default result of IEEE 754-2019 clause 7),
// so a vector that takes an overflow, underflow or invalid trap (one whose
// flags include an enabled trap) is skipped: those traps deliver the result
// scaled into the exponent range, or none. An enabled trap that the
// operation does not take changes nothing, and the vector runs. A vector
// that takes the inexact trap runs too, because IEEE 754-1985 clause 7.5
// delivers the default rounded result to that trap handler, and its flags
// are compared; its pass is counted under a note.
//
// Flags. Arithmetic returns no Status, so the flags are checked through the
// kernel's rounding routine: for finite operands and a non-zero divisor the
// runner computes the exact value of the operation (math/big), hands it
// to Round64 or Round128 in parts, at the operation's preferred exponent,
// and requires that the result be the one the operation returned (unless it
// is an exact zero, whose sign Round does not decide) and that the Status
// be the vector's x, o and u flags. A vector with a NaN or infinite operand
// or a zero divisor raises only invalid or division by zero, which no
// Status reports, so it passes on the result alone, under a note.
//
// Cairo. The files are those of the page's six decimal128 sets
// (2011_09_d128_add, 2011_10_d128_mul, 2011_09_d128_fma, 2011_04_d128_div,
// 2011_11_d128_div and 2011_04_d128_sqrt) and seven decimal64 sets
// (2010_07_d64_add, 2010_07_d64_mul, 2010_07_d64_fma, 2011_02_d64_fma,
// 2011_03_d64_div, 2011_10_d64_div and 2011_03_d64_sqrt), unpacked into one
// directory; each file is named after its set and a coverage model, as in
// 2011_04_d128_div_sticky.txt. They are in FPgen's syntax (the thesis's
// Appendix A), with no header and no traps field, and run as FPgen's
// vectors do, with three additions. The rounding code h> is nearest away,
// FPgen's =^. The operation *+ is the kernel's FMA, a·b + c, and *- is FMA
// with c negated (by the reference model, and not when c is a NaN, which
// the files write without a sign), a·b − c. The operation V is the square
// root, which is not the kernel's: it runs against math/decimal's Sqrt (see
// the function elementary), which rounds TiesToEven, so a square root
// in another rounding direction is skipped. Flags are checked through Round64
// and Round128 as for FPgen, with the exact value of a·b ± c at the smaller
// of the exponents of a·b and c, and that of a square root as its integer
// root to Precision+3 digits, or, for an exact root, at the floor of half
// the operand's exponent; the square root of a negative number raises only
// invalid and passes on its result. In 2011_09_d128_fma_type2.txt 6,325
// fused multiply-adds have a zero operand (c in 6,144 of them, a in 181)
// written with an exponent from 6112 to 6879, above the format's maximum of
// 6111. The thesis's inputs types model asks for a zero "with all possible
// exponents" and bounds exponents by qmax, which is 6111 for decimal128, so
// these look like an error in generating the vectors. Their operands are
// read as convertFromDecimalCharacter reads them (see fpgenDecimal): the
// nearest exponent in range, 6111. All of them then pass, so the expected
// results do not depend on the exponents beyond the range.
//
// The upstream files have three damaged lines (their md5 sums match the
// published ones, so the damage is in the source): two in
// 2011_09_d128_fma_type4.txt overwritten by a run of #, and one in
// 2011_04_d128_sqrt_type1.txt, a square root with no operand. Read
// unchanged, two of them are skipped as malformed and the third, which does
// not begin with an operation, is not a vector. Some decimal64 files have
// CRLF line endings, and 19 of their lines have lost their beginning (the
// operation, the rounding code and part of the first operand); they do not
// begin with an operation and are not vectors either. One decimal64 vector
// has a wrong expected result (2010_07_d64_fma_type3.txt:37946, a fused
// multiply-add whose result is off by a factor of about 10^15) and is
// skipped as erroneous; see fpgenErroneous.
//
// # Running it
//
//	BID_DECTEST_DIR=.../decimaltestdata go test -v -run PublishedVectors \
//	    internal/bid -bid.vectors=reference
//
// -bid.vectors selects the implementation under test: kernel (the
// default); reference (the math/big model, to validate the model against
// the published vectors); ubd (the kernel with its UBD entries for
// decimal128, see ubd_vectors_test.go); or operators, the path a program
// takes (see operators_vectors_test.go): BID64frombits or BID128frombits,
// Go's operators or math/decimal's FMA, then BID64bits or BID128bits. The
// operators round TiesToEven only, and on a UBD target they are compiled
// at a decimalinline setting, which the run reads from the test binary and
// puts in its output; run them at each setting with
//
//	go test -gcflags=all=-d=decimalinline=N -run PublishedVectors internal/bid -bid.vectors=operators
//
// for N of 1, 2 and 3. A kernel function that is not implemented counts as
// a skip, never as a failure. -bid.vecshow and -bid.vecall control how many
// failing vectors are printed per file and -bid.vecfiles selects decTest,
// FPgen and Cairo files by regular expression. BID_FPGEN_DIR may name the
// directory the whole archive was unpacked into; its binary files then
// contribute only skips.

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"internal/bid"
	idecimal "internal/decimal"
	"io"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const (
	envDecTestDir = "BID_DECTEST_DIR"
	envIntel      = "BID_INTEL_READTEST"
	envFPgen      = "BID_FPGEN_DIR"
	envCairo      = "BID_CAIRO_DIR"
)

var (
	vecTarget = flag.String("bid.vectors", "kernel", "implementation the published vectors run against: kernel, reference, ubd (the kernel with the UBD entries for decimal128), or operators (add, subtract, multiply, divide and FMA through Go's operators and math/decimal, at TiesToEven; built with GOEXPERIMENT=decimal)")
	vecShow   = flag.Int("bid.vecshow", 20, "print at most this many failing vectors per file")
	vecAll    = flag.Bool("bid.vecall", false, "print every failing vector")
	vecFiles  = flag.String("bid.vecfiles", "", "run only the decTest, FPgen and Cairo files whose names match this regular expression")
)

// vecRef is the reference model's codec, used to convert operands and
// expected results to bits and to render results.
var vecRef = reference{}

// vecOutcome is the result of one vector.
type vecOutcome struct {
	skip  string // non-empty: the vector was skipped, for this reason
	pass  bool
	loose bool   // passed by NaN tolerance
	note  string // non-empty: passed, but did not check this
	got   string
}

func vecSkip(reason string) vecOutcome { return vecOutcome{skip: reason} }

// vecTally counts the vectors of one file or of the whole run.
type vecTally struct {
	pass, fail, loose int
	skip              map[string]int
	note              map[string]int // passes by what they did not check
	failByOp          map[string]int
}

func newVecTally() *vecTally {
	return &vecTally{skip: map[string]int{}, note: map[string]int{}, failByOp: map[string]int{}}
}

func (t *vecTally) add(op string, o vecOutcome) {
	switch {
	case o.skip != "":
		t.skip[o.skip]++
	case o.pass:
		t.pass++
		if o.loose {
			t.loose++
		}
		if o.note != "" {
			t.note[o.note]++
		}
	default:
		t.fail++
		t.failByOp[op]++
	}
}

func (t *vecTally) merge(u *vecTally) {
	t.pass += u.pass
	t.fail += u.fail
	t.loose += u.loose
	for k, n := range u.skip {
		t.skip[k] += n
	}
	for k, n := range u.note {
		t.note[k] += n
	}
	for k, n := range u.failByOp {
		t.failByOp[k] += n
	}
}

func (t *vecTally) skipped() int {
	n := 0
	for _, c := range t.skip {
		n += c
	}
	return n
}

// summary renders the tally as one line plus an indented line of skip
// reasons.
func (t *vecTally) summary(name string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%-28s pass=%-6d fail=%-6d skip=%-6d", name, t.pass, t.fail, t.skipped())
	if t.loose != 0 {
		fmt.Fprintf(&sb, " (pass includes %d with NaN modulo payload)", t.loose)
	}
	reasons := make([]string, 0, len(t.skip))
	for r := range t.skip {
		reasons = append(reasons, r)
	}
	sort.Slice(reasons, func(i, j int) bool {
		if t.skip[reasons[i]] != t.skip[reasons[j]] {
			return t.skip[reasons[i]] > t.skip[reasons[j]]
		}
		return reasons[i] < reasons[j]
	})
	for _, r := range reasons {
		fmt.Fprintf(&sb, "\n    skip %-6d %s", t.skip[r], r)
	}
	notes := make([]string, 0, len(t.note))
	for r := range t.note {
		notes = append(notes, r)
	}
	sort.Slice(notes, func(i, j int) bool {
		if t.note[notes[i]] != t.note[notes[j]] {
			return t.note[notes[i]] > t.note[notes[j]]
		}
		return notes[i] < notes[j]
	})
	for _, r := range notes {
		fmt.Fprintf(&sb, "\n    note %-6d %s", t.note[r], r)
	}
	return sb.String()
}

// vecTargets are the implementations -bid.vectors names. A file built only
// with GOEXPERIMENT=decimal adds operators.
var vecTargets = map[string]impl{
	"kernel":    kernel{},
	"reference": reference{},
	"ubd":       ubdKernel{},
}

// vecTargetName is the target as the run's output names it: -bid.vectors,
// with what the target's describe adds, such as the operators' decimalinline
// setting.
var vecTargetName string

// vecDescriber is a target whose name alone does not say what ran.
// describe returns the full name, or an error when it cannot tell.
type vecDescriber interface {
	describe() (string, error)
}

// vecTargetImpl returns the target -bid.vectors names and sets
// vecTargetName.
func vecTargetImpl(t *testing.T) impl {
	if im, ok := vecTargets[*vecTarget]; ok {
		vecTargetName = *vecTarget
		if d, ok := im.(vecDescriber); ok {
			name, err := d.describe()
			if err != nil {
				t.Fatalf("-bid.vectors=%s: %v", *vecTarget, err)
			}
			vecTargetName = name
		}
		return im
	}
	names := make([]string, 0, len(vecTargets))
	for name := range vecTargets {
		names = append(names, name)
	}
	sort.Strings(names)
	t.Fatalf("-bid.vectors=%q: want one of %s", *vecTarget, strings.Join(names, ", "))
	return nil
}

// implSkip is a panic value with which a target declines an operation it
// cannot do as asked, such as the operators target in a rounding direction
// other than TiesToEven: try reports it as not implemented and
// implSkipReason gives its reason.
type implSkip string

func (s implSkip) Error() string { return string(s) }

// implSkipReason is the skip reason for an operation that try reports as
// not implemented, given try's error.
func implSkipReason(err error) string {
	if s, ok := err.(implSkip); ok {
		return string(s)
	}
	return "kernel: not implemented"
}

// TestPublishedVectors runs the published vectors named by the environment
// variables against -bid.vectors. It skips when no variable is set.
func TestPublishedVectors(t *testing.T) {
	dir, intel, fpgen, cairo := os.Getenv(envDecTestDir), os.Getenv(envIntel), os.Getenv(envFPgen), os.Getenv(envCairo)
	if dir == "" && intel == "" && fpgen == "" && cairo == "" {
		t.Skipf("published vectors not run: none of %s, %s, %s and %s is set", envDecTestDir, envIntel, envFPgen, envCairo)
	}
	im := vecTargetImpl(t)
	t.Logf("running published vectors against the %s", vecTargetName)
	total := newVecTally()
	if dir == "" {
		t.Logf("decTest vectors not run: %s is unset", envDecTestDir)
	} else {
		total.merge(runDecTestDir(t, im, dir))
	}
	if intel == "" {
		t.Logf("Intel vectors not run: %s is unset", envIntel)
	} else {
		total.merge(runIntelFile(t, im, intel))
	}
	if fpgen == "" {
		t.Logf("FPgen vectors not run: %s is unset", envFPgen)
	} else {
		total.merge(runFPgenDir(t, im, fpgen))
	}
	if cairo == "" {
		t.Logf("Cairo vectors not run: %s is unset", envCairo)
	} else {
		total.merge(runCairoDir(t, im, cairo))
	}
	t.Logf("TOTAL (%s)\n%s", vecTargetName, total.summary("all files"))
	if len(total.failByOp) != 0 {
		ops := make([]string, 0, len(total.failByOp))
		for op := range total.failByOp {
			ops = append(ops, op)
		}
		sort.Strings(ops)
		var sb strings.Builder
		sb.WriteString("failures by operation:")
		for _, op := range ops {
			fmt.Fprintf(&sb, " %s=%d", op, total.failByOp[op])
		}
		t.Log(sb.String())
	}
	if total.fail != 0 {
		t.Errorf("%d published vectors failed against the %s", total.fail, vecTargetName)
	}
}

// ---------------------------------------------------------------- decTest

type decContext struct {
	precision, maxExp, minExp int
	clamp, extended           int
	rounding                  string
}

// decVector is one test line with the context in force at that line.
type decVector struct {
	file   string
	line   int
	id, op string
	args   []string
	result string
	conds  []string
	ctx    decContext
}

type vecTok struct {
	s      string
	quoted bool
}

// vecTokens splits a decTest or readtest line into tokens. Single and
// double quotes delimit a token that may hold spaces and double a quote
// character to include it; "--" outside quotes starts a comment.
func vecTokens(line string) []vecTok {
	var toks []vecTok
	isSpace := func(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }
	for i := 0; i < len(line); {
		c := line[i]
		switch {
		case isSpace(c):
			i++
		case c == '-' && i+1 < len(line) && line[i+1] == '-':
			return toks
		case c == '\'' || c == '"':
			var sb strings.Builder
			i++
			for i < len(line) {
				if line[i] == c {
					if i+1 < len(line) && line[i+1] == c {
						sb.WriteByte(c)
						i += 2
						continue
					}
					break
				}
				sb.WriteByte(line[i])
				i++
			}
			i++ // the closing quote
			toks = append(toks, vecTok{sb.String(), true})
		default:
			j := i
			for j < len(line) && !isSpace(line[j]) {
				j++
			}
			toks = append(toks, vecTok{line[i:j], false})
			i = j
		}
	}
	return toks
}

// parseDecTest reads one decTest file and calls emit for every test line.
func parseDecTest(r io.Reader, file string, emit func(*decVector)) error {
	ctx := decContext{extended: 1}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for n := 1; sc.Scan(); n++ {
		toks := vecTokens(sc.Text())
		if len(toks) == 0 {
			continue
		}
		if first := toks[0]; !first.quoted && strings.Contains(first.s, ":") {
			key, val, _ := strings.Cut(first.s, ":")
			if val == "" && len(toks) > 1 {
				val = toks[1].s
			}
			vecDirective(&ctx, strings.ToLower(key), val)
			continue
		}
		v := &decVector{file: file, line: n, ctx: ctx}
		arrow := -1
		for i, tk := range toks {
			if !tk.quoted && tk.s == "->" {
				arrow = i
				break
			}
		}
		if arrow < 2 || arrow+1 >= len(toks) {
			v.id = toks[0].s
			v.op = "?malformed"
			emit(v)
			continue
		}
		v.id, v.op = toks[0].s, toks[1].s
		for _, tk := range toks[2:arrow] {
			v.args = append(v.args, tk.s)
		}
		v.result = toks[arrow+1].s
		for _, tk := range toks[arrow+2:] {
			v.conds = append(v.conds, strings.ToLower(tk.s))
		}
		emit(v)
	}
	return sc.Err()
}

func vecDirective(c *decContext, key, val string) {
	num := func(dst *int) {
		if n, err := strconv.Atoi(val); err == nil {
			*dst = n
		}
	}
	switch key {
	case "precision":
		num(&c.precision)
	case "maxexponent":
		num(&c.maxExp)
	case "minexponent":
		num(&c.minExp)
	case "clamp":
		num(&c.clamp)
	case "extended":
		num(&c.extended)
	case "rounding":
		c.rounding = strings.ToLower(val)
	}
}

func (v *decVector) hasCond(c string) bool {
	for _, x := range v.conds {
		if x == c {
			return true
		}
	}
	return false
}

func runDecTestDir(t *testing.T, im impl, dir string) *vecTally {
	files, err := filepath.Glob(filepath.Join(dir, "*.decTest"))
	if err != nil || len(files) == 0 {
		t.Fatalf("%s=%s: no *.decTest files", envDecTestDir, dir)
	}
	sort.Strings(files)
	var only *regexp.Regexp
	if *vecFiles != "" {
		only = regexp.MustCompile(*vecFiles)
	}
	total := newVecTally()
	for _, path := range files {
		name := filepath.Base(path)
		if only != nil && !only.MatchString(name) {
			continue
		}
		fh, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		tally := newVecTally()
		shown := 0
		err = parseDecTest(fh, name, func(v *decVector) {
			o := evalDec(im, v)
			tally.add(strings.ToLower(v.op), o)
			if o.skip == "" && !o.pass && (*vecAll || shown < *vecShow) {
				shown++
				t.Logf("FAIL %s:%d %s %s %s -> %s [%s p=%d] got %s", name, v.line, v.id, v.op,
					quoteArgs(v.args), v.result, v.ctx.rounding, v.ctx.precision, o.got)
			}
		})
		fh.Close()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if tally.pass+tally.fail+tally.skipped() == 0 {
			continue
		}
		t.Log(tally.summary(name))
		if tally.fail > shown {
			t.Logf("    %s: %d failing vectors not shown (-bid.vecshow, -bid.vecall)", name, tally.fail-shown)
		}
		total.merge(tally)
	}
	t.Logf("decTest total (%s)\n%s", vecTargetName, total.summary("decTest"))
	return total
}

func quoteArgs(args []string) string {
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = "'" + a + "'"
	}
	return strings.Join(q, " ")
}

// vecDirection maps a decTest rounding name to the kernel's rounding
// direction.
func vecDirection(name string) (bid.RoundingDirection, bool) {
	switch name {
	case "half_even":
		return bid.RoundTiesToEven, true
	case "half_up":
		return bid.RoundTiesToAway, true
	case "down":
		return bid.RoundTowardZero, true
	case "up":
		return bid.RoundAwayFromZero, true
	case "ceiling":
		return bid.RoundTowardPositive, true
	case "floor":
		return bid.RoundTowardNegative, true
	case "05up":
		return bid.Round05Up, true
	}
	return 0, false
}

// vecFormat picks the format of a context, or says why there is none.
func vecFormat(c *decContext) (*format, string) {
	switch {
	case c.precision != 16 && c.precision != 34:
		return nil, "context: precision not 16 or 34"
	case c.precision == 16 && (c.maxExp != 384 || c.minExp != -383),
		c.precision == 34 && (c.maxExp != 6144 || c.minExp != -6143):
		return nil, "context: exponent range is not the format's"
	case c.extended != 1:
		return nil, "context: extended 0"
	case c.precision == 16:
		return dec64, ""
	}
	return dec128, ""
}

var (
	vecNaNWord = regexp.MustCompile(`(?i)^[+-]?s?nan[0-9]*$`)
)

// vecNumeral matches a decimal numeral: sign, digits with an optional point,
// optional exponent part.
var vecNumeral = regexp.MustCompile(`^[+-]?[0-9]*(?:\.([0-9]*))?(?:[eE]([+-]?[0-9]+))?$`)

// vecOutOfRange reports whether a numeral's own exponent lies outside the
// format's [MinExp, MaxExp]. With clamp 0 the vectors keep such an exponent
// as written, where the contract clamps it, so a vector that mentions one
// is not comparable.
func vecOutOfRange(f *format, s string) bool {
	m := vecNumeral.FindStringSubmatch(s)
	if m == nil {
		return false // not a numeral: a special word, hex or '?'
	}
	e := 0
	if m[2] != "" {
		var err error
		if e, err = strconv.Atoi(m[2]); err != nil {
			return true
		}
	}
	e -= len(m[1])
	return e > f.maxExp || e < f.minExp
}

// vecClampReason is the skip reason for a vector of a clamp 0 context that
// mentions an exponent the format cannot hold, or "" if it can run. With
// clamp 1 every vector can.
func vecClampReason(f *format, v *decVector) string {
	if v.ctx.clamp == 1 {
		return ""
	}
	for _, s := range append(append([]string(nil), v.args...), v.result) {
		if vecOutOfRange(f, s) {
			return "context: clamp 0 and an exponent outside the format's"
		}
	}
	return ""
}

// vecOperand converts an operand with the reference model's codec. The
// operand must be exactly representable; the vectors outside that are
// skipped.
func vecOperand(f *format, s string) (bits, string) {
	switch {
	case strings.HasPrefix(s, "#"):
		return bits{}, "operand: hex encoding"
	case vecNaNWord.MatchString(s):
		if x, ok := vecNaN(f, s); ok {
			return x, ""
		}
		return bits{}, "operand: not representable in the format"
	}
	x, st := f.parse(s, bid.RoundTiesToEven)
	switch {
	case st&bid.Syntax != 0:
		return bits{}, "operand: outside the contract's numeral grammar"
	case st != bid.Exact:
		return bits{}, "operand: not representable in the format"
	}
	return x, ""
}

// decRes is the result of a mapped call: a decimal, or text for the
// operations that do not return one.
type decRes struct {
	x    bits
	text string
	skip string // non-empty: the call could not be made, for this reason
}

type decOp struct {
	n     int  // operands
	hasRD bool // takes the context's rounding direction
	text  bool // the result is text rather than a decimal
	run   func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes
}

func resBits(x bits) decRes { return decRes{x: x} }

func resCmp(c int, ok bool) decRes {
	if !ok {
		return decRes{text: "NaN"}
	}
	return decRes{text: strconv.Itoa(c)}
}

func resBool(b bool) decRes {
	if b {
		return decRes{text: "1"}
	}
	return decRes{text: "0"}
}

// totalCmp is comparetotal as -1, 0 or 1, derived from the totalOrder
// predicate.
func totalCmp(im impl, f *format, x, y bits) int {
	xy, yx := im.totalOrder(f, x, y), im.totalOrder(f, y, x)
	switch {
	case xy && yx:
		return 0
	case xy:
		return -1
	}
	return 1
}

// decOps maps a decTest operation to a kernel call. The GDA names are:
// remainder is the truncating remainder (Mod), remainderNear the IEEE
// remainder (Rem), tointegralx and tointegral round to an integral value.
var decOps = map[string]decOp{
	"add": {2, true, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.add(f, a[0], a[1], m))
	}},
	"subtract": {2, true, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.sub(f, a[0], a[1], m))
	}},
	"multiply": {2, true, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.mul(f, a[0], a[1], m))
	}},
	"divide": {2, true, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.div(f, a[0], a[1], m))
	}},
	"fma": {3, true, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.fma(f, a[0], a[1], a[2], m))
	}},
	"remainder": {2, false, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.mod(f, a[0], a[1]))
	}},
	"remaindernear": {2, false, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.rem(f, a[0], a[1]))
	}},
	"tointegralx": {1, true, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.roundToIntegral(f, a[0], m))
	}},
	"tointegral": {1, true, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.roundToIntegral(f, a[0], m))
	}},
	"quantize": {2, true, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.quantize(f, a[0], a[1], m))
	}},
	"reduce": {1, false, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes { return resBits(im.reduce(f, a[0])) }},
	"samequantum": {2, false, true, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBool(im.sameQuantum(f, a[0], a[1]))
	}},
	// class (IEEE 754-2019 clause 5.7.2), with GDA's names for the classes.
	"class": {1, false, true, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return decRes{text: decClassNames[implClass(im, f, a[0])]}
	}},
	"compare": {2, false, true, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resCmp(im.compare(f, a[0], a[1]))
	}},
	// comparesig differs from compare only in what it signals.
	"comparesig": {2, false, true, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resCmp(im.compare(f, a[0], a[1]))
	}},
	"comparetotal": {2, false, true, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resCmp(totalCmp(im, f, a[0], a[1]), true)
	}},
	"comparetotmag": {2, false, true, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resCmp(totalCmp(im, f, im.abs(f, a[0]), im.abs(f, a[1])), true)
	}},
	"max": {2, false, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.max(f, a[0], a[1]))
	}},
	"min": {2, false, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.min(f, a[0], a[1]))
	}},
	"abs":        {1, false, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes { return resBits(im.abs(f, a[0])) }},
	"copyabs":    {1, false, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes { return resBits(im.abs(f, a[0])) }},
	"copynegate": {1, false, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes { return resBits(im.neg(f, a[0])) }},
	// The functions of math/decimal that are not the kernel's (see
	// elementary). They round TiesToEven only.
	"squareroot": {1, true, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return elementary(im, m, func() bits { return elemUnary(f, "Sqrt", a[0]) })
	}},
	"exp": {1, true, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return elementary(im, m, func() bits { return elemUnary(f, "Exp", a[0]) })
	}},
	"ln": {1, true, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return elementary(im, m, func() bits { return elemUnary(f, "Log", a[0]) })
	}},
	"log10": {1, true, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return elementary(im, m, func() bits { return elemUnary(f, "Log10", a[0]) })
	}},
	"power": {2, true, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return elementary(im, m, func() bits { return elemPow(f, a[0], a[1]) })
	}},
	"logb": {1, false, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return elementary(im, m, func() bits { return elemUnary(f, "Logb", a[0]) })
	}},
	"nextplus": {1, false, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return elementary(im, m, func() bits { return elemNextafter(f, a[0], elemConst(f, "Infinity")) })
	}},
	"nextminus": {1, false, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return elementary(im, m, func() bits { return elemNextafter(f, a[0], elemConst(f, "-Infinity")) })
	}},
	"nexttoward": {2, false, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return elementary(im, m, func() bits { return elemNextafter(f, a[0], a[1]) })
	}},
	"scaleb": {2, true, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		// GDA takes the count as a decimal, which must be an integer
		// with exponent 0 and no more than 2 × (Emax + precision).
		// Ldexp takes an int, so only such a count can be passed.
		v := f.decode(a[1])
		if v.kind != finite || v.exp != 0 || !v.coeff.IsInt64() || v.coeff.Int64() > int64(2*(f.maxExp+2*f.prec-1)) {
			return decRes{skip: "contract: Ldexp takes an int count (GDA takes a decimal, and answers NaN for one that is not a small integer)"}
		}
		n := int(v.coeff.Int64())
		if v.neg {
			n = -n
		}
		return elementary(im, m, func() bits { return elemCount(f, "Ldexp", a[0], n) })
	}},
	"copysign": {2, false, false, func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.copySign(f, a[0], a[1]))
	}},
}

// vecOpReason names why an operation has no mapping.
func vecOpReason(op string) string {
	switch op {
	case "canonical", "copy",
		"minmag", "maxmag", "toeng", "plus", "minus":
		return "op: IEEE or identity operation outside the kernel API"
	case "?malformed":
		return "malformed line"
	case "divideint", "shift", "rotate", "and", "or", "xor", "invert",
		"trim", "rescale", "remainder_near":
		return "op: non-IEEE operation"
	}
	return "op: unknown operation"
}

// evalDec runs one decTest vector against im.
func evalDec(im impl, v *decVector) vecOutcome {
	f, why := vecFormat(&v.ctx)
	if why != "" {
		return vecSkip(why)
	}
	if why := vecClampReason(f, v); why != "" {
		return vecSkip(why)
	}
	op := strings.ToLower(v.op)
	if op == "apply" || op == "tosci" {
		return evalDecParse(im, f, v, op == "apply")
	}
	spec, ok := decOps[op]
	if !ok {
		return vecSkip(vecOpReason(op))
	}
	if len(v.args) != spec.n {
		return vecSkip("malformed line")
	}
	rd := bid.RoundTiesToEven
	if spec.hasRD {
		if rd, ok = vecDirection(v.ctx.rounding); !ok {
			return vecSkip("context: rounding direction outside the contract")
		}
	}
	if v.hasCond("division_impossible") {
		return vecSkip("contract: remainder Division impossible")
	}
	args := make([]bits, spec.n)
	for i, s := range v.args {
		var why string
		if args[i], why = vecOperand(f, s); why != "" {
			return vecSkip(why)
		}
		if (op == "comparetotal" || op == "comparetotmag") && strings.Contains(strings.ToLower(s), "snan") && !ubdTotal(im, f) {
			return vecSkip("contract: signaling NaN ordering")
		}
	}
	if v.result == "?" {
		return vecSkip("result: undefined (?)")
	}
	if strings.HasPrefix(v.result, "#") {
		return vecSkip("result: hex encoding")
	}
	wantNaN := vecNaNWord.MatchString(v.result)
	var want bits
	switch {
	case spec.text:
	case wantNaN:
		var ok bool
		if want, ok = vecNaN(f, v.result); !ok {
			return vecSkip("result: not representable in the format")
		}
	default:
		// An operand outside the exponent range is read as parse reads it
		// (a zero at the nearest exponent in range, IEEE 754-2019 clauses
		// 5.4.2 and 5.2), but an expected result is the vector's claim about
		// a result, and one written outside the range is an error in it.
		var st bid.Status
		if want, st = f.parse(v.result, bid.RoundTiesToEven); st != bid.Exact || vecOutOfRange(f, v.result) {
			return vecSkip("result: not representable in the format")
		}
	}

	var got decRes
	implemented, err := try(func() { got = spec.run(im, f, args, rd) })
	switch {
	case !implemented:
		return vecSkip(implSkipReason(err))
	case err != nil:
		return vecOutcome{got: err.Error()}
	case got.skip != "":
		return vecSkip(got.skip)
	}

	if spec.text {
		if wantNaN && op != "class" {
			// Only compare and comparesig answer NaN, which the kernel's
			// Compare reports as unordered without a NaN value. class
			// answers a class's name, which may be NaN or sNaN.
			return vecOutcome{pass: got.text == "NaN", got: got.text}.noted(noteUnorderedNaN)
		}
		out := vecOutcome{pass: got.text == v.result, got: got.text}
		switch {
		case out.pass:
		case ubdTotal(im, f):
		case op == "comparetotal":
			if why := totalOrderNaNDivergence(f, args[0], args[1], got.text); why != "" {
				return vecSkip(why)
			}
		case op == "comparetotmag":
			if why := totalOrderNaNDivergence(f, vecRef.abs(f, args[0]), vecRef.abs(f, args[1]), got.text); why != "" {
				return vecSkip(why)
			}
		}
		return out
	}
	gotText := fmt.Sprintf("%s (%016x%016x)", f.format(got.x), got.x.Hi, got.x.Lo)
	out := vecOutcome{pass: got.x == want, got: gotText}
	if !out.pass && (op == "min" || op == "max") {
		if why := minMaxDivergence(f, args[0], args[1], want, got.x); why != "" {
			return vecSkip(why)
		}
	}
	if !out.pass && op == "abs" {
		if why := gdaAbsDivergence(f, args[0], want, got.x); why != "" {
			return vecSkip(why)
		}
	}
	if !out.pass && op == "power" {
		if why := gdaPowerDivergence(f, args[0], args[1], want, got.x); why != "" {
			return vecSkip(why)
		}
	}
	if !out.pass && op == "nexttoward" {
		if c, ok := vecRef.compare(f, args[0], args[1]); ok && c == 0 && got.x == args[0] {
			return vecSkip(skipNextafterEqual)
		}
	}
	return out
}

// skipNextafterEqual names the one place where Nextafter, which follows
// math.Nextafter, and GDA's nexttoward differ.
const skipNextafterEqual = "contract: Nextafter(x, y) is x when x == y, as math.Nextafter is (GDA's nexttoward gives x with the sign of y)"

// The functions of math/decimal that internal/decimal implements above the
// kernel: the square root, the exponential and logarithms, the powers, and
// the scaling and neighbour operations. The kernel target runs them; the
// reference model has no counterpart.

// elementary runs fn, a call of one of those functions, for a vector whose
// rounding direction is m.
func elementary(im impl, m bid.RoundingDirection, fn func() bits) decRes {
	if _, ok := im.(reference); ok {
		return decRes{skip: "reference: the model has no elementary functions"}
	}
	if m != bid.RoundTiesToEven {
		return decRes{skip: "context: math/decimal's functions round TiesToEven only"}
	}
	return resBits(fn())
}

func elemUnary(f *format, op string, x bits) bits {
	if f.width == 64 {
		d := idecimal.BID64frombits(x.Lo)
		switch op {
		case "Sqrt":
			d = idecimal.Sqrt(d)
		case "Exp":
			d = idecimal.Exp(d)
		case "Log":
			d = idecimal.Log(d)
		case "Log10":
			d = idecimal.Log10(d)
		case "Logb":
			d = idecimal.Logb(d)
		default:
			panic(op)
		}
		return bits{Lo: idecimal.BID64bits(d)}
	}
	d := idecimal.BID128frombits(x.Hi, x.Lo)
	switch op {
	case "Sqrt":
		d = idecimal.Sqrt(d)
	case "Exp":
		d = idecimal.Exp(d)
	case "Log":
		d = idecimal.Log(d)
	case "Log10":
		d = idecimal.Log10(d)
	case "Logb":
		d = idecimal.Logb(d)
	default:
		panic(op)
	}
	hi, lo := idecimal.BID128bits(d)
	return bits{Hi: hi, Lo: lo}
}

func elemCount(f *format, op string, x bits, n int) bits {
	if f.width == 64 {
		d := idecimal.BID64frombits(x.Lo)
		switch op {
		case "Ldexp":
			d = idecimal.Ldexp(d, n)
		case "Rootn":
			d = idecimal.Rootn(d, n)
		default:
			panic(op)
		}
		return bits{Lo: idecimal.BID64bits(d)}
	}
	d := idecimal.BID128frombits(x.Hi, x.Lo)
	switch op {
	case "Ldexp":
		d = idecimal.Ldexp(d, n)
	case "Rootn":
		d = idecimal.Rootn(d, n)
	default:
		panic(op)
	}
	hi, lo := idecimal.BID128bits(d)
	return bits{Hi: hi, Lo: lo}
}

// elemNextafter is math/decimal's Nextafter, which is also IEEE 754-2019's
// nextUp and nextDown toward an infinity.
func elemNextafter(f *format, x, y bits) bits {
	if f.width == 64 {
		return bits{Lo: idecimal.BID64bits(idecimal.Nextafter(idecimal.BID64frombits(x.Lo), idecimal.BID64frombits(y.Lo)))}
	}
	hi, lo := idecimal.BID128bits(idecimal.Nextafter(idecimal.BID128frombits(x.Hi, x.Lo), idecimal.BID128frombits(y.Hi, y.Lo)))
	return bits{Hi: hi, Lo: lo}
}

// elemIlogb is math/decimal's Ilogb.
func elemIlogb(f *format, x bits) int {
	if f.width == 64 {
		return idecimal.Ilogb(idecimal.BID64frombits(x.Lo))
	}
	return idecimal.Ilogb(idecimal.BID128frombits(x.Hi, x.Lo))
}

func elemPow(f *format, x, y bits) bits {
	if f.width == 64 {
		return bits{Lo: idecimal.BID64bits(idecimal.Pow(idecimal.BID64frombits(x.Lo), idecimal.BID64frombits(y.Lo)))}
	}
	hi, lo := idecimal.BID128bits(idecimal.Pow(idecimal.BID128frombits(x.Hi, x.Lo), idecimal.BID128frombits(y.Hi, y.Lo)))
	return bits{Hi: hi, Lo: lo}
}

// elemConst returns the integer s in the format.
func elemConst(f *format, s string) bits {
	x, _ := f.parse(s, bid.RoundTiesToEven)
	return x
}

// gdaPowerDivergence reports whether a failed power vector is one of the
// places where GDA's power and IEEE 754-2019's pow are defined to differ,
// and names it.
func gdaPowerDivergence(f *format, x, y, want, got bits) string {
	vx, vy := f.decode(x), f.decode(y)
	zero := func(v value) bool { return v.kind == finite && v.coeff.Sign() == 0 }
	if zero(vx) && zero(vy) && f.decode(want).kind == notANumber && got == elemConst(f, "1") {
		return "contract: Pow(0, 0) is 1, as IEEE 754-2019's pow is (GDA's power answers NaN)"
	}
	return ""
}

// The differences of Min and Max from GDA and from IEEE 754-2008's minNum
// and maxNum, which the vectors test, named in the package documentation
// under "Minimum and maximum".
const (
	skipMinMaxNaN    = "contract: Min/Max return NaN if either operand is NaN (GDA returns the number)"
	skipMinMaxCohort = "contract: Min/Max order members of one cohort by totalOrder, smaller exponent first for positive values (754-2008's minNum and maxNum leave the choice open)"
	skipMinMaxZero   = "contract: Min/Max order -0 before +0, as IEEE 754-2019 minimum and maximum do (754-2008 minNum and maxNum leave the zero's sign open)"
)

// minMaxDivergence reports, for a Min or Max vector that failed, whether
// the failure is exactly one of the divergences the contract documents,
// and returns the name of the divergence, or "" when it is not. It is
// deliberately narrow, so that every other Min or Max failure still fails:
//
//   - NaN: exactly one operand is a NaN, the vector expects the other
//     operand (GDA returns the number) and the target returned a NaN (the
//     contract returns NaN if either operand is NaN).
//   - Cohort: both operands are finite, equal in value and sign (members
//     of one cohort with different exponents, or zeros of one sign), the
//     vector expects y (GDA picks by exponent) and the target returned x
//     (the contract returns x).
//   - Zero: the operands are zeros of opposite signs and the vector expects
//     one of them where the target returned the other (the contract puts -0
//     before +0, as IEEE 754-2019 clause 9.6 does; IEEE 754-2008 clause
//     5.3.1, minNum and maxNum, allows either result).
//
// The operand returned is canonicalized (see "Minimum and maximum"), so the
// expected value is compared with the canonical form of the operand. want
// and got are the expected and obtained encodings.
func minMaxDivergence(f *format, x, y, want, got bits) string {
	canon := func(b bits) bits { return f.encode(f.decode(b)) }
	a, b := f.decode(x), f.decode(y)
	switch {
	case (a.kind == notANumber) != (b.kind == notANumber):
		number := x
		if a.kind == notANumber {
			number = y
		}
		if want == canon(number) && got == f.encode(nanOf(a, b)) {
			return skipMinMaxNaN
		}
	case a.kind == finite && b.kind == finite && a.neg == b.neg && cmpValue(a, b) == 0:
		cx, cy := canon(x), canon(y)
		if cx != cy && (want == cy && got == cx || want == cx && got == cy) {
			return skipMinMaxCohort
		}
	case a.kind == finite && b.kind == finite && a.neg != b.neg && a.coeff.Sign() == 0 && b.coeff.Sign() == 0:
		if (want == canon(x) && got == canon(y)) || (want == canon(y) && got == canon(x)) {
			return skipMinMaxZero
		}
	}
	return ""
}

// TestMinMaxDivergence checks that minMaxDivergence excuses only the two
// documented divergences and nothing wider.
func TestMinMaxDivergence(t *testing.T) {
	d := func(s string) bits {
		x, st := dec64.parse(s, bid.RoundTiesToEven)
		if st != bid.Exact {
			t.Fatalf("parse %q: %v", s, st)
		}
		return x
	}
	qnan := dec64.encode(nan)
	cases := []struct {
		name          string
		x, y, want, g bits
		reason        string
	}{
		{"nan first, number expected", qnan, d("1"), d("1"), qnan, skipMinMaxNaN},
		{"nan second, number expected", d("7"), qnan, d("7"), qnan, skipMinMaxNaN},
		{"nan, wrong number expected", qnan, d("1"), d("2"), qnan, ""},
		{"nan, target returned the number", qnan, d("1"), d("1"), d("1"), ""},
		{"nan, target returned another number", qnan, d("1"), d("1"), d("2"), ""},
		{"cohort, y expected, x returned", d("1.0"), d("1"), d("1"), d("1.0"), skipMinMaxCohort},
		{"cohort of zeros", d("0E1"), d("0E2"), d("0E2"), d("0E1"), skipMinMaxCohort},
		{"cohort, target returned a third value", d("1.0"), d("1"), d("1"), d("1.00"), ""},
		{"cohort, target returned y", d("1.0"), d("1"), d("1"), d("1"), ""},
		{"cohort, x expected, y returned", d("1.0"), d("1"), d("1.0"), d("1"), skipMinMaxCohort},
		{"opposite zeros, the other zero expected", d("0"), d("-0"), d("0"), d("-0"), skipMinMaxZero},
		{"opposite zeros, a third value", d("0"), d("-0"), d("1"), d("-0"), ""},
		{"opposite zeros, the target returned a third value", d("0"), d("-0"), d("0"), d("0.0"), ""},
		{"unequal values", d("1"), d("2"), d("2"), d("1"), ""},
	}
	for _, c := range cases {
		if got := minMaxDivergence(dec64, c.x, c.y, c.want, c.g); got != c.reason {
			t.Errorf("%s: got %q, want %q", c.name, got, c.reason)
		}
	}
}

// evalDecParse runs apply (which rounds to the context) and toSci (which
// converts exactly) through the target's Parse and Append.
func evalDecParse(im impl, f *format, v *decVector, apply bool) vecOutcome {
	if len(v.args) != 1 {
		return vecSkip("malformed line")
	}
	s := v.args[0]
	rd, ok := vecDirection(v.ctx.rounding)
	switch {
	case strings.HasPrefix(s, "#"):
		return vecSkip("operand: hex encoding")
	case v.hasCond("invalid_operation"):
		return vecSkip("contract: signaling NaN reports no Invalid")
	case !ok:
		return vecSkip("context: rounding direction outside the contract")
	case v.result == "?" || strings.HasPrefix(v.result, "#"):
		return vecSkip("result: undefined or hex")
	}
	var x bits
	var st bid.Status
	var text string
	implemented, err := try(func() {
		x, st = im.parse(f, s, rd)
		text = im.appendTo(f, x)
	})
	switch {
	case !implemented:
		return vecSkip(implSkipReason(err))
	case err != nil:
		return vecOutcome{got: err.Error()}
	}
	if m := vecNaNText.FindStringSubmatch(s); m != nil && m[3] != "" && st == bid.Syntax && x == f.encode(nan) {
		return vecSkip(skipNaNPayloadSyntax)
	}
	if !apply && st&^bid.Syntax != 0 {
		return vecSkip("operand: toSci operand not representable")
	}
	want := v.result
	if why := textNaNDivergence(want, text); why != "" && st == bid.Exact {
		return vecSkip(why)
	}
	got := text
	pass := text == want
	if apply {
		var wantSt bid.Status
		for _, c := range v.conds {
			switch c {
			case "inexact":
				wantSt |= bid.Inexact
			case "overflow":
				wantSt |= bid.Inexact | bid.Overflow
			case "underflow":
				wantSt |= bid.Inexact | bid.Underflow
			case "conversion_syntax":
				wantSt |= bid.Syntax
			}
		}
		got = fmt.Sprintf("%s, %s", text, statusString(st))
		pass = pass && st == wantSt
		if !pass {
			got += fmt.Sprintf(" (want %s)", statusString(wantSt))
		}
	}
	return vecOutcome{pass: pass, got: got}
}

// ------------------------------------------------------------------ Intel

// The status flags of the Intel library (the BID_*_EXCEPTION bits). The
// denormal bit, 0x02, is a binary-operand flag that the contract does not
// have.
const (
	intelInvalid   = 0x01
	intelOverflow  = 0x08
	intelUnderflow = 0x10
	intelInexact   = 0x20
)

// The class codes of the Intel library's class function, which are the
// classes of IEEE 754-2019 clause 5.7.2 numbered from the signaling NaN.
const (
	intelClassSNaN = iota
	intelClassQNaN
	intelClassNegInf
	intelClassNegNormal
	intelClassNegSubnormal
	intelClassNegZero
	intelClassPosZero
	intelClassPosSubnormal
	intelClassPosNormal
	intelClassPosInf
)

// Notes on passes: what a passing vector did not check, counted by name.
const (
	noteNoStatus = "result matches; status flags not compared (the kernel operation returns no Status)"
	noteIntInv   = "result matches; the value of an out-of-range integer conversion not compared (Intel: the integer indefinite; contract: saturation)"
	noteSyntax   = "result matches; Syntax status not compared (Intel reports no flag for a malformed numeral)"
	noteString   = "result matches through the sign, coefficient and exponent (Intel's notation differs from Append's)"
)

// intelVector is one readtest.in line: the function name, the rounding code
// and every field after them (operands, expected result, expected status and
// optional trailing fields). The fields were split at white space; a "--"
// starts a comment.
type intelVector struct {
	line   int
	name   string
	round  string
	fields []string
}

// parseIntelLine parses one line of readtest.in. ok is false for blank lines
// and comment lines.
func parseIntelLine(text string, n int) (*intelVector, bool) {
	toks := vecTokens(text)
	if len(toks) == 0 {
		return nil, false
	}
	v := &intelVector{line: n, name: toks[0].s}
	if len(toks) > 1 {
		v.round = toks[1].s
		for _, tk := range toks[2:] {
			v.fields = append(v.fields, tk.s)
		}
	}
	return v, true
}

func intelDirection(code string) (bid.RoundingDirection, bool) {
	switch code {
	case "0":
		return bid.RoundTiesToEven, true
	case "1":
		return bid.RoundTowardNegative, true
	case "2":
		return bid.RoundTowardPositive, true
	case "3":
		return bid.RoundTowardZero, true
	case "4":
		return bid.RoundTiesToAway, true
	}
	return 0, false
}

// intelHex reads a bracketed hex encoding of the given width: exactly
// width/4 digits, or for 128 bits two groups of 16 digits separated by a
// comma. Digits may be of either case.
func intelHex(s string, width int) (bits, bool) {
	if len(s) < 2 || s[0] != '[' || s[len(s)-1] != ']' {
		return bits{}, false
	}
	s = s[1 : len(s)-1]
	if width == 128 {
		if hi, lo, ok := strings.Cut(s, ","); ok {
			s = hi + lo
			if len(hi) != 16 || len(lo) != 16 {
				return bits{}, false
			}
		}
	}
	if len(s) != width/4 {
		return bits{}, false
	}
	if width == 64 {
		lo, err := strconv.ParseUint(s, 16, 64)
		return bits{Lo: lo}, err == nil
	}
	hi, err1 := strconv.ParseUint(s[:16], 16, 64)
	lo, err2 := strconv.ParseUint(s[16:], 16, 64)
	return bits{Hi: hi, Lo: lo}, err1 == nil && err2 == nil
}

// intelSignalingNaN is the positive signaling NaN with a zero payload.
func intelSignalingNaN(f *format) bits {
	if f.width == 64 {
		return bits{Lo: 0x7e << 56}
	}
	return bits{Hi: 0x7e << 56}
}

// intelDecimal reads a decimal operand or expected result of format f. The
// readtest file writes one either as a bracketed hex encoding, or as text
// that the harness converts with the library's own string conversion,
// TiesToEven whatever the line's rounding code: a numeral, or one of the
// words Inf, Infinity, NaN, QNaN and SNaN in either case, each with an
// optional sign. The numeral is read with the reference model's codec. (A
// directed rounding here made the operand of a directed-rounding vector
// differ from the library's by one unit in the last place, and overflow
// where the library gets an infinity.)
func intelDecimal(f *format, tok string) (bits, string) {
	if strings.HasPrefix(tok, "[") {
		x, ok := intelHex(tok, f.width)
		switch {
		case ok:
			return x, ""
		case !strings.HasSuffix(tok, "]"):
			return bits{}, "malformed line: hex literal with no closing bracket"
		}
		return bits{}, "malformed line: hex literal is not of the operand's width"
	}
	body := strings.TrimLeft(tok, "+-")
	neg := strings.HasPrefix(tok, "-")
	if len(tok)-len(body) > 1 {
		return bits{}, "operand: text outside the contract's numeral grammar"
	}
	var x bits
	switch strings.ToLower(body) {
	case "nan", "qnan":
		x = f.encode(nan)
	case "snan":
		x = intelSignalingNaN(f)
	case "inf", "infinity":
		x = f.encode(value{kind: infinite})
	default:
		var st bid.Status
		if x, st = f.parse(tok, bid.RoundTiesToEven); st&bid.Syntax != 0 {
			return bits{}, "operand: text outside the contract's numeral grammar"
		}
		return x, ""
	}
	if neg {
		x = vecRef.neg(f, x)
	}
	return x, ""
}

// intelFlags renders a Status as the Intel flags it corresponds to. Syntax
// has no flag.
func intelFlags(st bid.Status) uint64 {
	var m uint64
	if st&bid.Invalid != 0 {
		m |= intelInvalid
	}
	if st&bid.Overflow != 0 {
		m |= intelOverflow
	}
	if st&bid.Underflow != 0 {
		m |= intelUnderflow
	}
	if st&bid.Inexact != 0 {
		m |= intelInexact
	}
	return m
}

// intelSkipOps are the functions of the file that have no counterpart in
// the kernel API, each with the reason that is counted.
var intelSkipOps = map[string]string{
	"atan2":  "op: atan2 (not in the contract)",
	"lrint":  "op: lrint (depends on the C long size; the 64-bit form is llrint)",
	"lround": "op: lround (depends on the C long size; the 64-bit form is llround)",

	"acos": "op: transcendental function (not in the contract)", "acosh": "op: transcendental function (not in the contract)",
	"asin": "op: transcendental function (not in the contract)", "asinh": "op: transcendental function (not in the contract)",
	"atan": "op: transcendental function (not in the contract)", "atanh": "op: transcendental function (not in the contract)",
	"cos": "op: transcendental function (not in the contract)", "cosh": "op: transcendental function (not in the contract)",
	"sin": "op: transcendental function (not in the contract)", "sinh": "op: transcendental function (not in the contract)",
	"tan": "op: transcendental function (not in the contract)", "tanh": "op: transcendental function (not in the contract)",

	"expm1": "op: transcendental function (not in the contract)",
	"log2":  "op: transcendental function (not in the contract)",
	"log1p": "op: transcendental function (not in the contract)",

	"hypot": "op: transcendental function (not in the contract)", "erf": "op: transcendental function (not in the contract)",
	"erfc": "op: transcendental function (not in the contract)", "lgamma": "op: transcendental function (not in the contract)",
	"tgamma": "op: transcendental function (not in the contract)",

	"fdim":  "op: fdim (not in the contract)",
	"frexp": "op: frexp (not in the contract)",
	"modf":  "op: modf (not in the contract)",

	"minnum_mag": "op: minNumMag, maxNumMag (not in the contract)",
	"maxnum_mag": "op: minNumMag, maxNumMag (not in the contract)",
	"llquantexp": "op: llquantexp, radix (inspection of the format, not in the contract)",
	"radix":      "op: llquantexp, radix (inspection of the format, not in the contract)",
	"copy":       "op: copy (the identity; the kernel has no function for it)",
	"inf":        "op: inf and nan constructors (no kernel counterpart)",
	"nan":        "op: inf and nan constructors (no kernel counterpart)",
}

var (
	intelName     = regexp.MustCompile(`^bid(32|64|128)([dq]*)_(\w+)$`)
	intelBinary   = regexp.MustCompile(`^binary(32|64|80|128)_to_bid(32|64|128)$`)
	intelToInt    = regexp.MustCompile(`^to_(u?)int(8|16|32|64)_(x?)(int|rnint|rninta|floor|ceil)$`)
	intelFromInt  = regexp.MustCompile(`^from_(u?)int(32|64)$`)
	intelToBinary = regexp.MustCompile(`^to_binary(32|64|80|128)$`)
)

// intelIntDirections maps the rounding part of a conversion to integer's
// name to the kernel's rounding direction.
var intelIntDirections = map[string]bid.RoundingDirection{
	"int":    bid.RoundTowardZero,
	"rnint":  bid.RoundTiesToEven,
	"rninta": bid.RoundTiesToAway,
	"floor":  bid.RoundTowardNegative,
	"ceil":   bid.RoundTowardPositive,
}

// intelPredicates are the comparison predicates of clause 5.11, named as the
// file names them after "quiet_" and "signaling_". The two prefixes differ
// only in the flags they raise.
var intelPredicates = map[string]func(im impl, f *format, x, y bits) bool{
	"equal":             func(im impl, f *format, x, y bits) bool { return im.equal(f, x, y) },
	"not_equal":         func(im impl, f *format, x, y bits) bool { return !im.equal(f, x, y) },
	"greater":           func(im impl, f *format, x, y bits) bool { return im.less(f, y, x) },
	"greater_equal":     func(im impl, f *format, x, y bits) bool { return im.lessEqual(f, y, x) },
	"greater_unordered": func(im impl, f *format, x, y bits) bool { return !im.lessEqual(f, x, y) },
	"less":              func(im impl, f *format, x, y bits) bool { return im.less(f, x, y) },
	"less_equal":        func(im impl, f *format, x, y bits) bool { return im.lessEqual(f, x, y) },
	"less_unordered":    func(im impl, f *format, x, y bits) bool { return !im.lessEqual(f, y, x) },
	"not_greater":       func(im impl, f *format, x, y bits) bool { return !im.less(f, y, x) },
	"not_less":          func(im impl, f *format, x, y bits) bool { return !im.less(f, x, y) },
	"ordered": func(im impl, f *format, x, y bits) bool {
		_, ok := im.compare(f, x, y)
		return ok
	},
	"unordered": func(im impl, f *format, x, y bits) bool {
		_, ok := im.compare(f, x, y)
		return !ok
	},
}

// intelClassOps are the one-operand predicates of the file.
var intelClassOps = map[string]func(im impl, f *format, x bits) bool{
	"isCanonical": func(im impl, f *format, x bits) bool { return im.isCanonical(f, x) },
	"isFinite":    func(im impl, f *format, x bits) bool { return im.isFinite(f, x) },
	"isInf":       func(im impl, f *format, x bits) bool { return im.isInf(f, x) },
	"isNaN":       func(im impl, f *format, x bits) bool { return im.isNaN(f, x) },
	"isSignaling": func(im impl, f *format, x bits) bool { return im.isSignaling(f, x) },
	"isSigned":    func(im impl, f *format, x bits) bool { return im.signbit(f, x) },
	"isSubnormal": func(im impl, f *format, x bits) bool { return im.isSubnormal(f, x) },
	"isZero":      func(im impl, f *format, x bits) bool { return im.isZero(f, x) },
	"isNormal": func(im impl, f *format, x bits) bool {
		return im.isFinite(f, x) && !im.isZero(f, x) && !im.isSubnormal(f, x)
	},
}

// intelClass is the class function of the file for x.
func intelClass(im impl, f *format, x bits) int {
	neg := im.signbit(f, x)
	pick := func(pos, negative int) int {
		if neg {
			return negative
		}
		return pos
	}
	switch {
	case im.isSignaling(f, x):
		return intelClassSNaN
	case im.isNaN(f, x):
		return intelClassQNaN
	case im.isInf(f, x):
		return pick(intelClassPosInf, intelClassNegInf)
	case im.isZero(f, x):
		return pick(intelClassPosZero, intelClassNegZero)
	case im.isSubnormal(f, x):
		return pick(intelClassPosSubnormal, intelClassNegSubnormal)
	}
	return pick(intelClassPosNormal, intelClassNegNormal)
}

// implClass is the class of x: UBDClass128 on the UBD pattern for the ubd
// target's decimal128, otherwise intelClass, from im's predicates.
func implClass(im impl, f *format, x bits) int {
	if _, ok := im.(ubdKernel); ok && !w64(f) {
		return bid.UBDClass128(ubdWord(x))
	}
	return intelClass(im, f, x)
}

// decClassNames are GDA's names for the classes, in intelClass's order.
var decClassNames = [...]string{
	intelClassSNaN:         "sNaN",
	intelClassQNaN:         "NaN",
	intelClassNegInf:       "-Infinity",
	intelClassNegNormal:    "-Normal",
	intelClassNegSubnormal: "-Subnormal",
	intelClassNegZero:      "-Zero",
	intelClassPosZero:      "+Zero",
	intelClassPosSubnormal: "+Subnormal",
	intelClassPosNormal:    "+Normal",
	intelClassPosInf:       "+Infinity",
}

// intelCall is one vector in the course of being evaluated.
type intelCall struct {
	im   impl
	v    *intelVector
	op   string    // the function name after the format prefix
	f    *format   // the format of the result (the prefix of the name)
	args []*format // the format of each operand: f unless the name has d and q letters
	rd   bid.RoundingDirection
	// rounded says that the function is correctly rounded, so that a
	// vector whose expected result is within half a unit of the exact
	// one can be run (see split).
	rounded bool
}

// split divides the fields of the vector into n operands, the expected
// result, the expected status flags and the trailing fields, and checks the
// trailing fields. A non-empty skip is the reason the vector cannot run.
func (c *intelCall) split(n int) (ops []string, res string, want uint64, skip string) {
	fields := c.v.fields
	if len(fields) < n+2 {
		return nil, "", 0, "malformed line: fewer fields than the function takes"
	}
	st, err := strconv.ParseUint(strings.TrimPrefix(fields[n+1], "0x"), 16, 16)
	if err != nil {
		return nil, "", 0, "malformed line: the status field is not hexadecimal"
	}
	for _, e := range fields[n+2:] {
		switch {
		case strings.HasPrefix(e, "ulp="):
			if u, err := strconv.ParseFloat(e[len("ulp="):], 64); err != nil {
				return nil, "", 0, "field: unreadable ulp column"
			} else if c.rounded {
				// The column is how far the exact value is from the
				// expected one, in units of its last place. Under half
				// a unit the expected result is the correctly rounded
				// one, which is what the function must return.
				if u >= 0.5 || u <= -0.5 {
					return nil, "", 0, "field: ulp column of half a unit or more (the expected result is not the nearest)"
				}
			} else if u != 0 {
				return nil, "", 0, "field: non-zero ulp column (the expected result is an approximation)"
			}
		case e == "underflow_before_only":
			// A note on the status flags: tininess is judged before
			// rounding, as the contract does.
		case e == "undefrlow_before_only":
			return nil, "", 0, fmt.Sprintf("erroneous vector readtest.in:%d (%s): the trailing field is a misspelling of underflow_before_only", c.v.line, c.v.name)
		default:
			return nil, "", 0, "field: unrecognized trailing field"
		}
	}
	return fields[:n], fields[n], st, ""
}

// operands reads the operands in their own formats and widens them to the
// result's format. A decimal128 operand of a decimal64 result would need a
// second rounding in the kernel, so the vector is skipped.
func (c *intelCall) operands(ops []string) ([]bits, string) {
	out := make([]bits, len(ops))
	for i, tok := range ops {
		x, why := intelDecimal(c.args[i], tok)
		if why != "" {
			return nil, why
		}
		switch {
		case c.args[i] == c.f:
		case c.args[i] == dec64 && c.f == dec128:
			x = c.im.widen(x)
		default:
			return nil, "kernel: mixed-width form with a decimal64 result needs one rounding from decimal128 operands (the kernel would round twice)"
		}
		out[i] = x
	}
	return out, ""
}

// run calls fn, turning a kernel that is not implemented into a skip and a
// panic into a failure. ok is false when o is the outcome to return.
func intelRun(fn func()) (o vecOutcome, ok bool) {
	implemented, err := try(fn)
	switch {
	case !implemented:
		return vecSkip(implSkipReason(err)), false
	case err != nil:
		return vecOutcome{got: err.Error()}, false
	}
	return vecOutcome{}, true
}

// noted marks a passing outcome with what it did not check.
func (o vecOutcome) noted(note string) vecOutcome {
	if o.pass {
		o.note = note
	}
	return o
}

// evalIntel runs one readtest.in vector against im.
func evalIntel(im impl, v *intelVector) vecOutcome {
	if v.round == "" {
		return vecSkip("malformed line: no rounding code")
	}
	if m := intelBinary.FindStringSubmatch(v.name); m != nil {
		return evalIntelFromBinary(im, v, m[1], m[2])
	}
	switch {
	case strings.HasPrefix(v.name, "bid_"):
		return vecSkip("op: library state, rounding attribute, flag, DPD or strtod function (not a decimal operation)")
	case v.name == "str64":
		return vecSkip("op: str64 (a string round trip of the C library)")
	}
	m := intelName.FindStringSubmatch(v.name)
	if m == nil {
		return vecSkip("op: unknown function")
	}
	width, letters, op := m[1], m[2], m[3]
	switch {
	case width == "32":
		return vecSkip("format: bid32 (not decimal64 or decimal128)")
	case intelToBinary.MatchString(op) && (strings.HasSuffix(op, "80") || strings.HasSuffix(op, "128")):
		return vecSkip("format: binary" + strings.TrimPrefix(op, "to_binary") + " (not a binary format of the contract)")
	case op == "to_bid32":
		return vecSkip("format: bid32 (not decimal64 or decimal128)")
	}
	if why, ok := intelSkipOps[op]; ok {
		return vecSkip(why)
	}
	rd, ok := intelDirection(v.round)
	if !ok {
		return vecSkip("context: rounding code unknown")
	}
	c := &intelCall{im: im, v: v, op: op, f: dec64, rd: rd}
	if width == "128" {
		c.f = dec128
	}
	for _, l := range letters {
		if l == 'd' {
			c.args = append(c.args, dec64)
		} else {
			c.args = append(c.args, dec128)
		}
	}
	arity := map[string]int{"add": 2, "sub": 2, "mul": 2, "div": 2, "fma": 3}[op]
	switch {
	case letters != "" && (arity == 0 || len(letters) != arity):
		return vecSkip("op: mixed-width form not mapped")
	case letters == "":
		for range 3 {
			c.args = append(c.args, c.f)
		}
	}
	return c.eval()
}

// eval dispatches on the function name.
func (c *intelCall) eval() vecOutcome {
	im, f, rd := c.im, c.f, c.rd
	op := c.op
	switch op {
	case "add":
		return c.arith(2, func(a []bits) bits { return im.add(f, a[0], a[1], rd) })
	case "sub":
		return c.arith(2, func(a []bits) bits { return im.sub(f, a[0], a[1], rd) })
	case "mul":
		return c.arith(2, func(a []bits) bits { return im.mul(f, a[0], a[1], rd) })
	case "div":
		return c.arith(2, func(a []bits) bits { return im.div(f, a[0], a[1], rd) })
	case "fma":
		return c.arith(3, func(a []bits) bits { return im.fma(f, a[0], a[1], a[2], rd) })
	case "rem":
		return c.arith(2, func(a []bits) bits { return im.rem(f, a[0], a[1]) })
	case "fmod":
		return c.arith(2, func(a []bits) bits { return im.mod(f, a[0], a[1]) })
	case "quantize":
		return c.arith(2, func(a []bits) bits { return im.quantize(f, a[0], a[1], rd) })
	case "negate":
		return c.arith(1, func(a []bits) bits { return im.neg(f, a[0]) })
	case "abs":
		return c.arith(1, func(a []bits) bits { return im.abs(f, a[0]) })
	case "copySign":
		return c.arith(2, func(a []bits) bits { return im.copySign(f, a[0], a[1]) })
	case "round_integral_exact", "nearbyint":
		return c.arith(1, func(a []bits) bits { return im.roundToIntegral(f, a[0], rd) })
	case "round_integral_nearest_even":
		return c.arith(1, func(a []bits) bits { return im.roundToIntegral(f, a[0], bid.RoundTiesToEven) })
	case "round_integral_nearest_away":
		return c.arith(1, func(a []bits) bits { return im.roundToIntegral(f, a[0], bid.RoundTiesToAway) })
	case "round_integral_zero":
		return c.arith(1, func(a []bits) bits { return im.roundToIntegral(f, a[0], bid.RoundTowardZero) })
	case "round_integral_positive":
		return c.arith(1, func(a []bits) bits { return im.roundToIntegral(f, a[0], bid.RoundTowardPositive) })
	case "round_integral_negative":
		return c.arith(1, func(a []bits) bits { return im.roundToIntegral(f, a[0], bid.RoundTowardNegative) })
	case "minnum":
		return c.minMax(false)
	case "maxnum":
		return c.minMax(true)
	case "sameQuantum":
		return c.predicate(2, func(a []bits) bool { return im.sameQuantum(f, a[0], a[1]) })
	case "quantum":
		return c.arith(1, func(a []bits) bits { return im.quantum(f, a[0]) })
	case "quantexp":
		return c.quantexp()
	case "totalOrder":
		return c.totalOrder(false)
	case "totalOrderMag":
		return c.totalOrder(true)
	case "class":
		return c.class()
	case "to_bid128", "to_bid64":
		return c.convertWidth()
	case "to_string":
		return c.toString()
	case "from_string":
		return c.fromString()
	case "sqrt":
		return c.elementary(1, true, func(a []bits) bits { return elemUnary(f, "Sqrt", a[0]) })
	case "exp":
		return c.elementary(1, true, func(a []bits) bits { return elemUnary(f, "Exp", a[0]) })
	case "log":
		return c.elementary(1, true, func(a []bits) bits { return elemUnary(f, "Log", a[0]) })
	case "log10":
		return c.elementary(1, true, func(a []bits) bits { return elemUnary(f, "Log10", a[0]) })
	case "pow":
		return c.elementary(2, true, func(a []bits) bits { return elemPow(f, a[0], a[1]) })
	case "cbrt":
		return c.elementary(1, true, func(a []bits) bits { return elemCount(f, "Rootn", a[0], 3) })
	case "exp10":
		return c.elementary(1, true, func(a []bits) bits { return elemPow(f, elemConst(f, "10"), a[0]) })
	case "exp2":
		return c.elementary(1, true, func(a []bits) bits { return elemPow(f, elemConst(f, "2"), a[0]) })
	case "logb":
		return c.elementary(1, false, func(a []bits) bits { return elemUnary(f, "Logb", a[0]) })
	case "nextup":
		return c.elementary(1, false, func(a []bits) bits { return elemNextafter(f, a[0], elemConst(f, "Infinity")) })
	case "nextdown":
		return c.elementary(1, false, func(a []bits) bits { return elemNextafter(f, a[0], elemConst(f, "-Infinity")) })
	case "nextafter", "nexttoward":
		if op == "nexttoward" && f.width == 64 {
			return vecSkip("op: bid64_nexttoward takes a decimal128 direction (a mixed-width call Nextafter does not have)")
		}
		var x, y bits
		out := c.elementary(2, false, func(a []bits) bits {
			x, y = a[0], a[1]
			return elemNextafter(f, a[0], a[1])
		})
		if cmp, ok := im.compare(f, x, y); !out.pass && out.skip == "" && ok && cmp == 0 {
			return vecSkip("contract: Nextafter(x, y) is x when x == y, as math.Nextafter is (Intel's nextafter, as C's, gives y)")
		}
		return out
	case "ilogb":
		return c.ilogb()
	case "scalbn", "scalbln", "ldexp":
		return c.scale()
	case "llrint":
		return c.toInt(false, 64, true, rd)
	case "llround":
		return c.toInt(false, 64, false, bid.RoundTiesToAway)
	}
	if fn, ok := intelClassOps[op]; ok {
		return c.predicate(1, func(a []bits) bool { return fn(im, f, a[0]) })
	}
	for _, prefix := range []string{"quiet_", "signaling_"} {
		if rest, ok := strings.CutPrefix(op, prefix); ok {
			if fn, ok := intelPredicates[rest]; ok {
				return c.predicate(2, func(a []bits) bool { return fn(im, f, a[0], a[1]) })
			}
		}
	}
	if m := intelToInt.FindStringSubmatch(op); m != nil {
		n, _ := strconv.Atoi(m[2])
		return c.toInt(m[1] == "u", n, m[3] == "x", intelIntDirections[m[4]])
	}
	if m := intelFromInt.FindStringSubmatch(op); m != nil {
		n, _ := strconv.Atoi(m[2])
		return c.fromInt(m[1] == "u", n)
	}
	if m := intelToBinary.FindStringSubmatch(op); m != nil {
		return c.toBinary(m[1])
	}
	return vecSkip("op: not mapped to the kernel API")
}

// arith runs a function of n decimal operands with a decimal result.
func (c *intelCall) arith(n int, fn func(a []bits) bits) vecOutcome {
	ops, res, status, skip := c.split(n)
	if skip != "" {
		return vecSkip(skip)
	}
	a, why := c.operands(ops)
	if why != "" {
		return vecSkip(why)
	}
	want, why := intelDecimal(c.f, res)
	if why != "" {
		return vecSkip(why)
	}
	var got bits
	if o, ok := intelRun(func() { got = fn(a) }); !ok {
		return o
	}
	out := intelCompare(c.f, got, want)
	if !out.pass {
		if why := nanChoiceDivergence(c.f, a, want, got) + nanScaleDivergence(c.f, nil, bits{}, want, got); why != "" {
			return vecSkip(why)
		}
	}
	if !out.pass && c.rounded {
		if why := c.elementaryDivergence(res, status, want, got); why != "" {
			return vecSkip(why)
		}
	}
	return out.noted(noteNoStatus)
}

// elementaryDivergence reports, for a vector of one of math/decimal's
// functions that failed, whether the failure is one of three ways in
// which Intel's library and the functions are known to differ, and names
// it. Each is narrow, so that any other failure still fails:
//
//   - Intel's cbrt returns a zero operand as it is. Rootn gives an exact
//     result the exponent IEEE 754-2019 prefers, floor(Q(x)/n), a zero
//     included.
//   - Intel's pow returns 0E+0 and inexact for a power too small for the
//     format. A value that rounds to zero is the zero of least exponent.
//   - A few pow vectors give the expected result as a decimal numeral of
//     fewer digits than the format holds, not as an encoding: the
//     numeral is an approximation, or the exact value at another quantum.
func (c *intelCall) elementaryDivergence(res string, status uint64, want, got bits) string {
	f := c.f
	vw, vg := f.decode(want), f.decode(got)
	zeros := vw.kind == finite && vg.kind == finite && vw.coeff.Sign() == 0 && vg.coeff.Sign() == 0 && vw.neg == vg.neg && vw.exp != vg.exp
	switch {
	case c.op == "cbrt" && zeros:
		return "contract: Rootn of a zero has the exponent floor(Q(x)/n) (Intel's cbrt returns the zero it was given)"
	case c.op == "pow" && zeros && status&0x20 != 0 && vw.exp == 0 && vg.exp == f.minExp:
		return "contract: a power that rounds to zero is the zero of least exponent (Intel's pow returns 0E+0)"
	case c.op == "pow" && !strings.HasPrefix(res, "["):
		return "result: pow's expected result written as a short numeral (an approximation, or another quantum)"
	}
	return ""
}

// elementary runs one of math/decimal's functions above the kernel (see
// the function elementary). hasRD says that the result depends on the
// rounding direction, which those functions do not take: they round to nearest
// even.
func (c *intelCall) elementary(n int, hasRD bool, fn func(a []bits) bits) vecOutcome {
	if _, ok := c.im.(reference); ok {
		return vecSkip("reference: the model has no elementary functions")
	}
	if hasRD && c.rd != bid.RoundTiesToEven {
		return vecSkip("rounding direction: math/decimal's functions round TiesToEven only")
	}
	c.rounded = true
	return c.arith(n, fn)
}

// scale runs scalbn, scalbln and ldexp, which are Ldexp with the count as
// a C integer.
func (c *intelCall) scale() vecOutcome {
	if _, ok := c.im.(reference); ok {
		return vecSkip("reference: the model has no elementary functions")
	}
	if c.rd != bid.RoundTiesToEven {
		return vecSkip("rounding direction: math/decimal's functions round TiesToEven only")
	}
	ops, res, _, skip := c.split(2)
	if skip != "" {
		return vecSkip(skip)
	}
	x, why := intelDecimal(c.args[0], ops[0])
	if why != "" {
		return vecSkip(why)
	}
	n, err := strconv.ParseInt(ops[1], 10, 64)
	if err != nil {
		return vecSkip("operand: count is not a decimal integer")
	}
	want, why := intelDecimal(c.f, res)
	if why != "" {
		return vecSkip(why)
	}
	var got bits
	if o, ok := intelRun(func() { got = elemCount(c.f, "Ldexp", x, int(n)) }); !ok {
		return o
	}
	return intelCompare(c.f, got, want).noted(noteNoStatus)
}

// ilogb runs ilogb, which is Ilogb with a C int result. Intel's ilogb of a
// NaN is INT_MIN; Ilogb's is math.Ilogb's, MaxInt32.
func (c *intelCall) ilogb() vecOutcome {
	if _, ok := c.im.(reference); ok {
		return vecSkip("reference: the model has no elementary functions")
	}
	ops, res, _, skip := c.split(1)
	if skip != "" {
		return vecSkip(skip)
	}
	a, why := c.operands(ops)
	if why != "" {
		return vecSkip(why)
	}
	want, err := strconv.ParseInt(res, 10, 64)
	if err != nil {
		w, err := strconv.ParseUint(strings.Trim(res, "[]"), 16, 32)
		if err != nil || !strings.HasPrefix(res, "[") {
			return vecSkip("malformed line: ilogb's result is not an integer")
		}
		want = int64(int32(uint32(w)))
	}
	if kind, _, _, _ := c.im.unpack(c.f, a[0]); kind == bid.KindNaN && want == -1<<31 {
		return vecSkip("contract: Ilogb(NaN) is MaxInt32, as math.Ilogb's is (Intel: INT_MIN)")
	}
	var got int
	if o, ok := intelRun(func() { got = elemIlogb(c.f, a[0]) }); !ok {
		return o
	}
	return vecOutcome{pass: int64(got) == want, got: strconv.Itoa(got)}.noted(noteNoStatus)
}

// minMax runs minnum and maxnum, which differ from the contract's Min and
// Max on a NaN operand and on a cohort (see minMaxDivergence).
func (c *intelCall) minMax(max bool) vecOutcome {
	ops, res, _, skip := c.split(2)
	if skip != "" {
		return vecSkip(skip)
	}
	a, why := c.operands(ops)
	if why != "" {
		return vecSkip(why)
	}
	want, why := intelDecimal(c.f, res)
	if why != "" {
		return vecSkip(why)
	}
	var got bits
	if o, ok := intelRun(func() {
		if max {
			got = c.im.max(c.f, a[0], a[1])
		} else {
			got = c.im.min(c.f, a[0], a[1])
		}
	}); !ok {
		return o
	}
	out := intelCompare(c.f, got, want)
	if !out.pass {
		if why := minMaxDivergence(c.f, a[0], a[1], want, got) + nanChoiceDivergence(c.f, a, want, got); why != "" {
			return vecSkip(why)
		}
	}
	return out.noted(noteNoStatus)
}

// predicate runs a function of n operands with a 0 or 1 result.
func (c *intelCall) predicate(n int, fn func(a []bits) bool) vecOutcome {
	ops, res, _, skip := c.split(n)
	if skip != "" {
		return vecSkip(skip)
	}
	a, why := c.operands(ops)
	if why != "" {
		return vecSkip(why)
	}
	if res != "0" && res != "1" {
		return vecSkip("malformed line: a predicate's result is not 0 or 1")
	}
	var got bool
	if o, ok := intelRun(func() { got = fn(a) }); !ok {
		return o
	}
	gotText := "0"
	if got {
		gotText = "1"
	}
	return vecOutcome{pass: gotText == res, got: gotText}.noted(noteNoStatus)
}

// quantexp runs quantexp, the exponent of a finite operand as an integer,
// as the exponent of Quantum's result, which is 1 × 10^Q(x) (IEEE 754-2019
// clause 5.3.2). For an infinity or a NaN Intel returns INT_MIN and raises
// invalid, where the contract's Quantum returns +Infinity or a NaN and has
// no integer form, so those vectors are skipped.
func (c *intelCall) quantexp() vecOutcome {
	ops, res, _, skip := c.split(1)
	if skip != "" {
		return vecSkip(skip)
	}
	a, why := c.operands(ops)
	if why != "" {
		return vecSkip(why)
	}
	want, err := strconv.Atoi(res)
	if err != nil {
		return vecSkip("malformed line: quantexp's result is not an integer")
	}
	if !c.im.isFinite(c.f, a[0]) {
		return vecSkip("contract: quantexp of an infinity or NaN (Intel: INT_MIN and invalid; Quantum returns +Infinity or a NaN, not an integer)")
	}
	var q bits
	if o, ok := intelRun(func() { q = c.im.quantum(c.f, a[0]) }); !ok {
		return o
	}
	kind, neg, coeff, exp := c.im.unpack(c.f, q)
	got := strconv.Itoa(exp)
	if kind != bid.KindFinite || neg || coeff != (bid.Uint128{Lo: 1}) {
		got = "Quantum result " + display(c.f, q) + " is not 1E" + got
	}
	return vecOutcome{pass: got == strconv.Itoa(want), got: got}.noted(noteNoStatus)
}

// totalOrder runs totalOrder and totalOrderMag. decimal64 and UBD decimal128
// order NaNs by kind and payload. Legacy BID decimal128 orders NaNs of one
// sign equally; its disagreement with published vectors is recorded.
func (c *intelCall) totalOrder(mag bool) vecOutcome {
	ops, res, _, skip := c.split(2)
	if skip != "" {
		return vecSkip(skip)
	}
	a, why := c.operands(ops)
	if why != "" {
		return vecSkip(why)
	}
	if res != "0" && res != "1" {
		return vecSkip("malformed line: a predicate's result is not 0 or 1")
	}
	if mag {
		a[0], a[1] = c.im.abs(c.f, a[0]), c.im.abs(c.f, a[1])
	}
	var got bool
	if o, ok := intelRun(func() { got = c.im.totalOrder(c.f, a[0], a[1]) }); !ok {
		return o
	}
	gotText := "0"
	if got {
		gotText = "1"
	}
	out := vecOutcome{pass: gotText == res, got: gotText}
	if !out.pass && c.f.width == 128 && !ubdTotal(c.im, c.f) && vecRef.isNaN(c.f, a[0]) && vecRef.isNaN(c.f, a[1]) &&
		vecRef.signbit(c.f, a[0]) == vecRef.signbit(c.f, a[1]) {
		return vecSkip("contract: decimal128 BID TotalOrder ignores the signaling bit and payload of NaNs of one sign")
	}
	return out.noted(noteNoStatus)
}

// class runs class, whose result is a class code.
func (c *intelCall) class() vecOutcome {
	ops, res, _, skip := c.split(1)
	if skip != "" {
		return vecSkip(skip)
	}
	a, why := c.operands(ops)
	if why != "" {
		return vecSkip(why)
	}
	var got int
	if o, ok := intelRun(func() { got = implClass(c.im, c.f, a[0]) }); !ok {
		return o
	}
	return vecOutcome{pass: strconv.Itoa(got) == res, got: strconv.Itoa(got)}.noted(noteNoStatus)
}

// convertWidth runs bid64_to_bid128 (Widen) and bid128_to_bid64 (Narrow in
// the line's rounding direction). The name's prefix is the operand's format.
func (c *intelCall) convertWidth() vecOutcome {
	to := dec128
	if c.op == "to_bid64" {
		to = dec64
	}
	if to == c.f {
		return vecSkip("op: not mapped to the kernel API")
	}
	ops, res, _, skip := c.split(1)
	if skip != "" {
		return vecSkip(skip)
	}
	x, why := intelDecimal(c.f, ops[0])
	if why != "" {
		return vecSkip(why)
	}
	want, why := intelDecimal(to, res)
	if why != "" {
		return vecSkip(why)
	}
	var got bits
	if o, ok := intelRun(func() {
		if to == dec128 {
			got = c.im.widen(x)
		} else {
			got = c.im.narrow(x, c.rd)
		}
	}); !ok {
		return o
	}
	out := intelCompare(to, got, want)
	if !out.pass {
		if why := nanScaleDivergence(to, c.f, x, want, got); why != "" {
			return vecSkip(why)
		}
	}
	return out.noted(noteNoStatus)
}

// toInt runs the conversions to an integer of the given width, signedness
// and rounding. A conversion whose name has an x raises inexact; the others
// do not, so their inexact flag is not expected.
func (c *intelCall) toInt(unsigned bool, n int, inexact bool, rd bid.RoundingDirection) vecOutcome {
	ops, res, want, skip := c.split(1)
	if skip != "" {
		return vecSkip(skip)
	}
	x, why := intelDecimal(c.f, ops[0])
	if why != "" {
		return vecSkip(why)
	}
	var (
		sv  int64
		uv  uint64
		st  bid.Status
		out bool // the rounded value is outside the integer type
	)
	if o, ok := intelRun(func() {
		if unsigned {
			uv, st = c.im.uint64From(c.f, x, rd)
			out = st&(bid.Invalid|bid.Overflow) != 0 || n < 64 && uv>>n != 0
		} else {
			sv, st = c.im.int64From(c.f, x, rd)
			out = st&(bid.Invalid|bid.Overflow) != 0 || n < 64 && (sv < -1<<(n-1) || sv > 1<<(n-1)-1)
		}
	}); !ok {
		return o
	}
	gotText := fmt.Sprintf("%d %s", sv, statusString(st))
	if unsigned {
		gotText = fmt.Sprintf("%d %s", uv, statusString(st))
	}
	if out || want&intelInvalid != 0 {
		// Intel returns the integer indefinite for every operand out of
		// range; the contract saturates, or returns 0 for a NaN. The value
		// is not comparable, so only the report is.
		return vecOutcome{pass: out && want&intelInvalid != 0, got: gotText}.noted(noteIntInv)
	}
	if want&^intelInexact != 0 {
		return vecOutcome{got: gotText + " (Intel status has other flags)"}
	}
	var same bool
	if unsigned {
		w, err := strconv.ParseUint(res, 10, 64)
		if i, err2 := strconv.ParseInt(res, 10, 64); err != nil && err2 == nil && n < 64 && i >= -1<<(n-1) {
			// Some vectors print a result of 2^(n-1) or more as the
			// negative integer with the same n bits.
			w, err = uint64(i)&(1<<n-1), nil
		}
		if err != nil {
			return vecSkip("malformed line: the integer result is unreadable")
		}
		same = w == uv
	} else {
		w, err := strconv.ParseInt(res, 10, 64)
		if err != nil {
			return vecSkip("malformed line: the integer result is unreadable")
		}
		same = w == sv
	}
	wantInexact := want&intelInexact != 0
	gotInexact := st&bid.Inexact != 0
	if !inexact && wantInexact {
		return vecOutcome{got: gotText + " (Intel raised inexact for a conversion without x)"}
	}
	return vecOutcome{pass: same && (!inexact || wantInexact == gotInexact), got: gotText}
}

// fromInt runs the conversions from an integer type to decimal; the status
// is compared through Round, which reports one.
func (c *intelCall) fromInt(unsigned bool, n int) vecOutcome {
	ops, res, want, skip := c.split(1)
	if skip != "" {
		return vecSkip(skip)
	}
	var (
		neg bool
		mag uint64
	)
	if unsigned {
		u, err := strconv.ParseUint(ops[0], 10, n)
		if err != nil {
			return vecSkip("malformed line: the integer operand is unreadable or out of its type")
		}
		mag = u
	} else {
		i, err := strconv.ParseInt(ops[0], 10, n)
		if err != nil {
			return vecSkip("malformed line: the integer operand is unreadable or out of its type")
		}
		neg = i < 0
		mag = uint64(i)
		if neg {
			mag = -mag
		}
	}
	wantBits, why := intelDecimal(c.f, res)
	if why != "" {
		return vecSkip(why)
	}
	var (
		got bits
		st  bid.Status
	)
	if o, ok := intelRun(func() {
		switch {
		case unsigned:
			got = c.im.uint64To(c.f, mag, c.rd)
		default:
			i := int64(mag)
			if neg {
				i = -int64(mag)
			}
			got = c.im.int64To(c.f, i, c.rd)
		}
		_, st = c.im.round(c.f, neg, bid.Uint128{Lo: mag}, 0, false, c.rd)
	}); !ok {
		return o
	}
	out := intelCompare(c.f, got, wantBits)
	if out.pass && intelFlags(st) != want {
		return vecOutcome{got: out.got + " " + statusString(st)}
	}
	return out
}

// toBinary runs the conversions to binary32 and binary64.
func (c *intelCall) toBinary(width string) vecOutcome {
	ops, res, _, skip := c.split(1)
	if skip != "" {
		return vecSkip(skip)
	}
	x, why := intelDecimal(c.f, ops[0])
	if why != "" {
		return vecSkip(why)
	}
	n := 64
	if width == "32" {
		n = 32
	}
	want, ok := intelBinaryBits(res, n)
	if !ok {
		return vecSkip("malformed line: the binary result is not a hex literal of its width")
	}
	var got uint64
	if o, ok := intelRun(func() {
		if n == 32 {
			got = uint64(math.Float32bits(c.im.float32From(c.f, x, c.rd)))
		} else {
			got = math.Float64bits(c.im.float64From(c.f, x, c.rd))
		}
	}); !ok {
		return o
	}
	out := intelCompareBinary(n, got, want)
	if !out.pass {
		if why := binaryNaNDivergence(n, want, got); why != "" {
			return vecSkip(why)
		}
	}
	return out.noted(noteNoStatus)
}

// intelBinaryBits reads a bracketed hex literal of a binary format of n bits.
func intelBinaryBits(s string, n int) (uint64, bool) {
	if len(s) != n/4+2 || s[0] != '[' || s[len(s)-1] != ']' {
		return 0, false
	}
	b, err := strconv.ParseUint(s[1:len(s)-1], 16, 64)
	return b, err == nil
}

// intelCompareBinary compares binary bit patterns exactly, NaNs included.
func intelCompareBinary(n int, got, want uint64) vecOutcome {
	return vecOutcome{pass: got == want, got: fmt.Sprintf("%0*x", n/4, got)}
}

// evalIntelFromBinary runs binary32_to_bid64 and its relatives. The
// operand is the bit pattern of the binary value.
func evalIntelFromBinary(im impl, v *intelVector, from, to string) vecOutcome {
	switch {
	case from == "80" || from == "128":
		return vecSkip("format: binary" + from + " (not a binary format of the contract)")
	case to == "32":
		return vecSkip("format: bid32 (not decimal64 or decimal128)")
	}
	rd, ok := intelDirection(v.round)
	if !ok {
		return vecSkip("context: rounding code unknown")
	}
	f := dec64
	if to == "128" {
		f = dec128
	}
	c := &intelCall{im: im, v: v, op: v.name, f: f, rd: rd}
	ops, res, _, skip := c.split(1)
	if skip != "" {
		return vecSkip(skip)
	}
	n := 64
	if from == "32" {
		n = 32
	}
	// The operand is the bit pattern, or text that the harness converts to
	// the binary format first, TiesToEven.
	var x float64
	if strings.HasPrefix(ops[0], "[") {
		b, ok := intelBinaryBits(ops[0], n)
		if !ok {
			return vecSkip("malformed line: the binary operand is not a hex literal of its width")
		}
		x = math.Float64frombits(b)
		if n == 32 {
			x = float64(math.Float32frombits(uint32(b)))
		}
	} else {
		var err error
		if x, err = strconv.ParseFloat(ops[0], n); err != nil && !errors.Is(err, strconv.ErrRange) {
			return vecSkip("operand: text outside the contract's numeral grammar")
		}
	}
	want, why := intelDecimal(f, res)
	if why != "" {
		return vecSkip(why)
	}
	var got bits
	if o, ok := intelRun(func() {
		if n == 32 {
			got = im.float32To(f, float32(x), rd)
		} else {
			got = im.float64To(f, x, rd)
		}
	}); !ok {
		return o
	}
	out := intelCompare(f, got, want)
	if !out.pass {
		if why := canonicalNaNDivergence(f, want, got, skipNaNBinary); why != "" {
			return vecSkip(why)
		}
	}
	return out.noted(noteNoStatus)
}

// toString runs to_string. Intel writes a sign, the coefficient, E and a
// signed exponent ("+55E+0"), "+Inf", "+NaN" and "+SNaN", where the
// contract's Append writes the GDA form, so the check is on the operand's
// sign, coefficient and exponent.
func (c *intelCall) toString() vecOutcome {
	ops, res, _, skip := c.split(1)
	if skip != "" {
		return vecSkip(skip)
	}
	x, why := intelDecimal(c.f, ops[0])
	if why != "" {
		return vecSkip(why)
	}
	var got string
	if o, ok := intelRun(func() {
		sign := "+"
		if c.im.signbit(c.f, x) {
			sign = "-"
		}
		switch {
		case c.im.isSignaling(c.f, x):
			got = sign + "SNaN"
		case c.im.isNaN(c.f, x):
			got = sign + "NaN"
		case c.im.isInf(c.f, x):
			got = sign + "Inf"
		default:
			_, _, coeff, exp := c.im.unpack(c.f, x)
			got = fmt.Sprintf("%s%sE%+d", sign, fromUint128(coeff), exp)
		}
	}); !ok {
		return o
	}
	return vecOutcome{pass: got == res, got: got}.noted(noteString)
}

// fromString runs from_string through the target's Parse in the line's
// rounding direction. Intel reports nothing for a malformed numeral, which
// the contract reports as Syntax, and returns NaN for it; bid128 also
// accepts a numeral with a trailing letter E, which bid64 and the contract
// refuse.
func (c *intelCall) fromString() vecOutcome {
	ops, res, want, skip := c.split(1)
	if skip != "" {
		return vecSkip(skip)
	}
	if c.f == dec128 && ops[0] == "1.1E-2E" {
		return vecSkip(fmt.Sprintf("erroneous vector readtest.in:%d (%s): the numeral ends in a stray E, which bid64_from_string of the same file rejects with NaN and clause 5.12.1 does not allow", c.v.line, c.v.name))
	}
	wantBits, why := intelDecimal(c.f, res)
	if why != "" {
		return vecSkip(why)
	}
	var (
		got bits
		st  bid.Status
	)
	if o, ok := intelRun(func() { got, st = c.im.parse(c.f, ops[0], c.rd) }); !ok {
		return o
	}
	out := intelCompare(c.f, got, wantBits)
	if !out.pass {
		reason := skipNaNParse
		if st == bid.Syntax {
			reason = skipNaNMalformed
		}
		if why := canonicalNaNDivergence(c.f, wantBits, got, reason); why != "" && (st == bid.Exact || st == bid.Syntax) {
			return vecSkip(why)
		}
	}
	if st&bid.Syntax != 0 {
		return out.noted(noteSyntax)
	}
	if out.pass && intelFlags(st) != want {
		return vecOutcome{got: out.got + " " + statusString(st)}
	}
	return out
}

// intelCompare compares bits exactly, NaN payloads and signs included.
func intelCompare(f *format, got, want bits) vecOutcome {
	gotText := fmt.Sprintf("%016x%016x", got.Hi, got.Lo)
	if f.width == 64 {
		gotText = fmt.Sprintf("%016x", got.Lo)
	}
	return vecOutcome{pass: got == want, got: gotText}
}

func runIntelFile(t *testing.T, im impl, path string) *vecTally {
	if st, err := os.Stat(path); err == nil && st.IsDir() {
		path = filepath.Join(path, "readtest.in")
	}
	fh, err := os.Open(path)
	if err != nil {
		t.Fatalf("%s: %v", envIntel, err)
	}
	defer fh.Close()
	tally := newVecTally()
	shown := 0
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	lines, vectors := 0, 0
	for n := 1; sc.Scan(); n++ {
		lines++
		v, ok := parseIntelLine(sc.Text(), n)
		if !ok {
			continue
		}
		vectors++
		o := evalIntel(im, v)
		tally.add(v.name, o)
		if o.skip == "" && !o.pass && (*vecAll || shown < *vecShow) {
			shown++
			t.Logf("FAIL readtest.in:%d %s %s %s: got %s", n, v.name, v.round, strings.Join(v.fields, " "), o.got)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("readtest.in: %d lines, %d vectors, %d blank or comment", lines, vectors, lines-vectors)
	if got := tally.pass + tally.fail + tally.skipped(); got != vectors {
		t.Errorf("readtest.in: %d vectors but %d accounted for", vectors, got)
	}
	t.Log(tally.summary("readtest.in"))
	if tally.fail > shown {
		t.Logf("    readtest.in: %d failing vectors not shown (-bid.vecshow, -bid.vecall)", tally.fail-shown)
	}
	return tally
}

// ------------------------------------------------------------------ FPgen

// fpgenVector is one test line of an FPgen file: the operation (format and
// operator), the rounding code, the enabled traps ("" for none), the
// operands, the expected result and the expected flags ("" for none).
type fpgenVector struct {
	line   int
	text   string
	op     string
	round  string
	traps  string
	args   []string
	result string
	flags  string
	bad    string // non-empty: the line is not a well-formed vector, for this reason
}

// fpgenErroneous holds the FPgen and Cairo vectors whose expected result is
// wrong in the published file, keyed by the line's fields joined by single
// spaces (fpgenVector.text), each with the file, the line number and the
// justification. They are skipped, and counted under their reason.
var fpgenErroneous = map[string]string{
	"d64*+ > -5064047626626594E276 +9999999999990028E64 +1E-398 -> -4131706727960463E341 x": "erroneous vector 2010_07_d64_fma_type3.txt:37946: a·b + c rounded toward positive is -5064047626621544E356 (Python's decimal agrees); the file's result is smaller by a factor of about 10^15. The file matches its published md5 sum",
}

var (
	// fpgenOp matches the operation field: a format prefix (b for binary,
	// d for decimal, with the width) and the operation's symbol.
	fpgenOp = regexp.MustCompile(`^([bd])(32|64|128)(\S+)$`)
	// fpgenTraps matches the field of enabled traps; fpgenFlags the field
	// of exceptions raised, which has three letters for underflow.
	fpgenTraps = regexp.MustCompile(`^[xuozi]+$`)
	fpgenFlags = regexp.MustCompile(`^[xuvwozi]+$`)
	// fpgenNumeral matches a decimal operand or result: sign, coefficient
	// digits, E and the exponent of the coefficient's last digit.
	fpgenNumeral = regexp.MustCompile(`(?i)^([+-])([0-9]+)e([+-]?[0-9]+)$`)
)

// parseFPgenLine parses one line of an FPgen file. ok is false for the
// lines that are not vectors: blank lines and the header (a title and a
// copyright line), recognized as lines whose first field is not an
// operation. A line that starts with an operation but is not well formed is
// returned with bad set, so that it is counted.
func parseFPgenLine(text string, n int) (v *fpgenVector, ok bool) {
	f := strings.Fields(text)
	if len(f) == 0 || !fpgenOp.MatchString(f[0]) {
		return nil, false
	}
	v = &fpgenVector{line: n, text: strings.Join(f, " "), op: f[0]}
	arrow := slices.Index(f, "->")
	switch {
	case arrow < 0:
		v.bad = "malformed line: no ->"
		return v, true
	case arrow < 2 || arrow+1 >= len(f):
		v.bad = "malformed line: no rounding code, operand or result"
		return v, true
	case arrow+3 < len(f):
		v.bad = "malformed line: fields after the flags"
		return v, true
	}
	v.round = f[1]
	ins := f[2:arrow]
	if len(ins) > 0 && fpgenTraps.MatchString(ins[0]) {
		v.traps, ins = ins[0], ins[1:]
	}
	v.args = ins
	v.result = f[arrow+1]
	if arrow+2 < len(f) {
		v.flags = f[arrow+2]
		if !fpgenFlags.MatchString(v.flags) {
			v.bad = "malformed line: the flags field"
		}
	}
	return v, true
}

// fpgenDirection maps an FPgen rounding code to the kernel's rounding
// direction. h> is the Cairo files' spelling of =^.
func fpgenDirection(code string) (bid.RoundingDirection, bool) {
	switch code {
	case "=0":
		return bid.RoundTiesToEven, true
	case "=^", "h>":
		return bid.RoundTiesToAway, true
	case "0":
		return bid.RoundTowardZero, true
	case ">":
		return bid.RoundTowardPositive, true
	case "<":
		return bid.RoundTowardNegative, true
	}
	return 0, false
}

// fpgenDecimal reads a decimal operand or expected result of format f. A
// numeral is encoded exactly, at the exponent it is written with, so that
// the comparison includes the quantum; one that the format cannot hold
// (a coefficient of more than Precision digits or an exponent outside
// [MinExp, MaxExp]) is not representable, except a zero operand, which is
// read at the nearest exponent in range. Q is the quiet NaN and S the
// signaling NaN, both positive with a zero payload, the files giving
// neither sign nor payload. The reason for a token it cannot read is
// either a malformed line or one that the caller prefixes with the token's
// role.
func fpgenDecimal(f *format, tok string, operand bool) (bits, string) {
	switch strings.ToLower(tok) {
	case "q":
		return f.encode(nan), ""
	case "s":
		return intelSignalingNaN(f), ""
	case "+inf":
		return f.encode(value{kind: infinite}), ""
	case "-inf":
		return f.encode(value{kind: infinite, neg: true}), ""
	case "#":
		return bits{}, "none written (#)"
	}
	if strings.HasPrefix(tok, "DPD_") {
		return bits{}, "DPD encoding"
	}
	m := fpgenNumeral.FindStringSubmatch(tok)
	if m == nil {
		return bits{}, "malformed line: a decimal operand or result"
	}
	coeff, _ := new(big.Int).SetString(m[2], 10)
	exp, err := strconv.Atoi(m[3])
	if operand && err == nil && coeff.Sign() == 0 {
		// A zero's cohort has a member at every exponent of the format and
		// none outside it, so a zero operand written with an exponent
		// outside [MinExp, MaxExp] is read at the nearest one, as
		// convertFromDecimalCharacter does (IEEE 754-2019 clauses 5.4.2 and
		// 5.2), exactly and with no exception. An expected result written so
		// is an error in the vector and stays not representable.
		exp = min(max(exp, f.minExp), f.maxExp)
	}
	if err != nil || coeff.Cmp(f.maxCoeff) > 0 || exp < f.minExp || exp > f.maxExp {
		return bits{}, "not representable in the format"
	}
	return f.encode(value{kind: finite, neg: m[1] == "-", coeff: coeff, exp: exp}), ""
}

// fpgenTrapTaken returns the exceptions that are both enabled and raised:
// the traps the vector takes. The three underflow flags are one exception.
func fpgenTrapTaken(traps, flags string) string {
	flags = strings.NewReplacer("v", "u", "w", "u").Replace(flags)
	var taken []byte
	for _, c := range []byte("xuozi") {
		if strings.IndexByte(traps, c) >= 0 && strings.IndexByte(flags, c) >= 0 {
			taken = append(taken, c)
		}
	}
	return string(taken)
}

// fpgenOps maps the operators of the decimal FPgen and Cairo files to the
// kernel: + - * / in both, and in the Cairo files *+ and *- (fused a·b + c
// and a·b − c) and V (square root). *- negates c with the reference model,
// so that the target's Neg is not on trial, and leaves a NaN alone, the
// files giving a NaN no sign. V is math/decimal's Sqrt, through elementary,
// which skips the rounding directions other than TiesToEven and the
// reference model.
var fpgenOps = map[string]decOp{
	"+": {n: 2, run: func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.add(f, a[0], a[1], m))
	}},
	"-": {n: 2, run: func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.sub(f, a[0], a[1], m))
	}},
	"*": {n: 2, run: func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.mul(f, a[0], a[1], m))
	}},
	"/": {n: 2, run: func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.div(f, a[0], a[1], m))
	}},
	"*+": {n: 3, run: func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return resBits(im.fma(f, a[0], a[1], a[2], m))
	}},
	"*-": {n: 3, run: func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		c := a[2]
		if !vecRef.isNaN(f, c) {
			c = vecRef.neg(f, c)
		}
		return resBits(im.fma(f, a[0], a[1], c, m))
	}},
	"V": {n: 1, run: func(im impl, f *format, a []bits, m bid.RoundingDirection) decRes {
		return elementary(im, m, func() bits { return elemUnary(f, "Sqrt", a[0]) })
	}},
}

// fpgenArity names an operator's number of operands in a skip reason.
var fpgenArity = [...]string{1: "one operand", 2: "two operands", 3: "three operands"}

// Notes on passes particular to FPgen.
const (
	noteFPgenFlags       = "result matches; flags x, o, u match the Status of Round64 or Round128 on the exact value"
	noteFPgenInexactTrap = "result and flags match as above; the inexact trap is taken (IEEE 754-1985 clause 7.5: it gets the default result)"
	noteFPgenSpecial     = "result matches; a NaN or infinite operand, a zero divisor or the square root of a negative number: flags i and z not compared (no Status reports them)"
)

// fpgenSkipTrap gives the skip reason for each trap that changes the
// result: the overflow and underflow traps deliver the result with its
// exponent scaled into range, the invalid trap writes none.
var fpgenSkipTrap = map[byte]string{
	'o': "trap: overflow trap taken (scaled result)",
	'u': "trap: underflow trap taken (scaled result)",
	'i': "trap: invalid trap taken (no result written)",
	'z': "trap: division-by-zero trap taken",
}

// fpgenExact returns the exact value of the operation op on the finite
// operands xs (a non-zero divisor, a square root's operand not below zero),
// in the parts that Round64 and Round128 take: the sign, a coefficient that
// fits in the coefficient argument (19 digits for decimal64, 38 for
// decimal128), its exponent, and whether a non-zero fraction was folded into
// sticky. An exact value is given at the operation's preferred exponent
// (the smaller operand exponent for addition, their sum for multiplication,
// their difference for division, the smaller of a's and b's sum and c's for
// a·b ± c, the floor of half the operand's for a square root) or, when that
// needs more digits than fit, with only trailing zeros removed, so that
// Round chooses the result's exponent as the operation does. An inexact
// value keeps at least Precision+2 digits. zero reports an exact zero, whose
// sign is the operation's own rule and is not computed here.
func fpgenExact(f *format, op string, xs []value) (neg bool, c *big.Int, exp int, sticky, zero bool) {
	if op == "V" {
		return fpgenSqrt(f, xs[0])
	}
	x, y := xs[0], xs[1]
	n, d := new(big.Int), big.NewInt(1)
	switch op {
	case "*+", "*-":
		z, pe := xs[2], x.exp+y.exp
		exp = min(pe, z.exp)
		a := new(big.Int).Mul(x.coeff, y.coeff)
		a.Mul(a, pow10(pe-exp))
		b := new(big.Int).Mul(z.coeff, pow10(z.exp-exp))
		if x.neg != y.neg {
			a.Neg(a)
		}
		if z.neg != (op == "*-") {
			b.Neg(b)
		}
		n.Add(a, b)
		neg = n.Sign() < 0
		n.Abs(n)
	case "+", "-":
		exp = min(x.exp, y.exp)
		a := new(big.Int).Mul(x.coeff, pow10(x.exp-exp))
		b := new(big.Int).Mul(y.coeff, pow10(y.exp-exp))
		if x.neg {
			a.Neg(a)
		}
		if y.neg != (op == "-") {
			b.Neg(b)
		}
		n.Add(a, b)
		neg = n.Sign() < 0
		n.Abs(n)
	case "*":
		n.Mul(x.coeff, y.coeff)
		exp, neg = x.exp+y.exp, x.neg != y.neg
	case "/":
		n.Set(x.coeff)
		d.Set(y.coeff)
		exp, neg = x.exp-y.exp, x.neg != y.neg
	}
	if n.Sign() == 0 {
		return neg, n, exp, false, true
	}
	pref := exp
	q, r := new(big.Int).QuoRem(n, d, new(big.Int))
	if r.Sign() != 0 {
		// Scale so that the quotient has Precision+2 or +3 digits.
		k := max(1, f.prec+2-(digits(n)-digits(d)))
		q.QuoRem(n.Mul(n, pow10(k)), d, r)
		exp -= k
		if r.Sign() == 0 {
			for exp < pref && new(big.Int).Rem(q, big.NewInt(10)).Sign() == 0 {
				q.Quo(q, big.NewInt(10))
				exp++
			}
		}
	}
	q, exp, sticky = fpgenFit(f, q, exp, r.Sign() != 0)
	return neg, q, exp, sticky, false
}

// fpgenSqrt is fpgenExact for a square root. The operand is scaled to an
// even exponent with at least 2(Precision+3) digits, so that its integer
// root has Precision+3; a root that is exact is then given at the preferred
// exponent, the floor of half the operand's.
func fpgenSqrt(f *format, x value) (neg bool, c *big.Int, exp int, sticky, zero bool) {
	if x.coeff.Sign() == 0 {
		return x.neg, new(big.Int), x.exp >> 1, false, true
	}
	pref := x.exp >> 1 // the floor of half
	e := x.exp - max(0, 2*(f.prec+3)-digits(x.coeff))
	if e&1 != 0 {
		e--
	}
	n := new(big.Int).Mul(x.coeff, pow10(x.exp-e))
	q := new(big.Int).Sqrt(n)
	exp = e / 2
	sticky = new(big.Int).Mul(q, q).Cmp(n) != 0
	if !sticky {
		for exp < pref && new(big.Int).Rem(q, big.NewInt(10)).Sign() == 0 {
			q.Quo(q, big.NewInt(10))
			exp++
		}
	}
	q, exp, sticky = fpgenFit(f, q, exp, sticky)
	return false, q, exp, sticky, false
}

// fpgenFit shortens the coefficient q of an exact value to the digits that
// Round64 or Round128 take, removing trailing zeros first and then folding
// the digits dropped into sticky.
func fpgenFit(f *format, q *big.Int, exp int, sticky bool) (*big.Int, int, bool) {
	fit := 19
	if f.width == 128 {
		fit = 38
	}
	if t := min(trailingZeros(q), digits(q)-fit); t > 0 {
		q.Quo(q, pow10(t))
		exp += t
	}
	if t := digits(q) - fit; t > 0 {
		var rest big.Int
		q.QuoRem(q, pow10(t), &rest)
		exp += t
		sticky = sticky || rest.Sign() != 0
	}
	return q, exp, sticky
}

// fpgenStatus is the Status that an FPgen flags field names: x Inexact, o
// Overflow, and any of u, v and w Underflow. ok is false when the field
// names invalid or division by zero, which no Status of a finite rounding
// reports.
func fpgenStatus(flags string) (st bid.Status, ok bool) {
	for _, c := range flags {
		switch c {
		case 'x':
			st |= bid.Inexact
		case 'o':
			st |= bid.Overflow
		case 'u', 'v', 'w':
			st |= bid.Underflow
		default:
			return st, false
		}
	}
	return st, true
}

// fpgenReason prefixes a reason of fpgenDecimal with the role of the token,
// except a malformed line, which is its own reason.
func fpgenReason(role, why string) string {
	if strings.HasPrefix(why, "malformed line") {
		return why
	}
	return role + why
}

// evalFPgen runs one FPgen vector against im.
func evalFPgen(im impl, v *fpgenVector) vecOutcome {
	if v.bad != "" {
		return vecSkip(v.bad)
	}
	if why, ok := fpgenErroneous[v.text]; ok {
		return vecSkip(why)
	}
	m := fpgenOp.FindStringSubmatch(v.op)
	var f *format
	switch {
	case m[1] == "b":
		return vecSkip("format: binary" + m[2])
	case m[2] == "64":
		f = dec64
	case m[2] == "128":
		f = dec128
	default:
		return vecSkip("format: decimal" + m[2])
	}
	op, ok := fpgenOps[m[3]]
	if !ok {
		return vecSkip("op: not mapped to the kernel API")
	}
	rd, ok := fpgenDirection(v.round)
	if !ok {
		return vecSkip("context: rounding code unknown")
	}
	if len(v.args) != op.n {
		return vecSkip("malformed line: not " + fpgenArity[op.n])
	}
	taken := fpgenTrapTaken(v.traps, v.flags)
	for i := range len(taken) {
		if why, ok := fpgenSkipTrap[taken[i]]; ok {
			return vecSkip(why)
		}
	}
	a := make([]bits, op.n)
	for i, s := range v.args {
		x, why := fpgenDecimal(f, s, true)
		if why != "" {
			return vecSkip(fpgenReason("operand: ", why))
		}
		a[i] = x
	}
	want, why := fpgenDecimal(f, v.result, false)
	if why != "" {
		return vecSkip(fpgenReason("result: ", why))
	}
	var res decRes
	if o, ok := intelRun(func() { res = op.run(im, f, a, rd) }); !ok {
		return o
	}
	if res.skip != "" {
		return vecSkip(res.skip)
	}
	got := res.x
	o := intelCompare(f, got, want)
	if vecRef.isNaN(f, want) && vecRef.isSignaling(f, got) {
		o.pass = false // Q is a quiet NaN
	}
	if !o.pass {
		return o
	}

	// The flags. Arithmetic returns no Status, so the exact value is
	// rounded again by Round64 or Round128, which do: they must give the
	// result the operation gave, and their Status must be the flags.
	xs := make([]value, len(a))
	for i := range a {
		xs[i] = f.decode(a[i])
		if xs[i].kind != finite {
			return o.noted(noteFPgenSpecial)
		}
	}
	if m[3] == "/" && xs[1].coeff.Sign() == 0 || m[3] == "V" && xs[0].neg && xs[0].coeff.Sign() != 0 {
		return o.noted(noteFPgenSpecial)
	}
	wantSt, ok := fpgenStatus(v.flags)
	if !ok {
		o.pass, o.got = false, o.got+"; flags "+v.flags+" for finite operands"
		return o
	}
	neg, c, exp, sticky, zero := fpgenExact(f, m[3], xs)
	var rx bits
	var st bid.Status
	if ro, ok := intelRun(func() { rx, st = im.round(f, neg, toUint128(c), exp, sticky, rd) }); !ok {
		return ro
	}
	if !zero && rx != got {
		o.pass, o.got = false, o.got+"; Round gives "+vecRef.appendTo(f, rx)
		return o
	}
	if st != wantSt {
		o.pass, o.got = false, o.got+"; Round Status "+showStatus(st)
		return o
	}
	if taken != "" {
		return o.noted(noteFPgenInexactTrap)
	}
	return o.noted(noteFPgenFlags)
}

func runFPgenDir(t *testing.T, im impl, dir string) *vecTally {
	return runFPgenFiles(t, im, "FPgen", envFPgen, dir, "*.fptest")
}

func runCairoDir(t *testing.T, im impl, dir string) *vecTally {
	return runFPgenFiles(t, im, "Cairo", envCairo, dir, "*.txt")
}

// runFPgenFiles runs the files in dir that match pattern, each line read
// as an FPgen vector, and reports them under label.
func runFPgenFiles(t *testing.T, im impl, label, env, dir, pattern string) *vecTally {
	files, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil || len(files) == 0 {
		t.Fatalf("%s=%s: no %s files", env, dir, pattern)
	}
	sort.Strings(files)
	var only *regexp.Regexp
	if *vecFiles != "" {
		only = regexp.MustCompile(*vecFiles)
	}
	total := newVecTally()
	for _, path := range files {
		name := filepath.Base(path)
		if only != nil && !only.MatchString(name) {
			continue
		}
		fh, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		tally := newVecTally()
		shown, lines, vectors := 0, 0, 0
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
		for n := 1; sc.Scan(); n++ {
			lines++
			v, ok := parseFPgenLine(sc.Text(), n)
			if !ok {
				continue
			}
			vectors++
			o := evalFPgen(im, v)
			tally.add(v.op, o)
			if o.skip == "" && !o.pass && (*vecAll || shown < *vecShow) {
				shown++
				t.Logf("FAIL %s:%d %s: got %s", name, n, v.text, o.got)
			}
		}
		err = sc.Err()
		fh.Close()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := tally.pass + tally.fail + tally.skipped(); got != vectors {
			t.Errorf("%s: %d vectors but %d accounted for", name, vectors, got)
		}
		t.Logf("%s: %d lines, %d vectors, %d blank or header", name, lines, vectors, lines-vectors)
		t.Log(tally.summary(name))
		if tally.fail > shown {
			t.Logf("    %s: %d failing vectors not shown (-bid.vecshow, -bid.vecall)", name, tally.fail-shown)
		}
		total.merge(tally)
	}
	t.Logf("%s total (%s)\n%s", label, vecTargetName, total.summary(label))
	return total
}

// ----------------------------------------------------- parser self-checks

// TestDecTestLineParser checks the decTest parser and the mapping on
// hand-written lines, against the reference model. It needs no vectors.
func TestDecTestLineParser(t *testing.T) {
	const src = `
-- a comment line
version: 2.59
Precision:   16
maxExponent: 384
minexponent: -383
extended:    1
clamp:       1
rounding:    half_even

t001 add 1 2 -> 3
t002 add '1.50' "2.5" -> 4.00  -- trailing comment
t003 divide 1 3 -> 0.3333333333333333 Inexact Rounded
t004 compare 1 NaN -> NaN
t005 toSci '' -> NaN Conversion_syntax
t006 apply 1E+400 -> Infinity Overflow Inexact Rounded
t007 add 1 1 -> ?
t008 invert 1 -> 0
t009 add 'it''s' 1 -> NaN
rounding: ceiling
t010 divide 1 3 -> 0.3333333333333334 Inexact Rounded
rounding: up
t011 divide 1 3 -> 0.3333333333333334 Inexact Rounded
rounding: 05up
t016 divide 1 3 -> 0.3333333333333333 Inexact Rounded
rounding: half_down
t019 divide 1 3 -> 0.3333333333333333 Inexact Rounded
rounding: half_even
t013 add 1 2 -> 4
t014 comparetotal -NaN NaN -> -1
t015 copysign 7 -NaN -> -7
t017 add 0E+400 1 -> 1
t018 multiply 0E+400 1 -> 0E+370
precision: 9
t012 add 1 2 -> 3
`
	var got []*decVector
	if err := parseDecTest(strings.NewReader(src), "self.decTest", func(v *decVector) { got = append(got, v) }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 19 {
		t.Fatalf("parsed %d vectors, want 19", len(got))
	}
	if v := got[1]; v.id != "t002" || v.op != "add" || len(v.args) != 2 || v.args[0] != "1.50" || v.args[1] != "2.5" || v.result != "4.00" {
		t.Errorf("t002 parsed as %+v", v)
	}
	if v := got[2]; len(v.conds) != 2 || v.conds[0] != "inexact" {
		t.Errorf("t003 conditions %v", v.conds)
	}
	if v := got[8]; v.args[0] != "it's" {
		t.Errorf("t009 operand %q, want it's", v.args[0])
	}
	if c := got[0].ctx; c.precision != 16 || c.maxExp != 384 || c.minExp != -383 || c.clamp != 1 || c.extended != 1 || c.rounding != "half_even" {
		t.Errorf("context of t001 = %+v", c)
	}
	if c := got[9].ctx; c.rounding != "ceiling" || c.precision != 16 {
		t.Errorf("context of t010 = %+v", c)
	}

	want := map[string]string{ // id -> outcome: pass or the skip reason
		"t001": "pass", "t002": "pass", "t003": "pass", "t004": "pass",
		"t005": "pass", "t006": "pass",
		"t017": "pass", // a zero operand outside the range, read at 0E+369
		"t018": "result: not representable in the format",
		"t007": "result: undefined (?)",
		"t008": "op: non-IEEE operation",
		"t009": "operand: outside the contract's numeral grammar",
		"t010": "pass",
		"t011": "pass", // decTest's up is RoundAwayFromZero
		"t016": "pass", // decTest's 05up is Round05Up
		"t019": "context: rounding direction outside the contract",
		"t012": "context: precision not 16 or 34",
		"t013": "fail", // a wrong expectation must fail, not skip
		"t014": "pass", "t015": "pass",
	}
	for _, v := range got {
		o := evalDec(reference{}, v)
		switch {
		case o.skip != "":
			if o.skip != want[v.id] {
				t.Errorf("%s skipped: %s; want %s", v.id, o.skip, want[v.id])
			}
		case !o.pass:
			if want[v.id] != "fail" {
				t.Errorf("%s failed against the reference model: got %s", v.id, o.got)
			}
		case want[v.id] != "pass":
			t.Errorf("%s passed; want skip %q", v.id, want[v.id])
		}
	}
}

// TestDecTestNaNPayloads checks that the decTest runner reads NaN payloads
// and compares them exactly, on lines worked out by hand from the contract.
func TestDecTestNaNPayloads(t *testing.T) {
	const src = `
precision: 16
maxExponent: 384
minexponent: -383
extended: 1
clamp: 1
rounding: half_even
n001 add NaN5 1 -> NaN5
n002 add NaN5 1 -> NaN6
n003 add -sNaN7 1 -> -NaN7 Invalid_operation
n004 add NaN1 sNaN2 -> NaN2 Invalid_operation
n005 multiply 1 -NaN3 -> NaN3
n006 subtract 1 -NaN4 -> -NaN4
n007 fma NaN1 NaN2 sNaN3 -> NaN3 Invalid_operation
n008 abs -NaN9 -> -NaN9
n009 toSci NaN12 -> NaN12
n010 compare NaN8 1 -> NaN8
n011 add NaN1234567890123456 1 -> NaN
n012 add Inf -Inf -> NaN Invalid_operation
`
	want := map[string]string{ // id -> outcome: pass, fail or the skip reason
		"n001": "pass", "n002": "fail", "n003": "pass", "n004": "pass",
		"n005": "fail", "n006": "pass", "n007": "pass",
		"n008": skipGDAAbsNaN,
		"n009": skipNaNPayloadSyntax,
		"n010": "pass",
		"n011": "operand: not representable in the format",
		"n012": "pass",
	}
	var got []*decVector
	if err := parseDecTest(strings.NewReader(src), "nan.decTest", func(v *decVector) { got = append(got, v) }); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("parsed %d vectors, want %d", len(got), len(want))
	}
	for _, im := range []impl{reference{}, kernel{}} {
		for _, v := range got {
			o := evalDec(im, v)
			switch {
			case o.skip != "":
				if o.skip != want[v.id] {
					t.Errorf("%T %s skipped: %s; want %s", im, v.id, o.skip, want[v.id])
				}
			case !o.pass:
				if want[v.id] != "fail" {
					t.Errorf("%T %s failed: got %s", im, v.id, o.got)
				}
			case want[v.id] != "pass":
				t.Errorf("%T %s passed; want %s", im, v.id, want[v.id])
			}
		}
	}
}

// TestIntelLineParser checks the readtest.in parser and the mapping, on
// lines of each shape the runner handles, against the reference model and
// the kernel. The lines have the shapes of the real file, but their values
// are the trivial ones that any set of decimal vectors starts with (zero,
// infinities, NaNs, small integers) or ones worked out by hand from the
// contract, not copied from the file, because the file's license notice
// must travel with any copy. It needs no vectors.
func TestIntelLineParser(t *testing.T) {
	const (
		pass = "pass"
		fail = "fail" // a wrong expectation must fail, not skip
	)
	cases := []struct {
		line string
		want string // pass, fail, or the prefix of the skip reason
	}{
		// Arithmetic: hex operands, text operands, comma form, words.
		{"bid64_add 0 [31c0000000000001] [31c0000000000002] [31c0000000000003] 00", pass},
		{"bid64_add 0 [31C0000000000001] [31C0000000000002] [31C0000000000003] 00", pass},
		{"bid64_add 0 1 2 [31c0000000000003] 00", pass},
		{"bid64_add 0 -0.5 +1.5E0 [31a000000000000a] 00", pass},
		{"bid64_add 0 1 2 [31c0000000000004] 00", fail},
		{"bid64_add 0 -0 0 [31c0000000000000] 00", pass},
		{"bid64_add 1 -0 0 [b1c0000000000000] 00", pass},
		{"bid64_add 1 -0 0 [31c0000000000000] 00", fail},
		{"bid64_add 0 QNaN 1 [7c00000000000000] 00", pass},
		{"bid64_add 0 SNaN 1 [7c00000000000000] 01", pass},
		{"bid64_add 0 Infinity -Infinity [7c00000000000000] 01", pass},
		{"bid64_add 0 +Inf 1 [7800000000000000] 00", pass},
		{"bid64_add 0 inf -inf [7c00000000000000] 01", pass},
		{"bid64_sub 0 0 0 [31c0000000000000] 00", pass},
		{"bid64_sub 1 0 0 [b1c0000000000000] 00", pass},
		{"bid64_mul 0 3 -0 [b1c0000000000000] 00", pass},
		{"bid64_div 0 [31c0000000000001] [31c0000000000003] [2fcbd7a625405555] 20", pass},
		{"bid64_div 2 [31c0000000000001] [31c0000000000003] [2fcbd7a625405556] 20", pass},
		{"bid64_div 1 [31c0000000000001] [31c0000000000003] [2fcbd7a625405556] 20", fail},
		{"bid64_div 0 1 3 [2fcbd7a625405556] 20", fail},
		{"bid64_fma 0 [31c0000000000002] [31c0000000000003] [31c0000000000004] [31c000000000000a] 00", pass},
		{"bid64_fma 0 2 3 4 10 00", pass},
		{"bid128_add 0 [30400000000000000000000000000001] [3040000000000000,0000000000000002] [30400000000000000000000000000003] 00", pass},
		{"bid128_add 0 1 2 [3040000000000000,0000000000000003] 00", pass},
		{"bid128_mul 0 0 Infinity [7c000000000000000000000000000000] 01", pass},
		{"bid128_div 0 1 3 [2ffe314dc6448d9338c15b0a00000000] 20", fail},
		// Mixed-width forms: decimal64 operands widened, one rounding.
		{"bid128dd_add 0 [31c0000000000001] [31c0000000000002] [30400000000000000000000000000003] 00", pass},
		{"bid128ddd_fma 0 2 3 4 [3040000000000000000000000000000a] 00", pass},
		{"bid128dq_mul 0 [31c0000000000002] [30400000000000000000000000000003] [30400000000000000000000000000006] 00", pass},
		{"bid128qd_div 0 [30400000000000000000000000000001] [31c0000000000004] [303c0000000000000000000000000019] 00", pass},
		{"bid64qq_add 0 [30400000000000000000000000000001] [30400000000000000000000000000002] [31c0000000000003] 00", "kernel: mixed-width"},
		{"bid64dq_sub 0 [31c0000000000001] [30400000000000000000000000000002] [b1c0000000000001] 00", "kernel: mixed-width"},
		// Remainders, quantize, rounding to an integral value.
		{"bid64_rem 0 7 4 [b1c0000000000001] 00", pass},
		{"bid64_fmod 0 7 4 [31c0000000000003] 00 ulp=0.0000000000", pass},
		{"bid64_fmod 0 7 4 [31c0000000000003] 00 ulp=1.0000000000e+00", "field: non-zero ulp"},
		{"bid64_fmod 0 7 4 [31c0000000000003] 00 -- x=7,y=4", pass},
		{"bid64_quantize 0 [31a000000000000a] [31c0000000000000] [31c0000000000001] 20", pass},
		{"bid64_round_integral_nearest_even 0 2.5 [31c0000000000002] 00", pass},
		{"bid64_round_integral_nearest_away 0 2.5 [31c0000000000003] 00", pass},
		{"bid64_round_integral_zero 0 -2.5 [b1c0000000000002] 00", pass},
		{"bid64_round_integral_negative 2 2.5 [31c0000000000002] 00", pass},
		{"bid64_round_integral_positive 1 2.5 [31c0000000000003] 00", pass},
		{"bid64_round_integral_exact 1 -2.5 [b1c0000000000003] 20", pass},
		{"bid64_round_integral_exact 2 -2.5 [b1c0000000000002] 20", pass},
		{"bid64_nearbyint 2 2.1 [31c0000000000003] 00", pass},
		{"bid128_round_integral_exact 0 -Infinity [f8000000000000000000000000000000] 00", pass},
		// Sign operations, minnum and maxnum.
		{"bid64_negate 0 -0 [31c0000000000000] 00", pass},
		{"bid64_abs 0 -Infinity [7800000000000000] 00", pass},
		{"bid128_abs 0 -0 [30400000000000000000000000000000] 00", pass},
		{"bid64_copySign 0 5 -2 [b1c0000000000005] 00", pass},
		{"bid64_minnum 0 1 2 [31c0000000000001] 00", pass},
		{"bid64_maxnum 0 1 2 [31c0000000000001] 00", fail},
		{"bid64_maxnum 0 QNaN 3 [31c0000000000003] 00", "contract: Min/Max return NaN"},
		{"bid64_maxnum 0 QNaN 3 [31c0000000000004] 00", fail},
		{"bid64_maxnum 0 1.0 1 [31c0000000000001] 00", pass},
		{"bid64_maxnum 0 1 1.0 [31c0000000000001] 00", pass},
		{"bid64_minnum 0 1 1.0 [31c0000000000001] 00", "contract: Min/Max order members of one cohort by totalOrder"},
		{"bid64_minnum 0 -0 0 [31c0000000000000] 00", "contract: Min/Max order -0"},
		{"bid64_minnum_mag 0 -1 2 [b1c0000000000001] 00", "op: minNumMag"},
		// Predicates, ordering, class.
		{"bid64_quiet_less 0 1 2 1 00", pass},
		{"bid64_quiet_less 0 2 1 1 00", fail},
		{"bid64_quiet_equal 0 1.0 1 1 00", pass},
		{"bid64_quiet_not_equal 0 NaN 1 1 00", pass},
		{"bid64_quiet_unordered 0 NaN 1 1 00", pass},
		{"bid64_quiet_ordered 0 NaN 1 0 00", pass},
		{"bid64_quiet_greater_unordered 0 NaN 1 1 00", pass},
		{"bid64_quiet_less_unordered 0 2 1 0 00", pass},
		{"bid64_quiet_not_greater 0 NaN 1 1 00", pass},
		{"bid64_quiet_not_less 0 NaN 1 1 00", pass},
		{"bid64_quiet_greater_equal 0 1 1 1 00", pass},
		{"bid128_signaling_less_equal 0 SNaN 1 0 01", pass},
		{"bid64_sameQuantum 0 1.0 2.0 1 00", pass},
		{"bid64_sameQuantum 0 1.0 2 1 00", fail},
		{"bid64_totalOrder 0 -0 0 1 00", pass},
		{"bid64_totalOrder 0 0 -0 0 00", pass},
		{"bid64_totalOrder 0 [7c00000000000000] [7e00000000000000] 0 00", pass},
		{"bid64_totalOrder 0 -NaN NaN 1 00", pass},
		{"bid64_totalOrderMag 0 -1 -2 1 00", pass},
		{"bid64_class 0 -Infinity 2 00", pass},
		{"bid64_class 0 SNaN 0 00", pass},
		{"bid64_class 0 QNaN 1 00", pass},
		{"bid64_class 0 [0000000000000001] 7 00", pass},
		{"bid64_class 0 1 8 00", pass},
		{"bid64_class 0 -1 3 00", pass},
		{"bid64_class 0 -0 5 00", pass},
		{"bid64_class 0 Infinity 9 00", pass},
		{"bid64_class 0 1 3 00", fail},
		{"bid64_isSigned 0 -0 1 00", pass},
		{"bid64_isNormal 0 1 1 00", pass},
		{"bid64_isNormal 0 [0000000000000001] 0 00", pass},
		{"bid64_isSubnormal 0 [0000000000000001] 1 00", pass},
		{"bid64_isZero 0 -0 1 00", pass},
		{"bid64_isInf 0 -Infinity 1 00", pass},
		{"bid64_isNaN 0 SNaN 1 00", pass},
		{"bid64_isSignaling 0 SNaN 1 00", pass},
		{"bid64_isSignaling 0 QNaN 0 00", pass},
		{"bid64_isFinite 0 Infinity 0 00", pass},
		{"bid128_isCanonical 0 [7c000000000000000000000000000000] 1 00", pass},
		{"bid64_isZero 0 1 1 00", fail},
		// Conversions to integers: rounding, the x variants, range.
		{"bid64_to_int32_int 0 -2.5 -2 00", pass},
		{"bid64_to_int32_int 0 -2.5 -3 00", fail},
		{"bid64_to_int32_xint 0 -2.5 -2 20", pass},
		{"bid64_to_int32_xint 0 -2.5 -2 00", fail},
		{"bid64_to_int32_xint 0 -2 -2 00", pass},
		{"bid64_to_int32_floor 0 -2.5 -3 00", pass},
		{"bid64_to_int32_xceil 0 -2.5 -2 20", pass},
		{"bid64_to_int32_rnint 0 2.5 2 00", pass},
		{"bid64_to_int32_xrninta 0 2.5 3 20", pass},
		{"bid64_to_int64_int 0 1E+3 1000 00", pass},
		{"bid64_to_int8_ceil 0 2.5 3 00", pass},
		{"bid64_to_int8_int 0 127.9 127 00", pass},
		{"bid64_to_int8_int 0 128 -128 01", pass},
		{"bid64_to_int8_ceil 0 127.5 -128 01", pass},
		{"bid64_to_int16_int 0 -32768 -32768 00", pass},
		{"bid64_to_int32_int 0 3000000000 -2147483648 01", pass},
		{"bid64_to_int32_int 0 3000000000 -2147483648 00", fail},
		{"bid64_to_int32_int 0 7 -2147483648 01", fail},
		{"bid64_to_int32_int 0 NaN -2147483648 01", pass},
		{"bid64_to_int64_int 0 -Infinity -9223372036854775808 01", pass},
		{"bid128_to_int64_int 0 1E+30 -9223372036854775808 01", pass},
		{"bid64_to_uint32_int 0 3000000000 3000000000 00", pass},
		{"bid64_to_uint32_xint 0 3000000000 -1294967296 00", pass},
		{"bid64_to_uint32_int 0 -1 4294967295 01", pass},
		{"bid64_to_uint32_int 0 -0.5 0 00", pass},
		{"bid64_to_uint32_xint 0 -0.5 0 20", pass},
		{"bid64_to_uint32_int 0 4294967296 4294967295 01", pass},
		{"bid128_to_uint64_int 0 18446744073709551615 18446744073709551615 00", pass},
		{"bid128_to_uint64_int 0 18446744073709551615 -1 00", "malformed line: the integer result"},
		{"bid128_to_uint64_int 0 18446744073709551616 18446744073709551615 01", pass},
		{"bid64_to_uint64_int 0 18446744073709551615 18446744073709551615 00", fail},
		{"bid64_to_uint8_floor 0 -0.5 0 00", "fail"},
		{"bid64_llrint 2 2.1 3 20", pass},
		{"bid64_llrint 0 2.5 2 20", pass},
		{"bid64_llround 0 2.5 3 00", pass},
		// Conversions from integers: the status is compared.
		{"bid64_from_int32 0 -5 [b1c0000000000005] 00", pass},
		{"bid64_from_int32 0 -5 [b1c0000000000005] 20", fail},
		{"bid64_from_int32 0 2147483648 [31c0000000000000] 00", "malformed line: the integer operand"},
		{"bid64_from_uint32 0 4294967295 [31c00000ffffffff] 00", pass},
		{"bid64_from_uint64 0 18446744073709551615 [32468db8bac710cb] 20", pass},
		{"bid64_from_uint64 0 18446744073709551615 [32468db8bac710cb] 00", fail},
		{"bid64_from_int64 0 123 [31c000000000007b] 00", pass},
		{"bid128_from_int64 0 -1 [b0400000000000000000000000000001] 00", pass},
		{"bid128_from_uint64 0 18446744073709551615 [3040000000000000ffffffffffffffff] 00", pass},
		// Conversions between formats and with binary.
		{"bid64_to_bid128 0 [31c0000000000001] [30400000000000000000000000000001] 00", pass},
		{"bid128_to_bid64 0 [30400000000000000000000000000003] [31c0000000000003] 00", pass},
		{"bid128_to_bid64 0 [30400000000000000000000000000003] [31c0000000000004] 00", fail},
		{"bid64_to_binary64 0 [31c0000000000001] [3ff0000000000000] 00", pass},
		{"bid64_to_binary32 0 1 [3f800000] 00", pass},
		{"bid64_to_binary64 0 0.1 [3fb999999999999a] 0x20", pass},
		{"bid64_to_binary64 1 0.1 [3fb9999999999999] 0x20", pass},
		{"bid64_to_binary64 1 0.1 [3fb999999999999a] 0x20", fail},
		{"bid64_to_binary64 0 NaN [7ff8000000000000] 00", pass},
		// NaN payloads and signs are compared exactly (see "NaN results").
		{"bid64_add 0 [7c00000000000123] 1 [7c00000000000123] 00", pass},
		{"bid64_add 0 [7c00000000000123] 1 [7c00000000000000] 00", fail},
		{"bid64_add 0 [7c00000000000123] 1 [fc00000000000123] 00", fail},
		{"bid64_add 0 [7c00000000000001] [7e00000000000002] [7c00000000000001] 01", "dispute: of several NaN operands"},
		{"bid64_add 0 [7c00000000000001] [7e00000000000002] [7c00000000000002] 01", pass},
		{"bid64_to_bid128 0 [7c00000000000001] [7c000000000000000de0b6b3a7640000] 00", "dispute: Intel scales"},
		{"bid64_to_bid128 0 [7c00000000000001] [7c000000000000000000000000000001] 00", pass},
		{"bid64_to_bid128 0 [7c00000000000001] [7c000000000000000000000000000002] 00", fail},
		{"bid64_to_binary64 0 [7c00000000000005] [7ff8000000000005] 00", "contract: conversion between binary"},
		{"binary64_to_bid64 0 [7ff8000000000005] [7c00000000000005] 00", "contract: conversion between binary"},
		{"bid128_to_binary32 0 Infinity [7f800000] 00", pass},
		{"binary64_to_bid64 0 [3ff0000000000000] [31c0000000000001] 00", pass},
		{"binary32_to_bid64 0 [3f800000] [31c0000000000001] 00", pass},
		{"binary32_to_bid128 0 [3fc00000] [3040000000000000,000000000000000f] 00", fail},
		{"binary32_to_bid64 0 1.5 [31a000000000000f] 00", pass},
		{"binary64_to_bid128 0 [7ff8000000000000] [7c000000000000000000000000000000] 00", pass},
		// Quantum, and quantexp through Quantum's exponent.
		{"bid64_quantum 0 [b1a0000000000096] [31a0000000000001] 00", pass},
		{"bid64_quantum 0 [b1a0000000000096] [b1a0000000000001] 00", fail},
		{"bid64_quantum 0 -Infinity [7800000000000000] 00", pass},
		{"bid128_quantum 0 [30400000000000000000000000000000] [30400000000000000000000000000001] 00", pass},
		{"bid64_quantexp 0 [31a0000000000096] -1 00", pass},
		{"bid64_quantexp 0 [31a0000000000096] -2 00", fail},
		{"bid128_quantexp 0 [30420000000000000000000000000007] 1 00", pass},
		{"bid64_quantexp 0 [7c00000000000000] -2147483648 01", "contract: quantexp of an infinity or NaN"},
		// Strings.
		{"bid64_to_string 0 [31c0000000000037] +55E+0 00", pass},
		{"bid64_to_string 0 -Infinity -Inf 00", pass},
		{"bid64_to_string 0 SNaN +SNaN 00", pass},
		{"bid64_to_string 0 -NaN -NaN 00", pass},
		{"bid128_to_string 0 -0 -0E+0 00", pass},
		{"bid128_to_string 0 -0 -0 00", fail},
		{"bid64_from_string 0 1. [31c0000000000001] 00", pass},
		{"bid64_from_string 2 12345678901234565 1234567890123457e1 20", pass},
		{"bid64_from_string 0 12345678901234565 1234567890123457e1 20", fail},
		{"bid64_from_string 0 1.5 [31a000000000000f] 20", fail},
		{"bid64_from_string 0 1.1P2 [7c00000000000000] 00", pass},
		{"bid64_from_string 0 +SNAN [7e00000000000000] 00", "contract: Parse reads every NaN"},
		{"bid64_from_string 0 +INFINITY [7800000000000000] 00", pass},
		{"bid64_from_string 0 1E-399 [0000000000000000] 30", pass},
		{"bid64_from_string 0 1E+385 [7800000000000000] 28", pass},
		{"bid128_from_string 0 0e6176 0e6111 00", pass},
		{"bid128_from_string 0 1.1E-2E [303a000000000000000000000000000b] 00", "erroneous vector"},
		// Skipped: functions, formats and fields outside the contract.
		{"bid32_add 0 [32800001] [32800002] [32800003] 00", "format: bid32"},
		{"bid64_to_bid32 0 [31c0000000000001] [32800001] 00", "format: bid32"},
		{"bid64_to_binary80 0 [31c0000000000001] [3fff8000000000000000] 00", "format: binary80"},
		{"bid128_to_binary128 0 1 [3fff0000000000000000000000000000] 00", "format: binary128"},
		{"binary80_to_bid64 0 [3fff8000000000000000] [31c0000000000001] 00", "format: binary80"},
		{"binary128_to_bid128 0 [3fff0000000000000000000000000000] [30400000000000000000000000000001] 00", "format: binary128"},
		{"binary32_to_bid32 0 [3f800000] [32800001] 00", "format: bid32"},
		{"bid64_sqrt 0 [31c0000000000004] [31c0000000000002] 00", pass},
		{"bid64_sqrt 0 [31c0000000000002] [2fe50638410593e7] 20 ulp=4.9e-01", pass}, // the nearest: run
		{"bid64_sqrt 0 [31c0000000000002] [2fe50638410593e8] 20 ulp=5.1e-01", "field: ulp column of half a unit or more"},
		{"bid64_sqrt 1 [31c0000000000002] [2fe50638410593e7] 20 ulp=4.9e-01", "rounding direction: math/decimal's functions round TiesToEven only"},
		{"bid64_cbrt 0 [0000000000000000] [0000000000000000] 00", "contract: Rootn of a zero"},
		{"bid64_atan2 0 1 1 [2fe1cd1f7ceee7ab] 20 ulp=3.2e-01", "op: atan2"},
		{"bid64_sin 0 1 [2fe1cd1f7ceee7ab] 20 ulp=3.2e-01", "op: transcendental"},
		{"bid64_lrint 0 2.5 2 20 longintsize=32", "op: lrint"},
		{"bid64_lround 0 2.5 3 00 longintsize=64", "op: lround"},
		{"bid64_scalbn 0 1 2 [3200000000000001] 00", pass},
		{"bid64_nextup 0 1 [2fe38d7ea4c68001] 00", pass},
		{"bid64_nextafter 0 1 2 [2fe38d7ea4c68001] 00", pass},
		{"bid64_nextafter 0 1 1 [31c0000000000001] 00", pass},
		{"bid64_nextafter 0 0 -0 [b1c0000000000000] 00", "contract: Nextafter(x, y) is x when x == y"},
		{"bid64_nexttoward 0 1 [303e000000000000000000000000000a] [2fe38d7ea4c68001] 00", "op: bid64_nexttoward takes a decimal128 direction"},
		{"bid64_ilogb 0 [31c0000000000001] 0 00", pass},
		{"bid64_ilogb 0 0 -2147483648 01", pass},
		{"bid64_ilogb 0 [7800000000000000] 2147483647 01", pass},
		{"bid64_ilogb 0 [7c00000000000000] -2147483648 01", "contract: Ilogb(NaN) is MaxInt32"},
		{"bid64_llquantexp 0 [31a0000000000001] -2 00", "op: llquantexp"},
		{"bid64_copy 0 0 [31c0000000000000] 00", "op: copy"},
		{"bid64_inf 0 0 [7800000000000000] 00", "op: inf and nan"},
		{"bid_setDecimalRoundingDirection 0 0 0 00", "op: library state"},
		{"bid_to_dpd64 0 [0020002800000000] [0004003c7dec6c4c] 00", "op: library state"},
		{"bid_strtod64 0 1 1 0", "op: library state"},
		{"str64 0 [4cb1bcece758ed60] [4cb1bcece758ed60] 00", "op: str64"},
		{"bid64_frobnicate 0 1 1 00", "op: not mapped to the kernel API"},
		{"frobnicate_64 0 1 1 00", "op: unknown function"},
		{"bid64_add 9 [31c0000000000001] [31c0000000000002] [31c0000000000003] 00", "context: rounding code unknown"},
		// Skipped: lines the runner cannot read, each for its own reason.
		{"bid64_add 0 [31c0000000000001] [31c0000000000002]", "malformed line: fewer fields"},
		{"bid64_add 0 1 2 3 zz", "malformed line: the status field"},
		{"bid64_add 0 [31c0000000000001 [31c0000000000002] [31c0000000000003] 00", "malformed line: hex literal with no closing bracket"},
		{"bid64_add 0 [31c00001] [31c0000000000002] [31c0000000000003] 00", "malformed line: hex literal is not of"},
		{"bid64_add 0 1 2 [31c0000000000003] 00 whatever", "field: unrecognized trailing field"},
		{"bid64_add 0 1 2 [31c0000000000003] 00 ulp=zz", "field: unreadable ulp"},
		{"bid64_add 0 1 2 [31c0000000000003] 00 underflow_before_only", pass},
		{"bid64_add 0 1 2 [31c0000000000003] 00 undefrlow_before_only", "erroneous vector"},
		{"bid64_add 0 1x 2 [31c0000000000003] 00", "operand: text outside"},
		{"bid64_add 0 --1 2 [31c0000000000003] 00", "malformed line"},
		{"bid64_quiet_less 0 1 2 yes 00", "malformed line: a predicate"},
		{"bid64_to_int32_int 0 2 two 00", "malformed line: the integer result"},
		{"bid64_to_binary64 0 1 [3ff00000] 00", "malformed line: the binary result"},
		{"binary64_to_bid64 0 [3ff00000] [31c0000000000001] 00", "malformed line: the binary operand"},
		{"bid64_add", "malformed line: no rounding code"},
	}
	// A "--" comment line, a blank line and a line with a trailing remark.
	for _, text := range []string{"", "   ", "-- a comment", "--- underflow before round cases"} {
		if v, ok := parseIntelLine(text, 1); ok {
			t.Errorf("parseIntelLine(%q) = %+v, want no vector", text, v)
		}
	}
	v, ok := parseIntelLine("bid64_isZero 0 -0 1 00 -- remark", 7)
	if !ok || v.line != 7 || v.name != "bid64_isZero" || v.round != "0" || len(v.fields) != 3 || v.fields[0] != "-0" {
		t.Errorf("parseIntelLine with a remark = %+v, %v", v, ok)
	}

	for _, im := range []struct {
		name string
		im   impl
	}{{"reference", reference{}}, {"kernel", kernel{}}} {
		for i, c := range cases {
			v, ok := parseIntelLine(c.line, i+1)
			if !ok {
				t.Errorf("%s: %q: no vector", im.name, c.line)
				continue
			}
			o := evalIntel(im.im, v)
			switch {
			case o.skip == "kernel: not implemented":
			case o.skip == "reference: the model has no elementary functions":
				// math/decimal's functions run against the kernel target only.
			case c.want == pass:
				if o.skip != "" || !o.pass {
					t.Errorf("%s: %q: want pass, got skip %q pass %v got %s", im.name, c.line, o.skip, o.pass, o.got)
				}
			case c.want == fail:
				if o.skip != "" || o.pass {
					t.Errorf("%s: %q: want fail, got skip %q pass %v", im.name, c.line, o.skip, o.pass)
				}
			case !strings.HasPrefix(o.skip, c.want):
				t.Errorf("%s: %q: want skip %q, got skip %q pass %v got %s", im.name, c.line, c.want, o.skip, o.pass, o.got)
			}
		}
	}
}

// TestFPgenLineParser checks the FPgen parser and the mapping on
// hand-written lines, against the reference model and the kernel. It needs
// no vectors.
func TestFPgenLineParser(t *testing.T) {
	const (
		pass = "pass"
		fail = "fail" // a wrong expectation must fail, not skip
	)
	cases := []struct {
		line string
		want string // pass, fail, or the prefix of the skip reason
	}{
		// Results, compared with their quantum.
		{"d64+ =0 +1e0 +2e0 -> +3e0", pass},
		{"d64+ =0 +1e0 +2e0 -> +30e-1", fail},
		{"d64+ =0 +10e-1 +2e0 -> +30e-1", pass},
		{"d64+ =0 +1E0 +2E0 -> +3E0", pass},
		{"d64- =0 +1e0 +1e0 -> +0e0", pass},
		{"d64- < +1e0 +1e0 -> -0e0", pass},
		{"d64- =0 +1e0 +1e0 -> -0e0", fail},
		{"d64* =0 +1e369 +1e1 -> +10e369", pass},
		{"d64/ =0 +1e0 +4e0 -> +25e-2", pass},
		{"d128+ =0 +1e0 +2e0 -> +3e0", pass},
		// Rounding codes, and the flags through Round.
		{"d64/ =0 +1e0 +3e0 -> +3333333333333333e-16 x", pass},
		{"d64/ =0 +1e0 +3e0 -> +3333333333333333e-16", fail},
		{"d64/ > +1e0 +3e0 -> +3333333333333334e-16 x", pass},
		{"d64/ 0 +2e0 +3e0 -> +6666666666666666e-16 x", pass},
		{"d64+ =^ +1000000000000000e0 +5e-1 -> +1000000000000001e0 x", pass},
		{"d64+ =0 +1000000000000000e0 +5e-1 -> +1000000000000000e0 x", pass},
		{"d64+ =0 +1000000000000000e0 +5e-1 -> +1000000000000001e0 x", fail},
		{"d64+ < -1000000000000000e0 -5e-1 -> -1000000000000001e0 x", pass},
		{"d128/ =0 +2e0 +3e0 -> +6666666666666666666666666666666667e-34 x", pass},
		{"d64* =0 +9999999999999999e369 +10e0 -> +inf xo", pass},
		{"d64* 0 +9999999999999999e369 +10e0 -> +9999999999999999e369 xo", pass},
		{"d64* 0 +9999999999999999e369 +10e0 -> +9999999999999999e369 x", fail},
		{"d128* =0 +9999999999999999999999999999999999e6111 +2e0 -> +inf xo", pass},
		{"d64* =0 +1e-398 +1e-1 -> +0e-398 xu", pass},
		{"d64* =0 +1e-398 +1e-1 -> +0e-398 xw", pass},
		{"d64* =0 +1e-398 +1e-1 -> +0e-398 x", fail},
		{"d64+ =0 +1e-398 +0e0 -> +1e-398", pass},
		{"d64+ =0 +1e-398 +0e0 -> +1e-398 u", fail},
		{"d64+ =0 +1e0 +2e0 -> +3e0 i", fail},
		// Special values, whose flags are not compared.
		{"d64+ =0 S +1e0 -> Q i", pass},
		{"d64+ =0 Q +1e0 -> Q", pass},
		{"d64+ =0 +inf -inf -> Q i", pass},
		{"d64+ =0 +inf +1e0 -> +inf", pass},
		{"d64+ =0 +inf +1e0 -> -inf", fail},
		{"d64/ =0 +1e0 +0e0 -> +inf z", pass},
		{"d64/ =0 -1e0 +0e0 -> +inf z", fail},
		{"d64* =0 +0e0 +inf -> Q i", pass},
		// The Cairo files: h>, the fused multiply-add and the square root.
		{"d64+ h> +1000000000000000e0 +5e-1 -> +1000000000000001e0 x", pass},
		{"d128*+ =0 +2E0 +3E0 +1E0 -> +7E0", pass},
		{"d128*- =0 +2E0 +3E0 +1E0 -> +5E0", pass},
		{"d128*- =0 +2E0 +3E0 +1E0 -> +7E0", fail},
		{"d64*+ =0 +2e-1 +3e0 +1e0 -> +16e-1", pass},
		{"d64*+ =0 +2e-1 +3e0 +1e0 -> +1600e-3", fail},
		{"d64*+ =0 +1e0 +1e0 +1e-20 -> +1000000000000000e-15 x", pass},
		{"d64*+ > +1e0 +1e0 +1e-20 -> +1000000000000001e-15 x", pass},
		{"d64*+ > +1e0 +1e0 +1e-20 -> +1000000000000001e-15", fail},
		{"d64*- =0 +3e0 +1e0 +3e0 -> +0e0", pass},
		{"d64*- < +3e0 +1e0 +3e0 -> -0e0", pass},
		{"d64*+ =0 +inf +0e0 +1e0 -> Q i", pass},
		{"d64*- =0 +1e0 +1e0 Q -> Q", pass},
		{"d64*- =0 +1e0 +1e0 -inf -> +inf", pass},
		{"d64V =0 +4e0 -> +2e0", pass},
		{"d64V =0 +400e-2 -> +20e-1", pass},
		{"d64V =0 +400e-2 -> +2e0", fail},
		{"d64V =0 +2e0 -> +1414213562373095e-15 x", pass},
		{"d64V =0 +2e0 -> +1414213562373095e-15", fail},
		{"d64V =0 +1e1 -> +3162277660168379e-15 x", pass},
		{"d128V =0 +2E0 -> +1414213562373095048801688724209698E-33 x", pass},
		{"d64V =0 -0e0 -> -0e0", pass},
		{"d64V =0 -1e0 -> Q i", pass},
		{"d64V =0 +inf -> +inf", pass},
		{"d64V > +2e0 -> +1414213562373096e-15 x", "context: math/decimal's functions round TiesToEven only"},
		// Traps: one not taken changes nothing; the inexact trap runs.
		{"d64+ =0 i Q +1e0 -> Q", pass},
		{"d64+ =0 i +1e0 +2e0 -> +3e0", pass},
		{"d64+ < x +1e0 +1e-20 -> +1000000000000000e-15 x", pass},
		{"d64+ < x +1e0 +1e-20 -> +1000000000000001e-15 x", fail},
		{"d64+ =0 i S +1e0 -> # i", "trap: invalid trap taken"},
		{"d64+ =0 xo +9999999999999999e369 +9999999999999999e369 -> +1999999999999999e-206 o", "trap: overflow trap taken"},
		{"d64+ =0 xu +1e-398 +0e0 -> +1e178 u", "trap: underflow trap taken"},
		// Skipped: formats, operations and fields outside the mapping.
		{"b32* 0 +1.0P0 +1.0P1 -> +1.0P1", "format: binary32"},
		{"d32+ =0 +1e0 +2e0 -> +3e0", "format: decimal32"},
		{"d64% =0 +4e0 +3e0 -> +1e0", "op: not mapped"},
		{"d64+ =? +1e0 +2e0 -> +3e0", "context: rounding code unknown"},
		{"d64+ =0 +10000000000000000e0 +0e0 -> +1000000000000000e1", "operand: not representable"},
		{"d64+ =0 +1e370 +0e0 -> +10e369", "operand: not representable"},
		// A zero outside the exponent range is read at the nearest exponent.
		{"d64+ =0 +0e400 +1e0 -> +1e0", pass},
		{"d64* =0 +0e400 +1e0 -> +0e369", pass},
		{"d64* =0 +0e400 +1e0 -> +0e370", "result: not representable"},
		{"d64+ =0 -0e-500 +0e0 -> +0e-398", pass},
		{"d128*+ =0 -0E6145 +0E-6176 -0E-6176 -> -0E-6176", pass},
		{"d64+ =0 +1e0 +2e0 -> +3e-399", "result: not representable"},
		{"d64+ =0 DPD_2238000000000001 +1e0 -> +2e0", "operand: DPD encoding"},
		{"d64+ =0 +1e0 +2e0 -> #", "result: none written"},
		// Skipped: lines the runner cannot read.
		{"d64+ =0 +1e0 +2e0 +3e0", "malformed line: no ->"},
		{"d64+ -> +3e0", "malformed line: no rounding code"},
		{"d64+ =0 +1e0 -> +1e0", "malformed line: not two operands"},
		{"d64*+ =0 +1e0 +2e0 -> +2e0", "malformed line: not three operands"},
		// Two of the three damaged lines of the upstream Cairo files (the
		// third does not begin with an operation and is not a vector).
		{"d128V =0 -> Q i", "malformed line: not one operand"},
		{"d128*+ > +135611477298866693835828130923706###", "malformed line: no ->"},
		// An upstream Cairo vector with a wrong expected result, and the
		// same operation with the correct one.
		{"d64*+ > -5064047626626594E276 +9999999999990028E64 +1E-398 -> -4131706727960463E341 x", "erroneous vector 2010_07_d64_fma_type3.txt:37946"},
		{"d64*+ > -5064047626626594E276 +9999999999990028E64 +1E-398 -> -5064047626621544E356 x", pass},
		{"d64+ =0 +1e0 +2e0 -> +3e0 x junk", "malformed line: fields after"},
		{"d64+ =0 +1e0 +2e0 -> +3e0 q", "malformed line: the flags field"},
		{"d64+ =0 1e0 +2e0 -> +3e0", "malformed line: a decimal"},
	}
	for _, text := range []string{"", "   ", "Decimal floating point tests: a title", "Copyright of IBM Corp. 2007"} {
		if v, ok := parseFPgenLine(text, 1); ok {
			t.Errorf("parseFPgenLine(%q) = %+v, want no vector", text, v)
		}
	}
	v, ok := parseFPgenLine("d128/  >\txu +1e0  +3e0 -> +3e0 xu", 9)
	if !ok || v.line != 9 || v.op != "d128/" || v.round != ">" || v.traps != "xu" ||
		len(v.args) != 2 || v.args[1] != "+3e0" || v.result != "+3e0" || v.flags != "xu" || v.bad != "" {
		t.Errorf("parseFPgenLine with traps = %+v, %v", v, ok)
	}

	targets := []struct {
		name string
		im   impl
	}{{"reference", reference{}}, {"kernel", kernel{}}, {"ubd", ubdKernel{}}}
	if im, ok := vecTargets["operators"]; ok {
		targets = append(targets, struct {
			name string
			im   impl
		}{"operators", im})
	}
	for _, im := range targets {
		for i, c := range cases {
			v, ok := parseFPgenLine(c.line, i+1)
			if !ok {
				t.Errorf("%s: %q: no vector", im.name, c.line)
				continue
			}
			o := evalFPgen(im.im, v)
			switch {
			case o.skip == "kernel: not implemented":
			case o.skip == "reference: the model has no elementary functions" && im.name == "reference":
			case strings.HasPrefix(o.skip, "operators: ") && im.name == "operators":
			case c.want == pass:
				if o.skip != "" || !o.pass {
					t.Errorf("%s: %q: want pass, got skip %q pass %v got %s", im.name, c.line, o.skip, o.pass, o.got)
				}
			case c.want == fail:
				if o.skip != "" || o.pass {
					t.Errorf("%s: %q: want fail, got skip %q pass %v", im.name, c.line, o.skip, o.pass)
				}
			case !strings.HasPrefix(o.skip, c.want):
				t.Errorf("%s: %q: want skip %q, got skip %q pass %v got %s", im.name, c.line, c.want, o.skip, o.pass, o.got)
			}
		}
	}
}

// TestDPDVectors runs IBM's published encoding vectors, ddEncode.decTest
// and dqEncode.decTest, from BID_DECTEST_DIR: each gives a DPD encoding and
// the string it denotes, in one direction or the other. Without the
// directory the test checks a few of their cases.
func TestDPDVectors(t *testing.T) {
	type vec struct{ id, from, to, conds string }
	builtin := map[int][]vec{
		64: {
			{"dece001", "#A2300000000003D0", "-7.50", ""},
			{"dece020", "1234567890123456", "#263934b9c1e28e56", ""},
			{"decd518", "#7fffffffffffffff", "sNaN999999999999999", ""},
			{"decd545", "NaN12345", "#7c000000000049c5", ""},
			{"x", "9.999999999999999E+384", "#77fcff3fcff3fcff", ""},
			{"x", "#0004000000000001", "1E-397", ""},
		},
		128: {
			{"decq035", "1.23E+6144", "#47ffd300000000000000000000000000", "Clamped"},
		},
	}
	dir := os.Getenv(envDecTestDir)
	for _, width := range []int{64, 128} {
		vecs := builtin[width]
		if dir != "" {
			name := map[int]string{64: "ddEncode.decTest", 128: "dqEncode.decTest"}[width]
			f, err := os.Open(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			vecs = nil
			sc := bufio.NewScanner(f)
			for sc.Scan() {
				line, _, _ := strings.Cut(sc.Text(), "--")
				fs := strings.Fields(line)
				if len(fs) < 5 || fs[1] != "apply" || fs[3] != "->" {
					continue
				}
				vecs = append(vecs, vec{fs[0], fs[2], fs[4], strings.Join(fs[5:], " ")})
			}
			f.Close()
			if err := sc.Err(); err != nil {
				t.Fatal(err)
			}
			if len(vecs) < 300 {
				t.Fatalf("%s: only %d vectors", name, len(vecs))
			}
		}
		pass, skip := 0, 0
		for _, v := range vecs {
			if strings.HasPrefix(v.from, "#") && strings.HasPrefix(v.to, "#") {
				// The canonical encoding of a non-canonical one.
				x, want := parseHex(t, width, v.from[1:]), parseHex(t, width, v.to[1:])
				var got bid.Uint128
				if width == 64 {
					got.Lo = bid.DPDFromBID64(bid.BIDFromDPD64(x.Lo))
				} else {
					got = bid.DPDFromBID128(bid.BIDFromDPD128(x))
				}
				if got != want {
					t.Errorf("%s: canonical form of %s is %#016x%016x, want %s", v.id, v.from, got.Hi, got.Lo, v.to)
				} else {
					pass++
				}
				continue
			}
			if strings.HasPrefix(v.from, "#") {
				ok := checkDPDDecode(t, width, v.id, v.from[1:], v.to)
				if ok {
					pass++
				}
				continue
			}
			if strings.Contains(v.conds, "Rounded") || strings.Contains(v.conds, "Inexact") {
				skip++ // the files round half up; the kernel's parser rounds half even
				continue
			}
			if checkDPDEncode(t, width, v.id, v.from, v.to[1:]) {
				pass++
			}
		}
		t.Logf("decimal%d: pass=%d skip=%d of %d", width, pass, skip, len(vecs))
	}
}

// nanForm parses the decTest NaN forms [-][s]NaN[payload].
func nanForm(s string) (neg, signaling bool, payload *big.Int, ok bool) {
	neg = strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	if strings.HasPrefix(strings.ToLower(s), "s") {
		signaling, s = true, s[1:]
	}
	if !strings.EqualFold(s[:min(3, len(s))], "nan") {
		return false, false, nil, false
	}
	payload = new(big.Int)
	if s[3:] != "" {
		if _, ok := payload.SetString(s[3:], 10); !ok {
			return false, false, nil, false
		}
	}
	return neg, signaling, payload, true
}

func parseHex(t *testing.T, width int, h string) bid.Uint128 {
	var x bid.Uint128
	var err error
	if width == 64 {
		x.Lo, err = strconv.ParseUint(h, 16, 64)
	} else if len(h) == 32 {
		if x.Hi, err = strconv.ParseUint(h[:16], 16, 64); err == nil {
			x.Lo, err = strconv.ParseUint(h[16:], 16, 64)
		}
	} else {
		t.Fatalf("bad decimal128 hex %q", h)
	}
	if err != nil {
		t.Fatal(err)
	}
	return x
}

// bidNaN returns the BID NaN with the sign, signaling bit and payload.
func bidNaN(width int, neg, signaling bool, payload *big.Int) bid.Uint128 {
	lo := new(big.Int).And(payload, new(big.Int).SetUint64(^uint64(0))).Uint64()
	hi := new(big.Int).Rsh(payload, 64).Uint64()
	if width == 64 {
		x := bid.NaN64 | lo
		if signaling {
			x |= bid.SignalingBit64
		}
		if neg {
			x |= bid.SignMask64
		}
		return bid.Uint128{Lo: x}
	}
	x := bid.Uint128{Hi: bid.NaN128Hi | hi, Lo: lo}
	if signaling {
		x.Hi |= bid.SignalingBit128Hi
	}
	if neg {
		x.Hi |= bid.SignMask128Hi
	}
	return x
}

func checkDPDDecode(t *testing.T, width int, id, hex, want string) bool {
	t.Helper()
	d := parseHex(t, width, hex)
	var b bid.Uint128
	var text string
	if width == 64 {
		b = bid.Uint128{Lo: bid.BIDFromDPD64(d.Lo)}
		text = string(bid.AppendSci64(nil, b.Lo))
		if !bid.IsCanonical64(b.Lo) {
			t.Errorf("%s: BIDFromDPD64(%s) = %#016x is not canonical", id, hex, b.Lo)
		}
	} else {
		b = bid.BIDFromDPD128(d)
		text = string(bid.AppendSci128(nil, b))
		if !bid.IsCanonical128(b) {
			t.Errorf("%s: BIDFromDPD128(%s) = %#016x%016x is not canonical", id, hex, b.Hi, b.Lo)
		}
	}
	if neg, sig, p, ok := nanForm(want); ok {
		if w := bidNaN(width, neg, sig, p); b != w {
			t.Errorf("%s: BIDFromDPD(#%s) = %#016x%016x, want %s = %#016x%016x", id, hex, b.Hi, b.Lo, want, w.Hi, w.Lo)
			return false
		}
		return true
	}
	if text != want {
		t.Errorf("%s: BIDFromDPD(#%s) is %s, want %s", id, hex, text, want)
		return false
	}
	return true
}

func checkDPDEncode(t *testing.T, width int, id, from, hex string) bool {
	t.Helper()
	want := parseHex(t, width, hex)
	var b bid.Uint128
	if neg, sig, p, ok := nanForm(from); ok {
		b = bidNaN(width, neg, sig, p)
	} else if width == 64 {
		x, _ := bid.Parse64(from, bid.RoundTiesToEven)
		b = bid.Uint128{Lo: x}
	} else {
		b, _ = bid.Parse128(from, bid.RoundTiesToEven)
	}
	var got bid.Uint128
	if width == 64 {
		got = bid.Uint128{Lo: bid.DPDFromBID64(b.Lo)}
	} else {
		got = bid.DPDFromBID128(b)
	}
	if got != want {
		t.Errorf("%s: DPDFromBID(%s) = %#016x%016x, want #%s", id, from, got.Hi, got.Lo, hex)
		return false
	}
	return true
}
