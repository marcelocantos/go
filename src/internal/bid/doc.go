// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package bid is the decimal floating-point kernel shared by the runtime,
// the compiler and the standard library.
//
// It follows the decimal arithmetic of IEEE 754-2019, with the divergences
// stated below: the decimal64 and decimal128 interchange formats in their
// binary integer decimal (BID) encoding (clause 3.5.2) and the operations
// of clauses 5 and 9 that the language and its libraries need. It does not
// claim conformance to the standard, which also requires operations this
// package omits, such as the is754version2019 predicate of clause 5.7.1,
// just as Go's float64 arithmetic does not. The package operates on bit patterns only: a decimal64
// value is a uint64 and a decimal128 value is a [Uint128], exactly as
// runtime/softfloat64.go operates on the bit patterns of float64 and
// float32. No decimal-typed value appears in any signature, so the package
// compiles with a toolchain that does not know the decimal types; that is
// what lets the runtime, cmd/compile (through the cmd/dist bootstrap) and
// the standard library all import one implementation.
//
// The bit patterns here are BID encodings, except where a function says it
// takes the UBD layout of decimal128 ("The UBD kernel"). A value of a
// decimal type in memory is not a BID encoding. A decimal64 is its encoding
// XORed with [Zero64], so that all bits clear is the zero value 0E+0, the
// result of converting the integer 0. A decimal128 is held in the UBD
// layout, whose all bits clear is already +0E+0. Callers convert at the
// boundary: cmd/compile for operators and constants, the runtime for
// hashing and printing, and math/decimal's BID and DPD codecs for everyone
// else. Math's bits functions do not convert: they return the stored words
// as they are.
//
// On linux/ppc64le, whose decimal floating-point unit works on the densely
// packed decimal (DPD) encoding, the memory form is the DPD encoding XORed
// with [DPDZero64] or [DPDZero128Hi] instead, and the compiler lowers the
// operators to the hardware's instructions. [DPDFromBID64], [BIDFromDPD64]
// and their decimal128 forms convert at the boundary there: the exported
// functions and every wire format stay BID on every target.
//
// Every exported function that works at one width is width-suffixed:
// Add64 operates on decimal64 bit patterns and Add128 on decimal128 bit
// patterns. [Widen] and [Narrow], which go between the widths, are the
// exceptions. How the two widths share an implementation is an internal
// matter that this API does not decide.
//
// This documentation is the contract of the package. It fixes, for every
// operation, the result on every input, including the exceptional cases of
// IEEE 754-2019 clause 7, before any operation is implemented; the test
// oracle and the implementation are both written against it. Where the
// standard fixes an answer the clause is cited. Where the standard leaves
// latitude or is silent the choice is stated and, when it follows the
// General Decimal Arithmetic specification (Cowlishaw,
// http://speleotrove.com/decimal/decarith.html, called GDA below, the
// source of IBM's published vectors), that is said. Every deliberate departure
// from either document is marked "Divergence". Per-function comments
// describe what a function computes and point here; a rule lives in one
// place only.
//
// Citations are to IEEE 754-2019, a minor revision of IEEE 754-2008. A
// clause cited here that exists in both editions has the same number in
// both, and the cited content is the same in both except in three places.
// Minimum and maximum: 754-2019 deleted minNum and maxNum from clause
// 5.3.1 and recommends the minimum and maximum of clause 9.6 instead, with
// a different NaN and signed-zero rule (see "Minimum and maximum"). The
// ordering of NaNs in totalOrder: 754-2019 relaxed it (see "Comparisons and
// ordering"). roundTiesToEven: 754-2019 extended clause 4.3.1 to the case
// where both nearest values are odd, which cannot arise in decimal64 or
// decimal128, where of two adjacent values one always has an even
// coefficient. The contract and its conformance suite were first written
// from the text of 754-2008, and the published vectors were written
// against 754-2008.
//
// # Invariants
//
// Every function in this package keeps the following invariants, and a
// change to any of them is a change to this contract.
//
//   - No allocation. No function allocates. Functions that produce text
//     append to a caller-supplied buffer; [MaxLen64] and [MaxLen128]
//     bound what they append.
//   - No panic on any input. Every bit pattern of a uint64 or a Uint128
//     is a valid operand, including non-canonical encodings, signaling
//     NaNs and NaNs with payloads, and every function returns a result for
//     it. A [RoundingDirection] value outside the seven defined directions
//     behaves as [RoundTiesToEven].
//   - No mutable global state. The package has no variables that are
//     written after initialization. Static tables are permitted.
//   - Exactly one rounding per operation. Every operation computes its
//     result exactly, or with an exact sticky bit, and that intermediate
//     reaches the encoding through the shared rounding implementation. No operation
//     rounds an intermediate and then rounds again, and no two operations
//     carry their own rounding logic. The exported [Round64] and
//     [Round128] are that routine's entry points for callers that already
//     hold an exact value in parts. The implementation has three parts that
//     this rule covers and one copy outside the package that it does not:
//     round64, the general routine; roundFinite64, the part of it for a
//     coefficient already within the format, which Quantize and
//     RoundToIntegral enter directly; roundFace64, the one named exception
//     (see "Face-value rounding"), each with its UBD form for decimal128
//     (ubdRound128, ubdRoundFinite128, ubdRoundFace128); and, in
//     cmd/compile, the rounding decision that ssagen's bid_round.go writes
//     out in integer SSA for quantizing and integral rounding of word
//     coefficients on arm64 and amd64. The first three take the increment
//     from roundInc; the compiler's copy is the same decision in integers,
//     and TestCompiledRounding checks its results against the reference
//     model's.
//   - Non-canonical encodings read as their canonical value. An encoding
//     whose coefficient field exceeds [MaxCoeff64] or 10^34 - 1
//     ([MaxCoeff128Hi], [MaxCoeff128Lo]) is read as a zero with the
//     encoded sign and exponent; an infinity or NaN with non-zero reserved
//     bits is read as that infinity or NaN (IEEE 754-2019 clause 3.5.2).
//     Every operation that computes a value returns a canonical encoding.
//     The only functions that return a non-canonical encoding are the
//     sign operations [Neg64], [Abs64] and [CopySign64] (and the
//     decimal128 forms), which copy the bits of their operand; see "Sign
//     operations".
//   - NaNs propagate, quietly. A NaN operand gives a NaN result that is
//     that operand made quiet, with its sign and its payload, as IEEE
//     754-2019 clause 6.2.3 recommends and as float64 arithmetic does;
//     "NaN results" says which operand when there are several, and which
//     operations propagate. A NaN that an operation creates from operands
//     that are not NaNs (an invalid operation, clause 7.2) is the
//     canonical positive quiet NaN: [NaN64], or the decimal128 whose high
//     word is [NaN128Hi] and whose low word is zero. No operation returns
//     a signaling NaN except the sign operations, which copy bits,
//     [SignalingNaNWithPayload64] and [SignalingNaNWithPayload128], whose
//     result is one by definition, and Parse of an "snan" word. Infinities keep their sign. Divergence: IEEE 754-2019 clause 7.2
//     item a and GDA both signal invalid operation for a signaling NaN
//     operand; this package makes it quiet and reports nothing (see
//     "Conditions").
//
// # Rounding directions
//
// Every operation that can be inexact takes a [RoundingDirection]
// parameter, one of the five rounding-direction attributes of IEEE 754-2019
// clause 4.3 or the round-up and round-05up directions of the General
// Decimal Arithmetic specification:
//
//	Direction            IEEE 754-2019 attribute   Clause   Rounds to
//	RoundTiesToEven      roundTiesToEven           4.3.1    nearest; ties to the even coefficient
//	RoundTiesToAway      roundTiesToAway           4.3.1    nearest; ties away from zero
//	RoundTowardZero      roundTowardZero           4.3.2    the representable value nearest to and no greater in magnitude
//	RoundAwayFromZero    (none; GDA round-up)      -        the representable value nearest to and no less in magnitude
//	RoundTowardNegative  roundTowardNegative       4.3.2    the representable value nearest to and no greater than the exact value
//	RoundTowardPositive  roundTowardPositive       4.3.2    the representable value nearest to and no less than the exact value
//	Round05Up            (none; GDA round-05up)    -        as RoundTowardZero, but away from zero when that value's last digit is 0 or 5
//
// RoundAwayFromZero is RoundTowardZero's mirror: it rounds every inexact
// magnitude up, which is how fees and taxes are often specified ("round up
// to the next cent"). IEEE 754-2019 does not define it, but math/big's
// RoundingMode, the General Decimal Arithmetic specification, Java, Python
// and SQL do, and an overflow in it delivers the infinity, as in the
// nearest modes.
//
// Round05Up rounds so that a second rounding is safe: an inexact result
// never ends in 0 or 5, so a value rounded in it to at least one more digit
// than a later rounding keeps, in any direction, rounds there as the exact
// value would have, once. IEEE 754-2019 does not define it; GDA, Python's
// decimal (ROUND_05UP) and IBM's decimal hardware ("round to prepare for
// shorter precision") do. Its overflow delivers the largest finite value,
// as round-down's does, and its value is 6. A conversion to a binary
// floating-point format, which has no decimal last digit, rounds to odd in
// it: an inexact result takes the neighbor whose last bit is 1, the binary
// form of the same rule, with the same overflow.
//
// The first six values and their order are math/big's. A RoundingDirection
// outside the seven behaves as RoundTiesToEven; it is not an error.
// The language operators round to nearest, ties to even, and nothing else
// (language proposal design decision 4); the runtime passes the constant
// [RoundTiesToEven]. The mode is a parameter rather than a global attribute
// because Go has no dynamic rounding state, because directed rounding is
// how the standard library exposes the round-half-away and directed
// functions that financial code asks for, and because the oracle that
// proves this package tests every operation under every mode. Operations
// that are always exact (remainder, modulo, reduce, sign operations,
// comparisons, widening, conversion of an integer to decimal128) take no
// mode.
//
// # Conditions
//
// IEEE 754-2019 clause 7 defines five exceptions. This package delivers
// the clause 7 default result for each. Divergence: clause 7.1 requires
// that each exception also raise a status flag the program can test and
// clear; this package has no flags, as Go's binary floating point has
// none. Arithmetic,
// Widen, Narrow, the conversions from integers and the Float conversions
// return a value and nothing else; the caller cannot learn whether it was
// exact. The three families of conversion where the caller must act on the
// outcome, Parse64 and Parse128, the integer conversions Int64From64 and
// its relatives, and the rounding routine Round64 and Round128, return a
// [Status] alongside the result. Status is a bit set over these flags:
//
//	Status     IEEE 754-2019 exception   Clause   Default result delivered
//	Invalid    invalid operation         7.2      the canonical quiet NaN; for an integer result, see "Integer conversions"
//	(none)     division by zero          7.3      the infinity with the exclusive-or of the operand signs
//	Overflow   overflow                  7.4      an infinity or the largest finite magnitude, by mode; see "Overflow"
//	Underflow  underflow                 7.5      the rounded subnormal or zero; see "Underflow and subnormal results"
//	Inexact    inexact                   7.6      the rounded result
//	Syntax     (none)                    -        the canonical quiet NaN; the string is not in the accepted grammar
//
// Overflow and Underflow are always accompanied by Inexact (clauses 7.4
// and 7.5; a result that is tiny but exact reports nothing). Invalid and
// Syntax are always reported alone. Exact is the zero Status.
//
// No function reports Invalid for a NaN operand of an arithmetic
// operation, because arithmetic reports nothing, and no function reports
// Invalid because an operand is signaling rather than quiet. The only
// source of Invalid is the conversion of a NaN or an infinity to an
// integer. Divergence: GDA's Clamped, Rounded, Subnormal, Division
// impossible and Division undefined conditions have no counterpart;
// Division undefined is a NaN result with no flag, and the operations
// that GDA refuses with Division impossible succeed here (see
// "Remainder and modulo").
//
// # Values, cohorts and the character form
//
// A finite decimal value is (-1)^sign × coefficient × 10^exponent with the
// coefficient an integer of at most Precision digits and the exponent in
// [MinExp, MaxExp] (IEEE 754-2019 clause 3.3, parameters in Table 3.6;
// the constants are in encoding.go). Q(x) denotes the exponent of a finite
// x. The members of a cohort (clause 2.1) are the encodings of one
// non-zero value with different exponents, such as 1.5, 1.50 and 1.500;
// they are equal under every comparison and differ under TotalOrder,
// SameQuantum, Append and the exponent rules below. Every zero with a given
// sign is one cohort too, with exponents over the whole range.
//
// The character form used throughout this documentation and produced by
// AppendSci64 and AppendSci128 is the to-scientific-string form of GDA. IEEE
// 754-2019 clause 5.12 requires a conversion to character form that is
// exact and preserves the quantum, and GDA's form meets it; the standard
// fixes no particular notation. For a finite value, the coefficient is
// written with all its digits and the adjusted exponent a = Q(x) +
// (digits - 1) is computed. If Q(x) <= 0 and a >= -6 the value is written
// in plain notation: the coefficient digits with a decimal point inserted
// -Q(x) digits from the right, padded on the left with "0." and zeros as
// needed, and no point at all when Q(x) = 0. Otherwise it is written in
// exponential notation: the first coefficient digit, a point and the
// remaining digits (no point when there is one digit), then "E", the sign
// of a (always written) and the decimal digits of |a|. A zero coefficient
// is written as the single digit 0. A negative sign is written first.
// Infinities are "Infinity" and "-Infinity". A NaN is written as in GDA:
// "-" when its sign is negative, "sNaN" when it is signaling and "NaN"
// otherwise, then its payload in decimal digits without leading zeros,
// omitted when it is zero ("NaN", "-sNaN", "NaN42"). Clause 5.12.1 asks for
// "nan" or "snan" in some case with an optional sign, and leaves the form
// of a payload suffix to the language, provided that the form written is
// read back. The form preserves the exponent, and a NaN's sign, signaling
// bit and payload, so Parse reads every canonical encoding back to the
// same bit pattern:
//
//	Coefficient  Exponent  Written       Coefficient  Exponent  Written
//	150          -2        1.50          0            0         0
//	15           2         1.5E+3        0            -2        0.00
//	123          0         123           0            1         0E+1
//	123          1         1.23E+3       0            -398      0E-398
//	1            -6        0.000001      1            -7        1E-7
//	10           369       1.0E+370      12345        -7        0.0012345
//
// # Exponent of a result
//
// IEEE 754-2019 clause 5.2 fixes the exponent of a decimal result through
// the preferred exponent of each operation. If the result is exact and
// the cohort of the exact value contains a member with the preferred
// exponent, that member is the result; if it does not, the member whose
// exponent is closest to the preferred exponent is the result. If the
// result is inexact, the result is the cohort member of the rounded value
// with the least possible exponent, so that its coefficient has Precision
// digits (fewer only when the result is subnormal, whose exponent is
// MinExp). Two operations have a fixed rather than a preferred exponent:
// Quantize, whose result has the exponent of its second operand (clause
// 5.3.2), and RoundToIntegral, whose result has exponent max(Q(x), 0)
// whether or not a fraction was discarded (clause 5.2 lists this value;
// GDA defines round-to-integral-exact as quantize by 1E+0 when Q(x) < 0).
// The preferred exponents are:
//
//	Operation                  Preferred exponent              Source
//	Add, Sub                   min(Q(x), Q(y))                 clause 5.2
//	Mul                        Q(x) + Q(y)                     clause 5.2
//	Div                        Q(x) - Q(y)                     clause 5.2
//	FMA                        min(Q(x) + Q(y), Q(z))          clause 5.2
//	Rem                        min(Q(x), Q(y)); always exact   clause 5.2
//	Mod                        min(Q(x), Q(y)); always exact   GDA remainder (not an IEEE operation)
//	RoundToIntegral            max(Q(x), 0), fixed             clause 5.2
//	Quantize                   Q(y), fixed                     clause 5.3.2
//	Reduce                     the largest exponent at most    GDA reduce (not an IEEE operation)
//	                           MaxExp at which the value is
//	                           representable; 0 for a zero
//	Widen, Narrow              Q(x)                            clause 5.2, convertFormat
//	Int64To*, Uint64To*        0                               clause 5.2, convertFromInt
//	Float64To*, Float32To*     0, the least if inexact         clause 5.4.2; see "Binary floating-point conversions"
//	Parse                      the exponent the numeral        clause 5.12.2 with clause 5.2
//	                           denotes: its exponent part
//	                           less its fraction digits
//	Min, Max                   Q of the operand returned       this package, for minimum and maximum of clause 9.6
//	Round                      the exp argument                this package
//	Quantum                    Q(x), fixed                     clause 5.3.2
//	Payload                    0, fixed                        clause 9.7
//	NaNWithPayload,            0 for the +0 that refuses a     clause 9.7
//	  SignalingNaNWithPayload  payload
//
// Exponent clamping. An exact result whose exponent under the rule above
// would exceed MaxExp is encoded with exponent MaxExp and a coefficient
// padded with trailing zeros whenever the padded coefficient fits in
// Precision digits; it is exact, it does not overflow and it reports
// nothing (GDA calls this fold-down and signals Clamped; IEEE 754-2019
// clause 7.4 defines overflow by magnitude, so a value no larger than the
// largest finite value never overflows). An exact result whose exponent
// would be below MinExp is likewise encoded at MinExp with the coefficient
// divided by the corresponding power of ten when that division is exact;
// otherwise the result is inexact and rounds at MinExp (see "Underflow
// and subnormal results"). A zero result takes the exponent the rule
// gives, clamped into [MinExp, MaxExp]: 0E+400 is encoded as 0E+369 in
// decimal64, and 0E-500 as 0E-398, exactly and with no report (GDA
// signals Clamped). In other words, every exact result is the unique
// encoding of its value whose exponent is closest to the preferred
// exponent among the encodings the format has.
//
// Division of a finite x by an infinity has no preferred exponent in
// clause 5.2, since Q(∞) is undefined. The result is a zero with exponent
// MinExp, the sign being the exclusive-or of the operand signs. This is
// the limit of Q(x) - Q(y) as the divisor grows without bound, after
// clamping, and it is what GDA's reference implementation and its
// ddDivide test vectors produce (1 / Infinity is 0E-398 in decimal64); the
// GDA text itself does not state it.
//
// Remainder of a finite x by an infinity is x unchanged, with x's
// exponent (clause 5.3.1).
//
// # Sign of a result
//
// IEEE 754-2019 clause 6.3 fixes the sign of every result that is not a
// NaN; the sign of a NaN result is that of the NaN operand it propagates,
// or positive for a NaN an invalid operation creates (see "NaN results").
//
//   - A non-zero sum or difference has the sign of its value.
//   - An exact zero sum or difference of operands with opposite signs
//     (for Add) or like signs (for Sub) is +0 under RoundTiesToEven,
//     RoundTiesToAway, RoundTowardZero and RoundTowardPositive, and -0 under
//     RoundTowardNegative. x + x and x - (-x) keep the sign of x even when x is
//     a zero, under every mode: Add64(-0, -0, m) is -0 and Add64(0, 0,
//     RoundTowardNegative) is 0.
//   - A product or quotient, including a zero or infinite one, has the
//     exclusive-or of the operand signs: Mul64(-0, 5, m) is -0 and
//     Div64(0, -2, m) is -0.
//   - FMA64(x, y, z) takes the sign that adding the exact product x × y to
//     z would give under the rules above, with the exact product's sign
//     being the exclusive-or of the signs of x and y. FMA64(-0, 5, -0, m)
//     is -0 (a sum of like signs) and FMA64(2, 3, -6, m) is +0 except
//     under RoundTowardNegative.
//   - Rem, Mod, RoundToIntegral, Quantize, Reduce, Widen, Narrow, Parse,
//     the integer-to-decimal and binary-to-decimal conversions and Round
//     give their result the sign of the (first or only) operand, including
//     a zero result: Rem64(-6, 3) is -0 and RoundToIntegral64(-0.4, m) is
//     -0 in every mode. Clause 5.3.1 fixes the sign of a zero remainder as
//     that of x; GDA's remainder agrees.
//   - An inexact result that rounds to zero keeps the sign of the exact
//     result: Mul64(-1E-200, 1E-199, RoundTiesToEven) is -0E-398, and
//     Parse64("-1E-399", RoundTiesToEven) is -0E-398.
//   - Min and Max return one operand with its sign; -0 is less than +0
//     for them (see "Minimum and maximum").
//   - An infinity produced by overflow or by division by zero has the sign
//     the rules above give the exact or intermediate result.
//
// # Overflow
//
// A result overflows when the value it would round to under the mode
// with an unbounded exponent range exceeds the largest finite magnitude
// of the format, 9.999999999999999E+384 for decimal64 and
// 9.999999999999999999999999999999999E+6144 for decimal128 (IEEE 754-2019
// clause 7.4). Overflow is thus decided after rounding: under RoundTowardZero,
// 99999999999999995E+368 rounds to 9999999999999999E+369 and does not
// overflow, while under RoundTiesToEven it rounds to 1E+385 and does. A
// value with an exponent above MaxExp that is no larger than the largest
// finite value does not overflow; it is padded (see "Exponent of a
// result"). The default result is fixed by clause 7.4 per mode and per
// the sign of the intermediate result:
//
//	Direction            Positive overflow                  Negative overflow
//	RoundTiesToEven      +Infinity                          -Infinity
//	RoundTiesToAway      +Infinity                          -Infinity
//	RoundTowardZero      largest finite value               negative of the largest finite value
//	RoundTowardPositive  +Infinity                          negative of the largest finite value
//	RoundTowardNegative  largest finite value               -Infinity
//	RoundAwayFromZero    +Infinity                          -Infinity
//	Round05Up            largest finite value               negative of the largest finite value
//
// Status-returning functions report Inexact|Overflow. Arithmetic returns
// the result and reports nothing. GDA's overflow table (its Overflow
// condition, under round-half-even, round-half-up, round-down,
// round-ceiling and round-floor, with round-up as the infinity and
// round-05up as round-down) is the same.
//
// # Underflow and subnormal results
//
// A non-zero finite value whose magnitude is below 10^Emin (1E-383 for
// decimal64, 1E-6143 for decimal128) is subnormal; its coefficient has
// fewer than Precision digits at exponent MinExp, and like any value it
// may be encoded at any exponent of its cohort (IEEE 754-2019 clause 3.3):
// 1E-390 is a subnormal decimal64 with coefficient 1 and exponent -390.
// An inexact subnormal result is encoded at MinExp, as the inexact-result
// rule gives. A result is tiny when its exact value, before any rounding, is
// non-zero and below 10^Emin in magnitude. Clause 7.5 fixes tininess
// detection before rounding for decimal formats (it leaves the choice to
// the implementer for binary formats only), and GDA's Subnormal
// condition is defined the same way, so the published IBM vectors apply. A
// tiny result is rounded at exponent MinExp in the given mode, and may
// round to a subnormal, to zero or up to 10^Emin itself. Under clause 7.5
// default handling the Status-returning functions report Inexact|Underflow
// when the result is tiny and the rounding was inexact, and nothing when
// a tiny result is exact: 1E-398 is an exact subnormal and Parse64 reports
// Exact for it. A tiny result that rounds up to the normal 10^Emin still
// reports Inexact|Underflow, because tininess is judged before rounding.
// Arithmetic returns the rounded result and reports nothing.
//
// A result that rounds to zero from a non-zero exact value has exponent
// MinExp (the least possible exponent, as for every inexact result) and
// the sign of the exact value: 0E-398 or -0E-398 in decimal64. Under
// RoundTowardPositive a positive tiny value never rounds to zero but to 1E-398
// at least, and symmetrically for RoundTowardNegative and negative values.
//
// # NaN and infinity operands
//
// Any NaN operand, quiet or signaling, makes the result of an arithmetic
// operation, a rounding, a quantize, a reduce, a min or max, or a format
// conversion between the decimal widths a NaN: that operand made quiet,
// as "NaN results" says (clause 6.2). It makes an integer conversion
// report Invalid. Comparisons treat a NaN as unordered (see "Comparisons
// and ordering"). Infinities follow clause 6.1: an operation
// with an infinite operand whose exact result is an infinity returns that
// infinity, exactly. The invalid operations, which return the canonical
// quiet NaN, are those of clause 7.2 (items b to h) that the package's
// operations can meet:
//
//	Operation           Invalid when                                        Clause
//	Add, Sub            the infinities cancel: ∞ + (-∞), ∞ - ∞                7.2 d
//	Mul                 0 × ∞ or ∞ × 0                                      7.2 b
//	Div                 0 / 0 or ∞ / ∞                                      7.2 e
//	FMA                 x × y is 0 × ∞, or the exact product is an           7.2 c, d
//	                    infinity and z the opposite infinity
//	Rem, Mod            x is an infinity, or y is a zero                    7.2 f; GDA remainder, Division undefined
//	Quantize            exactly one operand is an infinity, or the result   7.2 h; clause 5.3.2
//	                    coefficient would exceed Precision digits
//	Int64From*, ...     x is a NaN or an infinity (Status Invalid)          clause 5.8
//
// Everything else with infinities is defined: ∞ + x, ∞ × x (x non-zero),
// ∞ / x and x / 0 (x finite non-zero, clause 7.3) give a signed infinity;
// x / ∞ gives a signed zero (see "Exponent of a result"); Rem64(x, ∞) and
// Mod64(x, ∞) give x for finite x (clause 5.3.1); Quantize64(±∞, ±∞) gives
// the infinity x (clause 5.3.2; GDA quantize); RoundToIntegral, Reduce,
// Widen and Narrow return an infinity unchanged. Mod64 is not an IEEE
// operation; its special cases are those of Rem64, which agrees with GDA's
// remainder. Clause 7.2 item c makes it implementation-defined whether
// FMA64(0, ∞, qNaN) signals invalid; here the result is the qNaN, as for
// any NaN operand, and nothing is signaled.
//
// # NaN results
//
// IEEE 754-2019 clause 6.2.3 recommends that an operation with a NaN
// operand return a NaN carrying the payload of an input NaN; GDA requires
// it, and float64 arithmetic does it on the common hardware. This package
// does it in every operation of the previous section, so that a decimal
// NaN behaves like a float64 NaN: an operation returns its NaN operand
// made quiet, with the operand's sign and payload.
//
//   - Which operand. When several operands are NaNs the result comes from
//     the first signaling NaN in operand order (x, y, z) if there is one,
//     and otherwise from the first NaN. This is GDA's rule, which IBM's
//     published vectors check, and the rule float64 addition,
//     multiplication, division and min follow on arm64. Clause 6.2.3
//     leaves the choice open. Divergence: Intel's library propagates the
//     first NaN whether or not a later one is signaling, and for FMA
//     looks at z first; float64 FMA on arm64 looks at z, then y, then x.
//   - Making it quiet. The result has the operand's sign, the signaling
//     bit clear, the reserved bits of the combination field clear, and
//     the operand's payload, the integer in its trailing significand
//     field (the low 50 bits of a decimal64; the low 46 bits of the high
//     word and the whole low word of a decimal128). A payload of
//     10^(Precision-1) or more is non-canonical (clause 3.5.2) and
//     becomes zero, so the result is canonical.
//   - Sub. Sub64(x, y) is Add64(x, Neg64(y)) for every y but a NaN: a NaN
//     y propagates with its own sign, as it does in float64 subtraction
//     and in GDA.
//   - Widen and Narrow keep the payload's integer value. Every decimal64
//     payload fits decimal128; a decimal128 payload of 10^15 or more does
//     not fit decimal64 and becomes zero. Divergence: Intel's library
//     scales a payload by 10^18 between the widths instead.
//   - Created NaNs. The invalid operations of the previous section's table,
//     whose operands are not NaNs, return the canonical positive quiet
//     NaN, as does a Quantize whose coefficient would not fit.
//   - Payload operations. Payload64 and Payload128 are getPayload, and
//     NaNWithPayload64, SignalingNaNWithPayload64 and their decimal128
//     forms are setPayload and setPayloadSignaling, of IEEE 754-2019
//     clause 9.7, which recommends them. The payload they read and write is
//     the integer value above, so that a payload means the same number in
//     both widths and Widen and Narrow keep it under the rules already
//     given. Payload returns the payload of a NaN, quiet or signaling and of
//     either sign, as the decimal value p × 10^0 with a positive sign; a
//     non-canonical payload reads as 0. For an operand that is not a NaN it
//     returns -1 × 10^0, the value clause 9.7 recommends; clause 9.7 lets an
//     implementation choose another, and this package chooses -1 because no
//     payload is negative. NaNWithPayload returns the positive quiet NaN,
//     and SignalingNaNWithPayload the positive signaling NaN, whose payload
//     is the value of the operand when that value is an integer in [0,
//     10^(Precision-1)), the canonical payloads; the exponent of the
//     operand does not matter (5E+1 and 50.0 both give payload 50), and a
//     zero of either sign gives payload 0. Every other operand (a fraction,
//     a negative non-zero value, an integer of 10^(Precision-1) or more, an
//     infinity or a NaN) gives +0 with exponent 0, as clause 9.7 requires.
//     That -0 is admissible and that 0 is a payload of a signaling NaN are
//     this package's choices: clause 9.7 leaves the set of admissible
//     payloads to the implementation, and in the decimal formats the
//     signaling bit is separate from the payload, so a signaling NaN with
//     payload 0 is not an infinity as it would be in binary. The results
//     are canonical, and Payload(NaNWithPayload(p)) is p at exponent 0 for
//     every admissible p. SignalingNaNWithPayload is, with the sign
//     operations and Parse of an "snan" word, the only function that
//     returns a signaling NaN.
//
// Not propagated: the conversions between binary and decimal floating
// point (a NaN of either radix converts to the canonical quiet NaN of the
// other; see "Binary floating-point conversions") and Append, Go's form
// (every NaN is "NaN"). TotalOrder and Key read no payload (see
// "Comparisons and ordering"). The sign operations copy bits and so keep
// a payload and a signaling bit unchanged. Min and Max propagate as
// above. AppendSci writes a NaN's sign, signaling bit and payload, and
// Parse reads them back ("Values, cohorts and the character form").
// Divergence: clause 6.2.3 also recommends propagation across the
// conversions between radices; this package leaves those NaNs canonical.
//
// # Remainder and modulo
//
// Rem64(x, y) is the IEEE remainder of clause 5.3.1: x - y × n with n the
// integer nearest x / y, and even when x / y is halfway between two
// integers. Mod64(x, y) is x - y × trunc(x / y), the decimal analogue of
// Go's % operator and the remainder operation of GDA. Both are exact for
// every pair of finite operands: the result is an integer multiple of
// 10^min(Q(x), Q(y)) with magnitude at most |y| / 2 (Rem) or below |y|
// (Mod), so its coefficient at that exponent has no more digits than the
// larger operand's, whatever the magnitude of the quotient. Neither takes
// a RoundingDirection. A zero result has the sign of x. Divergence from GDA: GDA's
// remainder and remainder-near refuse with Division impossible when the
// integer quotient would have more than Precision digits (GDA notes this
// as its own deviation from IEEE 754); this package computes the exact
// remainder for any quotient, as clause 5.3.1 requires. IBM vectors
// that expect Division impossible are out of scope.
//
// # Division to a quantum
//
// QuoQuantize64(x, y, q, mode) is x / y rounded once, in mode, to the
// exponent of q: Quantize64 of the exact quotient. It is not an IEEE
// 754-2019 operation. It is the division of fixed-scale decimal arithmetic,
// SQL's division to a column's scale and Java's
// BigDecimal.divide(divisor, scale, mode), and with q = 1 and RoundTowardZero
// it is GDA's divide-integer. Div64 followed by Quantize64 computes the
// same thing with two roundings, and the first can move a quotient onto
// the tie the second decides: 2.009999999999999 / 2 is 1.0049999999999995,
// which Div64 rounds to 1.005000000000000 and Quantize64 then rounds half
// up to 1.01, where the quotient itself rounds to 1.00. QuoQuantize64
// rounds the exact quotient and gives 1.00.
//
// The result has the exponent of q and the sign of x / y; the sign and
// coefficient of q are ignored, as Quantize64 ignores y's. When the rounded
// coefficient has more than Precision digits at that exponent, the result
// is NaN, as for Quantize64; the exponent is never adjusted, so nothing
// overflows or clamps. The special cases are those of dividing and then
// quantizing: ∞ / ∞, 0 / 0 and a finite non-zero x / 0 with a finite q are
// invalid, and give NaN; x / ∞ is a zero, which a finite q gives its
// exponent; ±∞ / y and x / 0 with an infinite q are infinities; and a
// finite quotient with an infinite q is invalid. A NaN operand gives the
// result of "NaN results" for the three operands x, y and q, in that order.
//
// # Sign operations
//
// Neg64, Abs64 and CopySign64 are the negate, abs and copySign operations
// of IEEE 754-2019 clause 5.5.1. They operate on the sign bit alone and on
// every encoding alike: they do not canonicalize, they do not quiet a
// signaling NaN, they do not clear a payload, and they never signal. They
// are the one exception to "every result is canonical", and with
// SignalingNaNWithPayload the exceptions to "no operation returns a
// signaling NaN"; a caller that needs a canonical result passes
// the output through an arithmetic operation. Append writes every NaN as
// "NaN", so Go's form does not show the sign a sign operation gives a NaN;
// AppendSci, TotalOrder and Signbit do.
//
// # Comparisons and ordering
//
// Equal64, Less64, LessEqual64 and Compare64 are the quiet comparison
// predicates of IEEE 754-2019 clauses 5.6.1 and 5.11. They compare values,
// not encodings: every member of a cohort is equal to every other, +0
// equals -0, and a non-canonical encoding compares as the value it reads
// as. A NaN operand, quiet or signaling, is unordered: Equal, Less and
// LessEqual return false and Compare returns (0, false). No exception is
// exposed; the signaling predicates of the standard differ only in what
// they signal. Infinities compare as the clause 6.1 values: -∞ is below
// every finite value and +∞ above.
//
// TotalOrder64 is the totalOrder predicate of clause 5.10 on values and
// encodings: -NaN precedes -∞, which precedes the negative finite values
// in decreasing magnitude, then -0, then +0, the positive finite values,
// +∞ and +NaN. Two members of one cohort are ordered by exponent: for
// positive values the smaller exponent precedes (1.0 precedes 1), for
// negative values the larger exponent precedes (-1 precedes -1.0). A
// non-canonical encoding orders as the canonical value it reads as. A NaN
// operand is ordered by sign, signaling kind and payload: positive signaling
// precedes positive quiet, and within one kind the smaller canonical payload
// precedes; negative NaNs reverse that order. Non-canonical payloads read as
// zero. This is the implementation-defined payload order of clause
// 5.10(d)(iii). TotalOrder128 still orders BID NaNs of one sign equally;
// UBDTotalOrder128 provides full clause 5.10(d) ordering for decimal128.
//
// SameQuantum64 (clause 5.7.3) is true when both operands are finite with
// the same exponent, both are infinities, or both are NaNs, and false
// otherwise. Key64 is the hash key described at [Key].
//
// Quantum64 is the quantum operation of clause 5.3.2, which IEEE 754-2019
// added and recommends for the decimal formats: for a finite x it is
// 1 × 10^Q(x), the value of one unit in the last place of x, with the
// exponent of x. Its sign is positive whatever the sign of x, and for an
// infinity of either sign the result is +∞. For a NaN the result is that
// NaN made quiet, as "NaN results" says for every operation of the
// package. The sign of the result and the propagation of a NaN's payload
// are this package's choices where the summary of the revision states no
// rule; they agree with Intel's library, whose vectors check the finite
// and infinite cases. Quantum of a zero is the quantum of its exponent
// (Quantum64(0.00) = 0.01) and of a non-canonical encoding the quantum of
// the zero it reads as. The result is always exact and representable,
// since every exponent in [MinExp, MaxExp] has the coefficient 1, and
// Quantize64(x, Quantum64(y), m) = Quantize64(x, y, m) for finite y.
//
// # Minimum and maximum
//
// Min64 and Max64 are the minimum and maximum operations of IEEE 754-2019
// clause 9.6, which are also the Go built-ins min and max for decimal
// values. If either operand is a NaN the result is a quiet NaN; otherwise
// the result is the lesser (greater) operand by value, with -0 less than
// +0. These are the NaN and signed-zero rules of clause 9.6, which differ
// from those of IEEE 754-2008's minNum and maxNum (clause 5.3.1 of that
// edition, deleted in 754-2019), and from GDA's min and max, which return
// the number when only one operand is a NaN.
//
// The rest is this package's choice. The NaN returned is the operand
// "NaN results" chooses, made quiet. Of two operands equal in value and
// sign, two members of one cohort, the result is the one totalOrder
// (clause 5.10) puts first for Min and last for Max: for positive values
// the smaller exponent first, for negative values the larger, so
// Min64(1, 1.0) and Min64(1.0, 1) are both 1.0, Max64 of either is 1,
// and Min64(-1.0, -1) is -1. That extends the rule that -0 is less than
// +0, which is totalOrder's too, to the cohorts, and leaves Min and Max
// commutative and associative bit for bit, as the Go built-ins are. The
// operand returned is canonicalized and keeps its exponent.
//
// # Format conversions
//
// Widen is convertFormat of clause 5.4.2 from decimal64 to decimal128. It
// is exact for every decimal64 value and preserves the exponent, so it
// takes no RoundingDirection; a NaN keeps its sign and payload and is made quiet.
// Narrow is convertFormat from decimal128 to decimal64 with the preferred
// exponent Q(x): a value representable in decimal64 keeps its exponent
// when that exponent is in [MinExp64, MaxExp64] and is otherwise encoded
// at the nearer bound with a padded or shortened coefficient (an exact
// zero at exponent 1000 becomes 0E+369); a value that is not
// representable is rounded once in the mode, with overflow and underflow
// as above. A NaN keeps its sign and is made quiet; its payload is kept
// when it is below 10^15 and is otherwise zero (see "NaN results").
//
// # Integer conversions
//
// Int64To64, Uint64To64, Int64To128 and Uint64To128 are convertFromInt
// (clause 5.4.1) with preferred exponent 0. Every int64 and uint64 fits
// the 34 digits of decimal128, so the decimal128 forms are exact and take
// no RoundingDirection. An int64 or uint64 with more than 16 significant digits rounds
// to decimal64 in the given mode, and the inexact result then has 16
// digits and a positive exponent as the inexact-result rule gives.
//
// Int64From64, Uint64From64 and the decimal128 forms are the
// convertToIntegerExact{...} operations of clauses 5.4.1 and 5.8, which
// signal inexact (the plain convertToInteger{...} operations do not): x is
// rounded to an integer in the given mode and converted. The language
// conversion uses RoundTowardZero. The Status is
// Exact when x is an integer in range, Inexact when a non-zero fraction
// was discarded and the integer is in range, Inexact|Overflow when the
// rounded integer is outside the range of the result type (the result is
// then the bound of the type nearest to it: math.MaxInt64 or
// math.MinInt64 for int64, 0 or math.MaxUint64 for uint64), and Invalid
// when x is a NaN (result 0) or an infinity (result the bound of the
// infinity's sign). A negative value that rounds to zero converts to the
// uint64 0 with Status Exact or Inexact as a fraction was discarded, not
// Overflow. Divergence: clause 5.8 signals invalid operation for a finite
// value outside the range of the integer format and leaves the result to
// the implementation; this package reports Overflow with a saturated
// result so that a caller can tell a range error from a non-number. The
// language-level conversion is the runtime's concern, not this package's.
//
// # Binary floating-point conversions
//
// Float64To64, Float64To128, Float32To64 and Float32To128 are
// convertFormat between radices (clause 5.4.2), correctly rounded in the
// given mode from the exact value of the binary operand, never from its
// shortest decimal representation (language proposal design decision 5):
// the float64 nearest 0.1 converts to 0.1000000000000000 in decimal64 and
// to 0.1000000000000000055511151231257827 in decimal128, and the float64
// 1e23, whose exact value is 99999999999999991611392, converts to
// 9.999999999999999E+22 in decimal64. Clause 5.4.2 gives the preferred
// exponents of a conversion from a binary format, which clause 5.2's table
// cannot (Q(x) is undefined for binary x, and GDA has no such operation):
// 0 for an exact conversion, so an exact result has the exponent closest
// to 0, as convertFromInt's does: float64 0.5 is 0.5, 2.0 is 2, -0 is -0
// with exponent 0, and 1e20 is 100000000000000000000 in decimal128; and
// the least possible exponent for an inexact one, so a rounded result has
// all the format's digits, as every inexact result does here (the 34
// digits of the decimal128 nearest 0.1 above). Infinities convert to the infinity
// of their sign, and a NaN of any sign and payload to the canonical quiet
// NaN (see "NaN results").
//
// Float64From64, Float32From64 and the decimal128 forms round once in
// the given mode from the exact decimal value to the binary format, with
// the binary format's overflow (an infinity or the largest finite binary
// value by the mode, the same table as above), gradual underflow and
// signed zeros. A NaN converts to the binary quiet NaN with the sign bit
// clear and the payload zero; infinities keep their sign.
//
// # Character conversions
//
// Parse64 and Parse128 are convertFromDecimalCharacter (clauses 5.4.2 and
// 5.12.2): the numeral's exact value is rounded once in the given mode,
// with the preferred exponent of the numeral itself, so an exact result
// has the numeral's exponent ("0.00" is 0E-2, "1.50" is 150E-2, "1.5E+3"
// is 15E+2) unless that exponent is out of range, in which case the
// clamping rule applies ("0E+400" is 0E+369, "1E+370" is 10E+369). The
// Status reports Inexact, Overflow and Underflow as for Round, and
// Syntax, with result NaN, for a string outside the grammar documented at
// Parse64. The special words give Infinity and -Infinity, and a NaN with
// the word's sign, signaling bit and payload, with Status Exact. A payload
// of Precision digits or more does not fit the format and reads as zero,
// as a payload that large does in an encoding (clause 3.5.2), keeping the
// sign and the signaling bit; GDA reports a conversion syntax error. A
// numeral's exponent part may have any number of digits; "1E+99999999999"
// overflows and "0E+99999999999" is 0E+369.
//
// Append64 and Append128 are convertToDecimalCharacter (clauses 5.4.2 and
// 5.12) in Go's canonical form, the one println, fmt's %v and strconv's
// 'g' at precision -1 write: the same digits and quantum as the character
// form defined under "Values, cohorts and the character form", laid out as
// the shortest form of a float64 is (strconv's 'g' at precision -1), in
// plain notation when the adjusted exponent is from -4 to 5 and Q(x) <= 0,
// and otherwise in exponential notation with a lowercase "e" and at least
// two exponent digits; infinities are "+Inf" and "-Inf". So 1234567.89 is
// "1.23456789e+06", as a float64 prints, and 1.5E+3, whose quantum plain
// notation cannot show, is "1.5e+03". AppendSci64 and AppendSci128 write the character form itself,
// in which the conformance suites are written. Parse reads both back to
// the canonical encoding of the operand, except that Go's form of every
// NaN is "NaN", the canonical quiet NaN. They are exact and take no RoundingDirection.
//
// # Rounding from exact parts
//
// Round64 and Round128 are the rounding routine every operation uses,
// exposed for the compiler and the parser; RoundWide64 is Round64 with a
// coefficient of up to 128 bits, which rounds the parts of a decimal128 or
// of an arbitrary-precision value to decimal64 in one step. The input is an exact value in
// parts, (-1)^neg × (coeff + f) × 10^exp with f = 0 when sticky is false
// and 0 < f < 1 when it is true; the preferred exponent is exp. The result
// is that value rounded to the format in the given mode under every rule
// above: precision rounding, the exponent rule and clamping, overflow,
// underflow and the sign of zero (an exact zero, coeff = 0 and sticky
// false, keeps the sign neg). Sticky records that f is non-zero and
// nothing about its size, so it decides the rounding exactly when at least
// one digit of coeff is discarded. When sticky is set and no digit is
// discarded, the result is that of rounding (coeff + ε) × 10^exp for an
// arbitrarily small ε > 0: the directed modes move away from coeff where
// the direction demands (RoundTowardPositive of 1 with sticky set is
// 1.000000000000001), the nearest modes do not, and the Status is
// Inexact. The result is inexact, so it has Precision digits like every
// inexact result: RoundTiesToEven of 1 with sticky set is 1.000000000000000,
// not 1. A coeff of zero with sticky set is an arbitrarily small
// non-zero value of sign neg: it rounds to the zero of that sign at MinExp
// under the nearest modes, RoundTowardZero and the directed mode away from its
// sign, to the smallest subnormal of its sign under the directed mode
// toward its sign, and reports Inexact|Underflow in every mode.
//
// # Worked examples
//
// The examples below are derived by hand from the rules above and from
// the text of IEEE 754-2008 and GDA, not from any implementation, so that
// an implementation checked against them is checked independently. One
// example per line, in the form
//
//	Function(operands, RoundingDirection) = result
//	Function(operands, RoundingDirection) = result, Status
//
// Decimal operands and results are in the character form of AppendSci, in
// which -NaN is a NaN with the sign bit set, sNaN a signaling NaN (-sNaN
// both) and NaN7 a NaN with payload 7. Binary operands and results of the
// Float functions are Go float64 or float32 literals, the shortest that
// denote the value, with +Inf, -Inf and NaN for the specials. Round64
// takes its arguments as Go values in declaration order. Status values
// are the constant names joined with "|".
//
// Exponent of an exact result (preferred exponent and cohort rule):
//
//	Add64(1.0, 2.00, RoundTiesToEven) = 3.00
//	Add64(12, 7.00, RoundTiesToEven) = 19.00
//	Add64(1E+2, 1E+4, RoundTiesToEven) = 1.01E+4
//	Add64(1E+5, 1, RoundTiesToEven) = 100001
//	Sub64(1.3, 1.07, RoundTiesToEven) = 0.23
//	Sub64(1.30, 1.3, RoundTiesToEven) = 0.00
//	Mul64(1.20, 3, RoundTiesToEven) = 3.60
//	Mul64(7, 3, RoundTiesToEven) = 21
//	Mul64(654321, 654321, RoundTiesToEven) = 428135971041
//	Mul64(1234567890123456, 10, RoundTiesToEven) = 1.234567890123456E+16
//	Div64(1, 4, RoundTiesToEven) = 0.25
//	Div64(8.00, 2, RoundTiesToEven) = 4.00
//	Div64(2.400, 2.0, RoundTiesToEven) = 1.20
//	Div64(1000, 100, RoundTiesToEven) = 10
//	Div64(1000, 1, RoundTiesToEven) = 1000
//	Div64(2.40E+6, 2, RoundTiesToEven) = 1.20E+6
//	Div64(12, 12, RoundTiesToEven) = 1
//	FMA64(2, 3, 4, RoundTiesToEven) = 10
//	FMA64(1.5, 2, 0.25, RoundTiesToEven) = 3.25
//	FMA64(2.0, 3, 4.00, RoundTiesToEven) = 10.00
//	FMA64(1.000000000000001, 1.000000000000001, -1, RoundTiesToEven) = 2.000000000000001E-15
//	Rem64(10, 3) = 1
//	Rem64(10.0, 3) = 1.0
//	Rem64(10, 3.00) = 1.00
//	Mod64(10, 3) = 1
//	Mod64(10.0, 3) = 1.0
//	RoundToIntegral64(1E+3, RoundTiesToEven) = 1E+3
//	RoundToIntegral64(100.0, RoundTiesToEven) = 100
//	RoundToIntegral64(1.0E+6, RoundTiesToEven) = 1.0E+6
//	RoundToIntegral64(7.89E+77, RoundTiesToEven) = 7.89E+77
//	RoundToIntegral64(0.00, RoundTiesToEven) = 0
//	RoundToIntegral64(0E+2, RoundTiesToEven) = 0E+2
//	Quantize64(2.17, 0.001, RoundTiesToEven) = 2.170
//	Quantize64(2.17, 0.01, RoundTiesToEven) = 2.17
//	Quantize64(217, 0.1, RoundTiesToEven) = 217.0
//	Quantize64(217, 1, RoundTiesToEven) = 217
//	Quantize64(2.17, 0.00, RoundTiesToEven) = 2.17
//	Quantize64(1E+15, 1, RoundTiesToEven) = 1000000000000000
//	QuoQuantize64(18375.0000000, 12, 0.01, RoundTiesToAway) = 1531.25
//	QuoQuantize64(0.06, 12, 0.01, RoundTiesToAway) = 0.01
//	QuoQuantize64(0.06, 12, 0.01, RoundTiesToEven) = 0.00
//	QuoQuantize64(1, 3, 0.01, RoundAwayFromZero) = 0.34
//	QuoQuantize64(-1, 3, 0.01, RoundAwayFromZero) = -0.34
//	QuoQuantize64(2.009999999999999, 2, 0.01, RoundTiesToAway) = 1.00
//	Div64(2.009999999999999, 2, RoundTiesToEven) = 1.005000000000000
//	Quantize64(1.005000000000000, 0.01, RoundTiesToAway) = 1.01
//	QuoQuantize64(17, 5, 1, RoundTowardZero) = 3
//	QuoQuantize64(1, 3, 1E-16, RoundTiesToEven) = 0.3333333333333333
//	QuoQuantize64(1, 1, 1E-16, RoundTiesToEven) = NaN
//	QuoQuantize128(1, 3, 1E-34, RoundTiesToEven) = 0.3333333333333333333333333333333333
//	Reduce64(2.1) = 2.1
//	Reduce64(-2.0) = -2
//	Reduce64(1.200) = 1.2
//	Reduce64(-120) = -1.2E+2
//	Reduce64(120.00) = 1.2E+2
//	Reduce64(0.00) = 0
//	Reduce64(-0E+5) = -0
//	Reduce64(1.00E+371) = 1.00E+371
//	Reduce64(1.000E+371) = 1.00E+371
//	Widen(1.50) = 1.50
//	Widen(0E-398) = 0E-398
//	Widen(1.0E+370) = 1.0E+370
//	Narrow(1.50, RoundTiesToEven) = 1.50
//	Narrow(1E+370, RoundTiesToEven) = 1.0E+370
//	Narrow(1E+384, RoundTiesToEven) = 1.000000000000000E+384
//	Narrow(0E+1000, RoundTiesToEven) = 0E+369
//	Narrow(-0E-1000, RoundTiesToEven) = -0E-398
//	Narrow(1E-398, RoundTiesToEven) = 1E-398
//	Narrow(1.23456789E-390, RoundTiesToEven) = 1.23456789E-390
//	Int64To64(123, RoundTiesToEven) = 123
//	Int64To64(-1000, RoundTiesToEven) = -1000
//	Int64To64(0, RoundTiesToEven) = 0
//	Int64To128(-9223372036854775808) = -9223372036854775808
//	Uint64To128(18446744073709551615) = 18446744073709551615
//	Min64(1.0, 1) = 1.0
//	Min64(1, 1.0) = 1.0
//	Max64(1.0, 1) = 1
//	Parse64("1.50", RoundTiesToEven) = 1.50, Exact
//	Parse64("1.5E+3", RoundTiesToEven) = 1.5E+3, Exact
//	Parse64("1.5e3", RoundTiesToEven) = 1.5E+3, Exact
//	Parse64("123E+1", RoundTiesToEven) = 1.23E+3, Exact
//	Parse64("1.00E5", RoundTiesToEven) = 1.00E+5, Exact
//	Parse64("+1", RoundTiesToEven) = 1, Exact
//	Parse64(".5", RoundTiesToEven) = 0.5, Exact
//	Parse64("5.", RoundTiesToEven) = 5, Exact
//	Parse64("0.000001", RoundTiesToEven) = 0.000001, Exact
//	Parse64("0.0000001", RoundTiesToEven) = 1E-7, Exact
//	Parse64("10E-7", RoundTiesToEven) = 0.0000010, Exact
//	Parse64("12345678901234560", RoundTiesToEven) = 1.234567890123456E+16, Exact
//	Parse64("0.1000000000000000000", RoundTiesToEven) = 0.1000000000000000, Exact
//	Parse64("100", RoundTiesToEven) = 100, Exact
//	Parse64("1E+2", RoundTiesToEven) = 1E+2, Exact
//	Parse64("1.0E+2", RoundTiesToEven) = 1.0E+2, Exact
//	Round64(false, 1, 0, false, RoundTiesToEven) = 1, Exact
//	Round64(false, 10000000000000000, 0, false, RoundTiesToEven) = 1.000000000000000E+16, Exact
//	Round64(false, 100, -400, false, RoundTiesToEven) = 1E-398, Exact
//
// Exponent of an inexact result (least possible exponent, Precision
// digits) and the modes on a tie and on a direction:
//
//	Div64(1, 3, RoundTiesToEven) = 0.3333333333333333
//	Div64(2, 3, RoundTiesToEven) = 0.6666666666666667
//	Div64(1, 3, RoundTowardPositive) = 0.3333333333333334
//	Div64(1, 3, RoundTowardZero) = 0.3333333333333333
//	Div64(-1, 3, RoundTowardNegative) = -0.3333333333333334
//	Div64(-1, 3, RoundTowardPositive) = -0.3333333333333333
//	Div64(1E+300, 3, RoundTiesToEven) = 3.333333333333333E+299
//	Add64(1E+16, 1, RoundTiesToEven) = 1.000000000000000E+16
//	Add64(9999999999999999, 1, RoundTiesToEven) = 1.000000000000000E+16
//	Add64(1E+16, 5, RoundTiesToEven) = 1.000000000000000E+16
//	Add64(1E+16, 15, RoundTiesToEven) = 1.000000000000002E+16
//	Add64(1E+16, 5, RoundTiesToAway) = 1.000000000000001E+16
//	Add64(1E+16, 5, RoundTowardZero) = 1.000000000000000E+16
//	Add64(1E+16, 1, RoundAwayFromZero) = 1.000000000000001E+16
//	Add64(-1E+16, -1, RoundAwayFromZero) = -1.000000000000001E+16
//	Add64(1E+16, 5, RoundTowardPositive) = 1.000000000000001E+16
//	Add64(1E+16, 5, RoundTowardNegative) = 1.000000000000000E+16
//	Add64(-1E+16, -5, RoundTiesToEven) = -1.000000000000000E+16
//	Add64(-1E+16, -5, RoundTiesToAway) = -1.000000000000001E+16
//	Add64(-1E+16, -5, RoundTowardZero) = -1.000000000000000E+16
//	Add64(-1E+16, -5, RoundTowardPositive) = -1.000000000000000E+16
//	Add64(-1E+16, -5, RoundTowardNegative) = -1.000000000000001E+16
//	Add64(1.0E+370, 1, RoundTiesToEven) = 1.000000000000000E+370
//	Mul64(1234567890123456, 11, RoundTiesToEven) = 1.358024679135802E+16
//	Int64To64(9223372036854775807, RoundTiesToEven) = 9.223372036854776E+18
//	Int64To64(-9223372036854775808, RoundTiesToEven) = -9.223372036854776E+18
//	Int64To64(-9223372036854775808, RoundTowardZero) = -9.223372036854775E+18
//	Int64To64(-9223372036854775808, RoundTowardPositive) = -9.223372036854775E+18
//	Uint64To64(18446744073709551615, RoundTiesToEven) = 1.844674407370955E+19
//	Uint64To64(18446744073709551615, RoundTowardPositive) = 1.844674407370956E+19
//	Narrow(0.3333333333333333333333333333333333, RoundTiesToEven) = 0.3333333333333333
//	Narrow(0.6666666666666666666666666666666667, RoundTiesToEven) = 0.6666666666666667
//	Narrow(1.0000000000000005, RoundTiesToEven) = 1.000000000000000
//	Narrow(1.0000000000000015, RoundTiesToEven) = 1.000000000000002
//	Narrow(1.0000000000000005, RoundTiesToAway) = 1.000000000000001
//	Narrow(-1.0000000000000005, RoundTowardNegative) = -1.000000000000001
//	Narrow(-1.0000000000000005, RoundTowardZero) = -1.000000000000000
//	Parse64("12345678901234567", RoundTiesToEven) = 1.234567890123457E+16, Inexact
//	Parse64("12345678901234565", RoundTiesToEven) = 1.234567890123456E+16, Inexact
//	Parse64("12345678901234565", RoundTiesToAway) = 1.234567890123457E+16, Inexact
//	Parse64("0.33333333333333333", RoundTiesToEven) = 0.3333333333333333, Inexact
//	Round64(false, 12345678901234567, 0, false, RoundTiesToEven) = 1.234567890123457E+16, Inexact
//	Round64(false, 12345678901234565, 0, false, RoundTiesToEven) = 1.234567890123456E+16, Inexact
//	Round64(false, 12345678901234565, 0, true, RoundTiesToEven) = 1.234567890123457E+16, Inexact
//	Round64(false, 1, 0, true, RoundTiesToEven) = 1.000000000000000, Inexact
//	Round64(false, 1, 0, true, RoundTowardPositive) = 1.000000000000001, Inexact
//	Round64(true, 1, 0, true, RoundTowardPositive) = -1.000000000000000, Inexact
//	Round64(true, 1, 0, true, RoundTowardNegative) = -1.000000000000001, Inexact
//	Round64(false, 18446744073709551615, 0, false, RoundTiesToEven) = 1.844674407370955E+19, Inexact
//
// Exponent clamping of exact results and of zeros:
//
//	Mul64(1E+200, 1E+170, RoundTiesToEven) = 1.0E+370
//	Mul64(5E+369, 2, RoundTiesToEven) = 1.0E+370
//	Mul64(1E+200, 1E+184, RoundTiesToEven) = 1.000000000000000E+384
//	Add64(1.0E+370, 1.0E+370, RoundTiesToEven) = 2.0E+370
//	Mul64(1E-200, 1E-198, RoundTiesToEven) = 1E-398
//	Mul64(1.23456789E-200, 1E-190, RoundTiesToEven) = 1.23456789E-390
//	Mul64(0E+300, 1E+300, RoundTiesToEven) = 0E+369
//	Mul64(0E-300, 1E-300, RoundTiesToEven) = 0E-398
//	Div64(0, 1E+300, RoundTiesToEven) = 0E-300
//	Div64(0, 1E-300, RoundTiesToEven) = 0E+300
//	Div64(0, 1E-398, RoundTiesToEven) = 0E+369
//	Div64(0E-398, 1E+300, RoundTiesToEven) = 0E-398
//	Add64(0E+5, 0E+3, RoundTiesToEven) = 0E+3
//	Parse64("1E+370", RoundTiesToEven) = 1.0E+370, Exact
//	Parse64("1E+384", RoundTiesToEven) = 1.000000000000000E+384, Exact
//	Parse64("0E+400", RoundTiesToEven) = 0E+369, Exact
//	Parse64("-0E+400", RoundTiesToEven) = -0E+369, Exact
//	Parse64("0E-500", RoundTiesToEven) = 0E-398, Exact
//	Parse64("0E+99999999999", RoundTiesToEven) = 0E+369, Exact
//	Parse64("100E-400", RoundTiesToEven) = 1E-398, Exact
//	Round64(false, 1, 370, false, RoundTiesToEven) = 1.0E+370, Exact
//	Round64(false, 0, 400, false, RoundTiesToEven) = 0E+369, Exact
//	Round64(true, 0, -500, false, RoundTiesToEven) = -0E-398, Exact
//	Parse128("1E+6111", RoundTiesToEven) = 1E+6111, Exact
//	Parse128("1E+6112", RoundTiesToEven) = 1.0E+6112, Exact
//	Parse128("1E+6144", RoundTiesToEven) = 1.000000000000000000000000000000000E+6144, Exact
//	Parse128("0E-7000", RoundTiesToEven) = 0E-6176, Exact
//	Mul128(1E+3000, 1E+3112, RoundTiesToEven) = 1.0E+6112
//	Reduce128(1.00E+6113) = 1.00E+6113
//
// Sign of an exact zero sum or difference under each mode, and the x + x
// rule:
//
//	Add64(1, -1, RoundTiesToEven) = 0
//	Add64(1, -1, RoundTiesToAway) = 0
//	Add64(1, -1, RoundTowardZero) = 0
//	Add64(1, -1, RoundTowardPositive) = 0
//	Add64(1, -1, RoundTowardNegative) = -0
//	Add64(-1, 1, RoundTowardNegative) = -0
//	Sub64(1, 1, RoundTiesToEven) = 0
//	Sub64(1, 1, RoundTiesToAway) = 0
//	Sub64(1, 1, RoundTowardZero) = 0
//	Sub64(1, 1, RoundTowardPositive) = 0
//	Sub64(1, 1, RoundTowardNegative) = -0
//	Sub64(-1, -1, RoundTowardNegative) = -0
//	Add64(1.00, -1, RoundTiesToEven) = 0.00
//	Add64(1E+3, -1E+3, RoundTowardNegative) = -0E+3
//	Add64(0, -0, RoundTiesToEven) = 0
//	Add64(0, -0, RoundTowardNegative) = -0
//	Add64(-0, 0, RoundTiesToEven) = 0
//	Add64(-0, 0, RoundTowardNegative) = -0
//	Sub64(0, 0, RoundTiesToEven) = 0
//	Sub64(0, 0, RoundTowardNegative) = -0
//	Sub64(-0, -0, RoundTiesToEven) = 0
//	Sub64(-0, -0, RoundTowardNegative) = -0
//	Add64(0, 0, RoundTiesToEven) = 0
//	Add64(0, 0, RoundTowardNegative) = 0
//	Add64(-0, -0, RoundTiesToEven) = -0
//	Add64(-0, -0, RoundTowardNegative) = -0
//	Sub64(0, -0, RoundTiesToEven) = 0
//	Sub64(0, -0, RoundTowardNegative) = 0
//	Sub64(-0, 0, RoundTiesToEven) = -0
//	Sub64(-0, 0, RoundTowardPositive) = -0
//	Add64(1E-398, -1E-398, RoundTiesToEven) = 0E-398
//	Add64(1E-398, -1E-398, RoundTowardNegative) = -0E-398
//
// Sign of a zero product, quotient and fused result:
//
//	Mul64(-0, 5, RoundTowardZero) = -0
//	Mul64(0, -3.0, RoundTiesToEven) = -0.0
//	Mul64(0.9, -0, RoundTiesToEven) = -0.0
//	Mul64(-0, -1E+5, RoundTiesToEven) = 0E+5
//	Mul64(-0, 5, RoundTowardNegative) = -0
//	Div64(0, -2, RoundTiesToEven) = -0
//	Div64(-0, 2, RoundTiesToEven) = -0
//	Div64(-0, -2, RoundTiesToEven) = 0
//	Div64(0.00, 5, RoundTiesToEven) = 0.00
//	Div64(0, 5, RoundTowardNegative) = 0
//	FMA64(2, 3, -6, RoundTiesToEven) = 0
//	FMA64(2, 3, -6, RoundTiesToAway) = 0
//	FMA64(2, 3, -6, RoundTowardZero) = 0
//	FMA64(2, 3, -6, RoundTowardPositive) = 0
//	FMA64(2, 3, -6, RoundTowardNegative) = -0
//	FMA64(-2, 3, 6, RoundTiesToEven) = 0
//	FMA64(-2, 3, 6, RoundTowardNegative) = -0
//	FMA64(0, 5, -0, RoundTiesToEven) = 0
//	FMA64(0, 5, -0, RoundTowardNegative) = -0
//	FMA64(-0, 5, 0, RoundTiesToEven) = 0
//	FMA64(-0, 5, -0, RoundTiesToEven) = -0
//	FMA64(-0, 5, -0, RoundTowardNegative) = -0
//	FMA64(0, 5, 0, RoundTowardNegative) = 0
//	FMA64(2.0, 3, -6.00, RoundTiesToEven) = 0.00
//	FMA64(2, 3, -6.0, RoundTiesToEven) = 0.0
//	FMA64(-1, 0, 0, RoundTiesToEven) = 0
//	FMA64(-1, 0, 0, RoundTowardNegative) = -0
//
// Sign of a zero from the single-operand and remainder operations and
// from inexact rounding to zero:
//
//	Rem64(6, 3) = 0
//	Rem64(-6, 3) = -0
//	Rem64(6.0, 3) = 0.0
//	Rem64(-0, 1) = -0
//	Rem64(0.00, 3) = 0.00
//	Mod64(-6, 3) = -0
//	Mod64(6, -3) = 0
//	RoundToIntegral64(-0.4, RoundTiesToEven) = -0
//	RoundToIntegral64(-0.5, RoundTiesToEven) = -0
//	RoundToIntegral64(-0.1, RoundTowardZero) = -0
//	RoundToIntegral64(-0.1, RoundTowardPositive) = -0
//	RoundToIntegral64(0.1, RoundTowardNegative) = 0
//	RoundToIntegral64(-0.00, RoundTiesToEven) = -0
//	RoundToIntegral64(-1E-398, RoundTowardPositive) = -0
//	Quantize64(-0.1, 1, RoundTiesToEven) = -0
//	Quantize64(-0, 1E+5, RoundTiesToEven) = -0E+5
//	Quantize64(0, 1E-17, RoundTiesToEven) = 0E-17
//	Quantize64(-0, 1E-20, RoundTowardZero) = -0E-20
//	Quantize64(0E+369, 1E-398, RoundTiesToEven) = 0E-398
//	Quantize64(-0.001, 0.01, RoundTowardPositive) = -0.00
//	Quantize64(0.001, 0.01, RoundTiesToEven) = 0.00
//	Reduce64(-0.00) = -0
//	Mul64(-1E-200, 1E-199, RoundTiesToEven) = -0E-398
//	Div64(-1E-398, 3, RoundTiesToEven) = -0E-398
//	Parse64("-1E-399", RoundTiesToEven) = -0E-398, Inexact|Underflow
//	Parse64("-0", RoundTiesToEven) = -0, Exact
//	Parse64("-0.00", RoundTiesToEven) = -0.00, Exact
//	Parse64("-0E-500", RoundTiesToEven) = -0E-398, Exact
//	Float64To64(-0, RoundTiesToEven) = -0
//
// Overflow under every mode, both signs, decided after rounding:
//
//	Mul64(1E+200, 1E+200, RoundTiesToEven) = Infinity
//	Mul64(1E+200, 1E+200, RoundTiesToAway) = Infinity
//	Mul64(1E+200, 1E+200, RoundTowardZero) = 9.999999999999999E+384
//	Mul64(1E+200, 1E+200, RoundTowardPositive) = Infinity
//	Mul64(1E+200, 1E+200, RoundTowardNegative) = 9.999999999999999E+384
//	Mul64(-1E+200, 1E+200, RoundTiesToEven) = -Infinity
//	Mul64(-1E+200, 1E+200, RoundTiesToAway) = -Infinity
//	Mul64(-1E+200, 1E+200, RoundTowardZero) = -9.999999999999999E+384
//	Mul64(-1E+200, 1E+200, RoundTowardPositive) = -9.999999999999999E+384
//	Mul64(-1E+200, 1E+200, RoundTowardNegative) = -Infinity
//	Mul64(1E+200, 1E+185, RoundTiesToEven) = Infinity
//	Mul64(1E+200, 1E+185, RoundTowardNegative) = 9.999999999999999E+384
//	Add64(9.999999999999999E+384, 1E+369, RoundTiesToEven) = Infinity
//	Add64(9.999999999999999E+384, 1E+369, RoundTowardZero) = 9.999999999999999E+384
//	Add64(9.999999999999999E+384, 1E+368, RoundTiesToEven) = 9.999999999999999E+384
//	Add64(9.999999999999999E+384, 5E+368, RoundTiesToEven) = Infinity
//	Add64(9.999999999999999E+384, 5E+368, RoundTowardPositive) = Infinity
//	Add64(-9.999999999999999E+384, -5E+368, RoundTowardPositive) = -9.999999999999999E+384
//	Div64(1E+300, 1E-300, RoundTiesToEven) = Infinity
//	FMA64(1E+200, 1E+200, -1E+300, RoundTiesToEven) = Infinity
//	Parse64("1E+385", RoundTiesToEven) = Infinity, Inexact|Overflow
//	Parse64("1E+385", RoundTowardZero) = 9.999999999999999E+384, Inexact|Overflow
//	Parse64("-1E+385", RoundTowardPositive) = -9.999999999999999E+384, Inexact|Overflow
//	Parse64("-1E+385", RoundTowardNegative) = -Infinity, Inexact|Overflow
//	Parse64("99999999999999995E+368", RoundTiesToEven) = Infinity, Inexact|Overflow
//	Parse64("99999999999999995E+368", RoundTowardZero) = 9.999999999999999E+384, Inexact
//	Parse64("9999999999999999E+369", RoundTiesToEven) = 9.999999999999999E+384, Exact
//	Parse64("1E+99999999999", RoundTiesToEven) = Infinity, Inexact|Overflow
//	Round64(false, 1, 400, false, RoundTiesToEven) = Infinity, Inexact|Overflow
//	Round64(false, 1, 400, false, RoundTowardZero) = 9.999999999999999E+384, Inexact|Overflow
//	Round64(true, 1, 400, false, RoundTowardPositive) = -9.999999999999999E+384, Inexact|Overflow
//	Round64(true, 1, 400, false, RoundTowardNegative) = -Infinity, Inexact|Overflow
//	Narrow(1E+500, RoundTiesToEven) = Infinity
//	Narrow(1E+500, RoundTowardZero) = 9.999999999999999E+384
//	Narrow(-1E+500, RoundTowardPositive) = -9.999999999999999E+384
//	Int64To64(9223372036854775807, RoundTowardPositive) = 9.223372036854776E+18
//	Mul128(1E+3000, 1E+3145, RoundTiesToEven) = Infinity
//	Mul128(1E+3000, 1E+3145, RoundTowardZero) = 9.999999999999999999999999999999999E+6144
//	Mul128(-1E+3000, 1E+3145, RoundTowardPositive) = -9.999999999999999999999999999999999E+6144
//	Mul128(-1E+3000, 1E+3145, RoundTowardNegative) = -Infinity
//	Parse128("1E+6145", RoundTiesToEven) = Infinity, Inexact|Overflow
//
// Underflow: exact subnormals, inexact subnormals, rounding to zero and
// rounding up to the smallest normal:
//
//	Parse64("1E-398", RoundTiesToEven) = 1E-398, Exact
//	Parse64("1.23456789E-390", RoundTiesToEven) = 1.23456789E-390, Exact
//	Parse64("1.234567891E-390", RoundTiesToEven) = 1.23456789E-390, Inexact|Underflow
//	Parse64("1.234567891E-390", RoundTowardPositive) = 1.23456790E-390, Inexact|Underflow
//	Parse64("1E-399", RoundTiesToEven) = 0E-398, Inexact|Underflow
//	Parse64("1E-399", RoundTowardPositive) = 1E-398, Inexact|Underflow
//	Parse64("1E-399", RoundTowardNegative) = 0E-398, Inexact|Underflow
//	Parse64("-1E-399", RoundTowardPositive) = -0E-398, Inexact|Underflow
//	Parse64("-1E-399", RoundTowardNegative) = -1E-398, Inexact|Underflow
//	Parse64("5E-399", RoundTiesToEven) = 0E-398, Inexact|Underflow
//	Parse64("5E-399", RoundTiesToAway) = 1E-398, Inexact|Underflow
//	Parse64("15E-399", RoundTiesToEven) = 2E-398, Inexact|Underflow
//	Parse64("25E-399", RoundTiesToEven) = 2E-398, Inexact|Underflow
//	Parse64("25E-399", RoundTiesToAway) = 3E-398, Inexact|Underflow
//	Parse64("9.999999999999999E-384", RoundTiesToEven) = 1.000000000000000E-383, Inexact|Underflow
//	Parse64("9.999999999999999E-384", RoundTowardZero) = 9.99999999999999E-384, Inexact|Underflow
//	Parse64("1E-99999999999", RoundTiesToEven) = 0E-398, Inexact|Underflow
//	Round64(false, 15, -399, false, RoundTiesToEven) = 2E-398, Inexact|Underflow
//	Round64(false, 1, -399, false, RoundTowardPositive) = 1E-398, Inexact|Underflow
//	Round64(false, 1, -399, false, RoundTiesToEven) = 0E-398, Inexact|Underflow
//	Round64(false, 0, 0, true, RoundTiesToEven) = 0E-398, Inexact|Underflow
//	Round64(false, 0, 0, true, RoundTowardPositive) = 1E-398, Inexact|Underflow
//	Round64(true, 0, 0, true, RoundTowardPositive) = -0E-398, Inexact|Underflow
//	Round64(true, 0, 0, true, RoundTowardNegative) = -1E-398, Inexact|Underflow
//	Div64(1E-398, 3, RoundTiesToEven) = 0E-398
//	Div64(2E-398, 3, RoundTiesToEven) = 1E-398
//	Div64(1E-398, 3, RoundTowardPositive) = 1E-398
//	Div64(-1E-398, 3, RoundTowardNegative) = -1E-398
//	Div64(1.234567891E-380, 1E+10, RoundTiesToEven) = 1.23456789E-390
//	Mul64(1E-200, 1E-199, RoundTiesToEven) = 0E-398
//	Mul64(5E-200, 1E-199, RoundTiesToEven) = 0E-398
//	Mul64(5E-200, 1E-199, RoundTiesToAway) = 1E-398
//	Mul64(1.5E-200, 1E-198, RoundTiesToEven) = 2E-398
//	Mul64(2.5E-200, 1E-198, RoundTiesToEven) = 2E-398
//	Narrow(1E-400, RoundTiesToEven) = 0E-398
//	Narrow(1E-400, RoundTowardPositive) = 1E-398
//	Narrow(1.5E-398, RoundTiesToEven) = 2E-398
//	Parse128("1E-6176", RoundTiesToEven) = 1E-6176, Exact
//	Parse128("1E-6177", RoundTiesToEven) = 0E-6176, Inexact|Underflow
//	Parse128("1E-6177", RoundTowardPositive) = 1E-6176, Inexact|Underflow
//	Mul128(1E-3000, 1E-3176, RoundTiesToEven) = 1E-6176
//
// Invalid operations and the defined infinity cases:
//
//	Add64(Infinity, -Infinity, RoundTiesToEven) = NaN
//	Add64(-Infinity, Infinity, RoundTiesToEven) = NaN
//	Sub64(Infinity, Infinity, RoundTiesToEven) = NaN
//	Sub64(-Infinity, -Infinity, RoundTiesToEven) = NaN
//	Add64(Infinity, Infinity, RoundTiesToEven) = Infinity
//	Add64(-Infinity, -Infinity, RoundTiesToEven) = -Infinity
//	Sub64(-Infinity, Infinity, RoundTiesToEven) = -Infinity
//	Add64(Infinity, -9.999999999999999E+384, RoundTiesToEven) = Infinity
//	Sub64(1, Infinity, RoundTiesToEven) = -Infinity
//	Mul64(0, Infinity, RoundTiesToEven) = NaN
//	Mul64(-Infinity, 0, RoundTiesToEven) = NaN
//	Mul64(0.00, -Infinity, RoundTiesToEven) = NaN
//	Mul64(Infinity, -2, RoundTiesToEven) = -Infinity
//	Mul64(-1, Infinity, RoundTiesToEven) = -Infinity
//	Mul64(Infinity, Infinity, RoundTiesToEven) = Infinity
//	Mul64(-Infinity, -Infinity, RoundTiesToEven) = Infinity
//	Div64(0, 0, RoundTiesToEven) = NaN
//	Div64(-0, 0, RoundTiesToEven) = NaN
//	Div64(Infinity, Infinity, RoundTiesToEven) = NaN
//	Div64(-Infinity, Infinity, RoundTiesToEven) = NaN
//	Div64(1, 0, RoundTiesToEven) = Infinity
//	Div64(1, -0, RoundTiesToEven) = -Infinity
//	Div64(-1, 0, RoundTiesToEven) = -Infinity
//	Div64(-1, -0, RoundTiesToEven) = Infinity
//	Div64(1E-398, 0, RoundTowardZero) = Infinity
//	Div64(Infinity, 0, RoundTiesToEven) = Infinity
//	Div64(Infinity, -0, RoundTiesToEven) = -Infinity
//	Div64(Infinity, 5, RoundTiesToEven) = Infinity
//	Div64(Infinity, -5, RoundTiesToEven) = -Infinity
//	Div64(1, Infinity, RoundTiesToEven) = 0E-398
//	Div64(-1, Infinity, RoundTiesToEven) = -0E-398
//	Div64(1, -Infinity, RoundTiesToEven) = -0E-398
//	Div64(-1000, -Infinity, RoundTowardNegative) = 0E-398
//	Div64(0, Infinity, RoundTiesToEven) = 0E-398
//	Div64(-0, Infinity, RoundTiesToEven) = -0E-398
//	FMA64(0, Infinity, 1, RoundTiesToEven) = NaN
//	FMA64(Infinity, 0, 1, RoundTiesToEven) = NaN
//	FMA64(Infinity, 0, NaN, RoundTiesToEven) = NaN
//	FMA64(Infinity, 1, -Infinity, RoundTiesToEven) = NaN
//	FMA64(-Infinity, 1, Infinity, RoundTiesToEven) = NaN
//	FMA64(Infinity, 1, Infinity, RoundTiesToEven) = Infinity
//	FMA64(Infinity, -1, -Infinity, RoundTiesToEven) = -Infinity
//	FMA64(1E+200, 1E+200, -Infinity, RoundTiesToEven) = -Infinity
//	FMA64(1, 1, Infinity, RoundTiesToEven) = Infinity
//	FMA64(1, 1, NaN, RoundTiesToEven) = NaN
//	Rem64(Infinity, 1) = NaN
//	Rem64(-Infinity, Infinity) = NaN
//	Rem64(1, 0) = NaN
//	Rem64(0, 0) = NaN
//	Rem64(1, -0) = NaN
//	Rem64(1, Infinity) = 1
//	Rem64(-1000, Infinity) = -1000
//	Rem64(-0, Infinity) = -0
//	Rem64(1.50, -Infinity) = 1.50
//	Mod64(Infinity, 1) = NaN
//	Mod64(1, 0) = NaN
//	Mod64(0, 0) = NaN
//	Mod64(1, Infinity) = 1
//	Mod64(-0, Infinity) = -0
//	RoundToIntegral64(Infinity, RoundTiesToEven) = Infinity
//	RoundToIntegral64(-Infinity, RoundTowardZero) = -Infinity
//	RoundToIntegral64(NaN, RoundTiesToEven) = NaN
//	Quantize64(Infinity, Infinity, RoundTiesToEven) = Infinity
//	Quantize64(-Infinity, Infinity, RoundTiesToEven) = -Infinity
//	Quantize64(Infinity, -Infinity, RoundTiesToEven) = Infinity
//	Quantize64(Infinity, 1, RoundTiesToEven) = NaN
//	Quantize64(2, Infinity, RoundTiesToEven) = NaN
//	Quantize64(1E+16, 1, RoundTiesToEven) = NaN
//	Quantize64(1234567890123456, 0.1, RoundTiesToEven) = NaN
//	Quantize64(-123456789012345.6, 0.01, RoundTiesToEven) = NaN
//	Quantize64(1, 1E-398, RoundTiesToEven) = NaN
//	Quantize64(9.999999999999999E+384, 1E+368, RoundTiesToEven) = NaN
//	Quantize64(NaN, 1, RoundTiesToEven) = NaN
//	Quantize64(1, NaN, RoundTiesToEven) = NaN
//	Quantize128(1E+34, 1, RoundTiesToEven) = NaN
//	Quantize128(1E+33, 1, RoundTiesToEven) = 1000000000000000000000000000000000
//	Reduce64(Infinity) = Infinity
//	Reduce64(-Infinity) = -Infinity
//	Reduce64(NaN) = NaN
//	Widen(NaN) = NaN
//	Widen(sNaN) = NaN
//	Widen(-Infinity) = -Infinity
//	Narrow(NaN, RoundTiesToEven) = NaN
//	Narrow(-Infinity, RoundTiesToEven) = -Infinity
//	Add64(1, NaN, RoundTiesToEven) = NaN
//	Add64(NaN, Infinity, RoundTiesToEven) = NaN
//	Sub64(1, NaN, RoundTiesToEven) = NaN
//	Add64(sNaN, 1, RoundTiesToEven) = NaN
//	Add64(-NaN, 1, RoundTiesToEven) = -NaN
//	Mul64(NaN, 0, RoundTiesToEven) = NaN
//	Div64(NaN, 0, RoundTiesToEven) = NaN
//	Rem64(1, NaN) = NaN
//	Min64(NaN, 1) = NaN
//	Max64(1, NaN) = NaN
//	Max64(1, sNaN) = NaN
//
// NaN results ("NaN results"): an operand or result written NaN, -NaN,
// sNaN or -sNaN followed by digits has that payload in its trailing
// significand field, which for an operand may be non-canonical:
//
//	Add64(NaN123, 1, RoundTiesToEven) = NaN123
//	Add64(1, -sNaN7, RoundTiesToEven) = -NaN7
//	Sub64(1, NaN5, RoundTiesToEven) = NaN5
//	Sub64(1, -NaN5, RoundTiesToEven) = -NaN5
//	Sub64(-NaN5, NaN6, RoundTiesToEven) = -NaN5
//	Add64(NaN1, NaN2, RoundTiesToEven) = NaN1
//	Add64(NaN1, sNaN2, RoundTiesToEven) = NaN2
//	Add64(sNaN1, sNaN2, RoundTiesToEven) = NaN1
//	Add64(Infinity, -NaN3, RoundTiesToEven) = -NaN3
//	Add64(NaN999999999999999, 1, RoundTiesToEven) = NaN999999999999999
//	Add64(NaN1000000000000000, 1, RoundTiesToEven) = NaN
//	Add64(-sNaN1000000000000000, 1, RoundTiesToEven) = -NaN
//	Mul64(-NaN8, Infinity, RoundTiesToEven) = -NaN8
//	Mul64(0, NaN8, RoundTiesToEven) = NaN8
//	Div64(0, NaN9, RoundTiesToEven) = NaN9
//	Div64(sNaN9, -NaN10, RoundTiesToEven) = NaN9
//	FMA64(NaN1, NaN2, NaN3, RoundTiesToEven) = NaN1
//	FMA64(NaN1, NaN2, sNaN3, RoundTiesToEven) = NaN3
//	FMA64(1, sNaN2, sNaN3, RoundTiesToEven) = NaN2
//	FMA64(0, Infinity, NaN4, RoundTiesToEven) = NaN4
//	FMA64(Infinity, 0, 1, RoundTiesToEven) = NaN
//	Rem64(NaN6, 0) = NaN6
//	Rem64(Infinity, -sNaN6) = -NaN6
//	Mod64(1, -NaN6) = -NaN6
//	RoundToIntegral64(-sNaN12, RoundTowardZero) = -NaN12
//	Quantize64(NaN3, Infinity, RoundTiesToEven) = NaN3
//	Quantize64(Infinity, sNaN4, RoundTiesToEven) = NaN4
//	Reduce64(-sNaN999999999999999) = -NaN999999999999999
//	Min64(1, -NaN4) = -NaN4
//	Min64(NaN4, sNaN5) = NaN5
//	Max64(-sNaN4, NaN5) = -NaN4
//	Add128(NaN999999999999999999999999999999999, 1, RoundTiesToEven) = NaN999999999999999999999999999999999
//	Add128(NaN1000000000000000000000000000000000, 1, RoundTiesToEven) = NaN
//	Widen(-sNaN999999999999999) = -NaN999999999999999
//	Narrow(NaN999999999999999, RoundTiesToEven) = NaN999999999999999
//	Narrow(-NaN1000000000000000, RoundTiesToEven) = -NaN
//	Narrow(sNaN99999999999999999999, RoundTiesToEven) = NaN
//
// Remainder and modulo, including quotients GDA refuses:
//
//	Rem64(11, 3) = -1
//	Rem64(-10, 3) = -1
//	Rem64(10, -3) = 1
//	Rem64(-10, -3) = -1
//	Rem64(10, 6) = -2
//	Rem64(10.0, 6) = -2.0
//	Rem64(2.1, 3) = -0.9
//	Rem64(10.2, 1) = 0.2
//	Rem64(10, 0.3) = 0.1
//	Rem64(3.6, 1.3) = -0.3
//	Rem64(5, 2) = 1
//	Rem64(7, 2) = -1
//	Rem64(-7, 2) = 1
//	Rem64(2.5, 1) = 0.5
//	Rem64(3.5, 1) = -0.5
//	Rem64(7.5, 5) = -2.5
//	Rem64(1.5, 3) = 1.5
//	Rem64(4.5, 3) = -1.5
//	Rem64(1, 3) = 1
//	Rem64(1E+2, 3) = 1
//	Rem64(1E+16, 3) = 1
//	Rem64(1E+30, 3) = 1
//	Rem64(1E+30, 6) = -2
//	Rem64(1E+30, 7) = 1
//	Rem64(1.000000000000000E+384, 1) = 0
//	Rem64(1.000000000000000E+384, 3) = 1
//	Rem64(9.999999999999999E+384, 2) = 0
//	Rem64(1234567890123456, 0.1) = 0.0
//	Rem64(1, 1E-398) = 0E-398
//	Mod64(11, 3) = 2
//	Mod64(-10, 3) = -1
//	Mod64(10, -3) = 1
//	Mod64(-10, -3) = -1
//	Mod64(10, 6) = 4
//	Mod64(10.0, 6) = 4.0
//	Mod64(10, 6.0) = 4.0
//	Mod64(2.1, 3) = 2.1
//	Mod64(10.2, 1) = 0.2
//	Mod64(10, 0.3) = 0.1
//	Mod64(3.6, 1.3) = 1.0
//	Mod64(7, 2) = 1
//	Mod64(-7, 2) = -1
//	Mod64(7.5, 2) = 1.5
//	Mod64(1E+2, 3) = 1
//	Mod64(1E+30, 6) = 4
//	Mod64(1E+30, 7) = 1
//	Mod64(1.000000000000000E+384, 7) = 1
//	Mod64(1234567890123456, 0.1) = 0.0
//	Rem128(1E+6000, 7) = 1
//	Rem128(1E+6000, 6) = -2
//	Mod128(1E+6000, 6) = 4
//
// Rounding to an integral value and quantizing under the modes:
//
//	RoundToIntegral64(2.1, RoundTiesToEven) = 2
//	RoundToIntegral64(1.5, RoundTiesToEven) = 2
//	RoundToIntegral64(2.5, RoundTiesToEven) = 2
//	RoundToIntegral64(2.5, RoundTiesToAway) = 3
//	RoundToIntegral64(-1.5, RoundTiesToEven) = -2
//	RoundToIntegral64(-1.5, RoundTiesToAway) = -2
//	RoundToIntegral64(-1.5, RoundTowardZero) = -1
//	RoundToIntegral64(-1.5, RoundTowardPositive) = -1
//	RoundToIntegral64(-1.5, RoundTowardNegative) = -2
//	RoundToIntegral64(101.5, RoundTiesToEven) = 102
//	RoundToIntegral64(-101.5, RoundTiesToEven) = -102
//	RoundToIntegral64(0.5, RoundTiesToEven) = 0
//	RoundToIntegral64(0.5, RoundTiesToAway) = 1
//	RoundToIntegral64(-0.5, RoundTiesToAway) = -1
//	RoundToIntegral64(999999999999999.9, RoundTiesToEven) = 1000000000000000
//	RoundToIntegral64(9999999999999999, RoundTiesToEven) = 9999999999999999
//	RoundToIntegral64(1E-398, RoundTiesToEven) = 0
//	RoundToIntegral64(-1E-398, RoundTowardNegative) = -1
//	Quantize64(2.17, 0.1, RoundTiesToEven) = 2.2
//	Quantize64(2.17, 1, RoundTiesToEven) = 2
//	Quantize64(2.17, 1E+1, RoundTiesToEven) = 0E+1
//	Quantize64(2.17, 0E+1, RoundTiesToEven) = 0E+1
//	Quantize64(2.5, 1, RoundTiesToEven) = 2
//	Quantize64(2.5, 1, RoundTiesToAway) = 3
//	Quantize64(-2.5, 1, RoundTiesToEven) = -2
//	Quantize64(-2.5, 1, RoundTowardNegative) = -3
//	Quantize64(150, 1E+2, RoundTiesToEven) = 2E+2
//	Quantize64(250, 1E+2, RoundTiesToEven) = 2E+2
//	Quantize64(250, 1E+2, RoundTiesToAway) = 3E+2
//	Quantize64(-250, 1E+2, RoundTowardZero) = -2E+2
//	Quantize64(0.001, 0.01, RoundTowardPositive) = 0.01
//	Quantize64(0.1, 1E-10, RoundTiesToEven) = 0.1000000000
//	Quantize64(1, 1E+2, RoundTiesToEven) = 0E+2
//	Quantize64(1E-398, 1E-397, RoundTiesToEven) = 0E-397
//	Quantize64(1E-398, 1E-397, RoundTowardPositive) = 1E-397
//
// Comparisons, total order, same quantum and min/max:
//
//	Equal64(1.0, 1.00) = true
//	Equal64(0, -0) = true
//	Equal64(0E+369, -0E-398) = true
//	Equal64(NaN, NaN) = false
//	Equal64(sNaN, sNaN) = false
//	Equal64(Infinity, Infinity) = true
//	Equal64(1, 1.000000000000001) = false
//	Less64(-0, 0) = false
//	Less64(-Infinity, -9.999999999999999E+384) = true
//	Less64(9.999999999999999E+384, Infinity) = true
//	Less64(1E-398, 2E-398) = true
//	Less64(1, NaN) = false
//	Less64(NaN, 1) = false
//	LessEqual64(1.0, 1) = true
//	LessEqual64(1, NaN) = false
//	LessEqual64(-0, 0) = true
//	Compare64(1, 2) = -1, true
//	Compare64(2, 1) = 1, true
//	Compare64(1.0, 1) = 0, true
//	Compare64(-0, 0) = 0, true
//	Compare64(1, NaN) = 0, false
//	Compare64(NaN, NaN) = 0, false
//	Compare64(sNaN, 1) = 0, false
//	TotalOrder64(-0, 0) = true
//	TotalOrder64(0, -0) = false
//	TotalOrder64(1.0, 1) = true
//	TotalOrder64(1, 1.0) = false
//	TotalOrder64(-1, -1.0) = true
//	TotalOrder64(-1.0, -1) = false
//	TotalOrder64(1.0, 1.0) = true
//	TotalOrder64(0E+369, 0E-398) = false
//	TotalOrder64(0E-398, 0E+369) = true
//	TotalOrder64(-Infinity, -9.999999999999999E+384) = true
//	TotalOrder64(9.999999999999999E+384, Infinity) = true
//	TotalOrder64(Infinity, NaN) = true
//	TotalOrder64(NaN, Infinity) = false
//	TotalOrder64(-NaN, -Infinity) = true
//	TotalOrder64(-Infinity, -NaN) = false
//	TotalOrder64(-NaN, NaN) = true
//	TotalOrder64(NaN, -NaN) = false
//	TotalOrder64(NaN, NaN) = true
//	TotalOrder64(sNaN, NaN) = true
//	TotalOrder64(NaN, sNaN) = false
//	TotalOrder64(-sNaN, -NaN) = false
//	SameQuantum64(1.0, 2.0) = true
//	SameQuantum64(1.0, 1) = false
//	SameQuantum64(Infinity, -Infinity) = true
//	SameQuantum64(NaN, sNaN) = true
//	SameQuantum64(Infinity, NaN) = false
//	SameQuantum64(1, Infinity) = false
//	Quantum64(1.50) = 0.01
//	Quantum64(-5E+3) = 1E+3
//	Quantum64(123) = 1
//	Quantum64(0.00) = 0.01
//	Quantum64(-0E+369) = 1E+369
//	Quantum64(1E-398) = 1E-398
//	Quantum64(9.999999999999999E+384) = 1E+369
//	Quantum64(Infinity) = Infinity
//	Quantum64(-Infinity) = Infinity
//	Quantum64(NaN) = NaN
//	Quantum64(-sNaN7) = -NaN7
//	Quantum128(1.000000000000000000000000000000000) = 1E-33
//	Min64(3, 2) = 2
//	Min64(-10, 3) = -10
//	Max64(3, 2) = 3
//	Max64(-10, 3) = 3
//	Min64(0, -0) = -0
//	Min64(-0, 0) = -0
//	Max64(-0, 0) = 0
//	Max64(0, -0) = 0
//	Max64(1, 1.0) = 1
//	Min64(-1.0, -1) = -1
//	Min64(-Infinity, 5) = -Infinity
//	Max64(Infinity, 5) = Infinity
//
// Sign operations (bit operations on any encoding):
//
//	Neg64(1.50) = -1.50
//	Neg64(-0) = 0
//	Neg64(Infinity) = -Infinity
//	Neg64(NaN) = -NaN
//	Neg64(sNaN) = -sNaN
//	Abs64(-1.50) = 1.50
//	Abs64(-0E+5) = 0E+5
//	Abs64(-NaN) = NaN
//	Abs64(-sNaN) = sNaN
//	CopySign64(1.50, -0) = -1.50
//	CopySign64(-1.50, 2) = 1.50
//	CopySign64(Infinity, -NaN) = -Infinity
//	CopySign64(-sNaN, 1) = sNaN
//
// Payload operations (clause 9.7; NaNp is the quiet NaN with payload p,
// sNaNp the signaling one):
//
//	Payload64(NaN42) = 42
//	Payload64(-sNaN42) = 42
//	Payload64(NaN) = 0
//	Payload64(NaN999999999999999) = 999999999999999
//	Payload64(NaN1000000000000000) = 0
//	Payload64(1.5) = -1
//	Payload64(Infinity) = -1
//	Payload64(0) = -1
//	Payload128(NaN999999999999999999999999999999999) = 999999999999999999999999999999999
//	NaNWithPayload64(42) = NaN42
//	NaNWithPayload64(4.20E+1) = NaN42
//	NaNWithPayload64(42.000) = NaN42
//	NaNWithPayload64(0) = NaN
//	NaNWithPayload64(-0E-5) = NaN
//	NaNWithPayload64(999999999999999) = NaN999999999999999
//	NaNWithPayload64(1000000000000000) = 0
//	NaNWithPayload64(1E+15) = 0
//	NaNWithPayload64(4.2) = 0
//	NaNWithPayload64(-1) = 0
//	NaNWithPayload64(Infinity) = 0
//	NaNWithPayload64(NaN42) = 0
//	NaNWithPayload128(1000000000000000) = NaN1000000000000000
//	SignalingNaNWithPayload64(42) = sNaN42
//	SignalingNaNWithPayload64(0) = sNaN
//	SignalingNaNWithPayload64(0.5) = 0
//
// Integer conversions:
//
//	Int64From64(1E+2, RoundTowardZero) = 100, Exact
//	Int64From64(-0, RoundTowardZero) = 0, Exact
//	Int64From64(1.5, RoundTowardZero) = 1, Inexact
//	Int64From64(-1.5, RoundTowardZero) = -1, Inexact
//	Int64From64(1.5, RoundTiesToEven) = 2, Inexact
//	Int64From64(2.5, RoundTiesToEven) = 2, Inexact
//	Int64From64(2.5, RoundTiesToAway) = 3, Inexact
//	Int64From64(-1.5, RoundTowardNegative) = -2, Inexact
//	Int64From64(-1.5, RoundTowardPositive) = -1, Inexact
//	Int64From64(0.001, RoundTowardZero) = 0, Inexact
//	Int64From64(-0.001, RoundTowardZero) = 0, Inexact
//	Int64From64(1E-398, RoundTowardPositive) = 1, Inexact
//	Int64From64(9.223372036854775E+18, RoundTowardZero) = 9223372036854775000, Exact
//	Int64From64(9.223372036854776E+18, RoundTowardZero) = 9223372036854775807, Inexact|Overflow
//	Int64From64(1E+19, RoundTowardZero) = 9223372036854775807, Inexact|Overflow
//	Int64From64(-1E+19, RoundTowardZero) = -9223372036854775808, Inexact|Overflow
//	Int64From64(Infinity, RoundTowardZero) = 9223372036854775807, Invalid
//	Int64From64(-Infinity, RoundTowardZero) = -9223372036854775808, Invalid
//	Int64From64(NaN, RoundTowardZero) = 0, Invalid
//	Int64From64(sNaN, RoundTowardZero) = 0, Invalid
//	Int64From128(9223372036854775807, RoundTowardZero) = 9223372036854775807, Exact
//	Int64From128(-9223372036854775808, RoundTowardZero) = -9223372036854775808, Exact
//	Int64From128(9223372036854775807.5, RoundTowardZero) = 9223372036854775807, Inexact
//	Int64From128(9223372036854775807.5, RoundTiesToEven) = 9223372036854775807, Inexact|Overflow
//	Int64From128(9223372036854775808, RoundTowardZero) = 9223372036854775807, Inexact|Overflow
//	Int64From128(-9223372036854775808.5, RoundTowardZero) = -9223372036854775808, Inexact
//	Uint64From64(1.844674407370955E+19, RoundTowardZero) = 18446744073709550000, Exact
//	Uint64From64(2E+19, RoundTowardZero) = 18446744073709551615, Inexact|Overflow
//	Uint64From64(-1, RoundTowardZero) = 0, Inexact|Overflow
//	Uint64From64(-1.5, RoundTowardZero) = 0, Inexact|Overflow
//	Uint64From64(-0.5, RoundTowardZero) = 0, Inexact
//	Uint64From64(-0.5, RoundTiesToEven) = 0, Inexact
//	Uint64From64(-0.5, RoundTiesToAway) = 0, Inexact|Overflow
//	Uint64From64(-0, RoundTowardZero) = 0, Exact
//	Uint64From64(-Infinity, RoundTowardZero) = 0, Invalid
//	Uint64From64(Infinity, RoundTowardZero) = 18446744073709551615, Invalid
//	Uint64From64(NaN, RoundTowardZero) = 0, Invalid
//	Uint64From128(18446744073709551615, RoundTowardZero) = 18446744073709551615, Exact
//	Uint64From128(18446744073709551616, RoundTowardZero) = 18446744073709551615, Inexact|Overflow
//
// Binary floating-point conversions (binary values as Go literals):
//
//	Float64To64(0.5, RoundTiesToEven) = 0.5
//	Float64To64(2, RoundTiesToEven) = 2
//	Float64To64(0.125, RoundTiesToEven) = 0.125
//	Float64To64(1e20, RoundTiesToEven) = 1.000000000000000E+20
//	Float64To128(1e20, RoundTiesToEven) = 100000000000000000000
//	Float64To64(0.1, RoundTiesToEven) = 0.1000000000000000
//	Float64To64(0.1, RoundTowardPositive) = 0.1000000000000001
//	Float64To64(0.1, RoundTowardZero) = 0.1000000000000000
//	Float64To128(0.1, RoundTiesToEven) = 0.1000000000000000055511151231257827
//	Float64To128(0.1, RoundTowardPositive) = 0.1000000000000000055511151231257828
//	Float64To64(0.3, RoundTiesToEven) = 0.3000000000000000
//	Float64To64(1e23, RoundTiesToEven) = 9.999999999999999E+22
//	Float64To128(1e23, RoundTiesToEven) = 99999999999999991611392
//	Float64To64(1.7976931348623157e308, RoundTiesToEven) = 1.797693134862316E+308
//	Float64To64(1.7976931348623157e308, RoundTowardZero) = 1.797693134862315E+308
//	Float64To64(5e-324, RoundTiesToEven) = 4.940656458412465E-324
//	Float64To64(5e-324, RoundTowardPositive) = 4.940656458412466E-324
//	Float64To64(+Inf, RoundTiesToEven) = Infinity
//	Float64To64(-Inf, RoundTiesToEven) = -Infinity
//	Float64To64(NaN, RoundTiesToEven) = NaN
//	Float32To64(0.1, RoundTiesToEven) = 0.1000000014901161
//	Float32To128(0.1, RoundTiesToEven) = 0.100000001490116119384765625
//	Float32To64(16777216, RoundTiesToEven) = 16777216
//	Float64From64(0.5, RoundTiesToEven) = 0.5
//	Float64From64(0.1, RoundTiesToEven) = 0.1
//	Float64From64(123.456, RoundTiesToEven) = 123.456
//	Float64From64(-0, RoundTiesToEven) = -0
//	Float64From64(0E+369, RoundTiesToEven) = 0
//	Float64From64(9007199254740993, RoundTiesToEven) = 9007199254740992
//	Float64From64(9007199254740995, RoundTiesToEven) = 9007199254740996
//	Float64From64(9007199254740995, RoundTowardZero) = 9007199254740994
//	Float64From64(1E+309, RoundTiesToEven) = +Inf
//	Float64From64(1E+309, RoundTowardZero) = 1.7976931348623157e308
//	Float64From64(-1E+309, RoundTowardPositive) = -1.7976931348623157e308
//	Float64From64(-1E+309, RoundTowardNegative) = -Inf
//	Float64From128(1E-400, RoundTiesToEven) = 0
//	Float64From128(-1E-400, RoundTiesToEven) = -0
//	Float64From128(-1E-400, RoundTowardNegative) = -5e-324
//	Float64From64(1E-398, RoundTowardPositive) = 5e-324
//	Float64From64(1E-398, RoundTiesToEven) = 0
//	Float64From64(Infinity, RoundTiesToEven) = +Inf
//	Float64From64(-Infinity, RoundTiesToEven) = -Inf
//	Float64From64(NaN, RoundTiesToEven) = NaN
//	Float32From64(0.1, RoundTiesToEven) = 0.1
//	Float32From64(1E+39, RoundTiesToEven) = +Inf
//	Float32From64(1E+39, RoundTowardZero) = 3.4028235e38
//	Float32From64(16777217, RoundTiesToEven) = 16777216
//	Float32From64(16777219, RoundTiesToEven) = 16777220
//
// Character conversions, including the grammar's edges:
//
//	Parse64("0.00", RoundTiesToEven) = 0.00, Exact
//	Parse64("0", RoundTiesToEven) = 0, Exact
//	Parse64("0E+1", RoundTiesToEven) = 0E+1, Exact
//	Parse64("1E-7", RoundTiesToEven) = 1E-7, Exact
//	Parse64("1e5", RoundTiesToEven) = 1E+5, Exact
//	Parse64("inf", RoundTiesToEven) = Infinity, Exact
//	Parse64("-Infinity", RoundTiesToEven) = -Infinity, Exact
//	Parse64("+INF", RoundTiesToEven) = Infinity, Exact
//	Parse64("nan", RoundTiesToEven) = NaN, Exact
//	Parse64("-NaN", RoundTiesToEven) = -NaN, Exact
//	Parse64("snan", RoundTiesToEven) = sNaN, Exact
//	Parse64("-sNaN", RoundTiesToEven) = -sNaN, Exact
//	Parse64("NaN007", RoundTiesToEven) = NaN7, Exact
//	Parse64("sNaN1000000000000000", RoundTiesToEven) = sNaN, Exact
//	Parse64("", RoundTiesToEven) = NaN, Syntax
//	Parse64("-", RoundTiesToEven) = NaN, Syntax
//	Parse64(".", RoundTiesToEven) = NaN, Syntax
//	Parse64("1e", RoundTiesToEven) = NaN, Syntax
//	Parse64("1e+", RoundTiesToEven) = NaN, Syntax
//	Parse64("e5", RoundTiesToEven) = NaN, Syntax
//	Parse64(" 1", RoundTiesToEven) = NaN, Syntax
//	Parse64("1 ", RoundTiesToEven) = NaN, Syntax
//	Parse64("1_000", RoundTiesToEven) = 1000, Exact
//	Parse64("1__000", RoundTiesToEven) = NaN, Syntax
//	Parse64("_1", RoundTiesToEven) = NaN, Syntax
//	Parse64("0x10", RoundTiesToEven) = NaN, Syntax
//	Parse64("1.2.3", RoundTiesToEven) = NaN, Syntax
//	Parse64("nan1.5", RoundTiesToEven) = NaN, Syntax
//	Parse64("infinit", RoundTiesToEven) = NaN, Syntax
//	Parse64("Infinity1", RoundTiesToEven) = NaN, Syntax
//	Parse128("0.1000000000000000055511151231257827", RoundTiesToEven) = 0.1000000000000000055511151231257827, Exact
//	Parse128("12345678901234567890123456789012345", RoundTiesToEven) = 1.234567890123456789012345678901234E+34, Inexact
//	Parse128("12345678901234567890123456789012345", RoundTiesToAway) = 1.234567890123456789012345678901235E+34, Inexact
//
// # Representation of decimal128
//
// A decimal128 bit pattern is a [Uint128], a struct of two uint64 words,
// most significant first. A struct rather than separate hi and lo
// parameters because the two conventions (hi, lo) and (lo, hi) both
// occurred in the code this package replaces and a struct makes the
// mistake impossible, and because a two-word struct and two scalar words
// cost the same under the register ABI. The same type carries 128-bit
// coefficients, as uint64 carries both decimal64 bit patterns and 64-bit
// coefficients. A Uint128 is a value, not a memory image: it has no
// defined relationship to the byte order of a decimal128 in memory.
//
// # Width-specific code
//
// decimal64's arithmetic is plain Go written in a width-neutral
// coefficient vocabulary (coef64.go): a fixed set of functions over the
// coefficient and double-width types that carry the width in their names.
// decimal128's arithmetic is the UBD kernel ("The UBD kernel"), which
// follows decimal64's algorithms in the same vocabulary at 128 bits
// (coef128.go). Neither is generated. Until 2026-11-24 the BID arithmetic
// of both widths was generated from templates, one source per family of
// operations in which every width-dependent identifier ended in a capital
// W; once decimal128 moved to the UBD kernel, the templates had one width,
// and their decimal64 output became the source. The alternatives to
// writing each width over a shared vocabulary, generics over a width type
// and one core over a 128-bit intermediate with the format parameters as
// run-time values, were rejected on measurement. This section records the
// spike that decided it (2026-10-30, target T1.1.2) and the rules that
// width-specific code follows. The spike code was discarded; the numbers
// and the decision are what remain.
//
// The spike implemented addition and multiplication for both widths four
// times over one algorithm: unpack; align exponents by scaling the
// coefficient with the larger exponent up to Precision+3 digits and
// truncating the other with a sticky bit; add or subtract; for
// multiplication take the full double-width product and reduce it by a
// power of ten to Precision+1 digits with a sticky bit; round once in the
// given mode with exponent clamping, overflow and subnormal handling;
// pack. The four forms were hand-written per width (the baseline),
// generated from a template, generic over a width type whose arithmetic is
// reached through methods of the type parameter (the format parameters
// passed by pointer, so the dictionary carried only the methods), and a
// single core over Uint128 coefficients and a 256-bit product with the
// format parameters passed by pointer. All four agreed bit for bit with
// each other in all six rounding modes, and with a math/big reference in
// RoundTiesToEven, on 4096 random operand pairs per width (70% with
// exponents within 4 of each other, 20% spread over ±(Precision+10),
// 10% equal) and on the special values. The strawman is the runtime of
// this tree's decimal64 and decimal128 operators, timed through the
// operators; float64 is the hardware operation.
//
// Timings are benchstat medians of 20 interleaved passes of 300000
// iterations each on one CPU; ± is the spread. Apple M4 Max, macOS 26.6.2,
// this tree at 7807ba793d (go1.26 development), 2026-10-30, with a load
// average near 40 from concurrent toolchain builds. Fixed iteration counts
// and interleaving keep the comparison fair under that load; the absolute
// numbers may be pessimistic.
//
// darwin/arm64, native:
//
//	        hand       generated   generic    wide core   strawman    float64
//	Add64   10.2n ±6%  10.6n ±4%   22.7n ±1%  17.3n ±2%   10.8n ±7%   0.71n ±3%
//	Mul64   10.6n ±4%  11.1n ±4%   23.4n ±2%  15.0n ±3%   44.6n ±1%   0.91n ±1%
//	Add128  15.8n ±4%  15.5n ±4%   27.9n ±1%  18.4n ±5%   29.4n ±2%
//	Mul128  21.5n ±2%  22.5n ±3%   35.3n ±1%  23.8n ±3%    266n ±2%
//
// Relative to hand-written (benchstat, n=20, ~ means no significant
// difference): generated ~ (p=0.08), ~ (p=0.09), ~ (p=0.13), +4.8%
// (p=0.001); generic +122%, +120%, +77%, +64%; wide core +69%, +41%,
// +16%, +11%.
//
// darwin/amd64 under Rosetta 2 on the same machine:
//
//	        hand       generated   generic    wide core   strawman    float64
//	Add64   11.7n ±4%  12.8n ±4%   37.9n ±3%  19.3n ±6%   11.2n ±4%   0.70n ±2%
//	Mul64   43.3n ±1%  43.8n ±1%   64.0n ±3%  43.9n ±1%   48.2n ±0%   0.70n ±2%
//	Add128  37.4n ±1%  37.3n ±3%   60.3n ±4%  39.3n ±1%   33.2n ±3%
//	Mul128   148n ±1%   148n ±1%    165n ±1%   149n ±1%    304n ±1%
//
// Relative to hand-written: generated +9.8% (p=0.000), +1.1%, ~ (p=0.67),
// ~ (p=0.49); generic +225%, +48%, +61%, +11%; wide core +66%, +1.4%,
// +5.1%, +1.2%. Rosetta's translation of the 64-bit divide dominates every
// multiply and flattens the differences there; the Add64 row is the
// informative one.
//
// No Linux host was reachable when the spike ran, so the Rosetta numbers
// stand in only for the relative ordering of the candidates and are not
// linux/amd64 timings. The 10% gap between generated and hand-written Add64
// under Rosetta, absent natively, is unexplained. The kernel itself has
// since been measured on linux/amd64, on a shared CI runner (AMD EPYC 7763,
// testdata/bench_baseline_linux_amd64.txt), where decimal64's Add64 takes
// 21.6 ns and Mul64 20.4 ns against 1.9 ns for float64 in the same run. The
// spike's hand-written code no longer exists, so those rows have no
// width-specific comparison on this platform.
//
// Why generation. The generated code is the hand-written code. Every
// coefficient helper of the decimal64 instantiation inlines (the compiler
// reports "inlining call to" for all twenty and "cannot inline" for none),
// the generated add64 is 264 instructions against 256 hand-written and
// mul64 108 against 120, the stack frames are the same size, there are no
// indirect calls, nothing allocates, and the timings are within noise
// natively at both widths. One template is one source of truth for each
// algorithm, which is the proposal's claim that decimal64 is nearly free
// once decimal128 exists.
//
// Why not generics. A method call on a value of type-parameter type
// compiles to a load from the dictionary and an indirect call, in every
// shape instantiation including go.shape.uint64, and the inliner cannot
// see through it: the generic add had 23 indirect calls and the multiply
// 14, with half again as much code. The compiler devirtualizes such calls
// only after inlining the whole generic function into its caller, which a
// 250-instruction arithmetic routine never is. A constraint whose type set
// unites uint64 and Uint128 has no core type, so the operators are
// unavailable on the type parameter and methods are the only way to reach
// the arithmetic; a traits type parameter (a zero-size struct carrying the
// operations) makes the same indirect calls. The runtime can call generic
// code in an imported package (it instantiates
// internal/runtime/atomic.Pointer[T]; the dictionary is a static read-only
// symbol and nothing allocates), so the objection is cost, not
// possibility: 2.2× on decimal64 natively, 3.3× under Rosetta.
//
// Why not one core over a wide intermediate. It is the simplest form and
// needs no generator, and for decimal128 it is the hand-written code with
// the format parameters loaded from memory (+11% to +16% natively). But
// decimal64 then pays two-word arithmetic for every coefficient operation
// and a 128-by-64 division where a 64-by-64 one would do: +69% on addition
// and +41% on multiplication natively, +66% on addition under Rosetta
// (320 instructions in the core add against 256). That fails the
// requirement that decimal64 stay within noise of a width-specific
// implementation.
//
// Runtime and bootstrap constraints checked by the spike:
//
//   - The package is absent from runtimePkgs in
//     cmd/internal/objabi/pkgspecial.go (internal/strconv is present), so
//     it is compiled as an ordinary package: implicit allocation is not
//     diagnosed, and under -race, -msan or -asan it is instrumented although
//     the runtime calls it. Adding it to that list is a prerequisite of the
//     runtime import whatever the width strategy; the generated form needs
//     nothing else from that list.
//   - No function needs //go:nosplit; the strawman's dadd64 is not nosplit
//     either. Generated frames: add64 0x48 bytes of locals, mul64 0x48,
//     add128 0xc8, mul128 0x78, the same as hand-written.
//   - Uint128 is passed and returned in two registers under the register
//     ABI on arm64 and amd64 in every candidate, including the
//     go.shape.struct instantiation; the two-word struct costs nothing over
//     (hi, lo) pairs, as "Representation of decimal128" assumes.
//   - The decimal64 files are ordinary Go that the minimum bootstrap
//     toolchain compiles. The generators carry //go:build ignore, which
//     the bootstrap build honours; no go:generate step runs in any build.
//   - No candidate allocates (0 B/op in every benchmark).
//
// The generated form was chosen and served both widths until the UBD
// kernel replaced the 128-bit instance. The decimal64 source is the last
// generated output, moved unchanged, so the compiled code is what it was;
// the reasons against generics and a wide core stand.
//
// Rules for width-specific code. These bind decimal64's arithmetic, the
// UBD kernel's coefficient arithmetic and every operation added to either.
//
//  1. Types. coef64 is the coefficient type, declared as the alias
//     "type coef64 = uint64" in coef64.go, so signatures are the API's own
//     types; wide64 is the double-width product, "type wide64 = Uint128".
//     coef128.go declares "type coef128 = Uint128" and
//     "type wide128 = Uint256". Bit patterns and coefficients share a
//     type, as uint64 and Uint128 do in the API.
//  2. Helpers. The width-specific arithmetic is a fixed vocabulary of
//     functions over the coefficient and wide types, defined with matching
//     signatures in coef64.go and coef128.go. Each name is the
//     width-independent name with the width appended: at 64 bits cIsZero64,
//     cCmp64, cAdd64, cSub64, cOdd64, cDigits64, cMulPow1064(c, k),
//     cDivPow1064(c, k) (q, r coef64), cGtMax64, cPow1064(k),
//     cMulFull64(a, b) wide64, cReduce64(p wide64, k) (q coef64, sticky
//     bool) and cLenFull64(p wide64) int, with the decimal-digit primitives
//     cShift64, cShiftFull64, cReduceClass64, cScale64, cScaleTab64 and
//     cScaleFull64 (digits.go says what a caller may assume of them), the
//     rounding routine's cLo64(p wide64) coef64, cInc64, cMax64() and
//     cInf64(neg), the division's cMulPow10Full64(c, k) wide64 (a
//     coefficient scaled into the double width) and cDivFull64(n wide64,
//     d coef64) (q, r coef64) (the 128-by-64 division whose quotient fits
//     a coefficient), cNaN64() (the canonical quiet NaN) and cQuiet64(x)
//     (the NaN x made quiet, as "NaN results" says), the remainder's
//     cModFull64, the character conversions' cSplit64(c) (hi, lo uint64)
//     and cWide64(m Uint128) wide64, and FMA's cAddFull64, cSubFull64 and
//     cIncFull64, extended as the operations need. coef64.go holds nothing
//     else, and every function in it must inline; check with
//     -gcflags=-m=2 after changing one (no "cannot inline c…64"; plain -m
//     does not print "cannot inline" lines). coef128.go holds the 128- and
//     256-bit arithmetic of the UBD kernel and the layout-free helpers it
//     shares with nothing else; it may call unexported Uint128 and Uint256
//     functions freely.
//  3. The width-specific functions are unexported (add64, round64, ...).
//     The exported, documented functions in arith.go, round.go and the
//     other API files are one-line wrappers, which the inliner removes; the
//     API files do not change shape as operations are implemented. The
//     decimal128 ones are wrappers too: each converts its operands with
//     toUBD, calls the UBD kernel and converts the result with fromUBD.
//  4. Width constants are compile-time constants (Precision64,
//     Precision128), never fields of a format value passed at run time,
//     and the package has no generic code. The two rejected forms are not
//     to be reintroduced piecemeal.
//  5. Width-independent code (the rounding-direction decision, the digit
//     estimate from a bit length, the RoundingDirection and Status types, the exact
//     arithmetic of the binary conversion) is ordinary Go in ordinary
//     files, written once. The width-specific files hold only what mentions
//     a coefficient, a product or a format constant.
//  6. Generated code is tables only. gen_arith.go (//go:build ignore, run
//     by "//go:generate go run gen_arith.go" in arith.go) writes zpow10.go,
//     the powers of ten that the helpers index and their reciprocals, and
//     zdpd.go, the declet tables of the DPD conversions; gen_recip.go
//     writes reciptab.go. Nobody edits a generated file. TestGenerated,
//     guarded by testenv.MustHaveGoRun, regenerates zpow10.go and zdpd.go
//     into a scratch directory and fails on any difference from the
//     committed files.
//  7. The numbers above are the ratchet. A decimal64 operation that falls
//     more than noise behind the hand-written row on the same machine has
//     a helper that stopped inlining or an algorithm that grew a
//     width-independent cost; fix that, do not special-case the width.
//
// # The UBD kernel
//
// decimal128's arithmetic is the UBD kernel (ubd.go and ubd_*.go), written
// by hand. UBD (unpacked binary decimal) lays a decimal128 out so that its
// coefficient comes out with one mask and its signed exponent with one
// shift, and all bits clear is +0E+0; it is decimal128's memory form on
// every target but linux/ppc64le. The UBD layout, the kernel and the
// compiler's decimal128 fast paths are migueldecimal128's work
// (https://migueldecimal128.github.io/decimal128-www/whitepapers/ubd.html).
//
// The kernel's general paths are decimal64's algorithms written at 128 bits
// over coef128.go's vocabulary, with UBD's decoding and packing, and are
// named after them: ubdAddLong128 follows addLong64, ubdRound128 round64,
// ubdRoundFace128 roundFace64, ubdDivLong128 divLong64, ubdMulLong128
// mulLong64, ubdQuantizeLong128 quantizeLong64 and ubdFMALong128 fmaLong64.
// In front of them stand paths of the kernel's own ("Straight paths"):
// ubdAddTTE128, ubdMulTTE128, ubdDivTTE128 and ubdDivWide128,
// ubdQuantizeSlow128 and ubdFMASlow128. The compiler calls the kernel's
// entries directly, and ubd.go states their contract ("The UBD kernel
// contract").
//
// The exported functions that take and return BID-128 (Add128,
// Quantize128, Parse128, Append128, Compare128 and the rest) are
// conversions around the kernel: each converts its operands with toUBD,
// calls the kernel and converts the result back with fromUBD. They serve
// linux/ppc64le's software paths, constant folding and every user of the
// BID interchange encoding. The 128-bit helpers that know no layout stay
// in their own files: coef128.go, u128.go, u256.go and recip128.go, and
// the BID-128 codec (Pack128, Unpack128) is in encoding.go.
//
// Measurements below that name decimal128 and are dated before 2026-11-24
// were taken on the BID-128 kernel that the templates generated (see
// "Width-specific code"), with hand-written entries in front of it, which
// the UBD kernel replaced on that date. The UBD kernel's entries keep those
// entries' arithmetic, so the reasoning stands; the numbers are the BID-128
// kernel's.
//
// # Inline fast paths
//
// The money cases of addition, subtraction, multiplication, quantize and the
// comparisons, word operands of one quantum, cost little more than the call
// that reaches them, so they are decided in front of the call. For
// decimal64 each such operation is a small function, add64, sub64, mul64,
// quantize64, equal64, less64 and lessEqual64, that asks an encoding-level
// helper in encoding.go (addSameQuantum64, subSameQuantum64, mulShort64,
// quantizeSame64 and sameQuantumKeys64) whether it can decide the
// operands from their bits, and otherwise calls the general path, named
// with the suffix Slow (addSlow64, ...). The helpers decide only exact
// results, which they encode exactly as the general path does; each states
// its bounds and why the general path gives the same bits, TestInlineBounds
// checks each bound from both sides and TestInlinePaths compares every
// decided result with the general path's over a pool of operands around
// the bounds.
//
// The compiler charges a call to a function of this package whose name ends
// in Slow64 or Slow128 as a cheap call, as it does runtime.heapBits.next's
// call to nextArena, so that the front, and the one-line exported wrapper
// around it, fit the inlining budget: a full call would cost 57 of its 80.
// The exported Add64, Sub64, Mul64, Quantize64, Equal64, Less64 and
// LessEqual64 inline into their callers; their inline costs, under
// -gcflags=-m=2, are between 33 (Quantize64) and 77 (Sub64), and
// cmd/compile's TestIntendedInlining fails if one of them stops inlining.
// The general paths keep their own word fast paths, so an operand pair the
// front refuses costs the front's test and nothing else. A front must stay
// small: what does not fit beside the call, such as the word fast path of
// addition at another exponent (cost 316), stays on the general path, and an
// operation whose front does not fit has none. Compare64 with a front would
// cost 88; out of line, the front costs every operand it refuses a second
// call, 11 to 16 percent on the mixed rows, so it, Min64 and Max64 call
// quietCmpSlow64 directly.
//
// The decimal128 operators on every target whose memory form is UBD have
// their fronts in the compiler, which decides the money cases on the
// stored words and calls the UBD kernel's entries for every other operand
// pair: ubdAddTTE128, ubdMulTTE128, ubdDivTTE128, the comparison entries
// and the rest (cmd/compile/internal/ssagen's ubdKernelOp; "The UBD kernel
// contract" in ubd.go). No runtime function stands between the operator
// and the kernel there: one cost a frame and a second call on every such
// operand pair, 0.6 to 0.8 ns of an addition's 9. Those entries' names and
// parameters are therefore a contract with the compiler, which passes a
// decimal128 as its two stored words, low first, as UBD128 lays them out.
// The entries take every operand, so no result depends on any of this.
//
// The decimal64 operators have the same arrangement on amd64 and arm64:
// the compiler writes the fronts addSameQuantum64, subSameQuantum64 and
// mulShort64 in SSA and calls addSlow64 (for a difference, with y negated
// unless it is a NaN), mulSlow64 and div64, with the rounding mode, for
// every operand pair they refuse and for every division
// (cmd/compile/internal/ssagen/bid64.go). Those functions' parameters are
// a contract with it too, a decimal64 as its one word. None of the three
// is the general path itself: each has a straight path in front of
// addLong64, mulLong64 or divLong64 ("Straight paths").
//
// How much the compiler writes at an operator's call site on amd64 and
// arm64 is set by -d=decimalinline, for both widths. For decimal64, at 3,
// full, it is the fronts and comparisons of the paragraph above. At 2,
// compact and the default, a comparison has only the case of one quantum
// (cmd/compile/internal/ssagen's bid64_inline.go) in front of a call to
// quietCmpSlow64, and a difference calls subSlow64, which negates y itself;
// the sum, the product and rounding keep the full paths. At 1 every
// operation is a call. So the parameters of subSlow64 and quietCmpSlow64 are
// part of the contract as well. decimal128's settings are those of the UBD
// lowering (ssagen's bid.go).
//
// The fused multiply-add of decimal128 has a front of another kind:
// UBDFMA128 tests whether the three coefficients fit a word each, which
// sends them to ubdFMALong128 and its word paths, and sends everything
// else to ubdFMASlow128 ("Straight paths").
//
// The functions of math/decimal reach these entries through
// internal/decimal, where each generic function is a test of the width and
// a call to one of two functions of concrete type that hold the conversion
// and the kernel call. The compiler charges those two calls as cheap by
// the same rule, for that package: a generic function is compiled where
// it is instantiated, in the user's package, where its calls into
// internal/decimal and internal/bid are not inlined, and its inlining
// cost counts both widths. Before, decimal.Abs of a decimal128 was four
// calls around one instruction (9.1 cycles; 3.1 after), and
// decimal.Remainder of two amounts 61.8 cycles, of which the kernel's
// were 48 (12.8 after, with the word path of "Remainder" below). The
// functions that only read or set the sign and the class (Abs, Signbit,
// IsNaN, IsInf, Copysign) go further: those bits are in one word, the
// same in both encodings and at both widths, and the generic function
// works on it where it is stored and calls nothing (Abs 0.9 cycles).
//
// # Face-value rounding
//
// Every rounded decimal64 result passes through round64, with one named
// exception: roundFace64, which rounds the swamped and the aligned addend
// of addLong64 and the inexact quotient of divLong64, and the swamped
// addend of addSlow64, which is addLong64's word path for far operands
// taken in front of it, and has no other caller. Its input is a coefficient
// q of exactly Precision64 digits at an exponent inside the format and not
// tiny, plus a fraction below one unit, not zero, whose class the caller
// knows exactly: below a half or above it for a swamped addend; for an
// aligned addend, from the digits its one shift discards, and for a
// quotient, from the remainder against the divisor, a half as well. On such
// an input round64 pads nothing, discards no digit and keeps the exponent,
// so its whole decision is one row of the table of directions,
// roundInc(class, mode, sign, odd(q), ...), and an increment of the largest
// coefficient carries to 10^(Precision64-1) one place up, overflowing above
// MaxExp64.
// roundFace64 is those steps and nothing else; it adds roundInc and calls
// pack64 and overflow64 as round64 does, so the table, the encoding and the
// overflow results are shared, not copied. Its comment proves the bounds of
// its input from addLong64's. It exists because round64's clamp, digit
// count and shift, all of which leave such an input unchanged, cost more
// than the rounding itself on far additions, and a test for this input
// inside round64 measured 2 to 7 percent on the other inexact roundings
// (Round and the binary conversions, 2026-11-10).
// TestRoundFaceValue drives it at every bound (the carry, the overflow of
// the carry at MaxExp64, the padded power of ten of a difference) in every
// mode against the reference, TestSwampedAdd at the classes around the
// swamping gap, and the oracle's operand generator reaches it in every
// mode and both classes. An addend that is not swamped but lies wholly or
// partly below x's Precision64 digits is aligned by one shift of y to the
// place of x scaled to full precision: the sum or difference of the two
// coefficients has the class of the digits that shift discarded (its
// complement for a difference, taken from one more unit), and rounds at
// face value whenever it still has exactly Precision64 digits. A sum that
// carries goes to round64 with that class, an exact one to round64's exact
// prologue, and a difference that loses its leading digit, which needs
// digits the shift discarded, takes the general alignment
// (TestAlignedAdd). Before this path the general alignment scaled x past
// Precision64 digits and round64 divided a second time to bring the sum
// back; the one shift measured 16 percent on additions and subtractions
// of full-precision operands (2026-11-10). Division scales its dividend so
// that the quotient has exactly Precision64 digits (the leading ratio of
// the coefficients decides between two scale counts). In the two nearest
// modes it then rounds without a class at all: the dividend is biased by
// half the divisor, ⌊yc/2⌋, and the quotient of the biased dividend is the
// quotient rounded to nearest with ties up, since the bias carries into
// the next unit exactly when the fraction is a half or more. The biased
// remainder tells the two cases that are not that: it equals ⌊yc/2⌋
// exactly when the division is exact, which goes on to the preferred
// exponent, and it is zero under an even divisor exactly on a tie, where
// ties to even takes the neighbour below. Both tests are rare, and the
// result is encoded by roundFace64 with no class, which adds nothing in a
// nearest mode; its carry no quotient of two coefficients reaches
// (TestDivNearest shows why and checks it). A
// directed mode takes the class of the remainder against the divisor and
// roundFace64; results near the exponent limits, which may be subnormal,
// clamped or overflowing, take one more division step and go through
// round64 with a round digit as before (divLong64's comment). The oracle's
// division regimes and the published suites' division cases cover the
// routes, and TestDivNearest the ties, the fractions next to them, the
// zero biased remainder of an odd divisor, and the exact quotients, in
// every mode. A swamped addend needs no decision at all in a nearest
// mode: x + f rounds down to x and (x - 1) + (1 - f) up to it, so
// addLong64 passes x scaled to full precision to roundFace64 with no class.
// TestRoundIsTheOnlyPacker allows roundFace64 to call pack64 and allows
// only addLong64, divLong64 and addSlow64 to call it. The UBD kernel makes
// the same exception for decimal128: ubdRoundFace128 follows roundFace64,
// and ubdAddLong128 and ubdDivLong128 call it as addLong64 and divLong64
// do.
//
// # Operands without a pattern
//
// A benchmark that repeats a few operands, or walks a pool of them in
// order, trains the branch predictor on those operands: every branch on
// their digits is predicted, and the rows read as if it always were. On
// operands drawn in an order the predictor cannot learn, each branch that
// depends on the digits is a coin toss, and a misprediction late in an
// operation also discards whatever the processor had begun of the next.
// The cost is not small. Measured on decimal128 operators over pools of
// 4096 random operand pairs (Apple M4 Max, 2026-11-10, net of the loop),
// walked in order against drawn at random, before this section's changes:
//
//	34 digits, exponents 1 to 12 apart   walked   drawn
//	  x + y                                16.0    21.8 ns
//	  x * y                                20.3    21.5
//	  x / y                                26.6    47.5
//	money amounts, two places
//	  x / y                                23.0    34.2
//
// and the side-by-side harness, whose sets are four variants of one pair,
// showed 12 ns for the addition and 18 for the division of 34-digit
// operands. A table of predictable operands understates what real data
// costs, here by a factor of up to three.
//
// So the kernel distinguishes two kinds of decision. What an operation
// decides from the kind of its operands (how many words a coefficient has,
// whether the exponents are far apart, whether a value is special) is the
// same from one call to the next in a program that computes with one kind
// of data, and stays a branch: a predicted branch lets what follows start
// before the test resolves. What it decides from the digits themselves is
// not predictable and is computed, not branched on:
//
//   - The direction of a rounding. roundInc returns the increment as a
//     number, which round64, roundFinite64, roundFace64, their UBD forms
//     and the integer conversions add; the carry out of the largest
//     coefficient is the branch, and it is rare.
//   - The class of a remainder against a half (class64, class128): two
//     borrows and a mask.
//   - Whether a coefficient reaches the next power of ten, the second half
//     of a digit count (cDigits128): the borrow of c - 10^t.
//   - An order of two coefficients (u128Lt, u128Cmp, cLt64): borrows.
//   - The corrections of the division's quotient words and of its
//     reciprocal ("Division").
//   - A comparison of two values (cCmpFinite128, compareWords, and the
//     compiler's lowering of the operators): which operand has the larger
//     exponent, whether the scaled coefficient exceeds the other, and the
//     signs.
//
// The same operators after these changes, drawn at random: 13.3 ns for
// the addition, 14.4 for the multiplication, 21.7 for the division of
// 34-digit operands and 20.2 for the division of money amounts; a
// comparison of 34-digit operands fell from 9.6 to 4.8. The benchmark rows
// named shuffled and drawn draw their operands this way: the drawn rows
// are operands of one kind, 34 digits at nearby exponents or money
// amounts, with digits, signs and order in no pattern.
//
// The comparison shows the trade most plainly, because the branches it
// gives up are cheap when predicted. Timed against the branching form it
// replaced, each on one machine in interleaved rounds (2026-11-11), the
// comparison of two decimal128 values took, in ns:
//
//	                                  branch-free   branching
//	Apple M4 Max, a pool repeated            5.9         6.7
//	Apple M4 Max, drawn at random            7.0        12.7
//	AMD EPYC 9V45, a pool repeated           7.6         5.0
//	AMD EPYC 9V45, drawn at random           8.8        14.9
//
// On amd64 the branching form wins by about 2.5 ns on operands that
// repeat and loses by 6 on operands that do not. The branch-free form is
// kept on both: operands that repeat in a pattern a predictor learns are
// a property of benchmarks more than of programs, and the comparisons of
// money amounts at one quantum, the homogeneous case where branches would
// be predicted, are decided in line by the compiler and never reach this
// code.
//
// Not every such decision is worth computing. A branch that resolves at
// the start of an operation, from the signs or the exponents just
// decoded, costs little when it mispredicts: the processor has started
// little else. One that resolves at the end, from a remainder or a class,
// costs the operation and what followed it. And the replacement is not
// free: it makes everything after it wait for the answer. Two that were
// measured and left as branches (2026-11-10): exchanging the operands of
// an addition by a mask, so that x has the larger exponent, gained 1.4 ns
// on 34-digit operands in no order, cost 0.7 on operands in one order and
// 1.3 on operands of nearly equal exponent; and forming the sum and the
// difference of an aligned addition together, chosen by the signs, gained
// 1.8 ns on operands of mixed sign and cost 1.5 on operands of one sign.
// The compiler's lowered addition of two words of one quantum keeps its
// branch on the signs for the same reason: without it the path has about
// 17 instructions where the equal-sign path has 3.
//
// The price is paid by the predictable case, where a predicted branch
// costs nothing and its replacement costs the time to compute the answer.
// Addition and multiplication gain there too (the harness rows fall 5
// percent), because their branches were late and their replacements
// short. Division does not: it is a chain in which each step waits for
// the one before, and its harness rows rise from 17.4 to about 20 ns for
// 34-digit operands and from 14.0 to about 17 for money amounts, against
// 47.5 to 21.7 and 34.2 to 20.2 on operands without a pattern. The trade
// was taken: operands are not four variants of one pair.
//
// A fixed operand can hide more than a mispredicted branch: it can hide a
// path. The conversion of a decimal128 of 34 digits to float64 decided
// most values from a 19-digit prefix and left the rest, about one random
// coefficient in a few hundred, to an exact multiprecision path that
// costs hundreds of nanoseconds, and tens of microseconds at a large
// exponent. The benchmark's one coefficient was not among them, and its
// row read 10 ns; coefficients drawn at random averaged 19 ns at an
// exponent of -30 and 201 ns at 270. The whole coefficient is now scaled
// by the 128-bit power of ten (internal/strconv's coeffScale, described
// in float.go), which leaves one value in 2^74 undecided, and the same
// pools take 12 ns at every exponent. The rows Float64From/128/drawn and
// drawn-large hold it. Every other operation was then run on operands
// drawn at random against its fixed row (the binary-to-decimal
// conversions, the fused multiply-add, quantize, the integral rounding,
// the integer conversions, parsing, formatting and the remainder): none
// has such a tail; they take 1.2 to 1.8 times their fixed rows, which is
// the branches of this section.
//
// # Division
//
// The 256-by-128 division at the centre of a decimal128 division
// (u256Div128) follows Möller and Granlund's division by a reciprocal, and
// u256.go states the method. Three things in it follow from the section
// above.
//
// The reciprocal of the divisor's leading word is computed without a
// division where the target has no instruction for one. bits.Div64 is
// then a routine of two hardware divisions and two loops of corrections
// whose trips depend on the operand: alone, it takes 5.6 ns on one divisor
// repeated and 11.6 on divisors without a pattern, and the table and
// Newton steps of reciprocalNewton 5.9 and 6.7. On amd64 bits.Div64 is the
// division instruction and is used.
//
// The corrections are carries and masks. The first correction of the
// two-word reciprocal applies to more than half of all divisors, and that
// of a quotient word about half the time. The product that the
// reciprocal's second correction needs is started before the first has
// finished, and adjusted for it.
//
// The leading quotient word does not wait for the two-word reciprocal. A
// decimal128 quotient has 34 digits, under 113 bits, so its leading word
// has under 50, and an estimate from the leading word of the divisor
// alone is then exact but for a few times in a thousand (div3by2Lead).
// The two-word reciprocal is extended beside that step and serves the
// second word, which needs it.
//
// The correction of a quotient word is a selection, not a masked addition.
// The candidate is right or one too large as often as not; both
// remainders are formed, the one against the candidate and the one against
// its successor, and the comparison selects between them, two
// instructions deep where adding the divisor back under a mask was seven
// from the comparison to the high word of the remainder, which the next
// step waits for. On a quotient of 34 digits by a two-word divisor that
// was 74.2 cycles to 70.1 on a fixed pair and 90.8 to about 83 on operands
// drawn at random (2026-11-11). The last, rare correction stays a branch;
// where it would otherwise be made a selection too, it is written as a
// loop of at most one trip.
//
// Measured and not adopted in the same pass: the leading quotient word of
// ubdDivWide128 from the reciprocal of the divisor's high word alone
// (div3by2Lead written out), so that it need not wait for the two-word
// reciprocal: 75.5 cycles against 71.7 on the fixed pair, level on drawn
// operands.
//
// A zero operand is decided where the division's entry (ubdDivTTE128)
// sees it: a zero dividend over a non-zero word is the zero at the
// preferred exponent, and a non-zero dividend over zero the infinity (18.2
// cycles to 6.8 and 13.8 to 6.7 through the operator). 0 / 0 and a
// dividend that only reads as zero go on to ubdDivLong128.
//
// A decimal64 division has an entry of its own, div64 (2026-11-14). Its
// quotient has 16 digits, under 54 bits, and its divisor one word, so the
// division at its centre is two words by one with a quotient of one word.
// On arm64 a profile of decimal64 divisions of money amounts drawn at
// random put 12 percent of their time in bits.Div64 and 51 in divLong64
// itself, the general decoding, digit counts and dispatch. div64 makes the
// division from the processor's word division, about 9 cycles on the M4
// whatever the operands, in one of two ways. A divisor below 10^9, which
// the divisors of money are, divides twice in decimal: the dividend scaled
// to 15 or 16 digits, and then the remainder scaled by the places left, so
// that the first division waits for one table load and one product and the
// digit counts and the leading ratio are found beside it. A larger divisor
// takes an estimate of the quotient in float64, within 7 of it, whose
// remainder is exact in the low word alone; one word division of that
// remainder, with 16 divisors added, gives the correction and the remainder
// at once. The estimate's error decides only how many divisors must be
// added, never a result bit: div64's comment bounds it, and
// TestDiv64Estimate measures it, at most 4 on operands drawn to make it
// large. On amd64 bits.Div64 is the instruction, and div64 divides by it
// once. Operands of the second form are decoded and divided here too, and
// zeros and a divisor that is a power of ten are decided as ubdDivTTE128
// decides them; the directed modes, which the compiler never passes, and every
// special value are divLong64's.
//
// Through the operator, on the side-by-side harness's sets (Apple M4 Max,
// 2026-11-14; instructions and cycles per operation net of the loop, which
// its float64 rows measure, and nanoseconds with the loop, the median of
// eight interleaved runs; drawn rows draw 1024 pairs by a generator):
//
//	                                        before            after
//	money       1234.56 / 78.90         235  26.8  7.2    111  15.1  4.3
//	full        16 digits each          305  36.9  9.9    145  18.8  5.3
//	far         1.23456789E+30 / E-30   271  29.4  8.2    111  15.2  4.4
//	pow10       123456.789 / 1000       157  17.4  5.0    127  14.5  4.3
//	drawn-money amounts, two places     268  81.3 23.0    116  19.5  6.7
//	drawn-full  16 digits, 1-12 apart   285  75.8 19.7    129  29.2  9.1
//
// decimal128 takes 8.2, 10.6, 8.2, 5.9, 13.5 and 15.2 ns on the same
// sets, and float64 0.43 on the fixed sets and 1.6 on the drawn ones.
//
// # Remainder
//
// Rem and Mod had the general route only: 1234.56 rem 0.05 was a 256-bit
// product, a division by reciprocals and the rounding routine, 409
// instructions and 48 cycles. Operands of one word each whose scaled
// coefficient still fits a word take one division instruction and the word
// packer: 99 instructions and 9.6 cycles (decimal64: 228 and 28 to 104 and
// 12.6).
//
// Operands more than a stride of 38 places apart reduce by repeated
// squaring modulo twice the divisor, and the squarings are a chain, each
// waiting for the one before, so the time of the operation is what one
// step spends between its operands and its result. The step was a
// product, a prepared division and two quotient steps, four calls deep;
// it is u128MulMod, one function that calls nothing. Residues stay in the
// form a division step leaves them in, shifted as the divisor is
// normalised, so that nothing is shifted down and up again between steps;
// the correction of a step is the selection of "Division"; the base is
// reduced before the loop, where its first square had missed the prepared
// modulus altogether; and the square after the last bit of the exponent
// is not computed. At the widest gap of decimal128, twelve such steps:
// 3180 instructions and 755 cycles to 1671 and 520; decimal64, with
// div2by1 where the target has no instruction for two words by one, 938
// and 214 to 612 and 118.
//
// The reduction of each product is then one quotient step with words of
// 128 bits, by a 128-bit reciprocal of the normalised modulus, where it
// was two steps with words of 64, the second waiting for the first's
// remainder: more instructions and a shorter chain, 516 cycles to 467 at
// the widest gap (2026-11-12). Montgomery's product was weighed for this
// and not built: its chain is about as short, and it needs an odd modulus
// (twice the divisor never is), a change of domain at each end and a
// correction for the factor of two.
//
// # Straight paths
//
// The time of a decimal128 operation on two-word coefficients, and of a
// division on any, was set less by what the operation computes than by
// what the general routines do around it. The processor's own counters say
// so (on macOS, "/usr/bin/time -l" reports instructions retired and cycles
// for a process, and a benchmark run at a fixed count, less the same run
// at a count of one, gives both per operation; unlike a timing, the
// instruction count does not move with the machine's load). A division of
// two money amounts retired 470 instructions, at more than six to the
// cycle; the arithmetic it needs is under 150. The rest was the general
// path's glue: decoding in a form that serves every operand, calls to
// helpers too large to inline, each of which sends every live value
// through memory because the Go calling convention saves no register
// across a call, digit counts and comparisons at the width of the widest
// case, and a rounding routine that begins by finding out what its caller
// knew.
//
// So the three operators have, for decimal128, an entry written by hand in
// front of the general routine, which keeps every operand: ubdDivTTE128
// and ubdDivWide128 in front of ubdDivLong128, ubdAddTTE128 in front of
// ubdAddLong128, ubdMulTTE128 in front of ubdMulLong128 (ubd_div.go,
// ubd_add.go, ubd_mul.go). Each takes finite operands in a mode that
// rounds to nearest, computes one result in one pass with as few calls as
// its arithmetic allows, and hands everything else to the general routine
// by calling it with the original operands: the special values, the
// directed modes, and any result that ubdPackWord refuses, which covers
// the subnormal range, overflow, a clamped exponent and a coefficient that
// a rounding carried to 10^34. A
// decimal64 operation is word arithmetic throughout; its three operations
// have such entries, addSlow64 in front of addLong64 (add64.go), mulSlow64
// in front of mulLong64 (below) and div64 in front of divLong64 (div64.go;
// see the end of "Division").
//
// All three round the same way. The value whose digits are to go is
// biased by half of the power of ten it is divided by (half the divisor,
// in a division), so that the quotient is already rounded half up; the
// remainder of that division is zero exactly on a tie, which then takes
// the even neighbour by its low bit, and nothing else about the direction
// of the rounding is computed or branched on.
//
// Measured on operands drawn without a pattern (Apple M4 Max, 2026-11-10,
// instructions and cycles per operation, net of the loop):
//
//	                                       before        after
//	amount / amount                      505  98.9     188  46.2
//	34 digits / amount                   490  81.0     173  32.3
//	34 digits / 34 digits                580  88.6     425  80.5
//	34 digits + 34 digits                353  55.1     207  27.2
//	34 digits × 34 digits                486  62.0     203  42.3
//	34 digits × amount                   442  67.6     201  42.9
//
// Three things learned on the way govern how these functions are written.
//
// A function that calls nothing spills nothing. Where a helper was too
// large to inline and the path is hot, its body is written out in the
// caller (the digit count and the division by a power of ten in
// ubdMulTTE128 and ubdAddTTE128): the same instructions without the call, the
// frame and the stores and loads either side.
//
// The order of the text is the order of the work. The processor starts
// what it reads first, and these paths are long enough that what is
// written last waits for room. The longest chain is therefore written
// first: asking for a divisor's reciprocal before the digit counts, which
// left less to save across its calls, made ubdDivWide128 a tenth slower,
// because the chain that ends in the quotient then started ninety
// instructions late.
//
// A division instruction can beat a reciprocal even where it is slow. A
// divisor below 2^32, which the divisors of money are, divides a dividend
// of three words half a word at a time by four word divisions: a chain
// some twelve cycles longer than the reciprocal's, in a tenth of its
// instructions, and faster by a fifth.
//
// An exact quotient needs no long division. A divisor b divides a × 10^j
// for some j exactly when its part prime to ten divides a, and the least
// such j is the twos or fives of b in excess of those of a. ubdDivTTE128 tests
// that first for one-word operands, at the cost of a shift, a multiply and
// a division instruction, and an exact quotient (an amount over a count,
// 1234.56 / 3.00) is then one more division: 44 cycles became 14, where
// the long division found the quotient to 34 digits and searched it for
// its zeros. Divisions that are not exact pay about a tenth for the test.
//
// Not everything computed is better than a branch. In ubdAddTTE128 the exact
// sum and the rounded one, and the sum and the difference, stay separate
// branches: dividing always (by one when nothing is dropped) and adding
// under a mask of the signs made the function indifferent to operands
// that mix those cases, and a third slower on operands that do not. The
// cost is that sums at one exponent or one apart, which alternate between
// the cases and carry often, run a sixth slower than before this section.
//
// Two more operations have such an entry since (2026-11-11).
//
// Addition of word operands far apart. The exact word path of addLong64 and
// ubdAddLong128 aligns across 19 places; beyond it word operands took the
// general addition, 247 instructions and 26.7 cycles through the operator
// for 1.23456789E+30 + 9.87654321E-30, whose result is the larger operand
// scaled to 34 digits. Across farWordGap places beyond that scale a word y
// is below a twentieth of a unit of the scaled x, so to nearest the sum is
// that x, which the word packer encodes, and in a directed mode y is the
// fraction of a swamped addend, which the face-value rounding rounds
// ("Face-value rounding"): 161 instructions and 15.9 cycles.
//
// The fused multiply-add. ubdFMASlow128 takes operands of which one has two
// words, with z at the exponent of the product or up to 38 places above
// it, which is the step of a sum of products or of a polynomial at full
// precision. The product is exact in four words, z scaled to its exponent
// is four more, their sum or difference is the exact value at the
// preferred exponent, and it is rounded once as ubdMulTTE128 rounds its
// product. On operands of 34 digits drawn at random: 787 instructions and
// 101.6 cycles to 287 and 47.7.
//
// Quantize. ubdQuantizeSlow128 takes a coefficient of two words, which is
// what a division or a long product leaves and what is then brought to
// two places. With digits to drop it biases the coefficient by half of
// the power of ten and divides once, the zero remainder the tie; with
// digits to add it refuses by one comparison or scales by one multiply.
// A 34-digit value rounded to two places: 256 instructions and 33.8 cycles
// to 168 and 19.4 through math/decimal; the refusal of a value that does
// not fit the quantum, 116 and 14.3 to 81 and 8.0 (2026-11-12).
//
// Decimal64 multiplication (2026-11-14). The operator's front takes a
// product below 2^53; every other went to mulLong64, whose rounding
// routine spent most of its time finding out again what the product's
// size already said: a digit count, a division by a power of ten through
// reduceClass64 and a class. mulSlow64 now multiplies finite canonical
// operands of either encoding form, in a nearest mode, itself. Two words
// hold the exact product; one of 16 digits or fewer is encoded at once.
// One that rounds is looked up by its leading zeros in prodTab64, whose
// entry holds the power of ten that settles the digit count, and both
// candidate powers 10^j with their reciprocals at a shift that the bit
// length fixes. The borrow against the power picks one by a select, the
// product shifted by the entry's amount is multiplied by the reciprocal,
// and one comparison of the remainder of the product biased by half of
// 10^j corrects the estimate; a zero remainder is the tie. The estimate
// needs no bias of its own, because the shift keeps the shifted product
// and the reciprocal below 2^62, which leaves it within a half of the
// unbiased quotient (prodRound64 proves it). The encoding form of each
// operand is chosen by a select, not a branch: one random 16-digit
// coefficient in nine has the second form, and a branch on it cost 8
// percent on random operands and 20 on operands from 4 × 10^15 up, in the
// kernel's own loop. Through the operator, loop included, on
// an M4 Max: 16-digit operands, 302 instructions and 35.5 cycles to 133
// and 16.0 (9.1 ns to 4.2); random 16-digit operands, 310 and 50.9 to 146
// and 25.8 (13.1 ns to 6.7). Set aside, with their cost on those rows:
// the first form of the path, which read 10^j and its reciprocal from
// recip10tab64 only once the digit count was known (5.6 and 8.8 ns on the
// two rows); the same constants read from the existing tables of powers
// and reciprocals by the digit count, both candidates beside the count,
// in place of one entry (5.7 and 8.1 ns); the bias added to the
// estimate's dividend as well (4 percent); a branch-free choice of the
// result's encoding form, which is the second form for one product of
// random operands in thirty (no gain on them, 10 percent on fixed ones);
// one test of the operands' validity and the mode, their conditions
// gathered in the sign bit of one word, in place of five branches on
// them, which are predicted (5 percent); and //go:nosplit on mulSlow64,
// which saves the stack check (1 percent).
//
// Addition of decimal64 values (2026-11-14). addSlow64 (add64.go) takes
// finite canonical operands at most 19 places apart in a mode that rounds
// to nearest, and the sums among them that round to 16 digits, by
// ubdAddTTE128's method in one word: the operand with the larger exponent,
// chosen by a mask, is scaled to 16 digits, the other is biased by half of
// the power of ten and divided once by the processor's division
// instruction, the zero remainder is the tie, and the sign of a
// difference and the adjustment of a tie are masks. A sum that carries
// into a 17th digit, or a difference that may have lost its leading digit,
// goes to addWide64, which forms the exact sum in two words and rounds it
// once by the reciprocal of recip.go. An operand of 16 digits skips the
// digit count, which is a branch on the kind of operand and was the
// longest chain of the sum; addLong64's swamped addend is decided in front
// of the call, in every mode; and the result's form is chosen by a mask
// (packWordSign64). Against addLong64 on the same operands, instructions
// and cycles per operation net of the loop:
//
//	                                        before        after
//	16 digits + 16 digits, 4 apart         193  21.6      96  10.9
//	the same, drawn 1 to 12 apart          182  54.8      88  13.8
//	9 digits + 9 digits, 60 apart           92   7.9      71   6.9
//
// Through the operators, which call addSlow64 directly, 16-digit operands
// 4 apart went from 7.1 to 4.8 ns, drawn ones from 18.9 to 8.4, and the
// far pair from 4.0 to 3.5; decimal128's rows did not move.
//
// # Short numerals
//
// A numeral of at most eight characters after its sign, digits and at most
// one point (money and quantity literals as they are usually written), is
// parsed whole by parse64 and UBDParse128: the bytes are loaded into one
// word, a point is found by the zero-byte test and removed by a shift, and
// the eight digits are proved and read by the same lane arithmetic the
// digit-run scanner uses (eightDigits, eightDigitsValue). The result still
// reaches the rounding routine as the general scanner's would, so no new
// encoder is involved. The path is written out in parse64 and UBDParse128
// rather than called: its pieces exceed the inliner's budget, and as a call
// it cost the strings it turns away (an exponent form of nine bytes) two
// nanoseconds. TestParseShort checks it against the general scanner alone,
// bit for bit, on every string of up to six characters over a small
// alphabet and on random longer ones. Measured 2026-11-10 (Apple M4 Max,
// interleaved, n=8): Parse/128/short 12.2 → 4.9 ns, Parse/64/short 11.5 →
// 4.6; a word and a long numeral pay a length and first-byte check, a short
// exponent form the loads and the digit test.
//
// # Digit conversion
//
// A two-word coefficient's low word, which cSplit128 fixes at exactly
// nineteen digits, is converted to text in chunks of eight digits
// (writeDigits, eightASCII): each chunk is three multiplications over lanes
// of one word instead of a chain of divisions, the chunks convert
// independently, and the high word converts beside them. The same
// conversion for every word was measured and kept out (2026-11-10, Apple M4
// Max, interleaved, n=8): on its own the chunked writer is faster from
// about sixteen digits (16 digits 9.3 → 6.4 ns, 19 digits 11.6 → 7.8) and
// no faster below eight, but end to end it cost Append/64/mixed 24% and
// Append128Word/small 36%, because the three multiplications are paid
// whatever the length and the branch on the length is mispredicted on mixed
// operands. Restricted to the fixed-length low word there is no such
// branch: Append/128/mixed 16.9 → 15.1 ns, UnpackDigits/128/mixed 10.3 →
// 9.1, Append128Word/large 16.9 → 13.4, and the decimal64 rows unchanged.
// Replacing the layout's small appends with fixed-size copies was measured
// in the same pass and did not pay either.
//
// The short values, a decimal128 coefficient below 10^8 at an exponent
// from -4 to 0 and a magnitude below 10^6, where the canonical form turns
// exponential (money and most quantities), have their own conversion,
// PutShort128, and it is the chunk of eight after all, without the branch
// that sank it above. The eight digits stay in a register; the leading
// zeros the value does not show are dropped by a shift, the point is
// opened by another, and the result is stored in overlapping words, three
// of four bytes for a length from four to nine and three single bytes for
// a shorter one, both always stored, with the words of a short result
// sent to a scratch buffer by a selected address. Nothing in it is a
// branch on the value. Two findings shaped it (Apple M4 Max, 2026-11-10).
//
// First, a pool of operands that repeats, as every benchmark here has,
// trains the branch predictor on the operands themselves: a pool of 4096
// mixed lengths runs the digit-at-a-time writer's exit branch as if it
// were predictable. Drawn in an order the predictor cannot learn, that
// writer and its copies took 12.5 to 16.7 ns on mixed short values against
// 7.0 on values of one length, and the branch-free form 6.5 to 6.9 on
// every mix (all include about 1.4 ns of the generator that draws the
// order). The rows of a repeating pool therefore understate what a
// data-dependent branch costs on real input, here by a factor of two. The
// row Append/128/shuffled draws its operands that way. The same routine with
// branches (on the point, on the nine-byte result, between the two shapes
// of store) is the faster on values of one shape, 3.8 ns against 5.2 on a
// walked pool, and the slower on mixed ones, up to 9.4 against 6.9 drawn:
// the branch-free form was kept because its time does not depend on the
// data.
//
// Second, the number of digits must not be read from the converted word,
// although the zero bytes of the word give it for nothing. Every store
// address depends on the count, and a count that waits for the
// multiplications of the conversion holds every address back with it:
// measured on a walked pool, the routine took 6.6 to 7.0 ns with the
// count from the word and 5.2 to 5.6 with the count from the coefficient
// through the digit-count table, on which the addresses resolve while the
// digits are still being multiplied (with branches, 4.8 to 5.7 against 3.6
// to 4.3).
//
// Through strconv, the canonical form of a money value fell from 7.4 ns
// appended and 14.5 as a new string (the numbers are in the commit that
// added the path); a test for the short encodings is one rotation and two
// comparisons (IsShort128), the second against a bound loaded from a table
// of five by the exponent the first has checked, which keeps the values of
// 10^6 and more, written in exponential notation, out (2026-11-15).
//
// The long values, every finite canonical decimal128 with a coefficient
// of nine digits or more, have PutLong128, which writes Go's canonical
// form in place as PutShort128 does: a sign, the digits with their point,
// and an exponent. Its coefficient is cut into lanes of eight digits, two
// for a coefficient of sixteen digits or fewer and five for a longer one,
// the lanes are converted side by side and kept in a buffer of forty
// characters, and the form is stored as whole words: the digits before
// the point from the left, those after it from the right, a word that
// would cross an end of its part sent to a scratch buffer by a selected
// address, and the final eight bytes last. It takes three branches on the
// value, on the width of the coefficient, on the notation and on an
// exponent of two digits, which operands of one kind take one way. Append64 formats a coefficient of
// nine digits or more as the decimal128 of the same value. The counts
// below are instructions retired and cycles for one call through
// strconv's canonical form on an Apple M4 Max (2026-11-11), which a
// loaded machine does not move:
//
//	                                    before        after
//	34 digits, exponential           665 i  80 c   393 i  47 c
//	34 digits, 18 before the point   592 i  73 c   408 i  52 c
//	11 digits, exponential           411 i  48 c   274 i  30 c
//	16 digits, two decimals          419 i  48 c   284 i  30 c
//	11 digits, two decimals          359 i  39 c   284 i  30 c
//	12 digits, an integer            309 i  34 c   284 i  30 c
//	15 digits after "0.000"          397 i  51 c   280 i  30 c
//	money (PutShort128)              185 i  23.5 c 193 i  21 c
//
// Three findings shaped it. First, the conversion of a lane is by a
// table of digits, at first of pairs (eightPairs), not by eightASCII. eightASCII is
// three multiplications one after another, each waiting for the last, and
// with five lanes behind a division the chain was long enough that one
// call could not overlap the next: the 34-digit form took 68 cycles at 6.2
// instructions a cycle with eightASCII and 52 at 8.0 with the table, for
// the same number of instructions. eightPairs cuts the four pairs out of
// the lane side by side, one multiplication deep, and reads each pair's two
// characters from a table of 100 entries. The same change to PutShort128
// took a money value from 23.5 cycles to 21 for eight more
// instructions. Second, the digit-at-a-time writer was the whole cost of
// the old path: fifteen digits of a high word are fifteen dependent
// divisions. Third, the form is written where it goes or not at all: an
// earlier version asked for 72 bytes, so that an index of six bits proved
// a word store, and otherwise wrote into a buffer of its own and copied.
// The copy reads what the overlapping stores have just written, and an
// 11-digit amount took 44 cycles that way against 30 in place, more than
// the 39 of the path it replaced. The form is laid out after its sign in
// 41 bytes, in which an index of five bits is the proof, so that
// MaxLen128 bytes of capacity are enough: fmt's buffer of 68 and a
// caller's of 64 take the path in place.
//
// The lanes are converted by a table of four digits an entry, quadTab
// (2026-11-12): one quotient and two loads for eight digits, where the
// table of pairs took three quotients and four loads. The table is 40 KB
// where the pairs were 200 bytes, and was first set aside on that ground
// with an estimate of 15 percent of the conversion; measured, it is more.
// Instructions and cycles through strconv, pairs and then fours: 34 digits
// 393 and 47.6 to 344 and 37.2; 34 digits drawn at random, so that the
// entries read have no pattern, 411 and 57.5 to 363 and 43.8; an 11-digit
// amount 284 and 30.0 to 259 and 26.5; a money amount 193 and 20.9 to 181
// and 19.4. The application benchmarks, where formatting shares the cache
// with the rest of a program, read 0.3 to 3 percent lower for the built-in
// type with the table and within 1.3 percent either way for the library
// measured beside it as a control. On amd64, where the first level of
// cache is smaller than the table, both forms on one runner in interleaved
// rounds (Intel Xeon 8573C): 34 digits 29.4 to 23.4 ns, an 11-digit amount
// 17.7 to 14.7, short values 15.5 to 14.2 and in no pattern 17.1 to 15.5,
// no row up.
//
// The table is not a literal (2026-12-04). As one it was 40,000 bytes of
// every program that imports fmt, which reaches the decimal formatters
// whether or not the program uses decimals. It is zero-valued, which takes
// no space in the binary, and the first call that reads an entry still
// zero fills it from the table of pairs (fillQuads, about 10,000 short
// steps, once). Each read tests the AND of its two entries, which no
// written pair makes zero, and a caller takes fillQuads on zero. The test
// is in eightQuads's callers, since a call inside eightQuads would take it
// past the inlining budget, and putLong128 makes it once for all its
// reads. FixedForm128, the fixed form below one at 8 to 13 places, no
// longer inlines for it. Against the table as a literal (Apple M4 Max, ten
// interleaved rounds), a hello world that imports fmt is 32,944 bytes
// smaller, the formatting rows are 3.1% slower on the geometric mean
// (1.3 to 3.9% each, 9% on shuffled 34-digit values) and FixedForm128 34%
// (1.70 to 2.28 ns). With the table filled at startup and no tests the
// rows were unchanged, so the cost is the tests.
//
// # Examined and left
//
// What a last survey of every row found that was not changed, with the
// measurement that decided it (Apple M4 Max, 2026-11-11).
//
// The comparison of two values keeps one branch, on whether their
// exponents are within 19 of each other, which halves its products for
// values of one kind ("Operands without a pattern" lists what is
// computed); everything on their digits is still arithmetic.
//
// Formatting a money amount: 193 instructions and 21 cycles through
// strconv, of which 47 are strconv's dispatch and 126 the conversion and
// the layout with its point. Intel's library takes about a cycle less
// and writes the coefficient and exponent with no point to place.
// Splitting strconv's dispatch so that the short form skips the frame of
// the long ones saved one instruction of the 193 and cost the long forms
// 13.
//
// Formatting 34 digits: decQuad's encoding holds the digits, three to
// each ten bits, and a binary coefficient has to be divided. The table of
// four digits an entry ("Digit conversion") took the row from 12.9 ns to
// about 10 against decQuad's 6.
//
// Sums of 34-digit values at one exponent or one apart, a sixth slower
// than before "Straight paths": three branch-free formulations, the last
// computing the carried sum beside the plain one, each cost the other
// sums more than they gained here.
//
// The compiler's front for decimal64 sums and differences of one exponent
// (cmd/compile/internal/ssagen/bid64.go) tests the sum of one sign and then
// the difference of two, each with a branch. Written instead without a
// branch on the signs, the two coefficients made signed integers and added
// in one word under one test, it took random money amounts of random signs
// from 5.7 to 2.6 ns, but amounts of one sign drawn at random from 1.7 to
// 2.6 and the fixed money pair from 0.55 to 1.6 (Apple M4 Max, 2026-11-14,
// the side-by-side harness, six interleaved rounds): the branches cost
// only when the signs alternate unpredictably, and sums of one sign, as in
// a running total, are the commoner case. decimal128's front branches the
// same way.
//
// Addition of decimal64 values, three alternatives to addSlow64's path
// (Apple M4 Max, 2026-11-14, ns through the kernel entry). The exact sum
// in two words rounded once by the reciprocal, as the whole path and not
// only for carries and cancellations, took 7.0 for 16-digit operands 4
// apart and 13.4 drawn, against 4.1 and 10.0 for dividing the shifted
// operand alone in one word at the same stage of the work: it waits for
// the sum, a digit count of two words and a division of two. The exact
// reciprocal of a power of ten for a dividend below 2^56, one high
// multiply and a shift with no correction, in place of the division
// instruction measured the same, 3.69 against 3.66 and 6.97 against 6.90
// drawn, and would have been a new table. Decoding each operand's form
// without a branch (wordParts64) saved operands of mixed forms 6.90 to
// 6.65 and cost operands of one form 3.66 to 4.64, and the far pair 2.37
// to 3.30. The form is what is left on operands drawn at random: 6.9 ns,
// against 5.4 when every coefficient is below 2^53.
//
// A decimal64 division was 297 instructions and 33 cycles, of which the
// software division of two words by one was 28 percent and the general
// routine around it the rest, and had no entry of its own, decimal64 not
// being this work's subject. It has one since (the end of "Division"). Two
// of its forms were measured and not kept (2026-11-14, cycles per
// operation through the kernel's loop, the fixed inexact pair and operands
// drawn as the operator harness draws them): decoding the second form by
// masks instead of a branch took 16-digit operands, about one pair in five
// of which has an operand of that form, from 35.4 to 31.6, and cost money
// amounts 2 (31.1 to 33.1) and the fixed pair 4 (19.7 to 24.0); and the
// first form of the entry, which found the digit counts and the leading
// ratio as ubdDivTTE128 does, scaled the dividend to two words and divided it
// half a word at a time below a divisor of 2^32 and by the estimate above,
// took 42.1 cycles on money amounts, 41.2 on 16-digit operands and 28.9 on
// the fixed pair, against 24.8, 34.0 and 18.2 now.
//
// A word quantized to a quantum twenty or more places finer, which scales
// it by a power of two words: 113 instructions through math/decimal, 3.3
// ns against 3.0 for Intel's library. The compiler's inline scaling stops
// at the powers of one word, and beyond them the kernel is called.
//
// The conversion from binary floating point. Its exact path, which the
// interval argument of fromfloat_fast.go hands about one float64 in 300
// of large exponent, does not show in a profile of floats drawn at
// random. What does is the three-way branch of shr192 on the size of the
// shift, a quarter of the conversion of floats around 10^100; selecting
// its words by masks took those from 82 cycles to 72 and cost floats of
// ordinary size 3 to 4 percent and the fixed rows 8 to 18, in 25 to 40
// more instructions, and was not kept. The rows Float64To/128 read a
// tenth higher in the baseline of 2026-11-11 than in the one before it
// with the same instructions executed (367 for the typical value): their
// compiled code is identical but for the addresses of the tables, the
// same conversions in another binary take the same cycles under both
// trees to within 2 percent (62.5 and 63.2 for amounts, 64.6 and 65.9
// below one), and in a later build of this package the row for the
// largest value was back where it had been. It is placement.
//
// # No assembly
//
// The package is pure Go, and was measured against assembly before staying
// so (darwin/arm64, Apple M4 Max, 2026-11-10). On arm64 the compiler emits
// u128Mul as the 8 MUL and UMULH a 128×128-bit product needs and 8 additions
// and moves where hand-written code needs 6, with no spills; the reciprocal
// division divPow10Recip128 builds a frame only for its bounds panic. A
// hand-written u128Mul (ABI0, so its arguments pass on the stack, and never
// inlined) measured 5.07 ns a product against 3.79 for the inlined Go, and
// the high half of the product, the 256-bit reciprocal step of u256DivPow10,
// 4.71 against 3.50 in throughput and 5.38 against 2.10 when each step
// feeds the next: the call costs more than the two instructions it saves,
// and no kernel row can gain the 10% that would justify it. On amd64 the
// compiler emits MULQ and the moves its fixed registers need (37
// instructions for u128Mul); built with GOAMD64=v3 it emits MULX, and
// u128Mul takes 24 and divPow10Recip128 83 instead of 100, with no
// assembly.
//
// # Dependencies
//
// The files that cmd/dist compiles for the compiler bootstrap import only
// math/bits. Conversion from decimal to binary floating point lives in
// float.go, which is excluded from the bootstrap build, because it shares
// internal/strconv's exact machinery, which the minimum bootstrap toolchain
// does not provide, and because the compiler never needs it: constants are
// exact and are encoded through [Round64] and [Round128]. Conversion from
// binary to decimal (fromfloat.go and fromfloat64.go) needs only
// math/bits and is compiled everywhere.
package bid
