package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"regexp"
	"strings"
)

// The public packages. Each numeric type has a package of its own, named for
// its size in bits, and every one of them has the same names: a type called
// Numeric, FromString, Sum and the rest. A program picks a type by the
// package it imports, and changes type by changing that line.
//
// The arithmetic is not in these packages. It is in an internal one, with
// its tests, and each public type is a struct holding the internal value.
// Every method and function here is written out below as a call to the one
// underneath, which the compiler inlines.

// decimal describes one public decimal package.
type decimal struct {
	pkg      string // package name: n256
	impl     string // internal package holding the arithmetic
	implType string // internal arithmetic type
	source   string // the file its methods are read from
	bytes    int
	whole    int // digits before the decimal point
	frac     int // digits after it
	narrower []string

	// narrowed marks the type that has no arithmetic of its own: its
	// storage is dec36.N128, and each operation is done on implType and cut
	// short. See N128.
	narrowed bool
}

// core is the internal type a value of d holds.
func (d decimal) core() string {
	if d.narrowed {
		return "N128"
	}
	return d.implType
}

// wide gives the expression for v, a public value, as implType.
func (d decimal) wide(v string) string {
	if d.narrowed {
		return v + ".v.Wide()"
	}
	return v + ".v"
}

// wrap gives the expression for e, of implType, as a public value.
func (d decimal) wrap(e string) string {
	if d.narrowed {
		return "Numeric{" + d.impl + ".Narrow128(" + e + ")}"
	}
	return "Numeric{" + e + "}"
}

// own lists what dec36.N128 does itself, by the name it has there: methods
// under their own name, functions under the name of the one they stand for.
var own = map[string]string{
	"Round": "Round", "Quantize": "Quantize", "Mul": "Mul",
	"N192Sum": "N128Sum", "N192Avg": "N128Avg", "N192Parse": "N128Parse", "N192ParseBytes": "N128ParseBytes",
}

// byHand lists the methods of the narrowed type that its package writes out
// itself, in extra.go.
var byHand = map[string]bool{
	"Truncate": true, "RoundSignificant": true, "AppendBinary": true, "MarshalBinary": true, "UnmarshalBinary": true,
}

var decimals = []decimal{
	{pkg: "n256", impl: "dec36", implType: "Numeric", source: "internal/dec36/numeric.go", bytes: 32, whole: 36, frac: 36, narrower: []string{"n192", "n128"}},
	{pkg: "n192", impl: "dec36", implType: "N192", source: "internal/dec36/n192.go", bytes: 24, whole: 18, frac: 36, narrower: []string{"n128"}},
	{pkg: "n128", impl: "dec36", implType: "N192", source: "internal/dec36/n192.go", bytes: 16, whole: 18, frac: 18, narrowed: true},
	{pkg: "n384", impl: "dec72", implType: "N384", source: "internal/dec72/n384.go", bytes: 48, whole: 36, frac: 72, narrower: []string{"n256", "n192", "n128"}},
	{pkg: "n512", impl: "dec72", implType: "N512", source: "internal/dec72/n512.go", bytes: 64, whole: 72, frac: 72, narrower: []string{"n384", "n256", "n192", "n128"}},
}

func decimalByName(pkg string) decimal {
	for _, d := range decimals {
		if d.pkg == pkg {
			return d
		}
	}
	panic("no decimal package " + pkg)
}

const modulePath = "github.com/nehemming/numeric"

// errorNames and roundModes are read from internal/base, with their comments.
type named struct{ name, doc string }

func baseNames() (errs, modes []named) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "internal/base/base.go", nil, parser.ParseComments)
	if err != nil {
		panic(err)
	}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, s := range g.Specs {
			v := s.(*ast.ValueSpec) //nolint:forcetypeassert // a const declaration holds value specs
			n := named{name: v.Names[0].Name, doc: comment(v.Doc.Text())}
			if strings.HasPrefix(n.name, "Err") {
				errs = append(errs, n)
			} else {
				modes = append(modes, n)
			}
		}
	}
	return errs, modes
}

