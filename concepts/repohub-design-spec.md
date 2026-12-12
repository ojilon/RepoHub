# RepoHub desktop concept specification

RepoHub is a local-first repository manager for one Windows PC. Its interface should make local Git state clear first and network state second. The default theme is dark, all repository data stays visible while offline, and network-dependent actions explain when they are unavailable.

The mockup set contains 19 concept screens at 1280 × 800. Each view has a corresponding editable HTML layout and PNG preview in the package. These are static design concepts, not a working Git client.

## Screen index

| # | Screen | Concept coverage |
|---:|---|---|
| 01 | Dashboard | Repository totals, disk use, filter/sort/search, language bars, attention strip |
| 02 | Repository · Code | Repository header, branch actions, file tree, source viewer, tab navigation |
| 03 | Repository · Branches | Branches sorted by recent update, upstream tracking, ahead/behind |
| 04 | Repository · Commits | Commit history, graph cues, selected commit details and file stats |
| 05 | Repository · Changes | Working-tree files, diff, staged selection, commit form |
| 06 | Repository · Dependencies | Local manifest scan with dependency names and versions |
| 07 | Diff viewer | File list/stats, side-by-side and unified choice, line numbers and hunks |
| 08 | Repository · Pull requests | Local PR list and open/closed status |
| 09 | Pull request · Create | Base/compare selection, title, Markdown notes and compare summary |
| 10 | Pull request · Detail | Local notes, commits/files/diff navigation, comments and merge action |
| 11 | Fork sync | Incoming/outgoing commits, incoming diff, auto-sync and local-edits guard |
| 12 | Conflict resolver | Ours/theirs/result panes, per-hunk choices and resolution state |
| 13 | Updates inbox | Repositories with incoming updates after reconnect, commit summaries and Fetch all |
| 14 | Phone server | Start/stop, IP/port, pairing, connected clients, log and CLI-equivalent output |
| 15 | Add repository | Existing-folder add and remote clone options |
| 16 | Move repository | Current/destination paths and watcher/reference impact |
| 17 | Settings | Scan folders, clone depth policy, external tool paths, theme and commands navigation |
| 18 | CI / Tasks | Local tasks, statuses, live-log concept and downloadable artifacts |
| 19 | Design system | Shared tokens and examples for controls, badges, tabs and diff colors |

## ASCII wireframe maps

Each map shows the content area inside the shared shell: persistent sidebar at left, route/connectivity bar at top, and local-status footer at bottom. Boxes describe relative layout, not pixel measurements.

