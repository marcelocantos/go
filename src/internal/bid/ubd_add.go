// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bid

import "math/bits"

// This package's add on UBD operands. ubdAddLong128 and the rounding it
// ends in (ubdRound128, ubdRoundFace128, ubdOverflow128, ubdPack128) are
// decimal64's addLong64, round64, roundFace64, overflow64 and pack64
// (add64.go, arith64.go) written at 128 bits, decoding and packing
// UBD; ubdAddTTE128 puts a two-word path for ties to even in front of them.
// Nothing converts.

// ubdSubSlow128 follows subSlow64 on UBD: y negated unless it is a NaN,
// then added. Only ubdSubRnd128 calls it.
func ubdSubSlow128(x, y UBD128, mode RoundingDirection) UBD128 {
	if y.Hi>>59 != UBDNaNTag {
		y.Hi ^= UBDSignHi
	}
	return ubdAddRnd128(x, y, mode)
}

// ubdAddLong128 follows addLong64 (add64.go) on UBD operands: the operands
// are decoded on UBD (exponents unbiased, so the word path's subtractions
// of Bias64 go), specials are decided on UBD, an exact result that fits
// packs into UBD, and face-value rounding is ubdRoundFace128. The
// arithmetic is addLong64's, unchanged.
func ubdAddLong128(x, y UBD128, mode RoundingDirection) UBD128 {
	var yneg, yok bool
	var yw uint64
	var ye int
	xneg, xw, xe, xok := ubdUnpackWord(x)
	if xok {
		yneg, yw, ye, yok = ubdUnpackWord(y)
	}
	var xc, yc coef128
	if yok {
		if xe < ye {
			xneg, xw, xe, yneg, yw, ye = yneg, yw, ye, xneg, xw, xe
		}
		if gap := uint(xe - ye); gap <= maxWordGap {
			hi, lo := bits.Mul64(xw, pow10tab64[gap])
			neg := xneg
			if xneg == yneg {
				var carry uint64
				lo, carry = bits.Add64(lo, yw, 0)
				hi += carry
			} else if hi == 0 && lo < yw {
				neg, lo = yneg, yw-lo
			} else {
				var borrow uint64
				lo, borrow = bits.Sub64(lo, yw, 0)
				hi -= borrow
				if hi|lo == 0 {
					neg = mode == RoundTowardNegative
				}
			}
			if r, ok := ubdPackWord(neg, hi, lo, ye); ok {
				return r
			}
		} else if xw != 0 {
			// A y so far below x that it only says which way the sum lies
			// from x scaled to its Precision128 digits (see addLong64).
			if m := Precision128 - wordDigits(xw); gap >= uint(m+farWordGap) {
				p := cMulPow10128(cFromU64128(xw), m)
				if mode <= RoundTiesToAway || yw == 0 {
					hi, lo := cWords128(p)
					if r, ok := ubdPackWord(xneg, hi, lo, xe-m); ok {
						return r
					}
				} else if xneg == yneg {
					return ubdRoundFace128(xneg, p, xe-m, classBelowHalf, mode)
				} else {
					if cEq128(p, cPow10128(Precision128-1)) {
						p, m = cPow10128(Precision128), m+1
					}
					p, _ = cSub128(p, cPow10128(0))
					return ubdRoundFace128(xneg, p, xe-m, classAboveHalf, mode)
				}
			}
		}
		xc, yc = cFromU64128(xw), cFromU64128(yw)
	} else {
		xs, ys := x.Hi>>60 == UBDSpecialTag, y.Hi>>60 == UBDSpecialTag
		xneg, yneg = x.Hi&UBDSignHi != 0, y.Hi&UBDSignHi != 0
		if xs || ys {
			switch {
			case x.Hi>>59 == UBDNaNTag || y.Hi>>59 == UBDNaNTag:
				return ubdNaN2(x, y)
			case !xs:
				return ubdInf(yneg)
			case ys && xneg != yneg:
				return UBD128{Hi: UBDNaNHi} // the infinities cancel
			}
			return ubdInf(xneg)
		}
		xc, xe = coef128{Hi: x.Hi & UBDCoeffMaskHi, Lo: x.Lo}, int(int64(x.Hi)>>UBDExpShift)
		yc, ye = coef128{Hi: y.Hi & UBDCoeffMaskHi, Lo: y.Lo}, int(int64(y.Hi)>>UBDExpShift)
		if xe < ye {
			xneg, xc, xe, yneg, yc, ye = yneg, yc, ye, xneg, xc, xe
		}
	}

	exp, class := ye, classZero
	if gap := xe - ye; gap > 0 && !cIsZero128(xc) {
		// A swamped y (see addLong64).
		dx := cDigits128(xc)
		m := Precision128 - dx
		if s := gap - m - 1; s > 0 && !cIsZero128(yc) && (s >= Precision128 || cLt128(yc, cPow10128(s))) {
			p, class := cMulPow10128(xc, m), classBelowHalf
			near := p
			if xneg != yneg {
				class = classAboveHalf
				if cEq128(p, cPow10128(Precision128-1)) {
					m, s = m+1, s-1
					p = cPow10128(Precision128)
					near = p
				}
				p, _ = cSub128(p, cPow10128(0))
			}
			if s > 0 && (s >= Precision128 || cLt128(yc, cPow10128(s))) {
				if mode <= RoundTiesToAway || mode > Round05Up {
					return ubdRoundFace128(xneg, near, xe-m, classZero, mode)
				}
				return ubdRoundFace128(xneg, p, xe-m, class, mode)
			}
		}
		// An aligned y (see addLong64).
		if m := Precision128 - dx; gap > m {
			p := cMulPow10128(xc, m)
			q, c := cShift128(yc, gap-m)
			if xneg == yneg {
				p, _ = cAdd128(p, q)
				if c != classZero && !cGtMax128(p) {
					return ubdRoundFace128(xneg, p, xe-m, c, mode)
				}
				return ubdRound128(xneg, wide128{Lo: p}, xe-m, c, mode)
			}
			if c != classZero {
				q, c = cInc128(q), c.complement()
			}
			if p, _ = cSub128(p, q); !cLt128(p, cPow10128(Precision128-1)) {
				if c != classZero {
					return ubdRoundFace128(xneg, p, xe-m, c, mode)
				}
				return ubdRound128(xneg, wide128{Lo: p}, xe-m, c, mode)
			}
		}
		k := min(gap, addDigits128-dx)
		xc = cMulPow10128(xc, k)
		if k < gap {
			exp = xe - k
			yc, class = cShift128(yc, gap-k)
		}
	}

	neg := xneg
	var sum coef128
	if xneg == yneg {
		sum, _ = cAdd128(xc, yc)
	} else {
		if class != classZero {
			yc, class = cInc128(yc), class.complement()
		}
		var borrow bool
		sum, borrow = cSub128(xc, yc)
		switch {
		case borrow:
			var zero coef128
			sum, _ = cSub128(zero, sum)
			neg = !xneg
		case cIsZero128(sum):
			neg = mode == RoundTowardNegative // an exact cancellation
		}
	}
	return ubdRound128(neg, wide128{Lo: sum}, exp, class, mode)
}