// comment turns the text of a doc comment back into comment lines.
func comment(text string) string {
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return ""
	}
	var b strings.Builder
	for line := range strings.SplitSeq(text, "\n") {
		if line == "" {
			b.WriteString("//\n")
		} else {
			b.WriteString("// " + line + "\n")
		}
	}
	return b.String()
}

// fn is one exported function or method of an internal type.
type fn struct {
	name    string
	doc     string
	recv    string // "", "n" or "*n": the receiver's name, starred for a pointer
	params  []param
	results []param
}

type param struct {
	name, typ string
}

// apiOf reads the exported functions and methods of d's type from its source.
func apiOf(d decimal) []fn {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, d.source, nil, parser.ParseComments)
	if err != nil {
		panic(err)
	}
	text := func(e ast.Expr) string {
		var b bytes.Buffer
		if err := printer.Fprint(&b, fset, e); err != nil {
			panic(err)
		}
		return b.String()
	}
	fields := func(l *ast.FieldList) []param {
		var out []param
		if l == nil {
			return nil
		}
		for _, f := range l.List {
			if len(f.Names) == 0 {
				out = append(out, param{typ: text(f.Type)})
			}
			for _, n := range f.Names {
				out = append(out, param{name: n.Name, typ: text(f.Type)})
			}
		}
		return out
	}

	var out []fn
	for _, decl := range f.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || !fd.Name.IsExported() {
			continue
		}
		x := fn{name: fd.Name.Name, doc: fd.Doc.Text(), params: fields(fd.Type.Params), results: fields(fd.Type.Results)}
		if fd.Recv != nil {
			r := fd.Recv.List[0]
			typ := text(r.Type)
			if strings.TrimPrefix(typ, "*") != d.implType {
				continue
			}
			x.recv = r.Names[0].Name
			if strings.HasPrefix(typ, "*") {
				x.recv = "*" + x.recv
			}
		}
		out = append(out, x)
	}
	return out
}

// publicName gives the name a package-level function has in a public
// package: the internal one without the type's name in front.
func (d decimal) publicName(name string) string {
	if d.implType != "Numeric" && strings.HasPrefix(name, d.implType) {
		return strings.TrimPrefix(name, d.implType)
	}
	return name
}

// publicText rewrites a doc comment written for the internal type so that it
// reads for the public one.
func (d decimal) publicText(s string) string {
	if d.narrowed {
		s = strings.NewReplacer("36 places", "18 places", "as 36.", "as 18.").Replace(s)
	}
	if d.implType != "Numeric" {
		s = regexp.MustCompile(`\b`+d.implType+`([A-Z]\w*)`).ReplaceAllString(s, "$1")
		s = regexp.MustCompile(`\b`+d.implType+`\b`).ReplaceAllString(s, "Numeric")
	}
	return s
}

// publicType gives a parameter or result type as the public package spells it.
func (d decimal) publicType(t string) string {
	return regexp.MustCompile(`\b`+d.implType+`\b`).ReplaceAllString(t, "Numeric")
}

func (d decimal) isNumeric(t string) bool { return t == d.implType }

