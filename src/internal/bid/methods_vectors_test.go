// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.decimal

package bid_test

import (
	"fmt"
	"internal/bid"
	"maps"
	dec "math/decimal"
	"slices"
	"strings"
)

// methodsImpl runs the operations that take a rounding direction through
// math/decimal's RoundingDirection methods, the way a program does: each
// operand read with BID64frombits or BID128frombits, the operation done by
// rd.Add, rd.Sub, rd.Mul, rd.Quo, rd.FMA, rd.Quantize, rd.QuoQuantize,
// rd.Sqrt, rd.ToIntegral, one of the conversions from binary floating point
// (rd.Decimal64FromFloat64 and its relatives) or, for a decimal64 result,
// rd.Decimal64FromDecimal128, rd.Decimal64FromInt64 or rd.Decimal64FromUint64,
// and the result written with BID64bits or BID128bits, in every rounding
// direction a vector names. -bid.vectors=methods runs the published
// vectors against it.
//
// Each operation is done twice: with the direction a constant receiver, as
// a program usually writes it (RoundTowardPositive.Quantize(x, y), which
// the compiler can lower for that direction), and with the direction a
// variable. The two must agree; a difference stops the run. Every other
// operation is the ubd target's.
//
// Quantize is lowered inline at the decimalinline setting the test was
// built at, so the run names the setting, as the operators target does.
type methodsImpl struct{ ubdKernel }

func init() {
	vecTargets["methods"] = methodsImpl{}
}

// describe names the decimalinline setting the methods were compiled at.
func (methodsImpl) describe() (string, error) {
	s, err := operatorsImpl{}.describe()
	return strings.Replace(s, "operators", "RoundingDirection methods", 1), err
}

// methodsDirection is the math/decimal direction of the kernel's m.
func methodsDirection(m bid.RoundingDirection) dec.RoundingDirection {
	switch m {
	case bid.RoundTiesToEven:
		return dec.RoundTiesToEven
	case bid.RoundTiesToAway:
		return dec.RoundTiesToAway
	case bid.RoundTowardZero:
		return dec.RoundTowardZero
	case bid.RoundAwayFromZero:
		return dec.RoundAwayFromZero
	case bid.RoundTowardNegative:
		return dec.RoundTowardNegative
	case bid.RoundTowardPositive:
		return dec.RoundTowardPositive
	case bid.Round05Up:
		return dec.Round05Up
	}
	panic(fmt.Sprintf("methods: no math/decimal direction for %v", m))
}

// methodsCheck returns the result with a constant receiver, c, after
// checking that the variable receiver gave the same bits, v.
func methodsCheck(op string, m bid.RoundingDirection, c, v bits) bits {
	if methodsTally[op] == nil {
		methodsTally[op] = map[bid.RoundingDirection]int{}
	}
	methodsTally[op][m]++
	if c != v {
		panic(fmt.Sprintf("methods: %s with a constant receiver gives %#x, with a variable one %#x", op, c, v))
	}
	return c
}

// The operations with a constant receiver, one call per direction.

func constUnary[D dec.Decimal](m bid.RoundingDirection, x D, op string) D {
	switch m {
	case bid.RoundTiesToEven:
		return methodsUnaryOp(dec.RoundTiesToEven, x, op)
	case bid.RoundTiesToAway:
		return methodsUnaryOp(dec.RoundTiesToAway, x, op)
	case bid.RoundTowardZero:
		return methodsUnaryOp(dec.RoundTowardZero, x, op)
	case bid.RoundAwayFromZero:
		return methodsUnaryOp(dec.RoundAwayFromZero, x, op)
	case bid.RoundTowardNegative:
		return methodsUnaryOp(dec.RoundTowardNegative, x, op)
	case bid.RoundTowardPositive:
		return methodsUnaryOp(dec.RoundTowardPositive, x, op)
	case bid.Round05Up:
		return methodsUnaryOp(dec.Round05Up, x, op)
	}
	panic(fmt.Sprintf("methods: no math/decimal direction for %v", m))
}

// methodsUnaryOp is inlined into each case of constUnary, so its receiver is
// a constant there.
func methodsUnaryOp[D dec.Decimal](rd dec.RoundingDirection, x D, op string) D {
	switch op {
	case "sqrt":
		return rd.Sqrt(x)
	case "toIntegral":
		return rd.ToIntegral(x)
	}
	panic("methods: unknown operation " + op)
}

