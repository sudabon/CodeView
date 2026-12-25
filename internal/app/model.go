package app

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/sudabon/codeview/internal/config"
	"github.com/sudabon/codeview/internal/editor/diffview"
	"github.com/sudabon/codeview/internal/editor/tabs"
	"github.com/sudabon/codeview/internal/editor/viewer"
	"github.com/sudabon/codeview/internal/fstree"
	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/highlight"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/layout"
	"github.com/sudabon/codeview/internal/opener"
	"github.com/sudabon/codeview/internal/overlay"
	"github.com/sudabon/codeview/internal/sidebar/activitybar"
	"github.com/sudabon/codeview/internal/sidebar/explorer"
	"github.com/sudabon/codeview/internal/sidebar/scm"
	"github.com/sudabon/codeview/internal/statusbar"
	"github.com/sudabon/codeview/internal/termcap"
	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
	"github.com/sudabon/codeview/internal/trash"
	"github.com/sudabon/codeview/internal/watch"
)

const previewDebounce = 100 * time.Millisecond

// Focus identifies which area currently receives keyboard input.
type Focus int

const (
	FocusSidebar Focus = iota
	FocusEditor
	FocusOverlay
)

// EditorInputMode distinguishes what the bottom editor input bar is currently collecting.
type EditorInputMode int

const (
	EditorInputNone EditorInputMode = iota
	EditorInputSearch
	EditorInputGotoLine
)

// PreviewTickMsg is delivered after previewDebounce to trigger an auto-preview
// load only if Seq matches the latest requested sequence number.
type PreviewTickMsg struct {
	Seq  uint64
	Path string
}

// ToastMsg requests displaying a transient status bar notification.
type ToastMsg struct {
	Message string
	Kind    overlay.ToastKind
}

// TerminalEditorDoneMsg is delivered when an external terminal editor exits.
type TerminalEditorDoneMsg struct {
	Path string
	Err  error
}

// Options configures initial construction of the root app.Model.
type Options struct {
	Config         config.Config
	ConfigWarnings []config.Warning
	RootDir        string
	InitialFile   string
	InitialView   string // "explorer" | "scm"
	Logger        *Logger
	PlainTheme    bool // true for colorless golden tests
	Now           func() time.Time
	OpenerDeps    opener.Deps
	ClipboardDeps opener.ClipboardDeps
	ExecProcess   func(*exec.Cmd, tea.ExecCallback) tea.Cmd
	GitRunner     *git.Runner
	Trasher       trash.Trasher
	StateHome     string
	WatchFactory  func(watch.Options) (watch.Watcher, error)
}

// Model is the root Bubble Tea v2 model owning all workbench state and sub-models.
type Model struct {
	Cfg         config.Config
	RootDir     string
	InitialFile string
	Cat         i18n.Catalog
	Theme       theme.Theme
	PlainTheme  bool
	Icons       theme.IconSet
	Caps            termcap.Caps
	Keys            KeyMap
	Logger          *Logger
	StartupWarnings []string
	themeWaiting    bool

	Width       int
	Height      int
	Focus       Focus
	prevFocus   Focus
	LayoutState layout.State

	ActivityBar    activitybar.Model
	Explorer       explorer.Model
	SCM            scm.Model
	Tabs           tabs.Model
	emptyViewer    viewer.Model
	StatusBar      statusbar.Model
	Toast          overlay.Toast
	FilterInput    overlay.InputBar
	EditorInput    overlay.InputBar
	EditorInputMod EditorInputMode
	Help           overlay.HelpModal
	ErrorModal     overlay.ErrorModal
	Confirm        overlay.Confirm
	QuickOpen      overlay.QuickOpen
	HighlightCache *highlight.Cache
	EditorConfig   *config.EditorConfigResolver

	// Git integration and file watching state (M3/M4)
	GitRunner        *git.Runner
	WriteQueue       *git.WriteQueue
	Trasher          trash.Trasher
	StateHome        string
	Now              func() time.Time
	Repo             git.DetectResult
	RootPrefixInRepo string
	StatusSched      *git.StatusScheduler
	StatusSeq        uint64
	GitStatus        git.DerivedStatus
	IgnoreCacheGen   uint64
	Watcher          watch.Watcher
	WatchFactory     func(watch.Options) (watch.Watcher, error)
	watchCh          <-chan watch.Batch
	pendingConfirm   *pendingConfirmAction
	confirmSeq       uint64
	forceDiffRefresh bool

	ErrorCount                 int
	LastErrorDetail            string
	gitMissingNotified         bool
	untrackedCollapsedNotified bool
	spinnerFrame               int
	spinnerActive              bool

	OpenerDeps    opener.Deps
	ClipboardDeps opener.ClipboardDeps
	ExecProcess   func(*exec.Cmd, tea.ExecCallback) tea.Cmd

	previewSeq     uint64
	scmPreviewSeq  uint64
	initialLoadGen uint64
	revealGen      uint64
	revealTarget   string
	syntaxWarned   bool
	draggingBorder bool
	dragStartX     int
	dragStartWidth int
	sel            textSelection
}

// New constructs a new root Model ready for tea.NewProgram or direct test execution.
func New(opts Options) Model {
	cfg := opts.Config
	cat := i18n.New(cfg.UI.Lang)

	th := selectTheme(cfg.UI.Theme, true, cfg.UI.PaintBackground, opts.PlainTheme)
	icons := theme.Icons(cfg.UI.Icons)

	initialView := activitybar.ViewExplorer
	if opts.InitialView == "scm" {
		initialView = activitybar.ViewSCM
	}

	tree := fstree.New(opts.RootDir, fstree.Options{
		Exclude:        cfg.Explorer.Exclude,
		ShowHidden:     cfg.Explorer.ShowHidden,
		HideIgnored:    cfg.Explorer.HideIgnored,
		CompactFolders: cfg.Explorer.CompactFolders,
		Sort:           cfg.Explorer.Sort,
	})

	exp := explorer.New(tree, cfg.Explorer.AutoPreview, opts.InitialFile, cat)
	exp.DimIgnored = cfg.Explorer.DimIgnored
	exp.HideIgnored = cfg.Explorer.HideIgnored
	if opts.Now != nil {
		exp.Now = opts.Now
	}

	scmModel := scm.New(cat)
	scmModel.AutoPreview = cfg.SCM.AutoPreview
	scmModel.SetViewMode(cfg.SCM.ViewMode, 20)
	if opts.Now != nil {
		scmModel.Now = opts.Now
	}

	gitRunner := opts.GitRunner
	if gitRunner == nil {
		var logFn git.LogFunc
		if opts.Logger != nil {
			logFn = opts.Logger.Logf
		}
		gitRunner = git.NewRunner(logFn)
	}
	writeQueue := git.NewWriteQueue(gitRunner, nil)
	trasher := opts.Trasher
	if trasher == nil {
		trasher = trash.Default()
	}

	tabStrip := tabs.New(cfg.Editor.MaxTabs)
	emptyV := newViewerForConfig(cfg, cat)

	var initGen uint64
	if opts.InitialFile != "" {
		rel := relToRoot(opts.RootDir, opts.InitialFile)
		_, _, initGen = tabStrip.OpenPinned(opts.InitialFile, rel, func() viewer.Model {
			return newViewerForConfig(cfg, cat)
		})
	}

	execFn := opts.ExecProcess
	if execFn == nil {
		execFn = tea.ExecProcess
	}

	keys, keyWarnings := BuildKeyMap(cat, cfg.Keymap)

	var startupWarnings []string
	for _, w := range opts.ConfigWarnings {
		msg := w.String()
		startupWarnings = append(startupWarnings, msg)
		if opts.Logger != nil {
			opts.Logger.Logf("config warning: %s", msg)
		}
	}
	for _, kw := range keyWarnings {
		startupWarnings = append(startupWarnings, kw)
		if opts.Logger != nil {
			opts.Logger.Logf("keymap warning: %s", kw)
		}
	}

	return Model{
		Cfg:             cfg,
		RootDir:         opts.RootDir,
		InitialFile:     opts.InitialFile,
		Cat:             cat,
		Theme:           th,
		PlainTheme:      opts.PlainTheme,
		Icons:           icons,
		Caps:            termcap.New(),
		Keys:            keys,
		Logger:          opts.Logger,
		StartupWarnings: startupWarnings,
		themeWaiting:    cfg.UI.Theme == "auto" && !opts.PlainTheme,

		Focus:     FocusSidebar,
		prevFocus: FocusSidebar,
		LayoutState: layout.State{
			ActivityBarEnabled: cfg.UI.ActivityBar,
			BreadcrumbsEnabled: cfg.UI.Breadcrumbs,
			SidebarVisible:     true,
			DrawerOpen:         false,
			SidebarWidth:       cfg.UI.SidebarWidth,
		},

		ActivityBar:    activitybar.New(initialView),
		Explorer:       exp,
		SCM:            scmModel,
		Tabs:           tabStrip,
		emptyViewer:    emptyV,
		Toast:          overlay.NewToast(opts.Now),
		FilterInput:    overlay.NewInputBar(),
		EditorInput:    overlay.NewInputBar(),
		Help:           overlay.NewHelpModal(),
		ErrorModal:     overlay.NewErrorModal(),
		Confirm:        overlay.NewConfirm(),
		QuickOpen:      overlay.NewQuickOpen(cat),
		HighlightCache: highlight.NewCache(highlight.DefaultCacheCapacity),
		EditorConfig:   config.NewEditorConfigResolver(),

		GitRunner:    gitRunner,
		WriteQueue:   writeQueue,
		Trasher:      trasher,
		StateHome:    opts.StateHome,
		Now:          opts.Now,
		StatusSched:  git.NewStatusScheduler(),
		WatchFactory: opts.WatchFactory,

		OpenerDeps:     opts.OpenerDeps,
		ClipboardDeps:  opts.ClipboardDeps,
		ExecProcess:    execFn,
		initialLoadGen: initGen,
	}
}

