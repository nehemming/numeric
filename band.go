package numeric

// Number is the constraint met by the two numeric types, Numeric and
// Numeric24. It lets one generic function, such as Band, serve both.
type Number[N any] interface {
	Numeric | Numeric24
	Add(other N) N
	Sub(other N) N
	Abs() N
	Quantize(step N, mode RoundMode) N
	Cmp(other N) int
	IsExact() bool
	HasUnderflow() bool
	Max(other N) N
}

// Band gathers items into bands of a fixed width and merges the items that
// share a band. It is the aggregation a level-2 price feed needs: many price
// levels in, one level per band out, with the quantities added together.
//
// The band of an item is its price rounded to a multiple of step in the
// direction mode gives, exactly as Quantize does: RoundFloor puts 101.27 in
// the band 101.2 for a step of 0.1, RoundCeiling in 101.3. price says which
// field of an item is its price, by returning a pointer to it.
//
// The first item met in a band is copied to the result with its price
// replaced by the band; merge is then called once for every later item in
// that band, with the band's entry and the item, to add the item in. The
// result is therefore of the same type as the input:
//
//	type Level struct{ Price, Qty numeric.Numeric }
//
//	bands = numeric.Band(bands[:0], levels, tick, numeric.RoundFloor,
//		func(l *Level) *numeric.Numeric { return &l.Price },
//		func(band, l *Level) { band.Qty = band.Qty.Add(l.Qty) })
//
// The bands are appended to dst and the extended slice is returned, as append
// does; nothing is allocated when dst has room. Bands already in dst are left
// alone and are not merged into. dst may be items[:0], which bands the items
// in place; it must not overlap items in any other way.
//
// The result is in band order and each band appears once, whatever order the
// items are in. The order is ascending if the second band met is above the
// first and descending otherwise, so one side of an order book, sorted either
// way, comes out sorted the same way and is banded in a single pass. Items in
// no particular order cost a search for each item and a move for each new
// band.
//
// A price that is NaN has the band NaN, and so has every price when step is
// zero or NaN: such items are gathered in one band, which sorts below every
// number, and are not dropped. A price that has overflowed has the band
// Quantize gives it. That is an overflow of the same sign where rounding
// cannot bring the price back into range, as with a step of 0.1 or 1 or any
// step under RoundAway, and such prices gather in one band for each sign.
// Otherwise the band is not known, and the price joins the NaN band.
//
// A price that is not exact is banded as Quantize rounds it: a truncated one
// as its digits and a little more, an approximate one on its digits alone.
// In the one case Quantize cannot decide, a half mode with a truncated price
// a hair short of the middle of an odd step, the band is the one its digits
// give, marked approximate.
// Bands are compared as numbers, so the inexact marks never separate two
// prices. A band carries the most doubtful mark of the prices that were
// rounded into it, whatever order they came in: a band with no mark holds
// only items that certainly belong to it.
//
// Under BandFunc that is the most doubtful mark the function returned for
// the band.
func Band[T any, N Number[N]](dst, items []T, step N, mode RoundMode, price func(*T) *N, merge func(band, item *T)) []T {
	return bandItems(dst, items, step, mode, nil, price, merge)
}

// BandFunc is Band with the bands chosen by a function in place of a fixed
// step: band returns the band a price belongs to. It suits bands that are not
// all the same width, such as a percentage of a reference price, or a table
// of thresholds.
//
// band must return the same band every time it is given the same price. Two
// prices are in one band when the values it returns for them compare equal.
// It need not keep prices in order: every price is passed to it.
func BandFunc[T any, N Number[N]](dst, items []T, band func(N) N, price func(*T) *N, merge func(band, item *T)) []T {
	var none N
	return bandItems(dst, items, none, RoundTowards, band, price, merge)
}

