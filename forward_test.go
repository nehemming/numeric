package numeric_test

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nehemming/numeric/internal/dec36"
	"github.com/nehemming/numeric/internal/dec72"
	"github.com/nehemming/numeric/n192"
	"github.com/nehemming/numeric/n256"
	"github.com/nehemming/numeric/n384"
	"github.com/nehemming/numeric/n512"
)

// The public types are generated around the internal ones: every method is a
// call to the method of the same name underneath. These tests check that
// nothing was lost or crossed over on the way. Each method of an internal
// type must exist on its public type, and must give the same result for the
// same operands, in the same order.

// forwardTexts are the operands: plain, signed, marked, out of range and NaN.
var forwardTexts = []string{
	"0", "1", "-1", "2.5", "-0.000000000000000000000000000000000001", "19.99", "7",
	"123456789012345678.123456789012345678901234567890123456",
	"~0.333333333333333333333333333333333333", "~~2", "~-0", "NaN", "<1", "-<1",
}

// samplesOf returns the values to try for a parameter of type t. numeric
// gives the operands for a parameter of the numeric type itself.
func samplesOf(t reflect.Type, numeric []reflect.Value) []reflect.Value {
	switch {
	case len(numeric) > 0 && t == numeric[0].Type():
		return numeric
	case t == reflect.TypeFor[n256.RoundMode]():
		return []reflect.Value{reflect.ValueOf(n256.RoundHalfEven), reflect.ValueOf(n256.RoundFloor), reflect.ValueOf(n256.RoundAway), reflect.ValueOf(n256.RoundMode(99))}
	case t.Kind() == reflect.Int:
		return []reflect.Value{reflect.ValueOf(-2), reflect.ValueOf(0), reflect.ValueOf(2), reflect.ValueOf(36), reflect.ValueOf(40)}
	case t == reflect.TypeFor[[]byte]():
		return []reflect.Value{reflect.ValueOf([]byte(nil)), reflect.ValueOf(make([]byte, 0, 200))}
	}
	return nil
}

// eachCall calls fn with every combination of the samples.
func eachCall(samples [][]reflect.Value, fn func(pick []int)) {
	pick := make([]int, len(samples))
	for {
		fn(pick)
		i := 0
		for ; i < len(pick); i++ {
			if pick[i]++; pick[i] < len(samples[i]) {
				break
			}
			pick[i] = 0
		}
		if i == len(pick) {
			return
		}
	}
}

// checkForwarding compares every method of the internal type core with the
// method of the same name on the public type pub. toCore takes a public
// value to the internal one it holds.
func checkForwarding[P, C comparable](t *testing.T, parse func(string) (P, error), parseCore func(string) (C, error), toCore func(P) C, renamed map[string]string) {
	t.Helper()
	var pubs, cores []reflect.Value
	for _, s := range forwardTexts {
		p, err := parse(s)
		c, errCore := parseCore(s)
		if (err == nil) != (errCore == nil) || toCore(p) != c {
			t.Fatalf("parse %q: public %v (%v), internal %v (%v)", s, p, err, c, errCore)
		}
		if err != nil {
			continue
		}
		pubs, cores = append(pubs, reflect.ValueOf(p)), append(cores, reflect.ValueOf(c))
	}
	pubType, coreType := reflect.TypeFor[P](), reflect.TypeFor[C]()

	checked := 0
	for m := range coreType.Methods() {
		name := m.Name
		if to, ok := renamed[name]; ok {
			if to == "" {
				continue
			}
			name = to
		}
		pm, ok := pubType.MethodByName(name)
		if !ok {
			t.Errorf("%s has no method %s", pubType, name)
			continue
		}
		if m.Type.NumIn() != pm.Type.NumIn() || m.Type.NumOut() != pm.Type.NumOut() {
			t.Errorf("%s.%s has a different shape from the internal method", pubType, name)
			continue
		}

		// The samples for each parameter after the receiver, for both sides.
		var pubSamples, coreSamples [][]reflect.Value
		usable := true
		for in := 1; in < m.Type.NumIn(); in++ {
			ps, cs := samplesOf(pm.Type.In(in), pubs), samplesOf(m.Type.In(in), cores)
			if ps == nil || len(ps) != len(cs) {
				usable = false
				break
			}
			pubSamples, coreSamples = append(pubSamples, ps), append(coreSamples, cs)
		}
		if !usable {
			continue // Format and MarshalJSONTo take a writer: see TestForwardedOutput
		}
		checked++

		for r := range pubs {
			eachCall(pubSamples, func(pick []int) {
				pa, ca := make([]reflect.Value, 0, 1+len(pick)), make([]reflect.Value, 0, 1+len(pick))
				pa, ca = append(pa, pubs[r]), append(ca, cores[r])
				for j, k := range pick {
					pa, ca = append(pa, pubSamples[j][k]), append(ca, coreSamples[j][k])
				}
				po, co := pm.Func.Call(pa), m.Func.Call(ca)
				for j := range po {
					got, want := po[j].Interface(), co[j].Interface()
					if core := po[j].MethodByName("Core"); core.IsValid() {
						got = core.Call(nil)[0].Interface() // a public numeric type, of this width or another
					}
					if f, ok := got.(float64); ok {
						got, want = math.Float64bits(f), math.Float64bits(want.(float64))
					}
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("%s.%s%v: result %d is %v, the internal method gives %v", pubType, name, pa, j, got, want)
					}
				}
			})
		}
	}
	if checked < 45 {
		t.Errorf("only %d methods of %s were compared", checked, pubType)
	}

	// Nothing public is left over that has no internal method behind it,
	// beyond the ones the public package adds itself.
	for pm := range pubType.Methods() {
		name := pm.Name
		if _, ok := coreType.MethodByName(name); ok || name == "Core" || slices.Contains([]string{"N128", "I128", "U128", "I256", "U256"}, name) {
			continue
		}
		found := false
		for _, to := range renamed {
			found = found || to == name
		}
		if !found {
			t.Errorf("%s.%s has no internal method behind it", pubType, name)
		}
	}
}

