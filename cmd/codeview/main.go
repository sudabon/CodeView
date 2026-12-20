package main

import (
	"fmt"
	"os"
	"runtime/debug"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"

	"github.com/sudabon/codeview/internal/app"
)

func main() {
	code := runCLI(os.Args[1:], runDeps{
		stdout: os.Stdout,
		stderr: os.Stderr,
		getwd:  os.Getwd,
		isTTY: func() bool {
			return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
		},
		runProgram: launchTUI,
	})
	os.Exit(code)
}

func launchTUI(parsed ParsedCLI) (exitCode int) {
	logPath, err := app.DefaultLogPath()
	if err != nil && parsed.Config.Debug {
		fmt.Fprintf(os.Stderr, "error: ログパスを解決できません: %v\n", err)
		return exitRuntime
	}

	logger, err := app.NewLogger(parsed.Config.Debug, logPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: ログファイルを開けません: %v\n", err)
		return exitRuntime
	}
	defer logger.Close()

	defer func() {
		if r := recover(); r != nil {
			_ = logger.LogPanic(r, debug.Stack())
			fmt.Fprintf(os.Stderr, "codeview: 予期しないエラーが発生しました (%v)。ログ: %s\n", r, logPath)
			exitCode = exitRuntime
		}
	}()

	logger.Logf("starting codeview root=%q initialFile=%q view=%q", parsed.RootDir, parsed.InitialFile, parsed.View)

	model := app.New(app.Options{
		Config:         parsed.Config,
		ConfigWarnings: parsed.ConfigWarnings,
		RootDir:        parsed.RootDir,
		InitialFile:    parsed.InitialFile,
		InitialView:    parsed.View,
		Logger:         logger,
	})

	p := tea.NewProgram(model)
	finalModel, err := p.Run()
	if fm, ok := finalModel.(app.Model); ok {
		fm.Close()
	}
	if err != nil {
		logger.Logf("program exited with error: %v", err)
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return exitRuntime
	}
	return exitOK
}