// ubdUnpackWord is unpackWord128 on UBD: the sign, the coefficient and the
// (unbiased) exponent of a finite x whose coefficient is one word. A special
// has the 0x1F prefix in its coefficient's high word, so it is never one.
func ubdUnpackWord(x UBD128) (neg bool, coeff uint64, exp int, ok bool) {
	if x.Hi&UBDCoeffMaskHi != 0 {
		return
	}
	return x.Hi&UBDSignHi != 0, x.Lo, int(int64(x.Hi) >> UBDExpShift), true
}

// ubdRoundFace128 follows roundFace64 on UBD: the increment of the class at
// face value, the carry out of the largest coefficient, and the result
// packed into UBD.
func ubdRoundFace128(neg bool, q coef128, exp int, class digitClass, mode RoundingDirection) UBD128 {
	q = cAddU64128(q, roundInc(class, mode, neg, cOdd128(q), mode == Round05Up && cZeroOrFive128(q)))
	if cGtMax128(q) {
		q, exp = cPow10128(Precision128-1), exp+1
		if exp > MaxExp128 {
			return ubdOverflow128(neg, mode)
		}
	}
	return ubdPack128(neg, q, exp)
}

// ubdPack128 follows pack64 on UBD: the encoding of a coefficient and
// exponent that the rounding has put inside the format, and a panic
// otherwise, as pack64's.
func ubdPack128(neg bool, c coef128, exp int) UBD128 {
	if r, ok := ubdPackWord(neg, c.Hi, c.Lo, exp); ok {
		return r
	}
	panic(errRoundRange)
}

// ubdOverflow128 follows overflow64 on UBD: an infinity, or the largest
// finite value in a mode that rounds the overflow toward zero.
func ubdOverflow128(neg bool, mode RoundingDirection) UBD128 {
	if overflowsToInf(mode, neg) {
		return ubdInf(neg)
	}
	return ubdPack128(neg, cMax128(), MaxExp128)
}

// ubdRoundFinite128 follows roundFinite64 on UBD.
func ubdRoundFinite128(neg bool, c coef128, exp int, mode RoundingDirection, floor int) (UBD128, digitClass) {
	class := classZero
	if exp < floor {
		shift := floor - max(exp, floor-maxWideDigits)
		c, class = cShift128(c, shift)
		inc := roundInc(class, mode, neg, cOdd128(c), mode == Round05Up && cZeroOrFive128(c))
		if class == classZero {
			inc = 0
		}
		c = cAddU64128(c, inc)
		exp = floor
	}
	return ubdPack128(neg, c, exp), class
}

