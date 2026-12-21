// Command compare prints float64, shopspring's Decimal and numeric.Numeric
// side by side: the time, the allocations and the error of the same
// calculations done each way.
//
//	go run ./cmd/compare                 # a table for the terminal
//	go run ./cmd/compare -md             # a Markdown table
//	go run ./cmd/compare -benchtime 1s   # steadier figures
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/nehemming/numeric/checks"
)

func main() {
	benchTime := flag.Duration("benchtime", 300*time.Millisecond, "how long to run each measurement")
	markdown := flag.Bool("md", false, "write a Markdown table")
	flag.Parse()
	if err := checks.Compare(os.Stdout, *benchTime, *markdown); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
