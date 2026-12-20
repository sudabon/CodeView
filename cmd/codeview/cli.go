package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/spf13/pflag"

	"github.com/sudabon/codeview/internal/config"
)

const (
	exitOK      = 0
	exitRuntime = 1
	exitUsage   = 2
)

// Build metadata populated via -ldflags -X.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

var (
	validViews  = []string{"explorer", "scm"}
	validIcons  = []string{"nerd", "unicode", "ascii"}
	validThemes = []string{"dark", "light", "auto"}
	validLangs  = []string{"ja", "en"}
)

// ParsedCLI holds the validated result of CLI parsing and path resolution.
type ParsedCLI struct {
	Config             config.Config
	ConfigWarnings     []config.Warning
	View               string
	ConfigPath         string
	ConfigPathExplicit bool
	RootDir            string
	InitialFile        string
	ShowVersion        bool
	ShowHelp           bool
	HelpText           string
}

// ParseCLI parses flags and positional arguments, applies overrides to baseCfg,
// and validates enum values. It does NOT resolve the filesystem path yet.
func ParseCLI(args []string, baseCfg config.Config) (ParsedCLI, error) {
	var res ParsedCLI
	res.Config = baseCfg

	fs := pflag.NewFlagSet("codeview", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var (
		viewFlag   string
		configPath string
		noGit      bool
		noMouse    bool
		iconsFlag  string
		themeFlag  string
		langFlag   string
		debugFlag  bool
		verFlag    bool
		helpFlag   bool
	)

	fs.StringVarP(&viewFlag, "view", "v", "explorer", "起動時に表示するビュー (explorer|scm)")
	fs.StringVarP(&configPath, "config", "c", "", "設定ファイルのパス")
	fs.BoolVar(&noGit, "no-git", false, "git 連携を無効化")
	fs.BoolVar(&noMouse, "no-mouse", false, "マウスを無効化")
	fs.StringVar(&iconsFlag, "icons", baseCfg.UI.Icons, "アイコン種別 (nerd|unicode|ascii)")
	fs.StringVar(&themeFlag, "theme", baseCfg.UI.Theme, "テーマ (dark|light|auto)")
	fs.StringVar(&langFlag, "lang", baseCfg.UI.Lang, "表示言語 (ja|en)")
	fs.BoolVar(&debugFlag, "debug", false, "デバッグログを出力")
	fs.BoolVar(&verFlag, "version", false, "バージョンを表示")
	fs.BoolVarP(&helpFlag, "help", "h", false, "ヘルプを表示")

	usageText := func() string {
		return "Usage: codeview [flags] [path]\n\nFlags:\n" + fs.FlagUsages()
	}

	if err := fs.Parse(args); err != nil {
		return ParsedCLI{HelpText: usageText()}, err
	}

	res.HelpText = usageText()
	res.ShowHelp = helpFlag
	res.ShowVersion = verFlag
	if helpFlag || verFlag {
		return res, nil
	}

	if !slices.Contains(validViews, viewFlag) {
		return res, fmt.Errorf("--view の値が不正です: %q (explorer|scm を指定してください)", viewFlag)
	}
	res.View = viewFlag

	if fs.Changed("config") {
		res.ConfigPath = configPath
		res.ConfigPathExplicit = true
	}
	if fs.Changed("no-git") {
		res.Config.NoGit = noGit
	}
	if fs.Changed("no-mouse") {
		res.Config.UI.Mouse = !noMouse
	}
	if fs.Changed("icons") {
		if !slices.Contains(validIcons, iconsFlag) {
			return res, fmt.Errorf("--icons の値が不正です: %q (nerd|unicode|ascii を指定してください)", iconsFlag)
		}
		res.Config.UI.Icons = iconsFlag
	}
	if fs.Changed("theme") {
		if !slices.Contains(validThemes, themeFlag) {
			return res, fmt.Errorf("--theme の値が不正です: %q (dark|light|auto を指定してください)", themeFlag)
		}
		res.Config.UI.Theme = themeFlag
	}
	if fs.Changed("lang") {
		if !slices.Contains(validLangs, langFlag) {
			return res, fmt.Errorf("--lang の値が不正です: %q (ja|en を指定してください)", langFlag)
		}
		res.Config.UI.Lang = langFlag
	}
	if fs.Changed("debug") {
		res.Config.Debug = debugFlag
	}

	pos := fs.Args()
	if len(pos) > 1 {
		return res, fmt.Errorf("パス引数は1つだけ指定してください (指定数: %d)", len(pos))
	}
	if len(pos) == 1 {
		res.RootDir = pos[0] // resolved by ResolveTargetPath
	}

	return res, nil
}

// ResolveTargetPath resolves an optional target path argument relative to cwd.
// When rawPath is empty, cwd is returned as rootDir.
// When rawPath points to a directory, its absolute path is returned as rootDir.
// When rawPath points to a file, its parent directory is rootDir and the file's
// absolute path is returned as initialFile.
func ResolveTargetPath(rawPath, cwd string) (rootDir string, initialFile string, err error) {
	if rawPath == "" {
		abs, err := filepath.Abs(cwd)
		if err != nil {
			return "", "", fmt.Errorf("カレントディレクトリを解決できません: %w", err)
		}
		return abs, "", nil
	}

	candidate := rawPath
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(cwd, candidate)
	}
	abs, err := filepath.Abs(candidate)
	if err != nil {
		return "", "", fmt.Errorf("パスを解決できません: %w", err)
	}

	info, err := os.Stat(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", fmt.Errorf("パスが存在しません: %s", rawPath)
		}
		return "", "", fmt.Errorf("パスにアクセスできません: %s: %w", rawPath, err)
	}

	if info.IsDir() {
		return abs, "", nil
	}
	return filepath.Dir(abs), abs, nil
}

