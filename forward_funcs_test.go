package numeric_test

import (
	"fmt"
	"math"
	"math/big"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/nehemming/numeric"
	"github.com/nehemming/numeric/internal/dec36"
)

// samples gives the arguments tried for a parameter of type t: ordinary
// values, the ends of its range and values that must be refused.
func samples(t *testing.T, typ reflect.Type) []reflect.Value {
	t.Helper()
	texts := []string{"12.5", "-3", "0", "", "x", "1e40", " 7 ", "340282366920938463463374607431768211455", "~0.5", "NaN", "<1"}
	each := func(of func(string) any) []any {
		vals := make([]any, len(texts))
		for i, s := range texts {
			vals[i] = of(s)
		}
		return vals
	}
	var out []any
	switch typ {
	case reflect.TypeFor[string]():
		out = each(func(s string) any { return s })
	case reflect.TypeFor[[]byte]():
		out = each(func(s string) any { return []byte(s) })
	case reflect.TypeFor[int64]():
		out = []any{int64(0), int64(7), int64(-7), int64(math.MaxInt64), int64(math.MinInt64)}
	case reflect.TypeFor[uint64]():
		out = []any{uint64(0), uint64(7), uint64(math.MaxUint64)}
	case reflect.TypeFor[float64]():
		out = []any{0.0, 2.5, -1.0, 1e17, 1e300, -1e300, math.NaN(), math.Inf(1)}
	case reflect.TypeFor[bool]():
		out = []any{false, true}
	case reflect.TypeFor[[4]uint64]():
		out = []any{[4]uint64{}, [4]uint64{1, 2, 3, 4}, [4]uint64{math.MaxUint64, 0, 0, 5}}
	case reflect.TypeFor[*big.Int]():
		huge := new(big.Int).Lsh(big.NewInt(1), 300)
		out = []any{big.NewInt(0), big.NewInt(5), big.NewInt(-5), huge, new(big.Int).Neg(huge)}
	case reflect.TypeFor[numeric.Numeric]():
		out = each(func(s string) any { v, _ := numeric.FromString(s); return v })
	case reflect.TypeFor[numeric.N512]():
		out = each(func(s string) any { v, _ := numeric.N512FromString(s); return v })
	case reflect.TypeFor[numeric.N384]():
		out = each(func(s string) any { v, _ := numeric.N384FromString(s); return v })
	case reflect.TypeFor[numeric.N192]():
		out = each(func(s string) any { v, _ := numeric.N192FromString(s); return v })
	case reflect.TypeFor[numeric.N128]():
		out = each(func(s string) any { v, _ := numeric.N128FromString(s); return v })
	case reflect.TypeFor[numeric.I128]():
		out = []any{numeric.I128Zero(), numeric.I128MustFromString("-9"), numeric.I128MaxValue(), numeric.I128MinValue()}
	case reflect.TypeFor[numeric.U128]():
		out = []any{numeric.U128Zero(), numeric.U128FromUint64(9), numeric.U128MaxValue()}
	case reflect.TypeFor[numeric.I256]():
		out = []any{numeric.I256Zero(), numeric.I256MustFromString("-9"), numeric.I256MaxValue(), numeric.I256MinValue()}
	case reflect.TypeFor[numeric.U256]():
		out = []any{numeric.U256Zero(), numeric.U256FromUint64(9), numeric.U256MaxValue()}
	default:
		if typ.Kind() == reflect.Slice {
			// A variadic list: none, one, and all of the element's samples.
			of := samples(t, typ.Elem())
			all := reflect.MakeSlice(typ, 0, len(of))
			all = reflect.Append(all, of...)
			return []reflect.Value{reflect.MakeSlice(typ, 0, 0), all.Slice(0, 1), all}
		}
		t.Fatalf("no samples for a parameter of type %s", typ)
	}
	vals := make([]reflect.Value, len(out))
	for i, v := range out {
		vals[i] = reflect.ValueOf(v)
	}
	return vals
}

// outcome calls f and returns its results, or what it panicked with, as text.
func outcome(f reflect.Value, args []reflect.Value) (text string) {
	defer func() {
		if r := recover(); r != nil {
			text = fmt.Sprint("panic: ", r)
		}
	}()
	call := f.Call
	if f.Type().IsVariadic() {
		call = f.CallSlice
	}
	var parts []string
	for _, r := range call(args) {
		if err, isErr := reflect.TypeAssert[error](r); isErr {
			parts = append(parts, "error: "+err.Error())
			continue
		}
		parts = append(parts, fmt.Sprintf("%#v", r.Interface()))
	}
	return strings.Join(parts, ", ")
}