// forward writes one function or method as a call to the internal one.
func (d decimal) forward(b *strings.Builder, x fn) {
	b.WriteString(comment(d.publicText(x.doc)))

	// What the narrowed type's storage does itself is called there, and
	// takes and returns that storage.
	ownName := ""
	if d.narrowed {
		ownName = own[x.name]
	}
	wrap := d.wrap
	if ownName != "" {
		wrap = func(e string) string { return "Numeric{" + e + "}" }
	}

	params, args := make([]string, 0, len(x.params)), make([]string, 0, len(x.params))
	for _, p := range x.params {
		params = append(params, p.name+" "+d.publicType(p.typ))
		switch {
		case d.isNumeric(p.typ) && ownName != "":
			args = append(args, p.name+".v")
		case d.isNumeric(p.typ):
			args = append(args, d.wide(p.name))
		case p.typ == "..."+d.implType:
			if d.narrowed && ownName == "" {
				panic(x.name + ": the narrowed type has no way to pass a slice on")
			}
			args = append(args, "cores("+p.name+")...")
		case strings.HasPrefix(p.typ, "..."):
			args = append(args, p.name+"...")
		case d.narrowed && p.name == "places" && strings.HasSuffix(x.name, "Fixed"):
			// The text has as many places as the type holds and no more,
			// which for the wider type doing the work would be 36.
			args = append(args, fmt.Sprintf("min(%s, %d)", p.name, d.frac))
		default:
			args = append(args, p.name)
		}
	}

	results := make([]string, 0, len(x.results))
	wrapped := false
	for _, r := range x.results {
		results = append(results, strings.TrimSpace(r.name+" "+d.publicType(r.typ)))
		wrapped = wrapped || d.isNumeric(r.typ)
	}
	sig := "(" + strings.Join(params, ", ") + ")"
	switch {
	case len(results) == 1 && x.results[0].name == "":
		sig += " " + results[0]
	case len(results) > 0:
		sig += " (" + strings.Join(results, ", ") + ")"
	}

	call := d.impl + "." + x.name + "(" + strings.Join(args, ", ") + ")"
	if ownName != "" {
		call = d.impl + "." + ownName + "(" + strings.Join(args, ", ") + ")"
	}
	name := d.publicName(x.name)
	pointer := false
	if x.recv != "" {
		star, recv := "", x.recv
		if strings.HasPrefix(recv, "*") {
			star, recv = "*", recv[1:]
			pointer = true
		}
		switch {
		case ownName != "" || pointer && !d.narrowed:
			call = recv + ".v." + x.name + "(" + strings.Join(args, ", ") + ")"
		case pointer:
			call = "w." + x.name + "(" + strings.Join(args, ", ") + ")"
		default:
			call = d.wide(recv) + "." + x.name + "(" + strings.Join(args, ", ") + ")"
		}
		fmt.Fprintf(b, "func (%s %sNumeric) %s%s {\n", recv, star, name, sig)
	} else {
		fmt.Fprintf(b, "func %s%s {\n", name, sig)
	}

	switch {
	case pointer && d.narrowed:
		// Read into the wider value, and keep it only if that succeeded.
		recv := x.recv[1:]
		fmt.Fprintf(b, "\tw := %s.v.Wide()\n\terr := %s\n\tif err == nil {\n\t\t%s.v = %s.Narrow128(w)\n\t}\n\treturn err\n", recv, call, recv, d.impl)
	case len(x.results) == 0:
		fmt.Fprintf(b, "\t%s\n", call)
	case !wrapped:
		fmt.Fprintf(b, "\treturn %s\n", call)
	case len(x.results) == 1:
		fmt.Fprintf(b, "\treturn %s\n", wrap(call))
	default:
		tmp, back := make([]string, 0, len(x.results)), make([]string, 0, len(x.results))
		for i, r := range x.results {
			t := fmt.Sprintf("r%d", i)
			tmp = append(tmp, t)
			if d.isNumeric(r.typ) {
				t = wrap(t)
			}
			back = append(back, t)
		}
		fmt.Fprintf(b, "\t%s := %s\n\treturn %s\n", strings.Join(tmp, ", "), call, strings.Join(back, ", "))
	}
	b.WriteString("}\n\n")
}

func digits(n int) string { return fmt.Sprintf("1e%d", n) }

