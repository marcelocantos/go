# decimal128 as a whole SSA value: survey (step 0)

Where ssagen turns decimal128 operations into target-specific code today,
and what each would become under the plan: a target-independent generic op
emitted by ssagen on every architecture, expanded later by a new pass
(decimal expand) into the UBD fast paths and kernel calls (arm64, amd64),
the DPD ops (ppc64le) or runtime calls (every other target).

Surveyed at 7699fce5e0 (branch decimal128-whole-ssa). Line numbers refer to
that commit. decimal64 is out of scope; where code is shared with decimal64
this says so, because the shared parts must keep working from ssagen.

## 1. Already whole values (no change)

| What | Where | Representation |
|---|---|---|
| Constants | `ssagen/ssa.go:1456` `constDecimal`, from `OLITERAL` (`:3250`) and constant `OCONV` (`:3361`) | `Decimal128Make (Const64 lo) (Const64 hi)` in the entry block |
| Zero value | `ssa.go:4826` `zeroVal` | `Decimal128Make 0 0` |
| Unary minus | `ssa.go:2535` (`ONEG` → `Neg128D`), `:3630` | `Neg128D`, split in `softdecimal` |
| Variables, phis, loads, stores | ssagen generic paths | one value; split by `decompose builtin` (`ssacompile/decompose.go:106`, `dec.rules:99–117`) |
| Call arguments and results | `ssacompile/expand_calls.go:454`, `:623` | one value; split by `expand calls` |
| Equality in generated eq functions | `reflectdata/alg.go:483` | a load and `==`, so it reaches the comparison entry below |

## 2. Entry points that choose an implementation

Each row is one place in ssagen where a decimal128 operation is lowered
today, the lowering per target, and the proposed op.

| Construct | Entry (ssa.go) | arm64, amd64 (`bidKernelDirect`) | ppc64le (`DecimalDPD`) | other targets | Proposed op |
|---|---|---|---|---|---|
| `x + y`, `x - y` | `:3534` → `decimalOp` (`dpd.go:142`) | level ≥ 2: `ubdAddNarrow` (`bid.go:330`; level 3 adds `ubdAddWord3`, `ubd_level3.go:111`); level 1: `ubdKernelOp` (`bid.go:591`) | `DPDAdd128`, `DPDSub128` | `softDecimalCall` `dadd128`, `dsub128` | `Add128D`, `Sub128D` |
| `x * y` | `:3435` → `decimalOp` | level ≥ 2: `ubdMulFast` (`bid.go:417`); level 1: `ubdKernelOp` | `DPDMul128` | `dmul128` | `Mul128D` |
| `x / y` | `:3478` → `decimalOp` | `ubdKernelOp` (all levels) | `DPDDiv128` | `ddiv128` | `Div128D` |
| `==`, `!=`, `<`, `<=`, `>`, `>=` | `:3380` | constant zero operand, level ≥ 2: `bidCompareZero` (`bid.go:111`, via `bidConstZero` `:49`); otherwise `ubdComparePred` (`bid.go:473`; level ≥ 2 `ubdCompareNarrow` `:527`, level 3 `ubdCmpWord3`, call `ubdComparePredCall` `:484`) | `DPDEq128`, `DPDLess128`, `DPDLeq128`; `!=` is `Not` | `deq128`, `dlt128`, `dle128` | `Eq128D`, `Less128D`, `Leq128D`; `!=` is `Not (Eq128D …)`; `>`, `>=` swap operands |
| `min`, `max` | `:4438` (`minMax`, `:4424`) → `decimalOp` | level 3: `ubdMinMax3` (`ubd_level3.go:327`); else `ubdKernelOp` | `dpdMinMax` (`dpd.go:259`): branch, DPD ops, a NaN path | `dmin128`, `dmax128` | `Min128D`, `Max128D` |
| decimal64 ↔ decimal128 | `:2997` (`conv`, `:2897`) | `ubdWidthConv` (`bid.go:724`) | `DPDWiden`; `dpdNarrow` (`dpd.go:460`, GPR code for a NaN) | `dd64tod128`, `dd128tod64` | `Cvt64Dto128D`, `Cvt128Dto64D` |
| int64, uint64 → decimal128 | `:2997` | `ubdIntConv` (`bid.go:648`) | `DPDFromInt64To128`; `dpdFromUint64` (`dpd.go:431`, add of 2^64) | `di64tod128`, `du64tod128` | `CvtInt64to128D`, `CvtUint64to128D` |
| decimal128 → int64, uint64 | `:2997` | `ubdIntConv`, inline with a call fallback (`ubdEarlyExit`, `bid.go:698`) | `DPDToInt64From128` + NaN select; `dpdToUint64` (`dpd.go:410`: DRINTNQ, DSUBQ, two DCTFIXQ) | `dd128toi64`, `dd128tou64` | `Cvt128DtoInt64`, `Cvt128DtoUint64` |
| float32, float64 ↔ decimal128 | `:2997` | `softDecimalCall` | `softDecimalCall` | `softDecimalCall` | `Cvt32Fto128D`, `Cvt64Fto128D`, `Cvt128Dto32F`, `Cvt128Dto64F` (calls on every target) |
| Round, RoundToEven, Trunc, Floor, Ceil (`math/decimal`, decimal128 shape); `internal/decimal.integral128` | intrinsics (`intrinsics.go:146`, `:173`; ppc64le `:194`, `:211`) | `bidRounding` (`bid_round.go:32`): level paths, table loads, kernel call | `dpdRounding` (`dpd.go:552`): `DPDRoundToIntegral128` for a constant direction, else a call | not intrinsified: an ordinary call | `RoundToIntegral128D x dir` |
| Quantize (`math/decimal`, decimal128 shape); `internal/decimal.quantize128` | intrinsics (`intrinsics.go:146`, `:186`; ppc64le `:197`, `:217`) | `bidRounding` | `dpdRounding`: `DPDQuantize128` / `…DRN128` / `…VarDRN128`, call when y is a NaN (`ubdEarlyExit`) | not intrinsified | `Quantize128D x y dir` |

