// Command gen derives the decimal APIs and storage from shared sources.
// Numeric is the source for the methods at each arithmetic width.
//
// Run it from the module root with "go generate ./...". With -check it writes
// nothing and exits non-zero if a generated file is out of date.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// target describes one generated file.
type target struct {
	src, dst     string
	rules        []rule
	omit         []string
	requireMatch bool          // fail if a specialisation no longer matches its source
	build        func() []byte // if set, writes dst outright and src only names where from
	pkg          string        // the package clause, if not the name of dst's directory
}

type rule struct {
	re   *regexp.Regexp
	with string
	name string // if set, only this name within each match is replaced
}

// apply rewrites b according to the rule.
func (r rule) apply(b []byte) []byte {
	if r.name == "" {
		return r.re.ReplaceAll(b, []byte(r.with))
	}
	return r.re.ReplaceAllFunc(b, func(m []byte) []byte {
		return bytes.Replace(m, []byte(r.name), []byte(r.with), 1)
	})
}

// word builds a rule replacing a whole identifier.
func word(from, to string) rule {
	return rule{re: regexp.MustCompile(`\b` + from + `\b`), with: to}
}

// text builds a rule replacing a piece of text wherever it is.
func text(from, to string) rule {
	return rule{re: regexp.MustCompile(regexp.QuoteMeta(from)), with: to}
}

// signedNames turns a file written for an unsigned package, whose type is
// UInt, into one for a signed package, whose type is Int.
var signedNames = []rule{text("a UInt", "an Int"), text("A UInt", "An Int"), text("ExampleUInt_", "ExampleInt_"), word("UInt", "Int")}

// unsignedSQL turns the adapters of a signed integer into those of an
// unsigned one.
var unsignedSQL = []rule{text("an u128.", "a u128."), text("an u256.", "a u256."), word("NullIntVal", "NullUIntVal"), word("IntVal", "UIntVal"), word("Int", "UInt")}

// The integer packages. u128 and u256 are each written out, on their own
// words. i128 is written on u128 through names that mean the same for any
// size, so i256 is i128 with the sizes changed. One test file, in u128,
// serves all four: it asks the package it imports what it is.
var wider = []rule{
	text("u128", "u256"), text("i128", "i256"), text("U128", "U256"),
	text("2^127", "2^255"), text("128 bits", "256 bits"), text("128-bit", "256-bit"),
	text("16 bytes", "32 bytes"), text("16\n// bytes", "32\n// bytes"),
	text("128 or more", "256 or more"), text("which is 128 for zero", "which is 256 for zero"),
	text("such as i256, by changing", "such as i128, by changing"),
}

// callOrDoc builds a rule for a short name that is also an ordinary word in
// prose ("NaN", "One", "Sum", "Avg"). It is replaced only where it is called or
// declared, or where it opens its own doc comment.
func callOrDoc(from, to string) rule {
	return rule{re: regexp.MustCompile(`(?m)\b` + from + `\(|^// ` + from + ` `), with: to, name: from}
}

// Package-level names gain the type name as a prefix; they are listed before
// the bare type name so that the type rule cannot touch them afterwards.
func numericRules(bits string) []rule {
	typ, limbs := "N"+bits, "f"+bits
	rules := []rule{
		word("FromString", typ+"FromString"),
		word("FromBytes", typ+"FromBytes"),
		word("MustFromString", typ+"MustFromString"),
		word("FromInt", typ+"FromInt"),
		word("FromFloat64", typ+"FromFloat64"),
		word("ValidateIntRange", typ+"ValidateIntRange"),
		word("ValidateFloatRange", typ+"ValidateFloatRange"),
		word("ParseBytes", typ+"ParseBytes"),
		callOrDoc("Parse", typ+"Parse"),
		callOrDoc("One", typ+"One"),
		callOrDoc("NaN", typ+"NaN"),
		callOrDoc("Sum", typ+"Sum"),
		callOrDoc("Avg", typ+"Avg"),
		word("Zero", typ+"Zero"),
		word("Numeric", typ),
		word("f256", limbs),
		word("f256FromInt", limbs+"FromInt"),
	}
	if bits != "192" {
		rules = append(wideNumericRules(), rules...)
	}
	return rules
}

