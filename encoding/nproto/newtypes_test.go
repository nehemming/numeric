package nproto_test

import (
	"bytes"
	"errors"
	"math/rand"
	"strings"
	"testing"

	"github.com/nehemming/numeric"
	"github.com/nehemming/numeric/encoding/nproto"
	"github.com/nehemming/numeric/i256"
	"github.com/nehemming/numeric/n192"
	"github.com/nehemming/numeric/u256"
	"google.golang.org/genproto/googleapis/type/decimal"
	"google.golang.org/protobuf/proto"
)

// The 16-byte decimal and the integers, through the wire and back.

func randomDigits(r *rand.Rand, most int) string {
	var b strings.Builder
	b.WriteByte(byte('1' + r.Intn(9)))
	for range r.Intn(most) {
		b.WriteByte(byte('0' + r.Intn(10)))
	}
	return b.String()
}

func TestN128Message(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	texts := make([]string, 0, 2008)
	texts = append(texts, "0", "NaN", "<1", "-<1", "~0.5", "~~-0.25", "-999999999999999999.999999999999999999", "0.000000000000000001")
	for range 2000 {
		texts = append(texts, randomDigits(r, 17)+"."+randomDigits(r, 17))
	}
	for _, text := range texts {
		n := numeric.N128MustFromString(text)
		wire, err := proto.Marshal(nproto.NewN128(n))
		if err != nil {
			t.Fatal(err)
		}
		var back nproto.N128
		if err := proto.Unmarshal(wire, &back); err != nil {
			t.Fatal(err)
		}
		got, err := back.AsN128()
		if err != nil || got != n {
			t.Fatalf("%s came back as %s (%v)", n, got, err)
		}
		// The wider readers take the same bytes.
		var as256 nproto.N256
		var as192 nproto.N192
		if proto.Unmarshal(wire, &as256) != nil || proto.Unmarshal(wire, &as192) != nil {
			t.Fatal("the wider messages did not read it")
		}
		w256, err1 := as256.AsN256()
		w192, err2 := as192.AsN192()
		if n.IsTruncated() && (!w192.IsApproximate() || !w256.IsApproximate()) {
			t.Fatalf("widened N128 %s must be approximate, got %s and %s", n, w192, w256)
		}
		if err1 != nil || err2 != nil || w256 != numeric.FromN128(n) || w192 != n192.FromN128(n) {
			t.Fatalf("%s read wider as %s (%v) and %s (%v)", n, w256, err1, w192, err2)
		}
		// And it reads theirs, narrowing.
		wide, _ := proto.Marshal(nproto.NewN256(numeric.FromN128(n)))
		mid, _ := proto.Marshal(nproto.NewN192(n192.FromN128(n)))
		// An overflow has no place in the 32-byte type, whose range is
		// wider, and is NaN there; the 24-byte type has the same range.
		for src, want := range map[string]numeric.N128{
			string(wide): numeric.FromN128(n).N128(), string(mid): n192.FromN128(n).N128(),
		} {
			var m nproto.N128
			if err := proto.Unmarshal([]byte(src), &m); err != nil {
				t.Fatal(err)
			}
			if got, err := m.AsN128(); err != nil || got != want {
				t.Fatalf("%s narrowed from %d bytes is %s (%v), want %s", n, len(m.GetValue()), got, err, want)
			}
		}
		// Text.
		d, err := nproto.NewDecimalN128(n)
		if n.IsExact() {
			if got, err2 := nproto.FromDecimalN128(d); err != nil || err2 != nil || got != n {
				t.Fatalf("%s as a Decimal is %v, and back %s (%v, %v)", n, d, got, err, err2)
			}
		} else if d != nil || !errors.Is(err, numeric.ErrNotExact) {
			t.Fatalf("%s as a Decimal: %v, %v", n, d, err)
		}
	}

	// What is narrowed loses its decimals with a mark, and its range with an overflow.
	for text, want := range map[string]string{
		"1.0000000000000000005": "~1", "1234567890123456789": "<999999999999999999.999999999999999999", "NaN": "NaN",
	} {
		m := &nproto.N128{Value: nproto.NewN256(numeric.MustFromString(text)).GetValue()}
		if got, err := m.AsN128(); err != nil || got.String() != want {
			t.Errorf("%s narrowed is %s (%v), want %s", text, got, err, want)
		}
	}

	var absent *nproto.N128
	if got, err := absent.AsN128(); err != nil || !got.IsZero() || !got.IsExact() {
		t.Errorf("an absent message is %s (%v)", got, err)
	}
	if got, err := nproto.FromDecimalN128(nil); err != nil || !got.IsZero() {
		t.Errorf("an absent Decimal is %s (%v)", got, err)
	}
	for _, bad := range [][]byte{{1}, bytes.Repeat([]byte{0xff}, 16), bytes.Repeat([]byte{0xff}, 24), bytes.Repeat([]byte{0xff}, 32), make([]byte, 17)} {
		got, err := (&nproto.N128{Value: bad}).AsN128()
		if !errors.Is(err, numeric.ErrInvalidBinary) || !got.IsNaN() {
			t.Errorf("%d bad bytes: %s, %v", len(bad), got, err)
		}
	}
	for _, text := range []string{"1.0000000000000000001", "1234567890123456789", "x", "~1"} {
		if got, err := nproto.FromDecimalN128(&decimal.Decimal{Value: text}); err == nil || !got.IsNaN() {
			t.Errorf("Decimal %q was read as %s", text, got)
		}
	}

	m := nproto.NewN128(numeric.N128One(false))
	if a := testing.AllocsPerRun(100, func() { m.Set(numeric.N128One(false)) }); a != 0 {
		t.Errorf("Set allocates %v times", a)
	}
}