| Screen | ASCII content wireframe |
|---|---|
| Dashboard | `[Title + Add]` → `[4 metric cards]` → `[Search / type / sort]` → `[Repository table: name · type · language · branch · state · ahead/behind · updated]` → `[Needs attention: behind forks | local edits]` |
| Repository · Code | `[Repo path + branch + Fetch / Pull / Push]` → `[Code | Branches | Commits | Changes | PRs | Dependencies | Settings]` → `[File tree] [Code viewer]` |
| Repository · Branches | `[Repo header + New branch]` → `[Repository tabs]` → `[Filter / sort]` → `[Branch table: tracking · ahead · behind · last commit · updated]` |
| Repository · Commits | `[Repo header + branch selector]` → `[Repository tabs]` → `[Commit graph + history list] [Selected commit details + changed files]` |
| Repository · Changes | `[Changes title + Discard / Commit]` → `[Repository tabs]` → `[Changed-file list + staged selection + commit form] [Selected file diff]` |
| Repository · Dependencies | `[Dependencies title + Rescan]` → `[Repository tabs]` → `[Manifest / package / scan metrics]` → `[Dependency table: name · version · manifest · scope]` |
| Diff viewer | `[Title + mode toggle + find / previous / next]` → `[Changed-file rail + per-file stats] [Line-numbered diff; collapsed unchanged hunks]` |
| Repository · Pull requests | `[Repo header + New local PR]` → `[Repository tabs]` → `[Open/closed filter + search]` → `[Local PR rows: branches · state · mergeability · stats]` |
| Pull request · Create | `[Title + Local only]` → `[Base + compare] [Compare summary]` → `[PR title]` → `[Markdown notes / preview]` → `[Cancel + Create local PR]` |
| Pull request · Detail | `[PR title + state + local label + merge actions]` → `[Base ← compare + mergeability]` → `[Conversation | Commits | Files changed | Diff]` → `[Notes + local comments] [Summary + changed files]` |
| Fork sync | `[Fork title + Fetch upstream]` → `[Behind / ahead / target metrics]` → `[Local edits guard]` → `[Incoming commits] [Incoming diff]` → `[Auto-sync + Sync branch]` |
| Conflict resolver | `[Conflict title + hunk navigation + continue]` → `[File + hunk status]` → `[OURS + Accept] [THEIRS + Accept] [RESULT editor + Mark resolved]` → `[Conflict file list]` |
| Updates inbox | `[Title + Online + Fetch all]` → `[Update counts + last fetch]` → `[Filter]` → `[Repository cards with incoming commit summaries + Fetch]` |
| Phone server | `[Server state + Start/Stop]` → `[IP / port / URL + pairing code] [Connected clients]` → `[Activity log] [Copyable CLI output]` |
| Add repository | `[Dialog title]` → `[Step: source → confirm]` → `[Existing local folder + detection]` → `[Remote URL + destination + type + depth]` → `[Cancel + Add]` |
| Move repository | `[Dialog title]` → `[Current repo + size + path]` → `[Destination picker + preview]` → `[Watcher / reference warning + option]` → `[Cancel + Move]` |
| Settings | `[Settings nav] [Scan folders]` → `[Wi-Fi / metered clone depth]` → `[Git / gh / Gradle paths]` → `[Theme + Save]` |
| CI / Tasks | `[Repo selector + New task]` → `[Task list + run status + command editor] [Live log]` → `[Artifacts + phone availability]` |
| Design system | `[Dark/light token reference] [Buttons + inputs + tabs + type]` → `[Diff colors + density rules] [Spacing + radii + elevation]` |

## Shared app structure

Use one React shell for all ordinary routes. `AppShell` owns the work area and persistent bottom status bar. `WorkspaceSidebar` contains workspace destinations, current-repository tabs, local profile, and storage meter. `TopBar` shows the current route and always-visible `OnlineStatus`. The status remains visible during loading, empty, and error states. Do not imply that an offline local action requires network access.

Shared building blocks are `ScreenHeader`, `PrimaryButton`, `SecondaryButton`, `QuietButton`, `DestructiveButton`, `StatusBadge`, `SearchInput`, `SelectInput`, `FilterToolbar`, `MetricCard`, `DataTable`, `TabBar`, `RepositoryRow`, `CommitRow`, `FileRow`, `EmptyState`, `LoadingState`, `OfflineNotice`, `InlineError`, `ConfirmDialog`, and `Toast`. Keep icons simple and pair any non-obvious icon-only action with an accessible name or tooltip.

At 1280 × 800, the sidebar is 214 px wide and the work area uses the remaining width. At 1000–1100 px, reduce the sidebar to about 176 px, hide nonessential action labels, keep status and primary actions visible, and allow inner tables, logs, and code panes to scroll. Do not shrink body text below 10 px in dense metadata. Support keyboard focus, clear focus rings, and Escape to close dialogs.

## Screen component maps

Component names below are intended to map 1:1 to React components. Shared shell components are omitted from each list.

