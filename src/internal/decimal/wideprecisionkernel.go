// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decimal

import (
	"math"
	"math/bits"
)

// This file holds the wide-precision kernel of the trigonometric and
// hyperbolic functions: binary floating point of 6, then 12, words
// (wideprecisionarithmetic.go), for the results the fixed-point paths
// (fixedpointtrig.go, fixedpointhyperbolic.go) cannot decide. It is slow,
// simple and right. Each operation is right to a few last bits, and
// wideSafe leaves 80 bits for all of them. A result here is never exact:
// the callers decide the exact ones first.
//
// It is decimal128-c's (core/src/WidePrecisionKernel.c,
// core/src/WidePrecisionKernelBody.h and core/src/WidePrecisionTables.h,
// 853412f, 6ac464c, 7cc87a7), from decimal128-c-libbid 648b420
// (src/bid_wide.c, src/bid_wide_impl.h), which checks it against a
// 20,000-bit oracle: exp, ln, the rounding test, the hyperbolic
// functions, the trigonometric functions and their inverses (the angle of
// a point), to which decimal128-c adds the half-revolution forms.

// A wideHyperbolic names a hyperbolic function.
type wideHyperbolic int

const (
	wideSinh wideHyperbolic = iota
	wideCosh
	wideTanh
	wideAsinh
	wideAcosh
	wideAtanh
)

// A wideTrigPi names a half-revolution kernel: sin, cos, tan or cot of
// pi g, for g in (0, 1/4] after the exact reduction of trigonometric.go.
type wideTrigPi int

const (
	wideSinPi wideTrigPi = iota
	wideCosPi
	wideTanPi
	wideCotPi
)

// A wideTrig names sin, cos or tan.
type wideTrig int

const (
	wideSin wideTrig = iota
	wideCos
	wideTan
)

// A wideArc names an angle of wideAngle.
type wideArc int

const (
	wideAtan2 wideArc = iota
	wideAsin
	wideAcos
)

// wideLn2 is ln 2 with 768 fraction bits, 12 words, the top bit of the
// last word set: decimal128-c-libbid 648b420 src/bid_wide_tables.h.
var wideLn2 = [12]uint64{
	0x256fa0ec7657f74b, 0xb9ea9bc3b136603b, 0x1acbda11317c387e, 0x3e96ca16224ae8c5,
	0x27573b291169b825, 0xed2eae35c1382144, 0x559552fb4afa1b10, 0xe7b876206debac98,
	0x8a0d175b8baafa2b, 0x40f343267298b62d, 0xc9e3b39803f2f6af, 0xb17217f7d1cf79ab}

// widePi is pi/4 with 768 fraction bits (pi with the exponent 2), 12
// words.
var widePi = [12]uint64{
	0xee386bfb5a899fa6, 0x0bff5cb6f406b7ed, 0xf44c42e9a637ed6b, 0xe485b576625e7ec6,
	0x4fe1356d6d51c245, 0x302b0a6df25f1437, 0xef9519b3cd3a431b, 0x514a08798e3404dd,
	0x020bbea63b139b22, 0x29024e088a67cc74, 0xc4c6628b80dc1cd1, 0xc90fdaa22168c234,
}

// wideInvPiWords is the length of wideInvPi.
const wideInvPiWords = 338

