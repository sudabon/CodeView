package opener

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// ErrNoClipboardTool is returned when OSC 52 is unsupported and no OS clipboard utility is found.
var ErrNoClipboardTool = errors.New("no clipboard utility available")

// ClipboardDeps allows injecting OS name, PATH lookup, and command execution in tests.
type ClipboardDeps struct {
	GOOS       string
	LookPath   func(string) (string, error)
	WriteStdin func(path string, args []string, data string) error
	OSC52      func(text string) tea.Cmd
}

func (d ClipboardDeps) goos() string {
	if d.GOOS != "" {
		return d.GOOS
	}
	return runtime.GOOS
}

func (d ClipboardDeps) lookPath(file string) (string, error) {
	if d.LookPath != nil {
		return d.LookPath(file)
	}
	return exec.LookPath(file)
}

func (d ClipboardDeps) writeStdin(path string, args []string, data string) error {
	if d.WriteStdin != nil {
		return d.WriteStdin(path, args, data)
	}
	cmd := exec.Command(path, args...)
	cmd.Stdin = strings.NewReader(data)
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Run()
}

type clipboardTool struct {
	name string
	args []string
}

// CopyToClipboard copies text via OSC 52 when supported by the terminal, otherwise
// falls back to OS tools (macOS: pbcopy; Linux: wl-copy, then xclip).
func CopyToClipboard(text string, osc52Supported bool, deps ClipboardDeps) (tea.Cmd, error) {
	if osc52Supported {
		if deps.OSC52 != nil {
			return deps.OSC52(text), nil
		}
		return tea.SetClipboard(text), nil
	}

	var candidates []clipboardTool
	switch deps.goos() {
	case "darwin":
		candidates = []clipboardTool{
			{name: "pbcopy"},
		}
	default:
		candidates = []clipboardTool{
			{name: "wl-copy"},
			{name: "xclip", args: []string{"-selection", "clipboard"}},
		}
	}

	for _, cand := range candidates {
		resolved, err := deps.lookPath(cand.name)
		if err != nil {
			continue
		}
		if err := deps.writeStdin(resolved, cand.args, text); err != nil {
			return nil, err
		}
		return nil, nil
	}

	return nil, ErrNoClipboardTool
}
