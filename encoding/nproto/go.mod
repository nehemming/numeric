module github.com/nehemming/numeric/encoding/nproto

go 1.27.0

replace github.com/nehemming/numeric => ../../

require (
	// The replace below is for working in this repository. Before this module is
	// tagged, set the version here to the tag of the main module it is released
	// with.
	github.com/nehemming/numeric v0.0.0
	google.golang.org/genproto v0.0.0-20250303144028-a0af3efb3deb
	google.golang.org/protobuf v1.36.11
)
