// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build compiler_bootstrap

package constant

// WithQuantum is decimalWithQuantum for the bootstrap toolchain, which
// cannot reach it by linkname.
func WithQuantum(x Value, exp int) Value { return decimalWithQuantum(x, exp) }