func constBinary[D dec.Decimal](m bid.RoundingDirection, x, y D, op string) D {
	switch m {
	case bid.RoundTiesToEven:
		return methodsBinaryOp(dec.RoundTiesToEven, x, y, op)
	case bid.RoundTiesToAway:
		return methodsBinaryOp(dec.RoundTiesToAway, x, y, op)
	case bid.RoundTowardZero:
		return methodsBinaryOp(dec.RoundTowardZero, x, y, op)
	case bid.RoundAwayFromZero:
		return methodsBinaryOp(dec.RoundAwayFromZero, x, y, op)
	case bid.RoundTowardNegative:
		return methodsBinaryOp(dec.RoundTowardNegative, x, y, op)
	case bid.RoundTowardPositive:
		return methodsBinaryOp(dec.RoundTowardPositive, x, y, op)
	case bid.Round05Up:
		return methodsBinaryOp(dec.Round05Up, x, y, op)
	}
	panic(fmt.Sprintf("methods: no math/decimal direction for %v", m))
}

// methodsBinaryOp is inlined into each case of constBinary, so its receiver is a
// constant there.
func methodsBinaryOp[D dec.Decimal](rd dec.RoundingDirection, x, y D, op string) D {
	switch op {
	case "add":
		return rd.Add(x, y)
	case "sub":
		return rd.Sub(x, y)
	case "mul":
		return rd.Mul(x, y)
	case "quo":
		return rd.Quo(x, y)
	case "quantize":
		return rd.Quantize(x, y)
	}
	panic("methods: unknown operation " + op)
}

func constTernary[D dec.Decimal](m bid.RoundingDirection, x, y, z D, op string) D {
	switch m {
	case bid.RoundTiesToEven:
		return methodsTernaryOp(dec.RoundTiesToEven, x, y, z, op)
	case bid.RoundTiesToAway:
		return methodsTernaryOp(dec.RoundTiesToAway, x, y, z, op)
	case bid.RoundTowardZero:
		return methodsTernaryOp(dec.RoundTowardZero, x, y, z, op)
	case bid.RoundAwayFromZero:
		return methodsTernaryOp(dec.RoundAwayFromZero, x, y, z, op)
	case bid.RoundTowardNegative:
		return methodsTernaryOp(dec.RoundTowardNegative, x, y, z, op)
	case bid.RoundTowardPositive:
		return methodsTernaryOp(dec.RoundTowardPositive, x, y, z, op)
	case bid.Round05Up:
		return methodsTernaryOp(dec.Round05Up, x, y, z, op)
	}
	panic(fmt.Sprintf("methods: no math/decimal direction for %v", m))
}

func methodsTernaryOp[D dec.Decimal](rd dec.RoundingDirection, x, y, z D, op string) D {
	switch op {
	case "fma":
		return rd.FMA(x, y, z)
	case "quoQuantize":
		return rd.QuoQuantize(x, y, z)
	}
	panic("methods: unknown operation " + op)
}

// The operations with a variable receiver. They are not inlined, so the
// direction is not a constant in them.

//go:noinline
func varUnary64(rd dec.RoundingDirection, x decimal64, op string) decimal64 {
	return methodsUnaryOp(rd, x, op)
}

//go:noinline
func varUnary128(rd dec.RoundingDirection, x decimal128, op string) decimal128 {
	return methodsUnaryOp(rd, x, op)
}

//go:noinline
func varBinary64(rd dec.RoundingDirection, x, y decimal64, op string) decimal64 {
	return methodsBinaryOp(rd, x, y, op)
}

//go:noinline
func varBinary128(rd dec.RoundingDirection, x, y decimal128, op string) decimal128 {
	return methodsBinaryOp(rd, x, y, op)
}

//go:noinline
func varTernary64(rd dec.RoundingDirection, x, y, z decimal64, op string) decimal64 {
	return methodsTernaryOp(rd, x, y, z, op)
}

//go:noinline
func varTernary128(rd dec.RoundingDirection, x, y, z decimal128, op string) decimal128 {
	return methodsTernaryOp(rd, x, y, z, op)
}

func methodsUnary(f *format, x bits, m bid.RoundingDirection, op string) bits {
	rd := methodsDirection(m)
	if w64(f) {
		a := opIn64(x)
		return methodsCheck(op, m, opOut64(constUnary(m, a, op)), opOut64(varUnary64(rd, a, op)))
	}
	a := opIn128(x)
	return methodsCheck(op, m, opOut128(constUnary(m, a, op)), opOut128(varUnary128(rd, a, op)))
}

func methodsBinary(f *format, x, y bits, m bid.RoundingDirection, op string) bits {
	rd := methodsDirection(m)
	if w64(f) {
		a, b := opIn64(x), opIn64(y)
		return methodsCheck(op, m, opOut64(constBinary(m, a, b, op)), opOut64(varBinary64(rd, a, b, op)))
	}
	a, b := opIn128(x), opIn128(y)
	return methodsCheck(op, m, opOut128(constBinary(m, a, b, op)), opOut128(varBinary128(rd, a, b, op)))
}

