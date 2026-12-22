package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
)

// wideNumericRules specialises the two operations whose implementations
// depend on the storage layout or the number of whole digits. Both wide
// types store limbs directly, and even the smaller has 36 whole digits.
func wideNumericRules() []rule {
	return []rule{
		text("36 places", "72 places"), text("as 36.", "as 72."),
		{re: regexp.MustCompile(`(?ms)^func Avg\(vals \.\.\.Numeric\) Numeric \{.*?^}`), with: `func Avg(vals ...Numeric) Numeric {
	var acc wideSum
	for i := range vals {
		acc.add(vals[i].s.z[:])
	}
	var z f256
	acc.avg(z[:], len(vals))
	return z.pack()
}`},
		{re: regexp.MustCompile(`(?ms)^// ValidateIntRange .*?^func ValidateIntRange\(i int64\) error \{.*?^}`),
			with: `// ValidateIntRange always returns nil. Numeric represents every int64 exactly.
func ValidateIntRange(i int64) error { return nil }`},
	}
}

// wideKernel specialises the reference implementation at generation time.
// The 36-place packages never import dec72. Their work areas, storage and
// arithmetic stay independent of the extra widths.
func wideKernel() []target {
	targets := make([]target, 0, 6)
	for _, name := range []string{"arith", "errors", "format", "limbs", "parse", "pow"} {
		t := target{requireMatch: true, src: "internal/dec36/" + name + ".go", dst: "internal/dec72/" + name + ".go"}
		switch name {
		case "limbs":
			t.omit = []string{"norm8", "mul18", "mulMag", "mulMag6", "mul3", "mulMag8", "mul4"}
			t.rules = []rule{
				{re: regexp.MustCompile(`(?s)// This file holds .*?\nconst \(`), with: "const ("},
				text("fracLimbs  = 4", "fracLimbs  = 8"),
				text("maxLimbs   = 8", "maxLimbs   = 16"),
			}
		case "format":
			t.rules = []rule{
				text("(fr[1]|fr[2]|fr[3])&valMask == 0", "isZeroMag(fr[1:])"),
				// An int64 needs at most three limbs. Both types have at least four.
				text("sets z to v, or to an overflow if z cannot hold it.", "sets z to v. Every int64 fits."),
				text(`if k < 0 {
			setOverflow(z, f)
			return
		}
		`, ""),
			}
		case "parse":
			t.omit = []string{"narrowerLimit"}
		case "pow":
			// The numerator used by powRecip needs one more whole limb
			// than the target scale. Start with 36 guard digits.
			t.rules = []rule{
				text("wideWhole = 5", "wideWhole = fracLimbs + 1"),
				text("Five limbs", "Nine limbs"), text("1e45", "1e81"), text("past 1e36", "past 1e72"),
				text("[]int{8, 12, 20,", "[]int{12, 16, 24,"), text("powSmallFrac = 8", "powSmallFrac = 12"),
			}
		}
		targets = append(targets, t)
	}
	return targets
}

// omitFunctions leaves the width-specific routines to the destination
// package. Use source positions so the comments on the rest stay intact.
func omitFunctions(src []byte, names []string) ([]byte, error) {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	for _, d := range slices.Backward(f.Decls) {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || !slices.Contains(names, fn.Name.Name) {
			continue
		}
		start := fn.Pos()
		if fn.Doc != nil {
			start = fn.Doc.Pos()
		}
		src = slices.Delete(src, fs.Position(start).Offset, fs.Position(fn.End()).Offset)
	}
	return src, nil
}