func selectTheme(mode string, darkBg, paintBg, plain bool) theme.Theme {
	if plain {
		return theme.Plain()
	}
	switch mode {
	case "light":
		return theme.Light(paintBg)
	case "dark":
		return theme.Dark(paintBg)
	default:
		if !darkBg {
			return theme.Light(paintBg)
		}
		return theme.Dark(paintBg)
	}
}

func newViewerForConfig(cfg config.Config, cat i18n.Catalog) viewer.Model {
	v := viewer.New(cfg.Editor.TabSize, cfg.Editor.LineNumbers, cfg.Editor.Wrap, cat)
	v.IndentGuides = cfg.Editor.IndentGuides
	return v
}

func relToRoot(rootDir, absPath string) string {
	rel, err := filepath.Rel(rootDir, absPath)
	if err != nil {
		return filepath.Base(absPath)
	}
	return rel
}

// ActiveViewer returns a pointer to the active file tab's viewer, or nil when no file tab is active.
func (m *Model) ActiveViewer() *viewer.Model {
	if tab := m.Tabs.Active(); tab != nil && tab.Kind == tabs.TabFile {
		return &tab.Viewer
	}
	return nil
}

// ActiveDiff returns a pointer to the active diff tab's diffview, or nil when no diff tab is active.
func (m *Model) ActiveDiff() *diffview.Model {
	if tab := m.Tabs.Active(); tab != nil && tab.Kind == tabs.TabDiff {
		return &tab.Diff
	}
	return nil
}

// Init implements tea.Model. It kicks off terminal capability queries, the
// root directory load, repository detection, initial file load, and syntax theme validation.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{
		termcap.QueryCmd(),
		m.Explorer.Tree.LoadRootCmd(),
		m.detectRepoCmd(),
	}
	if m.themeWaiting {
		cmds = append(cmds, tea.Tick(termcap.InitialThemeWait, func(time.Time) tea.Msg {
			return termcap.ThemeWaitTimeoutMsg{}
		}))
	}
	if m.InitialFile != "" && m.initialLoadGen != 0 {
		cmds = append(cmds, m.loadFileCmdWithGen(m.InitialFile, m.initialLoadGen))
	}
	if m.Cfg.Editor.SyntaxTheme != "" {
		if _, _, fallback := highlight.ResolveStyle(m.Cfg.Editor.SyntaxTheme, m.Theme.IsLight); fallback {
			styleName := m.Cfg.Editor.SyntaxTheme
			msg := m.Cat.Tf(i18n.KeyToastSyntaxThemeWarn, styleName)
			cmds = append(cmds, func() tea.Msg {
				return ToastMsg{Message: msg, Kind: overlay.ToastWarning}
			})
		}
	}
	if len(m.StartupWarnings) > 0 {
		toastText := formatStartupWarningsToast(m.StartupWarnings)
		cmds = append(cmds, func() tea.Msg {
			return ToastMsg{Message: toastText, Kind: overlay.ToastWarning}
		})
	}
	return tea.Batch(cmds...)
}

func formatStartupWarningsToast(warnings []string) string {
	if len(warnings) == 0 {
		return ""
	}
	if len(warnings) == 1 {
		return warnings[0]
	}
	return warnings[0] + " (+" + strconv.Itoa(len(warnings)-1) + ")"
}

// CurrentRects returns the layout rectangles for the current terminal size and state.
func (m Model) CurrentRects() layout.Rects {
	return layout.Compute(m.Width, m.Height, m.LayoutState)
}

func (m Model) treeViewportHeight(r layout.Rects) int {
	return explorer.TreeViewportHeight(r.Sidebar.H, m.FilterInput.Active())
}