// wideInvPi is 1/pi in 338 words (21,632 fraction bits), for the
// reduction of sin, cos and tan of any decimal128: the multiply keeps the
// window of it that matters (wideTurns), and the fixed-point path the top
// 8 words (trigInvPi).
var wideInvPi = [wideInvPiWords]uint64{
	0xb8f15baad4c53e00, 0xaa99f8531eda1ccc, 0xc93a49a71c05497b, 0x3c71553b2867f0aa,
	0x7e4fd2fb951c4e34, 0x1361183878020a09, 0x42cb4bb595648fc5, 0x8f0de886da69c34f,
	0x405005b95188ae2f, 0x5325ee01615f09df, 0xcac711a49bcc1afa, 0xb0f11bf8d1104f7f,
	0xe31a1ab3136ada18, 0x748ec903e8a25751, 0x6860e4b02b8c975b, 0x26a87e1afad76ad1,
	0xe518c10a5ab6f4ff, 0x6dcf3b7adcd78ae7, 0x64098a42fce95fdd, 0xaf9a29f15ad564d7,
	0xeb21a7ec8e6fa2a1, 0x282debe40670ca35, 0x37ec8b18d8dfe5da, 0x67f3f83a01ea6b02,
	0x317d3d8b7a6cd315, 0x58994b2e7fa81b31, 0xd62cae2aef10961c, 0x9297a5e3dc52c8bf,
	0xba0ad0eab591b7fb, 0x98028d7810d04fe5, 0x73c9e7eab54796b9, 0x4372b546e1a1b118,
	0xe2b60198db9dc5fc, 0x0f6a82f4cc23a1cf, 0xf56458e564b59bf9, 0xb51cfc7518cf1c0e,
	0x0526ef7f2b880841, 0x533b424ab28f55cf, 0x77061097f9aeb6c4, 0xb02b56d5eb17b24b,
	0xb88e8a2434c8a406, 0x135e22aaf3ac2e5a, 0x9a392333bd0d09cf, 0x0586d2e73fac560c,
	0xf404d7c8a486b9ef, 0xf35906aadda89bbc, 0xfb0cec41c60e330c, 0xfcd9b892d39116fd,
	0x706017077e20505d, 0xecb76173ebaab182, 0x2428ae9697a74aaa, 0x2bf100cb78f41cdf,
	0x5e2f2e6753844a6e, 0x20d377518c3bad13, 0xb9edb0da7f119f36, 0x97d4d82879eefcfa,
	0x995d7c243396468d, 0xea2cbdc6152241f9, 0x75b20ee85dd1f2ac, 0x3945dee770b070a1,
	0x48cc167d988d8d04, 0x5564973274432b98, 0x789a9de3520d2568, 0x92a4b6d97132592f,
	0xc84a6fc988e85a15, 0x23e06a968f8cd6e9, 0xdf85e11a913a3f51, 0xfc31739df9479cda,
	0x9d4ea009e8660df2, 0x470b19da9dd8c40e, 0x1c9ec75291d51983, 0xd4a7ec5700f330da,
	0x128f3f9f6c4ba75d, 0xa3fbd4ca61d569c9, 0xbf4518dd9b2c4adb, 0x30296e9a7c2b1d75,
	0xa39385d5e1d39a5d, 0x53a59c7e2675595d, 0xc4d94af9b25478d7, 0x26ac80c038f0709f,
	0x9a003b80692afa7e, 0x412e1935ad93a376, 0xb6f6b93d469cd4dc, 0x1b0b4f9d6250d141,
	0xdaeb6fc130eecb01, 0xa6bf37a88cd2d5fc, 0xab0a047890954eda, 0x3f195c87c77ad3f3,
	0x654c2731c13811be, 0x67345a7684904fa2, 0xb48cca4d4a94d414, 0xee28d231ee93eef0,
	0xd1b2d8c99e85be5e, 0x134533fbdfc90695, 0x3dedf2e11d62757a, 0x1344449e3c726254,
	0x150d1640095fa1c8, 0xca3c9643b0883da6, 0x62a3b121c29dc310, 0xe9e7e287d72d6dc3,
	0x452ce295fd4a62e0, 0x7da4f4ab7fe5078e, 0x9cf371c4ea4f72a0, 0x84372cc31510c1a3,
	0x7b2a91c415aadd20, 0x2f5233bdbd565d51, 0xa175b3efceff2fea, 0x4fa02aa3ee1d3a70,
	0x10a5413d90e7cc6e, 0xcba6441b68fcd9c9, 0x02b4f85932d3c43f, 0xa8d899cc876bd4a4,
	0x9c13414df3e55206, 0x569c6e49b3d5742a, 0x2b573cf29b114491, 0xe02a4f7d4327fe03,
	0x1610ebf9accc3d6c, 0xeeee8e16d08c57a3, 0xe341a8881f6c2438, 0x0be4cdac30de2bf0,
	0x6ecdc733f799c95c, 0x775e1a662ef4302f, 0xdafa7ae5fe16de1a, 0x1377291f8788bf88,
	0xdc380d324ab4b02d, 0x2a956b63604b0c85, 0x29c64ca766112a6e, 0xb5257dec0e17c25a,
	0x109c646c8d857e40, 0x77e49a97309c97a2, 0x426a74d4da7e68f7, 0xfa70b69dc7164371,
	0x1f662f88a505fefd, 0xdc906b552f35ce15, 0x2bb7c4ab1671e74c, 0x5a07666796c4891a,
	0x9b62ca2b546c5ad4, 0x4be213d418e1b778, 0x6c89ecf65cdd45fe, 0xdf7efef7a2ab1b3f,
	0x333f0b1480bb3d4f, 0x3a160a86860c40ca, 0x125d3a303ef2c56c, 0x64daa8805b86d971,
	0xe354e7fbefb994dd, 0xceb766bdb91f3508, 0x8449ba2ebe5956b5, 0xfff13537637ed860,
	0x1ac8b7e2f00446eb, 0xfe94f9eb73e53e11, 0x07211f0e43e230f4, 0x6349372e975676a2,
	0x0c232fbaaafadee9, 0xb489ed781e1d5d23, 0xe1cbd26a2c3be2f1, 0x323e6c324d98df6c,
	0xa764656b20f9f46f, 0x3dee036622f07d14, 0xb94a9d83519aa060, 0x59242aa8877d8f61,
	0xb58380d658466860, 0x6f64fab05f88b2a6, 0x40009066436eb8db, 0x2fabd2589f8a4a9c,
	0xe3fa46a686d31d10, 0x27de7c16cc2d6bca, 0xa7b5345415252d62, 0x44bdff7982cf5fdc,
	0x43957eed5b12b59a, 0xb2058a46a0cb6f5f, 0x8013f80a3fc303f0, 0x652e35040baa972a,
	0xe0edcdde8bd5c0d1, 0x7cda65ed08e85f3e, 0x9069d159852e97a1, 0x16a046d066a7ccd2,
	0x34c7bbff93c00186, 0x846a58f510fb8b72, 0xe1d90e9b1950d25b, 0xb709f2182ed49742,
	0xa85bea8f627899af, 0x702b3580a94c9baa, 0x0931422e5ca4b0b8, 0x02d06ead23b790e9,
	0x7eb65fd100527236, 0xb092e73864dc6598, 0xc20b6f982196e39a, 0x9cb3caaddf98a46b,
	0x5ea6d7f3d9b736c7, 0x1419b3b0c30c1575, 0x0ab742ffc3fe839f, 0x3b727e548338401f,
	0xfd7f6dc4fedf44b6, 0x95090b16dbee7ef2, 0x83ed07553b50acbd, 0xdb5a1694bf4025d3,
	0xcd578049a9d6822b, 0xe3c85b6d951d12d1, 0x6ede2e1fb6ef680f, 0xfa406317f8564d76,
	0xd6e1ed2443502efb, 0x6896f8d8e0ccc63b, 0x5d335567e7bb0e81, 0x75f7ac254ddbed62,
	0xc4a9d36371373780, 0xbb7c918245bdb90b, 0xe0e9079f85e6bc2d, 0x998d55785432a7d2,
	0x74a127525f09da91, 0x599ec78dab84e69b, 0x8203117d0ef26cd2, 0x184055fb46330ae5,
	0xfcb579df3aefc994, 0x94dfab2b9d7fa3dc, 0x3326b25b82f69832, 0x8aefd0d7006d7d86,
	0xb41bedfe55d0d718, 0xef318cf7c63b2945, 0x54f34a4955b4216e, 0xe352e527669bd39b,
	0x2de1ec62497aa5d6, 0x98b683da1c8a9006, 0x81fb7804c62015cc, 0xce3d16cbab60419f,
	0x76d789132e26e136, 0x07551d28e1518ed7, 0xbb41b2199d848d4a, 0x916dd50a05179344,
	0x6913baa4fb5b75dd, 0xdcc4e3dea0080279, 0x0c2c8ad2b15de5b0, 0x3625ffed87c81c3b,
	0x4908886c7407d7c0, 0x9b8ad0402e49c02d, 0x6ef3db8b9def8415, 0xef2098ce9cc94638,
	0x9fd1feca21c64306, 0x331ef03241eecbcb, 0x93fe005438f524e1, 0x52024a03bbb81879,
	0x4844ecc42839165f, 0x5666632a0a56b571, 0xb5a4dd138e94b4cb, 0xda62bb750bfcc3be,
	0x4e8393a8022eed9d, 0x8485b4fa956ab30a, 0x2dea38a7372a22e0, 0x886c369924193aa6,
	0xc4c294a92ae0321b, 0xd92f9f6e81aea03f, 0x99cc103f25fab431, 0x48da28a9e8f90567,
	0x37778b4fd34a477b, 0x126b5ed33efbb924, 0x77164855238173ba, 0x98008606b40425ac,
	0x1298c69cba7b8e02, 0x2ec6dc0acf84f2de, 0x24365233a1393899, 0x1b2faf877eddda4d,
	0x73714b98ccb5f6c4, 0xa0c4effa4bca7442, 0xcb6598a50b3cf13c, 0xaa864853b90ff3b5,
	0x9761492397993db6, 0xce09443d9055cfda, 0x38e0d9849779a285, 0xd9947c63ca02c99f,
	0x7a9f09c078f661f3, 0x5f00664a0f776738, 0xea72a494886afefe, 0x48d926f98b8056a1,
	0xa309622ce22262e4, 0xe13be4890a13024d, 0x9b6ce569541446b0, 0xc0c6b3e09322e52a,
	0xb7b1d316e5dffa77, 0xbc39c52d4657deeb, 0xbbae41e151c41e30, 0x055a4ce9f953033f,
	0x212fd76730b55214, 0xa52469b3886c6ed5, 0x7abfd856f9748f21, 0x31094180a441adc7,
	0x8ef9adf00c1a0997, 0x8465bef028600bd3, 0x26ac711965630b71, 0x4def141169744314,
	0xaeebef0b6f1dac49, 0x66e277849b366a1f, 0xb29144f419305ff3, 0xcca3fdd66c3fbf5b,
	0xff98cfb50f3330ab, 0x8f800d8578efe70c, 0x923bc56b11aa2d5c, 0x6ceb1d9c4253e591,
	0xd83d738a8bab24e0, 0xb255ebb87c3e31ab, 0x8c0851fe3b26954e, 0xd3da6aaa9bfb1f6b,
	0x4d803119be695a4b, 0x233ec316b8f1cd63, 0x6256a0a6962e8006, 0x8ae30a5ace8ce1e1,
	0x7d376abb9698219d, 0xc3f890c83e3e1235, 0x4f9d0f9ae5793f8e, 0xe19e9377b58f2f7c,
	0x19616f27cc193edd, 0x52ff83829fbf19f4, 0x6ed7a268ab8c829f, 0x41ace23b45cb0e53,
	0x0ce1b3e6ee740495, 0xb0713de04635a3e2, 0x83030aab6539d464, 0x46ffec4026b99398,
	0x32ccc2af8a503420, 0xd4f1c8b0af730d84, 0xf867de104d7a1b0e, 0x2b0198237e3db5d5,
	0x35fdafd88fc6ae84, 0x9e839cfbc5294975, 0xba93dd63f5f2f8bd, 0xa7a31fb34f2ff516,
	0xb69b3f6793e584db, 0xf79788c5ad05368f, 0x8ffc4bffef02cc07, 0x4e422fc5defc941d,
	0x9cc8eb1cc1a99cfa, 0x74ce38135a2fbf20, 0x74411afa975da242, 0x7f0ef58e5894d39f,
	0x0324977504e8c90e, 0xdb92371d2126e970, 0xff28b1d5ef5de2b0, 0x6db14acc9e21c820,
	0xfe13abe8fa9a6ee0, 0x517cc1b727220a94,
}

