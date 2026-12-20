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
		_ = nproto.New(benchValue)
	}
}

func BenchmarkBinarySet(b *testing.B) {
	var m nproto.Numeric
	b.ReportAllocs()
	for b.Loop() {
		m.Set(benchValue)
	}
}

func BenchmarkBinaryAsNumeric(b *testing.B) {
	m := nproto.New(benchValue)
	b.ReportAllocs()
	for b.Loop() {
		sinkNumeric, errSink = m.AsNumeric()
	}
}

func BenchmarkBinaryMarshal(b *testing.B) {
	m := nproto.New(benchValue)
	b.ReportAllocs()
	for b.Loop() {
		sinkBytes, errSink = proto.Marshal(m)
	}
}

func BenchmarkBinaryUnmarshal(b *testing.B) {
	wire, _ := proto.Marshal(nproto.New(benchValue))
	var m nproto.Numeric
	b.ReportAllocs()
	for b.Loop() {
		m.Reset()
		errSink = proto.Unmarshal(wire, &m)
		sinkNumeric, errSink = m.AsNumeric()
	}
}

func BenchmarkDecimalNew(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_, errSink = nproto.NewDecimal(benchValue)
	}
}

func BenchmarkDecimalFrom(b *testing.B) {
	d, _ := nproto.NewDecimal(benchValue)
	b.ReportAllocs()
	for b.Loop() {
		sinkNumeric, errSink = nproto.FromDecimal(d)
	}
}

func BenchmarkDecimalMarshal(b *testing.B) {
	d, _ := nproto.NewDecimal(benchValue)
	b.ReportAllocs()
	for b.Loop() {
		sinkBytes, errSink = proto.Marshal(d)
	}
}

func BenchmarkDecimalUnmarshal(b *testing.B) {
	d, _ := nproto.NewDecimal(benchValue)
	wire, _ := proto.Marshal(d)
	var m decimal.Decimal
	b.ReportAllocs()
	for b.Loop() {
		m.Reset()
		errSink = proto.Unmarshal(wire, &m)
		sinkNumeric, errSink = nproto.FromDecimal(&m)
	}
}
