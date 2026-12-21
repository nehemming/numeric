package checks

import (
	"fmt"
	"io"
	"math"
	"math/big"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/nehemming/numeric"
)

// Compare runs the same calculations three ways, with float64, with
// shopspring's Decimal and with numeric.Numeric, and writes a table to w
// that puts them side by side: how long each takes, how much it allocates,
// and how far its answer is from the true one.
//
// It is a measurement, not a test: nothing fails. Float64 is there because it
// is the fastest way to do arithmetic, and the table shows what that speed
// costs in accuracy. The true answer of every calculation is worked out
// separately with exact rational arithmetic (math/big.Rat).
//
// benchTime is how long each measurement runs; 300ms is steady enough to
// read, a few milliseconds is enough to see that it works. With markdown set
// the table is written as a Markdown table.
//
// Run it from this directory with:
//
//	go run ./cmd/compare
func Compare(w io.Writer, benchTime time.Duration, markdown bool) error {
	rows := Measure(benchTime)
	if markdown {
		return writeMarkdown(w, rows)
	}
	return writeText(w, rows)
}

// Timing is the cost of one way of doing a calculation and the size of its
// error.
type Timing struct {
	// Ns is nanoseconds for one operation and Allocs heap allocations for
	// one operation. The cost of calling the measured function is taken off.
	Ns, Allocs float64
	// Err is the distance of the answer from the true one. It is 0 when the
	// answer is exact and NaN when the calculation has no numeric answer to
	// judge.
	Err float64
}

// Row is one calculation, done three ways.
type Row struct {
	Name                    string
	Float, Decimal, Numeric Timing
}

// impl is one way of doing a calculation: run does it once, value does it
// once and returns the answer as an exact rational.
type impl struct {
	run   func()
	value func() *big.Rat
}

type compareCase struct {
	name                    string
	float, decimal, numeric impl
	exact                   func() *big.Rat // the true answer; nil if there is none to judge
}

// The results of the measured functions are stored here so that the compiler
// cannot discard the work. Nothing reads them, which is the point.
//
//nolint:unused // written to and never read: they stop the compiler discarding the work being timed
var (
	keepFloat   float64
	keepDecimal decimal.Decimal
	keepNumeric numeric.Numeric
	keepString  string
	keepBool    bool
)

func viaFloat(fn func() float64) impl {
	return impl{
		run: func() { keepFloat = fn() },
		value: func() *big.Rat {
			v := fn()
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil
			}
			return new(big.Rat).SetFloat64(v)
		},
	}
}

func viaDecimal(fn func() decimal.Decimal) impl {
	return impl{
		run:   func() { keepDecimal = fn() },
		value: func() *big.Rat { return fn().Rat() },
	}
}

func viaNumeric(fn func() numeric.Numeric) impl {
	return impl{
		run: func() { keepNumeric = fn() },
		value: func() *big.Rat {
			v := fn()
			if v.IsNaN() || v.HasOverflow() {
				return nil
			}
			r, _ := new(big.Rat).SetString(strings.TrimPrefix(v.String(), "~"))
			return r
		},
	}
}

// timeOnly is for a calculation whose result is not a number.
func timeOnly(fn func()) impl { return impl{run: fn} }

func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		panic("checks: bad rational " + s)
	}
	return r
}

// book is the same thousand price levels in each representation: prices a
// cent apart from 100.00 and quantities to three decimals.
type book struct {
	fPrice, fQty []float64
	dPrice, dQty []decimal.Decimal
	nPrice, nQty []numeric.Numeric
	rPrice, rQty []*big.Rat
}

