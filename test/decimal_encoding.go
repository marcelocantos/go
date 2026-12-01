// run
//go:build goexperiment.decimal

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Exercise the interchange-codec APIs through a compiled user program on
// both software BID and hardware DPD targets.
package main

import (
	"encoding/binary"
	"math/decimal"
	"unsafe"
)

func main() {
	var z64 decimal64
	var z128 decimal128
	if *(*uint64)(unsafe.Pointer(&z64)) != 0 || *(*[2]uint64)(unsafe.Pointer(&z128)) != [2]uint64{} {
		panic("zero value is not all bits clear")
	}
	x := decimal64(1.50)
	y := decimal128(1.50)
	if a := decimal.BID64frombits(decimal.BID64bits(x)); *(*uint64)(unsafe.Pointer(&a)) != *(*uint64)(unsafe.Pointer(&x)) {
		panic("BID64 quantum")
	}
	if a := decimal.DPD64frombits(decimal.DPD64bits(x)); *(*uint64)(unsafe.Pointer(&a)) != *(*uint64)(unsafe.Pointer(&x)) {
		panic("DPD64 quantum")
	}
	for _, a := range []decimal128{
		decimal.BID128frombits(decimal.BID128bits(y)),
		decimal.DPD128frombits(decimal.DPD128bits(y)),
	} {
		if *(*[2]uint64)(unsafe.Pointer(&a)) != *(*[2]uint64)(unsafe.Pointer(&y)) {
			panic("decimal128 codec quantum")
		}
	}
	// Serialization keeps its explicitly chosen BID wire contract, whatever
	// the stored form.
	var buf [8]byte
	if _, err := binary.Encode(buf[:], binary.BigEndian, decimal64(0)); err != nil {
		panic(err)
	}
	if binary.BigEndian.Uint64(buf[:]) != decimal.BID64bits(0) {
		panic("binary wire encoding")
	}
}
