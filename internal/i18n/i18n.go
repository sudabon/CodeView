package i18n

import "fmt"

// Key identifies a localized UI string.
type Key string

const (
	KeyExplorerTitle      Key = "explorer.title"
	KeyExplorerEmpty      Key = "explorer.empty"
	KeyExplorerUnreadable Key = "explorer.unreadable"
	KeyExplorerFilter     Key = "explorer.filter_placeholder"

	KeySCMTitle         Key = "scm.title"
	KeySCMEmpty         Key = "scm.empty"
	KeySCMMergeChanges  Key = "scm.section.merge"
	KeySCMStagedChanges Key = "scm.section.staged"
	KeySCMChanges       Key = "scm.section.changes"
	KeySCMDisabledFlag  Key = "scm.disabled.flag"
	KeySCMGitNotFound   Key = "scm.disabled.not_found"
	KeySCMNotARepo      Key = "scm.disabled.not_repo"

	KeyDiffBinary              Key = "diff.binary"
	KeyDiffRenameOnly          Key = "diff.rename_only"
	KeyDiffTruncated           Key = "diff.truncated"
	KeyDiffNoChanges           Key = "diff.no_changes"
	KeyDiffHunkOmitted         Key = "diff.hunk_omitted"
	KeyDiffIgnoreWhitespaceTag Key = "diff.ignore_whitespace_tag"

	KeyConfirmOK                 Key = "confirm.ok"
	KeyConfirmCancel             Key = "confirm.cancel"
	KeyConfirmDiscardTitle       Key = "confirm.discard.title"
	KeyConfirmDiscardAllTitle    Key = "confirm.discard.all_title"
	KeyConfirmDiscardMore        Key = "confirm.discard.more"
	KeyConfirmDiscardWarning     Key = "confirm.discard.warning"
	KeyConfirmConflictStageTitle Key = "confirm.conflict_stage.title"
	KeyConfirmConflictStageBody  Key = "confirm.conflict_stage.body"

	KeyToastDiscardStagedHint  Key = "toast.discard_staged_hint"
	KeyToastDiscardMergeHint   Key = "toast.discard_merge_hint"
	KeyToastBackupFailed       Key = "toast.backup_failed"
	KeyToastDiscardBackupSaved Key = "toast.discard_backup_saved"
	KeyToastDiscarded          Key = "toast.discarded"

	KeyTabDeletedSuffix Key = "tab.deleted_suffix"

	KeyToastGitNotFound       Key = "toast.git_not_found"
	KeyToastUntrackedCollapse Key = "toast.untracked_collapsed"

	KeyStatusErrorTitle Key = "status.error_overlay_title"
	KeyStatusErrorClose Key = "status.error_overlay_close"

	KeyWindowTooSmall Key = "workbench.window_too_small"

	KeyViewerEmpty          Key = "viewer.empty"
	KeyViewerBinary         Key = "viewer.binary"
	KeyViewerTruncated      Key = "viewer.truncated"
	KeyViewerImage          Key = "viewer.image"
	KeyViewerLoadError      Key = "viewer.load_error"
	KeyViewerSearch         Key = "viewer.search_placeholder"
	KeyViewerLineJump       Key = "viewer.line_jump_placeholder"
	KeyStatusLine           Key = "status.line"
	KeyStatusTab            Key = "status.tab"
	KeyStatusHelpHint       Key = "status.help_hint"
	KeyToastDirLoadFailed   Key = "toast.dir_load_failed"
	KeyToastFileLoadFailed  Key = "toast.file_load_failed"
	KeyToastReloaded        Key = "toast.reloaded"
	KeyToastSyntaxThemeWarn Key = "toast.syntax_theme_fallback"
	KeyToastCodeNotFound    Key = "toast.code_not_found"
	KeyToastCmdNotFound     Key = "toast.cmd_not_found"
	KeyToastOpenFailed      Key = "toast.open_failed"
	KeyToastCopied          Key = "toast.copied"
	KeyToastCopyFailed      Key = "toast.copy_failed"
	KeyCLITTYRequired       Key = "cli.tty_required"

	// Help overlay section titles and key descriptions.
	KeyHelpTitle        Key = "help.title"
	KeyHelpCloseHint    Key = "help.close_hint"
	KeyHelpScopeGlobal  Key = "help.scope.global"
	KeyHelpScopeSidebar Key = "help.scope.sidebar"
	KeyHelpScopeExplorer Key = "help.scope.explorer"
	KeyHelpScopeSCM     Key = "help.scope.scm"
	KeyHelpScopeViewer  Key = "help.scope.viewer"
	KeyHelpScopeDiff    Key = "help.scope.diff"

	KeyDescFocusExplorer    Key = "key.global.focus_explorer"
	KeyDescFocusSCM         Key = "key.global.focus_scm"
	KeyDescSwitchFocus      Key = "key.global.switch_focus"
	KeyDescToggleSidebar    Key = "key.global.toggle_sidebar"
	KeyDescSidebarNarrower  Key = "key.global.sidebar_narrower"
	KeyDescSidebarWider     Key = "key.global.sidebar_wider"
	KeyDescReload           Key = "key.global.reload"
	KeyDescHelp             Key = "key.global.help"
	KeyDescQuit             Key = "key.global.quit"
	KeyDescForceQuit        Key = "key.global.force_quit"

	KeyDescMoveDown         Key = "key.nav.down"
	KeyDescMoveUp           Key = "key.nav.up"
	KeyDescMoveTop          Key = "key.nav.top"
	KeyDescMoveBottom       Key = "key.nav.bottom"
	KeyDescHalfPageDown     Key = "key.nav.half_page_down"
	KeyDescHalfPageUp       Key = "key.nav.half_page_up"
	KeyDescPageDown         Key = "key.nav.page_down"
	KeyDescPageUp           Key = "key.nav.page_up"
	KeyDescScrollRight      Key = "key.viewer.scroll_right"
	KeyDescScrollLeft       Key = "key.viewer.scroll_left"
	KeyDescCopyRelPath      Key = "key.copy.rel_path"
	KeyDescCopyAbsPath      Key = "key.copy.abs_path"
	KeyDescOpenDefault      Key = "key.open.default"
	KeyDescOpenAlternate    Key = "key.open.alternate"

	KeyDescExplorerExpand   Key = "key.explorer.expand"
	KeyDescExplorerCollapse Key = "key.explorer.collapse"
	KeyDescExplorerOpen     Key = "key.explorer.open"
	KeyDescExplorerPreview  Key = "key.explorer.preview"
	KeyDescExplorerFilter   Key = "key.explorer.filter"
	KeyDescExplorerHidden      Key = "key.explorer.toggle_hidden"
	KeyDescExplorerIgnored     Key = "key.explorer.toggle_ignored"
	KeyDescExplorerCollapseAll Key = "key.explorer.collapse_all"

	KeyDescSCMOpenDiff      Key = "key.scm.open_diff"
	KeyDescSCMPreviewDiff   Key = "key.scm.preview_diff"
	KeyDescSCMOpenFile      Key = "key.scm.open_file"
	KeyDescSCMToggleSection Key = "key.scm.toggle_section"
	KeyDescSCMStage         Key = "key.scm.stage"
	KeyDescSCMUnstage       Key = "key.scm.unstage"
	KeyDescSCMStageAll      Key = "key.scm.stage_all"
	KeyDescSCMUnstageAll    Key = "key.scm.unstage_all"
	KeyDescSCMDiscard       Key = "key.scm.discard"
	KeyDescSCMDiscardAll    Key = "key.scm.discard_all"
	KeyDescSCMToggleView    Key = "key.scm.toggle_view"

	KeyDescDiffNextHunk         Key = "key.diff.next_hunk"
	KeyDescDiffPrevHunk         Key = "key.diff.prev_hunk"
	KeyDescDiffToggleLayout     Key = "key.diff.toggle_layout"
	KeyDescDiffToggleFullFile   Key = "key.diff.toggle_full_file"
	KeyDescDiffToggleWhitespace Key = "key.diff.toggle_whitespace"
	KeyDescDiffStage            Key = "key.diff.stage"
	KeyDescDiffUnstage          Key = "key.diff.unstage"

	KeyDescViewerSearch     Key = "key.viewer.search"
	KeyDescViewerNextMatch  Key = "key.viewer.next_match"
	KeyDescViewerPrevMatch  Key = "key.viewer.prev_match"
	KeyDescViewerGotoLine   Key = "key.viewer.goto_line"
	KeyDescViewerWrap       Key = "key.viewer.toggle_wrap"
	KeyDescTabNext          Key = "key.tabs.next"
	KeyDescTabPrev          Key = "key.tabs.prev"
	KeyDescTabClose         Key = "key.tabs.close"
	KeyDescTabPin           Key = "key.tabs.pin"
)

