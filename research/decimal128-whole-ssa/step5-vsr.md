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
- **Lane order.** The register holds the high word in doubleword 0 and
  the low word in doubleword 1, [hi | lo]. That is the order `LXV` gives on
  ppc64le, the order `MTVSRDD hi, lo` builds, and the order DFP Extended
  wants (the even FPR is doubleword 0 of its VSR), so the high word never
  needs a permute (§4).
- **DFP instructions.** Each lowered DFP op takes and returns whole
  decimal128 values in V registers. Its code generation splits each
  operand into the fixed even/odd FPR pair (high word in the even FPR, as
  DFP Extended requires), issues the instruction, and joins F0:F1 back into
  the result's V register: per operand one `XXLOR` (the high word is already
  in doubleword 0; a DFP instruction ignores doubleword 1 of its source
  VSRs) and one `XXSWAPD` for the low word, per result one `XXMRGHD`
  (both `XXPERMDI` forms, §4).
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

## 4. Verified facts (Power ISA v3.1C, Book I; Go assembler)

Checked 2026-12-06 in the Power ISA v3.1C text (openpowerfoundation.org,
"Version 3.1C") and in `cmd/internal/obj/ppc64/asm9.go`. ISA levels are from
the ISA's instruction index (version column); POWER8 is v2.07, POWER9 v3.0.

| Instruction | Level | Use here | Go asm |
|---|---|---|---|
| `XXLOR`, `XXLXOR` | v2.06 | copy, mask XOR | yes |
| `XXPERMDI` (`XXSWAPD`, `XXMRGHD` are its extended mnemonics) | v2.06 | split, join | `XXPERMDI` only |
| `LXVD2X`, `STXVD2X` | v2.06 | load/store, POWER8 | X-form (indexed) only |
| `MTVSRD`, `MFVSRD` | v2.07 | word in/out, doubleword 0 | yes |
| `LXV`, `STXV` | v3.0 | load/store, POWER9 | DQ-form only |
| `MTVSRDD`, `MFVSRLD` | v3.0 | build from two GPRs; low word out | yes |

- **FPR ↔ VSR.** Book I §7.1.1.1: "The FPRs are mapped to doubleword
  element 0 of VSRs 0-31. The contents of doubleword 1 of the VSR
  corresponding to a source FPR specified by an instruction are ignored.
  The contents of doubleword 1 of a VSR corresponding to the target FPR
  specified by an instruction are set to 0."
- **`LXV` on little-endian** places the byte at EA into byte element 15 and
  the byte at EA+15 into byte element 0, a full 16-byte reversal. Go stores
  a decimal128 low word first, so doubleword 0 receives the high word:
  [hi | lo]. `STXV` is the inverse.
- **`LXVD2X` on little-endian** loads the doubleword at EA into doubleword 0
  and the one at EA+8 into doubleword 1, each byte-reversed: [lo | hi].
  POWER8 therefore needs `LXVD2X` + `XXSWAPD` per load and `XXSWAPD` +
  `STXVD2X` per store to keep [hi | lo] in registers.
- **`XXPERMDI XT,XA,XB,DM`**: dword 0 ← XA.dword[DM bit 0], dword 1 ←
  XB.dword[DM bit 1]. Split: `XXLOR VS2n,Vx,Vx` (high word) and
  `XXPERMDI VS2n+1,Vx,Vx,2` (low word). Join: `XXPERMDI Vt,VS0,VS1,0`.
- **`MTVSRDD XT,RA,RB`**: dword 0 ← RA, dword 1 ← RB, so
  `MTVSRDD Vt,hi,lo` builds [hi | lo] in one instruction on POWER9;
  POWER8 needs `MTVSRD` ×2 + `XXPERMDI`. High word out: `MFVSRD` (POWER8);
  low word out: `MFVSRLD` (POWER9) or `XXSWAPD` + `MFVSRD` (POWER8).
- **DQ offsets.** asm9.go case 96/97 rejects an `LXV`/`STXV` displacement
  that is not a multiple of 16 ("invalid offset for DQ form load/store").
  A decimal128 is 8-aligned (`types/size.go`), so its spill slot may not be.
  `Vec128` is also 8-aligned (`types/type.go:1636`) and `loadByType` picks
  `LXV` for it: a latent bug today, hidden because `Vec128` appears only as
  the rematerializable `Zero128` and is never spilled. `LXV` is also POWER9
  only, so `loadByType`'s choice is wrong under `GOPPC64=power8` as well.
- **DFP operands** are 5-bit FPR fields: a DFP instruction cannot name
  V0–V31, which confirms the split/join.

## 4a. Register allocator audit