// Every function of the top package that stands for one of a type's package
// gives what that function gives, on each sample of each parameter.
func TestTopPackageFunctionsForward(t *testing.T) {
	if len(forwarded) < 120 {
		t.Fatalf("only %d functions listed", len(forwarded))
	}
	for _, f := range forwarded {
		top, own := reflect.ValueOf(f.top), reflect.ValueOf(f.own)
		if top.Type() != own.Type() {
			t.Errorf("%s is a %s, and what it calls a %s", f.name, top.Type(), own.Type())
			continue
		}
		params := make([][]reflect.Value, top.Type().NumIn())
		rounds := 1
		for i := range params {
			params[i] = samples(t, top.Type().In(i))
			rounds = max(rounds, len(params[i]))
		}
		for round := range rounds {
			args := make([]reflect.Value, len(params))
			for i, p := range params {
				args[i] = p[round%len(p)]
			}
			if got, want := outcome(top, args), outcome(own, args); got != want {
				t.Errorf("numeric.%s, round %d: %s; its own package gives %s", f.name, round, got, want)
			}
		}
	}
	if numeric.Zero() != numeric.N256Zero() || !numeric.Zero().IsZero() || !numeric.N192Zero().IsZero() || !numeric.N128Zero().IsZero() ||
		!numeric.N192Zero().IsExact() || !numeric.N128Zero().IsExact() {
		t.Error("a Zero function does not give an exact zero")
	}
}

// lot is an item to band: a price and a count of the items merged into it.
type lot[N any] struct {
	Price N
	Count int
}

// banded runs one of the banding functions of a public type over prices and
// returns the bands as text.
func banded[N fmt.Stringer](parse func(string) (N, error), prices []string, inPlace bool, run func(dst, items []lot[N], price func(*lot[N]) *N, merge func(band, item *lot[N])) []lot[N]) string {
	items := make([]lot[N], len(prices))
	for i, p := range prices {
		items[i].Price, _ = parse(p)
		items[i].Count = 1
	}
	var dst []lot[N]
	if inPlace {
		dst = items[:0]
	}
	out := make([]string, 0, len(prices))
	for _, l := range run(dst, items, func(l *lot[N]) *N { return &l.Price }, func(band, item *lot[N]) { band.Count += item.Count }) {
		out = append(out, fmt.Sprintf("%s x%d", l.Price, l.Count))
	}
	return strings.Join(out, " | ")
}

