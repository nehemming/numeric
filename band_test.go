package numeric

import (
	"slices"
	"strings"
	"testing"
)

// bandNum is what the generic banding tests need of a type: the methods the
// other generic tests use, and membership of the constraint Band asks for.
type bandNum[N any] interface {
	num[N]
	Number[N]
}

// level is one entry of a price feed. Count and Tag exist for the tests:
// Count is 1 on every input item, so a band's Count is how many items went
// into it, and Tag numbers the items, so a band's Tag says which was first.
type level[N any] struct {
	Price, Qty N
	Count, Tag int
}

func levelPrice[N any](l *level[N]) *N { return &l.Price }

func levelMerge[N bandNum[N]](band, l *level[N]) {
	band.Qty = band.Qty.Add(l.Qty)
	band.Count += l.Count
}

// bandName is the text that names a band in the model. Two prices are in one
// band when their bands compare equal, and comparison ignores the inexact
// mark and the sign of an inexact zero, so the name leaves both out.
func bandName[N bandNum[N]](band N) string {
	if band.IsZero() {
		return "0"
	}
	return strings.TrimLeft(band.String(), "~")
}

// bandDoubt ranks the text of a band's price by how little it claims: by the
// number of marks, and then an unsigned value before a signed one.
func bandDoubt[N bandNum[N]](band N) int {
	s := band.String()
	rest := strings.TrimLeft(s, "~")
	rank := 2 * (len(s) - len(rest))
	if !strings.HasPrefix(rest, "-") {
		rank++
	}
	return rank
}

// checkBands runs BandFunc over items and checks the result against a model
// that has nothing in common with the implementation: a map from the text of
// each band to what belongs in it. It then checks that banding in place and
// appending to a slice that already holds something give the same bands.
func checkBands[N bandNum[N]](t *testing.T, what string, items []level[N], band func(N) N) []level[N] {
	t.Helper()
	type total struct {
		key   N
		qty   N
		count int
		first int
	}
	model := map[string]*total{}
	var order []string // bands in the order first met
	for _, it := range items {
		key := band(it.Price)
		name := bandName(key)
		m := model[name]
		if m == nil {
			m = &total{key: key, qty: it.Qty, count: 0, first: it.Tag}
			model[name] = m
			order = append(order, name)
		} else {
			m.qty = m.qty.Add(it.Qty)
			// A band's price carries the most doubtful mark of the prices
			// that fell in it and, of two zeros as doubtful as each other,
			// the one with no sign: whatever order they came in.
			if bandDoubt(key) > bandDoubt(m.key) {
				m.key = key
			}
		}
		m.count++
	}
	// Ascending if the second band met is above the first.
	dir := 1
	if len(order) > 1 && model[order[1]].key.Cmp(model[order[0]].key) < 0 {
		dir = -1
	}

	input := slices.Clone(items)
	got := BandFunc(nil, items, band, levelPrice[N], levelMerge[N])
	if !slices.Equal(input, items) {
		t.Fatalf("%s: the items were changed", what)
	}
	if len(got) != len(model) {
		t.Fatalf("%s: %d bands, want %d", what, len(got), len(model))
	}
	count := 0
	for i, b := range got {
		m := model[bandName(b.Price)]
		if m == nil {
			t.Fatalf("%s: band %s is not one any item falls in", what, b.Price)
		}
		if b.Price != m.key || b.Qty != m.qty || b.Count != m.count || b.Tag != m.first {
			t.Fatalf("%s: band %s holds qty %s, %d items, first #%d; want qty %s, %d items, first #%d",
				what, b.Price, b.Qty, b.Count, b.Tag, m.qty, m.count, m.first)
		}
		if i > 0 && b.Price.Cmp(got[i-1].Price) != dir {
			t.Fatalf("%s: band %s follows %s, out of order for direction %d", what, b.Price, got[i-1].Price, dir)
		}
		count += b.Count
	}
	if count != len(items) {
		t.Fatalf("%s: the bands hold %d items of %d", what, count, len(items))
	}

	// In place: the result may overwrite the items it was built from.
	work := slices.Clone(items)
	if inPlace := BandFunc(work[:0], work, band, levelPrice[N], levelMerge[N]); !slices.Equal(inPlace, got) {
		t.Fatalf("%s: banding in place gave %v, want %v", what, inPlace, got)
	}

	// Appended: what dst already holds is kept and is not merged into, even
	// when it has the price of a band.
	var prefix []level[N]
	if len(got) > 0 {
		prefix = append(prefix, got[0], got[len(got)-1])
	}
	prefix = append(prefix, level[N]{Tag: -1})
	appended := BandFunc(slices.Clone(prefix), items, band, levelPrice[N], levelMerge[N])
	if !slices.Equal(appended[:len(prefix)], prefix) || !slices.Equal(appended[len(prefix):], got) {
		t.Fatalf("%s: appending to %v gave %v", what, prefix, appended)
	}
	return got
}