func newBook(levels int) *book {
	b := &book{}
	for i := range levels {
		price := fmt.Sprintf("%d.%02d", 100+i/100, i%100)
		qty := fmt.Sprintf("%d.%03d", (i*7)%13, (i*37)%1000+1)
		fp, _ := strconv.ParseFloat(price, 64)
		fq, _ := strconv.ParseFloat(qty, 64)
		b.fPrice, b.fQty = append(b.fPrice, fp), append(b.fQty, fq)
		b.dPrice, b.dQty = append(b.dPrice, decimal.RequireFromString(price)), append(b.dQty, decimal.RequireFromString(qty))
		b.nPrice, b.nQty = append(b.nPrice, numeric.MustFromString(price)), append(b.nQty, numeric.MustFromString(qty))
		b.rPrice, b.rQty = append(b.rPrice, rat(price)), append(b.rQty, rat(qty))
	}
	return b
}

type fLevel struct{ price, qty float64 }
type dLevel struct{ price, qty decimal.Decimal }
type nLevel struct{ price, qty numeric.Numeric }

// compareCases builds the calculations. The operands are held in variables,
// not written as constants, so that none of the work is done at compile time.
func compareCases() []compareCase {
	var (
		fa, fb = 0.1, 0.2
		da, db = decimal.RequireFromString("0.1"), decimal.RequireFromString("0.2")
		na, nb = numeric.MustFromString("0.1"), numeric.MustFromString("0.2")

		fPrice, fQty = 1234.5678, 0.000123
		dPrice, dQty = decimal.RequireFromString("1234.5678"), decimal.RequireFromString("0.000123")
		nPrice, nQty = numeric.MustFromString("1234.5678"), numeric.MustFromString("0.000123")

		fOne, fThree = 1.0, 3.0
		dOne, dThree = decimal.RequireFromString("1"), decimal.RequireFromString("3")
		nOne, nThree = numeric.MustFromString("1"), numeric.MustFromString("3")

		fHalf = 1.005
		dHalf = decimal.RequireFromString("1.005")
		nHalf = numeric.MustFromString("1.005")

		fRate = 1.0001
		dRate = decimal.RequireFromString("1.0001")
		nRate = numeric.MustFromString("1.0001")

		text  = "12345.6789"
		fText = 12345.6789
		dText = decimal.RequireFromString(text)
		nText = numeric.MustFromString(text)

		fTick = 0.1
		dTick = decimal.RequireFromString("0.1")
		nTick = numeric.MustFromString("0.1")

		bk = newBook(1000)
	)

	// The levels of the book as records, for banding, and room for the bands.
	fLevels, dLevels, nLevels := make([]fLevel, len(bk.fPrice)), make([]dLevel, len(bk.fPrice)), make([]nLevel, len(bk.fPrice))
	for i := range fLevels {
		fLevels[i] = fLevel{bk.fPrice[i], bk.fQty[i]}
		dLevels[i] = dLevel{bk.dPrice[i], bk.dQty[i]}
		nLevels[i] = nLevel{bk.nPrice[i], bk.nQty[i]}
	}
	fBands, dBands, nBands := make([]fLevel, 0, len(fLevels)), make([]dLevel, 0, len(fLevels)), make([]nLevel, 0, len(fLevels))

	// Banding, each in the way natural to it: the band of a price is the
	// price rounded down to a multiple of the tick, and levels that share a
	// band have their quantities added. The answer judged is the total of
	// band price times band quantity, which a level put in the wrong band
	// changes.
	bandFloat := func() float64 {
		fBands = fBands[:0]
		for _, l := range fLevels {
			band := math.Floor(l.price/fTick) * fTick
			if n := len(fBands); n > 0 && fBands[n-1].price == band {
				fBands[n-1].qty += l.qty
				continue
			}
			fBands = append(fBands, fLevel{band, l.qty})
		}
		total := 0.0
		for _, b := range fBands {
			total += b.price * b.qty
		}
		return total
	}
	bandDecimal := func() decimal.Decimal {
		dBands = dBands[:0]
		for _, l := range dLevels {
			band := l.price.Div(dTick).Floor().Mul(dTick)
			if n := len(dBands); n > 0 && dBands[n-1].price.Equal(band) {
				dBands[n-1].qty = dBands[n-1].qty.Add(l.qty)
				continue
			}
			dBands = append(dBands, dLevel{band, l.qty})
		}
		total := decimal.Zero
		for _, b := range dBands {
			total = total.Add(b.price.Mul(b.qty))
		}
		return total
	}
	nBandPrice := func(l *nLevel) *numeric.Numeric { return &l.price }
	nBandAdd := func(band, l *nLevel) { band.qty = band.qty.Add(l.qty) }
	bandNumeric := func() numeric.Numeric {
		nBands = numeric.Band(nBands[:0], nLevels, nTick, numeric.RoundFloor, nBandPrice, nBandAdd)
		total := numeric.Zero()
		for _, b := range nBands {
			total = total.Add(b.price.Mul(b.qty))
		}
		return total
	}
	bandExact := func() *big.Rat {
		tick, total := rat("0.1"), new(big.Rat)
		for i, p := range bk.rPrice {
			steps := new(big.Rat).Quo(p, tick)
			floor := new(big.Int).Quo(steps.Num(), steps.Denom()) // prices are positive
			band := new(big.Rat).Mul(new(big.Rat).SetInt(floor), tick)
			total.Add(total, band.Mul(band, bk.rQty[i]))
		}
		return total
	}

	notionalExact := func() *big.Rat {
		total := new(big.Rat)
		for i, p := range bk.rPrice {
			total.Add(total, new(big.Rat).Mul(p, bk.rQty[i]))
		}
		return total
	}
	qtyExact := func() *big.Rat {
		total := new(big.Rat)
		for _, q := range bk.rQty {
			total.Add(total, q)
		}
		return total
	}

	return []compareCase{
		{
			name:    "add: 0.1 + 0.2",
			float:   viaFloat(func() float64 { return fa + fb }),
			decimal: viaDecimal(func() decimal.Decimal { return da.Add(db) }),
			numeric: viaNumeric(func() numeric.Numeric { return na.Add(nb) }),
			exact:   func() *big.Rat { return rat("0.3") },
		},
		{
			name: "running total: 0.1 added 1,000 times",
			float: viaFloat(func() float64 {
				total := 0.0
				for range 1000 {
					total += fa
				}
				return total
			}),
			decimal: viaDecimal(func() decimal.Decimal {
				total := decimal.Zero
				for range 1000 {
					total = total.Add(da)
				}
				return total
			}),
			numeric: viaNumeric(func() numeric.Numeric {
				total := numeric.Zero()
				for range 1000 {
					total = total.Add(na)
				}
				return total
			}),
			exact: func() *big.Rat { return rat("100") },
		},
		{
			name:    "multiply: 1234.5678 x 0.000123",
			float:   viaFloat(func() float64 { return fPrice * fQty }),
			decimal: viaDecimal(func() decimal.Decimal { return dPrice.Mul(dQty) }),
			numeric: viaNumeric(func() numeric.Numeric { return nPrice.Mul(nQty) }),
			exact:   func() *big.Rat { return new(big.Rat).Mul(rat("1234.5678"), rat("0.000123")) },
		},
		{
			name:    "divide: 1 / 3",
			float:   viaFloat(func() float64 { return fOne / fThree }),
			decimal: viaDecimal(func() decimal.Decimal { return dOne.Div(dThree) }),
			numeric: viaNumeric(func() numeric.Numeric { return nOne.Div(nThree) }),
			exact:   func() *big.Rat { return big.NewRat(1, 3) },
		},
		{
			name:    "round 1.005 to cents, half up",
			float:   viaFloat(func() float64 { return math.Round(fHalf*100) / 100 }),
			decimal: viaDecimal(func() decimal.Decimal { return dHalf.Round(2) }),
			numeric: viaNumeric(func() numeric.Numeric { return nHalf.Round(2, numeric.RoundHalfUp) }),
			exact:   func() *big.Rat { return rat("1.01") },
		},
		{
			name:    "compound: 1.0001 ^ 365",
			float:   viaFloat(func() float64 { return math.Pow(fRate, 365) }),
			decimal: viaDecimal(func() decimal.Decimal { v, _ := dRate.PowInt32(365); return v }),
			numeric: viaNumeric(func() numeric.Numeric { return nRate.Pow(365) }),
			exact: func() *big.Rat {
				num := new(big.Int).Exp(big.NewInt(10001), big.NewInt(365), nil)
				den := new(big.Int).Exp(big.NewInt(10000), big.NewInt(365), nil)
				return new(big.Rat).SetFrac(num, den)
			},
		},
		{
			name: "notional of 1,000 levels: sum of price x qty",
			float: viaFloat(func() float64 {
				total := 0.0
				for i, p := range bk.fPrice {
					total += p * bk.fQty[i]
				}
				return total
			}),
			decimal: viaDecimal(func() decimal.Decimal {
				total := decimal.Zero
				for i, p := range bk.dPrice {
					total = total.Add(p.Mul(bk.dQty[i]))
				}
				return total
			}),
			numeric: viaNumeric(func() numeric.Numeric {
				total := numeric.Zero()
				for i, p := range bk.nPrice {
					total = total.Add(p.Mul(bk.nQty[i]))
				}
				return total
			}),
			exact: notionalExact,
		},
		{
			name: "VWAP of 1,000 levels",
			float: viaFloat(func() float64 {
				notional, qty := 0.0, 0.0
				for i, p := range bk.fPrice {
					notional += p * bk.fQty[i]
					qty += bk.fQty[i]
				}
				return notional / qty
			}),
			decimal: viaDecimal(func() decimal.Decimal {
				notional, qty := decimal.Zero, decimal.Zero
				for i, p := range bk.dPrice {
					notional = notional.Add(p.Mul(bk.dQty[i]))
					qty = qty.Add(bk.dQty[i])
				}
				return notional.Div(qty)
			}),
			numeric: viaNumeric(func() numeric.Numeric {
				notional, qty := numeric.Zero(), numeric.Zero()
				for i, p := range bk.nPrice {
					notional = notional.Add(p.Mul(bk.nQty[i]))
					qty = qty.Add(bk.nQty[i])
				}
				return notional.Div(qty)
			}),
			exact: func() *big.Rat { return new(big.Rat).Quo(notionalExact(), qtyExact()) },
		},
		{
			name:    "band 1,000 levels to a tick of 0.1",
			float:   viaFloat(bandFloat),
			decimal: viaDecimal(bandDecimal),
			numeric: viaNumeric(bandNumeric),
			exact:   bandExact,
		},
		{
			name:    "parse \"12345.6789\"",
			float:   viaFloat(func() float64 { v, _ := strconv.ParseFloat(text, 64); return v }),
			decimal: viaDecimal(func() decimal.Decimal { v, _ := decimal.NewFromString(text); return v }),
			numeric: viaNumeric(func() numeric.Numeric { v, _ := numeric.FromString(text); return v }),
			exact:   func() *big.Rat { return rat(text) },
		},
		{
			name:    "format 12345.6789 as text",
			float:   timeOnly(func() { keepString = strconv.FormatFloat(fText, 'f', -1, 64) }),
			decimal: timeOnly(func() { keepString = dText.String() }),
			numeric: timeOnly(func() { keepString = nText.String() }),
		},
		{
			name:    "compare: a < b",
			float:   timeOnly(func() { keepBool = fa < fb }),
			decimal: timeOnly(func() { keepBool = da.LessThan(db) }),
			numeric: timeOnly(func() { keepBool = na.IsLessThan(nb) }),
		},
	}
}

