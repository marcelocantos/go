# ppc64le: math/decimal on the decimal floating-point instructions — phase 0 inventory

Phase 0 of go-decimal-proposal#60 (punch-list item 2): for every math/decimal
function, the POWER instruction or GPR sequence that could implement it on
linux/ppc64le, with citations to the Power ISA, and what still has to be
checked on hardware. No code changes.

Source: OpenPOWER Foundation, *Power ISA Version 3.1C* (2024-05-26; the PDF's
running header reads v3.1C-rc3, 99a1cac), downloaded from
https://openpowerfoundation.org/specifications/isa/. Page numbers are the
document's own ("NNN of 1459"); all citations are Book I, Chapter 5 unless
stated otherwise.

## 1. Facts from the ISA that shape the design

**Rounding control (§5.5.2, p.193, Figures 5.14–5.16).**

| DRN (FPSCR) | Direction | Kernel name |
|---|---|---|
| 000 | Round to Nearest, Ties to Even | RoundTiesToEven |
| 001 | Round toward 0 | RoundTowardZero |
| 010 | Round toward +Infinity | RoundTowardPositive |
| 011 | Round toward −Infinity | RoundTowardNegative |
| 100 | Round to Nearest, Ties away from 0 | RoundTiesToAway |
| 101 | Round to Nearest, Ties toward 0 | (none) |
| 110 | Round away from 0 | RoundAwayFromZero |
| 111 | Round to Prepare for Shorter Precision | Round05Up |

- The instruction's 2-bit RMC field has a *primary* encoding — 00 ties to even,
  01 toward 0, 10 ties away from 0, 11 "according to DRN" (Figure 5.15) — and a
  *secondary* encoding — 00 toward +∞, 01 toward −∞, 10 away from 0, 11 ties
  toward 0 (Figure 5.16).
- **Quantize, Quantize Immediate and Reround take the primary encoding only.**
  Round To FP Integer takes either, chosen by its R bit (p.193; §5.6.4 p.215).
- So DQUA can quantize directly in TiesToEven, TowardZero and TiesToAway only.
  TowardPositive, TowardNegative, AwayFromZero and Round05Up need RMC = 11 with
  FPSCR[DRN] set, or another route (§3, Quantize).
- "Round to Prepare for Shorter Precision" (p.193): "Choose the smaller in
  magnitude … If the selected value is inexact and the units digit of the
  selected value is either 0 or 5, then the digit is incremented by one" — the
  definition of the kernel's Round05Up. Reachable only through DRN = 111.
- The ISA itself advises against changing DRN around one instruction: "Saving,
  modifying and restoring the FPSCR just to temporarily change the rounding
  mode is less efficient than just employing drintx[p] or drint[p] which
  override the current rounding mode using an immediate control field"
  (Programming Note, DFP Convert To Fixed, p.228).

**NaNs (§5.5.1, p.192).**

- Two NaN operands: "If there is a QNaN in FRA and an SNaN in FRB, the SNaN in
  FRB is propagated. Otherwise, propagate the NaN in FRA" — the contract's
  first-signaling-else-first rule, which dpd.go already relies on for + − × ÷.
- A propagated NaN keeps its sign; its trailing significand "is preserved but
  reencoded using the preferred DPD codes", and the rest of the combination
  field after bit 5 is zeroed. An SNaN is quieted by clearing bit 5. Every
  hardware result is therefore canonical, which fits the always-canonical
  in-memory rule.
- The default QNaN (invalid operation): plus sign, combination 0b111110 then
  zeros, trailing significand zero (p.192).
- A default infinity: combination 0b11110 then zeros, trailing significand zero
  (§5.4, p.192 "Infinities"); the sign is the operation's.
- In DPD128 the payload field holds 33 digits, so every payload is below
  10^33 and there is no "payload too large" case.

**Ideal exponents (Figure 5.17, p.194).** Quantize: E(FRA); Quantize
Immediate: TE; Round To FP Integer: max(0, E(FRB)); Convert From Fixed and
Encode BCD To DPD: 0; Insert Biased Exponent: the inserted exponent. These match
IEEE 754-2019's preferred exponents for quantize (§5.3.2) and roundToIntegral
(§5.3.1) — to be confirmed against the standard's text before relying on it.

**Exceptions.** Go runs with every FPSCR enable bit clear, so every DFP
exception takes its default result and only sets sticky status bits. No
instruction below traps.

## 2. ISA level of each instruction

From Appendix F, Table F.1 (Book III, p.1360 ff.), and the PCR tables 2.2/2.3
(Book III, p.1063):