// bandItems is the body of Band and BandFunc: band chooses the band of a
// price, or is nil for the fixed step and mode given.
//
// The bands found so far are dst[base:], kept in band order, ascending or
// descending as dir says. Only pointers into dst and items are ever handed to
// the callbacks, never the address of a local, so nothing here escapes to the
// heap.
//
// Rounding a price to a step costs a division, and in a sorted feed most
// items fall in the band of the item before. For a fixed step that can often
// be seen without dividing. Rounding is monotonic: a price between two
// prices of one band is in that band too. So a span of prices known to share
// the previous item's band is kept, and a price inside it joins that band
// directly. The span starts as the band and the price that produced it,
// since a band rounds to itself, and for the two modes whose bands are plain
// intervals it is the whole band at once: [band, band+step) rounding down,
// (band-step, band] rounding up. Only exact values take part, because an
// inexact price stands for a value a little beyond its digits, which may
// round differently from the exact price with the same digits.
//
//go:noinline
func bandItems[T any, N Number[N]](dst, items []T, step N, mode RoundMode, band func(N) N, price func(*T) *N, merge func(band, item *T)) []T {
	base := len(dst)
	dir := 0 // +1 ascending, -1 descending, 0 not yet known

	// The span of exact prices known to be in the band dst[last], which is
	// the band of the previous item; last is -1 when nothing is known.
	var lo, hi N
	loOpen, hiOpen := false, false
	last := -1
	width := step.Abs()

	for i := range items {
		p := *price(&items[i])
		exact := band == nil && p.IsExact()
		if exact && last >= 0 {
			below, above := p.Cmp(lo), p.Cmp(hi)
			if (below > 0 || below == 0 && !loOpen) && (above < 0 || above == 0 && !hiOpen) {
				merge(&dst[last], &items[i])
				continue
			}
		}

		var b N
		if band != nil {
			b = band(p)
		} else {
			b = p.Quantize(step, mode)
		}

		// Find the band: at is where it is, or where it is to be inserted.
		end := len(dst)
		at, found, inOrder := end, false, true
		if end > base {
			// The last band first: items in order either extend it or
			// follow it.
			c := b.Cmp(*price(&dst[end-1])) // -1, 0 or +1
			if dir == 0 {
				dir = c
			}
			switch {
			case c == 0:
				at, found = end-1, true
			case c != dir:
				// Out of order: find the first band at or beyond b. The last
				// band is known to lie beyond it.
				from, to := base, end-1
				for from < to {
					mid := int(uint(from+to) >> 1)
					if (*price(&dst[mid])).Cmp(b) == -dir {
						from = mid + 1
					} else {
						to = mid
					}
				}
				at, found, inOrder = from, (*price(&dst[from])).Cmp(b) == 0, false
			}
		}
		if found {
			if !b.IsExact() {
				// The band is as doubtful as its most doubtful member: a
				// marked price takes the place of an unmarked one. Of two
				// that are both marked, or both not, Max takes the one that
				// claims less, and puts zeros of either sign in a fixed
				// order, so that the order the items came in does not show.
				have := price(&dst[at])
				switch {
				case b.HasUnderflow() && !(*have).HasUnderflow():
					*have = b
				case b.HasUnderflow() == (*have).HasUnderflow():
					*have = (*have).Max(b)
				}
			}
			merge(&dst[at], &items[i])
		} else {
			// A new band. The item is appended before anything is moved, so
			// that it is safely copied even when dst and items share their
			// storage.
			dst = append(dst, items[i])
			if at < end {
				first := dst[end]
				copy(dst[at+1:], dst[at:end])
				dst[at] = first
			}
			*price(&dst[at]) = b
		}

		// What is now known about the band at dst[at]. Nothing is kept for an
		// item that arrived out of order: the next is then unlikely to share
		// its band, and working out the span would be wasted.
		same := found && at == last
		last = -1
		if !exact || !inOrder || !b.IsExact() {
			continue // an exact band also means the step is exact and not zero
		}
		switch mode {
		case RoundFloor:
			if edge := b.Add(width); edge.IsExact() {
				lo, hi, loOpen, hiOpen, last = b, edge, false, true, at
				continue
			}
		case RoundCeiling:
			if edge := b.Sub(width); edge.IsExact() {
				lo, hi, loOpen, hiOpen, last = edge, b, true, false, at
				continue
			}
		default:
			// The other modes have no simple interval: handled below.
		}
		// Any other mode, or a band at the edge of the range: the prices
		// seen in the band so far, and the band itself.
		if !same {
			// A span carried over from the same band is a closed one: the
			// band's far edge was out of range last time too.
			lo, hi, loOpen, hiOpen = b, b, false, false
		}
		if p.Cmp(lo) < 0 {
			lo = p
		}
		if p.Cmp(hi) > 0 {
			hi = p
		}
		last = at
	}
	return dst
}
