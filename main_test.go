package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParseArgsPositions(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantDir    string
		wantExts   []string
		wantOut    string
		wantAppend bool
		wantHelp   bool
		wantErr    bool
	}{
		{
			name:     "no args shows help",
			args:     []string{},
			wantHelp: true,
		},
		{
			name:     "basic positional",
			args:     []string{".", "c"},
			wantDir:  ".",
			wantExts: []string{"c"},
		},
		{
			name:       "append flag at end",
			args:       []string{".", "c", "-a"},
			wantDir:    ".",
			wantExts:   []string{"c"},
			wantAppend: true,
		},
		{
			name:       "append flag at start",
			args:       []string{"-a", ".", "c"},
			wantDir:    ".",
			wantExts:   []string{"c"},
			wantAppend: true,
		},
		{
			name:       "append flag in middle",
			args:       []string{".", "-a", "c"},
			wantDir:    ".",
			wantExts:   []string{"c"},
			wantAppend: true,
		},
		{
			name:       "long append flag",
			args:       []string{"--append", "src", ".go"},
			wantDir:    "src",
			wantExts:   []string{"go"},
			wantAppend: true,
		},
		{
			name:     "then flag at end",
			args:     []string{".", "h", "--then", "c"},
			wantDir:  ".",
			wantExts: []string{"h", "c"},
		},
		{
			name:     "then flag at start",
			args:     []string{"--then", "c", ".", "h"},
			wantDir:  ".",
			wantExts: []string{"h", "c"},
		},
		{
			name:     "then flag between dir and ext",
			args:     []string{".", "--then", "c", "h"},
			wantDir:  ".",
			wantExts: []string{"h", "c"},
		},
		{
			name:       "multiple then flags and append mixed",
			args:       []string{"--then=c", "-a", ".", "h", "--then", "py"},
			wantDir:    ".",
			wantExts:   []string{"h", "c", "py"},
			wantAppend: true,
		},
		{
			name:       "double dash allows hyphenated dir name",
			args:       []string{"-a", "--", "-my-dir", "c"},
			wantDir:    "-my-dir",
			wantExts:   []string{"c"},
			wantAppend: true,
		},
		{
			name:     "out flag short",
			args:     []string{".", "c", "-o", "custom.txt"},
			wantDir:  ".",
			wantExts: []string{"c"},
			wantOut:  "custom.txt",
		},
		{
			name:     "out flag long at start",
			args:     []string{"--out", "notes.md", ".", "c"},
			wantDir:  ".",
			wantExts: []string{"c"},
			wantOut:  "notes.md",
		},
		{
			name:     "out flag equals syntax",
			args:     []string{".", "--out=dir/out.txt", "c"},
			wantDir:  ".",
			wantExts: []string{"c"},
			wantOut:  "dir/out.txt",
		},
		{
			name:     "short out flag equals syntax",
			args:     []string{"-o=out.txt", ".", "c"},
			wantDir:  ".",
			wantExts: []string{"c"},
			wantOut:  "out.txt",
		},
		{
			name:    "missing out argument",
			args:    []string{".", "c", "-o"},
			wantErr: true,
		},
		{
			name:    "out followed by another flag",
			args:    []string{".", "c", "-o", "-a"},
			wantErr: true,
		},
		{
			name:    "empty out equals",
			args:    []string{".", "c", "--out="},
			wantErr: true,
		},
		{
			name:     "help flag anywhere",
			args:     []string{".", "c", "--help"},
			wantHelp: true,
		},
		{
			name:    "missing then argument",
			args:    []string{".", "h", "--then"},
			wantErr: true,
		},
		{
			name:    "then followed by another flag",
			args:    []string{".", "h", "--then", "-a"},
			wantErr: true,
		},
		{
			name:    "empty then equals",
			args:    []string{".", "h", "--then="},
			wantErr: true,
		},
		{
			name:    "unknown flag",
			args:    []string{".", "h", "--unknown"},
			wantErr: true,
		},
		{
			name:    "missing ext positional",
			args:    []string{"-a", "."},
			wantErr: true,
		},
		{
			name:    "extra positional without then",
			args:    []string{".", "h", "c"},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := parseArgs(tc.args)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for args %v, got nil", tc.args)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for args %v: %v", tc.args, err)
			}
			if cfg.showHelp != tc.wantHelp {
				t.Fatalf("showHelp = %v, want %v", cfg.showHelp, tc.wantHelp)
			}
			if tc.wantHelp {
				return
			}
			if cfg.dir != tc.wantDir {
				t.Errorf("dir = %q, want %q", cfg.dir, tc.wantDir)
			}
			if !slices.Equal(cfg.extensions, tc.wantExts) {
				t.Errorf("extensions = %v, want %v", cfg.extensions, tc.wantExts)
			}
			if cfg.appendMode != tc.wantAppend {
				t.Errorf("appendMode = %v, want %v", cfg.appendMode, tc.wantAppend)
			}
			expectedOut := tc.wantOut
			if expectedOut == "" {
				expectedOut = defaultOutputFile
			}
			if cfg.outFile != expectedOut {
				t.Errorf("outFile = %q, want %q", cfg.outFile, expectedOut)
			}
		})
	}
}

func TestRunWithThenAndAppend(t *testing.T) {
	srcDir := t.TempDir()
	outDir := t.TempDir()
	outFile := filepath.Join(outDir, "summary.txt")

	writeTestFile := func(name, content string) {
		t.Helper()
		full := filepath.Join(srcDir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	writeTestFile("foo.h", "void foo(void);")
	writeTestFile("sub/foo.c", "void foo(void) {}")
	writeTestFile("script.py", "print('hi')")

	t.Run("h then c", func(t *testing.T) {
		cfg, err := parseArgs([]string{srcDir, "h", "--then", "c", "-o", outFile})
		if err != nil {
			t.Fatal(err)
		}
		count, err := run(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if count != 2 {
			t.Fatalf("count = %d, want 2", count)
		}

		got, err := os.ReadFile(outFile)
		if err != nil {
			t.Fatal(err)
		}
		want := "// foo.h\nvoid foo(void);\n\n// foo.c\nvoid foo(void) {}\n"
		if string(got) != want {
			t.Errorf("summary.txt =\n%q\nwant:\n%q", string(got), want)
		}
	})

	t.Run("first ext empty still overwrites old summary cleanly", func(t *testing.T) {
		cfg, err := parseArgs([]string{"--out", outFile, srcDir, "rs", "--then", "c"})
		if err != nil {
			t.Fatal(err)
		}
		count, err := run(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("count = %d, want 1", count)
		}

		got, err := os.ReadFile(outFile)
		if err != nil {
			t.Fatal(err)
		}
		want := "// foo.c\nvoid foo(void) {}\n"
		if string(got) != want {
			t.Errorf("summary.txt =\n%q\nwant:\n%q", string(got), want)
		}
	})

	t.Run("append flag at start combined with then", func(t *testing.T) {
		cfg, err := parseArgs([]string{"-a", "-o", outFile, "--then", "py", srcDir, "h"})
		if err != nil {
			t.Fatal(err)
		}
		count, err := run(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if count != 2 {
			t.Fatalf("count = %d, want 2", count)
		}

		got, err := os.ReadFile(outFile)
		if err != nil {
			t.Fatal(err)
		}
		want := "// foo.c\nvoid foo(void) {}\n\n// foo.h\nvoid foo(void);\n\n# script.py\nprint('hi')\n"
		if string(got) != want {
			t.Errorf("summary.txt =\n%q\nwant:\n%q", string(got), want)
		}
	})
}