func (m Model) editorContentHeight(r layout.Rects) int {
	h := r.Content.H
	if m.EditorInput.Active() {
		h--
	}
	if h < 1 {
		return 1
	}
	return h
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	defer CapturePanic(m.Logger)

	next, cmd := m.update(msg)
	switch msg.(type) {
	case tea.MouseMotionMsg, tea.MouseWheelMsg:
		// Frequent, and they never change what the selected text says.
		return next, cmd
	}
	if nm, ok := next.(Model); ok {
		nm.reconcileSelection()
		return nm, cmd
	}
	return next, cmd
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(termcap.ThemeWaitTimeoutMsg); ok {
		m.themeWaiting = false
		return m, nil
	}

	if caps, handled := m.Caps.Update(msg); handled {
		prevLight := m.Theme.IsLight
		m.Caps = caps
		if m.Cfg.UI.Theme == "auto" {
			if caps.HasBackgroundColor {
				m.themeWaiting = false
				m.Theme = selectTheme(m.Cfg.UI.Theme, caps.HasDarkBackground, m.Cfg.UI.PaintBackground, m.PlainTheme)
			} else if caps.Finalized {
				m.themeWaiting = false
			}
			if m.Theme.IsLight != prevLight {
				// Re-highlight active document if polarity switched.
				if av := m.ActiveViewer(); av != nil && av.Kind == viewer.KindText {
					return m, m.scheduleHighlightForTab(m.Tabs.ActiveIdx)
				}
			}
		}
		if m.Logger != nil {
			m.Logger.Logf("termcap update: finalized=%v profile=%v truecolor=%v kbd=%v sgrMouse=%v allMotion=%v focus=%v sync=%v darkBg=%v osc8=%v osc52=%v ver=%q",
				caps.Finalized, caps.ColorProfile, caps.TrueColor(), caps.KeyboardDisambiguation,
				caps.SGRMouse, caps.AllMotionMouse, caps.FocusEvents, caps.SyncOutput,
				caps.HasDarkBackground, caps.SupportsOSC8(), caps.SupportsOSC52(), caps.TerminalVersion)
		}
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height
		r := m.CurrentRects()
		m.Tabs.EnsureActiveVisible(r.TabBar.W)
		return m, nil

	case overlay.ToastExpireMsg:
		m.Toast = m.Toast.Update(msg)
		return m, nil

	case ToastMsg:
		var cmd tea.Cmd
		m.Toast, cmd = m.Toast.Show(msg.Message, msg.Kind)
		return m, cmd

	case overlay.QuickOpenLoadedMsg:
		m.QuickOpen = m.QuickOpen.ApplyLoaded(msg)
		if msg.Err != nil && m.Logger != nil {
			m.Logger.Logf("quickopen load error: %v", msg.Err)
		}
		return m, nil

	case fstree.DirLoadedMsg:
		r := m.CurrentRects()
		m.Explorer, _ = m.Explorer.ApplyDirLoaded(msg, m.treeViewportHeight(r))
		var cmds []tea.Cmd
		if msg.Err != nil {
			if m.Logger != nil {
				m.Logger.Logf("dir load error (%s): %v", msg.Path, msg.Err)
			}
			var toastCmd tea.Cmd
			m.Toast, toastCmd = m.Toast.Show(m.Cat.Tf(i18n.KeyToastDirLoadFailed, msg.Err.Error()), overlay.ToastError)
			cmds = append(cmds, toastCmd)
		} else if m.Repo.Enabled() {
			if ignCmd := m.checkIgnoreDirCmd(msg.Path); ignCmd != nil {
				cmds = append(cmds, ignCmd)
			}
		}
		if m.revealTarget != "" {
			done, revCmd := m.Explorer.StepReveal(m.revealTarget, m.treeViewportHeight(r))
			if done {
				m.revealTarget = ""
			}
			if revCmd != nil {
				cmds = append(cmds, revCmd)
			}
		}
		return m, tea.Batch(cmds...)

	case RepoDetectedMsg:
		return m.handleRepoDetected(msg)

	case git.StatusMsg:
		return m.handleGitStatus(msg)

	case git.IgnoredMsg:
		return m.handleGitIgnored(msg)

	case git.DiffMsg:
		return m.handleGitDiff(msg)

	case git.OpDoneMsg:
		return m.handleGitOpDone(msg)

	case overlay.ConfirmResultMsg:
		return m.handleConfirmResult(msg)

	case watchBatchMsg:
		return m.handleWatchBatch(msg)

	case watch.ChangedMsg:
		return m.handleWatchChanged(msg)

	case tea.FocusMsg:
		return m.handleFocusMsg()

	case FileStatMsg:
		return m.handleFileStat(msg)

	case GitSpinnerTickMsg:
		if !m.isGitBusy() {
			m.spinnerActive = false
			return m, nil
		}
		m.spinnerFrame++
		return m, tea.Tick(spinnerTickInterval, func(time.Time) tea.Msg {
			return GitSpinnerTickMsg{}
		})

	case SCMPreviewTickMsg:
		if msg.Seq != m.scmPreviewSeq {
			return m, nil
		}
		return m, m.openDiffForSCMItem(msg.Item, false)

	case PreviewTickMsg:
		if msg.Seq != m.previewSeq {
			return m, nil
		}
		return m, m.openPreviewFile(msg.Path)

	case viewer.FileLoadedMsg:
		tabIdx, applied := m.Tabs.ApplyFileLoaded(msg)
		if !applied {
			return m, nil
		}
		if tabIdx >= 0 && tabIdx < len(m.Tabs.Tabs) {
			t := &m.Tabs.Tabs[tabIdx]
			t.Viewer.SetConflict(t.GitStatus == git.StatusConflict)
		}
		if msg.Kind == viewer.KindError && msg.Err != nil {
			if m.Logger != nil {
				m.Logger.Logf("file load error (%s): %v", msg.Path, msg.Err)
			}
			var toastCmd tea.Cmd
			m.Toast, toastCmd = m.Toast.Show(m.Cat.Tf(i18n.KeyToastFileLoadFailed, msg.Err.Error()), overlay.ToastError)
			return m, toastCmd
		}
		if msg.Kind == viewer.KindText {
			return m, m.scheduleHighlightForTab(tabIdx)
		}
		return m, nil

	case highlight.DoneMsg:
		if m.HighlightCache != nil {
			m.HighlightCache.Put(msg.Key, highlight.Result{
				Language: msg.Language,
				Lines:    msg.Lines,
			})
		}
		m.Tabs.ApplyHighlight(msg)
		if msg.StyleFallback && !m.syntaxWarned && msg.RequestedStyle != "" {
			m.syntaxWarned = true
			var toastCmd tea.Cmd
			m.Toast, toastCmd = m.Toast.Show(m.Cat.Tf(i18n.KeyToastSyntaxThemeWarn, msg.RequestedStyle), overlay.ToastWarning)
			return m, toastCmd
		}
		return m, nil

	case TerminalEditorDoneMsg:
		var cmds []tea.Cmd
		if msg.Err != nil {
			var toastCmd tea.Cmd
			m.Toast, toastCmd = m.Toast.Show(m.Cat.Tf(i18n.KeyToastOpenFailed, msg.Err.Error()), overlay.ToastError)
			cmds = append(cmds, toastCmd)
		}
		if msg.Path != "" {
			if cmd := m.reloadFileIfOpen(msg.Path); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		return m, tea.Batch(cmds...)

	case tea.KeyPressMsg:
		return m.handleKeyPress(msg)

	case tea.MouseClickMsg:
		if !m.Cfg.UI.Mouse {
			return m, nil
		}
		return m.handleMouseClick(msg)

	case tea.MouseMotionMsg:
		if !m.Cfg.UI.Mouse {
			return m, nil
		}
		return m.handleMouseMotion(msg)

	case tea.MouseReleaseMsg:
		if !m.Cfg.UI.Mouse {
			return m, nil
		}
		m.draggingBorder = false
		if !m.sel.pressed || (msg.Button != tea.MouseLeft && msg.Button != tea.MouseNone) {
			return m, nil
		}
		press := m.sel
		wasDrag, cmd := m.endPress(msg.X, msg.Y)
		if !wasDrag && press.area == areaSidebar {
			return m.clickSidebar(press.pressX, press.pressY)
		}
		return m, cmd

	case tea.MouseWheelMsg:
		if !m.Cfg.UI.Mouse {
			return m, nil
		}
		return m.handleMouseWheel(msg)
	}

	return m, nil
}

func (m *Model) scheduleHighlightForTab(tabIdx int) tea.Cmd {
	if tabIdx < 0 || tabIdx >= len(m.Tabs.Tabs) {
		return nil
	}
	v := &m.Tabs.Tabs[tabIdx].Viewer
	if v.Kind != viewer.KindText {
		return nil
	}
	// Skip highlighting if file exceeds highlight_max_size_mb.
	if highlight.ExceedsMaxSize(v.Size, m.Cfg.Editor.HighlightMaxSizeMB) {
		v.Highlighted = nil
		v.HighlightKey = highlight.Key{}
		v.Language = highlight.DetectLanguage(v.Path, "")
		return nil
	}

	_, styleName, fallback := highlight.ResolveStyle(m.Cfg.Editor.SyntaxTheme, m.Theme.IsLight)
	hk := highlight.NewKey(v.Path, v.Size, v.ModTime, styleName)

	var cmds []tea.Cmd
	if fallback && !m.syntaxWarned && m.Cfg.Editor.SyntaxTheme != "" {
		m.syntaxWarned = true
		var toastCmd tea.Cmd
		m.Toast, toastCmd = m.Toast.Show(m.Cat.Tf(i18n.KeyToastSyntaxThemeWarn, m.Cfg.Editor.SyntaxTheme), overlay.ToastWarning)
		cmds = append(cmds, toastCmd)
	}

	if m.HighlightCache != nil {
		if cached, ok := m.HighlightCache.Get(hk); ok {
			v.SetHighlight(hk, cached)
			return tea.Batch(cmds...)
		}
	}

	v.SetHighlightKey(hk)
	cmds = append(cmds, highlight.Cmd(hk, v.Path, v.Lines, m.Cfg.Editor.SyntaxTheme, m.Theme.IsLight))
	return tea.Batch(cmds...)
}

func (m Model) handleKeyPress(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Ctrl+C always quits, even while an overlay/input bar is focused.
	if key.Matches(msg, m.Keys.Global.ForceQuit) {
		return m, tea.Quit
	}

	// Terminals that do not handle Cmd+C themselves pass it on.
	if m.sel.active && !m.sel.pressed && msg.String() == "super+c" {
		return m, m.copySelection()
	}

	r := m.CurrentRects()

	// 1. Overlay / modal / input bar takes priority over global and component keys.
	if m.Focus == FocusOverlay {
		if m.Confirm.Active() {
			if canon, ok := m.matchDialogKey(msg); ok {
				var res *overlay.ConfirmResultMsg
				m.Confirm, res = m.Confirm.HandleKeyString(canon)
				if res != nil {
					m.Focus = m.prevFocus
					return m.handleConfirmResult(*res)
				}
			}
			return m, nil
		}
		if m.ErrorModal.Active() {
			var closed bool
			m.ErrorModal, closed = m.ErrorModal.HandleKey(msg, m.Height)
			if closed {
				m.Focus = m.prevFocus
			}
			return m, nil
		}
		if m.QuickOpen.Active() {
			return m.handleQuickOpenKey(msg, r)
		}
		if m.Help.Active() {
			var closed bool
			m.Help, closed = m.Help.HandleKey(msg, m.Height)
			if closed {
				m.Focus = m.prevFocus
			}
			return m, nil
		}
		if m.FilterInput.Active() {
			var cmd tea.Cmd
			var act overlay.InputAction
			m.FilterInput, cmd, act = m.FilterInput.Update(msg)
			switch act {
			case overlay.InputChanged:
				m.Explorer = m.Explorer.SetFilter(m.FilterInput.Value(), m.treeViewportHeight(r))
			case overlay.InputCancelled:
				m.Explorer = m.Explorer.SetFilter("", m.treeViewportHeight(r))
				m.Focus = FocusSidebar
			case overlay.InputSubmitted:
				m.Focus = FocusSidebar
			}
			return m, cmd
		}
		if m.EditorInput.Active() {
			return m.handleEditorInput(msg, r)
		}
	}

	if m.sel.active && msg.String() == "esc" {
		m.sel = textSelection{}
		return m, nil
	}

	// 2. Global keys.
	switch {
	case key.Matches(msg, m.Keys.Global.Quit):
		return m, tea.Quit

	case key.Matches(msg, m.Keys.Global.Help):
		m.prevFocus = m.Focus
		sections := m.Keys.HelpSections(m.Focus, m.ActivityBar.Active, m.Cat)
		if m.Focus == FocusEditor && m.ActiveDiff() != nil {
			diffSec := overlay.HelpSection{Title: m.Cat.T(i18n.KeyHelpScopeDiff), Bindings: m.Keys.Diff.All()}
			sections = append([]overlay.HelpSection{diffSec}, sections...)
		}
		m.Help = m.Help.Open(m.Cat.T(i18n.KeyHelpTitle), m.Cat.T(i18n.KeyHelpCloseHint), sections)
		m.Focus = FocusOverlay
		return m, nil

	case key.Matches(msg, m.Keys.Global.FocusExplorer):
		m.ActivityBar.Active = activitybar.ViewExplorer
		if r.DrawerMode {
			m.LayoutState.DrawerOpen = true
		} else {
			m.LayoutState.SidebarVisible = true
			m.ActivityBar.SidebarVisible = true
		}
		m.Focus = FocusSidebar
		return m, nil

	case key.Matches(msg, m.Keys.Global.FocusSCM):
		m.ActivityBar.Active = activitybar.ViewSCM
		if r.DrawerMode {
			m.LayoutState.DrawerOpen = true
		} else {
			m.LayoutState.SidebarVisible = true
			m.ActivityBar.SidebarVisible = true
		}
		m.Focus = FocusSidebar
		return m, nil

	case key.Matches(msg, m.Keys.Global.ToggleSidebar):
		if r.DrawerMode {
			m.LayoutState.DrawerOpen = !m.LayoutState.DrawerOpen
			if m.LayoutState.DrawerOpen {
				m.Focus = FocusSidebar
			} else {
				m.Focus = FocusEditor
			}
			return m, nil
		}
		m.LayoutState.SidebarVisible = !m.LayoutState.SidebarVisible
		m.ActivityBar.SidebarVisible = m.LayoutState.SidebarVisible
		if !m.LayoutState.SidebarVisible && m.Focus == FocusSidebar {
			m.Focus = FocusEditor
		}
		return m, nil

	case key.Matches(msg, m.Keys.Global.SwitchFocus):
		if r.DrawerMode {
			if m.LayoutState.DrawerOpen {
				m.Focus = FocusSidebar
			} else {
				m.Focus = FocusEditor
			}
			return m, nil
		}
		if !m.LayoutState.SidebarVisible {
			m.Focus = FocusEditor
			return m, nil
		}
		if m.Focus == FocusSidebar {
			m.Focus = FocusEditor
		} else {
			m.Focus = FocusSidebar
		}
		return m, nil

	case key.Matches(msg, m.Keys.Global.SidebarNarrower):
		m.adjustSidebarWidth(-1, r)
		return m, nil

	case key.Matches(msg, m.Keys.Global.SidebarWider):
		m.adjustSidebarWidth(+1, r)
		return m, nil

	case key.Matches(msg, m.Keys.Global.QuickOpen):
		return m.openQuickOpen()

	case key.Matches(msg, m.Keys.Global.Reload):
		return m, m.reloadAll()
	}

	// 3. Focused component keys.
	switch m.Focus {
	case FocusSidebar:
		return m.handleSidebarKey(msg, r)
	case FocusEditor:
		return m.handleEditorKey(msg, r)
	}

	return m, nil
}

func (m Model) openQuickOpen() (tea.Model, tea.Cmd) {
	m.prevFocus = m.Focus
	var gen uint64
	var focusCmd tea.Cmd
	m.QuickOpen, gen, focusCmd = m.QuickOpen.Open()
	m.Focus = FocusOverlay
	loadCmd := overlay.LoadQuickOpenCmd(overlay.QuickOpenLoadOptions{
		Gen:        gen,
		RootDir:    m.RootDir,
		RepoRoot:   m.Repo.RepoRoot,
		GitEnabled: m.Repo.Enabled(),
		Runner:     m.GitRunner,
		Exclude:    m.Cfg.Explorer.Exclude,
	})
	return m, tea.Batch(focusCmd, loadCmd)
}

func (m Model) handleQuickOpenKey(msg tea.KeyPressMsg, r layout.Rects) (tea.Model, tea.Cmd) {
	g := m.QuickOpen.Geometry(r.Editor, m.Width, m.Height)
	switch {
	case key.Matches(msg, m.Keys.QuickOpen.Close):
		m.QuickOpen = m.QuickOpen.Close()
		m.Focus = m.prevFocus
		return m, nil
	case key.Matches(msg, m.Keys.QuickOpen.Up):
		m.QuickOpen = m.QuickOpen.MoveUp(g.ListRows)
		return m, nil
	case key.Matches(msg, m.Keys.QuickOpen.Down):
		m.QuickOpen = m.QuickOpen.MoveDown(g.ListRows)
		return m, nil
	case key.Matches(msg, m.Keys.QuickOpen.Open):
		cand, ok := m.QuickOpen.Selected()
		if !ok {
			return m, nil
		}
		m.QuickOpen = m.QuickOpen.Close()
		m.Focus = FocusEditor
		if r.DrawerMode {
			m.LayoutState.DrawerOpen = false
		}
		openCmd := m.openPinnedFile(cand.AbsPath)
		revealCmd := m.triggerAutoReveal(m.CurrentRects())
		return m, tea.Batch(openCmd, revealCmd)
	}
	var cmd tea.Cmd
	m.QuickOpen, cmd = m.QuickOpen.UpdateInput(msg)
	return m, cmd
}

func (m Model) handleEditorInput(msg tea.KeyPressMsg, r layout.Rects) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var act overlay.InputAction
	m.EditorInput, cmd, act = m.EditorInput.Update(msg)
	contentH := m.editorContentHeight(r)

	switch m.EditorInputMod {
	case EditorInputSearch:
		switch act {
		case overlay.InputChanged:
			if av := m.ActiveViewer(); av != nil {
				*av = av.SetSearch(m.EditorInput.Value(), r.Content.W, contentH)
			} else if ad := m.ActiveDiff(); ad != nil {
				*ad = ad.SetSearch(m.EditorInput.Value(), contentH)
			}
		case overlay.InputSubmitted:
			if av := m.ActiveViewer(); av != nil && m.EditorInput.Value() != av.SearchQuery {
				*av = av.SetSearch(m.EditorInput.Value(), r.Content.W, contentH)
			} else if ad := m.ActiveDiff(); ad != nil && m.EditorInput.Value() != ad.SearchQuery {
				*ad = ad.SetSearch(m.EditorInput.Value(), contentH)
			}
			m.EditorInput = m.EditorInput.Close()
			m.EditorInputMod = EditorInputNone
			m.Focus = FocusEditor
		case overlay.InputCancelled:
			if av := m.ActiveViewer(); av != nil {
				*av = av.ClearSearch()
			} else if ad := m.ActiveDiff(); ad != nil {
				*ad = ad.ClearSearch()
			}
			m.EditorInputMod = EditorInputNone
			m.Focus = FocusEditor
		}

	case EditorInputGotoLine:
		switch act {
		case overlay.InputSubmitted:
			raw := strings.TrimSpace(m.EditorInput.Value())
			if n, err := strconv.Atoi(raw); err == nil && n > 0 {
				if av := m.ActiveViewer(); av != nil {
					*av = av.GotoLine(n, r.Content.W, contentH)
				} else if ad := m.ActiveDiff(); ad != nil {
					*ad = ad.GotoNewLine(n, contentH)
				}
			}
			m.EditorInput = m.EditorInput.Close()
			m.EditorInputMod = EditorInputNone
			m.Focus = FocusEditor
		case overlay.InputCancelled:
			m.EditorInputMod = EditorInputNone
			m.Focus = FocusEditor
		}
	}
	return m, cmd
}