Integer conversions: ssagen widens the integer operand to int64 or uint64
before the decimal code and truncates the result after (`ssa.go:2999–3020`,
`decTrunc`). That stays in ssagen; the ops take and give 64-bit integers.

## 3. Not decimal128-typed (outside the op set)

- **internal/bid DPD functions on `Uint128`** (`intrinsics.go:223–272`,
  ppc64le only): class tests, SameQuantum, Signbit, total-order helpers,
  biased exponent, BCD, Logb, Abs/Copysign words. Their operands are
  `Uint128` structs holding native DPD, not decimal128 values. They already
  emit the whole-value DPD ops through `dpdOfUint128`; under the plan they
  stay as they are, as target ops emitted directly by ssagen.
- **print** of a decimal128: a runtime call built in walk
  (`walk/builtin.go:724`).
- **Hashing**: the runtime's `d128hash` (`reflectdata/alg.go:60`, `:177`).

## 4. The emitters

| File | Lines | decimal128 functions | Shared with decimal64 |
|---|---|---|---|
| `ssagen/bid.go` | 738 | `bidIsZero`, `bidCompareZero`, `ubdCompareZeroOrdered`, `ubdAddNarrow`, `ubdMulFast`, `ubdComparePred`, `ubdComparePredCall`, `ubdCompareNarrow`, `ubdKernelOp`, `ubdIntConv`, `ubdEarlyExit`, `ubdWidthConv` | `bidConstZero`, `bidIsZero`, `bidCompareZero` |
| `ssagen/ubd_level3.go` | 362 | `ubdAddWord3`, `ubdCmpWord3`, `ubdWordOrder`, `ubdMinMax3` | none |
| `ssagen/bid_round.go` | 276 | `bidRounding` | yes: one function for both widths (`is64`) |
| `ssagen/bid_compare.go` | 241 | none: `bidCompare` serves decimal64 only (`:36`) | decimal64 only |
| `ssagen/dpd.go` | 651 | the DPD lowering | `decimalOp`, `dpdConv`, `dpdMinMax` take both widths |
| `ssagen/ssa.go` | | `softDecimalOp` (`:5025`), `softDecimalCall` (`:5053`) | yes |

decimal128 code: about 2,260 lines across the first five files, with
decimal64 interleaved in `bid_round.go`, `dpd.go`, `bidCompareZero` and
the call helpers.