// ubdRound128 is ubdRoundStatus128 without the status, which no
// arithmetic entry reports. It inlines, so each caller still makes one
// call.
func ubdRound128(neg bool, p wide128, exp int, class digitClass, mode RoundingDirection) UBD128 {
	r, _ := ubdRoundFloor128(neg, p, exp, class, mode, MinExp128)
	return r
}

// ubdRoundStatus128 is ubdRoundFloor128 with floor MinExp128, the rounding
// of arithmetic, with its status, which UBDParse128 reports.
func ubdRoundStatus128(neg bool, p wide128, exp int, class digitClass, mode RoundingDirection) (UBD128, Status) {
	return ubdRoundFloor128(neg, p, exp, class, mode, MinExp128)
}

// ubdRoundFloor128 follows round64 on UBD with its floor, the least
// exponent of the result: MinExp128 for arithmetic, a quantum's exponent
// for QuoQuantize. The result is packed by ubdPack128 and an overflow by
// ubdOverflow128.
func ubdRoundFloor128(neg bool, p wide128, exp int, class digitClass, mode RoundingDirection, floor int) (UBD128, Status) {
	if class == classZero {
		var zero coef128
		if p.Hi == zero {
			if cIsZero128(p.Lo) {
				return ubdPack128(neg, zero, min(max(exp, floor), MaxExp128)), Exact
			}
			if exp <= MaxExp128 && floor <= MaxExp128 && !cGtMax128(p.Lo) {
				if exp >= floor {
					return ubdPack128(neg, p.Lo, exp), Exact
				}
				r, dropped := ubdRoundFinite128(neg, p.Lo, exp, mode, floor)
				st := Exact
				if dropped != classZero {
					st = Inexact
					if exp < Emin128 && (exp < Emin128-Precision128 || cDigits128(p.Lo)-1+exp < Emin128) {
						st |= Underflow
					}
				}
				return r, st
			}
		}
	}
	exp = min(max(exp, MinExp128-maxWideDigits-2), MaxExp128+Precision128+2)
	var d int
	narrow := cIsZero128(p.Hi)
	if narrow {
		d = cDigits128(p.Lo)
	} else {
		d = cLenFull128(p)
	}
	a := d - 1 + exp
	tiny := a < Emin128
	x := max(a-(Precision128-1), floor)
	s := exp - x
	var q coef128
	if s < 0 {
		var dropped digitClass
		if narrow {
			q, dropped = cShift128(p.Lo, -s)
		} else {
			q, dropped = cReduceClass128(p, -s)
		}
		class = dropped.withSticky(class != classZero)
	} else {
		q = cLo128(p)
	}
	if class == classZero {
		if s < 0 {
			exp = x
		}
		if exp > MaxExp128 {
			padded, overflow := cScale128(q, exp-MaxExp128)
			if overflow || cGtMax128(padded) {
				return ubdOverflow128(neg, mode), Inexact | Overflow
			}
			q, exp = padded, MaxExp128
		}
		return ubdPack128(neg, q, exp), Exact
	}
	if s > 0 {
		q = cMulPow10128(q, s)
	}
	q = cAddU64128(q, roundInc(class, mode, neg, cOdd128(q), mode == Round05Up && cZeroOrFive128(q)))
	if cGtMax128(q) {
		q, x = cPow10128(Precision128-1), x+1
	}
	if x > MaxExp128 {
		return ubdOverflow128(neg, mode), Inexact | Overflow
	}
	st := Inexact
	if tiny {
		st |= Underflow
	}
	return ubdPack128(neg, q, x), st
}

// ubdNaN2 follows nan64(x, y, y) on UBD: a signaling NaN first, else x's NaN,
// else y's, quieted. In UBD a NaN is quieted by clearing qExp's signaling
// bit, bit 58.
func ubdNaN2(x, y UBD128) UBD128 {
	sig := func(v UBD128) bool { return v.Hi>>58 == UBDSNaNTag }
	quiet := func(v UBD128) UBD128 { return UBD128{Lo: v.Lo, Hi: v.Hi &^ (1 << 58)} }
	if sig(x) || !sig(y) && x.Hi>>59 == UBDNaNTag {
		return quiet(x)
	}
	return quiet(y)
}

// ubdInf is the infinity of the sign neg.
func ubdInf(neg bool) UBD128 {
	if neg {
		return UBD128{Hi: UBDInfHi | UBDSignHi}
	}
	return UBD128{Hi: UBDInfHi}
}

// ubdPackWord packs a finite result, as packWord64 does for decimal64:
// false when the coefficient passes MaxCoeff128 or the exponent leaves the
// format.
func ubdPackWord(neg bool, hi, lo uint64, exp int) (UBD128, bool) {
	if hi > MaxCoeff128Hi || hi == MaxCoeff128Hi && lo > MaxCoeff128Lo || exp < MinExp128 || exp > MaxExp128 {
		return UBD128{}, false
	}
	h := uint64(int64(exp))<<UBDExpShift | hi
	if neg {
		h |= UBDSignHi
	}
	return UBD128{Lo: lo, Hi: h}, true
}