var targets = []target{
	{src: "internal/gen/fast.go", dst: "internal/dec36/fast.go", build: fastSource},
	{src: "internal/gen/store.go", dst: "internal/dec36/store_words.go", build: wordsSource},
	{src: "internal/gen/store.go", dst: "internal/dec36/store_limbs.go", build: limbsSource},
	{src: "internal/dec36/numeric.go", dst: "internal/dec36/n192.go", rules: numericRules("192")},
	{src: "internal/gen/store.go", dst: "internal/dec72/store_wide.go", build: wideSource},
	{src: "internal/dec36/numeric.go", dst: "internal/dec72/n384.go", requireMatch: true, rules: numericRules("384")},
	{src: "internal/dec36/numeric.go", dst: "internal/dec72/n512.go", requireMatch: true, rules: numericRules("512")},
	{src: "n128/example_test.go", dst: "n192/example_test.go", pkg: "n192_test", rules: []rule{
		text("numeric/n128", "numeric/n192"), text("n128.", "n192."), text("// Output: 16\n", "// Output: 24\n"),
	}},
	{src: "n128/example_test.go", dst: "n256/example_test.go", pkg: "n256_test", rules: []rule{
		text("numeric/n128", "numeric/n256"), text("n128.", "n256."), text("// Output: 16\n", "// Output: 32\n"),
	}},
	{src: "i128/int.go", dst: "i256/int.go", rules: wider},
	{src: "u128/benchmark_test.go", dst: "u256/benchmark_test.go", pkg: "u256_test", rules: []rule{text("u128", "u256")}},
	{src: "u128/benchmark_test.go", dst: "i128/benchmark_test.go", pkg: "i128_test", rules: append([]rule{text("u128", "i128")}, signedNames...)},
	{src: "u128/benchmark_test.go", dst: "i256/benchmark_test.go", pkg: "i256_test", rules: append([]rule{text("u128", "i256")}, signedNames...)},
	{src: "u128/example_test.go", dst: "u256/example_test.go", pkg: "u256_test", rules: []rule{text("u128", "u256")}},
	{src: "u128/example_test.go", dst: "i128/example_test.go", pkg: "i128_test", rules: append([]rule{text("u128", "i128")}, signedNames...)},
	{src: "u128/example_test.go", dst: "i256/example_test.go", pkg: "i256_test", rules: append([]rule{text("u128", "i256")}, signedNames...)},
	{src: "u128/example_unsigned_test.go", dst: "u256/example_unsigned_test.go", pkg: "u256_test", rules: []rule{text("u128", "u256")}},
	{src: "i128/example_signed_test.go", dst: "i256/example_signed_test.go", pkg: "i256_test", rules: wider},
	{src: "u128/int_test.go", dst: "u256/int_test.go", pkg: "u256_test", rules: []rule{text("numeric/u128", "numeric/u256")}},
	{src: "u128/int_test.go", dst: "i128/int_test.go", pkg: "i128_test", rules: append([]rule{text("numeric/u128", "numeric/i128")}, signedNames...)},
	{src: "u128/int_test.go", dst: "i256/int_test.go", pkg: "i256_test", rules: append([]rule{text("numeric/u128", "numeric/i256")}, signedNames...)},
	{src: "encoding/nsql/sqli128/sql.go", dst: "encoding/nsql/sqlu128/sql.go", rules: append([]rule{text("i128", "u128")}, unsignedSQL...)},
	{src: "encoding/nsql/sqli128/sql_test.go", dst: "encoding/nsql/sqlu128/sql_test.go", pkg: "sqlu128_test", rules: append([]rule{text("i128", "u128")}, unsignedSQL...)},
	{src: "encoding/nsql/sqli128/sql.go", dst: "encoding/nsql/sqli256/sql.go", rules: []rule{text("i128", "i256")}},
	{src: "encoding/nsql/sqli128/sql_test.go", dst: "encoding/nsql/sqli256/sql_test.go", pkg: "sqli256_test", rules: []rule{text("i128", "i256")}},
	{src: "encoding/nsql/sqli128/sql.go", dst: "encoding/nsql/sqlu256/sql.go", rules: append([]rule{text("i128", "u256")}, unsignedSQL...)},
	{src: "encoding/nsql/sqli128/sql_test.go", dst: "encoding/nsql/sqlu256/sql_test.go", pkg: "sqlu256_test", rules: append([]rule{text("i128", "u256")}, unsignedSQL...)},
}