func (m Model) handleSidebarKey(msg tea.KeyPressMsg, r layout.Rects) (tea.Model, tea.Cmd) {
	if m.ActivityBar.Active == activitybar.ViewSCM {
		switch {
		case key.Matches(msg, m.Keys.SCMNav.CopyRelPath):
			return m, m.copySelectedSCMPath(false)
		case key.Matches(msg, m.Keys.SCMNav.CopyAbsPath):
			return m, m.copySelectedSCMPath(true)
		case key.Matches(msg, m.Keys.SCMNav.OpenDefault):
			return m, m.openExternalFromSCM(false)
		case key.Matches(msg, m.Keys.SCMNav.OpenAlternate):
			return m, m.openExternalFromSCM(true)
		}
		if canon, ok := m.matchSCMKey(msg); ok {
			var act scm.Action
			m.SCM, act = m.SCM.HandleKey(canon, scm.ViewportHeight(r.Sidebar.H))
			return m, m.applySCMAction(act, r)
		}
		return m, nil
	}

	if msg.String() == "esc" && m.Explorer.Tree.Filter != "" {
		m.FilterInput = m.FilterInput.Close()
		m.Explorer = m.Explorer.SetFilter("", m.treeViewportHeight(r))
		return m, nil
	}

	switch {
	case key.Matches(msg, m.Keys.ExplorerNav.CopyRelPath):
		return m, m.copySelectedExplorerPath(false)
	case key.Matches(msg, m.Keys.ExplorerNav.CopyAbsPath):
		return m, m.copySelectedExplorerPath(true)
	case key.Matches(msg, m.Keys.ExplorerNav.OpenDefault):
		return m, m.openExternalFromSidebar(false)
	case key.Matches(msg, m.Keys.ExplorerNav.OpenAlternate):
		return m, m.openExternalFromSidebar(true)
	}

	if canon, ok := m.matchExplorerKey(msg); ok {
		var cmd tea.Cmd
		var act explorer.Action
		m.Explorer, cmd, act = m.Explorer.HandleKey(canon, m.treeViewportHeight(r))
		actCmd := m.applyExplorerAction(act, r)
		return m, tea.Batch(cmd, actCmd)
	}
	return m, nil
}