// wideSafe is the number of bits of a bn-word result that are right.
func wideSafe(bn int) int { return 64*bn - 80 }

// wideExpOf returns e^a, for |a| below 2^20.
func wideExpOf(bn int, a wideFloat) wideFloat {
	if wideIsZero(bn, &a) || a.e < -64*bn {
		return wideAdd(bn, wideOf(bn, 1), a)
	}
	seed := a
	if a.e < -900 {
		seed = wideOf(bn, 0)
	}
	k := int(math.Floor(wideToFloat(bn, seed)*1.4426950408889634 + 0.5))
	ak := k
	if k < 0 {
		ak = -k
	}
	r := wideSub(bn, a, wideScale(wideMulWord(bn, wideLoad(bn, &wideLn2, 0), uint64(ak)), 0))
	if k < 0 {
		r = wideAdd(bn, a, wideMulWord(bn, wideLoad(bn, &wideLn2, 0), uint64(-k)))
	}
	r.e -= 12
	s := wideOf(bn, 1)
	for n := 64 * bn / 12; n >= 1; n-- {
		s = wideAdd(bn, wideOf(bn, 1), wideDivWord(bn, wideMul(bn, s, r), uint64(n)))
	}
	for range 12 {
		s = wideSqr(bn, s)
	}
	return wideScale(s, k)
}