var allKeys = []Key{
	KeyExplorerTitle,
	KeyExplorerEmpty,
	KeyExplorerUnreadable,
	KeyExplorerFilter,
	KeySCMTitle,
	KeySCMEmpty,
	KeySCMMergeChanges,
	KeySCMStagedChanges,
	KeySCMChanges,
	KeySCMDisabledFlag,
	KeySCMGitNotFound,
	KeySCMNotARepo,
	KeyDiffBinary,
	KeyDiffRenameOnly,
	KeyDiffTruncated,
	KeyDiffNoChanges,
	KeyDiffHunkOmitted,
	KeyDiffIgnoreWhitespaceTag,
	KeyConfirmOK,
	KeyConfirmCancel,
	KeyConfirmDiscardTitle,
	KeyConfirmDiscardAllTitle,
	KeyConfirmDiscardMore,
	KeyConfirmDiscardWarning,
	KeyConfirmConflictStageTitle,
	KeyConfirmConflictStageBody,
	KeyToastDiscardStagedHint,
	KeyToastDiscardMergeHint,
	KeyToastBackupFailed,
	KeyToastDiscardBackupSaved,
	KeyToastDiscarded,
	KeyTabDeletedSuffix,
	KeyToastGitNotFound,
	KeyToastUntrackedCollapse,
	KeyStatusErrorTitle,
	KeyStatusErrorClose,
	KeyWindowTooSmall,
	KeyViewerEmpty,
	KeyViewerBinary,
	KeyViewerTruncated,
	KeyViewerImage,
	KeyViewerLoadError,
	KeyViewerSearch,
	KeyViewerLineJump,
	KeyStatusLine,
	KeyStatusTab,
	KeyStatusHelpHint,
	KeyToastDirLoadFailed,
	KeyToastFileLoadFailed,
	KeyToastReloaded,
	KeyToastSyntaxThemeWarn,
	KeyToastCodeNotFound,
	KeyToastCmdNotFound,
	KeyToastOpenFailed,
	KeyToastCopied,
	KeyToastCopyFailed,
	KeyCLITTYRequired,
	KeyHelpTitle,
	KeyHelpCloseHint,
	KeyHelpScopeGlobal,
	KeyHelpScopeSidebar,
	KeyHelpScopeExplorer,
	KeyHelpScopeSCM,
	KeyHelpScopeViewer,
	KeyHelpScopeDiff,
	KeyDescFocusExplorer,
	KeyDescFocusSCM,
	KeyDescSwitchFocus,
	KeyDescToggleSidebar,
	KeyDescSidebarNarrower,
	KeyDescSidebarWider,
	KeyDescReload,
	KeyDescHelp,
	KeyDescQuit,
	KeyDescForceQuit,
	KeyDescMoveDown,
	KeyDescMoveUp,
	KeyDescMoveTop,
	KeyDescMoveBottom,
	KeyDescHalfPageDown,
	KeyDescHalfPageUp,
	KeyDescPageDown,
	KeyDescPageUp,
	KeyDescScrollRight,
	KeyDescScrollLeft,
	KeyDescCopyRelPath,
	KeyDescCopyAbsPath,
	KeyDescOpenDefault,
	KeyDescOpenAlternate,
	KeyDescExplorerExpand,
	KeyDescExplorerCollapse,
	KeyDescExplorerOpen,
	KeyDescExplorerPreview,
	KeyDescExplorerFilter,
	KeyDescExplorerHidden,
	KeyDescExplorerIgnored,
	KeyDescExplorerCollapseAll,
	KeyDescSCMOpenDiff,
	KeyDescSCMPreviewDiff,
	KeyDescSCMOpenFile,
	KeyDescSCMToggleSection,
	KeyDescSCMStage,
	KeyDescSCMUnstage,
	KeyDescSCMStageAll,
	KeyDescSCMUnstageAll,
	KeyDescSCMDiscard,
	KeyDescSCMDiscardAll,
	KeyDescSCMToggleView,
	KeyDescDiffNextHunk,
	KeyDescDiffPrevHunk,
	KeyDescDiffToggleLayout,
	KeyDescDiffToggleFullFile,
	KeyDescDiffToggleWhitespace,
	KeyDescDiffStage,
	KeyDescDiffUnstage,
	KeyDescViewerSearch,
	KeyDescViewerNextMatch,
	KeyDescViewerPrevMatch,
	KeyDescViewerGotoLine,
	KeyDescViewerWrap,
	KeyDescTabNext,
	KeyDescTabPrev,
	KeyDescTabClose,
	KeyDescTabPin,
}