// decimalSource writes the whole of a public decimal package's numeric.go.
func decimalSource(d decimal) []byte {
	errs, modes := baseNames()
	var b strings.Builder
	fmt.Fprintf(&b, "// Code generated by internal/gen; DO NOT EDIT.\n\npackage %s\n\n", d.pkg)
	b.WriteString("import (\n\t\"encoding/json/jsontext\"\n\t\"fmt\"\n\t\"unsafe\"\n\n")
	fmt.Fprintf(&b, "\t%q\n\t%q\n", modulePath+"/internal/base", modulePath+"/internal/"+d.impl)
	fmt.Fprintf(&b, "\t%q\n", modulePath+"/internal/convert")
	for _, n := range append(append([]string{}, d.narrower...), integers...) {
		fmt.Fprintf(&b, "\t%q\n", modulePath+"/"+n)
	}
	b.WriteString(")\n\n")

	fmt.Fprintf(&b, `// Numeric is a signed decimal fixed-point number with %d digits before the
// decimal point and %d after it, held in %d bytes.
//
// It can represent every multiple of 1e-%d with a magnitude below %s. The
// zero value is the number zero and is ready to use. Numeric is a plain value:
// copy it, compare it with ==, and use it as a map key freely, bearing in
// mind that == is identity of representation, so an exact 1 and an inexact
// ~1 differ under == although IsEqual reports them equal. The same goes for
// 0, ~0 and ~-0.
//
// No operation on a Numeric allocates except those that must return a new
// string or byte slice.
type Numeric struct {
	v %s.%s
}

// Zero returns the number zero, which is also the zero value of Numeric.
func Zero() Numeric { return Numeric{} }

// Core returns the value as the module's internal type. It is how the other
// packages of this module convert between the numeric types; code outside
// the module cannot name the type and has no use for it.
func (n Numeric) Core() %s.%s { return n.v }

// FromCore is the reverse of Core.
func FromCore(v %s.%s) Numeric { return Numeric{v} }

// cores views vals as the internal values they hold. A Numeric is a struct
// of exactly one field of that type, so the two slices have the same layout.
func cores(vals []Numeric) []%s.%s {
	return unsafe.Slice((*%s.%s)(unsafe.Pointer(unsafe.SliceData(vals))), len(vals)) //nolint:gosec // same layout, see above
}

`, d.whole, d.frac, d.bytes, d.frac, digits(d.whole), d.impl, d.core(),
		d.impl, d.core(), d.impl, d.core(), d.impl, d.core(), d.impl, d.core())

	// The rounding modes and the errors, under their public names.
	b.WriteString(`// RoundMode selects how Round and Quantize treat the digits they discard.
// All modes are exact: they never go through a float. A value that is not
// one of the constants below is not a mode, and rounding with it gives NaN.
// It is the same type in every package of this module.
type RoundMode = base.RoundMode

// The rounding modes.
const (
`)
	for _, m := range modes {
		fmt.Fprintf(&b, "%s\t%s = base.%s\n\n", indent(m.doc), m.name, m.name)
	}
	b.WriteString(`)

// The errors. They are constants, compared and matched with errors.Is as any
// error is, and they are the same in every package of this module.
const (
`)
	for _, e := range errs {
		fmt.Fprintf(&b, "%s\t%s = base.%s\n\n", indent(e.doc), e.name, e.name)
	}
	b.WriteString(")\n\n")

	for _, x := range apiOf(d) {
		if x.recv == "" && (strings.HasSuffix(x.name, "Band") || strings.HasSuffix(x.name, "BandFunc")) {
			continue
		}
		switch {
		case x.name == "FormatAs" || d.narrowed && byHand[x.name]:
			continue
		case x.name == "Format":
			// The type prints under its own name, not the internal one.
			b.WriteString(comment(strings.ReplaceAll(d.publicText(x.doc), "Numeric(text)", d.pkg+".Numeric(text)")))
			fmt.Fprintf(&b, "func (n Numeric) Format(f fmt.State, verb rune) {\n\t%s.FormatAs(f, verb, %q)\n}\n\n", d.wide("n"), d.pkg+".Numeric")
			continue
		}
		d.forward(&b, x)
	}

	// Conversions to and from the narrower types.
	for _, n := range d.narrower {
		nd := decimalByName(n)
		up := strings.ToUpper(n[:1]) + n[1:]
		// The narrower value as this package's internal type, and back.
		in, out := "x.Core()", "n.v"
		if nd.narrowed {
			in += ".N192()"
		}
		if d.frac == 72 {
			in = d.impl + "." + d.implType + "From" + nd.implType + "(" + in + ")"
			out += "." + nd.implType + "()"
		} else if nd.implType != d.implType {
			in += ".Numeric()"
			out += "." + nd.implType + "()"
		}
		if nd.narrowed {
			out = d.impl + ".Narrow128(" + out + ")"
		}
		loses := fmt.Sprintf("If the whole part of n\n// needs more than %d digits the result is an overflow; otherwise the\n// conversion is exact.", nd.whole)
		switch {
		case nd.frac < d.frac && nd.whole < d.whole:
			loses = fmt.Sprintf("If the whole part of n\n// needs more than %d digits the result is an overflow. Decimal places\n// beyond the %d the narrower type holds are cut off, and the result is\n// marked inexact if any of them was not zero.", nd.whole, nd.frac)
		case nd.frac < d.frac:
			loses = fmt.Sprintf("Decimal places beyond\n// the %d the narrower type holds are cut off, and the result is marked\n// inexact if any of them was not zero.", nd.frac)
		}
		overflow := "\n// An overflow becomes NaN because the original magnitude is unknown."
		if nd.whole == d.whole {
			overflow = "\n// An overflow stays an overflow."
		}
		fmt.Fprintf(&b, `// From%s returns x as a Numeric. %s%s
func From%s(x %s.Numeric) Numeric { return Numeric{%s} }

// %s returns n as the narrower type of package %s. %s
func (n Numeric) %s() %s.Numeric { return %s.FromCore(%s) }

`, up, d.widenDoc(nd), overflow, up, n, in, up, n, loses, up, n, n, out)
	}
	// Conversions to and from the integer types.
	whole, back := d.impl+"."+d.implType+"FromWhole", "n.v.Whole()"
	if d.implType == "Numeric" {
		whole = d.impl + ".NumericFromWhole"
	}
	if d.narrowed {
		whole = d.impl + ".N128FromWhole"
	}
	var suffix string
	if d.whole == 72 {
		suffix = "Wide"
	}
	for _, n := range integers {
		up := strings.ToUpper(n)
		fmt.Fprintf(&b, `// From%[1]s returns the integer v as a Numeric. A value with more than %[3]d digits
// is too large, and gives an overflow.
func From%[1]s(v %[2]s.%[6]s) Numeric { return Numeric{%[4]s(convert.From%[1]s%[7]s(v))} }

// %[1]s returns the whole part of n as an integer of package %[2]s: n with its
// decimal places cut off, toward zero. ok is false, and the result zero, if
// n is NaN or an overflow, or if its whole part is outside the range of the
// integer type. The inexact marks of n are not carried over; an integer has
// none.
func (n Numeric) %[1]s() (v %[2]s.%[6]s, ok bool) {
	neg, hi, lo, finite := %[5]s
	if !finite {
		return %[2]s.%[6]s{}, false
	}
	return convert.To%[1]s%[7]s(neg, hi, lo)
}

`, up, n, d.whole, whole, back, intType(n), suffix)
	}
	return []byte(b.String())
}

