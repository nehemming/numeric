module github.com/nehemming/numeric/checks

go 1.27.0

require (
	github.com/nehemming/numeric v0.0.0
	// Import shopspring decimal to use a s a reference for the checks
	github.com/shopspring/decimal v1.4.0
)

replace github.com/nehemming/numeric => ../