func (m Model) handleEditorKey(msg tea.KeyPressMsg, r layout.Rects) (tea.Model, tea.Cmd) {
	contentH := m.editorContentHeight(r)

	switch {
	case key.Matches(msg, m.Keys.Viewer.NextTab):
		if m.Tabs.Next() {
			m.Tabs.EnsureActiveVisible(r.TabBar.W)
			return m, m.triggerAutoReveal(r)
		}
		return m, nil

	case key.Matches(msg, m.Keys.Viewer.PrevTab):
		if m.Tabs.Prev() {
			m.Tabs.EnsureActiveVisible(r.TabBar.W)
			return m, m.triggerAutoReveal(r)
		}
		return m, nil

	case key.Matches(msg, m.Keys.Viewer.CloseTab):
		if m.Tabs.CloseActive() {
			m.Tabs.EnsureActiveVisible(r.TabBar.W)
			return m, m.triggerAutoReveal(r)
		}
		return m, nil

	case key.Matches(msg, m.Keys.Viewer.PinTab):
		m.Tabs.PinActive()
		return m, nil

	case key.Matches(msg, m.Keys.Viewer.Search):
		if av := m.ActiveViewer(); av != nil && av.Kind == viewer.KindText {
			var cmd tea.Cmd
			m.EditorInput, cmd = m.EditorInput.Open("/", m.Cat.T(i18n.KeyViewerSearch), av.SearchQuery)
			m.EditorInputMod = EditorInputSearch
			m.prevFocus = FocusEditor
			m.Focus = FocusOverlay
			return m, cmd
		}
		if ad := m.ActiveDiff(); ad != nil && len(ad.Rows) > 0 {
			var cmd tea.Cmd
			m.EditorInput, cmd = m.EditorInput.Open("/", m.Cat.T(i18n.KeyViewerSearch), ad.SearchQuery)
			m.EditorInputMod = EditorInputSearch
			m.prevFocus = FocusEditor
			m.Focus = FocusOverlay
			return m, cmd
		}
		return m, nil

	case key.Matches(msg, m.Keys.Viewer.GotoLine):
		if av := m.ActiveViewer(); av != nil && av.Kind == viewer.KindText {
			var cmd tea.Cmd
			m.EditorInput, cmd = m.EditorInput.Open(":", m.Cat.T(i18n.KeyViewerLineJump), "")
			m.EditorInputMod = EditorInputGotoLine
			m.prevFocus = FocusEditor
			m.Focus = FocusOverlay
			return m, cmd
		}
		if ad := m.ActiveDiff(); ad != nil && len(ad.Rows) > 0 {
			var cmd tea.Cmd
			m.EditorInput, cmd = m.EditorInput.Open(":", m.Cat.T(i18n.KeyViewerLineJump), "")
			m.EditorInputMod = EditorInputGotoLine
			m.prevFocus = FocusEditor
			m.Focus = FocusOverlay
			return m, cmd
		}
		return m, nil

	case key.Matches(msg, m.Keys.Viewer.OpenDefault):
		return m, m.openExternalFromEditor(false)

	case key.Matches(msg, m.Keys.Viewer.OpenAlternate):
		return m, m.openExternalFromEditor(true)

	case key.Matches(msg, m.Keys.Viewer.CopyRelPath):
		return m, m.copyActiveEditorPath()
	}

	if av := m.ActiveViewer(); av != nil {
		if av.IsConflict && key.Matches(msg, m.Keys.Diff.Stage) {
			return m, m.requestStageConflictFile(av.Path)
		}
		if canon, ok := m.matchEditorNavKey(msg); ok {
			*av = av.HandleKeyWithWidth(canon, r.Content.W, contentH)
		}
	} else if ad := m.ActiveDiff(); ad != nil {
		switch {
		case key.Matches(msg, m.Keys.Diff.ToggleLayout):
			*ad = ad.ToggleLayout(r.Content.W, contentH)
			return m, nil
		case key.Matches(msg, m.Keys.Diff.ToggleFullFile):
			*ad = ad.ToggleFullFile()
			gen := m.Tabs.NextGen()
			ad.Gen = gen
			ad.StatusSeq = m.StatusSeq
			return m, m.fetchDiffCmd(ad.Spec, gen, m.StatusSeq)
		case key.Matches(msg, m.Keys.Diff.ToggleWhitespace):
			*ad = ad.ToggleIgnoreWhitespace()
			gen := m.Tabs.NextGen()
			ad.Gen = gen
			ad.StatusSeq = m.StatusSeq
			return m, m.fetchDiffCmd(ad.Spec, gen, m.StatusSeq)
		case key.Matches(msg, m.Keys.Diff.Stage):
			return m, m.enqueueStagePaths([]string{ad.Spec.Path})
		case key.Matches(msg, m.Keys.Diff.Unstage):
			paths := []string{ad.Spec.Path}
			if ad.Spec.OldPath != "" && ad.Spec.OldPath != ad.Spec.Path {
				paths = append(paths, ad.Spec.OldPath)
			}
			return m, m.enqueueUnstagePaths(paths)
		}
		if canon, ok := m.matchEditorNavKey(msg); ok {
			*ad = ad.HandleKeyWithWidth(canon, r.Content.W, contentH)
		}
	}
	return m, nil
}

func (m Model) matchDialogKey(msg tea.KeyPressMsg) (string, bool) {
	switch {
	case key.Matches(msg, m.Keys.Dialog.Confirm):
		return "y", true
	case key.Matches(msg, m.Keys.Dialog.Cancel):
		return "n", true
	case key.Matches(msg, m.Keys.Dialog.SelectConfirm):
		return "left", true
	case key.Matches(msg, m.Keys.Dialog.SelectCancel):
		return "right", true
	case key.Matches(msg, m.Keys.Dialog.ToggleButton):
		return "tab", true
	case key.Matches(msg, m.Keys.Dialog.Submit):
		return "enter", true
	default:
		return "", false
	}
}

func (m Model) matchExplorerKey(msg tea.KeyPressMsg) (string, bool) {
	switch {
	case key.Matches(msg, m.Keys.ExplorerNav.Down):
		return "j", true
	case key.Matches(msg, m.Keys.ExplorerNav.Up):
		return "k", true
	case key.Matches(msg, m.Keys.ExplorerNav.Top):
		return "g", true
	case key.Matches(msg, m.Keys.ExplorerNav.Bottom):
		return "G", true
	case key.Matches(msg, m.Keys.ExplorerNav.HalfPageDown):
		return "ctrl+d", true
	case key.Matches(msg, m.Keys.ExplorerNav.HalfPageUp):
		return "ctrl+u", true
	case key.Matches(msg, m.Keys.ExplorerNav.PageDown):
		return "pgdown", true
	case key.Matches(msg, m.Keys.ExplorerNav.PageUp):
		return "pgup", true
	case key.Matches(msg, m.Keys.Explorer.Expand):
		return "l", true
	case key.Matches(msg, m.Keys.Explorer.Collapse):
		return "h", true
	case key.Matches(msg, m.Keys.Explorer.Open):
		return "enter", true
	case key.Matches(msg, m.Keys.Explorer.Preview):
		return "space", true
	case key.Matches(msg, m.Keys.Explorer.Filter):
		return "/", true
	case key.Matches(msg, m.Keys.Explorer.ToggleHidden):
		return ".", true
	case key.Matches(msg, m.Keys.Explorer.ToggleIgnored):
		return "I", true
	case key.Matches(msg, m.Keys.Explorer.CollapseAll):
		return "C", true
	default:
		return "", false
	}
}

func (m Model) matchSCMKey(msg tea.KeyPressMsg) (string, bool) {
	switch {
	case key.Matches(msg, m.Keys.SCMNav.Down):
		return "j", true
	case key.Matches(msg, m.Keys.SCMNav.Up):
		return "k", true
	case key.Matches(msg, m.Keys.SCMNav.Top):
		return "g", true
	case key.Matches(msg, m.Keys.SCMNav.Bottom):
		return "G", true
	case key.Matches(msg, m.Keys.SCMNav.HalfPageDown):
		return "ctrl+d", true
	case key.Matches(msg, m.Keys.SCMNav.HalfPageUp):
		return "ctrl+u", true
	case key.Matches(msg, m.Keys.SCMNav.PageDown):
		return "pgdown", true
	case key.Matches(msg, m.Keys.SCMNav.PageUp):
		return "pgup", true
	case key.Matches(msg, m.Keys.SCM.OpenDiff):
		return "enter", true
	case key.Matches(msg, m.Keys.SCM.PreviewDiff):
		return "space", true
	case key.Matches(msg, m.Keys.SCM.OpenFile):
		return "o", true
	case key.Matches(msg, m.Keys.SCM.Stage):
		return "s", true
	case key.Matches(msg, m.Keys.SCM.Unstage):
		return "u", true
	case key.Matches(msg, m.Keys.SCM.StageAll):
		return "S", true
	case key.Matches(msg, m.Keys.SCM.UnstageAll):
		return "U", true
	case key.Matches(msg, m.Keys.SCM.Discard):
		return "d", true
	case key.Matches(msg, m.Keys.SCM.DiscardAll):
		return "D", true
	case key.Matches(msg, m.Keys.SCM.ToggleView):
		return "t", true
	case key.Matches(msg, m.Keys.SCM.Collapse):
		return "h", true
	case key.Matches(msg, m.Keys.SCM.Expand):
		return "l", true
	default:
		return "", false
	}
}

func (m Model) matchEditorNavKey(msg tea.KeyPressMsg) (string, bool) {
	switch {
	case key.Matches(msg, m.Keys.Viewer.Down):
		return "j", true
	case key.Matches(msg, m.Keys.Viewer.Up):
		return "k", true
	case key.Matches(msg, m.Keys.Viewer.HalfPageDown):
		return "ctrl+d", true
	case key.Matches(msg, m.Keys.Viewer.HalfPageUp):
		return "ctrl+u", true
	case key.Matches(msg, m.Keys.Viewer.PageDown):
		return "pgdown", true
	case key.Matches(msg, m.Keys.Viewer.PageUp):
		return "pgup", true
	case key.Matches(msg, m.Keys.Viewer.Top):
		return "g", true
	case key.Matches(msg, m.Keys.Viewer.Bottom):
		return "G", true
	case key.Matches(msg, m.Keys.Viewer.ScrollRight):
		return "l", true
	case key.Matches(msg, m.Keys.Viewer.ScrollLeft):
		return "h", true
	case key.Matches(msg, m.Keys.Viewer.NextMatch):
		return "n", true
	case key.Matches(msg, m.Keys.Viewer.PrevMatch):
		return "N", true
	case key.Matches(msg, m.Keys.Viewer.ToggleWrap):
		return "w", true
	case key.Matches(msg, m.Keys.Diff.NextHunk):
		return "]", true
	case key.Matches(msg, m.Keys.Diff.PrevHunk):
		return "[", true
	default:
		return "", false
	}
}

