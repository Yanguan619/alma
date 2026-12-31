package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// alma patch: copyResources copies with a pool of workers; what lands in the
// app's resource directory is what a serial copy would have left there.

func TestCopyResourcesCopiesEverything(t *testing.T) {
	src := t.TempDir()
	// A tree of files of several sizes, a subdirectory, and a hidden file,
	// which resources never copy.
	if err := os.MkdirAll(filepath.Join(src, "server", "lib", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"top.txt":                    "top",
		"server/one.txt":             "1",
		"server/lib/two.txt":         "22",
		"server/lib/deep/three.txt":  "333",
		".hidden":                    "not copied",
		"server/lib/deep/.dot":       "not copied either",
		"server/lib/deep/last.bin":   "4444",
		"server/lib/deep/other.bin":  "5",
		"server/lib/deep/another.js": "666666",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(src, filepath.FromSlash(name)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	executable := filepath.Join(src, "server", "run.sh")
	if err := os.WriteFile(executable, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	dst := filepath.Join(t.TempDir(), "resources")
	list := []resource{
		{name: "data", src: ""}, // an empty directory
		{name: "bundled", src: src},
	}
	if err := copyResources(list, dst); err != nil {
		t.Fatalf("copyResources: %v", err)
	}

	if info, err := os.Stat(filepath.Join(dst, "data")); err != nil || !info.IsDir() {
		t.Errorf("the empty resource directory was not made: %v", err)
	}
	for name, body := range files {
		got, err := os.ReadFile(filepath.Join(dst, "bundled", filepath.FromSlash(name)))
		switch {
		case name == ".hidden" || filepath.Base(name) == ".dot":
			if err == nil {
				t.Errorf("%s is hidden and must not be copied (got %q)", name, got)
			}
		case err != nil:
			t.Errorf("%s: %v", name, err)
		case string(got) != body:
			t.Errorf("%s holds %q, want %q", name, got, body)
		}
	}
	info, err := os.Stat(filepath.Join(dst, "bundled", "server", "run.sh"))
	if err != nil {
		t.Fatalf("run.sh: %v", err)
	}
	// Windows has no executable bit to keep.
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		t.Errorf("run.sh lost its executable bit: %v", info.Mode())
	}
}

func TestCopyResourcesReportsTheError(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	// A resource that contains the directory it is copied to is refused, as
	// a serial copy refused it.
	if err := copyResources([]resource{{name: "self", src: dir}}, dir); err == nil {
		t.Error("copyResources copied a resource into itself without an error")
	}
	// A source that is gone fails, and the error names it.
	gone := filepath.Join(src, "__missing__")
	if err := copyResources([]resource{{name: "gone", src: gone}}, t.TempDir()); err == nil {
		t.Error("copyResources of a missing source returned nil")
	}
}

func TestRunCopyJobsReportsTheFirstError(t *testing.T) {
	dir := t.TempDir()
	jobs := []copyJob{{src: filepath.Join(dir, "nope.txt"), dst: filepath.Join(dir, "out.txt"), mode: 0o644}}
	if err := runCopyJobs(jobs); err == nil {
		t.Error("runCopyJobs copied a file that is not there without an error")
	}
	if err := runCopyJobs(nil); err != nil {
		t.Errorf("runCopyJobs(nil) = %v", err)
	}
}