// widenDoc describes the change in the bound on a truncated value.
func (d decimal) widenDoc(src decimal) string {
	if d.frac > src.frac {
		return "Finite values keep their digits. A truncated\n// value becomes approximate because its missing digits can span many\n// steps at the new scale."
	}
	return "Finite values keep their digits and marks."
}

// intType is the name of the type in an integer package: Int in a signed
// one and UInt in an unsigned one.
func intType(pkg string) string {
	if pkg[0] == 'u' {
		return "UInt"
	}
	return "Int"
}

// integers are the integer packages, which every decimal type converts to
// and from.
var integers = []string{"i128", "u128", "i256", "u256"}

func indent(s string) string {
	if s == "" {
		return ""
	}
	return "\t" + strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n\t") + "\n"
}

// bandSource writes a public package's band.go from the internal one: the
// same code, for the one type of the package in place of a type parameter.
func bandSource(d decimal) []byte {
	src, err := os.ReadFile("internal/dec36/band.go")
	if err != nil {
		panic(err)
	}
	s := string(src)
	_, s, _ = strings.Cut(s, "// Band gathers")
	s = "// Band gathers" + s
	s = strings.ReplaceAll(s, "[T any, N Number[N]]", "[T any]")
	s = regexp.MustCompile(`\bN\b`).ReplaceAllString(s, "Numeric")
	s = strings.ReplaceAll(s, "numeric.Numeric", d.pkg+".Numeric")
	s = strings.ReplaceAll(s, "numeric.Band", d.pkg+".Band")
	s = strings.ReplaceAll(s, "numeric.RoundFloor", d.pkg+".RoundFloor")
	return []byte("// Code generated by internal/gen from internal/dec36/band.go; DO NOT EDIT.\n\npackage " + d.pkg + "\n\n" + s)
}

