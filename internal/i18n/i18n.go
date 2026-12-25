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
	KeyToastCopiedLines     Key = "toast.copied_lines"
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
	KeyDescQuickOpen        Key = "key.global.quick_open"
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
	KeyDescSCMExpand        Key = "key.scm.expand"
	KeyDescSCMCollapse      Key = "key.scm.collapse"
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

	KeyDescDialogConfirm       Key = "key.dialog.confirm"
	KeyDescDialogCancel        Key = "key.dialog.cancel"
	KeyDescDialogSelectConfirm Key = "key.dialog.select_confirm"
	KeyDescDialogSelectCancel  Key = "key.dialog.select_cancel"
	KeyDescDialogToggleButton  Key = "key.dialog.toggle_button"
	KeyDescDialogSubmit        Key = "key.dialog.submit"

	KeyDescQuickOpenUp    Key = "key.quickopen.up"
	KeyDescQuickOpenDown  Key = "key.quickopen.down"
	KeyDescQuickOpenOpen  Key = "key.quickopen.open"
	KeyDescQuickOpenClose Key = "key.quickopen.close"

	KeyQuickOpenTitle       Key = "quickopen.title"
	KeyQuickOpenPlaceholder Key = "quickopen.placeholder"
	KeyQuickOpenLoading     Key = "quickopen.loading"
	KeyQuickOpenEmpty       Key = "quickopen.empty"
	KeyQuickOpenTruncated   Key = "quickopen.truncated"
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
	KeyToastCopiedLines,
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
	KeyDescQuickOpen,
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
	KeyDescSCMExpand,
	KeyDescSCMCollapse,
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
	KeyDescDialogConfirm,
	KeyDescDialogCancel,
	KeyDescDialogSelectConfirm,
	KeyDescDialogSelectCancel,
	KeyDescDialogToggleButton,
	KeyDescDialogSubmit,
	KeyDescQuickOpenUp,
	KeyDescQuickOpenDown,
	KeyDescQuickOpenOpen,
	KeyDescQuickOpenClose,
	KeyQuickOpenTitle,
	KeyQuickOpenPlaceholder,
	KeyQuickOpenLoading,
	KeyQuickOpenEmpty,
	KeyQuickOpenTruncated,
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
	KeyToastCopiedLines:     "%d行コピーしました",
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
	KeyDescQuickOpen:           "Quick Open を開く",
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
	KeyDescSCMExpand:            "セクション / フォルダを展開",
	KeyDescSCMCollapse:          "セクション / フォルダを折りたたむ",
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

	KeyDescDialogConfirm:       "実行",
	KeyDescDialogCancel:        "キャンセル",
	KeyDescDialogSelectConfirm: "実行ボタンを選択",
	KeyDescDialogSelectCancel:  "キャンセルボタンを選択",
	KeyDescDialogToggleButton:  "ボタンを切替",
	KeyDescDialogSubmit:        "選択中のボタンを決定",

	KeyDescQuickOpenUp:    "上の候補へ移動",
	KeyDescQuickOpenDown:  "下の候補へ移動",
	KeyDescQuickOpenOpen:  "選択中のファイルを固定タブで開く",
	KeyDescQuickOpenClose: "Quick Open を閉じる",

	KeyQuickOpenTitle:       "Quick Open",
	KeyQuickOpenPlaceholder: "ファイル名で検索...",
	KeyQuickOpenLoading:     "ファイル一覧を取得中...",
	KeyQuickOpenEmpty:       "一致するファイルがありません",
	KeyQuickOpenTruncated:   "候補が多いため先頭 %d 件のみ表示しています",
}

