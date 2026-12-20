package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sudabon/codeview/internal/config"
)

func TestParseCLI(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr bool
		check   func(t *testing.T, got ParsedCLI)
	}{
		{
			name: "no flags uses defaults",
			args: nil,
			check: func(t *testing.T, got ParsedCLI) {
				if got.View != "explorer" {
					t.Errorf("View = %q, want explorer", got.View)
				}
				if !got.Config.UI.Mouse {
					t.Errorf("Mouse = false, want true")
				}
				if got.Config.UI.Icons != "nerd" {
					t.Errorf("Icons = %q, want nerd", got.Config.UI.Icons)
				}
				if got.Config.UI.Theme != "auto" {
					t.Errorf("Theme = %q, want auto", got.Config.UI.Theme)
				}
				if got.Config.UI.Lang != "ja" {
					t.Errorf("Lang = %q, want ja", got.Config.UI.Lang)
				}
				if got.Config.NoGit {
					t.Errorf("NoGit = true, want false")
				}
				if got.Config.Debug {
					t.Errorf("Debug = true, want false")
				}
			},
		},
		{
			name: "all valid flags override config",
			args: []string{
				"-v", "scm",
				"-c", "/tmp/custom.toml",
				"--no-git",
				"--no-mouse",
				"--icons", "ascii",
				"--theme", "dark",
				"--lang", "en",
				"--debug",
				"some/path",
			},
			check: func(t *testing.T, got ParsedCLI) {
				if got.View != "scm" {
					t.Errorf("View = %q, want scm", got.View)
				}
				if got.ConfigPath != "/tmp/custom.toml" {
					t.Errorf("ConfigPath = %q, want /tmp/custom.toml", got.ConfigPath)
				}
				if !got.Config.NoGit {
					t.Errorf("NoGit = false, want true")
				}
				if got.Config.UI.Mouse {
					t.Errorf("Mouse = true, want false")
				}
				if got.Config.UI.Icons != "ascii" {
					t.Errorf("Icons = %q, want ascii", got.Config.UI.Icons)
				}
				if got.Config.UI.Theme != "dark" {
					t.Errorf("Theme = %q, want dark", got.Config.UI.Theme)
				}
				if got.Config.UI.Lang != "en" {
					t.Errorf("Lang = %q, want en", got.Config.UI.Lang)
				}
				if !got.Config.Debug {
					t.Errorf("Debug = false, want true")
				}
				if got.RootDir != "some/path" {
					t.Errorf("RootDir = %q, want some/path", got.RootDir)
				}
			},
		},
		{
			name: "unchanged flags preserve non-default base config",
			args: []string{"--icons", "unicode"},
			check: func(t *testing.T, got ParsedCLI) {
				if got.Config.UI.Icons != "unicode" {
					t.Errorf("Icons = %q, want unicode", got.Config.UI.Icons)
				}
			},
		},
		{
			name: "version flag",
			args: []string{"--version"},
			check: func(t *testing.T, got ParsedCLI) {
				if !got.ShowVersion {
					t.Errorf("ShowVersion = false, want true")
				}
			},
		},
		{
			name: "help short flag",
			args: []string{"-h"},
			check: func(t *testing.T, got ParsedCLI) {
				if !got.ShowHelp {
					t.Errorf("ShowHelp = false, want true")
				}
			},
		},
		{
			name:    "invalid view",
			args:    []string{"--view", "invalid"},
			wantErr: true,
		},
		{
			name:    "invalid icons",
			args:    []string{"--icons", "emoji"},
			wantErr: true,
		},
		{
			name:    "invalid theme",
			args:    []string{"--theme", "solarized"},
			wantErr: true,
		},
		{
			name:    "invalid lang",
			args:    []string{"--lang", "fr"},
			wantErr: true,
		},
		{
			name:    "unknown flag",
			args:    []string{"--foo"},
			wantErr: true,
		},
		{
			name:    "too many positional args",
			args:    []string{"a", "b"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseCLI(tt.args, config.Default())
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseCLI(%v) error = nil, want error", tt.args)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseCLI(%v) unexpected error: %v", tt.args, err)
			}
			if tt.check != nil {
				tt.check(t, got)
			}
		})
	}
}