func testBand[N bandNum[N]](t *testing.T, k kind[N], rounds int) {
	r := seeded(77)
	steps := []string{"0.1", "0.25", "1", "5", "100", "0.000001", "0.3", "-0.5", "0.01", "0.05", "third", "0"}
	// Divisors that give exact prices, which is what the shortcut for a
	// fixed step works on, and the top of the range, where a band's far edge
	// does not exist.
	exactDivisors := []int64{1, 2, 4, 5, 8, 10, 20, 100, 1000}
	top := k.must(t, k.max())
	modes := []RoundMode{RoundFloor, RoundCeiling, RoundTowards, RoundAway, RoundHalfUp, RoundHalfDown, RoundHalfEven}
	nan := k.must(t, "NaN")
	over := k.must(t, "1e99")
	for range rounds {
		var step N
		if name := steps[r.Intn(len(steps))]; name == "third" {
			step = k.fromInt(1).Div(k.fromInt(3)) // an inexact step
		} else {
			step = k.must(t, name)
		}
		exactPrices := r.Intn(3) > 0
		mode := modes[r.Intn(len(modes))]
		span := int64(1 + r.Intn(3000)) // few bands or many
		items := make([]level[N], r.Intn(200))
		for i := range items {
			divisor := int64(1 + r.Intn(1000))
			if exactPrices {
				divisor = exactDivisors[r.Intn(len(exactDivisors))]
			}
			price := k.fromInt(r.Int63n(2*span+1) - span).Div(k.fromInt(divisor))
			switch r.Intn(60) {
			case 3:
				price = top.Sub(k.fromInt(r.Int63n(3))) // at the top of the range
			case 4:
				price = top.Neg().Add(k.fromInt(r.Int63n(3)))
			case 5:
				price = price.Div(k.fromInt(7)) // an inexact price among exact ones
			case 0:
				price = nan
			case 1:
				price = over
			case 2:
				price = over.Neg()
			}
			items[i] = level[N]{Price: price, Qty: k.fromInt(r.Int63n(1_000_000)).Div(k.fromInt(1000)), Count: 1}
		}
		byPrice := func(a, b level[N]) int { return a.Price.Cmp(b.Price) }
		order := []string{"shuffled", "ascending", "descending", "nearly sorted"}[r.Intn(4)]
		switch order {
		case "ascending":
			slices.SortFunc(items, byPrice)
		case "descending":
			slices.SortFunc(items, byPrice)
			slices.Reverse(items)
		case "nearly sorted":
			slices.SortFunc(items, byPrice)
			for n := len(items) / 10; n > 0; n-- {
				i, j := r.Intn(len(items)), r.Intn(len(items))
				items[i], items[j] = items[j], items[i]
			}
		}
		for i := range items {
			items[i].Tag = i
		}
		what := k.name + " " + order + " step " + step.String() + " mode " + mode.String()
		quantize := func(p N) N { return p.Quantize(step, mode) }
		want := checkBands(t, what, items, quantize)

		// Band itself is BandFunc with Quantize as the function.
		if got := Band(nil, items, step, mode, levelPrice[N], levelMerge[N]); !slices.Equal(got, want) {
			t.Fatalf("%s: Band gave %v, want %v", what, got, want)
		}
	}
}

func TestBand(t *testing.T) {
	rounds := soak(3000)
	if quick() {
		rounds = 300
	}
	t.Run("Numeric24", func(t *testing.T) { testBand(t, kind24, rounds) })
	t.Run("Numeric", func(t *testing.T) { testBand(t, kind32, rounds) })
}