var enCatalog = map[Key]string{
	KeyExplorerTitle:      "EXPLORER",
	KeyExplorerEmpty:      "Folder is empty",
	KeyExplorerUnreadable: "Cannot read: %s",
	KeyExplorerFilter:     "Filter...",

	KeySCMTitle:         "SOURCE CONTROL",
	KeySCMEmpty:         "No changes",
	KeySCMMergeChanges:  "Merge Changes",
	KeySCMStagedChanges: "Staged Changes",
	KeySCMChanges:       "Changes",
	KeySCMDisabledFlag:  "git integration is disabled (--no-git)",
	KeySCMGitNotFound:   "git not found",
	KeySCMNotARepo:      "Not a git repository",

	KeyDiffBinary:              "Binary file changed",
	KeyDiffRenameOnly:          "Renamed: %s → %s (no content changes)",
	KeyDiffTruncated:           "Diff exceeds 20,000 lines; showing first 20,000 lines only",
	KeyDiffNoChanges:           "No differences",
	KeyDiffHunkOmitted:         "⋯ %d lines ⋯",
	KeyDiffIgnoreWhitespaceTag: "[ignore-ws]",

	KeyConfirmOK:                 "Confirm",
	KeyConfirmCancel:             "Cancel",
	KeyConfirmDiscardTitle:       "Discard changes?",
	KeyConfirmDiscardAllTitle:    "Discard all %d changes?",
	KeyConfirmDiscardMore:        "and %d more",
	KeyConfirmDiscardWarning:     "This action cannot be undone",
	KeyConfirmConflictStageTitle: "Stage conflicted file",
	KeyConfirmConflictStageBody:  "Conflict markers remain. Stage as resolved anyway?",

	KeyToastDiscardStagedHint:  "Staged changes cannot be discarded. Unstage them first",
	KeyToastDiscardMergeHint:   "Merge changes cannot be discarded",
	KeyToastBackupFailed:       "Aborted discard because backup failed: %s",
	KeyToastDiscardBackupSaved: "Changes discarded (backup: %s)",
	KeyToastDiscarded:          "Changes discarded",

	KeyTabDeletedSuffix: "(deleted)",

	KeyToastGitNotFound:       "git not found; git integration disabled",
	KeyToastUntrackedCollapse: "Too many untracked files; showing untracked folders collapsed",

	KeyStatusErrorTitle: "Recent Error",
	KeyStatusErrorClose: "Esc / q to close  j/k to scroll",

	KeyWindowTooSmall: "Window is too small (minimum 50×10)",

	KeyViewerEmpty:          "Select a file to view",
	KeyViewerBinary:         "Binary file cannot be displayed (%s)",
	KeyViewerTruncated:      "Showing beginning of file only",
	KeyViewerImage:          "Image file (%d×%d, %s)",
	KeyViewerLoadError:      "Cannot read file: %s",
	KeyViewerSearch:         "Search...",
	KeyViewerLineJump:       "Go to line...",
	KeyStatusLine:           "Ln %d/%d",
	KeyStatusTab:            "Tab:%d",
	KeyStatusHelpHint:       "?:help",
	KeyToastDirLoadFailed:   "Failed to read directory: %s",
	KeyToastFileLoadFailed:  "Failed to read file: %s",
	KeyToastReloaded:        "Reloaded",
	KeyToastSyntaxThemeWarn: "Syntax theme '%s' not found; using default",
	KeyToastCodeNotFound:    "code command not found. Run \"Shell Command: Install 'code' command in PATH\" from VS Code Command Palette",
	KeyToastCmdNotFound:     "Command not found: %s",
	KeyToastOpenFailed:      "Failed to launch external editor: %s",
	KeyToastCopied:          "Copied: %s",
	KeyToastCopiedLines:     "Copied %d lines",
	KeyToastCopyFailed:      "Failed to copy to clipboard: %s",
	KeyCLITTYRequired:       "codeview must be run in an interactive terminal",

	KeyHelpTitle:         "Keyboard Shortcuts",
	KeyHelpCloseHint:     "Esc / ? / q to close  j/k to scroll",
	KeyHelpScopeGlobal:   "Global",
	KeyHelpScopeSidebar:  "Sidebar",
	KeyHelpScopeExplorer: "Explorer",
	KeyHelpScopeSCM:      "Source Control",
	KeyHelpScopeViewer:   "File Viewer",
	KeyHelpScopeDiff:     "Diff Viewer",

	KeyDescFocusExplorer:       "Focus Explorer",
	KeyDescFocusSCM:            "Focus Source Control",
	KeyDescSwitchFocus:         "Switch focus between Sidebar and Editor",
	KeyDescToggleSidebar:       "Toggle Sidebar visibility",
	KeyDescSidebarNarrower:     "Decrease Sidebar width",
	KeyDescSidebarWider:        "Increase Sidebar width",
	KeyDescQuickOpen:           "Open Quick Open",
	KeyDescReload:              "Reload",
	KeyDescHelp:                "Show help",
	KeyDescQuit:                "Quit",
	KeyDescForceQuit:           "Force quit",
	KeyDescMoveDown:            "Move down",
	KeyDescMoveUp:              "Move up",
	KeyDescMoveTop:             "Move to top",
	KeyDescMoveBottom:          "Move to bottom",
	KeyDescHalfPageDown:        "Half page down",
	KeyDescHalfPageUp:          "Half page up",
	KeyDescPageDown:            "Page down",
	KeyDescPageUp:              "Page up",
	KeyDescScrollRight:         "Scroll right",
	KeyDescScrollLeft:          "Scroll left",
	KeyDescCopyRelPath:         "Copy relative path",
	KeyDescCopyAbsPath:         "Copy absolute path",
	KeyDescOpenDefault:         "Open in external editor",
	KeyDescOpenAlternate:       "Open in alternate external editor",
	KeyDescExplorerExpand:      "Expand folder / preview file",
	KeyDescExplorerCollapse:    "Collapse folder / move to parent",
	KeyDescExplorerOpen:        "Open in pinned tab / toggle folder",
	KeyDescExplorerPreview:     "Preview file / toggle folder",
	KeyDescExplorerFilter:      "Filter tree",
	KeyDescExplorerHidden:      "Toggle hidden files",
	KeyDescExplorerIgnored:     "Toggle gitignored files",
	KeyDescExplorerCollapseAll: "Collapse all folders",
	KeyDescSCMOpenDiff:          "Open diff in pinned tab",
	KeyDescSCMPreviewDiff:       "Preview diff",
	KeyDescSCMOpenFile:          "Open file",
	KeyDescSCMToggleSection:     "Toggle section / folder",
	KeyDescSCMExpand:            "Expand section / folder",
	KeyDescSCMCollapse:          "Collapse section / folder",
	KeyDescSCMStage:             "Stage",
	KeyDescSCMUnstage:           "Unstage",
	KeyDescSCMStageAll:          "Stage all changes",
	KeyDescSCMUnstageAll:        "Unstage all changes",
	KeyDescSCMDiscard:           "Discard changes",
	KeyDescSCMDiscardAll:        "Discard all changes",
	KeyDescSCMToggleView:        "Toggle list / tree view",
	KeyDescDiffNextHunk:         "Next hunk",
	KeyDescDiffPrevHunk:         "Previous hunk",
	KeyDescDiffToggleLayout:     "Toggle unified / split layout",
	KeyDescDiffToggleFullFile:   "Toggle hunk / full-file diff",
	KeyDescDiffToggleWhitespace: "Toggle ignore whitespace",
	KeyDescDiffStage:            "Stage this file",
	KeyDescDiffUnstage:          "Unstage this file",
	KeyDescViewerSearch:        "Find in file",
	KeyDescViewerNextMatch:     "Next match",
	KeyDescViewerPrevMatch:     "Previous match",
	KeyDescViewerGotoLine:      "Go to line",
	KeyDescViewerWrap:          "Toggle word wrap",
	KeyDescTabNext:             "Next tab",
	KeyDescTabPrev:             "Previous tab",
	KeyDescTabClose:            "Close tab",
	KeyDescTabPin:              "Pin preview tab",

	KeyDescDialogConfirm:       "Confirm",
	KeyDescDialogCancel:        "Cancel",
	KeyDescDialogSelectConfirm: "Select Confirm button",
	KeyDescDialogSelectCancel:  "Select Cancel button",
	KeyDescDialogToggleButton:  "Toggle button selection",
	KeyDescDialogSubmit:        "Activate selected button",

	KeyDescQuickOpenUp:    "Move selection up",
	KeyDescQuickOpenDown:  "Move selection down",
	KeyDescQuickOpenOpen:  "Open selected file in pinned tab",
	KeyDescQuickOpenClose: "Close Quick Open",

	KeyQuickOpenTitle:       "Quick Open",
	KeyQuickOpenPlaceholder: "Search files by name...",
	KeyQuickOpenLoading:     "Loading files...",
	KeyQuickOpenEmpty:       "No matching files",
	KeyQuickOpenTruncated:   "Showing first %d files (limit reached)",
}

// Catalog provides localized string lookup for a selected language.
type Catalog struct {
	lang string
	msgs map[Key]string
}

// New returns a Catalog for the given language ("en" or "ja"; defaults to "ja").
func New(lang string) Catalog {
	if lang == "en" {
		return Catalog{
			lang: "en",
			msgs: enCatalog,
		}
	}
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