func methodsTernary(f *format, x, y, z bits, m bid.RoundingDirection, op string) bits {
	rd := methodsDirection(m)
	if w64(f) {
		a, b, c := opIn64(x), opIn64(y), opIn64(z)
		return methodsCheck(op, m, opOut64(constTernary(m, a, b, c, op)), opOut64(varTernary64(rd, a, b, c, op)))
	}
	a, b, c := opIn128(x), opIn128(y), opIn128(z)
	return methodsCheck(op, m, opOut128(constTernary(m, a, b, c, op)), opOut128(varTernary128(rd, a, b, c, op)))
}

func (methodsImpl) add(f *format, x, y bits, m bid.RoundingDirection) bits {
	return methodsBinary(f, x, y, m, "add")
}
func (methodsImpl) sub(f *format, x, y bits, m bid.RoundingDirection) bits {
	return methodsBinary(f, x, y, m, "sub")
}
func (methodsImpl) mul(f *format, x, y bits, m bid.RoundingDirection) bits {
	return methodsBinary(f, x, y, m, "mul")
}
func (methodsImpl) div(f *format, x, y bits, m bid.RoundingDirection) bits {
	return methodsBinary(f, x, y, m, "quo")
}
func (methodsImpl) quantize(f *format, x, y bits, m bid.RoundingDirection) bits {
	return methodsBinary(f, x, y, m, "quantize")
}
func (methodsImpl) sqrt(f *format, x bits, m bid.RoundingDirection) bits {
	return methodsUnary(f, x, m, "sqrt")
}

// The conversions to decimal64. A decimal128 destination is exact and has
// no method; it is the ubd target's.

func constConvert[T any](m bid.RoundingDirection, x T, op func(dec.RoundingDirection, T) decimal64) decimal64 {
	switch m {
	case bid.RoundTiesToEven:
		return op(dec.RoundTiesToEven, x)
	case bid.RoundTiesToAway:
		return op(dec.RoundTiesToAway, x)
	case bid.RoundTowardZero:
		return op(dec.RoundTowardZero, x)
	case bid.RoundAwayFromZero:
		return op(dec.RoundAwayFromZero, x)
	case bid.RoundTowardNegative:
		return op(dec.RoundTowardNegative, x)
	case bid.RoundTowardPositive:
		return op(dec.RoundTowardPositive, x)
	case bid.Round05Up:
		return op(dec.Round05Up, x)
	}
	panic(fmt.Sprintf("methods: no math/decimal direction for %v", m))
}

func narrowOp(rd dec.RoundingDirection, x decimal128) decimal64 { return rd.Decimal64FromDecimal128(x) }
func int64Op(rd dec.RoundingDirection, n int64) decimal64       { return rd.Decimal64FromInt64(n) }
func uint64Op(rd dec.RoundingDirection, n uint64) decimal64     { return rd.Decimal64FromUint64(n) }

//go:noinline
func varNarrow(rd dec.RoundingDirection, x decimal128) decimal64 { return narrowOp(rd, x) }

//go:noinline
func varInt64(rd dec.RoundingDirection, n int64) decimal64 { return int64Op(rd, n) }

//go:noinline
func varUint64(rd dec.RoundingDirection, n uint64) decimal64 { return uint64Op(rd, n) }

func (methodsImpl) narrow(x bits, m bid.RoundingDirection) bits {
	a := opIn128(x)
	return methodsCheck("decimal64FromDecimal128", m, opOut64(constConvert(m, a, narrowOp)), opOut64(varNarrow(methodsDirection(m), a)))
}
func (k methodsImpl) int64To(f *format, n int64, m bid.RoundingDirection) bits {
	if !w64(f) {
		return k.ubdKernel.int64To(f, n, m)
	}
	return methodsCheck("decimal64FromInt64", m, opOut64(constConvert(m, n, int64Op)), opOut64(varInt64(methodsDirection(m), n)))
}
func (k methodsImpl) uint64To(f *format, n uint64, m bid.RoundingDirection) bits {
	if !w64(f) {
		return k.ubdKernel.uint64To(f, n, m)
	}
	return methodsCheck("decimal64FromUint64", m, opOut64(constConvert(m, n, uint64Op)), opOut64(varUint64(methodsDirection(m), n)))
}

// The conversions from binary floating point, to either width.