Item 11 step 1 ("scope regalloc.go for one-register-per-value
assumptions"). For this design the allocator's model holds: a decimal128 is
one value in one register, as a `Vec128` or amd64's `TypeInt128` is. What
needs changing is type dispatch, not allocation logic:

| Where | Today | Needed |
|---|---|---|
| `compatRegs` (`ssacompile/regalloc.go:886`) | not SIMD, not float → `GpRegMask` | a ppc64le decimal128 case returning V0–V31 (precedent: the `TypeInt128` case, `:905`, which sends a non-SIMD 16-byte type to the FP/vector file) |
| edge shuffles `findRegFor` (`:3177`) | uses `compatRegs` | nothing more |
| spill slot (`ssa/stackalloc.go`, frame layout `ssagen/pgen.go:250`) | type alignment, 8 | 16-aligned slot for `STXV` (spill-slot alignment only; changing decimal128's alignment would change `unsafe.Alignof` and struct layout), or the X-form `STXVD2X` with the offset in REGTMP (two instructions per spill/restore) |
| `OpCopy`, `OpLoadReg`, `OpStoreReg` (`ppc64/ssa.go:140–170`, `:500–515`) | `IsSIMD` only | decimal128 case: `XXLOR`; `STXV`/`LXV` (POWER9) or swap + `STXVD2X`/`LXVD2X` (POWER8) |
| rematerialization | — | optional: decimal128 constants as a rematerializable rodata load |
| DWARF | V0–V31 have DWARF numbers 77–108 (`obj/ppc64/a.out.go:320`) | nothing |
| `decompose builtin` (`decompose.go:119`, `:156`) | splits every >8-byte non-SIMD value | skip decimal128 on ppc64le |
| ABI (`abi/abiutils.go`, `types/size.go:341`) | `floatRegs = 2` | §5.1 |

No change to register choice, eviction, spilling policy or shuffle logic,
which is where option 1 (true pairs) would have to work.

## 5. Open choices for the user

1. **ABI.** With values in V registers, the item 10 FPR-pair rule costs a
   join at every entry and a split at every call. Passing a decimal128 in
   one V register (ELFv2 passes vectors in V2–V13) avoids that, but
   departs from ELFv2's DFP rule, which item 10 follows so that Go and C
   agree. Options: (a) keep item 10 and pay the moves; (b) one V register
   in ABIInternal, ELFv2 pairs only at cgo boundaries.
2. **POWER8 or POWER9 baseline** for the instruction choices of §4.
   POWER9 (`GOPPC64>=9`): one-instruction load, store and build
   (`LXV`/`STXV`/`MTVSRDD`). POWER8: one extra `XXSWAPD` per load and store,
   two extra instructions per build, and indexed loads that need the offset
   in a register. Both can be gated by `buildcfg.GOPPC64` as
   `PPC64.rules:17` already does for `XSMINJDP`.
3. **decimal64.** Out of scope here (one FPR already suits it), but the
   word ops in `PPC64Ops.go` are shared; this design keeps them for
   decimal64.

## 6. Steps

1. Verify §4 in the ISA and the assembler, audit the allocator (§4a).
   Done 2026-12-06 (6e253d4b2e).
2. Built 2026-12-06 on branch item11-vsr (43dc3970e4); see §7. The user
   decided POWER8 must be supported: every instruction used is ISA 2.07
   or earlier, with no `GOPPC64` gating.
3. Validate on the POWER box; measure against the parent commit.
4. ABI: keep item 10's FPR pairs for now (§7).

## 7. As built (item11-vsr)

The split and join are explicit SSA ops, not hidden inside each DFP op's
code generation as §2 first proposed. The whole-value DPD ops keep their
word forms (`softdecimal` splits them, as before); what changes is that
the words now come from, and go back to, one decimal128 value:

| Generic op (ppc64le) | Lowered to | Instruction |
|---|---|---|
| `Decimal128Make lo hi` | `XXMRGHD (MTVSRD hi) (MTVSRD lo)` | `XXPERMDI VS(hi), VS(lo), $0, Vt` |
| `Decimal128Hi x` | `MFVSRD (XXLORVF x)` | `XXLOR Vx, Vx, VSf` |
| `Decimal128Lo x` | `MFVSRD (XXSWAPDVF x)` | `XXPERMDI Vx, Vx, $2, VSf` |
| `Load`/`Store` of a decimal128 | split into word accesses by `decompose builtin` (dec.rules), as on every target | `LFD`/`STFD` per word + join/split |
| spill / restore | `OpStoreReg`/`OpLoadReg` | `MOVD $slot, R31` + `STXVD2X`/`LXVD2X` |
| `Decimal128Make 0 0` | `XXLXORV` (rematerializable) | `XXLXOR Vt, Vt, Vt` |

`(XXLORVF (XXMRGHD hi _)) => hi` and `(XXSWAPDVF (XXMRGHD _ lo)) => lo`
cancel a join followed by a split, and the existing
`(MTVSRD (MFVSRD x)) => x` cancels the GPR round trips, so between two
decimal instructions the words stay in FPRs as before; a vector register
holds the value only where it is needed whole: phis, spills and
the ABI boundary. The memory-form XOR reads the high word
directly from the vector register (`XXLXORF` accepts V0–V31 as its first
operand).

Loads and stores stay word accesses (c12d87ffa5). The first version
(43dc3970e4) kept them whole until lowering; the POWER box A/B then
showed Abs +82%, ChainNegAdd +63%, Copysign +38%, IsNaN and Signbit
+20%: internal/decimal reads and writes a decimal's sign word through
memory (`signWord(&x)`), and a word load no longer forwarded from a
whole store, so the value went through the stack. The store rule in
dec.rules now splits any decimal128 (not only a `Decimal128Make`); on
other targets that changes no code size (amd64: one function's
instructions reordered).

Why explicit ops: the allocator sees the moves (it can place a split's
output in the FPR the instruction fixes), CSE shares a split used by two
instructions, and every DFP op keeps one hardware-shaped form instead of
a whole-value form with built-in moves. Step 4 of the original list
(whole-value DFP ops, delete the word forms) is therefore dropped.

Code size (Mac cross-compile, `GOPPC64=power8` and `power9` identical):
std's internal/bid, internal/decimal, math/decimal unchanged; strconv
−8 B (2 functions); test/codegen/decimal.go plus loop/call/select cases:
9 functions smaller (−4…−12 B), one larger: a running maximum
(`if v > m { m = v }`), +4 B, because `branchelim` turned the two-word
phi into two `ISEL`s and has no select for a vector-register value, so a
branch remains.

Spill slots hold the words in the opposite order to memory (STXVD2X
stores doubleword 0 first on little-endian); only the matching LXVD2X
reads them. The slot needs no 16-byte alignment.

ABI: item 10's FPR pairs stay. With the cancellation rules an argument
used by a decimal instruction goes straight from F2:F3 into the
instruction; only an argument that is needed whole pays one `XXPERMDI`,
and a result returned from a vector register pays two. Passing a
decimal128 in one V register (§5.1 b) would save those and depart from
ELFv2; not worth it at this cost.

Not done, possible follow-ups: a loop-carried decimal128 is kept in its
memory form, so each iteration XORs the high word twice (phi of
`DPDMemory128` values); moving the XOR out of the loop is a generic
rewrite of `DPDNative128`/`DPDMemory128` across phis, independent of
the register representation.

### Results (2026-12-06)

POWER box (POWER9 KVM guest, 2 vCPU), `GOPPC64=power8` code (the
default). Validation of c12d87ffa5: steps 2–4 pass; vectors kernel
11,019,499 pass / 1 fail (the known wrong Cairo vector
2010_07_d64_fma_type3.txt:37946) / 280,281 skip, operators on hardware
2,325,722 / 0, the same counts as a7a20d3502.

hwbench A/B, A = 6e253d4b2e (parent), B = c12d87ffa5, 8 alternated
rounds, GOMAXPROCS=1, both test binaries linked with
`-ldflags=-funcalign=64` (an unaligned run moved IsZero and IsSubnormal
by +13% with identical code; aligned they are ±0%). Medians, ns:

| Row | A | B | Δ |
|---|---|---|---|
| MaxLoop (running max, 600 values, increasing) | 4181 | 1739 | −58.4% |
| SumLoop (sum of 600) | 4524.5 | 4336 | −4.2% |
| QuantizeCeil / TiesToAway / Var | 6.35 / 6.05 / 7.58 | 6.10 / 5.82 / 7.44 | −3.9 / −3.7 / −1.8% |
| ChainQuantizeCeil, ChainReduce | 18.27, 36.94 | 17.95, 36.62 | −1.7, −0.9% |
| SpillLoop, CopyLoop, CallMix | 12.85, 1443.5, 16.28 | 12.86, 1441.5, 16.41 | +0.1, −0.1, +0.8% |
| Horner | 83.10 | 84.79 | +2.0% |
| ChainQuantum | 12.69 | 12.96 | +2.1% |
| CallAdd, CallNeg | 8.66, 4.98 | 9.21, 5.29 | +6.4% |
| Abs, Neg, Copysign | 3.15, 3.17, 5.66 | 3.45, 3.46, 6.16 | +9.8, +9.1, +9.0% |
| ChainNegAdd | 8.51 | 9.48 | +11.3% |

All other rows (classification, TotalOrder, Logb/Ilogb/Ldexp, Reduce,
ToUint64) within ±1%.

Reading: values that live across loop iterations gain (a phi is one
vector register instead of two GPRs plus four moves per iteration).
MaxLoop's gain is mostly the branch: its data increase, so the branch
that replaced the two `ISEL`s is always predicted; on random data it
would mispredict. The rows that lose are single cheap operations whose
result is loop-carried or crosses a call: the join (`XXPERMDI`) and split
(`XXLOR`, `XXPERMDI`) sit on the path where the parent had
`MTVSRD`/`MFVSRD`, with the same instruction count but apparently more
latency on POWER9. DFP-heavy code (Horner, the Quantize and Reduce
chains) moves −4…+2%, so true FPR pairs (option 1) are not justified by
these numbers.
