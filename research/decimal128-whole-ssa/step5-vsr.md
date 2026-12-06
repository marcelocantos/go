# decimal128 in one VSX register on ppc64le: design note (step 5)

Step 5 of the decimal128-whole-ssa plan, optional: keep a decimal128 whole,
in one 128-bit VSX register, from ssagen through register allocation on
ppc64le, instead of splitting it into two 64-bit words before the back end.
This is option 2 of the recorded FPR recommendations (punch list item 11).
No code yet; this note is the design, written at 6f81bd9161 plus the
constant-branch change. Design comes first here; performance is the reason
to do it at all, but not the reason to choose one design over another.

## 1. Where things stand

A decimal128 on ppc64le today:

- **In ssagen and the generic passes** it is one SSA value. The decimal
  expand pass (`ssacompile/decimalexpand*.go`) lowers the generic ops
  (`Add128D`, `Eq128D`, `Cvt…128D`, …) to whole-value DPD ops
  (`DPDAdd128`, `DPDEq128`, …) between `DPDNative128` and `DPDMemory128`,
  the XOR of the high word with the encoding of 0E+0
  (`bid.DPDZero128Hi`), which `generic.rules` cancels between two DPD ops.
- **In softdecimal** (`ssacompile/softdecimal.go`, `splitDPD128`) each
  whole-value DPD op becomes its word form (`DPDAdd128W`, …) on the
  (hi, lo) words, and `DPDNative128`/`DPDMemory128` become an `Xor64` of
  the high word. `decompose builtin` then splits every remaining decimal128
  value (phis, loads, stores, `Decimal128Make`) into two `uint64`s.
- **In the back end** (`ssa/_gen/PPC64Ops.go`, `dfp128*` register infos)
  each word op takes its operands in fixed FPRs, F0:F1 and F2:F3 (the
  item 9 option 2 design), and returns (hi, lo) as two `Float64`s in F0:F1.
  Words that live in GPRs move with `MTVSRD`/`MFVSRD`; the XPD↔DPD XOR of a
  word already in an FPR is one `XXLXOR` with a mask rematerialized from
  rodata (`PPC64.rules:371–372`).
- **At calls** ABIInternal passes a decimal128 in an even/odd FPR pair,
  F2:F3 to F10:F11, as its memory-form bits (item 10, `types.DecimalInFPRs`,
  `abi/abiutils.go:157`).

So between two DFP instructions a value is two independent 64-bit values
that the allocator may put anywhere, and each instruction gathers its pair
back into F0–F3. The codegen test shows the cost: the moves around each
instruction, and, with pressure, a pair spilled as two words (`ToUint64From128`
spills F0:F1 since d01094142c).

## 2. The proposal

A decimal128 on ppc64le is one value in one VSX register from ssagen to
the end, as a `Vec128` is today:

- **Register class.** Allocated to V0–V31 (VS32–VS63). These alias no FPR,
  so a live decimal128 never competes with the F0–F3 the DFP instructions
  fix, nor with float64 values. The allocator's one-value-one-register
  model holds: no pairs, no aliasing (the reason option 1 is weeks of
  regalloc work).
- **Lane order.** The register holds the 16 bytes as memory holds them, so
  loads and stores are one instruction each and need no permute. Which
  doubleword is the high word then follows from the load instruction and the
  endianness (§4, to be verified), and the split below is written for it.
- **DFP instructions.** Each lowered DFP op takes and returns whole
  decimal128 values in V registers. Its code generation splits each
  operand into the fixed even/odd FPR pair (high word in the even FPR, as
  DFP Extended requires), issues the instruction, and joins F0:F1 back into
  the result's V register. That is two VSX register moves per operand and
  one per result (an `XXPERMDI` or `XXLOR` each, §4).
- **XPD↔DPD.** One `XXLXOR` of the whole register with a 128-bit mask that
  has `DPDZero128Hi` in the high word's lane and 0 in the other, from
  rodata as today; `DPDNative128`/`DPDMemory128` lower to it directly and
  still cancel in `generic.rules`.
- **Word access.** The bit tests the expansions make on the words
  (`dpdIsNaN`, `dpdSignbit`, `dpdExponent128`, the NaN narrowing) read the
  high word from the V register (`MFVSRD` of the high lane, or `MFVSRLD`
  for the other) instead of a GPR that already holds it. They run off the
  arithmetic's critical path except in `dpdNarrow` and the NaN selects.

### What changes, by component

