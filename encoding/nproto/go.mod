module github.com/nehemming/numeric/encoding/nproto

go 1.27.0

replace github.com/nehemming/numeric => ../../

require (
	// The version of the main module this module is released with. Both are
	// tagged on the same commit, as v0.3.0 and encoding/nproto/v0.3.0. The
	// replace above is for working in this repository and is ignored by a
	// program that depends on this module.
	github.com/nehemming/numeric v0.3.0
	google.golang.org/genproto v0.0.0-20250303144028-a0af3efb3deb
	google.golang.org/protobuf v1.36.11
)