// rootSource writes the top package's types.go: every type of the module
// under one roof. Numeric is the default decimal, and each type also has a
// name of its own, with its package's functions under that name as a prefix.
func rootSource() []byte {
	errs, modes := baseNames()
	var b strings.Builder
	b.WriteString("// Code generated by internal/gen; DO NOT EDIT.\n\npackage numeric\n\nimport (\n\t\"math/big\"\n\n")
	fmt.Fprintf(&b, "\t%q\n", modulePath+"/internal/base")
	for _, d := range decimals {
		fmt.Fprintf(&b, "\t%q\n", modulePath+"/"+d.pkg)
	}
	for _, n := range integers {
		fmt.Fprintf(&b, "\t%q\n", modulePath+"/"+n)
	}
	b.WriteString(")\n\n")

	def := decimals[0]
	fmt.Fprintf(&b, `// Numeric is the default numeric type: %s.Numeric, a signed decimal with %d
// digits before the decimal point and %d after it, held in %d bytes. The
// functions of this package with no type in their name work on it.
type Numeric = %s.Numeric

`, def.pkg, def.whole, def.frac, def.bytes, def.pkg)
	for _, d := range decimals {
		fmt.Fprintf(&b, `// %s is %s.Numeric: a signed decimal with %d digits before the decimal
// point and %d after it, held in %d bytes.
type %s = %s.Numeric

`, strings.ToUpper(d.pkg), d.pkg, d.whole, d.frac, d.bytes, strings.ToUpper(d.pkg), d.pkg)
	}

	b.WriteString(`// RoundMode selects how Round and Quantize treat the digits they discard.
// All modes are exact: they never go through a float. A value that is not
// one of the constants below is not a mode, and rounding with it gives NaN.
type RoundMode = base.RoundMode

// The rounding modes.
const (
`)
	for _, m := range modes {
		fmt.Fprintf(&b, "%s\t%s = base.%s\n\n", indent(m.doc), m.name, m.name)
	}
	b.WriteString(")\n\n// The errors. They are constants, compared and matched with errors.Is as any\n// error is.\nconst (\n")
	for _, e := range errs {
		fmt.Fprintf(&b, "%s\t%s = base.%s\n\n", indent(e.doc), e.name, e.name)
	}
	b.WriteString(")\n\n")

	for i, d := range decimals {
		prefixes := []string{strings.ToUpper(d.pkg)}
		if i == 0 {
			prefixes = []string{"", strings.ToUpper(d.pkg)}
		}
		for _, prefix := range prefixes {
			typ := prefix
			if typ == "" {
				typ = "Numeric"
			}
			d.rootFuncs(&b, prefix, typ)
		}
	}
	for _, n := range integers {
		rootInteger(&b, n)
	}
	return []byte(b.String())
}