| Screen | Screen-specific React components |
|---|---|
| Dashboard | `DashboardPage`, `RepositoryMetrics`, `RepositoryToolbar`, `RepositoryTable`, `LanguageBar`, `NeedsAttentionStrip`, `AttentionItem` |
| Repository · Code | `RepositoryPage`, `RepositoryHeader`, `BranchSwitcher`, `GitActionGroup`, `RepositoryTabs`, `FileTree`, `FileTreeNode`, `CodeViewer`, `WorkingTreeSummary` |
| Repository · Branches | `BranchesPage`, `BranchToolbar`, `BranchTable`, `TrackingLabel`, `AheadBehindCount`, `BranchActionsMenu` |
| Repository · Commits | `CommitsPage`, `CommitHistory`, `CommitGraph`, `CommitRow`, `CommitDetails`, `ChangedFileList` |
| Repository · Changes | `ChangesPage`, `WorkingTreeFileList`, `StageCheckbox`, `ChangeDiff`, `CommitMessageForm`, `DiscardChangesDialog` |
| Repository · Dependencies | `DependenciesPage`, `ManifestSummary`, `DependencyTable`, `ManifestTypeBadge`, `RescanButton` |
| Diff viewer | `DiffPage`, `DiffFileList`, `DiffStats`, `DiffModeToggle`, `UnifiedDiff`, `SideBySideDiff`, `LineNumber`, `CollapsedHunk` |
| Repository · Pull requests | `RepositoryPullRequestsPage`, `PullRequestFilters`, `LocalPullRequestList`, `PullRequestListItem`, `MergeabilityBadge`, `LocalOnlyNotice` |
| Pull request · Create | `PullRequestCreatePage`, `BranchPairSelector`, `PullRequestTitleInput`, `MarkdownEditor`, `MarkdownPreview`, `CompareSummary`, `CreateLocalPullRequestButton` |
| Pull request · Detail | `PullRequestDetailPage`, `PullRequestStateHeader`, `PullRequestTabs`, `PullRequestConversation`, `LocalCommentComposer`, `CommitList`, `ChangedFilesSummary`, `MergeLocalBranchButton` |
| Fork sync | `ForkSyncPage`, `ForkStatusSummary`, `IncomingCommitList`, `IncomingDiffSummary`, `LocalEditsGuard`, `AutoSyncToggle`, `SyncBranchButton` |
| Conflict resolver | `ConflictResolverPage`, `ConflictFileList`, `ConflictHunkNavigator`, `OursPane`, `TheirsPane`, `ResultEditor`, `AcceptResolutionActions`, `MarkResolvedButton` |
| Updates inbox | `UpdatesInboxPage`, `FetchAllButton`, `UpdateRepositoryCard`, `IncomingCommitSummary`, `FetchRepositoryButton`, `LastFetchLabel` |
| Phone server | `PhoneServerPage`, `ServerStatusControl`, `ServerAddressCard`, `PairingCode`, `ConnectedClientList`, `ActivityLog`, `CliOutputPanel` |
| Add repository | `AddRepositoryDialog`, `RepositorySourceTabs`, `LocalFolderPicker`, `RemoteUrlInput`, `CloneDestinationInput`, `RepositoryTypeSelect`, `CloneDepthSelect`, `GitDetectionResult` |
| Move repository | `MoveRepositoryDialog`, `CurrentRepositorySummary`, `DestinationFolderPicker`, `MoveImpactNotice`, `UpdateScanReferencesToggle`, `MoveRepositoryButton` |
| Settings | `SettingsPage`, `SettingsNav`, `ScanFolderList`, `CloneDepthPolicyForm`, `ExternalToolPathField`, `CustomCommandList`, `AppearanceSettings`, `SaveSettingsButton` |
| CI / Tasks | `TasksPage`, `RepositoryTaskSelector`, `TaskList`, `TaskStatusBadge`, `TaskRunButton`, `TaskEditor`, `TaskLogViewer`, `ArtifactList`, `OpenArtifactFolderButton` |
| Design system | `DesignSystemPage`, `TokenSwatch`, `ButtonSpecimen`, `BadgeSpecimen`, `InputSpecimen`, `TabSpecimen`, `DiffColorSpecimen`, `ResponsiveRules` |

## Screen behavior and states

Every route needs four explicit states: **empty**, **loading**, **offline**, and **error**. Keep the shell and connectivity label mounted in every state. Empty means a successful read with no matching data. Loading is a short, nonblocking placeholder state. Offline is not itself an error: local content and actions continue to work, while network-only actions are disabled with a reason. Error states preserve entered data and provide a retry or safe recovery action. Never use a full-screen spinner for a local scan or fetch.