// Measure runs every calculation and returns the figures Compare prints.
func Measure(benchTime time.Duration) []Row {
	// What it costs to call a function through the same wrappers that hold
	// the calculations, measured once and taken off every figure.
	var (
		f0 = 1.5
		d0 = decimal.RequireFromString("1.5")
		n0 = numeric.MustFromString("1.5")
	)
	baseFloat, _ := timeIt(viaFloat(func() float64 { return f0 }).run, benchTime)
	baseDecimal, _ := timeIt(viaDecimal(func() decimal.Decimal { return d0 }).run, benchTime)
	baseNumeric, _ := timeIt(viaNumeric(func() numeric.Numeric { return n0 }).run, benchTime)

	cases := compareCases()
	rows := make([]Row, 0, len(cases))
	for _, c := range cases {
		var exact *big.Rat
		if c.exact != nil {
			exact = c.exact()
		}
		one := func(im impl, base float64) Timing {
			ns, allocs := timeIt(im.run, benchTime)
			t := Timing{Ns: math.Max(ns-base, 0), Allocs: allocs, Err: math.NaN()}
			if exact != nil && im.value != nil {
				if v := im.value(); v != nil {
					diff := new(big.Rat).Sub(v, exact)
					t.Err, _ = diff.Abs(diff).Float64()
				}
			}
			return t
		}
		rows = append(rows, Row{
			Name:    c.name,
			Float:   one(c.float, baseFloat),
			Decimal: one(c.decimal, baseDecimal),
			Numeric: one(c.numeric, baseNumeric),
		})
	}
	return rows
}