func (m *Model) triggerAutoReveal(r layout.Rects) tea.Cmd {
	if !m.Cfg.Explorer.AutoReveal {
		return nil
	}
	tab := m.Tabs.Active()
	if tab == nil || tab.Path == "" {
		m.revealTarget = ""
		return nil
	}
	m.revealGen++
	m.revealTarget = tab.Path
	done, cmd := m.Explorer.StepReveal(tab.Path, m.treeViewportHeight(r))
	if done {
		m.revealTarget = ""
	}
	return cmd
}

func (m *Model) openPreviewFile(absPath string) tea.Cmd {
	r := m.CurrentRects()
	rel := m.breadcrumbRelPath(absPath)
	idx, needLoad, gen := m.Tabs.OpenPreview(absPath, rel, func() viewer.Model {
		return newViewerForConfig(m.Cfg, m.Cat)
	})
	m.Tabs.EnsureActiveVisible(r.TabBar.W)
	if idx >= 0 && idx < len(m.Tabs.Tabs) {
		m.Tabs.Tabs[idx].GitStatus = m.lookupTabGitStatus(absPath)
		m.Tabs.Tabs[idx].Viewer.SetConflict(m.Tabs.Tabs[idx].GitStatus == git.StatusConflict)
	}
	if !needLoad {
		return nil
	}
	return m.loadFileCmdWithGen(absPath, gen)
}

func (m *Model) openPinnedFile(absPath string) tea.Cmd {
	r := m.CurrentRects()
	rel := m.breadcrumbRelPath(absPath)
	idx, needLoad, gen := m.Tabs.OpenPinned(absPath, rel, func() viewer.Model {
		return newViewerForConfig(m.Cfg, m.Cat)
	})
	m.Tabs.EnsureActiveVisible(r.TabBar.W)
	if idx >= 0 && idx < len(m.Tabs.Tabs) {
		m.Tabs.Tabs[idx].GitStatus = m.lookupTabGitStatus(absPath)
		m.Tabs.Tabs[idx].Viewer.SetConflict(m.Tabs.Tabs[idx].GitStatus == git.StatusConflict)
	}
	if !needLoad {
		return nil
	}
	return m.loadFileCmdWithGen(absPath, gen)
}

func (m *Model) reloadFileIfOpen(absPath string) tea.Cmd {
	idx := m.Tabs.FindFile(absPath)
	if idx < 0 {
		return nil
	}
	gen := m.Tabs.NextGen()
	m.Tabs.Tabs[idx].Viewer.Gen = gen
	return m.loadFileCmdWithGen(absPath, gen)
}

func (m *Model) openExternalFromSidebar(alternate bool) tea.Cmd {
	row, ok := m.Explorer.SelectedRow()
	if !ok || row.Kind != fstree.RowNode || row.Node == nil || row.Node.IsDir {
		return nil
	}
	return m.launchExternalEditor(row.Node.Path, 1, alternate)
}

func (m *Model) openExternalFromEditor(alternate bool) tea.Cmd {
	tab := m.Tabs.Active()
	if tab == nil || tab.Path == "" {
		return nil
	}
	line := 1
	if tab.Kind == tabs.TabDiff {
		line = tab.Diff.ExternalEditorLine()
	} else if tab.Viewer.Kind == viewer.KindText {
		line = tab.Viewer.CursorLine + 1
	}
	return m.launchExternalEditor(tab.Path, line, alternate)
}

func (m *Model) launchExternalEditor(absPath string, line int, alternate bool) tea.Cmd {
	useGUI := m.Cfg.Open.Default != "terminal"
	if alternate {
		useGUI = !useGUI
	}
	vars := opener.Vars{
		Path: absPath,
		Line: line,
		Col:  1,
		Root: m.RootDir,
	}

	if useGUI {
		err := opener.LaunchGUI(m.Cfg.Open.GUI, vars, m.OpenerDeps)
		if err != nil {
			return m.showOpenErrorToast(err)
		}
		return nil
	}

	cmd, err := opener.PrepareTerminalCmd(m.Cfg.Open.Terminal, vars, m.OpenerDeps)
	if err != nil {
		return m.showOpenErrorToast(err)
	}
	target := absPath
	return m.ExecProcess(cmd, func(runErr error) tea.Msg {
		return TerminalEditorDoneMsg{Path: target, Err: runErr}
	})
}

func (m *Model) showOpenErrorToast(err error) tea.Cmd {
	var nf *opener.CommandNotFoundError
	var text string
	if errors.As(err, &nf) {
		if nf.IsCode() {
			text = m.Cat.T(i18n.KeyToastCodeNotFound)
		} else {
			text = m.Cat.Tf(i18n.KeyToastCmdNotFound, nf.Command)
		}
	} else {
		text = m.Cat.Tf(i18n.KeyToastOpenFailed, err.Error())
	}
	var toastCmd tea.Cmd
	m.Toast, toastCmd = m.Toast.Show(text, overlay.ToastError)
	return toastCmd
}

func (m *Model) copySelectedExplorerPath(absolute bool) tea.Cmd {
	row, ok := m.Explorer.SelectedRow()
	if !ok || row.Kind != fstree.RowNode || row.Node == nil {
		return nil
	}
	text := row.Node.Path
	if !absolute {
		text = filepath.ToSlash(relToRoot(m.RootDir, row.Node.Path))
	}
	return m.copyText(text)
}

func (m *Model) copyActiveEditorPath() tea.Cmd {
	tab := m.Tabs.Active()
	if tab == nil || tab.Path == "" {
		return nil
	}
	text := filepath.ToSlash(m.breadcrumbRelPath(tab.Path))
	return m.copyText(text)
}

func (m *Model) copyText(text string) tea.Cmd {
	return m.copyTextWithNotice(text, m.Cat.Tf(i18n.KeyToastCopied, text))
}

// copyTextWithNotice copies text and shows notice once that has succeeded.
func (m *Model) copyTextWithNotice(text, notice string) tea.Cmd {
	clipCmd, err := opener.CopyToClipboard(text, m.Caps.SupportsOSC52(), m.ClipboardDeps)
	if err != nil {
		var toastCmd tea.Cmd
		m.Toast, toastCmd = m.Toast.Show(m.Cat.Tf(i18n.KeyToastCopyFailed, err.Error()), overlay.ToastError)
		return toastCmd
	}
	var toastCmd tea.Cmd
	m.Toast, toastCmd = m.Toast.Show(notice, overlay.ToastSuccess)
	return tea.Batch(clipCmd, toastCmd)
}

func (m *Model) adjustSidebarWidth(delta int, r layout.Rects) {
	cur := m.LayoutState.SidebarWidth
	if cur <= 0 {
		if r.Sidebar.W > 0 {
			cur = r.Sidebar.W
		} else {
			cur = layout.ClampSidebarWidth(m.Width, 0)
		}
	}
	next := cur + delta
	if next < layout.SidebarMinWidth {
		next = layout.SidebarMinWidth
	}
	if next > layout.SidebarMaxWidth {
		next = layout.SidebarMaxWidth
	}
	m.LayoutState.SidebarWidth = next
}

func (m *Model) reloadAll() tea.Cmd {
	if m.EditorConfig != nil {
		m.EditorConfig.Clear()
	}
	cmds := []tea.Cmd{m.Explorer.Tree.ReloadExpandedCmd()}
	if m.Repo.Enabled() {
		if stCmd := m.requestGitStatusCmd(); stCmd != nil {
			cmds = append(cmds, stCmd)
		}
	}
	if tab := m.Tabs.Active(); tab != nil && tab.Path != "" {
		gen := m.Tabs.NextGen()
		if tab.Kind == tabs.TabDiff {
			tab.Diff.Gen = gen
			tab.Diff.StatusSeq = m.StatusSeq
			cmds = append(cmds, m.fetchDiffCmd(tab.Diff.Spec, gen, m.StatusSeq))
		} else {
			tab.Viewer.Gen = gen
			cmds = append(cmds, m.loadFileCmdWithGen(tab.Path, gen))
		}
	}
	return tea.Batch(cmds...)
}

func (m *Model) applyExplorerAction(act explorer.Action, r layout.Rects) tea.Cmd {
	switch act.Kind {
	case explorer.ActionPreviewDebounce:
		m.previewSeq++
		seq := m.previewSeq
		path := act.Path
		return tea.Tick(previewDebounce, func(time.Time) tea.Msg {
			return PreviewTickMsg{Seq: seq, Path: path}
		})

	case explorer.ActionPreviewNow:
		// Cancel any pending debounce and load immediately as a preview tab while keeping sidebar focus.
		m.previewSeq++
		return m.openPreviewFile(act.Path)

	case explorer.ActionOpenFile:
		m.previewSeq++
		m.Focus = FocusEditor
		if r.DrawerMode {
			m.LayoutState.DrawerOpen = false
		}
		return m.openPinnedFile(act.Path)

	case explorer.ActionStartFilter:
		var cmd tea.Cmd
		m.FilterInput, cmd = m.FilterInput.Open("/", m.Cat.T(i18n.KeyExplorerFilter), m.Explorer.Tree.Filter)
		m.prevFocus = FocusSidebar
		m.Focus = FocusOverlay
		return cmd

	case explorer.ActionReload:
		return m.reloadAll()
	}
	return nil
}