// wideLnOf returns ln a, for a > 0.
func wideLnOf(bn int, a wideFloat) wideFloat {
	k := a.e
	a.e = 0
	if wideToFloat(bn, a) < 0.7 {
		a.e = 1
		k--
	}
	y := wideOfFloat(bn, math.Log(wideToFloat(bn, a)))
	t, s := wideSub(bn, wideMul(bn, a, wideExpOf(bn, wideNeg(y))), wideOf(bn, 1)), wideOf(bn, 0)
	if !wideIsZero(bn, &t) {
		for n := 64*bn/-t.e + 2; n >= 1; n-- {
			s = wideSub(bn, wideDivWord(bn, wideOf(bn, 1), uint64(n)), wideMul(bn, t, s))
		}
		s = wideMul(bn, s, t)
	}
	ak := k
	if k < 0 {
		ak = -k
	}
	l := wideMulWord(bn, wideLoad(bn, &wideLn2, 0), uint64(ak))
	l.neg = k < 0
	// Near 1, where they would cancel, k is 0.
	return wideAdd(bn, l, wideAdd(bn, y, s))
}

// wideRound returns v, whose error is below 2^(v.e - safe), as a result:
// its 34 digits and whether the rest is above a half. ok is false when
// that is undecided; 12 words take the result as it is.
func wideRound(bn int, v wideFloat, safe int) (result, bool) {
	if wideIsZero(bn, &v) || (safe < 130 && bn != 12) {
		return result{}, false
	}
	neg := v.neg
	v.neg = false
	d := int(math.Floor((float64(v.e) - 1) * 0.30102999566398120))
	for range 4 {
		y := widePow10(bn, v, 33-d)
		if y.e < 100 || y.e > 127 { // y is near 10^33 to 10^34
			return result{}, false
		}
		var o [6]uint64
		// the value is y.w / 2^(64 bn - y.e): the integer, and the 256
		// bits below it
		sh := max(64*bn-y.e-256, 0)
		wordsShr(o[:], y.w[:bn], sh)
		z := u128{Hi: o[5], Lo: o[4]}
		if cmpU(z, pow10U(34)) >= 0 {
			d++
			continue
		}
		if cmpU(z, pow10U(33)) < 0 {
			d--
			continue
		}
		f := [4]uint64{o[0] << 1, o[1]<<1 | o[0]>>63, o[2]<<1 | o[1]>>63, o[3]<<1 | o[2]>>63}
		window := min(safe-y.e, 250)
		const ones = ^uint64(0)
		all0, all1 := uint64(0), ones
		for left, i := window-1, 3; left > 0 && i >= 0; left, i = left-64, i-1 {
			mask := ones
			if left < 64 {
				mask = ^(ones >> uint(left))
			}
			all0 |= f[i] & mask
			all1 &= f[i] | ^mask
		}
		if (window < 8 || all0 == 0 || all1 == ones) && bn != 12 {
			return result{}, false
		}
		return fixedResult(neg, z, o[3]>>63 != 0, d-33), true
	}
	return result{}, false
}