// timeIt returns the time and the heap allocations of one call of fn. It
// finds how many calls fill benchTime, then takes the fastest of three such
// runs, since anything else the machine is doing can only add time.
func timeIt(fn func(), benchTime time.Duration) (ns, allocs float64) {
	run := func(n int) (time.Duration, uint64) {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		for range n {
			fn()
		}
		elapsed := time.Since(start)
		runtime.ReadMemStats(&after)
		return elapsed, after.Mallocs - before.Mallocs
	}
	n := 1
	for {
		elapsed, _ := run(n)
		if elapsed >= benchTime || n >= 1<<30 {
			break
		}
		// Aim past the target, by at most a hundredfold at a time.
		grow := 100.0
		if elapsed > 0 {
			grow = math.Min(grow, 1.2*float64(benchTime)/float64(elapsed))
		}
		n = int(math.Max(float64(n)*grow, float64(n)+1))
	}
	best, mallocs := run(n)
	for range 2 {
		if elapsed, m := run(n); elapsed < best {
			best, mallocs = elapsed, m
		}
	}
	return float64(best.Nanoseconds()) / float64(n), math.Round(float64(mallocs) / float64(n))
}

// Formatting.

// resolution is the shortest time worth reporting: about one cycle of a
// modern processor. A float64 addition or comparison takes about that long,
// which is less than the measurement can resolve once the cost of the call
// around it has been taken off.
const resolution = 0.3