func TestIntegerMessages(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	texts := make([]string, 0, 3010)
	texts = append(texts, "0", "1", "-1",
		"170141183460469231731687303715884105727", "-170141183460469231731687303715884105728",
		"340282366920938463463374607431768211455", "340282366920938463463374607431768211456",
		"57896044618658097711785492504343953926634992332820282019728792003956564819967",
		"-57896044618658097711785492504343953926634992332820282019728792003956564819968",
		"115792089237316195423570985008687907853269984665640564039457584007913129639935")
	for range 3000 {
		sign := ""
		if r.Intn(2) == 0 {
			sign = "-"
		}
		texts = append(texts, sign+randomDigits(r, 77))
	}
	for _, text := range texts {
		// Each type that holds the number carries it, and reads it from the
		// other width of its own kind.
		if v, err := numeric.I256FromString(text); err == nil {
			wire, _ := proto.Marshal(nproto.NewI256(v))
			var m nproto.I256
			var narrow nproto.I128
			if proto.Unmarshal(wire, &m) != nil || proto.Unmarshal(wire, &narrow) != nil {
				t.Fatal("unmarshal")
			}
			if got, err := m.AsI256(); err != nil || got != v {
				t.Fatalf("i256 %s came back as %s (%v)", v, got, err)
			}
			small, fits := v.I128()
			got, err := narrow.AsI128()
			if fits && (err != nil || got != small) || !fits && (!errors.Is(err, numeric.ErrIntegerOutOfRange) || !got.IsZero()) {
				t.Fatalf("i256 %s read as i128 is %s (%v)", v, got, err)
			}
			if fits {
				wire, _ := proto.Marshal(nproto.NewI128(small))
				var back nproto.I128
				var wide nproto.I256
				if proto.Unmarshal(wire, &back) != nil || proto.Unmarshal(wire, &wide) != nil {
					t.Fatal("unmarshal")
				}
				a, err1 := back.AsI128()
				b, err2 := wide.AsI256()
				if err1 != nil || err2 != nil || a != small || b != i256.FromI128(small) {
					t.Fatalf("i128 %s came back as %s (%v) and widened as %s (%v)", small, a, err1, b, err2)
				}
				if got, err := nproto.FromDecimalI128(nproto.NewDecimalI128(small)); err != nil || got != small {
					t.Fatalf("i128 %s through a Decimal is %s (%v)", small, got, err)
				}
			}
			if got, err := nproto.FromDecimalI256(nproto.NewDecimalI256(v)); err != nil || got != v {
				t.Fatalf("i256 %s through a Decimal is %s (%v)", v, got, err)
			}
		}
		if v, err := numeric.U256FromString(text); err == nil {
			wire, _ := proto.Marshal(nproto.NewU256(v))
			var m nproto.U256
			var narrow nproto.U128
			if proto.Unmarshal(wire, &m) != nil || proto.Unmarshal(wire, &narrow) != nil {
				t.Fatal("unmarshal")
			}
			if got, err := m.AsU256(); err != nil || got != v {
				t.Fatalf("u256 %s came back as %s (%v)", v, got, err)
			}
			small, fits := v.U128()
			got, err := narrow.AsU128()
			if fits && (err != nil || got != small) || !fits && (!errors.Is(err, numeric.ErrIntegerOutOfRange) || !got.IsZero()) {
				t.Fatalf("u256 %s read as u128 is %s (%v)", v, got, err)
			}
			if fits {
				wire, _ := proto.Marshal(nproto.NewU128(small))
				var back nproto.U128
				var wide nproto.U256
				if proto.Unmarshal(wire, &back) != nil || proto.Unmarshal(wire, &wide) != nil {
					t.Fatal("unmarshal")
				}
				a, err1 := back.AsU128()
				b, err2 := wide.AsU256()
				if err1 != nil || err2 != nil || a != small || b != u256.FromU128(small) {
					t.Fatalf("u128 %s came back as %s (%v) and widened as %s (%v)", small, a, err1, b, err2)
				}
				if got, err := nproto.FromDecimalU128(nproto.NewDecimalU128(small)); err != nil || got != small {
					t.Fatalf("u128 %s through a Decimal is %s (%v)", small, got, err)
				}
			}
			if got, err := nproto.FromDecimalU256(nproto.NewDecimalU256(v)); err != nil || got != v {
				t.Fatalf("u256 %s through a Decimal is %s (%v)", v, got, err)
			}
		}
	}

	// Absent, the wrong length, and text that is not a whole number.
	var a *nproto.I128
	var b *nproto.U128
	var c *nproto.I256
	var d *nproto.U256
	v1, e1 := a.AsI128()
	v2, e2 := b.AsU128()
	v3, e3 := c.AsI256()
	v4, e4 := d.AsU256()
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || !v1.IsZero() || !v2.IsZero() || !v3.IsZero() || !v4.IsZero() {
		t.Error("an absent message is not zero")
	}
	for _, n := range []int{1, 15, 17, 24, 31, 33} {
		bad := bytes.Repeat([]byte{1}, n)
		_, e1 := (&nproto.I128{Value: bad}).AsI128()
		_, e2 := (&nproto.U128{Value: bad}).AsU128()
		_, e3 := (&nproto.I256{Value: bad}).AsI256()
		_, e4 := (&nproto.U256{Value: bad}).AsU256()
		for _, err := range []error{e1, e2, e3, e4} {
			if !errors.Is(err, numeric.ErrInvalidBinary) {
				t.Errorf("%d bytes: %v", n, err)
			}
		}
	}
	for text, want := range map[string]error{
		"1.0": numeric.ErrInvalidCharacter, "1e3": numeric.ErrInvalidCharacter, "1 2": numeric.ErrInvalidCharacter,
		"-": numeric.ErrNoDigitsInInput, strings.Repeat("9", 80): numeric.ErrIntegerOutOfRange,
	} {
		in := &decimal.Decimal{Value: text}
		_, e1 := nproto.FromDecimalI128(in)
		_, e2 := nproto.FromDecimalU128(in)
		_, e3 := nproto.FromDecimalI256(in)
		_, e4 := nproto.FromDecimalU256(in)
		for _, err := range []error{e1, e2, e3, e4} {
			if !errors.Is(err, want) {
				t.Errorf("Decimal %q: %v, want %v", text, err, want)
			}
		}
	}
	if _, err := nproto.FromDecimalU128(&decimal.Decimal{Value: "-1"}); !errors.Is(err, numeric.ErrIntegerOutOfRange) {
		t.Errorf("a negative number as unsigned: %v", err)
	}
	// An absent Decimal, and an empty one, is zero for every integer type.
	for _, d := range []*decimal.Decimal{nil, {}} {
		a, errA := nproto.FromDecimalI128(d)
		b, errB := nproto.FromDecimalU128(d)
		c, errC := nproto.FromDecimalU256(d)
		if errA != nil || errB != nil || errC != nil || !a.IsZero() || !b.IsZero() || !c.IsZero() {
			t.Errorf("FromDecimal of %v: %s (%v), %s (%v), %s (%v)", d, a, errA, b, errB, c, errC)
		}
	}
	if v, err := nproto.FromDecimalI256(nil); err != nil || !v.IsZero() {
		t.Errorf("an absent Decimal: %s, %v", v, err)
	}

	m := nproto.NewU256(numeric.U256One())
	if a := testing.AllocsPerRun(100, func() { m.Set(numeric.U256MaxValue()) }); a != 0 {
		t.Errorf("Set allocates %v times", a)
	}
}