// wideDecided is the end of the kernels' two tries: 12 words decide every
// result. Should they not, the result is a NaN, as decimal128-c's is.
func wideDecided(r result, ok bool) result {
	if !ok {
		return resNaN()
	}
	return r
}

// wideHyperbolicAt returns fn of x = ±c × 10^q, |x| below 10^5 for sinh
// and cosh, in bn words.
func wideHyperbolicAt(bn int, fn wideHyperbolic, neg bool, c u128, q int) (result, bool) {
	x, one := widePow10(bn, wideOfU(bn, c), q), wideOf(bn, 1)
	var v wideFloat
	safe := wideSafe(bn)
	if fn == wideSinh || fn == wideCosh || fn == wideTanh {
		e := wideExpOf(bn, x)
		i := wideInv(bn, e)
		sum, diff := wideAdd(bn, e, i), wideSub(bn, e, i)
		if fn != wideCosh {
			safe -= e.e - diff.e // for a small x
		}
		switch fn {
		case wideTanh:
			v = wideDiv(bn, diff, sum)
		case wideSinh:
			v = wideScale(diff, -1)
		default:
			v = wideScale(sum, -1)
		}
	} else {
		// |x - 1|, exactly for x near 1
		var unit u128
		if q <= 0 && q >= -34 {
			unit = pow10U(-q)
		}
		var less wideFloat
		switch {
		case unit.Hi|unit.Lo == 0:
			less = wideSub(bn, x, one)
		case cmpU(unit, c) < 0:
			less = widePow10(bn, wideOfU(bn, subU(c, unit)), q)
		default:
			less = widePow10(bn, wideOfU(bn, subU(unit, c)), q)
		}
		less.neg = false
		if fn == wideAtanh {
			v = wideScale(wideLnOf(bn, wideDiv(bn, wideAdd(bn, one, x), less)), -1)
		} else {
			var sq wideFloat
			if fn == wideAcosh {
				sq = wideMul(bn, less, wideAdd(bn, x, one))
			} else {
				sq = wideAdd(bn, wideSqr(bn, x), one)
			}
			v = wideLnOf(bn, wideAdd(bn, x, wideSqrt(bn, sq)))
		}
		if v.e < 0 {
			safe += v.e - 1 // the logarithm of a value near 1
		}
	}
	v.neg = neg
	return wideRound(bn, v, safe)
}