// FormatVersion formats the --version output line.
func FormatVersion() string {
	return fmt.Sprintf("codeview %s (commit: %s, built: %s)", version, commit, date)
}

type runDeps struct {
	stdout      io.Writer
	stderr      io.Writer
	getwd       func() (string, error)
	getenv      func(string) string
	userHomeDir func() (string, error)
	isTTY       func() bool
	runProgram  func(ParsedCLI) int
}

func runCLI(args []string, deps runDeps) int {
	parsed, err := ParseCLI(args, config.Default())
	if err != nil {
		fmt.Fprintf(deps.stderr, "error: %v\n\n%s", err, parsed.HelpText)
		return exitUsage
	}

	if parsed.ShowHelp {
		fmt.Fprint(deps.stdout, parsed.HelpText)
		return exitOK
	}

	if parsed.ShowVersion {
		fmt.Fprintln(deps.stdout, FormatVersion())
		return exitOK
	}

	getenv := deps.getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	userHomeDir := deps.userHomeDir
	if userHomeDir == nil {
		userHomeDir = os.UserHomeDir
	}

	cfgPath := parsed.ConfigPath
	explicit := parsed.ConfigPathExplicit
	if !explicit {
		xdg := getenv("XDG_CONFIG_HOME")
		home := ""
		if xdg == "" {
			home, _ = userHomeDir()
		}
		cfgPath, _ = config.ResolvePath("", xdg, home)
	}

	fileCfg, warnings, err := config.LoadFile(cfgPath, explicit)
	if err != nil {
		if errors.Is(err, config.ErrConfigNotFound) {
			fmt.Fprintf(deps.stderr, "error: 設定ファイルが見つかりません: %s\n", cfgPath)
		} else {
			fmt.Fprintf(deps.stderr, "error: %v\n", err)
		}
		return exitUsage
	}

	parsed, err = ParseCLI(args, fileCfg)
	if err != nil {
		fmt.Fprintf(deps.stderr, "error: %v\n\n%s", err, parsed.HelpText)
		return exitUsage
	}
	parsed.ConfigWarnings = warnings

	if !deps.isTTY() {
		fmt.Fprintln(deps.stderr, "codeview は対話端末で実行してください")
		return exitUsage
	}

	cwd, err := deps.getwd()
	if err != nil {
		fmt.Fprintf(deps.stderr, "error: %v\n", err)
		return exitRuntime
	}

	rootDir, initialFile, err := ResolveTargetPath(parsed.RootDir, cwd)
	if err != nil {
		fmt.Fprintf(deps.stderr, "error: %v\n", err)
		return exitUsage
	}
	parsed.RootDir = rootDir
	parsed.InitialFile = initialFile

	if deps.runProgram != nil {
		return deps.runProgram(parsed)
	}
	return exitOK
}