// allTargets lists the arithmetic sources before their public wrappers.
func allTargets() []target {
	all := append([]target{}, targets...)
	all = append(all, wideKernel()...)
	all = append(all, target{src: "internal/gen/public.go", dst: "types.go", build: rootSource})
	all = append(all, target{src: "internal/gen/public.go", dst: "types_forward_test.go", build: rootForwardTest})
	for _, d := range decimals {
		if d.pkg != "n256" {
			for _, file := range []string{"sql.go", "sql_test.go"} {
				src := "encoding/nsql/sqln256/" + file
				pkg := "sql" + d.pkg
				if strings.HasSuffix(file, "_test.go") {
					pkg += "_test"
				}
				rules := []rule{word("n256", d.pkg), word("sqln256", "sql"+d.pkg)}
				if file == "sql.go" && d.whole >= 19 {
					// Every int64 fits, so scan it directly.
					rules = append([]rule{text(`if err := n256.ValidateIntRange(v); err != nil {
			return n256.NaN(), err
		}
		`, "")}, rules...)
				}
				all = append(all, target{src: src, dst: strings.Replace(src, "n256", d.pkg, 1), pkg: pkg,
					requireMatch: true, rules: rules})
			}
		}
		all = append(all,
			target{src: d.source, dst: d.pkg + "/numeric.go", build: func() []byte { return decimalSource(d) }},
			target{src: "internal/dec36/band.go", dst: d.pkg + "/band.go", build: func() []byte { return bandSource(d) }},
			target{src: "internal/gen/public.go", dst: d.pkg + "/doc.go", build: func() []byte { return docSource(d) }},
		)
	}
	return all
}

func generate(t target) ([]byte, error) {
	if t.build != nil {
		return format.Source(t.build())
	}
	src, err := os.ReadFile(t.src)
	if err != nil {
		return nil, err
	}

	if len(t.omit) > 0 {
		src, err = omitFunctions(src, t.omit)
		if err != nil {
			return nil, err
		}
	}

	// Everything up to and including the package clause is replaced. A file
	// generated into the package of its source leaves the file-level
	// documentation with the original; one generated into another package
	// is that package's only copy, and keeps it.
	pkg := regexp.MustCompile(`(?m)^package \w+$`).FindIndex(src)
	if pkg == nil {
		return nil, fmt.Errorf("%s: no package clause", t.src)
	}
	head, body := src[:pkg[0]], src[pkg[1]:]
	if filepath.Dir(t.src) == filepath.Dir(t.dst) {
		head = nil
	}

	for _, r := range t.rules {
		if t.requireMatch && !r.re.Match(body) && !r.re.Match(head) {
			return nil, fmt.Errorf("%s: missing pattern %s for %s", t.src, r.re, t.dst)
		}
		head, body = r.apply(head), r.apply(body)
	}

	var out bytes.Buffer
	fmt.Fprintf(&out, "// Code generated by internal/gen from %s; DO NOT EDIT.\n\n", t.src)
	out.Write(head)
	// The generated file takes the name of the package it is written into.
	name := t.pkg
	if name == "" {
		name = filepath.Base(filepath.Dir(t.dst))
	}
	fmt.Fprintf(&out, "package %s", name)
	out.Write(body)
	return format.Source(out.Bytes())
}

func main() {
	check := flag.Bool("check", false, "report stale files instead of writing them")
	flag.Parse()
	if err := run(allTargets(), *check, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

// errStale is what run returns when check finds a file out of date.
var errStale = errors.New("generated files are out of date: run go generate")

// run writes every target that is out of date, naming each on out. With check
// set it writes nothing, names the files that are out of date, and returns
// errStale if there are any.
func run(targets []target, check bool, out io.Writer) error {
	stale := false
	for _, t := range targets {
		want, err := generate(t)
		if err != nil {
			return err
		}
		have, _ := os.ReadFile(t.dst)
		if bytes.Equal(have, want) {
			continue
		}
		if check {
			_, _ = fmt.Fprintf(out, "%s is out of date\n", t.dst)
			stale = true
			continue
		}
		if err := os.MkdirAll(filepath.Dir(t.dst), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(t.dst, want, 0o644); err != nil {
			return err
		}
		_, _ = fmt.Fprintln(out, "wrote", t.dst)
	}
	if stale {
		return errStale
	}
	return nil
}