// wideHyperbolicResult returns fn of x = ±c × 10^q: |x| below 10^5 for sinh and
// cosh; not 0, and inside the domain (acosh: x > 1; atanh: |x| < 1).
func wideHyperbolicResult(fn wideHyperbolic, neg bool, c u128, q int) result {
	if r, ok := wideHyperbolicAt(6, fn, neg, c, q); ok {
		return r
	}
	return wideDecided(wideHyperbolicAt(12, fn, neg, c, q))
}

// wideSinOf returns sin a, for 0 <= a <= pi/2.
func wideSinOf(bn int, a wideFloat) wideFloat {
	q, s := wideSqr(bn, a), wideOf(bn, 1)
	for n := 12*bn + 12; n >= 1; n-- {
		s = wideSub(bn, wideOf(bn, 1), wideDivWord(bn, wideMul(bn, q, s), uint64(2*n*(2*n+1))))
	}
	return wideMul(bn, a, s)
}

// wideTrigPiAt returns fn of pi g, g = n × 10^-k / 2^a in (0, 1/4]: sin
// pi g, and cos pi g as sin pi (1/2 - g).
func wideTrigPiAt(bn int, fn wideTrigPi, neg bool, n u128, k, a int) (result, bool) {
	g, pi := wideScale(widePow10(bn, wideOfU(bn, n), -k), -a), wideLoad(bn, &widePi, 2)
	sn := wideSinOf(bn, wideMul(bn, pi, g))
	v := sn
	if fn != wideSinPi {
		cs := wideSinOf(bn, wideMul(bn, pi, wideSub(bn, wideScale(wideOf(bn, 1), -1), g)))
		switch fn {
		case wideCosPi:
			v = cs
		case wideTanPi:
			v = wideDiv(bn, sn, cs)
		default:
			v = wideDiv(bn, cs, sn)
		}
	}
	v.neg = neg
	return wideRound(bn, v, wideSafe(bn))
}

