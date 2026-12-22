// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssagen

import (
	"fmt"
	"internal/goexperiment"
	"internal/testenv"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cmd/compile/internal/base"
	"cmd/internal/obj"
	"cmd/internal/sys"
)

// TestPow10tab64 checks that the fast paths' power table is internal/bid's,
// by its linker name, and that the compiler declares no table of its own.
// internal/bid's tests check the table's contents.
func TestPow10tab64(t *testing.T) {
	oldContext, oldArch, oldTable := base.Ctxt, Arch.LinkArch, pow10tab64
	defer func() {
		base.Ctxt, Arch.LinkArch, pow10tab64 = oldContext, oldArch, oldTable
	}()
	for _, arch := range []*sys.Arch{sys.ArchARM64, sys.ArchAMD64, sys.ArchS390X} {
		Arch.LinkArch = &obj.LinkArch{Arch: arch}
		base.Ctxt = obj.Linknew(Arch.LinkArch)
		initPow10tab64()
		if pow10tab64.Name != "internal/bid.pow10tab64" {
			t.Errorf("%s: table is %s, want internal/bid.pow10tab64", arch.Name, pow10tab64.Name)
		}
		if len(base.Ctxt.Data) != 0 {
			t.Errorf("%s: the compiler declared %d data symbols, want 0", arch.Name, len(base.Ctxt.Data))
		}
	}
}

func TestDecimalParallelPowerTables(t *testing.T) {
	if !goexperiment.Decimal || runtime.GOARCH != "arm64" && runtime.GOARCH != "amd64" && runtime.GOARCH != "s390x" {
		t.Skip("requires decimal integer lowering on arm64, amd64 or s390x")
	}
	testenv.MustHaveGoBuild(t)
	var source strings.Builder
	source.WriteString("package p\n")
	// Many equal-sized functions cause workers to reach first table use
	// together. The compiler once declared its own tables there, and the
	// first declarations raced.
	for i := 0; i < 128; i++ {
		fmt.Fprintf(&source, "func f%d(a,b decimal128) decimal128 { if a < b { return a+b }; return a-b }\n", i)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "powers.go")
	if err := os.WriteFile(file, []byte(source.String()), 0600); err != nil {
		t.Fatal(err)
	}
	// Each direct compiler invocation bypasses the build cache. Repeat to expose
	// scheduling-sensitive first uses.
	for i := 0; i < 32; i++ {
		cmd := testenv.Command(t, testenv.GoToolPath(t), "tool", "compile", "-c=64", "-p", "p", "-o", filepath.Join(dir, "powers.o"), file)
		cmd.Env = append(cmd.Environ(), "GOEXPERIMENT=decimal")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("attempt %d: %v\n%s", i+1, err, out)
		}
	}
}