func testBandCases[N bandNum[N]](t *testing.T, k kind[N]) {
	parse := func(prices ...string) []level[N] {
		items := make([]level[N], len(prices))
		for i, p := range prices {
			items[i] = level[N]{Price: k.must(t, p), Qty: k.fromInt(int64(i + 1)), Count: 1, Tag: i}
		}
		return items
	}
	text := func(bands []level[N]) string {
		s := ""
		for _, b := range bands {
			s += b.Price.String() + ":" + b.Qty.String() + " "
		}
		return s
	}
	for _, tc := range []struct {
		name   string
		prices []string
		step   string
		mode   RoundMode
		want   string
	}{
		{"asks round up", []string{"100.01", "100.05", "100.10", "100.11", "100.25"}, "0.1", RoundCeiling, "100.1:6 100.2:4 100.3:5 "},
		{"bids round down, order kept", []string{"99.99", "99.95", "99.90", "99.89", "99.75"}, "0.1", RoundFloor, "99.9:6 99.8:4 99.7:5 "},
		{"a price on a boundary is its own band", []string{"1", "1.1", "1.2"}, "0.1", RoundFloor, "1:1 1.1:2 1.2:3 "},
		{"negative prices round down away from zero", []string{"-0.15", "-0.11", "-0.05", "0.05"}, "0.1", RoundFloor, "-0.2:3 -0.1:3 0:4 "},
		{"zero is one band whatever its sign", []string{"-0.04", "0", "0.04"}, "0.1", RoundHalfEven, "0:6 "},
		{"a first price of exactly zero", []string{"0", "0.04", "1", "0"}, "0.1", RoundFloor, "0:7 1:3 "},
		{"unsorted, second band above the first", []string{"5", "7", "1", "5.5", "7.9", "3"}, "1", RoundFloor, "1:3 3:6 5:5 7:7 "},
		{"unsorted, second band below the first", []string{"5", "3", "7", "5.5", "1", "7.9"}, "1", RoundFloor, "7:9 5:5 3:2 1:5 "},
		{"a wide step", []string{"12", "149", "150", "999"}, "150", RoundFloor, "0:3 150:3 900:4 "},
		{"one item", []string{"1.23"}, "0.5", RoundFloor, "1:1 "},
		{"no items", nil, "0.5", RoundFloor, ""},
		{"a zero step has no bands", []string{"1", "2"}, "0", RoundFloor, "NaN:3 "},
		{"a NaN step has no bands", []string{"1", "2"}, "NaN", RoundFloor, "NaN:3 "},
		{"a negative step is its size", []string{"1.27", "1.21"}, "-0.1", RoundFloor, "1.2:3 "},
		{"NaN prices gather below every number", []string{"2", "NaN", "1", "NaN"}, "1", RoundFloor, "2:1 1:3 NaN:6 "},
		{"NaN is below every number, so NaN second means descending", []string{"1", "NaN", "2", "NaN"}, "1", RoundFloor, "2:3 1:1 NaN:6 "},
		{"NaN first means ascending", []string{"NaN", "2", "1", "NaN"}, "1", RoundFloor, "NaN:5 1:3 2:2 "},
		// An inexact price stands for a little more than its digits, so it
		// can round differently from the exact price with the same digits,
		// and tells nothing about the exact prices around it.
		{"an inexact price on a band's upper edge rounds up past it", []string{"1", "~1", "1"}, "1", RoundCeiling, "1:4 2:2 "},
		{"an inexact price on a band's lower edge rounds down past it", []string{"-1", "~-1", "-1"}, "1", RoundFloor, "-1:4 -2:2 "},
		{"an approximate price is banded on its digits alone, and its band says so", []string{"1", "~~1", "1"}, "1", RoundCeiling, "~~1:6 "},
		{"an approximate half rounds as an exact one", []string{"~~0.5", "0.5", "0.5"}, "1", RoundHalfDown, "~~0:6 "},
		{"a band is as doubtful as its most doubtful price, in any order", []string{"0.5", "0.5", "~~0.5"}, "1", RoundHalfDown, "~~0:6 "},
		{"an approximate price out of order marks its band", []string{"1", "2", "3", "~~1.2"}, "1", RoundFloor, "~~1:5 2:2 3:3 "},
		{"an overflow reached through an inexact price marks its band", []string{"<1", "~<1"}, "1", RoundAway, "~<" + k.max() + ":3 "},
		{"an inexact half rounds up, an exact half down", []string{"~0.5", "0.5", "0.5"}, "1", RoundHalfDown, "1:1 0:5 "},
		{"an inexact price opens a band without describing it", []string{"1", "~7.3", "7.2", "3", "7.1"}, "1", RoundHalfUp, "1:1 3:4 7:10 "},
		{"an out of order price leaves the last band's span alone", []string{"1", "5", "1.4", "5.4", "3", "5.2"}, "1", RoundHalfUp, "1:4 3:5 5:12 "},
	} {
		items := parse(tc.prices...)
		got := Band(nil, items, k.must(t, tc.step), tc.mode, levelPrice[N], levelMerge[N])
		if text(got) != tc.want {
			t.Errorf("%s %s: %q, want %q", k.name, tc.name, text(got), tc.want)
		}
	}

	// Under BandFunc the marks are whatever the function gives, and a band
	// carries the most doubtful of them in whatever order they come.
	same := func(p N) N { return p }
	for _, tc := range []struct {
		prices []string
		want   string
	}{
		{[]string{"1", "~1"}, "~1:3 "},
		{[]string{"~1", "1"}, "~1:3 "},
		{[]string{"~1", "~~1"}, "~~1:3 "},
		{[]string{"~~1", "~1"}, "~~1:3 "},
		{[]string{"1", "~~1", "~1"}, "~~1:6 "},
		{[]string{"1", "1"}, "1:3 "},
		{[]string{"-1", "~-1"}, "~-1:3 "},
		{[]string{"~-1", "-1"}, "~-1:3 "},
		{[]string{"-1", "~~-1", "~-1"}, "~~-1:6 "},
		{[]string{"~-1", "-1", "~~-1"}, "~~-1:6 "},
		{[]string{"-<1", "~-<1"}, "~-<" + k.max() + ":3 "},
		{[]string{"~-<1", "-<1"}, "~-<" + k.max() + ":3 "},
		{[]string{"<1", "~<1", "<1"}, "~<" + k.max() + ":6 "},
		// Zeros as doubtful as each other differ in their sign, and the band
		// is the same whichever comes first.
		{[]string{"~~0", "~~-0"}, "~~0:3 "},
		{[]string{"~~-0", "~~0"}, "~~0:3 "},
		{[]string{"~~-0", "~~-0"}, "~~-0:3 "},
		{[]string{"~-0", "~0", "~-0"}, "~0:6 "},
		{[]string{"~0", "~-0", "~-0"}, "~0:6 "},
	} {
		if got := text(BandFunc(nil, parse(tc.prices...), same, levelPrice[N], levelMerge[N])); got != tc.want {
			t.Errorf("%s BandFunc of %v by its own price: %q, want %q", k.name, tc.prices, got, tc.want)
		}
	}

	// Bands that are not all one width: a table of thresholds.
	bounds := []N{k.fromInt(0), k.fromInt(1), k.fromInt(10), k.fromInt(100)}
	table := func(p N) N {
		b := k.fromInt(-1) // below every threshold
		for _, bound := range bounds {
			if p.Cmp(bound) >= 0 {
				b = bound
			}
		}
		return b
	}
	items := parse("0.5", "250", "3", "-4", "99.999", "1", "10", "7")
	if got := checkBands(t, k.name+" thresholds", items, table); text(got) != "-1:4 0:1 1:17 10:12 100:2 " {
		t.Errorf("%s thresholds: %q", k.name, text(got))
	}

	// A band function need not be monotonic: here whole prices alternate
	// between two bands, so a price between two prices of one band is not
	// in it, and nothing may be assumed from the prices already seen.
	two := k.fromInt(2)
	parity := func(p N) N { return p.Quantize(k.fromInt(1), RoundFloor).Mod(two) }
	items = parse("2", "4", "3", "6", "5", "4.5", "3.5", "8")
	if got := checkBands(t, k.name+" parity", items, parity); text(got) != "0:21 1:15 " {
		t.Errorf("%s parity: %q", k.name, text(got))
	}

	// An inexact step gives inexact bands. Exact prices equal to a band's
	// digits, and either side of them, must land where Quantize puts them.
	third := k.fromInt(1).Div(k.fromInt(3))
	for _, mode := range []RoundMode{RoundFloor, RoundCeiling, RoundHalfUp, RoundHalfDown, RoundTowards, RoundAway} {
		var prices []N
		for n := int64(-4); n <= 4; n++ {
			edge := third.Mul(k.fromInt(n)).Add(k.fromInt(0)) // the band's digits
			exactEdge := k.must(t, strings.TrimPrefix(edge.String(), "~"))
			tiny := k.must(t, "0.000000000000000000000000000000000001")
			prices = append(prices, exactEdge.Add(k.must(t, "0.1")), exactEdge, exactEdge.Add(tiny), exactEdge.Sub(tiny), exactEdge)
		}
		for _, reverse := range []bool{false, true} {
			items := make([]level[N], len(prices))
			for i, p := range prices {
				items[i] = level[N]{Price: p, Qty: k.fromInt(int64(i + 1)), Count: 1, Tag: i}
			}
			if reverse {
				slices.Reverse(items)
			}
			band := func(p N) N { return p.Quantize(third, mode) }
			want := checkBands(t, k.name+" inexact step", items, band)
			got := Band(nil, items, third, mode, levelPrice[N], levelMerge[N])
			if text(got) != text(want) {
				t.Errorf("%s inexact step, mode %v: %q, want %q", k.name, mode, text(got), text(want))
			}
		}
	}

	// The values themselves can be banded: distinct bands, nothing merged.
	values := []N{k.must(t, "1.27"), k.must(t, "1.21"), k.must(t, "1.34")}
	distinct := Band(nil, values, k.must(t, "0.1"), RoundFloor,
		func(v *N) *N { return v }, func(_, _ *N) {})
	if len(distinct) != 2 || distinct[0].String() != "1.2" || distinct[1].String() != "1.3" {
		t.Errorf("%s: banding plain values gave %v", k.name, distinct)
	}
}

