package opener

import (
	"errors"
	"os/exec"
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestBuildCommand(t *testing.T) {
	t.Run("GUI default with spaces and shell metacharacters", func(t *testing.T) {
		name, args, err := BuildCommand(
			"code -g {path}:{line}",
			Vars{Path: "/tmp/my notes/a; $(rm -rf /).md", Line: 42, Root: "/tmp"},
			func(string) string { return "" },
		)
		if err != nil {
			t.Fatalf("BuildCommand err: %v", err)
		}
		if name != "code" {
			t.Fatalf("name = %q, want code", name)
		}
		wantArgs := []string{"-g", "/tmp/my notes/a; $(rm -rf /).md:42"}
		if !reflect.DeepEqual(args, wantArgs) {
			t.Fatalf("args = %#v, want %#v", args, wantArgs)
		}
	})

	t.Run("terminal default with unset EDITOR falls back to vi", func(t *testing.T) {
		name, args, err := BuildCommand(
			"${EDITOR} +{line} {path}",
			Vars{Path: "/repo/my file.go", Line: 0},
			func(string) string { return "" },
		)
		if err != nil {
			t.Fatalf("BuildCommand err: %v", err)
		}
		if name != "vi" {
			t.Fatalf("name = %q, want vi", name)
		}
		wantArgs := []string{"+1", "/repo/my file.go"}
		if !reflect.DeepEqual(args, wantArgs) {
			t.Fatalf("args = %#v, want %#v", args, wantArgs)
		}
	})

	t.Run("EDITOR with flags like code -w splits before placeholder substitution", func(t *testing.T) {
		name, args, err := BuildCommand(
			"${EDITOR} +{line} {path}",
			Vars{Path: "/repo/dir with spaces/file;1.txt", Line: 7},
			func(k string) string {
				if k == "EDITOR" {
					return "code -w"
				}
				return ""
			},
		)
		if err != nil {
			t.Fatalf("BuildCommand err: %v", err)
		}
		if name != "code" {
			t.Fatalf("name = %q, want code", name)
		}
		wantArgs := []string{"-w", "+7", "/repo/dir with spaces/file;1.txt"}
		if !reflect.DeepEqual(args, wantArgs) {
			t.Fatalf("args = %#v, want %#v", args, wantArgs)
		}
	})

	t.Run("col and root placeholders", func(t *testing.T) {
		name, args, err := BuildCommand(
			"nvim --cmd 'cd {root}' '+call cursor({line},{col})' {path}",
			Vars{Path: "/work/a.go", Line: 10, Col: 5, Root: "/work"},
			nil,
		)
		if err != nil {
			t.Fatalf("BuildCommand err: %v", err)
		}
		if name != "nvim" {
			t.Fatalf("name = %q, want nvim", name)
		}
		wantArgs := []string{"--cmd", "cd /work", "+call cursor(10,5)", "/work/a.go"}
		if !reflect.DeepEqual(args, wantArgs) {
			t.Fatalf("args = %#v, want %#v", args, wantArgs)
		}
	})
}

func TestLaunchGUIAndMissingCommand(t *testing.T) {
	t.Run("missing code command returns CommandNotFoundError with IsCode=true", func(t *testing.T) {
		err := LaunchGUI("code -g {path}:{line}", Vars{Path: "/a.go", Line: 12}, Deps{
			LookPath: func(name string) (string, error) {
				return "", exec.ErrNotFound
			},
		})
		var nf *CommandNotFoundError
		if !errors.As(err, &nf) {
			t.Fatalf("err = %T(%v), want *CommandNotFoundError", err, err)
		}
		if !nf.IsCode() {
			t.Errorf("IsCode() = false, want true")
		}
	})

	t.Run("missing non-code command has IsCode=false", func(t *testing.T) {
		err := LaunchGUI("myeditor {path}", Vars{Path: "/a.go", Line: 1}, Deps{
			LookPath: func(string) (string, error) { return "", exec.ErrNotFound },
		})
		var nf *CommandNotFoundError
		if !errors.As(err, &nf) || nf.IsCode() || nf.Command != "myeditor" {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("GUI launch disconnects stdio and passes exact args", func(t *testing.T) {
		var captured *exec.Cmd
		err := LaunchGUI("code -g {path}:{line}", Vars{Path: "/proj/main.go", Line: 42}, Deps{
			LookPath: func(name string) (string, error) { return "/usr/local/bin/" + name, nil },
			StartAndReap: func(cmd *exec.Cmd) error {
				captured = cmd
				return nil
			},
		})
		if err != nil {
			t.Fatalf("LaunchGUI err: %v", err)
		}
		if captured == nil {
			t.Fatal("StartAndReap was not called")
		}
		if captured.Stdin != nil || captured.Stdout != nil || captured.Stderr != nil {
			t.Error("GUI command must not connect Stdin/Stdout/Stderr")
		}
		wantArgs := []string{"/usr/local/bin/code", "-g", "/proj/main.go:42"}
		if !reflect.DeepEqual(captured.Args, wantArgs) {
			t.Errorf("cmd.Args = %#v, want %#v", captured.Args, wantArgs)
		}
	})
}

func TestPrepareTerminalCmd(t *testing.T) {
	cmd, err := PrepareTerminalCmd("${EDITOR} +{line} {path}", Vars{Path: "/proj/main.go", Line: 9}, Deps{
		Getenv:   func(string) string { return "nvim" },
		LookPath: func(name string) (string, error) { return "/opt/bin/" + name, nil },
	})
	if err != nil {
		t.Fatalf("PrepareTerminalCmd err: %v", err)
	}
	wantArgs := []string{"/opt/bin/nvim", "+9", "/proj/main.go"}
	if !reflect.DeepEqual(cmd.Args, wantArgs) {
		t.Errorf("cmd.Args = %#v, want %#v", cmd.Args, wantArgs)
	}
}

func TestCopyToClipboard(t *testing.T) {
	t.Run("OSC 52 supported uses OSC 52 command", func(t *testing.T) {
		var oscText string
		cmd, err := CopyToClipboard("internal/app/model.go", true, ClipboardDeps{
			OSC52: func(s string) tea.Cmd {
				oscText = s
				return func() tea.Msg { return nil }
			},
		})
		if err != nil || cmd == nil || oscText != "internal/app/model.go" {
			t.Fatalf("OSC 52 copy failed: err=%v cmd=%v text=%q", err, cmd, oscText)
		}
	})

	t.Run("macOS fallback uses pbcopy", func(t *testing.T) {
		var gotBin, gotData string
		cmd, err := CopyToClipboard("/abs/path.go", false, ClipboardDeps{
			GOOS: "darwin",
			LookPath: func(name string) (string, error) {
				if name == "pbcopy" {
					return "/usr/bin/pbcopy", nil
				}
				return "", exec.ErrNotFound
			},
			WriteStdin: func(path string, args []string, data string) error {
				gotBin = path
				gotData = data
				return nil
			},
		})
		if err != nil || cmd != nil {
			t.Fatalf("pbcopy failed: err=%v cmd=%v", err, cmd)
		}
		if gotBin != "/usr/bin/pbcopy" || gotData != "/abs/path.go" {
			t.Errorf("got bin=%q data=%q", gotBin, gotData)
		}
	})

	t.Run("Linux falls back from wl-copy to xclip", func(t *testing.T) {
		var gotBin string
		var gotArgs []string
		var gotData string
		_, err := CopyToClipboard("rel/path.go", false, ClipboardDeps{
			GOOS: "linux",
			LookPath: func(name string) (string, error) {
				if name == "xclip" {
					return "/usr/bin/xclip", nil
				}
				return "", exec.ErrNotFound
			},
			WriteStdin: func(path string, args []string, data string) error {
				gotBin = path
				gotArgs = args
				gotData = data
				return nil
			},
		})
		if err != nil {
			t.Fatalf("xclip fallback failed: %v", err)
		}
		if gotBin != "/usr/bin/xclip" || !reflect.DeepEqual(gotArgs, []string{"-selection", "clipboard"}) || gotData != "rel/path.go" {
			t.Errorf("got bin=%q args=%#v data=%q", gotBin, gotArgs, gotData)
		}
	})

	t.Run("Linux with neither wl-copy nor xclip returns ErrNoClipboardTool", func(t *testing.T) {
		_, err := CopyToClipboard("a.go", false, ClipboardDeps{
			GOOS:     "linux",
			LookPath: func(string) (string, error) { return "", exec.ErrNotFound },
		})
		if !errors.Is(err, ErrNoClipboardTool) {
			t.Fatalf("err = %v, want ErrNoClipboardTool", err)
		}
	})
}
