package main

import (
	"bytes"
	"os"
	"testing"
)

// TestGeneratedFilesAreCurrent fails when a generated file no longer matches
// its source, which happens when numeric.go or sql.go is edited without
// running go generate.
func TestGeneratedFilesAreCurrent(t *testing.T) {
	t.Chdir("../..")
	for _, target := range allTargets() {
		want, err := generate(target)
		if err != nil {
			t.Fatalf("%s: %v", target.src, err)
		}
		have, err := os.ReadFile(target.dst)
		if err != nil {
			t.Fatalf("%s: %v", target.dst, err)
		}
		if !bytes.Equal(have, want) {
			t.Errorf("%s is out of date with %s: run go generate ./...", target.dst, target.src)
		}
	}
}