var jaCatalog = map[Key]string{
	KeyExplorerTitle:      "エクスプローラー",
	KeyExplorerEmpty:      "フォルダーは空です",
	KeyExplorerUnreadable: "読み込めません:%s",
	KeyExplorerFilter:     "絞り込み...",

	KeySCMTitle:         "ソース管理",
	KeySCMEmpty:         "変更はありません",
	KeySCMMergeChanges:  "マージの変更",
	KeySCMStagedChanges: "ステージされている変更",
	KeySCMChanges:       "変更",
	KeySCMDisabledFlag:  "git 連携は無効です (--no-git)",
	KeySCMGitNotFound:   "git が見つかりません",
	KeySCMNotARepo:      "git リポジトリではありません",

	KeyDiffBinary:              "バイナリファイルが変更されました",
	KeyDiffRenameOnly:          "名前変更:%s → %s(内容の変更なし)",
	KeyDiffTruncated:           "差分が 20,000 行を超えたため、先頭 20,000 行のみ表示しています",
	KeyDiffNoChanges:           "差分はありません",
	KeyDiffHunkOmitted:         "⋯ %d 行 ⋯",
	KeyDiffIgnoreWhitespaceTag: "[空白無視]",

	KeyConfirmOK:                 "実行",
	KeyConfirmCancel:             "キャンセル",
	KeyConfirmDiscardTitle:       "変更を破棄しますか?",
	KeyConfirmDiscardAllTitle:    "%d 件の変更をすべて破棄しますか?",
	KeyConfirmDiscardMore:        "ほか %d 件",
	KeyConfirmDiscardWarning:     "この操作は元に戻せません",
	KeyConfirmConflictStageTitle: "競合ファイルのステージ",
	KeyConfirmConflictStageBody:  "競合マーカーが残っています。解決済みとしてステージしますか?",

	KeyToastDiscardStagedHint:  "ステージされている変更は破棄できません。先にアンステージしてください",
	KeyToastDiscardMergeHint:   "マージの変更は破棄できません",
	KeyToastBackupFailed:       "破棄前のバックアップに失敗したため中止しました: %s",
	KeyToastDiscardBackupSaved: "変更を破棄しました (バックアップ: %s)",
	KeyToastDiscarded:          "変更を破棄しました",

	KeyTabDeletedSuffix: "(削除済み)",

	KeyToastGitNotFound:       "git が見つからないため git 連携を無効にしました",
	KeyToastUntrackedCollapse: "未追跡ファイルが多いためフォルダ単位で表示しています",

	KeyStatusErrorTitle: "直近のエラー",
	KeyStatusErrorClose: "Esc / q で閉じる  j/k でスクロール",

	KeyWindowTooSmall: "ウィンドウが小さすぎます(最小 50×10)",

	KeyViewerEmpty:          "ファイルを選択してください",
	KeyViewerBinary:         "バイナリファイルのため表示できません(%s)",
	KeyViewerTruncated:      "先頭のみ表示しています",
	KeyViewerImage:          "画像ファイル(%d×%d、%s)",
	KeyViewerLoadError:      "ファイルを読み込めません: %s",
	KeyViewerSearch:         "検索...",
	KeyViewerLineJump:       "行番号へ移動...",
	KeyStatusLine:           "Ln %d/%d",
	KeyStatusTab:            "Tab:%d",
	KeyStatusHelpHint:       "?:ヘルプ",
	KeyToastDirLoadFailed:   "フォルダの読み込みに失敗しました: %s",
	KeyToastFileLoadFailed:  "ファイルの読み込みに失敗しました: %s",
	KeyToastReloaded:        "再読み込みしました",
	KeyToastSyntaxThemeWarn: "配色テーマ '%s' が見つからないため既定を使用します",
	KeyToastCodeNotFound:    "code コマンドが見つかりません。VS Code のコマンドパレットで “Shell Command: Install 'code' command in PATH” を実行してください",
	KeyToastCmdNotFound:     "コマンドが見つかりません: %s",
	KeyToastOpenFailed:      "外部エディタの起動に失敗しました: %s",
	KeyToastCopied:          "コピーしました: %s",
	KeyToastCopyFailed:      "クリップボードへコピーできません: %s",
	KeyCLITTYRequired:       "codeview は対話端末で実行してください",

	KeyHelpTitle:         "キー操作ヘルプ",
	KeyHelpCloseHint:     "Esc / ? / q で閉じる  j/k でスクロール",
	KeyHelpScopeGlobal:   "全体",
	KeyHelpScopeSidebar:  "サイドバー共通",
	KeyHelpScopeExplorer: "エクスプローラー",
	KeyHelpScopeSCM:      "ソース管理",
	KeyHelpScopeViewer:   "ファイルビューア",
	KeyHelpScopeDiff:     "差分ビューア",

	KeyDescFocusExplorer:       "エクスプローラーを表示してフォーカス",
	KeyDescFocusSCM:            "ソース管理を表示してフォーカス",
	KeyDescSwitchFocus:         "サイドバー / エディタ領域のフォーカス切替",
	KeyDescToggleSidebar:       "サイドバーの表示 / 非表示",
	KeyDescSidebarNarrower:     "サイドバー幅を狭める",
	KeyDescSidebarWider:        "サイドバー幅を広げる",
	KeyDescReload:              "再読み込み",
	KeyDescHelp:                "ヘルプを表示",
	KeyDescQuit:                "終了",
	KeyDescForceQuit:           "強制終了",
	KeyDescMoveDown:            "下へ移動",
	KeyDescMoveUp:              "上へ移動",
	KeyDescMoveTop:             "先頭へ移動",
	KeyDescMoveBottom:          "末尾へ移動",
	KeyDescHalfPageDown:        "半画面下へ移動",
	KeyDescHalfPageUp:          "半画面上へ移動",
	KeyDescPageDown:            "1画面下へ移動",
	KeyDescPageUp:              "1画面上へ移動",
	KeyDescScrollRight:         "右へ横スクロール",
	KeyDescScrollLeft:          "左へ横スクロール",
	KeyDescCopyRelPath:         "相対パスをコピー",
	KeyDescCopyAbsPath:         "絶対パスをコピー",
	KeyDescOpenDefault:         "外部エディタで開く",
	KeyDescOpenAlternate:       "もう一方の外部エディタで開く",
	KeyDescExplorerExpand:      "フォルダを展開 / ファイルをプレビュー",
	KeyDescExplorerCollapse:    "フォルダを折りたたむ / 親へ移動",
	KeyDescExplorerOpen:        "固定タブで開く / フォルダを開閉",
	KeyDescExplorerPreview:     "プレビュー / フォルダを開閉",
	KeyDescExplorerFilter:      "ツリーを絞り込み",
	KeyDescExplorerHidden:      "隠しファイルの表示切替",
	KeyDescExplorerIgnored:     "gitignore 対象の表示切替",
	KeyDescExplorerCollapseAll: "すべて折りたたむ",
	KeyDescSCMOpenDiff:          "差分を固定タブで開く",
	KeyDescSCMPreviewDiff:       "差分をプレビュー",
	KeyDescSCMOpenFile:          "ファイル本体を開く",
	KeyDescSCMToggleSection:     "セクション / フォルダの開閉",
	KeyDescSCMStage:             "ステージ",
	KeyDescSCMUnstage:           "アンステージ",
	KeyDescSCMStageAll:          "変更をすべてステージ",
	KeyDescSCMUnstageAll:        "ステージ済みをすべてアンステージ",
	KeyDescSCMDiscard:           "変更を破棄",
	KeyDescSCMDiscardAll:        "変更をすべて破棄",
	KeyDescSCMToggleView:        "リスト / ツリー表示切替",
	KeyDescDiffNextHunk:         "次のハンクへ移動",
	KeyDescDiffPrevHunk:         "前のハンクへ移動",
	KeyDescDiffToggleLayout:     "unified / split 切替",
	KeyDescDiffToggleFullFile:   "ハンク / ファイル全体表示切替",
	KeyDescDiffToggleWhitespace: "空白無視の切替",
	KeyDescDiffStage:            "このファイルをステージ",
	KeyDescDiffUnstage:          "このファイルをアンステージ",
	KeyDescViewerSearch:        "ファイル内検索",
	KeyDescViewerNextMatch:     "次の一致へ移動",
	KeyDescViewerPrevMatch:     "前の一致へ移動",
	KeyDescViewerGotoLine:      "指定行へジャンプ",
	KeyDescViewerWrap:          "折り返しの切替",
	KeyDescTabNext:             "次のタブへ切替",
	KeyDescTabPrev:             "前のタブへ切替",
	KeyDescTabClose:            "タブを閉じる",
	KeyDescTabPin:              "プレビュータブを固定タブにする",
}