func formatNs(ns float64) string {
	switch {
	case ns < resolution:
		return fmt.Sprintf("<%.1f ns", resolution)
	case ns < 100:
		return fmt.Sprintf("%.1f ns", ns)
	case ns < 10_000:
		return fmt.Sprintf("%.0f ns", ns)
	}
	return fmt.Sprintf("%.1f µs", ns/1000)
}

func formatCost(t Timing) string {
	if t.Allocs == 0 {
		return formatNs(t.Ns)
	}
	return fmt.Sprintf("%s, %.0f allocs", formatNs(t.Ns), t.Allocs)
}

func formatErr(e float64) string {
	switch {
	case math.IsNaN(e):
		return "-"
	case e == 0:
		return "exact"
	}
	return fmt.Sprintf("%.0e", e)
}

// formatRatio says how numeric's time compares with another: faster, slower,
// or level when they are within 5% of each other. A time below the
// resolution is counted as the resolution, which makes the ratio a bound
// rather than a figure, and it is written as one.
func formatRatio(numeric, other float64) string {
	bound := ""
	if numeric < resolution || other < resolution {
		bound = "over "
	}
	numeric, other = math.Max(numeric, resolution), math.Max(other, resolution)
	switch {
	case other >= numeric*1.05:
		return fmt.Sprintf("%s%.1fx faster", bound, other/numeric)
	case numeric >= other*1.05:
		return fmt.Sprintf("%s%.1fx slower", bound, numeric/other)
	}
	return "level"
}