// wideTurns returns, for x / pi (plus 1/2 if plusHalf) = k + f, f's
// distance to the nearest integer, whether k is odd, whether f is above
// 1/2, and 1/2 less that distance. |x| = c × 10^q is at least 10^-21. The
// 7 words beyond bn cover the 126 bits that a distance can lose, 70 for
// a small x, and c's 113.
func wideTurns(bn int, c u128, q int, plusHalf bool) (d wideFloat, odd, above bool, toHalf wideFloat) {
	var w [wideInvPiWords + 2]uint64
	cw := [2]uint64{c.Lo, c.Hi}
	n := bn + 7
	if q > 0 {
		n += q*10/192 + 1 // log2(10) / 64 is below 10 / 192
	}
	wordsMul(w[:n+2], wideInvPi[wideInvPiWords-n:], cw[:])
	for ; q < 0; q += 19 {
		t := 19
		if q > -19 {
			t = -q
		}
		wordsDivPow10(w[:n+2], t, 0)
		if q > -19 {
			break
		}
	}
	for ; q > 0; q -= 19 { // only the lowest word of the integer is kept
		t := pow10Word[min(q, 19)]
		var carry uint64
		for i := 0; i <= n; i++ {
			carry, w[i] = mulAddAdd(w[i], t, carry, 0)
		}
	}
	if plusHalf {
		var cy uint64
		w[n-1], cy = bits.Add64(w[n-1], 1<<63, 0)
		w[n] += cy
	}
	odd = w[n]&1 != 0
	above = w[n-1]>>63 != 0
	if above {
		wordsNeg(w[:n])
	}
	d = wideNorm(bn, w[:n], 0, false)
	wordsNeg(w[:n])
	w[n-1] ^= 1 << 63
	toHalf = wideNorm(bn, w[:n], 0, false)
	return d, odd, above, toHalf
}

// wideTrigAt returns sin, cos or tan of x = ±c × 10^q (decimal128-c-libbid's
// trig), in bn words.
func wideTrigAt(bn int, fn wideTrig, xneg bool, c u128, q int) (result, bool) {
	pi := wideLoad(bn, &widePi, 2)
	t, odd, above, toHalf := wideTurns(bn, c, q, fn == wideCos)
	v := wideSinOf(bn, wideMul(bn, pi, t))
	if fn == wideTan {
		v = wideDiv(bn, v, wideSinOf(bn, wideMul(bn, pi, toHalf)))
	}
	switch fn {
	case wideSin:
		v.neg = xneg != odd
	case wideCos:
		v.neg = odd
	default:
		v.neg = xneg != above
	}
	return wideRound(bn, v, wideSafe(bn))
}

// wideAtanOf returns atan t, for 0 <= t <= 1: y + atan((t cos y - sin y) /
// (cos y + t sin y)), y = atan t in float64. A t below 2^(-64 bn) is its
// own arctangent to more than bn words (atan t = t - t³/3 + ...).
func wideAtanOf(bn int, t wideFloat) wideFloat {
	if wideIsZero(bn, &t) || t.e < -64*bn {
		return t
	}
	y := wideOfFloat(bn, math.Atan(wideToFloat(bn, t)))
	if !wideIsZero(bn, &y) {
		sn, cs := wideSinOf(bn, y), wideSinOf(bn, wideSub(bn, wideLoad(bn, &widePi, 1), y))
		t = wideDiv(bn, wideSub(bn, wideMul(bn, t, cs), sn), wideAdd(bn, cs, wideMul(bn, t, sn)))
	}
	if wideIsZero(bn, &t) {
		return y
	}
	q, s := wideSqr(bn, t), wideOf(bn, 0) // t is below 2^-45
	for n := 64*bn/(-2*t.e) + 2; n >= 0; n-- {
		s = wideSub(bn, wideDivWord(bn, wideOf(bn, 1), uint64(2*n+1)), wideMul(bn, q, s))
	}
	return wideAdd(bn, y, wideMul(bn, t, s))
}

