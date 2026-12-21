package nproto_test

import (
	"testing"

	"github.com/nehemming/numeric"
	"github.com/nehemming/numeric/encoding/nproto"
	"google.golang.org/genproto/googleapis/type/decimal"
	"google.golang.org/protobuf/proto"
)

var (
	benchValue, _ = numeric.Parse("98765.4321")
	sinkNumeric   numeric.Numeric
	sinkBytes     []byte
	errSink       error
)

func BenchmarkBinaryNew(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = nproto.NewN256(benchValue)
	}
}

func BenchmarkBinarySet(b *testing.B) {
	var m nproto.N256
	b.ReportAllocs()
	for b.Loop() {
		m.Set(benchValue)
	}
}

func BenchmarkBinaryAsN256(b *testing.B) {
	m := nproto.NewN256(benchValue)
	b.ReportAllocs()
	for b.Loop() {
		sinkNumeric, errSink = m.AsN256()
	}
}

func BenchmarkBinaryMarshal(b *testing.B) {
	m := nproto.NewN256(benchValue)
	b.ReportAllocs()
	for b.Loop() {
		sinkBytes, errSink = proto.Marshal(m)
	}
}

func BenchmarkBinaryUnmarshal(b *testing.B) {
	wire, _ := proto.Marshal(nproto.NewN256(benchValue))
	var m nproto.N256
	b.ReportAllocs()
	for b.Loop() {
		m.Reset()
		errSink = proto.Unmarshal(wire, &m)
		sinkNumeric, errSink = m.AsN256()
	}
}

func BenchmarkDecimalNew(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_, errSink = nproto.NewDecimalN256(benchValue)
	}
}

func BenchmarkDecimalFrom(b *testing.B) {
	d, _ := nproto.NewDecimalN256(benchValue)
	b.ReportAllocs()
	for b.Loop() {
		sinkNumeric, errSink = nproto.FromDecimalN256(d)
	}
}

func BenchmarkDecimalMarshal(b *testing.B) {
	d, _ := nproto.NewDecimalN256(benchValue)
	b.ReportAllocs()
	for b.Loop() {
		sinkBytes, errSink = proto.Marshal(d)
	}
}

func BenchmarkDecimalUnmarshal(b *testing.B) {
	d, _ := nproto.NewDecimalN256(benchValue)
	wire, _ := proto.Marshal(d)
	var m decimal.Decimal
	b.ReportAllocs()
	for b.Loop() {
		m.Reset()
		errSink = proto.Unmarshal(wire, &m)
		sinkNumeric, errSink = nproto.FromDecimalN256(&m)
	}
}