| Screen | Empty | Loading | Offline | Error |
|---|---|---|---|---|
| Dashboard | Show “No repositories yet” with Add repo and scan-folder actions; zero metrics. | Keep metric placeholders and table skeleton rows; retain sidebar. | Show local inventory normally; upstream counts read “Not checked” rather than zero. | Show failed scan banner with Retry; preserve cached rows and last-scan time. |
| Repository · Code | Empty repository guidance, README/create-file action, and no fake tree nodes. | Tree and viewer skeletons; disable branch mutations until Git status is ready. | Browse files and local branch data; Fetch/Pull/Push disabled with “Connect to fetch or push”. | Keep last known tree if available; show path-level read error and Retry. |
| Repository · Branches | No branches found: offer Refresh and repository repair details. | Preserve tab, show branch row skeletons. | Show locally stored branches and tracking data with last-fetch timestamp; remote refresh disabled. | Show stale rows where available and inline tracking error; retry fetch separately. |
| Repository · Commits | No commits: explain unborn branch and offer create-first-commit route. | Show graph/list skeletons. | Full local history remains available; remote comparison is marked stale. | Preserve history if cached; show Git log error and Copy details. |
| Repository · Changes | “Working tree clean” with branch and last-commit context; no commit form. | Show changed-file skeletons and disable Commit briefly. | No network needed; local stage/commit/discard remain enabled. | Preserve file selection and message; show status-read error and Retry. |
| Repository · Dependencies | No recognized manifests: list scanned file patterns and Rescan. | Keep manifest summary visible; show table skeletons. | Local manifest parsing works; state that online version checks are unavailable if requested. | Identify unreadable/invalid manifest by filename; allow rescan without dropping valid results. |
| Diff viewer | Show “No file changes” and link back to source comparison. | Keep file rail; show diff skeleton with stable gutters. | Local diff remains available; remote diff source displays cached timestamp. | Mark affected file in rail; preserve selected mode and offer retry/copy error. |
| Repository · Pull requests | “No local pull requests” with Create local PR. | Show three list skeletons. | Local PRs remain readable/editable; persistent “Local only” label. | Preserve PR list from local store when possible; show database/read error and retry. |
| Pull request · Create | Missing branches: explain at least two local branches are needed; keep unsaved draft. | Disable submit during branch comparison only; retain title/notes. | Fully available offline; label local-only behavior. | Field-level branch comparison error; preserve draft; prevent duplicate creation. |
| Pull request · Detail | Missing/deleted branch: show “Branch unavailable” and keep discussion readable. | Load conversation first; other tabs may load independently. | Full local record, comments, and mergeability remain visible; no network messaging. | Keep local discussion; show merge validation failure without closing the PR. |
| Fork sync | Up to date: show zero behind/ahead and no incoming list. | Fetch counts and commit list independently; disable Sync only until mergeability is known. | Show last successful comparison and clearly mark counts stale; disable fetch/sync. | Keep last comparison and show upstream-specific failure; never report stale data as fresh. |
| Conflict resolver | No conflicts: show merge-ready state and return to repository. | Keep file rail visible and mark selected hunk loading. | Resolution is local and remains available offline. | Preserve manual result text; identify parse/write failure and block Continue merge. |
| Updates inbox | “You’re up to date” plus last checked time and optional manual Fetch all. | Keep cached update cards; show progress per repo during fetch. | Keep known updates with stale timestamps; Fetch all disabled and explained. | Mark only failed repos, keep successful fetch results, and offer per-repo retry. |
| Phone server | Stopped state offers Start; no clients/log entries use concise empty labels. | Starting state shows address discovery; do not expose pairing code before listening. | Server may serve over a local hotspot without internet; show LAN status separately from internet status. | Show bind/port error and actionable cause; preserve log, offer retry or port change. |
| Add repository | Empty folder/URL fields show source instructions; validation occurs after input. | Browse/inspect states show progress; dialog remains cancellable. | Add local Git folder works; remote clone is disabled and labeled network-required. | Keep entered URL/path; show validation inline and do not register partial clones. |
| Move repository | Missing destination offers Browse; do not show a completed preview. | Show move progress and lock duplicate move action; dialog is cancellable only before filesystem move starts. | Moving a local directory is offline-safe. | Explain whether the source stayed put or destination was rolled back; offer recovery path. |
| Settings | Empty scan-folder list offers Add folder; defaults remain explicit. | Show field-level load placeholders; do not reset to defaults on delay. | All settings editable offline; retain current stored values. | Keep unsaved edits; show field-level persistence error and Retry save. |
| CI / Tasks | No configured tasks offers New task; no artifacts shows where outputs are expected. | Task row shows queued/running and live log; allow Stop only if process is still active. | Local commands remain available; any download/upload targets are marked unavailable. | Show exit code and log location; preserve output/artifacts from successful steps. |
| Design system | No runtime empty state; show token documentation. | Not applicable in production; static reference page. | Not applicable; static reference page. | If a token is missing, fall back to system font and neutral border; do not hide samples. |