func (m Model) loadFileCmdWithGen(absPath string, gen uint64) tea.Cmd {
	rel := m.breadcrumbRelPath(absPath)
	ec := m.EditorConfig
	defaultTabSize := m.Cfg.Editor.TabSize
	return viewer.LoadFileWithTabSizeCmd(absPath, rel, m.Cfg.Editor.MaxFileSizeMB, gen, func(p string) int {
		if ec == nil {
			return defaultTabSize
		}
		return ec.TabSize(p, defaultTabSize)
	})
}

func (m Model) handleMouseClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	if msg.Button == tea.MouseLeft {
		m.sel = textSelection{}
	}
	if m.Focus == FocusOverlay && m.Confirm.Active() {
		if msg.Button == tea.MouseLeft {
			var res *overlay.ConfirmResultMsg
			m.Confirm, res = m.Confirm.HandleClick(msg.X, msg.Y, m.Width, m.Height)
			if res != nil {
				m.Focus = m.prevFocus
				return m.handleConfirmResult(*res)
			}
		}
		return m, nil
	}
	if m.Focus == FocusOverlay && m.QuickOpen.Active() {
		if msg.Button == tea.MouseLeft {
			r := m.CurrentRects()
			var cand *overlay.QuickOpenCandidate
			var dismissed bool
			m.QuickOpen, cand, dismissed = m.QuickOpen.HandleClick(msg.X, msg.Y, r.Editor, m.Width, m.Height)
			if cand != nil {
				m.Focus = FocusEditor
				if r.DrawerMode {
					m.LayoutState.DrawerOpen = false
				}
				openCmd := m.openPinnedFile(cand.AbsPath)
				revealCmd := m.triggerAutoReveal(m.CurrentRects())
				return m, tea.Batch(openCmd, revealCmd)
			}
			if dismissed {
				m.Focus = m.prevFocus
			}
		}
		return m, nil
	}
	// Ignore clicks behind modal overlays.
	if m.Focus == FocusOverlay && (m.Help.Active() || m.ErrorModal.Active()) {
		return m, nil
	}

	r := m.CurrentRects()
	reg, relX, relY := r.HitTest(msg.X, msg.Y)

	// Middle click on tab bar closes the clicked tab without necessarily changing active tab.
	if msg.Button == tea.MouseMiddle {
		if reg == layout.RegionTabBar {
			hit := m.Tabs.HitTest(relX, r.TabBar.W)
			if hit.Kind == tabs.HitTab || hit.Kind == tabs.HitClose {
				prevActivePath := ""
				if t := m.Tabs.Active(); t != nil {
					prevActivePath = t.Path
				}
				m.Tabs.CloseIndex(hit.TabIndex)
				m.Tabs.EnsureActiveVisible(r.TabBar.W)
				newActivePath := ""
				if t := m.Tabs.Active(); t != nil {
					newActivePath = t.Path
				}
				if newActivePath != prevActivePath {
					return m, m.triggerAutoReveal(r)
				}
			}
		}
		return m, nil
	}

	if msg.Button != tea.MouseLeft {
		return m, nil
	}

	switch reg {
	case layout.RegionBorder:
		m.draggingBorder = true
		m.dragStartX = msg.X
		m.dragStartWidth = r.Sidebar.W
		return m, nil

	case layout.RegionActivityBar:
		var changed bool
		m.ActivityBar, changed = m.ActivityBar.Click(relY)
		if changed {
			m.LayoutState.SidebarVisible = m.ActivityBar.SidebarVisible
			if m.LayoutState.SidebarVisible {
				m.Focus = FocusSidebar
			} else if m.Focus == FocusSidebar {
				m.Focus = FocusEditor
			}
		}
		return m, nil

	case layout.RegionSidebar:
		m.Focus = FocusSidebar
		m.beginPress(areaSidebar, msg.X, msg.Y)
		return m, nil

	case layout.RegionTabBar:
		m.Focus = FocusEditor
		hit := m.Tabs.HitTest(relX, r.TabBar.W)
		switch hit.Kind {
		case tabs.HitTab:
			prevActive := m.Tabs.ActiveIdx
			m.Tabs.Select(hit.TabIndex)
			m.Tabs.EnsureActiveVisible(r.TabBar.W)
			if m.Tabs.ActiveIdx != prevActive {
				return m, m.triggerAutoReveal(r)
			}
		case tabs.HitClose:
			prevPath := ""
			if t := m.Tabs.Active(); t != nil {
				prevPath = t.Path
			}
			m.Tabs.CloseIndex(hit.TabIndex)
			m.Tabs.EnsureActiveVisible(r.TabBar.W)
			newPath := ""
			if t := m.Tabs.Active(); t != nil {
				newPath = t.Path
			}
			if newPath != prevPath {
				return m, m.triggerAutoReveal(r)
			}
		case tabs.HitScrollLeft:
			m.Tabs.ScrollLeft()
		case tabs.HitScrollRight:
			m.Tabs.ScrollRight()
		}
		return m, nil

	case layout.RegionBreadcrumbs:
		m.Focus = FocusEditor
		return m, nil

	case layout.RegionEditor:
		m.Focus = FocusEditor
		m.beginPress(areaEditor, msg.X, msg.Y)
		if av := m.ActiveViewer(); av != nil {
			*av = av.ClickRowWithWidth(relY, r.Content.W, m.editorContentHeight(r))
		} else if ad := m.ActiveDiff(); ad != nil {
			*ad = ad.ClickRowWithWidth(relY, r.Content.W, m.editorContentHeight(r))
		}
		return m, nil

	case layout.RegionStatusBar:
		if m.ErrorCount > 0 && m.StatusBar.HitErrorCount(relX, m.currentGitInfo(), m.Icons) {
			m.prevFocus = m.Focus
			m.ErrorModal = m.ErrorModal.Open(
				m.Cat.T(i18n.KeyStatusErrorTitle),
				m.Cat.T(i18n.KeyStatusErrorClose),
				m.LastErrorDetail,
			)
			m.Focus = FocusOverlay
		}
		return m, nil
	}

	return m, nil
}

// clickSidebar performs a click on the sidebar at screen cell (x, y). It runs when
// the button is released, because a press may still turn into a text selection.
func (m Model) clickSidebar(x, y int) (tea.Model, tea.Cmd) {
	r := m.CurrentRects()
	reg, relX, relY := r.HitTest(x, y)
	if reg != layout.RegionSidebar {
		return m, nil
	}
	switch m.ActivityBar.Active {
	case activitybar.ViewSCM:
		var act scm.Action
		m.SCM, act = m.SCM.HandleClick(relX, relY, r.Sidebar.W, scm.ViewportHeight(r.Sidebar.H), m.Icons)
		return m, m.applySCMAction(act, r)
	case activitybar.ViewExplorer:
		var cmd tea.Cmd
		var act explorer.Action
		m.Explorer, cmd, act = m.Explorer.HandleClick(relX, relY, r.Sidebar.W, m.treeViewportHeight(r), m.Icons)
		actCmd := m.applyExplorerAction(act, r)
		return m, tea.Batch(cmd, actCmd)
	}
	return m, nil
}

func (m Model) handleMouseMotion(msg tea.MouseMotionMsg) (tea.Model, tea.Cmd) {
	r := m.CurrentRects()
	if m.draggingBorder {
		delta := msg.X - m.dragStartX
		w := m.dragStartWidth + delta
		if w < layout.SidebarMinWidth {
			w = layout.SidebarMinWidth
		}
		if w > layout.SidebarMaxWidth {
			w = layout.SidebarMaxWidth
		}
		m.LayoutState.SidebarWidth = w
		return m, nil
	}

	if m.sel.pressed {
		if msg.Button == tea.MouseNone {
			// The release never arrived: settle for what was selected so far.
			_, cmd := m.finishPress()
			return m, cmd
		}
		m.dragTo(msg.X, msg.Y)
		return m, nil
	}

	if !m.Caps.AllMotionMouse {
		return m, nil
	}

	reg, _, relY := r.HitTest(msg.X, msg.Y)
	if reg == layout.RegionSidebar && m.ActivityBar.Active == activitybar.ViewExplorer {
		m.Explorer = m.Explorer.SetHover(relY)
		m.SCM = m.SCM.ClearHover()
	} else if reg == layout.RegionSidebar && m.ActivityBar.Active == activitybar.ViewSCM {
		m.SCM = m.SCM.SetHover(relY)
		m.Explorer = m.Explorer.ClearHover()
	} else {
		m.Explorer = m.Explorer.ClearHover()
		m.SCM = m.SCM.ClearHover()
	}
	return m, nil
}