// The word path of the ties-to-even add and subtract entries adds two finite
// operands whose coefficients are one word each, so that their high words
// hold only qExp and the sign, when their exponents are at most maxWordGap
// apart: the exact sum at the smaller exponent, the preferred one. A sum past
// MaxCoeff128, which must round, and exponents further apart go to
// ubdAddLong128, whose word path this is. It is the first thing both entries
// do, written into each (it was ubdAddWordTTE, called from them, until
// 2026-11-27: with that call, a word pair took the entry's frame, its
// spills and a second call; P-fin MIX, money amounts at level 1, 2.67 ns).
//
// Three paths, in the order of how common they are in money arithmetic:
//
//   - One exponent and one sign, a sum of amounts: an add and its carry.
//     This is a branch, and it must be: a running total waits for each sum,
//     and with the sum chosen by masks (the third path) it took 4.82 ns a
//     step against 2.39 (and BID's 3.72); operands of mixed sign, which
//     mispredict it, take 2.67 against 2.21 that way.
//   - One exponent and opposite signs, a difference: both differences, and
//     the one that did not borrow chosen by a select, not a branch, since
//     x - y of random positive amounts goes either way half the time (a
//     branch there took 5.89 ns). A running balance that stays positive
//     takes 2.39 ns a step.
//   - Exponents up to maxWordGap apart: the operand with the larger exponent
//     scaled, and the other added or subtracted, each chosen by a branch, as
//     in ubdAddLong128, and a difference that goes negative negated by a
//     select, its magnitude then below 2^64. These are most of what reaches
//     the kernel at -d=decimalinline=2, whose inline path takes one exponent and
//     one sign. With the operand and the operation chosen by masks instead,
//     tax_preparation's FED program at level 2 was 3.5% slower than before
//     this word path existed; with branches, 4.4% faster. (An amount and a
//     rate, 2.52 ns against 3.52; a running total at either of two
//     exponents at random, 3.49 against 4.50 a step.)
//
// (Apple M3 Pro, BenchmarkUBDKernel, rows money, cents10neg, gap2, mixexp,
// Sub and the AddChain and SubChain rows.) An exact zero is the operands' sign when they
// agree and +0 when they differ, as rounding to nearest gives (IEEE 754-2019
// clause 6.3). The same one-exponent branch in ubdCmpWord was set aside: on
// operands of one exponent or two apart at random a compare took 50%
// longer.
//
// ubdAddTTE128, the add entry the compiler calls, starts with the word path
// and then adds, to nearest with ties to even, finite operands of which one at
// least has a coefficient of two words. The path is written into the entry
// so that an add past the word path is one call with one frame. Every other
// operand, and a result the path does not encode, goes to ubdAddLong128.
// The operands' signs are bit 49 and their exponents unbiased, and the
// result packs into UBD. A special has the 0x1F prefix in its coefficient's
// high word, so it is never a word pair, and the tag test sends it on.
//
// The method is addSlow64's in two words. The operand with the larger
// exponent, a, is chosen by a mask and scaled up by the m places that its
// digit count leaves, at most to the exponent of the other, b. If that
// reaches the exponent of b the sum is exact, p ± b at that exponent.
// Otherwise b loses its d lowest digits and the sum has the 34 digits of p:
// b is biased by half of 10^d before it is divided, so the quotient is
// b / 10^d rounded half up and the remainder is zero exactly on a tie, which
// an adjustment of one sends to the even neighbour. A sum that carries into
// a 35th digit loses one more place (addCarry128). A rounded difference at
// or below 10^33 has lost its leading digit and needs the digits of b that
// the division dropped: with at most four of them the exact difference fits
// two words and is rounded to its own length, and ubdAddLong128 takes the
// rest.
func ubdAddTTE128(x, y UBD128) UBD128 {
	const mode = RoundTiesToEven
	if (x.Hi|y.Hi)&UBDCoeffMaskHi == 0 {
		xh, xl, yh, yl := x.Hi, x.Lo, y.Hi, y.Lo
		if (xh^yh)>>UBDSignShift == 0 {
			// One exponent and one sign: the usual sum, an add and its carry.
			lo, c := bits.Add64(xl, yl, 0)
			return UBD128{Lo: lo, Hi: xh | c}
		}
		if (xh^yh)>>UBDExpShift == 0 {
			// One exponent, opposite signs: both differences, and the one
			// that did not borrow, chosen by a select.
			d, b := bits.Sub64(xl, yl, 0)
			if b != 0 {
				d = yl - xl
			}
			sign := (xh>>UBDSignShift ^ b) & b2u(d != 0)
			return UBD128{Lo: d, Hi: xh&^UBDSignHi | sign<<UBDSignShift}
		}
		// a is the operand with the larger exponent, b the other, whose
		// exponent is the result's. Which it is goes with the data's kind
		// (an amount and a rate), so it is a branch.
		ah, al, bh, bl := xh, xl, yh, yl
		if int64(xh) < int64(yh) { // qExp is the high word's top bits
			ah, al, bh, bl = yh, yl, xh, xl
		}
		gap := uint64(int64(ah)>>UBDExpShift - int64(bh)>>UBDExpShift)
		if gap > uint64(maxWordGap) {
			return ubdAddLong128(x, y, RoundTiesToEven)
		}
		hi, lo := bits.Mul64(al, pow10tab64[gap])
		sign := ah >> UBDSignShift & 1
		if (ah^bh)&UBDSignHi == 0 {
			var c uint64
			lo, c = bits.Add64(lo, bl, 0)
			hi += c
		} else {
			// a × 10^gap - b, negative only when a × 10^gap is below 2^64:
			// both differences, and the one that did not borrow selected.
			d, b := bits.Sub64(lo, bl, 0)
			var bw uint64
			hi, bw = bits.Sub64(hi, 0, b)
			lo = d
			if bw != 0 {
				lo, hi, sign = -d, 0, sign^1 // b's magnitude, below 2^64, the larger
			}
			sign &= b2u(hi|lo != 0) // an exact zero is +0
		}
		_, bw := bits.Sub64(MaxCoeff128Lo, lo, 0)
		_, bw = bits.Sub64(MaxCoeff128Hi, hi, bw)
		if bw != 0 {
			return ubdAddLong128(x, y, RoundTiesToEven)
		}
		return UBD128{Lo: lo, Hi: bh&^(UBDSignHi|UBDCoeffMaskHi) | sign<<UBDSignShift | hi}
	}
	if x.Hi>>60 == UBDSpecialTag || y.Hi>>60 == UBDSpecialTag || mode > RoundTiesToAway {
		return ubdAddLong128(x, y, mode)
	}
	xhi, yhi := x.Hi&UBDCoeffMaskHi, y.Hi&UBDCoeffMaskHi
	if (x.Hi^y.Hi)>>UBDExpShift == 0 {
		if (x.Hi^y.Hi)&UBDSignHi == 0 {
			// One exponent and one sign, the running total of amounts
			// past 2^64: the sum of the coefficients, exact if it does not
			// pass MaxCoeff128, under the operands' exponent and sign (17-
			// to 19-digit amounts at one exponent, a running total: 6.25
			// ns against BID's 5.33 through the general path below).
			lo, c := bits.Add64(x.Lo, y.Lo, 0)
			hi := xhi + yhi + c
			_, bw := bits.Sub64(MaxCoeff128Lo, lo, 0)
			if _, bw = bits.Sub64(MaxCoeff128Hi, hi, bw); bw == 0 {
				return UBD128{Lo: lo, Hi: x.Hi&^UBDCoeffMaskHi | hi}
			}
		} else {
			// One exponent, opposite signs: the two-word difference,
			// negated by selects when it borrows, since x - y goes either
			// way for random amounts, and the sign flipped then. Its
			// magnitude is at most the larger operand's, so it is exact:
			// no digit count and no MaxCoeff128 check. An exact
			// cancellation is +0. (These pairs took the gap path below at
			// a gap of 0: a digit count, a multiply by 10^0 and the bound
			// checks. The exponents are compared first so that a pair at
			// two exponents still takes one test to reach that path.)
			lo, b := bits.Sub64(x.Lo, y.Lo, 0)
			hi, bw := bits.Sub64(xhi, yhi, b)
			m := -bw // all ones when y's magnitude was the larger
			nlo, nb := bits.Sub64(0, lo, 0)
			nhi, _ := bits.Sub64(0, hi, nb)
			lo, hi = lo&^m|nlo&m, hi&^m|nhi&m
			sign := (x.Hi ^ bw<<UBDSignShift) & UBDSignHi
			if hi|lo == 0 {
				sign = 0
			}
			return UBD128{Lo: lo, Hi: x.Hi>>UBDExpShift<<UBDExpShift | sign | hi}
		}
	}
	xe, ye := int(int64(x.Hi)>>UBDExpShift), int(int64(y.Hi)>>UBDExpShift)
	// a is the operand with the larger exponent, x if they are equal.
	sw := uint64(int64(xe-ye) >> 63) // all ones when y has the larger
	th, tl := (xhi^yhi)&sw, (x.Lo^y.Lo)&sw
	a := Uint128{Hi: xhi ^ th, Lo: x.Lo ^ tl}
	b := Uint128{Hi: yhi ^ th, Lo: y.Lo ^ tl}
	gap := int((uint64(xe-ye) ^ sw) - sw)
	exp := ye + int(uint64(xe-ye)&sw) // the smaller exponent
	sub := (x.Hi ^ y.Hi) >> 49 & 1    // 1 when the signs differ
	neg := (x.Hi^(x.Hi^y.Hi)&sw)>>49&1 != 0
	da := cDigits128(a)
	if uint(da-1) >= Precision128 || u128GtMaxCoeff(b) {
		return ubdAddLong128(x, y, mode)
	}
	m := Precision128 - da
	d := gap - m
	var s Uint128
	if d <= 0 {
		p := u128MulLow(a, pow10tab128[gap])
		if sub == 0 {
			s, _ = u128Add(p, b)
			if u128GtMaxCoeff(s) {
				s, exp = addCarry128(s, false, mode), exp+1
			}
		} else {
			var borrow uint64
			s, borrow = u128Sub(p, b)
			if borrow != 0 {
				s, _ = u128Sub(Uint128{}, s)
				neg = !neg
			}
			if s == (Uint128{}) {
				neg = false
			}
		}
	} else {
		p := u128MulLow(a, pow10tab128[m])
		exp += d
		var q, rb, half Uint128
		rb.Lo = 1
		if d <= Precision128 {
			pd := &pow10tab128[d]
			half = u128Shr(*pd, 1)
			t, _ := u128Add(b, half)
			rm := &recip10tab128[d].t
			h00, _ := bits.Mul64(t.Lo, rm.Lo)
			h01, l01 := bits.Mul64(t.Lo, rm.Hi)
			h10, l10 := bits.Mul64(t.Hi, rm.Lo)
			h11, l11 := bits.Mul64(t.Hi, rm.Hi)
			mid, c1 := bits.Add64(h00, l01, 0)
			_, c2 := bits.Add64(mid, l10, 0)
			q.Lo, c1 = bits.Add64(l11, h01, c1)
			q.Hi = h11 + c1
			q.Lo, c2 = bits.Add64(q.Lo, h10, c2)
			q.Hi += c2
			ph, pl := bits.Mul64(q.Lo, pd.Lo)
			ph += q.Lo*pd.Hi + q.Hi*pd.Lo
			var bw uint64
			rb.Lo, bw = bits.Sub64(t.Lo, pl, 0)
			rb.Hi, _ = bits.Sub64(t.Hi, ph, bw)
			if !u128Lt(rb, *pd) {
				q, _ = u128Add(q, Uint128{Lo: 1})
				rb, _ = u128Sub(rb, *pd)
			}
		}
		tie := uint64(0)
		if rb == (Uint128{}) {
			tie = 1
		}
		if sub == 0 {
			s, _ = u128Add(p, q)
			if u128GtMaxCoeff(s) {
				t := s
				if d <= Precision128 && u128Lt(rb, half) {
					t, _ = u128Sub(s, Uint128{Lo: 1})
				}
				s, exp = addCarry128(t, d > Precision128 || rb != half, mode), exp+1
			} else if mode == RoundTiesToEven {
				s.Lo &^= tie
			}
		} else {
			s, _ = u128Sub(p, q)
			up := tie
			if mode == RoundTiesToEven {
				up &= s.Lo
			}
			s, _ = u128Add(s, Uint128{Lo: up})
			if !u128Lt(pow10tab128[Precision128-1], s) {
				const spare = len(pow10tab128) - 1 - Precision128
				if d > spare {
					return ubdAddLong128(x, y, mode)
				}
				s, _ = u128Sub(u128MulLow(a, pow10tab128[gap]), b)
				exp -= d
				if j := cDigits128(s) - Precision128; j > 0 {
					t, _ := u128Add(s, u128Shr(pow10tab128[j], 1))
					var r Uint128
					s, r = divPow10Recip128(t, j)
					if r == (Uint128{}) && mode == RoundTiesToEven {
						s.Lo &^= 1
					}
					exp += j
				}
			}
		}
	}
	if r, ok := ubdPackWord(neg, s.Hi, s.Lo, exp); ok {
		return r
	}
	return ubdAddLong128(x, y, mode)
}