## Interaction rules

- **Connectivity:** `OnlineStatus` reports network reachability separately from Git remote freshness. A network may be online while a remote fetch fails. Store `lastCheckedAt` and show it beside any stale upstream counts.
- **Git operations:** Fetch updates remote-tracking refs. Pull integrates one selected upstream into the current branch. Push updates the configured remote. Use explicit confirmations for destructive reset/discard operations, not for ordinary local commits.
- **Fork sync:** Sync is disabled while the working tree has local edits. Explain the blocking files and offer Review changes. Never auto-sync over local edits. The auto-sync setting runs only after successful fetch, on a clean tree, and a conflict-free merge preview.
- **Local pull requests:** A PR is an app-local review object linking base and compare branch IDs. Creating, commenting on, closing, and merging it do not create a GitHub/GitLab PR or publish content. Merge performs a local Git merge only after conflict checks.
- **Conflict resolution:** Each hunk offers Ours, Theirs, Both, and manual editing. Both is available only when combining lines is syntactically safe; otherwise leave the result editable and require the user to inspect it. Mark-resolved does not silently commit.
- **Phone server:** Pairing code is short-lived and shown only while listening. Provide Copy actions for IP and URL. Show hotspot/LAN IP, port, connected clients, file requests, and a copyable log equivalent to CLI output. Internet connectivity is not required on a shared local network.
- **Tasks:** Display the exact command, working directory, process state, exit code, and log. User-configured commands run with the Windows account’s permissions. Show artifact path, file size, and server availability distinctly.
- **Accessibility:** Color never carries status alone. Pair badges with text/icons. Use visible keyboard focus, semantic headings, accessible table headers, and minimum 32 px hit targets for primary controls.

## Shared design tokens

All values are CSS custom properties. Spacing is a 4 px base scale. Use the same tokens on every route and both themes.

### Dark theme (default)

| Token | Hex | Use |
|---|---|---|
| `--canvas` | `#111318` | Window background |
| `--surface` | `#191C23` | Cards and panels |
| `--surface-raised` | `#20242D` | Inputs, raised surfaces |
| `--surface-hover` | `#272C37` | Hover/selected neutral surface |
| `--border` | `#303642` | Main separators and control borders |
| `--border-subtle` | `#272C35` | Row separators |
| `--text-primary` | `#EDF0F5` | Main text |
| `--text-secondary` | `#A0A8B6` | Supporting text |
| `--text-muted` | `#717B8B` | Metadata, placeholders |
| `--accent` | `#7C9CFF` | Primary interactive accent |
| `--accent-soft` | `#25345A` | Selected/quiet accent background |
| `--success` / `--success-bg` | `#63C99A` / `#18372D` | Clean, online, successful |
| `--warning` / `--warning-bg` | `#F2BD63` / `#3B2E1B` | Behind, local edits, caution |
| `--error` / `--error-bg` | `#EF818A` / `#402329` | Failed, conflict, destructive |
| `--info` | `#70C7D8` | Informational status |
| `--fork` / `--fork-bg` | `#BD9BFF` / `#322746` | Fork repository type |
| `--diff-add-bg` / `--diff-add-text` | `#173229` / `#A5E6C5` | Added diff lines |
| `--diff-remove-bg` / `--diff-remove-text` | `#3B2228` / `#F4A7AD` | Removed diff lines |