// Catalog provides localized string lookup for a selected language.
type Catalog struct {
	lang string
	msgs map[Key]string
}

// New returns a Catalog for the given language (defaults to Japanese).
func New(lang string) Catalog {
	// English catalog is added in a subsequent change; M1/M2 provide Japanese.
	return Catalog{
		lang: "ja",
		msgs: jaCatalog,
	}
}

// Lang returns the active catalog language code.
func (c Catalog) Lang() string {
	return c.lang
}

// T looks up key in the catalog, returning the key name itself if undefined.
func (c Catalog) T(key Key) string {
	if s, ok := c.msgs[key]; ok {
		return s
	}
	return string(key)
}

// Tf formats the looked-up message with fmt.Sprintf.
func (c Catalog) Tf(key Key, args ...any) string {
	return fmt.Sprintf(c.T(key), args...)
}

// Default is the package-level default catalog (Japanese).
var Default = New("ja")

// T looks up key in the default catalog.
func T(key Key) string {
	return Default.T(key)
}

// Tf formats key using the default catalog.
func Tf(key Key, args ...any) string {
	return Default.Tf(key, args...)
}

// AllKeys returns all defined localization keys.
func AllKeys() []Key {
	out := make([]Key, len(allKeys))
	copy(out, allKeys)
	return out
}