func TestPublicTypesForwardEveryMethod(t *testing.T) {
	checkForwarding(t, n384.FromString, dec72.N384FromString, n384.Numeric.Core, map[string]string{"Numeric": "N256", "FormatAs": "", "Whole": ""})
	checkForwarding(t, n512.FromString, dec72.N512FromString, n512.Numeric.Core, map[string]string{"Numeric": "N256", "FormatAs": "", "Whole": ""})
	checkForwarding(t, n256.FromString, dec36.FromString, n256.Numeric.Core, map[string]string{"N192": "N192", "FormatAs": "", "Whole": ""})
	checkForwarding(t, n192.FromString, dec36.N192FromString, n192.Numeric.Core, map[string]string{"Numeric": "", "FormatAs": "", "Whole": ""})
}

// TestForwardedOutput covers the methods that write somewhere, and the ones
// with a pointer receiver, by what they produce.
func TestForwardedOutput(t *testing.T) {
	for _, s := range forwardTexts {
		p, c := n256.MustFromString(s), dec36.MustFromString(s)
		p192, c192 := n192.MustFromString(s), dec36.N192MustFromString(s)
		// Each prints as the internal value does, but for its name, which is
		// the public one wherever a name is printed.
		for _, verb := range []string{"%v", "%s", "%d", "%.2f", "%10.3f", "%g", "%q", "%x", "%#v"} {
			if got, want := fmt.Sprintf(verb, p), strings.Replace(fmt.Sprintf(verb, c), "Numeric", "n256.Numeric", 1); got != want {
				t.Errorf("n256 %s of %s: %q, internal %q", verb, s, got, want)
			}
			if got, want := fmt.Sprintf(verb, p192), strings.Replace(fmt.Sprintf(verb, c192), "N192", "n192.Numeric", 1); got != want {
				t.Errorf("n192 %s of %s: %q, internal %q", verb, s, got, want)
			}
		}

		var back n256.Numeric
		var back192 n192.Numeric
		text, _ := p.MarshalText()
		js, _ := p.MarshalJSON()
		bin, _ := p.MarshalBinary()
		for what, err := range map[string]error{"text": back.UnmarshalText(text), "JSON": back.UnmarshalJSON(js), "binary": back.UnmarshalBinary(bin)} {
			if err != nil || back != p {
				t.Errorf("n256 %s of %s read back as %s (%v)", what, s, back, err)
			}
		}
		text, _ = p192.MarshalText()
		js, _ = p192.MarshalJSON()
		bin, _ = p192.MarshalBinary()
		for what, err := range map[string]error{"text": back192.UnmarshalText(text), "JSON": back192.UnmarshalJSON(js), "binary": back192.UnmarshalBinary(bin)} {
			if err != nil || back192 != p192 {
				t.Errorf("n192 %s of %s read back as %s (%v)", what, s, back192, err)
			}
		}

		// The conversions between the two widths.
		if got, want := n256.FromN192(p192).Core(), c192.Numeric(); got != want {
			t.Errorf("FromN192(%s) = %v, internal %v", s, got, want)
		}
		if got, want := p.N192().Core(), c.N192(); got != want {
			t.Errorf("(%s).N192() = %v, internal %v", s, got, want)
		}
	}
}