// wideAngleAt returns the angle of the point (xc × 10^xq, yc × 10^yq), or
// of (-xc × 10^xq, yc × 10^yq) if left, in radians, or divided by pi if
// pi, in bn words. Not both are 0. For asin and acos, where one of them
// is at most 1 (the other's c and q are not used), the other is the root
// of 1 less its square, which is exact for an argument near 1.
func wideAngleAt(bn int, fn wideArc, pi, neg, left bool, yc u128, yq int, xc u128, xq int) (result, bool) {
	y, x, one := widePow10(bn, wideOfU(bn, yc), yq), widePow10(bn, wideOfU(bn, xc), xq), wideOf(bn, 1)
	if fn != wideAtan2 {
		a, c, q := x, xc, xq
		if fn == wideAsin {
			a, c, q = y, yc, yq
		}
		less := wideSub(bn, one, a)
		if q <= 0 && q >= -34 { // exact, near 1
			less = widePow10(bn, wideOfU(bn, subU(pow10U(-q), c)), q)
		}
		root := wideSqrt(bn, wideMul(bn, less, wideAdd(bn, one, a)))
		if fn == wideAsin {
			x = root
		} else {
			y = root
		}
	}
	d, half := wideSub(bn, x, y), wideLoad(bn, &widePi, 1)
	var v wideFloat
	if d.neg {
		v = wideSub(bn, half, wideAtanOf(bn, wideDiv(bn, x, y)))
	} else {
		v = wideAtanOf(bn, wideDiv(bn, y, x))
	}
	if left {
		v = wideSub(bn, wideLoad(bn, &widePi, 2), v)
	}
	if pi {
		v = wideDiv(bn, v, wideLoad(bn, &widePi, 2))
	}
	v.neg = neg
	return wideRound(bn, v, wideSafe(bn))
}

// wideTrigPiResult returns fn of pi g, g = n × 10^-k / 2^a (n not zero, k
// at least 1, a 0 or 1) in (0, 1/4], with the sign neg. For cos, g is at
// least 10^-18 (trigPi nudges 1 below that).
func wideTrigPiResult(fn wideTrigPi, neg bool, n u128, k, a int) result {
	if r, ok := wideTrigPiAt(6, fn, neg, n, k, a); ok {
		return r
	}
	return wideDecided(wideTrigPiAt(12, fn, neg, n, k, a))
}

// wideTrigResult returns sin, cos or tan of x = ±c × 10^q, c not zero and
// |x| at least 10^-21.
func wideTrigResult(fn wideTrig, xneg bool, c u128, q int) result {
	if r, ok := wideTrigAt(6, fn, xneg, c, q); ok {
		return r
	}
	return wideDecided(wideTrigAt(12, fn, xneg, c, q))
}

// wideAngle returns the angle of the point (x, y), x = ±xc × 10^xq (- if
// left) and y = yc × 10^yq, in radians, or in half-revolutions if pi,
// with the sign neg: atan2 (atan is atan2(y, 1)); for asin, y = yc ×
// 10^yq is the argument and x the root of 1 - y²; for acos, x is the
// argument's magnitude and y the root of 1 - x². Not both of x and y are
// 0; asin and acos of an argument below 1 in magnitude.
func wideAngle(fn wideArc, pi, neg, left bool, yc u128, yq int, xc u128, xq int) result {
	if r, ok := wideAngleAt(6, fn, pi, neg, left, yc, yq, xc, xq); ok {
		return r
	}
	return wideDecided(wideAngleAt(12, fn, pi, neg, left, yc, yq, xc, xq))
}