// The banding code is one file, generated into each public package. Here each
// copy, reached through the top package, is held to the original on the same
// prices: in order, in reverse, shuffled, marked, and with steps that are
// zero, inexact or not a number.
func TestBandingForwards(t *testing.T) {
	r := rand.New(rand.NewSource(11))
	modes := []numeric.RoundMode{numeric.RoundFloor, numeric.RoundCeiling, numeric.RoundHalfEven, numeric.RoundTowards, numeric.RoundAway, numeric.RoundMode(99)}
	steps := []string{"0.1", "0.25", "1", "5", "0", "NaN", "~0.1", "-0.5", "999999999999999999"}
	marks := []string{"", "", "", "", "~", "~~", "-", "~-"}
	for round := range 600 {
		prices := make([]string, r.Intn(40))
		at := r.Intn(2000)
		for i := range prices {
			switch round % 4 {
			case 0:
				at += r.Intn(30)
			case 1:
				at -= r.Intn(30)
			default:
				at = r.Intn(3000) - 500
			}
			prices[i] = fmt.Sprintf("%s%d.%02d", marks[r.Intn(len(marks))], max(at, 0)/100, max(at, 0)%100)
			switch r.Intn(60) {
			case 0:
				prices[i] = "NaN"
			case 1:
				prices[i] = "<1"
			case 2:
				prices[i] = "999999999999999999.5"
			case 3:
				prices[i] = "-999999999999999999.5"
			}
		}
		stepText, mode, inPlace := steps[r.Intn(len(steps))], modes[r.Intn(len(modes))], r.Intn(2) == 0

		want := banded(dec36.N192FromString, prices, inPlace, func(dst, items []lot[dec36.N192], price func(*lot[dec36.N192]) *dec36.N192, merge func(band, item *lot[dec36.N192])) []lot[dec36.N192] {
			return dec36.Band(dst, items, dec36.N192MustFromString(stepText), mode, price, merge)
		})
		wantFunc := banded(dec36.N192FromString, prices, inPlace, func(dst, items []lot[dec36.N192], price func(*lot[dec36.N192]) *dec36.N192, merge func(band, item *lot[dec36.N192])) []lot[dec36.N192] {
			return dec36.BandFunc(dst, items, func(p dec36.N192) dec36.N192 { return p.Round(0, mode) }, price, merge)
		})
		what := fmt.Sprintf("%v by %s, %v, in place %v", prices, stepText, mode, inPlace)

		check := func(name, got, want string) {
			t.Helper()
			if got != want {
				t.Fatalf("%s of %s:\n got %s\nwant %s", name, what, got, want)
			}
		}
		check("N192Band", banded(numeric.N192FromString, prices, inPlace, func(dst, items []lot[numeric.N192], price func(*lot[numeric.N192]) *numeric.N192, merge func(band, item *lot[numeric.N192])) []lot[numeric.N192] {
			return numeric.N192Band(dst, items, numeric.N192MustFromString(stepText), mode, price, merge)
		}), want)
		check("N192BandFunc", banded(numeric.N192FromString, prices, inPlace, func(dst, items []lot[numeric.N192], price func(*lot[numeric.N192]) *numeric.N192, merge func(band, item *lot[numeric.N192])) []lot[numeric.N192] {
			return numeric.N192BandFunc(dst, items, func(p numeric.N192) numeric.N192 { return p.Round(0, mode) }, price, merge)
		}), wantFunc)
		check("N128Band", banded(numeric.N128FromString, prices, inPlace, func(dst, items []lot[numeric.N128], price func(*lot[numeric.N128]) *numeric.N128, merge func(band, item *lot[numeric.N128])) []lot[numeric.N128] {
			return numeric.N128Band(dst, items, numeric.N128MustFromString(stepText), mode, price, merge)
		}), strings.ReplaceAll(want, "<999999999999999999.999999999999999999999999999999999999", "<999999999999999999.999999999999999999"))
		check("N128BandFunc", banded(numeric.N128FromString, prices, inPlace, func(dst, items []lot[numeric.N128], price func(*lot[numeric.N128]) *numeric.N128, merge func(band, item *lot[numeric.N128])) []lot[numeric.N128] {
			return numeric.N128BandFunc(dst, items, func(p numeric.N128) numeric.N128 { return p.Round(0, mode) }, price, merge)
		}), strings.ReplaceAll(wantFunc, "<999999999999999999.999999999999999999999999999999999999", "<999999999999999999.999999999999999999"))

		// The 36.36 type against its own original.
		want = banded(dec36.FromString, prices, inPlace, func(dst, items []lot[dec36.Numeric], price func(*lot[dec36.Numeric]) *dec36.Numeric, merge func(band, item *lot[dec36.Numeric])) []lot[dec36.Numeric] {
			return dec36.Band(dst, items, dec36.MustFromString(stepText), mode, price, merge)
		})
		wantFunc = banded(dec36.FromString, prices, inPlace, func(dst, items []lot[dec36.Numeric], price func(*lot[dec36.Numeric]) *dec36.Numeric, merge func(band, item *lot[dec36.Numeric])) []lot[dec36.Numeric] {
			return dec36.BandFunc(dst, items, func(p dec36.Numeric) dec36.Numeric { return p.Round(0, mode) }, price, merge)
		})
		for name, band := range map[string]func(dst, items []lot[numeric.Numeric], step numeric.Numeric, mode numeric.RoundMode, price func(*lot[numeric.Numeric]) *numeric.Numeric, merge func(band, item *lot[numeric.Numeric])) []lot[numeric.Numeric]{
			"Band": numeric.Band[lot[numeric.Numeric]], "N256Band": numeric.N256Band[lot[numeric.Numeric]],
		} {
			check(name, banded(numeric.FromString, prices, inPlace, func(dst, items []lot[numeric.Numeric], price func(*lot[numeric.Numeric]) *numeric.Numeric, merge func(band, item *lot[numeric.Numeric])) []lot[numeric.Numeric] {
				return band(dst, items, numeric.MustFromString(stepText), mode, price, merge)
			}), want)
		}
		for name, band := range map[string]func(dst, items []lot[numeric.Numeric], band func(numeric.Numeric) numeric.Numeric, price func(*lot[numeric.Numeric]) *numeric.Numeric, merge func(band, item *lot[numeric.Numeric])) []lot[numeric.Numeric]{
			"BandFunc": numeric.BandFunc[lot[numeric.Numeric]], "N256BandFunc": numeric.N256BandFunc[lot[numeric.Numeric]],
		} {
			check(name, banded(numeric.FromString, prices, inPlace, func(dst, items []lot[numeric.Numeric], price func(*lot[numeric.Numeric]) *numeric.Numeric, merge func(band, item *lot[numeric.Numeric])) []lot[numeric.Numeric] {
				return band(dst, items, func(p numeric.Numeric) numeric.Numeric { return p.Round(0, mode) }, price, merge)
			}), wantFunc)
		}
	}
}