var compareHeader = []string{
	"calculation",
	"float64", "decimal", "numeric",
	"numeric vs decimal", "numeric vs float64",
	"error: float64", "decimal", "numeric",
}

func rowCells(r Row) []string {
	return []string{
		r.Name,
		formatCost(r.Float), formatCost(r.Decimal), formatCost(r.Numeric),
		formatRatio(r.Numeric.Ns, r.Decimal.Ns), formatRatio(r.Numeric.Ns, r.Float.Ns),
		formatErr(r.Float.Err), formatErr(r.Decimal.Err), formatErr(r.Numeric.Err),
	}
}

func summary(rows []Row) string {
	faster, floatExact, decimalExact, numericExact, judged := 0, 0, 0, 0, 0
	for _, r := range rows {
		if strings.HasSuffix(formatRatio(r.Numeric.Ns, r.Decimal.Ns), "faster") {
			faster++
		}
		if math.IsNaN(r.Numeric.Err) {
			continue
		}
		judged++
		if r.Float.Err == 0 {
			floatExact++
		}
		if r.Decimal.Err == 0 {
			decimalExact++
		}
		if r.Numeric.Err == 0 {
			numericExact++
		}
	}
	return fmt.Sprintf("numeric is faster than decimal in %d of %d calculations. "+
		"Of the %d with a numeric answer, float64 is exact in %d, decimal in %d and numeric in %d; "+
		"numeric's inexact answers are the true value cut at 36 decimal places and are marked as such.",
		faster, len(rows), judged, floatExact, decimalExact, numericExact)
}

func environment() string {
	return fmt.Sprintf("%s %s/%s, %d CPUs", runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.NumCPU())
}

const compareNotes = "Times are for one calculation; allocations are heap allocations for one calculation. " +
	"error is the distance of the answer from the true one, worked out with exact rationals. " +
	"decimal is github.com/shopspring/decimal, which divides to 16 decimal places by default."

func writeText(w io.Writer, rows []Row) error {
	table := make([][]string, 0, 1+len(rows))
	table = append(table, compareHeader)
	for _, r := range rows {
		table = append(table, rowCells(r))
	}
	widths := make([]int, len(compareHeader))
	for _, cells := range table {
		for i, c := range cells {
			widths[i] = max(widths[i], len([]rune(c)))
		}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "float64, shopspring/decimal and numeric side by side (%s)\n\n", environment())
	for n, cells := range table {
		for i, c := range cells {
			pad := strings.Repeat(" ", widths[i]-len([]rune(c)))
			if i == 0 {
				sb.WriteString(c + pad)
			} else {
				sb.WriteString("  " + pad + c)
			}
		}
		sb.WriteString("\n")
		if n == 0 {
			total := 2 * (len(widths) - 1)
			for _, wd := range widths {
				total += wd
			}
			sb.WriteString(strings.Repeat("-", total) + "\n")
		}
	}
	fmt.Fprintf(&sb, "\n%s\n%s\n", summary(rows), compareNotes)
	_, err := io.WriteString(w, sb.String())
	return err
}

func writeMarkdown(w io.Writer, rows []Row) error {
	var sb strings.Builder
	sb.WriteString("| " + strings.Join(compareHeader, " | ") + " |\n")
	sb.WriteString("|---|" + strings.Repeat("--:|", len(compareHeader)-1) + "\n")
	for _, r := range rows {
		sb.WriteString("| " + strings.Join(rowCells(r), " | ") + " |\n")
	}
	fmt.Fprintf(&sb, "\n%s\n\n%s Measured with %s.\n", summary(rows), compareNotes, environment())
	_, err := io.WriteString(w, sb.String())
	return err
}
