package numeric_test

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"github.com/nehemming/numeric"
)

// A Numeric is a plain value with no pointers, so sharing one between
// goroutines is as safe as sharing an int. The only state the package keeps
// is the pool of buffers behind fmt formatting. This test hammers that pool,
// and everything else, from many goroutines at once and checks every answer;
// under the race detector it also shows there is no unsynchronised access.
func TestConcurrentUse(t *testing.T) {
	shared := numeric.MustFromString("1234.5678")
	shared24 := numeric.Numeric24MustFromString("1234.5678")
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Go(func() {
			for i := range 500 {
				n := numeric.FromInt(int64(g*1000 + i))
				want := fmt.Sprintf("%d.50", g*1000+i)
				half := n.Add(numeric.MustFromString("0.5"))
				if got := fmt.Sprintf("%.2f", half); got != want {
					t.Errorf("goroutine %d: %%.2f gave %s, want %s", g, got, want)
					return
				}
				if got := fmt.Sprintf("%v|%10.1f|%s", shared, shared24, half); got != "1234.5678|    1234.6|"+want[:len(want)-1] {
					t.Errorf("goroutine %d: formatting gave %q", g, got)
					return
				}
				back, err := numeric.Parse(half.String())
				if err != nil || back != half {
					t.Errorf("goroutine %d: %s parsed back as %s (%v)", g, half, back, err)
					return
				}
				out, err := json.Marshal(struct{ A, B numeric.Numeric }{shared, half})
				if err != nil || string(out) != `{"A":"1234.5678","B":"`+half.String()+`"}` {
					t.Errorf("goroutine %d: JSON gave %s (%v)", g, out, err)
					return
				}
				if p := shared.Mul(n).Div(shared); n.IsZero() != p.IsZero() || (!n.IsZero() && p != n) {
					t.Errorf("goroutine %d: %s*%s/%s gave %s", g, shared, n, shared, p)
					return
				}
				if p := shared.Pow(3).Sub(shared.Mul(shared).Mul(shared)); !p.IsZero() {
					t.Errorf("goroutine %d: the cube of %s differs by %s", g, shared, p)
					return
				}
			}
		})
	}
	wg.Wait()
	if shared.String() != "1234.5678" || shared24.String() != "1234.5678" {
		t.Errorf("the shared values changed to %s and %s", shared, shared24)
	}
}

// An append function may be handed the start of a line that is already
// filled in, to patch a number into it. So, like append itself, the Append
// methods must change nothing but the bytes they return: not the bytes
// before, and not the spare capacity after. This checks every Append method
// of both types at every amount of spare capacity, short and ample.
func TestAppendWritesOnlyItsResult(t *testing.T) {
	texts := []string{
		"0", "1", "-1", "1.5", "2", "-0.000000000000000000000000000000000001", "123456789.123456789",
		"1234567890.1234567891", "0.1", "0.123456789012345678", "999999999999999999.999999999999999999999999999999999999",
		"-999999999999999999.999999999999999999999999999999999999", "100000000000000000", "1e-9", "1e-10", "1e-27",
		"0.5", "0.999999999", "1.000000001", "42.42", "~0.333333333333333333333333333333333333", "NaN",
	}
	type appender struct {
		name string
		do   func(b []byte) []byte
	}
	var cases []appender
	add := func(name string, do func(b []byte) []byte) { cases = append(cases, appender{name, do}) }
	for _, text := range texts {
		n, n24 := numeric.MustFromString(text), numeric.Numeric24MustFromString(text)
		add("Numeric("+text+").AppendText", func(b []byte) []byte { out, _ := n.AppendText(b); return out })
		add("Numeric24("+text+").AppendText", func(b []byte) []byte { out, _ := n24.AppendText(b); return out })
		add("Numeric("+text+").AppendBinary", func(b []byte) []byte { out, _ := n.AppendBinary(b); return out })
		add("Numeric24("+text+").AppendBinary", func(b []byte) []byte { out, _ := n24.AppendBinary(b); return out })
		for _, places := range []int{0, 1, 2, 8, 9, 10, 17, 18, 19, 27, 35, 36} {
			add(fmt.Sprintf("Numeric(%s).AppendFixed(%d)", text, places), func(b []byte) []byte { return n.AppendFixed(b, places) })
			add(fmt.Sprintf("Numeric24(%s).AppendFixed(%d)", text, places), func(b []byte) []byte { return n24.AppendFixed(b, places) })
		}
	}
	for _, wide := range []string{"123456789012345678901234567890123456.123456789012345678901234567890123456", "1e35", "<1"} {
		n := numeric.MustFromString(wide)
		add("Numeric("+wide+").AppendText", func(b []byte) []byte { out, _ := n.AppendText(b); return out })
		add("Numeric("+wide+").AppendFixed(3)", func(b []byte) []byte { return n.AppendFixed(b, 3) })
	}

	const prefix, filler = "PREFIX>", 0xAA
	for _, c := range cases {
		want := string(c.do(nil))
		for spare := range 171 {
			line := make([]byte, len(prefix)+spare)
			copy(line, prefix)
			for i := len(prefix); i < len(line); i++ {
				line[i] = filler
			}
			got := c.do(line[:len(prefix)])
			if string(got) != prefix+want || string(line[:len(prefix)]) != prefix {
				t.Fatalf("%s with %d spare bytes gave %q, want %q", c.name, spare, got, prefix+want)
			}
			if inPlace := &got[0] == &line[0]; inPlace != (spare >= len(want)) {
				t.Fatalf("%s: %d bytes of text and %d spare, but written in place is %v", c.name, len(want), spare, inPlace)
			}
			// With room, nothing after the text is touched. Without it the
			// text goes somewhere new, and the line is left as it was.
			after := len(prefix)
			if spare >= len(want) {
				after += len(want)
			}
			for i := after; i < len(line); i++ {
				if line[i] != filler {
					t.Fatalf("%s with %d spare bytes returned %q and also overwrote byte %d of the spare capacity",
						c.name, spare, want, i-len(prefix))
				}
			}
		}
	}
}
