package opener

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mattn/go-shellwords"
)

// ErrEmptyCommand is returned when a configured editor command template yields no executable.
var ErrEmptyCommand = errors.New("empty editor command")

// CommandNotFoundError reports that the configured editor binary could not be located in PATH.
type CommandNotFoundError struct {
	Command string
	Err     error
}

func (e *CommandNotFoundError) Error() string {
	return fmt.Sprintf("command not found: %s", e.Command)
}

func (e *CommandNotFoundError) Unwrap() error { return e.Err }

// IsCode reports whether the missing executable is VS Code's `code` CLI.
func (e *CommandNotFoundError) IsCode() bool {
	return strings.EqualFold(filepath.Base(e.Command), "code")
}

// Vars holds placeholder substitution values for an external editor invocation.
type Vars struct {
	Path string // absolute path to file
	Line int    // 1-based line number (<= 0 defaults to 1)
	Col  int    // 1-based column number (<= 0 defaults to 1)
	Root string // explorer / repository root directory
}

// Deps allows injecting environment lookup, PATH resolution, and process launch in tests.
type Deps struct {
	Getenv       func(string) string
	LookPath     func(string) (string, error)
	StartAndReap func(*exec.Cmd) error
}

func (d Deps) getenv(k string) string {
	if d.Getenv != nil {
		return d.Getenv(k)
	}
	return os.Getenv(k)
}

func (d Deps) lookPath(file string) (string, error) {
	if d.LookPath != nil {
		return d.LookPath(file)
	}
	return exec.LookPath(file)
}

func (d Deps) startAndReap(cmd *exec.Cmd) error {
	if d.StartAndReap != nil {
		return d.StartAndReap(cmd)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}

// BuildCommand constructs (executable, args) from a template without invoking a shell:
//  1. Expand environment variables (${EDITOR} defaults to "vi" when unset or empty).
//  2. Split words with go-shellwords (backtick/env execution disabled).
//  3. Substitute {path}, {line}, {col}, {root} inside each resulting word.
func BuildCommand(tmpl string, vars Vars, getenv func(string) string) (string, []string, error) {
	if getenv == nil {
		getenv = os.Getenv
	}

	expanded := os.Expand(tmpl, func(key string) string {
		val := getenv(key)
		if key == "EDITOR" && strings.TrimSpace(val) == "" {
			return "vi"
		}
		return val
	})

	p := shellwords.NewParser()
	p.ParseEnv = false
	p.ParseBacktick = false
	words, err := p.Parse(expanded)
	if err != nil {
		return "", nil, fmt.Errorf("invalid editor command %q: %w", tmpl, err)
	}
	if len(words) == 0 {
		return "", nil, ErrEmptyCommand
	}

	line := vars.Line
	if line <= 0 {
		line = 1
	}
	col := vars.Col
	if col <= 0 {
		col = 1
	}

	repl := strings.NewReplacer(
		"{path}", vars.Path,
		"{line}", strconv.Itoa(line),
		"{col}", strconv.Itoa(col),
		"{root}", vars.Root,
	)
	for i, w := range words {
		words[i] = repl.Replace(w)
	}

	if words[0] == "" {
		return "", nil, ErrEmptyCommand
	}
	return words[0], words[1:], nil
}

// LaunchGUI resolves and starts a GUI editor without connecting stdin/stdout/stderr
// and without waiting for it to exit (reaping the child in a background goroutine).
func LaunchGUI(tmpl string, vars Vars, deps Deps) error {
	name, args, err := BuildCommand(tmpl, vars, deps.getenv)
	if err != nil {
		return err
	}
	resolved, err := deps.lookPath(name)
	if err != nil {
		return &CommandNotFoundError{Command: name, Err: err}
	}

	cmd := exec.Command(resolved, args...)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	return deps.startAndReap(cmd)
}

// PrepareTerminalCmd resolves and returns an *exec.Cmd ready to be executed via
// tea.ExecProcess so the TUI pauses cleanly while the terminal editor runs.
func PrepareTerminalCmd(tmpl string, vars Vars, deps Deps) (*exec.Cmd, error) {
	name, args, err := BuildCommand(tmpl, vars, deps.getenv)
	if err != nil {
		return nil, err
	}
	resolved, err := deps.lookPath(name)
	if err != nil {
		return nil, &CommandNotFoundError{Command: name, Err: err}
	}
	return exec.Command(resolved, args...), nil
}