## 5. What the emitters need from ssagen

Counted in `bid.go`, `bid_round.go`, `ubd_level3.go` and `dpd.go`,
including the decimal64 code they share. This is the builder interface of
step 1.

| Need | ssagen today | Uses |
|---|---|---|
| Values | `newValue0/1/2/3`, `newValue1I/2I`, `newValue1A` | ~470 |
| Constants | `constInt64`, `constInt8`, `constBool` | ~94 |
| Blocks and branches | `f.NewBlock`, `endBlock`, `startBlock`, edges, `Likely` | 32 blocks, 37 starts, 31 ends |
| Joins (phis) | `s.vars[marker] = v` per branch, `s.variable(marker, t)` | 34 assignments, 15 joins |
| Calls | `rtcall` (12 sites), `softDecimalOp`/`softDecimalCall` (6) | 18 |
| Loads | `rawLoad` of a read-only table (`bidComparePowers`, `bidRoundPowers`, `ubdAddPowers`) at `bid_round.go:198`, `:213`, `ubd_level3.go:174`, `:277` | 4 |
| Types | `NewTuple`, `NewPtr` | 12 |

Every join is a two-way or early-exit diamond (`ubdEarlyExit`,
`bidBranch`, the `ssaMarker` results), so a pass builder can create its
phis directly instead of ssagen's variable lookup.

Memory: the 18 call sites and the 4 table loads need a memory state; all
other emitted code is pure. The loads read read-only data, so any memory
state at the insertion point serves.

## 6. Decisions ssagen makes from SSA values today

These move into the pass, where the values are the same or better known
(after `opt` and inlining):

- **Constant rounding direction** (`dpd.go:560`, `:572`, and
  `bid_round.go:46`): `mode.Op == OpConst8` picks the instruction or inline
  path; otherwise a call.
- **Zero constant operand** of a comparison (`bidConstZero`, `bid.go:49`).
- **Constant operands** in general (`bid.go:58`): `Decimal128Make` of two
  `Const64`.

## 7. Findings that affect the design

1. **decimal64 shares the emitters.** `bidRounding`, `softDecimalOp`,
   `softDecimalCall`, `decimalOp`, `dpdConv`, `dpdMinMax` and the
   zero-comparison code serve both widths. With decimal64 staying in
   ssagen, step 1's builder interface is what lets the same code run from
   ssagen (decimal64) and from the pass (decimal128).
2. **Rounding intrinsics exist only on some targets.** arm64/amd64 register
   `bidRounding`, ppc64le `dpdRounding`; other targets call the
   internal/decimal function. With `RoundToIntegral128D` and
   `Quantize128D`, the intrinsic can be registered on every target and
   expand to that same call there, or stay unregistered elsewhere. Open:
   which.
3. **walk treats decimal operations as calls** on every non-DPD target
   (`walk/walk.go:397–407`, `mayCall`), so it evaluates them into
   temporaries before they appear in a call's arguments. That remains
   correct under the plan, since they may still expand to calls. Before
   `expand calls` a call's arguments are values, not register moves, so a
   call inserted by the pass cannot land inside another call's argument
   setup.
4. **Struct and array equality reaches the comparison entry**
   (`reflectdata/alg.go:483`), so generated eq functions get the new ops
   with no extra work.
5. **The comparison entry carries the most decisions** (zero constant,
   level, NaN handling, operand swap) and is the first candidate for step
   2: its result is a bool and it needs no result phi for a decimal.

## 8. Op set (from the table)

`Add128D`, `Sub128D`, `Mul128D`, `Div128D`, `Eq128D`, `Less128D`,
`Leq128D`, `Min128D`, `Max128D`, `Cvt64Dto128D`, `Cvt128Dto64D`,
`CvtInt64to128D`, `CvtUint64to128D`, `Cvt128DtoInt64`, `Cvt128DtoUint64`,
`Cvt32Fto128D`, `Cvt64Fto128D`, `Cvt128Dto32F`, `Cvt128Dto64F`,
`RoundToIntegral128D`, `Quantize128D`, plus the existing `Neg128D`. All
pure: no memory argument, no memory result.