| Introduced | Instructions |
|---|---|
| v2.05 (POWER6) | 49 of the 54 DFP instructions: arithmetic, compare, DTSTDC/DTSTDG/DTSTEX/DTSTSF, DQUA/DQUAI/DRRND/DRINTX/DRINTN, DCTDP/DCTQPQ/DRSP/DRDPQ, DCTFIX, DDEDPD/DENBCD, DXEX/DIEX, DSCLI/DSCRI (and their Q forms) |
| v2.06 (POWER7) | DCFFIX |
| v3.0 (POWER9) | DTSTSFI, DTSTSFIQ; also, outside DFP: BCDCFSQ., BCDCTSQ. (binary int128 ↔ signed packed BCD, 31 digits), MADDHDU/MADDLD, CNTTZD |
| v3.1 (POWER10) | DCFFIXQQ, DCTFIXQQ (decimal128 ↔ signed 128-bit binary integer) |

Go's ppc64le baseline is GOPPC64=power8 (v2.07; internal/buildcfg
DefaultGOPPC64 = power8; `go help environment`: "Valid values are power8
(default), power9, power10"): every instruction this plan
needs is available there. POWER9 and POWER10 instructions would be optional,
gated on GOPPC64.

## 3. Function inventory

Tiers: **a** = GPR bit operations on XPD/DPD, no FPU; **b** = one or a few DFP
instructions; **c** = the kernel stays (via direct DPD↔UBD conversion, phase
1.3). "Today" is how ppc64le runs it at 86ccb24e4d: (k) = DPD→BID→UBD→kernel and
back, (h) = already hardware, (g) = already GPR.

| Function | Today | Tier | Proposed implementation | Citation | To verify on hardware |
|---|---|---|---|---|---|
| Abs, Copysign | g | a | unchanged (sign bit) | — | — |
| Signbit, IsNaN, IsInf | g | a | unchanged (stored sign word, internal/decimal/arithmetic.go) | — | — |
| IsFinite, IsSignaling | k (UBDIsFinite128, ubdWords) | a | combination field bits 0–5 | §5.4.1, §5.5.1 p.192 | — |
| internal isNaN128, isSignaling128 (elementary_api.go) | k | a | same bits; used by every tier-(c) function | — | — |
| IsZero | k | a | lead digit 0 and all declets 0 (0x000 is the only declet for 000, so this holds even for non-canonical input) | §5.4.1.3 | — |
| IsNormal, IsSubnormal | k | b | DTSTDC(Q) with DCM bit 2 (Normal) / bit 1 (Subnormal) | §5.6.3 p.210 | that its Subnormal matches the kernel at the boundaries (adjusted exponent = Emin) |
| Class | k | a+b | specials and zero in GPRs; normal/subnormal by DTSTDC | p.210 | — |
| IsCanonical | k | a | constant true once XPD is always canonical (phase 1.2) | — | TestNativeEncodingPreservesEveryBit must change with that rule |
| SameQuantum | k | b (or a) | DTSTEX(Q): NaN:NaN and ∞:∞ give AeqB, finite:special gives AuoB — exactly IEEE sameQuantum | §5.6.3 p.211, Fig. 5.26 | — |
| Quantum | k | a (or b) | GPR: comb with lead 0 and x's exponent, trailing 0…001; ±Inf→+Inf, NaN keeps payload | — | — |
| Logb, Ilogb | k | a | exponent + digit count − 1: GPR (first non-zero declet, then its digits). Alternative DRRND k=1 RMC=01 + DXEX (Programming Note p.217) fails with VXCVI when the rerounded exponent exceeds Xmax (Fig. 5.33), so it needs a fallback | p.217 | — |
| Ldexp | k | b | DXEX, add exp, DIEX(Q) when the new biased exponent is in [0, MBE]; otherwise kernel (overflow/underflow) | §5.6.6 p.231, Fig. 5.38 | Ldexp(±0) keeps its sign and moves the exponent |
| Trunc, Floor, Ceil, Round, RoundToEven | k | b | DRINTN(Q): Trunc R=0 RMC=01; Floor R=1 RMC=01; Ceil R=1 RMC=00; Round (ties away) R=0 RMC=10; RoundToEven R=0 RMC=00 (Programming Note p.222) | §5.6.4 p.222, Fig. 5.35 | sNaN → quieted NaN, as the contract requires |
| Quantize, constant rd ∈ {TiesToEven, TowardZero, TiesToAway} | k | b | DQUA(Q) with primary RMC 00/01/10 | §5.6.4 p.215, Figs. 5.30–5.31 p.216 | ∞:∞ gives dINF with x's sign; finite:∞ and ∞:finite give dNaN; zero gives 0 at Te with x's sign |
| Quantize, rd ∈ {TowardPositive, TowardNegative, AwayFromZero, Round05Up} | k | b or c | (1) save FPSCR, set DRN, DQUA RMC=11, restore; (2) for all but Round05Up, move the exponent so that Te becomes 0 (DXEX/DIEX), DRINTN with the secondary RMC, move it back — only when the shifted exponent stays in range; (3) kernel. Choose by measurement | p.193, p.228 | — |
| Quantize, rd not constant | k | b | branch on rd to the variants above | — | — |
| QuoQuantize | k | c | DDIV+DQUA would round twice; kernel | — | — |
| Reduce | k | a or c | zero → DIEX exponent 0; else trailing zero digits from declets (CNTTZD on POWER9), shift right, add to exponent. DSCRI's shift is an immediate, so a variable shift is in GPRs or a jump table | §5.6.6 p.233 | — |
| TotalOrder, TotalCompare, TotalOrderMag, TotalCompareMag | k | b | DCMPU(Q) for ordered values; sign; DTSTEX for members of a cohort; NaN ordering in GPRs (like dpdMinMax) | §5.5.5 p.194, p.211 | — |
| Dim | k | b | DCMPU, then DSUB or +0 | — | NaN propagation through DSUB matches the contract |
| Nextafter | k | c | kernel | — | — |
| NaN, Inf | g | a | constants | — | — |
| Payload, NaNWithPayload, SignalingNaNWithPayload | k | a | GPR: move the trailing declets, set comb | — | — |
| Compose, Decompose | k | a/c; b on POWER10 | POWER10: DCFFIXQQ (coefficient < 10^34 exactly, ideal exponent 0) + DIEX; DIEX to exponent 0 + DCTFIXQQ. Earlier: software declet conversion, or BCDCTSQ/BCDCFSQ (POWER9, 31 digits) + DDEDPDQ/DENBCDQ with the top digits in GPRs | p.227–228, p.230, Book I p.472–473 | Compose rounding of a coefficient over 34 digits |
| FMA, Sqrt, Mod, Remainder, Exp, Log, Log10, Pow, Pown, Compound, Rootn | k | c | kernel (POWER has no DFP FMA, square root or remainder) | Table 5.1 p.234 | — |
| BID/DPD bits/frombits, IsCanonicalBID128/DPD128 | g/software | a | unchanged, plus canonicalization in DPD128frombits/BID128frombits (phase 1.2) | — | — |
| decimal ↔ float64/float32 | k | c | kernel (POWER has no DFP↔BFP conversion) | — | — |
| strconv Format | k | b (phase 5) | DDEDPDQ SP=0 gives the rightmost 32 digits as BCD (p.230); the other 2 of 34 from GPRs; DXEX for the exponent | p.230–231 | — |
| strconv Parse | k | b/c (phase 5) | DENBCDQ (32 digits, ideal exponent 0) + DIEX; more digits or rounding → kernel or DRRND | p.230–231, p.217 | — |