// ubdSubTTE128, the subtract entry the compiler calls, is ubdAddTTE128 of x
// and y with y's sign flipped (unless y is a NaN, as in ubdSubSlow128), its
// body written in again so that a subtract is one call and one frame, where
// one past the word path was this entry and then ubdAddTTE128. The two
// bodies stay the same after the flip (TestUBDSubTTEMatchesAdd).
func ubdSubTTE128(x, y UBD128) UBD128 {
	if y.Hi>>59 != UBDNaNTag {
		y.Hi ^= UBDSignHi
	}
	const mode = RoundTiesToEven
	if (x.Hi|y.Hi)&UBDCoeffMaskHi == 0 {
		xh, xl, yh, yl := x.Hi, x.Lo, y.Hi, y.Lo
		if (xh^yh)>>UBDSignShift == 0 {
			// One exponent and one sign: the usual sum, an add and its carry.
			lo, c := bits.Add64(xl, yl, 0)
			return UBD128{Lo: lo, Hi: xh | c}
		}
		if (xh^yh)>>UBDExpShift == 0 {
			// One exponent, opposite signs: both differences, and the one
			// that did not borrow, chosen by a select.
			d, b := bits.Sub64(xl, yl, 0)
			if b != 0 {
				d = yl - xl
			}
			sign := (xh>>UBDSignShift ^ b) & b2u(d != 0)
			return UBD128{Lo: d, Hi: xh&^UBDSignHi | sign<<UBDSignShift}
		}
		// a is the operand with the larger exponent, b the other, whose
		// exponent is the result's. Which it is goes with the data's kind
		// (an amount and a rate), so it is a branch.
		ah, al, bh, bl := xh, xl, yh, yl
		if int64(xh) < int64(yh) { // qExp is the high word's top bits
			ah, al, bh, bl = yh, yl, xh, xl
		}
		gap := uint64(int64(ah)>>UBDExpShift - int64(bh)>>UBDExpShift)
		if gap > uint64(maxWordGap) {
			return ubdAddLong128(x, y, RoundTiesToEven)
		}
		hi, lo := bits.Mul64(al, pow10tab64[gap])
		sign := ah >> UBDSignShift & 1
		if (ah^bh)&UBDSignHi == 0 {
			var c uint64
			lo, c = bits.Add64(lo, bl, 0)
			hi += c
		} else {
			// a × 10^gap - b, negative only when a × 10^gap is below 2^64:
			// both differences, and the one that did not borrow selected.
			d, b := bits.Sub64(lo, bl, 0)
			var bw uint64
			hi, bw = bits.Sub64(hi, 0, b)
			lo = d
			if bw != 0 {
				lo, hi, sign = -d, 0, sign^1 // b's magnitude, below 2^64, the larger
			}
			sign &= b2u(hi|lo != 0) // an exact zero is +0
		}
		_, bw := bits.Sub64(MaxCoeff128Lo, lo, 0)
		_, bw = bits.Sub64(MaxCoeff128Hi, hi, bw)
		if bw != 0 {
			return ubdAddLong128(x, y, RoundTiesToEven)
		}
		return UBD128{Lo: lo, Hi: bh&^(UBDSignHi|UBDCoeffMaskHi) | sign<<UBDSignShift | hi}
	}
	if x.Hi>>60 == UBDSpecialTag || y.Hi>>60 == UBDSpecialTag || mode > RoundTiesToAway {
		return ubdAddLong128(x, y, mode)
	}
	xhi, yhi := x.Hi&UBDCoeffMaskHi, y.Hi&UBDCoeffMaskHi
	if (x.Hi^y.Hi)>>UBDExpShift == 0 {
		if (x.Hi^y.Hi)&UBDSignHi == 0 {
			// One exponent and one sign, the running total of amounts
			// past 2^64: the sum of the coefficients, exact if it does not
			// pass MaxCoeff128, under the operands' exponent and sign (17-
			// to 19-digit amounts at one exponent, a running total: 6.25
			// ns against BID's 5.33 through the general path below).
			lo, c := bits.Add64(x.Lo, y.Lo, 0)
			hi := xhi + yhi + c
			_, bw := bits.Sub64(MaxCoeff128Lo, lo, 0)
			if _, bw = bits.Sub64(MaxCoeff128Hi, hi, bw); bw == 0 {
				return UBD128{Lo: lo, Hi: x.Hi&^UBDCoeffMaskHi | hi}
			}
		} else {
			// One exponent, opposite signs: the two-word difference,
			// negated by selects when it borrows, since x - y goes either
			// way for random amounts, and the sign flipped then. Its
			// magnitude is at most the larger operand's, so it is exact:
			// no digit count and no MaxCoeff128 check. An exact
			// cancellation is +0. (These pairs took the gap path below at
			// a gap of 0: a digit count, a multiply by 10^0 and the bound
			// checks. The exponents are compared first so that a pair at
			// two exponents still takes one test to reach that path.)
			lo, b := bits.Sub64(x.Lo, y.Lo, 0)
			hi, bw := bits.Sub64(xhi, yhi, b)
			m := -bw // all ones when y's magnitude was the larger
			nlo, nb := bits.Sub64(0, lo, 0)
			nhi, _ := bits.Sub64(0, hi, nb)
			lo, hi = lo&^m|nlo&m, hi&^m|nhi&m
			sign := (x.Hi ^ bw<<UBDSignShift) & UBDSignHi
			if hi|lo == 0 {
				sign = 0
			}
			return UBD128{Lo: lo, Hi: x.Hi>>UBDExpShift<<UBDExpShift | sign | hi}
		}
	}
	xe, ye := int(int64(x.Hi)>>UBDExpShift), int(int64(y.Hi)>>UBDExpShift)
	// a is the operand with the larger exponent, x if they are equal.
	sw := uint64(int64(xe-ye) >> 63) // all ones when y has the larger
	th, tl := (xhi^yhi)&sw, (x.Lo^y.Lo)&sw
	a := Uint128{Hi: xhi ^ th, Lo: x.Lo ^ tl}
	b := Uint128{Hi: yhi ^ th, Lo: y.Lo ^ tl}
	gap := int((uint64(xe-ye) ^ sw) - sw)
	exp := ye + int(uint64(xe-ye)&sw) // the smaller exponent
	sub := (x.Hi ^ y.Hi) >> 49 & 1    // 1 when the signs differ
	neg := (x.Hi^(x.Hi^y.Hi)&sw)>>49&1 != 0
	da := cDigits128(a)
	if uint(da-1) >= Precision128 || u128GtMaxCoeff(b) {
		return ubdAddLong128(x, y, mode)
	}
	m := Precision128 - da
	d := gap - m
	var s Uint128
	if d <= 0 {
		p := u128MulLow(a, pow10tab128[gap])
		if sub == 0 {
			s, _ = u128Add(p, b)
			if u128GtMaxCoeff(s) {
				s, exp = addCarry128(s, false, mode), exp+1
			}
		} else {
			var borrow uint64
			s, borrow = u128Sub(p, b)
			if borrow != 0 {
				s, _ = u128Sub(Uint128{}, s)
				neg = !neg
			}
			if s == (Uint128{}) {
				neg = false
			}
		}
	} else {
		p := u128MulLow(a, pow10tab128[m])
		exp += d
		var q, rb, half Uint128
		rb.Lo = 1
		if d <= Precision128 {
			pd := &pow10tab128[d]
			half = u128Shr(*pd, 1)
			t, _ := u128Add(b, half)
			rm := &recip10tab128[d].t
			h00, _ := bits.Mul64(t.Lo, rm.Lo)
			h01, l01 := bits.Mul64(t.Lo, rm.Hi)
			h10, l10 := bits.Mul64(t.Hi, rm.Lo)
			h11, l11 := bits.Mul64(t.Hi, rm.Hi)
			mid, c1 := bits.Add64(h00, l01, 0)
			_, c2 := bits.Add64(mid, l10, 0)
			q.Lo, c1 = bits.Add64(l11, h01, c1)
			q.Hi = h11 + c1
			q.Lo, c2 = bits.Add64(q.Lo, h10, c2)
			q.Hi += c2
			ph, pl := bits.Mul64(q.Lo, pd.Lo)
			ph += q.Lo*pd.Hi + q.Hi*pd.Lo
			var bw uint64
			rb.Lo, bw = bits.Sub64(t.Lo, pl, 0)
			rb.Hi, _ = bits.Sub64(t.Hi, ph, bw)
			if !u128Lt(rb, *pd) {
				q, _ = u128Add(q, Uint128{Lo: 1})
				rb, _ = u128Sub(rb, *pd)
			}
		}
		tie := uint64(0)
		if rb == (Uint128{}) {
			tie = 1
		}
		if sub == 0 {
			s, _ = u128Add(p, q)
			if u128GtMaxCoeff(s) {
				t := s
				if d <= Precision128 && u128Lt(rb, half) {
					t, _ = u128Sub(s, Uint128{Lo: 1})
				}
				s, exp = addCarry128(t, d > Precision128 || rb != half, mode), exp+1
			} else if mode == RoundTiesToEven {
				s.Lo &^= tie
			}
		} else {
			s, _ = u128Sub(p, q)
			up := tie
			if mode == RoundTiesToEven {
				up &= s.Lo
			}
			s, _ = u128Add(s, Uint128{Lo: up})
			if !u128Lt(pow10tab128[Precision128-1], s) {
				const spare = len(pow10tab128) - 1 - Precision128
				if d > spare {
					return ubdAddLong128(x, y, mode)
				}
				s, _ = u128Sub(u128MulLow(a, pow10tab128[gap]), b)
				exp -= d
				if j := cDigits128(s) - Precision128; j > 0 {
					t, _ := u128Add(s, u128Shr(pow10tab128[j], 1))
					var r Uint128
					s, r = divPow10Recip128(t, j)
					if r == (Uint128{}) && mode == RoundTiesToEven {
						s.Lo &^= 1
					}
					exp += j
				}
			}
		}
	}
	if r, ok := ubdPackWord(neg, s.Hi, s.Lo, exp); ok {
		return r
	}
	return ubdAddLong128(x, y, mode)
}

// addCarry128 rounds to nearest a sum t of 35 digits, with below saying
// whether anything non-zero lay under it, to the 34 digits that are left
// when its last digit u goes: up when u is above five, or is five with
// something below it, and on a tie (five, nothing below) to the even
// neighbour or away from zero as mode says.
func addCarry128(t Uint128, below bool, mode RoundingDirection) Uint128 {
	q, u := divPow10Recip128(t, 1)
	// The digit that goes is as good as random, so the decision is
	// arithmetic: u + 3 reaches 8 when u is five or more and 9 when it
	// is six or more, and a five counts as a six when the tie goes up.
	tieUp := q.Lo & 1
	if below || mode == RoundTiesToAway {
		tieUp = 1
	}
	_, five := bits.Sub64(4, u.Lo, 0) // 1 when u >= 5
	_, six := bits.Sub64(5, u.Lo, 0)  // 1 when u >= 6
	q, _ = u128Add(q, Uint128{Lo: six | five&tieUp})
	return q
}