func TestBandCases(t *testing.T) {
	testBandCases(t, kind24)
	testBandCases(t, kind32)
}

// The span that spares a division is checked for doing its job, as well as
// for giving the right bands. In a feed whose items share a band, Band reads
// each price once and little more; without the span it reads every price
// twice, once to round it and once to compare the band it gets.
func TestBandReadsEachPriceOnce(t *testing.T) {
	testBandReadsEachPriceOnce(t, kind24)
	testBandReadsEachPriceOnce(t, kind32)
}

func testBandReadsEachPriceOnce[N bandNum[N]](t *testing.T, k kind[N]) {
	const n = 100
	hundredth := k.must(t, "0.01")
	run := func(start string, by int64) []level[N] {
		items := make([]level[N], n)
		p := k.must(t, start)
		for i := range items {
			items[i] = level[N]{Price: p, Qty: k.fromInt(1), Count: 1, Tag: i}
			p = p.Add(hundredth.Mul(k.fromInt(by)))
		}
		return items
	}
	// Half modes know only the prices they have seen in a band, so the two
	// ends of the band come first and the rest lie between them.
	between := run("4.52", 1)[:n-2]
	between = append([]level[N]{{Price: k.must(t, "5.49"), Qty: k.fromInt(1), Count: 1}, {Price: k.must(t, "4.51"), Qty: k.fromInt(1), Count: 1}}, between...)
	for _, tc := range []struct {
		name  string
		items []level[N]
		mode  RoundMode
		band  string
	}{
		{"floor, rising", run("5", 1), RoundFloor, "5"},
		{"floor, falling", run("5.99", -1), RoundFloor, "5"},
		{"ceiling, rising", run("4.01", 1), RoundCeiling, "5"},
		{"ceiling, falling", run("5", -1), RoundCeiling, "5"},
		{"floor, every price on the band", run("5", 0), RoundFloor, "5"},
		{"ceiling, every price on the band", run("5", 0), RoundCeiling, "5"},
		{"half even, between two seen", between, RoundHalfEven, "5"},
		{"half up, between two seen", between, RoundHalfUp, "5"},
		{"half down, one price repeated", run("5.2", 0), RoundHalfDown, "5"},
		{"away, one price repeated", run("4.2", 0), RoundAway, "5"},
	} {
		reads := 0
		price := func(l *level[N]) *N {
			reads++
			return &l.Price
		}
		got := Band(nil, tc.items, k.fromInt(1), tc.mode, price, levelMerge[N])
		if len(got) != 1 || got[0].Price.String() != tc.band || got[0].Count != n {
			t.Errorf("%s %s: bands %v, want one band at %s holding all %d", k.name, tc.name, got, tc.band, n)
		}
		if reads > n+4 {
			t.Errorf("%s %s: the price was read %d times for %d items; the span is not sparing the division", k.name, tc.name, reads, n)
		}
	}
}
