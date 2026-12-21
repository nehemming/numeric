package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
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

// run writes what is out of date and nothing else, and with check set only
// reports it. It is tried on copies of two real targets in a directory of
// its own.
func TestRun(t *testing.T) {
	t.Chdir("../..")
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	targets := make([]target, 0, 2)
	for _, tg := range allTargets()[:2] {
		if tg.src != "" && !filepath.IsAbs(tg.src) {
			tg.src = filepath.Join(root, tg.src)
		}
		tg.dst = filepath.Join("out", filepath.Base(tg.dst))
		targets = append(targets, tg)
	}
	t.Chdir(t.TempDir())

	var out bytes.Buffer
	if err := run(targets, true, &out); !errors.Is(err, errStale) || strings.Count(out.String(), "is out of date") != len(targets) {
		t.Fatalf("check on missing files: %v, said %q", err, out.String())
	}
	if _, err := os.Stat("out"); err == nil {
		t.Fatal("check wrote something")
	}
	out.Reset()
	if err := run(targets, false, &out); err != nil || strings.Count(out.String(), "wrote ") != len(targets) {
		t.Fatalf("writing: %v, said %q", err, out.String())
	}
	for _, check := range []bool{true, false} {
		out.Reset()
		if err := run(targets, check, &out); err != nil || out.Len() != 0 {
			t.Errorf("on current files, check %v: %v, said %q", check, err, out.String())
		}
	}
	// A source that cannot be read is an error, in either mode.
	bad := []target{{src: filepath.Join(root, "no-such-file.go"), dst: "out/x.go"}}
	if err := run(bad, true, &out); err == nil || errors.Is(err, errStale) {
		t.Errorf("a missing source: %v", err)
	}
}