| Component | Change |
|---|---|
| `types` | A ppc64le predicate, alongside `DecimalInFPRs`, saying decimal128 is one register value; `compatRegs` (`regalloc.go:886`) gives it V0–V31. |
| `decompose builtin` | Leaves decimal128 whole on ppc64le, as it leaves SIMD types (`decompose.go:119`, `:156`). |
| `softdecimal` | `splitDPD128` does nothing on ppc64le; the whole-value DPD ops reach lowering. |
| `PPC64Ops.go` | DFP ops with a `Vec128`-like register info: inputs and outputs in V0–V31, F0–F3 clobbered as scratch. The current word ops stay for decimal64 and go when decimal64 follows. |
| `ppc64/ssa.go` | Split/join around each DFP instruction; `loadByType`/`storeByType` already pick the vector load and store for 16-byte values (`ssa.go:64`). |
| `PPC64.rules` | Loads, stores, `Decimal128Make`/`Hi`/`Lo` for the word accesses, the mask XOR. |
| ABI (item 10) | Either keep the FPR-pair ABI and join/split at entry and calls, or pass a decimal128 in one V register. §5. |
| decimal expand | Unchanged: it emits the same whole-value DPD ops. Only `softdecimal` and the back end differ. |

The decimal expand pass is where this design pays off: because every
decimal128 operation is already one whole-value op until lowering, nothing
upstream of the back end needs to know which register shape ppc64le uses.

## 3. Alternatives

1. **True FPR pairs (option 1).** Sixteen pseudo-registers P0–P15 aliasing
   F2n:F2n+1; no split/join, but aliasing, pair spills and pair shuffles in
   `regalloc.go` (about 3,900 lines), the part of the compiler upstream
   would scrutinize most. Weeks. Worth it only if the POWER box shows the
   split/join of this design costing real time.
2. **Keep today's word split.** Simple and working; its cost is the moves
   and the pair spills, and that every new DFP operation needs a word form
   and a `dpd128Words` entry.
3. **Whole value in FPRs F0–F31 (`vsxReg`, as `Vec128` may use today).**
   VS0–VS31 overlap the FPRs: a decimal128 there shares the file with
   float64 values and the fixed F0–F3. The V-only class avoids that; the
   only reason to allow F registers would be register pressure, which
   32 V registers make unlikely.

## 4. To verify before building (Power ISA v3.1C, Book I and the Go assembler)

Facts this design depends on that I have not checked in the ISA text:

- The ISA level of each instruction used, against Go's ppc64le baseline
  (`GOPPC64=power8` default): `MTVSRDD` and `MFVSRLD` and `LXV`/`STXV` are,
  I believe, ISA 3.0 (POWER9), and `LXVD2X`/`STXVD2X`, `XXPERMDI`,
  `XXLOR`, `XXLXOR`, `MTVSRD`/`MFVSRD` are in POWER8. If so, POWER8 needs
  `LXVD2X`/`STXVD2X` and two moves plus an `XXPERMDI` to build a register
  from two GPRs. Note that `loadByType` uses `LXV` for every SIMD spill,
  which is POWER9: harmless today because `Vec128` appears only as the
  rematerializable `Zero128`, but not for decimal128 on POWER8.
- The doubleword order of `LXVD2X` and of `LXV` in little-endian mode, so
  that the high word's lane is known for the split and the mask.
- That FPR n is doubleword 0 of VSR n (memory records this for item 9),
  so a split is one `XXPERMDI` into VS2n and one into VS2n+1, and a join
  one `XXPERMDI` of VS0 and VS1.
- Assembler support for each instruction with V-register operands.

## 5. Open choices for the user

1. **ABI.** With values in V registers, the item 10 FPR-pair rule costs a
   join at every entry and a split at every call. Passing a decimal128 in
   one V register (ELFv2 passes vectors in V2–V13) avoids that, but
   departs from ELFv2's DFP rule, which item 10 follows so that Go and C
   agree. Options: (a) keep item 10 and pay the moves; (b) one V register
   in ABIInternal, ELFv2 pairs only at cgo boundaries.
2. **POWER8 or POWER9 baseline** for the instruction choices of §4.
3. **decimal64.** Out of scope here (one FPR already suits it), but the
   word ops in `PPC64Ops.go` are shared; this design keeps them for
   decimal64.

## 6. Steps, if approved

1. Verify §4 in the ISA and the assembler (half a day).
2. Type predicate, register class, `decompose builtin` and `softdecimal`
   gating, loads, stores and the mask XOR; no DFP op yet (`Decimal128Hi`
   and `Lo` from the V register for everything). Codegen and validation on
   the POWER box.
3. One DFP op whole (`DADDQ`), with split/join, measured against today on
   the POWER box with hwbench rows (chains and throughput).
4. Every DFP op; delete their word forms.
5. The ABI choice of §5.1.

Measurements go against the branch HEAD at the time, same session,
alternated (the recorded A/B practice), and every result lists which tests
ran on which machine.