### Light theme

| Token | Hex | Use |
|---|---|---|
| `--canvas` | `#F4F6F9` | Window background |
| `--surface` | `#FFFFFF` | Cards and panels |
| `--surface-raised` | `#F0F2F6` | Inputs, raised surfaces |
| `--surface-hover` | `#E9EDF4` | Hover/selected neutral surface |
| `--border` | `#D8DEE8` | Main separators and control borders |
| `--border-subtle` | `#E6EAF0` | Row separators |
| `--text-primary` | `#1B2330` | Main text |
| `--text-secondary` | `#566174` | Supporting text |
| `--text-muted` | `#7C8695` | Metadata, placeholders |
| `--accent` / `--accent-soft` | `#4169E1` / `#E8EDFF` | Interactive and selected accent |
| `--success` / `--success-bg` | `#137A50` / `#E6F5ED` | Clean, online, successful |
| `--warning` / `--warning-bg` | `#8A5A07` / `#FFF3D9` | Behind, local edits, caution |
| `--error` / `--error-bg` | `#AD3542` / `#FCEBED` | Failed, conflict, destructive |
| `--info` | `#08768A` | Informational status |
| `--fork` / `--fork-bg` | `#7048B8` / `#F1EAFC` | Fork repository type |
| `--diff-add-bg` / `--diff-add-text` | `#E4F5EA` / `#17643E` | Added diff lines |
| `--diff-remove-bg` / `--diff-remove-text` | `#FBE8EA` / `#9F2734` | Removed diff lines |

### Spacing, type, radii, and elevation

| Category | Tokens |
|---|---|
| Spacing | `4, 8, 12, 16, 20, 24, 32, 40, 48 px` (`space-1` through `space-9`) |
| Type | Segoe UI first, then `Inter`, then system sans. `10 px` metadata; `11 px` compact; `13 px` body; `16 px` section; `21 px` screen title. Use `Consolas` / Cascadia Code for paths, Git IDs, code, and logs. |
| Line height | `1.4` body; `1.7` code; compact metadata `1.4`. |
| Radius | `6 px` controls/badges; `9 px` cards; `12 px` dialogs. Pills use fully rounded ends. |
| Borders | `1 px` standard; use subtle border for row separators. |
| Shadow | `0 8px 24px #0003` for modal overlays only. No card shadows. |
| Motion | No decorative motion. State feedback may use a single transition of at most `120 ms`; support reduced motion. |

### Component specifications

- **Buttons:** 32 px default height; 27 px compact height. Primary uses accent fill and white text. Secondary uses raised surface and border. Quiet has transparent fill. Destructive uses error text and a subdued error border. Keep one primary action per panel.
- **Badges:** 11 px text, 3 × 8 px internal padding, pill radius. Use green for clean/online, amber for behind/local edits, red for failure/conflict, blue for informational/ahead, purple for forks. Include words such as “Offline”, “Failed”, and “5 behind”.
- **Inputs:** 31–32 px height; 6 px radius; 1 px border; raised surface. Show labels above controls. Search fields include a visible hint rather than relying only on placeholder text.
- **Tables:** 10 px uppercase muted header labels; 47 px default rows; 9 px horizontal cell padding. Sortable headers expose direction in text or icon. Keep repository name and path together. At narrow widths, horizontally scroll secondary columns rather than truncating status.
- **Tabs:** 39 px default strip; active tab uses primary text and a 2 px accent underline. Preserve counts as text. At narrow widths, allow horizontal scroll.
- **Diffs:** Monospace text with fixed-width line-number gutters. Added/removed lines use the corresponding paired foreground/background tokens. Unchanged hunks can collapse, but expose line range and Expand control.
- **Offline indicator:** Persistent top-bar status with a dot and explicit “Online” or “Offline · local only” text. Never use green/red alone or move this status into a menu.

## Files in the package

The accompanying package contains the PNG previews, editable standalone HTML mockup layouts, and a small Python renderer. The generated screens use the default dark theme. Token and state tables in this specification define the matching light theme and production behavior.