// TestForwardedFunctions compares the package-level functions.
func TestForwardedFunctions(t *testing.T) {
	texts := append([]string{"", " 1 ", "1e3", "1-2", "0.0000000000000000000000000000000000001", "1e40"}, forwardTexts...)
	same := func(what string, got, want any, err, wantErr error) {
		t.Helper()
		if got != want || fmt.Sprint(err) != fmt.Sprint(wantErr) {
			t.Errorf("%s: %v (%v), internal %v (%v)", what, got, err, want, wantErr)
		}
	}
	for _, s := range texts {
		p, err := n256.FromString(s)
		c, errC := dec36.FromString(s)
		same("n256.FromString "+s, p.Core(), c, err, errC)
		p, err = n256.FromBytes([]byte(s))
		c, errC = dec36.FromBytes([]byte(s))
		same("n256.FromBytes "+s, p.Core(), c, err, errC)
		p, err = n256.Parse(s)
		c, errC = dec36.Parse(s)
		same("n256.Parse "+s, p.Core(), c, err, errC)
		p, err = n256.ParseBytes([]byte(s))
		c, errC = dec36.ParseBytes([]byte(s))
		same("n256.ParseBytes "+s, p.Core(), c, err, errC)

		q, err := n192.FromString(s)
		d, errC := dec36.N192FromString(s)
		same("n192.FromString "+s, q.Core(), d, err, errC)
		q, err = n192.FromBytes([]byte(s))
		d, errC = dec36.N192FromBytes([]byte(s))
		same("n192.FromBytes "+s, q.Core(), d, err, errC)
		q, err = n192.Parse(s)
		d, errC = dec36.N192Parse(s)
		same("n192.Parse "+s, q.Core(), d, err, errC)
		q, err = n192.ParseBytes([]byte(s))
		d, errC = dec36.N192ParseBytes([]byte(s))
		same("n192.ParseBytes "+s, q.Core(), d, err, errC)
	}
	for _, i := range []int64{0, 1, -1, 1e18, -1e18, 9e18} {
		same("n256.FromInt", n256.FromInt(i).Core(), dec36.FromInt(i), n256.ValidateIntRange(i), dec36.ValidateIntRange(i))
		same("n192.FromInt", n192.FromInt(i).Core(), dec36.N192FromInt(i), n192.ValidateIntRange(i), dec36.N192ValidateIntRange(i))
	}
	for _, f := range []float64{0, 0.1, -2.5, 1e17, 1e18, 1e36, 1e40} {
		same("n256.FromFloat64", n256.FromFloat64(f).Core(), dec36.FromFloat64(f), n256.ValidateFloatRange(f), dec36.ValidateFloatRange(f))
		same("n192.FromFloat64", n192.FromFloat64(f).Core(), dec36.N192FromFloat64(f), n192.ValidateFloatRange(f), dec36.N192ValidateFloatRange(f))
	}
	for _, neg := range []bool{false, true} {
		same("n256.One", n256.One(neg).Core(), dec36.One(neg), nil, nil)
		same("n192.One", n192.One(neg).Core(), dec36.N192One(neg), nil, nil)
	}
	same("n256.NaN", n256.NaN().Core(), dec36.NaN(), nil, nil)
	same("n192.NaN", n192.NaN().Core(), dec36.N192NaN(), nil, nil)
	same("n256.Zero", n256.Zero().Core(), dec36.Numeric{}, nil, nil)
	same("n192.Zero", n192.Zero().Core(), dec36.N192{}, nil, nil)
	same("n256.FromCore", n256.FromCore(dec36.One(true)), n256.One(true), nil, nil)
	same("n192.FromCore", n192.FromCore(dec36.N192One(true)), n192.One(true), nil, nil)

	// Sum and Avg take a slice, which the public packages hand on without
	// copying: every length, and values that send them down each path.
	sumTexts := append([]string{"999999999999999999", "999999999999999999", "-999999999999999999"}, forwardTexts...)
	ps, cs := make([]n256.Numeric, 0, len(sumTexts)), make([]dec36.Numeric, 0, len(sumTexts))
	qs, ds := make([]n192.Numeric, 0, len(sumTexts)), make([]dec36.N192, 0, len(sumTexts))
	for n, s := range sumTexts {
		same(fmt.Sprintf("n256.Sum of %d", n), n256.Sum(ps...).Core(), dec36.Sum(cs...), nil, nil)
		same(fmt.Sprintf("n256.Avg of %d", n), n256.Avg(ps...).Core(), dec36.Avg(cs...), nil, nil)
		same(fmt.Sprintf("n192.Sum of %d", n), n192.Sum(qs...).Core(), dec36.N192Sum(ds...), nil, nil)
		same(fmt.Sprintf("n192.Avg of %d", n), n192.Avg(qs...).Core(), dec36.N192Avg(ds...), nil, nil)
		ps, cs = append(ps, n256.MustFromString(s)), append(cs, dec36.MustFromString(s))
		qs, ds = append(qs, n192.MustFromString(s)), append(ds, dec36.N192MustFromString(s))
	}
}