func (m Model) handleMouseWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	delta := 0
	switch msg.Button {
	case tea.MouseWheelUp:
		delta = -3
	case tea.MouseWheelDown:
		delta = 3
	default:
		return m, nil
	}
	r := m.CurrentRects()
	if m.Focus == FocusOverlay && m.QuickOpen.Active() {
		g := m.QuickOpen.Geometry(r.Editor, m.Width, m.Height)
		m.QuickOpen = m.QuickOpen.ScrollWheel(delta, g.ListRows)
		return m, nil
	}
	reg, _, _ := r.HitTest(msg.X, msg.Y)
	// Wheel scrolls the region under the pointer WITHOUT moving focus.
	switch reg {
	case layout.RegionSidebar:
		if m.ActivityBar.Active == activitybar.ViewSCM {
			m.SCM = m.SCM.ScrollWheel(delta, scm.ViewportHeight(r.Sidebar.H))
		} else if m.ActivityBar.Active == activitybar.ViewExplorer {
			m.Explorer = m.Explorer.ScrollWheel(delta, m.treeViewportHeight(r))
		}
	case layout.RegionEditor, layout.RegionTabBar, layout.RegionBreadcrumbs:
		if av := m.ActiveViewer(); av != nil {
			*av = av.ScrollWheel(delta, m.editorContentHeight(r))
		} else if ad := m.ActiveDiff(); ad != nil {
			*ad = ad.ScrollWheel(delta, m.editorContentHeight(r))
		}
	}
	return m, nil
}

// View implements tea.Model, declaring terminal modes and returning the rendered frame.
func (m Model) View() tea.View {
	defer CapturePanic(m.Logger)

	content := ""
	if !m.themeWaiting {
		content = m.RenderString()
	}
	v := tea.NewView(content)
	v.AltScreen = true
	v.ReportFocus = true
	if m.Cfg.UI.Mouse {
		v.MouseMode = tea.MouseModeAllMotion
	} else {
		v.MouseMode = tea.MouseModeNone
	}

	// Position real terminal cursor inside whichever input bar is active (IME support).
	if m.Focus == FocusOverlay {
		r := m.CurrentRects()
		if !r.TooSmall {
			if m.QuickOpen.Active() {
				if cx, cy, ok := m.QuickOpen.CursorPosition(r.Editor, m.Width, m.Height); ok {
					v.Cursor = tea.NewCursor(cx, cy)
				}
			} else if m.FilterInput.Active() && !r.Sidebar.Empty() {
				cx := r.Sidebar.X + min(m.FilterInput.CursorX(), max(r.Sidebar.W-1, 0))
				cy := r.Sidebar.Y + r.Sidebar.H - 1
				v.Cursor = tea.NewCursor(cx, cy)
			} else if m.EditorInput.Active() && !r.Content.Empty() {
				cx := r.Content.X + min(m.EditorInput.CursorX(), max(r.Content.W-1, 0))
				cy := r.Content.Y + r.Content.H - 1
				v.Cursor = tea.NewCursor(cx, cy)
			}
		}
	}

	return v
}

// RenderString renders the entire workbench frame as a plain or styled string.
func (m Model) RenderString() string {
	if m.Width <= 0 || m.Height <= 0 {
		return ""
	}
	r := m.CurrentRects()
	if r.TooSmall {
		return m.renderTooSmall()
	}

	bodyH := m.Height - layout.StatusBarHeight
	var actLines, sbLines, borderLines, edLines []string

	if !r.ActivityBar.Empty() {
		actLines = strings.Split(m.ActivityBar.View(r.ActivityBar.W, r.ActivityBar.H, m.Theme, m.Icons), "\n")
	}

	if !r.Sidebar.Empty() {
		var sbView string
		if m.ActivityBar.Active == activitybar.ViewSCM {
			sbView = m.SCM.View(r.Sidebar.W, r.Sidebar.H, m.Focus == FocusSidebar, m.Caps.AllMotionMouse, m.Theme, m.Icons)
		} else {
			filterRow := ""
			if m.FilterInput.Active() {
				filterRow = m.FilterInput.View(r.Sidebar.W, m.Theme)
			}
			sbView = m.Explorer.View(
				r.Sidebar.W,
				r.Sidebar.H,
				m.Focus == FocusSidebar,
				m.Caps.AllMotionMouse,
				filterRow,
				m.Theme,
				m.Icons,
			)
		}
		sbLines = strings.Split(sbView, "\n")
		m.paintSelection(areaSidebar, sbLines)
	}

	if !r.Border.Empty() {
		borderCell := m.Theme.Render(m.Icons.BorderV, m.Theme.BorderFg, m.Theme.SidebarBg, false)
		borderLines = make([]string, r.Border.H)
		for i := range borderLines {
			borderLines[i] = borderCell
		}
	}

	activeTab, hasTab := m.Tabs.ActiveTab()
	isDiffTab := hasTab && activeTab.Kind == tabs.TabDiff
	curViewer := m.emptyViewer
	if hasTab && !isDiffTab {
		curViewer = activeTab.Viewer
	}

	if !r.Editor.Empty() {
		edLines = make([]string, 0, r.Editor.H)
		if !r.TabBar.Empty() {
			edLines = append(edLines, m.Tabs.View(r.TabBar.W, m.Theme))
		}
		if !r.Breadcrumbs.Empty() {
			osc8 := !m.PlainTheme && m.Caps.SupportsOSC8()
			bcRel, bcAbs := curViewer.BreadcrumbPath(), curViewer.Path
			if isDiffTab {
				bcRel, bcAbs = activeTab.Diff.BreadcrumbPath(), activeTab.Diff.AbsPath
			}
			edLines = append(edLines, viewer.RenderBreadcrumbs(bcRel, bcAbs, r.Breadcrumbs.W, osc8, m.Theme))
		}
		if !r.Content.Empty() {
			contentH := r.Content.H
			if m.EditorInput.Active() && contentH > 1 {
				contentH--
			}
			var content []string
			if isDiffTab {
				content = strings.Split(activeTab.Diff.ViewContent(r.Content.W, contentH, m.Theme), "\n")
			} else {
				content = strings.Split(curViewer.ViewContent(r.Content.W, contentH, m.Theme), "\n")
			}
			m.paintSelection(areaEditor, content)
			edLines = append(edLines, content...)
			if m.EditorInput.Active() {
				edLines = append(edLines, m.EditorInput.View(r.Content.W, m.Theme))
			}
		}
	}

	rows := make([]string, m.Height)
	for y := 0; y < bodyH; y++ {
		var line strings.Builder
		if y < len(actLines) {
			line.WriteString(actLines[y])
		}
		if y < len(sbLines) {
			line.WriteString(sbLines[y])
		}
		if y < len(borderLines) {
			line.WriteString(borderLines[y])
		}
		if y < len(edLines) {
			line.WriteString(edLines[y])
		}
		rows[y] = line.String()
	}

	fileInfo := statusbar.FileInfo{
		HasFile:  false,
		HelpHint: m.Cat.T(i18n.KeyStatusHelpHint),
	}
	if isDiffTab && len(activeTab.Diff.Rows) > 0 {
		sActive, sCur, sTotal := activeTab.Diff.SearchStatus()
		fileInfo = statusbar.FileInfo{
			HasFile:       true,
			CursorLine:    activeTab.Diff.CurrentNewLine(),
			TotalLines:    len(activeTab.Diff.Rows),
			TabSize:       activeTab.Diff.TabSize,
			Encoding:      "UTF-8",
			LineEnding:    "LF",
			Language:      activeTab.Diff.LanguageName(),
			SearchActive:  sActive,
			SearchCurrent: sCur,
			SearchTotal:   sTotal,
			HelpHint:      m.Cat.T(i18n.KeyStatusHelpHint),
		}
	} else if hasTab && !isDiffTab && curViewer.Kind == viewer.KindText {
		sActive, sCur, sTotal := curViewer.SearchStatus()
		fileInfo = statusbar.FileInfo{
			HasFile:       true,
			CursorLine:    curViewer.CursorLine + 1,
			TotalLines:    len(curViewer.Lines),
			TabSize:       curViewer.TabSize,
			Encoding:      curViewer.Encoding,
			LineEnding:    curViewer.LineEnding,
			Language:      curViewer.LanguageName(),
			SearchActive:  sActive,
			SearchCurrent: sCur,
			SearchTotal:   sTotal,
			HelpHint:      m.Cat.T(i18n.KeyStatusHelpHint),
		}
	}
	rows[bodyH] = m.StatusBar.ViewWithGit(r.StatusBar.W, m.currentGitInfo(), m.Icons, m.Toast, fileInfo, m.Theme)

	frame := strings.Join(rows, "\n")
	if m.QuickOpen.Active() {
		frame = m.QuickOpen.Overlay(frame, r.Editor, m.Width, m.Height, m.Theme)
	}
	if m.Help.Active() {
		frame = m.Help.Overlay(frame, m.Width, m.Height, m.Theme)
	}
	if m.ErrorModal.Active() {
		frame = m.ErrorModal.Overlay(frame, m.Width, m.Height, m.Theme)
	}
	if m.Confirm.Active() {
		frame = m.Confirm.Overlay(frame, m.Width, m.Height, m.Theme)
	}
	return frame
}

func (m Model) renderTooSmall() string {
	lines := make([]string, m.Height)
	blank := m.Theme.Render(strings.Repeat(" ", m.Width), m.Theme.Fg, m.Theme.EditorBg, false)
	for i := range lines {
		lines[i] = blank
	}
	msg := m.Cat.T(i18n.KeyWindowTooSmall)
	msgW := textenc.Width(msg)
	var line string
	if msgW >= m.Width {
		line = textenc.FitWidth(msg, m.Width)
	} else {
		padL := (m.Width - msgW) / 2
		padR := m.Width - msgW - padL
		line = strings.Repeat(" ", padL) + msg + strings.Repeat(" ", padR)
	}
	lines[m.Height/2] = m.Theme.Render(line, m.Theme.MutedFg, m.Theme.EditorBg, false)
	return strings.Join(lines, "\n")
}