// rootInteger writes an integer type into the top package: its name, and
// the functions of its package under that name as a prefix.
func rootInteger(b *strings.Builder, pkg string) {
	typ := strings.ToUpper(pkg)
	kind := "a signed"
	if pkg[0] == 'u' {
		kind = "an unsigned"
	}
	own := intType(pkg)
	fmt.Fprintf(b, "// %s is %s.%s: %s integer of %s bits.\ntype %s = %s.%s\n\n", typ, pkg, own, kind, pkg[1:], typ, pkg, own)

	// Another package's Int stays that package's; this one's takes the name
	// it has here.
	foreign := regexp.MustCompile(`\b([iu]\d+|big)\.(U?Int)\b`)
	retype := func(t string) string {
		t = foreign.ReplaceAllStringFunc(t, func(m string) string {
			pkg, name, _ := strings.Cut(m, ".")
			return pkg + "." + map[string]string{"Int": "\x00", "UInt": "\x01"}[name]
		})
		t = regexp.MustCompile(`\b`+own+`\b`).ReplaceAllString(t, typ)
		return strings.NewReplacer("\x00", "Int", "\x01", "UInt").Replace(t)
	}
	for _, x := range apiOf(decimal{source: pkg + "/int.go", implType: own}) {
		if x.recv != "" {
			continue
		}
		doc := regexp.MustCompile(`^`+x.name+`\b`).ReplaceAllString(retype(x.doc), typ+x.name)
		b.WriteString(comment(doc))
		var params, args, results []string
		for _, p := range x.params {
			params = append(params, p.name+" "+retype(p.typ))
			if strings.HasPrefix(p.typ, "...") {
				args = append(args, p.name+"...")
			} else {
				args = append(args, p.name)
			}
		}
		for _, r := range x.results {
			results = append(results, strings.TrimSpace(r.name+" "+retype(r.typ)))
		}
		sig := "(" + strings.Join(params, ", ") + ")"
		switch {
		case len(results) == 1 && x.results[0].name == "":
			sig += " " + results[0]
		case len(results) > 0:
			sig += " (" + strings.Join(results, ", ") + ")"
		}
		fmt.Fprintf(b, "func %s%s%s {\n\treturn %s.%s(%s)\n}\n\n", typ, x.name, sig, pkg, x.name, strings.Join(args, ", "))
	}
}

// rootFuncs writes the package-level functions of d into the top package,
// each under prefix and as a call to the one in d's own package.
func (d decimal) rootFuncs(b *strings.Builder, prefix, typ string) {
	retype := func(t string) string {
		return regexp.MustCompile(`\b`+d.implType+`\b`).ReplaceAllString(t, typ)
	}
	fmt.Fprintf(b, "// %sZero returns the number zero, which is also the zero value of %s.\nfunc %sZero() %s { return %s{} }\n\n", prefix, typ, prefix, typ, typ)
	for _, x := range apiOf(d) {
		if x.recv != "" {
			continue
		}
		name := d.publicName(x.name)
		if name == "Band" || name == "BandFunc" {
			continue
		}
		doc := d.publicText(x.doc)
		if prefix != "" {
			doc = regexp.MustCompile(`\bNumeric\b`).ReplaceAllString(doc, typ)
			doc = regexp.MustCompile(`^`+name+`\b`).ReplaceAllString(doc, prefix+name)
		}
		b.WriteString(comment(doc))
		var params, args, results []string
		for _, p := range x.params {
			params = append(params, p.name+" "+retype(p.typ))
			if strings.HasPrefix(p.typ, "...") {
				args = append(args, p.name+"...")
			} else {
				args = append(args, p.name)
			}
		}
		for _, r := range x.results {
			results = append(results, strings.TrimSpace(r.name+" "+retype(r.typ)))
		}
		sig := "(" + strings.Join(params, ", ") + ")"
		switch {
		case len(results) == 1 && x.results[0].name == "":
			sig += " " + results[0]
		case len(results) > 0:
			sig += " (" + strings.Join(results, ", ") + ")"
		}
		fmt.Fprintf(b, "func %s%s%s {\n\treturn %s.%s(%s)\n}\n\n", prefix, name, sig, d.pkg, name, strings.Join(args, ", "))
	}

	fmt.Fprintf(b, `// %sBand gathers items into bands of a fixed width and merges the items that
// share a band. See %s.Band, which it calls.
func %sBand[T any](dst, items []T, step %s, mode RoundMode, price func(*T) *%s, merge func(band, item *T)) []T {
	return %s.Band(dst, items, step, mode, price, merge)
}

// %sBandFunc is %sBand with the bands chosen by a function in place of a
// fixed step. See %s.BandFunc, which it calls.
func %sBandFunc[T any](dst, items []T, band func(%s) %s, price func(*T) *%s, merge func(band, item *T)) []T {
	return %s.BandFunc(dst, items, band, price, merge)
}

`, prefix, d.pkg, prefix, typ, typ, d.pkg, prefix, prefix, d.pkg, prefix, typ, typ, typ, d.pkg)

	// From each integer type. The reverse is a method, which the alias has.
	for _, n := range integers {
		up := strings.ToUpper(n)
		fmt.Fprintf(b, `// %[1]sFrom%[2]s returns the integer v as a %[3]s. A value with more digits than the
// type has before its decimal point gives an overflow. The reverse is the
// method %[2]s. See %[4]s.From%[2]s.
func %[1]sFrom%[2]s(v %[2]s) %[3]s { return %[4]s.From%[2]s(v) }

`, prefix, up, typ, d.pkg)
	}

	for _, n := range d.narrower {
		up := strings.ToUpper(n)
		fmt.Fprintf(b, `// %[1]sFrom%[2]s converts x to %[3]s. %[5]s
// See %[4]s.From%[2]s for overflow handling. The reverse is the method %[2]s.
func %[1]sFrom%[2]s(x %[2]s) %[3]s { return %[4]s.From%[2]s(x) }

`, prefix, up, typ, d.pkg, d.widenDoc(decimalByName(n)))
	}
}