## 4. Assembler and back-end gaps

In cmd/internal/obj/ppc64 (a.out.go) today:

- Present: DADD/DSUB/DMUL/DDIV(Q), DCMPU/DCMPO(Q), DQUA/DQUAI(Q), DRRND(Q),
  DRINTN/DRINTX(Q), DXEX/DIEX(Q), DDEDPD/DENBCD(Q), DCTDP/DCTQPQ/DRSP/DRDPQ,
  DCFFIX(Q)/DCTFIX(Q), MADDHDU/MADDLD, CNTTZD.
- Missing: DTSTDC(Q), DTSTDG(Q), DTSTEX(Q), DTSTSF(Q), DTSTSFI(Q), DSCLI(Q),
  DSCRI(Q), DCFFIXQQ, DCTFIXQQ, BCDCFSQ., BCDCTSQ.
- The test instructions write CR field BF (not just CR1), as DCMPU does; the
  existing LoweredDCMPUQ shows the pattern.
- Immediates (RMC, R, TE, DCM, SH, UIM) become AuxInt on the lowered ops; Q
  forms need even/odd FPR pairs (dfpPairs, PPC64Ops.go).

## 5. Open questions for the user

1. Quantize in TowardPositive, TowardNegative, AwayFromZero and Round05Up: FPSCR
   DRN write (the ISA calls it less efficient), exponent-shift + DRINTN (not
   Round05Up, range-limited), or kernel?
2. decimal64 (same instructions without Q): in scope?
3. POWER10 paths (DCFFIXQQ/DCTFIXQQ for Compose/Decompose and DPD↔UBD) and
   POWER9 paths (BCDCTSQ/BCDCFSQ, CNTTZD): gated extras, or out of scope?
4. Intrinsics (recommended) or .s stubs.
