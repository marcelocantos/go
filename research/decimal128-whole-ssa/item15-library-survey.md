# decimal128 library functions as generic ops: survey (item 15, step 1)

Punch list item 15: every math/decimal function on decimal128 becomes a
generic op that the decimal expand pass lowers per target, or none does
(the user's rule: all or none). This survey is the first step: what each
function is, how it is implemented today on each kind of target, and what
an op would bring. Surveyed at e9306da890 (branch decimal128-whole-ssa).
decimal64 is out of scope: its paths stay as they are.

## 1. The functions

math/decimal exports 59 functions: 49 generic over `D Decimal`, each one
line calling internal/decimal (`impl`), which picks the width with
`is64(x)` and calls a concrete function (`sqrt128`, `quantize128`, …); and
10 on concrete types or words (the `BID…bits`/`DPD…bits` encodings, four of
them decimal64, and `IsCanonicalBID128`/`IsCanonicalDPD128`).

The kinds of target, as for the operators:

- **UBD**: arm64 and amd64, where the pass inlines fast paths in front of
  internal/bid's UBD entries.
- **DPD**: linux/ppc64le, with POWER's decimal floating-point unit.
- **other**: every other target, where decimal128 is also UBD in memory
  but nothing is inline; library code runs as written.

"Kernel" below is internal/bid's UBD entry (`bid.UBD…128`); on ppc64le a
kernel call converts DPD to UBD and back around it. NaN rules: for two or
three operands the kernel returns the first signaling NaN, else the first
NaN, made quiet (`ubdNaN2`, `ubdNaN3`); DQUAQ differs when both of
Quantize's operands are NaNs (item 7), and today's ppc64le Quantize falls
back to the kernel for a NaN y.

### A. Classification and sign: bit tests on UBD, one DFP instruction on ppc64le

| Function | UBD and other today | ppc64le today | Op |
|---|---|---|---|
| IsNaN, IsSignaling | tag test in Go (`isNaN128`, `isSignaling128`), inlinable | DTSTDCQ (`DPDIsNaN128`, `DPDIsSignaling128` intrinsics) | `IsNaN128D`, `IsSignaling128D` |
| IsInf(x, sign) | tag and sign test in Go | DTSTDCQ, plus the sign test for sign ≠ 0 | `IsInf128D` with the sign as AuxInt when constant |
| IsFinite, IsZero, IsNormal, IsSubnormal | kernel predicates (`UBDIs…128`) | DTSTDCQ (DCM 0x38, 0x20, 0x08, 0x10) | one op each, or one `Class128D` test with a mask |
| Class | `UBDClass128` | `DPDClass128`: DTSTDCQ in sequence | `Class128D` |
| Signbit | sign bit in Go | DTSTDCQ (CR bit LT) | `Signbit128D` |
| Abs, Copysign | sign word in Go | FABS, FCPSGN on the sign word (intrinsics) | `Abs128D`, `Copysign128D`; unary minus is already `Neg128D` |

On UBD these are already a few inline instructions; as ops they gain CSE
and DCE, and their lowering moves out of internal/decimal's
`bid.NativeDPD` branches into the pass.

### B. Rounding, exponent and total order: hardware on ppc64le

| Function | UBD today | ppc64le today | other today | Op |
|---|---|---|---|---|
| Trunc, Floor, Ceil, Round, RoundToEven | `bidRounding` intrinsic: inline level paths, then `UBDRoundToIntegral128` | `dpdRounding`: DRINTNQ | kernel call | `RoundToIntegral128D [dir]` |
| Quantize(x, y, rd) | `bidRounding`: the ties-to-even entry for a constant direction, else the direction entry | DQUAQ, the direction in FPSCR[DRN] when not an immediate; a NaN y falls back | kernel call | `Quantize128D [dir]`, dir an AuxInt when constant, else an operand |
| SameQuantum | `UBDSameQuantum128` | DTSTEXQ | kernel | `SameQuantum128D` |
| Quantum | `UBDQuantum128` | DXEXQ, DIEXQ | kernel | `Quantum128D` |
| Logb, Ilogb | kernel / Go | DXEXQ (`DPDLogb128`) | kernel / Go | `Logb128D`, `Ilogb128D` |
| Ldexp(x, n) | library (`count128`) | DIEXQ when the exponent fits, else library | library | `Ldexp128D` |
| Reduce | `UBDReduce128` | DDEDPDQ and a trailing-zero count | kernel | `Reduce128D` |
| TotalOrder, TotalCompare, TotalOrderMag, TotalCompareMag | kernel | DCMPUQ, DTSTEXQ, DTSTDCQ | kernel | four ops, or one compare op giving −1/0/+1 with the predicates derived |

### C. Kernel or library on every target

| Function | Implementation everywhere | Op |
|---|---|---|
| QuoQuantize, FMA, Mod, Remainder | kernel (`UBDQuoQuantize128`, `UBDFMA128`, `UBDMod128`, `UBDRem128`) | one op each, lowered to the call |
| Sqrt, Exp, Log, Log10, Pow, Pown, Compound, Rootn | internal/decimal's multiprecision library (`unary128`, `count128`, `format128.powDec`) | one op each, lowered to the call |
| Nextafter, Dim | Go over the operators (`x + y`, `x - y`, comparisons) | none needed: they reach the pass as operator ops once inlined |

No hardware has these: POWER has no DFP FMA, square root or remainder.
As ops they gain only what any pure op gains: CSE, DCE, and constant
folding, which the compiler could do by calling the kernel itself (it
already imports internal/bid).

### D. Not arithmetic on a decimal128 value

| Function | Today | As an op |
|---|---|---|
| NaN(), Inf(sign) | a constant per encoding (`nan128`, `inf128`) | a constant; no op |
| NaNWithPayload, SignalingNaNWithPayload, Payload | kernel helpers, UBD or DPD | ops, or library code |
| IsCanonical | always true (every stored decimal128 is canonical) | the constant `true` |
| Decompose, Compose | UBD fields (`decompose128`), `UBDRound128` | multi-result and integer operands; ops are possible but unusual |
| BID128bits, BID128frombits, DPD128bits, DPD128frombits | encoding conversions; on ppc64le DPD128bits is the memory form XORed, on UBD targets UBD↔DPD in software | conversion ops, like the decimal64 ↔ decimal128 ones |
| IsCanonicalBID128, IsCanonicalDPD128 | tests on uint64 words, not decimal values | none |

## 2. Findings that bear on the design

1. **Where the op is recognized.** Today's intrinsics are registered
   twice: on the `math/decimal` shape names (`Trunc[go.shape.decimal128]`)
   and on internal/decimal's concrete functions (`integral128`,
   `quantize128`), because each generic layer costs inlining budget. The
   inliner costs nothing for an `if` whose condition is a constant
   (`inline/inl.go:784`). Since a7a20d3502 the reader folds
   `unsafe.Sizeof(x) == 8` in a shaped body, so if internal/decimal tested
   the width that way rather than calling `is64(x)`, the generic layers
   would cost about nothing and an op could be recognized once, on the
   concrete `…128` function. To verify before relying on it.