func TestParseCLIPreservesBaseConfigWhenUnchanged(t *testing.T) {
	base := config.Default()
	base.UI.Icons = "ascii"
	base.UI.Theme = "light"
	base.UI.Lang = "en"
	base.UI.Mouse = false

	got, err := ParseCLI([]string{"--theme", "dark"}, base)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Config.UI.Icons != "ascii" {
		t.Errorf("Icons = %q, want ascii (preserved)", got.Config.UI.Icons)
	}
	if got.Config.UI.Theme != "dark" {
		t.Errorf("Theme = %q, want dark (overridden)", got.Config.UI.Theme)
	}
	if got.Config.UI.Lang != "en" {
		t.Errorf("Lang = %q, want en (preserved)", got.Config.UI.Lang)
	}
	if got.Config.UI.Mouse {
		t.Errorf("Mouse = true, want false (preserved)")
	}
}

func TestResolveTargetPath(t *testing.T) {
	tmp := t.TempDir()
	subDir := filepath.Join(tmp, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(subDir, "model.go")
	if err := os.WriteFile(filePath, []byte("package app\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("omitted uses cwd", func(t *testing.T) {
		root, initFile, err := ResolveTargetPath("", tmp)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if root != tmp {
			t.Errorf("root = %q, want %q", root, tmp)
		}
		if initFile != "" {
			t.Errorf("initFile = %q, want empty", initFile)
		}
	})

	t.Run("directory argument", func(t *testing.T) {
		root, initFile, err := ResolveTargetPath("sub", tmp)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if root != subDir {
			t.Errorf("root = %q, want %q", root, subDir)
		}
		if initFile != "" {
			t.Errorf("initFile = %q, want empty", initFile)
		}
	})

	t.Run("file argument uses parent as root and records file", func(t *testing.T) {
		root, initFile, err := ResolveTargetPath(filepath.Join("sub", "model.go"), tmp)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if root != subDir {
			t.Errorf("root = %q, want %q", root, subDir)
		}
		if initFile != filePath {
			t.Errorf("initFile = %q, want %q", initFile, filePath)
		}
	})

	t.Run("non-existent path returns error", func(t *testing.T) {
		_, _, err := ResolveTargetPath("does-not-exist", tmp)
		if err == nil {
			t.Fatal("expected error for non-existent path, got nil")
		}
	})
}

func TestRunCLIExitCodes(t *testing.T) {
	tmp := t.TempDir()

	t.Run("version works without TTY", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := runCLI([]string{"--version"}, runDeps{
			stdout: &out,
			stderr: &errBuf,
			getwd:  func() (string, error) { return tmp, nil },
			isTTY:  func() bool { return false },
		})
		if code != exitOK {
			t.Errorf("exit = %d, want %d", code, exitOK)
		}
		if !strings.Contains(out.String(), "codeview ") {
			t.Errorf("stdout = %q, want version line", out.String())
		}
	})

	t.Run("help works without TTY", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := runCLI([]string{"--help"}, runDeps{
			stdout: &out,
			stderr: &errBuf,
			getwd:  func() (string, error) { return tmp, nil },
			isTTY:  func() bool { return false },
		})
		if code != exitOK {
			t.Errorf("exit = %d, want %d", code, exitOK)
		}
		if !strings.Contains(out.String(), "Usage: codeview") {
			t.Errorf("stdout = %q, want usage", out.String())
		}
	})

	t.Run("non-TTY exits with code 2 and message", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := runCLI(nil, runDeps{
			stdout: &out,
			stderr: &errBuf,
			getwd:  func() (string, error) { return tmp, nil },
			isTTY:  func() bool { return false },
		})
		if code != exitUsage {
			t.Errorf("exit = %d, want %d", code, exitUsage)
		}
		if !strings.Contains(errBuf.String(), "codeview は対話端末で実行してください") {
			t.Errorf("stderr = %q, want TTY message", errBuf.String())
		}
	})

	t.Run("invalid flag exits with code 2", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := runCLI([]string{"--icons", "emoji"}, runDeps{
			stdout: &out,
			stderr: &errBuf,
			getwd:  func() (string, error) { return tmp, nil },
			isTTY:  func() bool { return true },
		})
		if code != exitUsage {
			t.Errorf("exit = %d, want %d", code, exitUsage)
		}
		if !strings.Contains(errBuf.String(), "--icons") {
			t.Errorf("stderr = %q, want --icons error", errBuf.String())
		}
	})

	t.Run("non-existent path exits with code 2", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := runCLI([]string{filepath.Join(tmp, "nope")}, runDeps{
			stdout: &out,
			stderr: &errBuf,
			getwd:  func() (string, error) { return tmp, nil },
			isTTY:  func() bool { return true },
		})
		if code != exitUsage {
			t.Errorf("exit = %d, want %d", code, exitUsage)
		}
	})
}