// docSource writes a public decimal package's doc.go.
func docSource(d decimal) []byte {
	other := "n256"
	if d.pkg == other {
		other = "n192"
	}
	return fmt.Appendf(nil, `// Code generated by internal/gen; DO NOT EDIT.

// Package %[1]s is a signed decimal fixed-point number of %[2]d bits: %[3]d digits
// before the decimal point and %[4]d after it, held in %[5]d bytes with no
// pointers.
//
// Basic arithmetic on exact inputs is exact when the result fits.
// A single ~ indicates truncation toward zero. Two marks (~~) mean
// the result is approximate. Use IsExact to check a result before
// storing it. Arithmetic uses no heap allocations.
//
//	price := %[1]s.MustFromString("19.99")
//	total := price.Mul(%[1]s.FromInt(3)) // 59.97
//
// Each decimal package provides Numeric, FromString, Parse, Sum and the
// same arithmetic methods. Give the import a local name to keep the choice
// of width in one place.
//
//	import dec "github.com/nehemming/numeric/%[1]s"
//
// Change that import to %[6]s to use a different width. The top-level
// package github.com/nehemming/numeric exposes all types together.
// Its default Numeric is an alias for n256.Numeric.
package %[1]s
`, d.pkg, d.bytes*8, d.whole, d.frac, d.bytes, other)
}

// forwardCall finds a function of the top package that is one call to a
// function of a type's package: its name, and the function it calls.
var forwardCall = regexp.MustCompile(`(?m)^func (\w+)\([^\n]*\{(?:\n\t| )return (\w+\.\w+)\(`)

// rootForwardTest writes the table of the top package's functions beside the
// functions they stand for, which forward_test.go calls in pairs.
func rootForwardTest() []byte {
	var b strings.Builder
	b.WriteString("// Code generated by internal/gen; DO NOT EDIT.\n\npackage numeric_test\n\nimport (\n")
	fmt.Fprintf(&b, "\t%q\n", modulePath)
	for _, d := range decimals {
		fmt.Fprintf(&b, "\t%q\n", modulePath+"/"+d.pkg)
	}
	for _, n := range integers {
		fmt.Fprintf(&b, "\t%q\n", modulePath+"/"+n)
	}
	b.WriteString(")\n\n// forwarded lists every function of the top package that is a call to one\n// of a type's package, with the function it calls.\nvar forwarded = []struct {\n\tname      string\n\ttop, own  any\n}{\n")
	for _, m := range forwardCall.FindAllStringSubmatch(string(rootSource()), -1) {
		fmt.Fprintf(&b, "\t{%q, numeric.%s, %s},\n", m[1], m[1], m[2])
	}
	b.WriteString("}\n")
	return []byte(b.String())
}
