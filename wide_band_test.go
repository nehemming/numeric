package numeric_test

import (
	"slices"
	"testing"

	"github.com/nehemming/numeric"
)

type wideLevel[T comparable] struct {
	price T
	count int
}

func TestWideBands(t *testing.T) {
	t.Run("N384", func(t *testing.T) {
		checkWideBands(t, numeric.N384MustFromString, numeric.N384Band[wideLevel[numeric.N384]], numeric.N384BandFunc[wideLevel[numeric.N384]])
	})
	t.Run("N512", func(t *testing.T) {
		checkWideBands(t, numeric.N512MustFromString, numeric.N512Band[wideLevel[numeric.N512]], numeric.N512BandFunc[wideLevel[numeric.N512]])
	})
}

func checkWideBands[T comparable](t *testing.T, parse func(string) T,
	band func([]wideLevel[T], []wideLevel[T], T, numeric.RoundMode, func(*wideLevel[T]) *T, func(*wideLevel[T], *wideLevel[T])) []wideLevel[T],
	custom func([]wideLevel[T], []wideLevel[T], func(T) T, func(*wideLevel[T]) *T, func(*wideLevel[T], *wideLevel[T])) []wideLevel[T],
) {
	t.Helper()
	price := func(l *wideLevel[T]) *T { return &l.price }
	merge := func(dst, item *wideLevel[T]) { dst.count += item.count }
	level := func(s string, count int) wideLevel[T] { return wideLevel[T]{parse(s), count} }
	for _, tc := range []struct {
		name   string
		step   string
		mode   numeric.RoundMode
		prices []string
		want   []wideLevel[T]
	}{
		{"shuffled", "1", numeric.RoundFloor, []string{"1.1", "1.9", "3", "5", "7", "4", "0", "3.2"},
			[]wideLevel[T]{level("0", 1), level("1", 2), level("3", 2), level("4", 1), level("5", 1), level("7", 1)}},
		{"descending", "2e-72", numeric.RoundCeiling, []string{"6e-72", "5e-72", "2e-72", "4e-72", "0", "-1e-72"},
			[]wideLevel[T]{level("6e-72", 2), level("4e-72", 1), level("2e-72", 1), level("0", 2)}},
		{"half even", "1", numeric.RoundHalfEven, []string{"2.1", "1.5", "2.5", "2", "2.6"},
			[]wideLevel[T]{level("2", 4), level("3", 1)}},
		{"invalid step", "0", numeric.RoundFloor, []string{"NaN", "2", "-3"},
			[]wideLevel[T]{level("NaN", 3)}},
	} {
		// Band in place so that an out-of-order insertion must preserve unread input.
		items := make([]wideLevel[T], len(tc.prices))
		for i, s := range tc.prices {
			items[i] = level(s, 1)
		}
		got := band(items[:0], items, parse(tc.step), tc.mode, price, merge)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}

	// Existing output stays separate. Among equal prices the least certain
	// mark wins, even if a more precise price arrives later.
	dst := []wideLevel[T]{level("1", 9)}
	items := []wideLevel[T]{level("1", 1), level("~1", 2), level("~~1", 4), level("1", 8)}
	got := custom(dst, items, func(x T) T { return x }, price, merge)
	want := []wideLevel[T]{level("1", 9), level("~~1", 15)}
	if !slices.Equal(got, want) {
		t.Errorf("custom bands: got %v, want %v", got, want)
	}
}