2. **What goes away.** With the lowering in the pass: ssagen's
   `bidRounding` and `dpdRounding` intrinsics; the 21 internal/bid DPD
   intrinsics on `Uint128` words (`DPDIsZero128`, `dpdQuantizeExact128`, …,
   `intrinsics.go:221–271`); and internal/decimal's `bid.NativeDPD`
   branches, so that the library reads the same on every target and the
   choice of instruction is the compiler's.
3. **The fallback on ppc64le.** Where an op's ppc64le lowering needs the
   kernel (Quantize with a NaN y, Ldexp out of range, every group C
   function), the call converts DPD to UBD and back, as today. The op
   design does not change that cost; direct DPD↔UBD conversion
   (`UBDFromDPD128`) already halves it.
4. **Groups A and B are where ops pay off**: on ppc64le each is one or a
   few DFP instructions that today reach the hardware through intrinsics
   on internal/bid's word functions, and on UBD targets the rounding
   family has inline fast paths that the pass would own.
5. **Purity.** Every function in groups A to C is pure: no memory, no
   panic, results determined by the operands. Ops for them can be CSE'd,
   removed when dead, and folded when constant.

## 3. Questions for the user

1. **What "all" covers.** Groups A to C (41 functions, 39 needing an op)
   are clearly operations. Does "all" include group D: constructors as
   constants, the encoding conversions as ops, Decompose and Compose?
2. **Group C as ops that are only calls.** Their benefit is CSE, DCE and
   constant folding. Is that enough to make them ops now, or does "all"
   mean all of A and B, with C following when a target can do better?
3. **Recognition point.** Change internal/decimal's width test to
   `unsafe.Sizeof(x) == 8` and recognize ops on the concrete functions
   only (finding 1), or keep registering the shape names too?

## 4. Proposed next steps

1. Verify finding 1: build with internal/decimal's `is64(x)` replaced and
   check the inline costs of the math/decimal wrappers.
2. One op end to end on all targets, `RoundToIntegral128D` (group B:
   inline fast paths on UBD, DRINTNQ on ppc64le, a call elsewhere),
   replacing `bidRounding`'s integral path and `dpdRounding`'s, with
   codegen checks.
3. Then the rest of B, then A, then C and D as decided, one family per
   commit, as for the operators.