func constConvert128[T any](m bid.RoundingDirection, x T, op func(dec.RoundingDirection, T) decimal128) decimal128 {
	switch m {
	case bid.RoundTiesToEven:
		return op(dec.RoundTiesToEven, x)
	case bid.RoundTiesToAway:
		return op(dec.RoundTiesToAway, x)
	case bid.RoundTowardZero:
		return op(dec.RoundTowardZero, x)
	case bid.RoundAwayFromZero:
		return op(dec.RoundAwayFromZero, x)
	case bid.RoundTowardNegative:
		return op(dec.RoundTowardNegative, x)
	case bid.RoundTowardPositive:
		return op(dec.RoundTowardPositive, x)
	case bid.Round05Up:
		return op(dec.Round05Up, x)
	}
	panic(fmt.Sprintf("methods: no math/decimal direction for %v", m))
}

func f64To64Op(rd dec.RoundingDirection, f float64) decimal64   { return rd.Decimal64FromFloat64(f) }
func f32To64Op(rd dec.RoundingDirection, f float32) decimal64   { return rd.Decimal64FromFloat32(f) }
func f64To128Op(rd dec.RoundingDirection, f float64) decimal128 { return rd.Decimal128FromFloat64(f) }
func f32To128Op(rd dec.RoundingDirection, f float32) decimal128 { return rd.Decimal128FromFloat32(f) }

//go:noinline
func varFloat64To64(rd dec.RoundingDirection, f float64) decimal64 { return f64To64Op(rd, f) }

//go:noinline
func varFloat32To64(rd dec.RoundingDirection, f float32) decimal64 { return f32To64Op(rd, f) }

//go:noinline
func varFloat64To128(rd dec.RoundingDirection, f float64) decimal128 { return f64To128Op(rd, f) }

//go:noinline
func varFloat32To128(rd dec.RoundingDirection, f float32) decimal128 { return f32To128Op(rd, f) }

func (methodsImpl) float64To(f *format, x float64, m bid.RoundingDirection) bits {
	rd := methodsDirection(m)
	if w64(f) {
		return methodsCheck("decimal64FromFloat64", m, opOut64(constConvert(m, x, f64To64Op)), opOut64(varFloat64To64(rd, x)))
	}
	return methodsCheck("decimal128FromFloat64", m, opOut128(constConvert128(m, x, f64To128Op)), opOut128(varFloat64To128(rd, x)))
}
func (methodsImpl) float32To(f *format, x float32, m bid.RoundingDirection) bits {
	rd := methodsDirection(m)
	if w64(f) {
		return methodsCheck("decimal64FromFloat32", m, opOut64(constConvert(m, x, f32To64Op)), opOut64(varFloat32To64(rd, x)))
	}
	return methodsCheck("decimal128FromFloat32", m, opOut128(constConvert128(m, x, f32To128Op)), opOut128(varFloat32To128(rd, x)))
}
func (methodsImpl) roundToIntegral(f *format, x bits, m bid.RoundingDirection) bits {
	return methodsUnary(f, x, m, "toIntegral")
}
func (methodsImpl) fma(f *format, x, y, z bits, m bid.RoundingDirection) bits {
	return methodsTernary(f, x, y, z, m, "fma")
}
func (methodsImpl) quoQuantize(f *format, x, y, q bits, m bid.RoundingDirection) bits {
	return methodsTernary(f, x, y, q, m, "quoQuantize")
}

// methodsTally counts the calls of each method in each rounding direction,
// each pair of a constant and a variable receiver counted once.
var methodsTally = map[string]map[bid.RoundingDirection]int{}

// methodsOps are the methods in the order report lists them.
var methodsOps = []string{"add", "sub", "mul", "quo", "fma", "sqrt", "toIntegral", "decimal64FromDecimal128", "decimal64FromInt64", "decimal64FromUint64", "decimal64FromFloat64", "decimal64FromFloat32", "decimal128FromFloat64", "decimal128FromFloat32", "quantize", "quoQuantize"}

// report gives the calls of each method in each rounding direction.
func (methodsImpl) report() string {
	dirs := []bid.RoundingDirection{bid.RoundTiesToEven, bid.RoundTiesToAway, bid.RoundTowardZero, bid.RoundAwayFromZero, bid.RoundTowardNegative, bid.RoundTowardPositive, bid.Round05Up}
	var sb strings.Builder
	sb.WriteString("method calls by rounding direction (constant and variable receiver):\n")
	fmt.Fprintf(&sb, "    %-12s", "")
	for _, m := range dirs {
		fmt.Fprintf(&sb, " %21s", methodsDirection(m))
	}
	for _, op := range methodsOps {
		fmt.Fprintf(&sb, "\n    %-12s", op)
		for _, m := range dirs {
			fmt.Fprintf(&sb, " %21d", methodsTally[op][m])
		}
	}
	if extra := slices.DeleteFunc(slices.Sorted(maps.Keys(methodsTally)), func(op string) bool { return slices.Contains(methodsOps, op) }); len(extra) != 0 {
		fmt.Fprintf(&sb, "\n    also %v", extra)
	}
	return sb.String()
}
