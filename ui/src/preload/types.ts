// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// Shared preload/renderer type contracts. Kept separate from index.ts, which
// imports 'electron' and other main-process-only packages the renderer's own
// tsconfig can't resolve -- the renderer and index.d.ts both import from here
// instead of dragging that implementation file into the web program.

export interface PtySpawnOptions {
  command: string
  args?: string[]
  cwd?: string
  /** Where a Shell tab starts when its saved folder no longer exists. */
  fallbackCwd?: string
  tabId?: string
  account?: string
  orientation?: 'tab' | 'thinker'
  /** The human's compaction toggle for this agent at launch: lemongrass raises the vendor's compaction point. */
  managedCompaction?: boolean
  cols?: number
  rows?: number
}

export interface PtyDataPayload {
  id: string
  data: string
}

export interface PtyExitPayload {
  id: string
  exitCode: number
  signal?: number
}

export interface Project {
  id: string
  name: string
  path: string
  // The path with symlinks resolved, sent only by projects.list; never saved.
  realPath?: string
  trusted?: boolean
  // Assigned once by the renderer from the design-system palette, so the project keeps its color.
  hue?: string
  // Set on a sibling: the id of its group's anchor, where every new tab of the group launches.
  anchor?: string
}

// The outcome of an lgrassd project call that changes the registry; error is lgrassd's own refusal.
export type ProjectGroupResult =
  { ok: true; projects: Project[]; resetTabs: string[] } | { ok: false; error: string }

// A refused delete names how many shells still run for the project.
export type ProjectDeleteResult = { ok: true } | { ok: false; liveShells: number }

export type ThemeSetting = 'system' | 'dark' | 'light'

export interface UiState {
  lastProjectId?: string
  zoomFactor?: number
  startup?: 'lastProject' | 'projectSelector'
  vaultAutoLockMinutes?: number
  resterClientRunLimit?: number
  windowControls?: 'right' | 'left'
  theme?: ThemeSetting
  terminalTheme?: 'dark' | 'app'
  terminalFontSize?: number
  sidebarView?: 'biblio' | 'files'
  sidebarPane?: 'files' | 'workgroup' | 'ssh'
  sidebarPanel?: 'git' | 'none'
  sidebarFoldHeight?: number
  gitCommitHeight?: number
  explorer?: {
    columns: { size: boolean; modified: boolean; git: boolean }
    density: 'compact' | 'comfortable'
    hideIgnored: boolean
  }
}

export interface BiblioNode {
  name: string
  path: string
  type: 'dir' | 'file'
  // Set only under books/, for the toc viewer's written and updated dates.
  createdMs?: number
  modifiedMs?: number
  children?: BiblioNode[]
}

export type ScratchpadImageResult =
  { path: string } | { error: 'too-large' | 'unsupported' | 'failed' }

export type ImageFileResult =
  { bytes: Uint8Array; mime: string } | { error: 'too-large' | 'unsupported' | 'failed' }

export type BiblioFileResult =
  | { kind: 'text'; text: string }
  | { kind: 'image'; modifiedMs: number }
  | { kind: 'video'; modifiedMs: number }
  | { kind: 'binary' }
  | { kind: 'tooLarge' }

export interface MediaItem {
  name: string
  path: string
  kind: 'image' | 'video'
  modifiedMs: number
}

export interface BiblioTree {
  toc: BiblioNode | null
  children: BiblioNode[]
}

// Project files for the sidebar explorer. Paths are project-relative with '/' separators, '' is
// the root; .git and biblio are never listed or touched.
export interface ProjectEntry {
  name: string
  path: string
  // A symlink reports its target's type; a broken one is a file.
  type: 'dir' | 'file'
  symlink?: true
  // Gitignored by `git check-ignore`; always false outside a git repository.
  ignored: boolean
  sizeBytes?: number
  modifiedMs: number
}

export type ProjectListResult =
  { entries: ProjectEntry[] } | { error: 'notFound' | 'outside' | 'failed' }

export interface ProjectSearchHit {
  path: string
  type: 'dir' | 'file'
  // Found under a gitignored folder the query named.
  ignored?: true
}

export interface ProjectSearchResult {
  paths: ProjectSearchHit[]
  truncated: boolean
}

// One line of a project file containing the searched text. `path` is project-relative, `biblio/`
// included; `line` is 1-based; `text` is the line trimmed and clipped around the first match, and
// `ranges` mark every match inside it.
export interface ProjectTextHit {
  path: string
  line: number
  text: string
  ranges: [number, number][]
}

export interface ProjectTextResult {
  hits: ProjectTextHit[]
  truncated: boolean
  // A newer search replaced this one before it finished.
  cancelled?: true
}

export type ProjectFileResult = BiblioFileResult

export type ProjectOpError =
  'exists' | 'notFound' | 'outside' | 'invalidName' | 'intoItself' | 'failed'

export type ProjectOpResult = { ok: true; path: string } | { error: ProjectOpError }

export type ProjectOpsResult =
  { ok: true; paths: string[] } | { error: ProjectOpError; done: string[] }

// protected: the operation named one of biblio's category folders, which stay in place.
export type BiblioOpsResult =
  { ok: true; paths: string[] } | { error: ProjectOpError | 'protected'; done: string[] }

export interface ProjectFilesChange {
  projectPath: string
  dir: string
}

// A caveat on a passing connection test, such as a reduced function check. fix is a statement
// the human can run to clear it.
export interface ConnectionTestNotice {
  title: string
  detail: string
  fix?: string
}

export interface VaultScope {
  Tables: string[]
  Operations: string[]
}

// One ssh config host as OpenSSH resolves it (`ssh -G`), shown read-only in the Connections form
// and the SSH pane.
export interface ResolvedSSHHost {
  hostname: string
  user: string
  port: string
  proxyJump: string
  // As ssh prints them, `~` unexpanded. With no IdentityFile set, this is OpenSSH's default list.
  identityFiles: string[]
  knownHostsFiles: string[]
  hostKeyAlias: string
}

// A key pair in the human's ssh directory, read from its .pub file. The private file is never read.
export interface SSHKey {
  name: string
  privatePath: string
  publicPath: string
  hasPrivate: boolean
  type: string
  comment: string
  fingerprint: string
  inAgent: boolean
}

export interface SSHKeyList {
  keys: SSHKey[]
  // False when no ssh-agent answers on SSH_AUTH_SOCK.
  agent: boolean
}

export interface SSHCreateKeyRequest {
  name: string
  comment: string
  passphrase: string
}

// The keywords the SSH pane edits on a host it owns.
export interface SSHHostFields {
  alias: string
  hostName: string
  user: string
  port: string
  identityFile: string
  proxyJump: string
  identitiesOnly: boolean
}

export interface SSHHostEntry {
  alias: string
  file: string
  // True for a host in lemongrass's own config.d file, which the pane may edit.
  managed: boolean
  fields?: SSHHostFields
  resolved?: ResolvedSSHHost
  resolveError?: string
  // Key files the host names, expanded; empty when it only has OpenSSH's default list.
  keyPaths: string[]
}

// Where lemongrass's own file is included from the human's ssh config: before any Host or Match
// block, only inside one (so it applies to that block alone), or not at all.
export type SSHIncludeState = 'included' | 'insideBlock' | 'missing'

export interface SSHHostList {
  hosts: SSHHostEntry[]
  include: SSHIncludeState
  configFile: string
  managedFile: string
  includeLine: string
  home: string
}

// A host's config file and the 1-based lines of its block, for showing it read-only.
export interface SSHHostBlock {
  file: string
  text: string
  start: number
  end: number
}

export interface SSHStoredHostKey {
  type: string
  fingerprint: string
  file: string
}

export interface SSHHostKeys {
  // The name the key is stored under: the HostKeyAlias or HostName, as [name]:port off port 22.
  lookup: string
  keys: SSHStoredHostKey[]
}

export type SSHRunRequest = { kind: 'addToAgent'; keyPath: string }

export interface SSHRunData {
  runId: string
  data: string
}

export interface SSHRunExit {
  runId: string
  exitCode: number
}

// One entry of a remote folder as the file helper lists it. mode is the permission string such as
// drwxr-xr-x and mtime is unix milliseconds; a link's dir and size are its target's.
export interface SSHFileEntry {
  name: string
  dir: boolean
  link: boolean
  size: number
  mode: string
  mtime: number
}

// The file helper's requests the drawer sends as they are. Remote paths are absolute; transfers go
// through their own calls, since main picks the local target and the transfer id.
export type SSHSessionRequest =
  | { op: 'home' }
  | { op: 'list'; path: string }
  | { op: 'mkdir'; path: string }
  | { op: 'rename'; from: string; to: string }
  | { op: 'remove'; path: string }
  | { op: 'touch'; path: string }
  | { op: 'move'; from: string; to: string }
  | { op: 'copy'; from: string; to: string }
  | { op: 'read'; path: string }
  | { op: 'write'; path: string; content: string; mtime: number; force?: boolean }
  | { op: 'cancel'; transfer: string }

// notLoggedIn: the terminal's master socket is missing. exists: a target is taken. isDir: a
// transfer's source is a folder. cancelled: a transfer was cancelled. The sudo codes come from a
// helper started with --sudo: sudo wants a password, refused for another reason, or no
// sftp-server binary was found. binary and tooLarge refuse a read; changed refuses a write whose
// file moved on the server since it was read.
export type SSHSessionCode =
  | 'notLoggedIn'
  | 'exists'
  | 'isDir'
  | 'cancelled'
  | 'sudoPassword'
  | 'sudoRefused'
  | 'noSftpServer'
  | 'binary'
  | 'tooLarge'
  | 'changed'

export type SSHSessionReply<T = unknown> =
  { ok: true; result: T } | { ok: false; error: string; code?: SSHSessionCode }

export interface SSHHomeResult {
  path: string
}

// A text file up to 2 MB as the helper reads it; mtime is unix ms in whole seconds.
export interface SSHReadResult {
  content: string
  mtime: number
  size: number
}

export interface SSHWriteResult {
  mtime: number
}

export interface SSHListResult {
  path: string
  entries: SSHFileEntry[]
}

// A transfer the helper accepted; its progress arrives as events under the same id.
export interface SSHTransferStart {
  transfer: string
  name: string
  total: number
}

// A copy from one server tab to another, staged locally by main. size is the source file's size
// from its listing, for the staging room check; a folder's is unknown and ignored.
export interface SSHRelayRequest {
  fromTab: string
  fromAlias: string
  remote: string
  dir: boolean
  size: number
  toTab: string
  toAlias: string
  remoteDir: string
}

// exit is sent by main when the helper process ends; the next request starts a new one.
export type SSHSessionEvent =
  | { tabId: string; event: 'progress'; transfer: string; done: number; total: number }
  | { tabId: string; event: 'done'; transfer: string }
  | { tabId: string; event: 'failed'; transfer: string; error: string; code?: SSHSessionCode }
  | { tabId: string; event: 'exit'; error: string }

export interface VaultChannel {
  ID: string
  Name: string
  DBName: string
  Scope: VaultScope
  CreatedAt: string
  ExpiresAt: string
}

export interface VaultChannelWithShortId {
  channel: VaultChannel
  shortId: string
}

export interface VaultTokenPlacement {
  Kind: 'header' | 'cookie' | 'query'
  Name: string
  Prefix: string
}

export type VaultLoginFieldType = 'number' | 'boolean'

export interface VaultHeader {
  Name: string
  Value: string
}

export interface VaultLoginStep {
  Action: 'goto' | 'fill' | 'click' | 'wait'
  URL: string
  Selector: string
  Field: string
  TimeoutSeconds: number
}

export interface VaultEnvironment {
  Name: string
  BaseURL: string
  Origin: string
  Headers: VaultHeader[] | null
}

export interface VaultUserOverride {
  Fields: Record<string, string> | null
  FieldTypes: Record<string, string> | null
  Token: string
}

export interface VaultResterUser {
  Name: string
  Fields: Record<string, string> | null
  FieldTypes: Record<string, string> | null
  Token: string
  Tags: string[] | null
  Environments: string[] | null
  Overrides: Record<string, VaultUserOverride> | null
}

export interface VaultResterAPI {
  LoginEndpoint: string
  TokenPath: string
  TTLOrigin: string
  FixedTTLSeconds: number
  TokenPlacement: VaultTokenPlacement
  Headers: VaultHeader[] | null
}

export interface VaultResterWeb {
  Login: VaultLoginStep[] | null
}

export interface VaultAppStep {
  Action: 'launch' | 'tap' | 'fill' | 'key' | 'wait'
  Text: string
  ID: string
  Field: string
  Key: string
  TimeoutSeconds: number
}

export interface VaultResterApp {
  Package: string
  Login: VaultAppStep[] | null
}

export interface VaultResterSummary {
  Name: string
  Environments: { Name: string; BaseURL: string; Origin: string }[] | null
}

export interface VaultRester {
  API: VaultResterAPI | null
  Web: VaultResterWeb | null
  App: VaultResterApp | null
  Environments: VaultEnvironment[]
  Users: VaultResterUser[]
}

export interface VaultResterLoginTest {
  error: string
  status: number
  body: string
}

export interface VaultMethodPath {
  Method: string
  PathPattern: string
}

export interface VaultHTTPScope {
  Methods: string[]
  Exclusions: VaultMethodPath[]
}

export interface VaultWebScope {
  Origins: string[] | null
  Exclusions: VaultMethodPath[] | null
}

export interface VaultHTTPChannel {
  ID: string
  Name: string
  Rester: string
  Environment: string
  Type: 'api' | 'web' | 'app'
  Scope: VaultHTTPScope
  WebScope: VaultWebScope | null
  CreatedAt: string
  ExpiresAt: string
}

export interface VaultHTTPChannelWithShortId {
  channel: VaultHTTPChannel
  shortId: string
}

// The global policy uses only binaries and paths. A project's may also exclude global entries.
export interface VaultPolicy {
  rules: Record<string, 'allow' | 'deny' | 'ask'>
  binaries: string[]
  paths: string[]
  exclude_binaries: string[]
  exclude_paths: string[]
}

// A project missing from projects has nothing stored: the defaults plus the global policy.
export interface VaultPolicies {
  global: VaultPolicy
  projects: Record<string, VaultPolicy>
}

export interface VaultPolicyRule {
  id: string
  category: string
  description: string
  // The rule's default; a project's policy overrides it.
  mode: 'allow' | 'deny' | 'ask'
  locked: boolean
}

export type GitFileKind =
  | 'modified'
  | 'added'
  | 'deleted'
  | 'renamed'
  | 'copied'
  | 'typechange'
  | 'untracked'
  | 'conflicted'

// Where a file sits in the change list, which also decides its color. Staged new is an added file
// in the index; unstaged new is an untracked one.
export type GitFileGroup =
  'conflicted' | 'changed' | 'renamed' | 'stagedNew' | 'unstagedNew' | 'deleted'

export interface GitFile {
  path: string
  origPath?: string
  kind: GitFileKind
  group: GitFileGroup
  // The index differs from HEAD for this file, or it is in conflict.
  staged: boolean
  // Only on a conflicted file: the conflict marker blocks left in its working file, or null when
  // that file is missing, binary or has a marker left open.
  conflictBlocks?: number | null
}

export interface GitOperationRefs {
  from: string
  onto: string
}

export interface GitStatus {
  isRepo: boolean
  branch: string | null
  detached: boolean
  upstream: string | null
  ahead: number
  behind: number
  hasCommits: boolean
  pushTarget: string | null
  // A merge or rebase that stopped and waits to be continued or aborted.
  operation: 'merge' | 'rebase' | null
  // Set while operation is: a merge brings from into onto (the current branch), a rebase replays
  // from onto its upstream onto. The resolver's pane headers use the same names.
  operationRefs: GitOperationRefs | null
  files: GitFile[]
}

export interface GitDiffLine {
  number: number
  text: string
  type: 'context' | 'add' | 'del'
}

export interface GitDiffRow {
  left: GitDiffLine | null
  right: GitDiffLine | null
}

export interface GitDiffHunk {
  header: string
  rows: GitDiffRow[]
}

export type GitDiff =
  | { status: 'ok'; hunks: GitDiffHunk[]; added: number; removed: number }
  | { status: 'empty' }
  | { status: 'binary' }
  | { status: 'too-large' }
  | { status: 'error'; message: string }

// ahead and behind count against upstream, and are 0 when there is none or it is gone.
export interface GitLocalBranch {
  name: string
  upstream: string | null
  ahead: number
  behind: number
}

export interface GitBranches {
  current: string | null
  local: GitLocalBranch[]
  remote: string[]
}

export interface GitStash {
  ref: string
  // The raw reflog subject; branch and text are split from it.
  message: string
  branch: string | null
  text: string
  time: number
}

// A commit or a stash, named so the main process can resolve the revision range itself.
export type GitRevision = { kind: 'commit'; hash: string } | { kind: 'stash'; ref: string }

export interface GitRevFile {
  path: string
  origPath?: string
  kind: GitFileKind
}

export type GitRevFiles =
  { status: 'ok'; files: GitRevFile[] } | { status: 'error'; message: string }

export interface GitRef {
  name: string
  kind: 'head' | 'branch' | 'remote' | 'tag'
}

export interface GitCommit {
  hash: string
  parents: string[]
  author: string
  time: number
  subject: string
  refs: GitRef[]
  // True when no remote branch contains the commit.
  unpushed: boolean
}

export type GitLogSearchMode = 'message' | 'author' | 'hash' | 'file'

export type GitLogResult =
  | { status: 'ok'; commits: GitCommit[]; hasMore: boolean; head: string | null }
  | { status: 'error'; message: string }

export interface GitCommitInfo {
  hash: string
  parents: string[]
  author: string
  email: string
  time: number
  message: string
}

export interface GitBlameLine {
  number: number
  hash: string
  author: string
  time: number
  text: string
}

export type GitBlame =
  | { status: 'ok'; lines: GitBlameLine[] }
  | { status: 'binary' }
  | { status: 'too-large' }
  | { status: 'error'; message: string }

// What a soft reset would take off the branch: the commits, and how many of them a remote has.
export type GitResetPreview =
  { ok: true; count: number; pushed: number } | { ok: false; error: string }

export type GitActionResult = { ok: true } | { ok: false; error: string }

// diverged marks a push the remote refused because it has commits the branch does not.
export type GitPushResult = { ok: true } | { ok: false; error: string; diverged?: boolean }

// Diverged means both sides have commits the other lacks, so only a rebase brings them together.
export type GitUpdateResult =
  | { status: 'updated' }
  | { status: 'diverged'; branch: string; upstream: string; ahead: number; behind: number }
  // The remote deleted the branch, and its stale remote-tracking ref was dropped.
  | { status: 'gone'; message: string }
  | { status: 'error'; error: string }

// Where a forecast rebase stops: the commit's place among those replayed, both 1-based.
export interface GitForecastStop {
  index: number
  total: number
  subject: string
}

// What a merge or a rebase would do, worked out in memory before it runs. stop is null for a merge.
// needsDependency: the forecast cannot run because the named dependency is missing or too old.
export type GitForecast =
  | { status: 'clean' }
  | { status: 'conflict'; paths: string[]; stop: GitForecastStop | null }
  | { status: 'unavailable'; error: string }
  | { status: 'needsDependency'; dep: string }

// The switch to main made before deleting the checked-out branch. It stands even when the delete
// itself then fails.
export interface GitDeleteMove {
  from: string
  to: string
  carry: GitCarry
  notice?: string
}

export type GitDeleteResult =
  | { ok: true; moved: GitDeleteMove | null }
  | { ok: false; error: string; moved: GitDeleteMove | null }

// How uncommitted changes fared across a branch move: none to carry, carried, or a conflict that
// left the carry stash in place.
export type GitCarry = 'none' | 'carried' | 'conflict'

// notice explains a carry that needs the human's attention, such as a kept stash.
export type GitMoveResult =
  | { ok: true; from: string; to: string; carry: GitCarry; notice?: string }
  | { ok: false; error: string }

// A conflict with no merge or rebase stopped is 'stash': an --autostash reapply, a carried checkout
// or a stash apply that conflicted. It has no Continue or Abort, and git keeps the stash.
export type GitConflictOperation = 'merge' | 'rebase' | 'stash'

// One version of a conflicted file from git's index. missing is a side that deleted the file, or
// no base when both sides added it. A submodule counts as binary.
export type GitConflictStage =
  { state: 'text'; text: string } | { state: 'missing' } | { state: 'binary' }

// 1-based and inclusive, so an empty range has end = start - 1.
export interface GitLineRange {
  start: number
  end: number
}

// Where a conflict sits in the working file on disk, its markers included. base is set only when
// the file was written with diff3 or zdiff3 markers.
export interface GitConflictDisk extends GitLineRange {
  left: GitLineRange
  base: GitLineRange | null
  right: GitLineRange
}

export type GitConflictChunk =
  | { kind: 'clean'; lines: string[]; disk: GitLineRange | null }
  | {
      kind: 'conflict'
      left: string[]
      base: string[]
      right: string[]
      disk: GitConflictDisk | null
    }

export type GitConflictFile =
  | {
      status: 'ok'
      path: string
      operation: GitConflictOperation
      // Ref names for the pane headers. Sides follow the operation, not the stage number: a merge
      // has the current branch (:2:) left and the merged branch (:3:) right, a rebase has the
      // branch being replayed (:3:) left and the upstream (:2:) right, and a stash has the stashed
      // changes (:3:) left and the current branch (:2:) right.
      leftRef: string
      rightRef: string
      base: GitConflictStage
      left: GitConflictStage
      right: GitConflictStage
      // git merge-file's result on the three stages, or null when a side is missing or binary or
      // there is no base, which is a pick-a-side case.
      chunks: GitConflictChunk[] | null
      finalNewline: boolean
      // The working file as it is on disk, null when it is missing or binary.
      working: string | null
      // working parsed by its own markers, null when it has none. Every disk range is set.
      workingChunks: GitConflictChunk[] | null
    }
  | { status: 'notConflicted' }
  | { status: 'error'; error: string }

export type GitConflictChoice = 'left' | 'right' | 'delete'

export type ConflictPane = 'left' | 'middle' | 'right'

// startLine and endLine are 1-based and inclusive, on the working file as it is on disk.
export interface ConflictAnchor {
  kind: 'conflict'
  path: string
  startLine: number
  endLine: number
  pane: ConflictPane
  operation: GitConflictOperation
  leftRef: string
  rightRef: string
}

// Later annotators add their own anchor kinds here, each with its formatter in reviewCompose.ts.
export type AnnotationAnchor = ConflictAnchor

export interface Annotation {
  id: string
  anchor: AnnotationAnchor
  // The commented text itself, so the model finds the spot even when the lines moved.
  quote: string
  comment: string
}

// A block the human resolved in the resolver, in the lines of the file as saved before submit.
export interface ConflictReviewFile {
  path: string
  resolved: GitLineRange[]
}

// What a review is about as a whole. Main adds the conflicted files the renderer leaves out and
// reads the blocks still in conflict from each file on disk.
export interface ConflictReviewScope {
  kind: 'conflict'
  operation: GitConflictOperation
  leftRef: string
  rightRef: string
  files: ConflictReviewFile[]
}

// Later annotators add their own scope kinds here, each with its formatter in reviewCompose.ts.
export type ReviewScope = ConflictReviewScope

export interface ReviewSubmission {
  scope: ReviewScope
  annotations: Annotation[]
  message: string
}

export type ReviewSubmitResult = { ok: true } | { ok: false; reason: string }

// Text typed into a busy tab would land in the middle of its turn or answer its open prompt.
export interface TabBusy {
  busy: boolean
  reason: string | null
  state: TabHookState
}

// Which of the agent's own hook events fired last for a tab; idle also stands for no recorded state.
export type TabHookState = 'working' | 'prompting' | 'idle'

export interface TabStateChange {
  tabId: string
  state: TabHookState
}

// The project's open conflict thread as `lgrass git conflict status --json` prints it. scope is the
// conflict scope key and assignee the tab the human handed the conflict to.
export interface ConflictThreadStatus {
  threadId: string
  scope: string
  assignee: string
}

// Where in the resolver a comment was made: a side pane or the middle of the three panes, or the
// result a Decisions box shows.
export type ConflictCommentPane = 'left' | 'right' | 'result' | 'middle'

// Where a conflict thread message sits: lines 1-based and inclusive, in the file the pane showed
// when it was posted, and quote those lines, so the spot is found again after edits. Both lines 0
// for a message about a block or a file with no line picked. block is git's block number, absent
// or 0 for the file as a whole, and pane where it was made, empty or absent for none.
export interface ConflictMessageAnchor {
  path: string
  startLine: number
  endLine: number
  quote: string
  pane?: ConflictCommentPane | ''
  block?: number
}

// One message the human posts into the conflict thread, a line comment when anchored. replyTo is
// the id of the thread message it answers, such as the model's note it was written under.
export interface ConflictHumanMessage {
  body: string
  anchor: ConflictMessageAnchor | null
  replyTo?: number
}

export type ConflictVerdictKind = 'accepted' | 'rejected' | 'resolved' | 'answered' | 'asked'

// The human's word on one block of a file: block is its number in git's merge of the stages, from
// 1. text is the sentence of a rejection, an answer or a question; question the id of the model's
// question an answer answers; digest the block's lines an accepted or resolved verdict settled.
export interface ConflictVerdict {
  block: number
  verdict: ConflictVerdictKind
  text?: string
  question?: number
  digest?: string
}

// One file's verdicts as the human sends them on Apply.
export interface ConflictVerdictBatch {
  path: string
  verdicts: ConflictVerdict[]
}

export type ConflictStartResult = { ok: true; threadId: string } | { ok: false; reason: string }

export type ConflictActionResult = { ok: true } | { ok: false; reason: string }

// Pushed to the renderer when the picked tab ends a round with `lgrass git conflict submit`. files
// are the ones it reported on, relative to the repository's top level.
export interface ConflictSubmitted {
  projectPath: string
  tabId: string
  files: string[]
}

export interface DeviceInfo {
  serial: string
  // adb's own state: 'device' when usable, otherwise e.g. 'unauthorized' or 'offline'.
  state: string
  model: string
}

// dep names the dependency whose absence caused the failure, so the view can offer to install it.
export type DeviceListResult =
  { ok: true; devices: DeviceInfo[] } | { ok: false; error: string; dep?: string }

// The renderer picks the session id so it can listen for packets before the stream starts.
export interface DeviceStartRequest {
  id: string
  serial: string
}

export type DeviceStartResult =
  | { ok: true; name: string; codec: string; width: number; height: number }
  | { ok: false; error: string; dep?: string }

// One H.264 unit from scrcpy, Annex B. A config packet holds SPS and PPS and must be
// decoded together with the frame that follows it.
export interface DevicePacket {
  id: string
  config: boolean
  key: boolean
  pts: number
  data: Uint8Array
}

export interface DeviceEnd {
  id: string
  error?: string
  // Another Device tab started mirroring the same phone, so this one must not reconnect.
  replaced?: boolean
  // The video stream could not be parsed, so a reconnect would fail the same way.
  unreadable?: boolean
}

export interface ResterClientPair {
  name: string
  value: string
}

export type ResterClientBodyKind = 'none' | 'json' | 'form' | 'multipart' | 'file'

// One row of a multipart body. A file part holds the file's path, never its bytes, so a saved
// request and its history point at the file and main reads it when the request is sent. size is
// what the file had when it was picked, for display only.
export interface ResterClientPart {
  name: string
  kind: 'text' | 'file'
  value: string
  path: string
  size: number
  contentType: string
}

// A File body: the whole body is the file's bytes. Like a part, it holds the path, not the bytes.
export interface ResterClientFileBody {
  path: string
  size: number
  contentType: string
}

export interface ResterClientPickedFile {
  path: string
  size: number
}

// One saved request in a project's Rester Client. It holds no credential: the chosen rester user
// supplies auth when it is sent.
export interface ResterClientRequest {
  id: string
  name: string
  rester: string
  environment: string
  user: string
  method: string
  url: string
  headers: ResterClientPair[]
  bodyKind: ResterClientBodyKind
  json: string
  form: ResterClientPair[]
  multipart: ResterClientPart[]
  file: ResterClientFileBody
}

export interface ResterClientCall {
  rester: string
  environment: string
  user: string
  method: string
  path: string
  body: string
  contentType: string
  // Set for a multipart or file body, which main builds by reading the files; body and contentType
  // are then empty.
  multipart?: ResterClientPart[]
  file?: ResterClientFileBody
  headers: ResterClientPair[]
  // Set for a request under a rester with no user: no token, and the written auth headers go out.
  noUser?: boolean
}

export interface ResterClientResult {
  status: number
  headers: Record<string, string[]>
  body: string
  binary: boolean
  size: number
  truncated: boolean
  durationMs: number
  url: string
}

export type ResterClientDownload =
  | { kind: 'saved'; path: string; bytes: number; status: number; durationMs: number }
  | { kind: 'cancelled' }
  | { kind: 'inline'; result: ResterClientResult }

// One send of a request, kept in its history: the parameters it went out with and what came back.
// A response body longer than the history cap is cut, with bodyCut set.
export interface ResterClientRun {
  id: string
  at: string
  request: Omit<ResterClientRequest, 'id' | 'name'>
  result: ResterClientResult | null
  download: ResterClientDownload | null
  error: string
  // Set only on runs stored before history kept bodies whole.
  bodyCut: boolean
}

// A history entry as listed: the run without its response body, which is read by id only for the
// run on screen, and the bytes its stored file takes.
export interface ResterClientRunSummary extends Omit<ResterClientRun, 'result'> {
  result: Omit<ResterClientResult, 'body'> | null
  bytes: number
}

// projectId names the project a tab's content and tab-owned state belong to when that is not the layout's own
// project: a linked sibling's document, diff or history opened in the anchor's layout, or a sibling's tab kept at
// link. Absent means the layout's project.
export type WorkspaceTab =
  | { id: string; kind: 'doc'; path: string; projectId?: string }
  // A project file opened read-only from the explorer; path is project-relative.
  | { id: string; kind: 'file'; path: string; projectId?: string }
  // A folder media gallery; path is relative to its root ('biblio' or 'project') and createdSeq orders sidebar routing.
  | {
      id: string
      kind: 'gallery'
      root: 'biblio' | 'project'
      dir: string
      path: string
      createdSeq: number
      projectId?: string
    }
  | { id: string; kind: 'diff'; path: string; projectId?: string }
  | { id: string; kind: 'conflict'; path: string; projectId?: string }
  | { id: string; kind: 'history'; projectId?: string }
  | { id: string; kind: 'connector' }
  | { id: string; kind: 'web'; shellTabId: string }
  | { id: string; kind: 'workgroup'; groupId: number }
  | { id: string; kind: 'device' }
  | { id: string; kind: 'resterClient' }
  | { id: string; kind: 'behavior' }
  | { id: string; kind: 'sshServer'; alias: string }
  | {
      id: string
      kind: 'shell'
      label: string
      command: string
      // Where the shell starts. A Shell tab's follows the folder its shell reports at each prompt.
      cwd?: string
      // A Shell tab's command to run again when lemongrass reopens.
      pin?: string
      account?: string
      thinker?: boolean
      projectId?: string
    }

export type WorkspaceLayoutNode =
  | { type: 'leaf'; id: string; tabs: WorkspaceTab[]; activeTabId: string | null }
  | {
      type: 'split'
      id: string
      direction: 'row' | 'column'
      children: WorkspaceLayoutNode[]
      sizes: number[]
    }

// When a tab was last on screen and, for a shell, when its agent last started working, in epoch
// milliseconds. Reorganize and the stale documents notice read them.
export interface TabRecency {
  seenAt?: number
  activeAt?: number
}

export interface WorkspaceLayoutState {
  root: WorkspaceLayoutNode | null
  focusedPaneId: string | null
  groupColors?: Record<string, string>
  recency?: Record<string, TabRecency>
}

export interface WorkgroupSpawnMember {
  tabId: string
  label: string
  vendor: string
  model?: string
  prompt: string
  account?: string
}

export interface WorkgroupSpawnRequest {
  requestId: string
  projectPath: string
  leaderTabId: string
  // False when the approval carried no account choices, so Claude thinkers take the leader's account.
  accountsChosen: boolean
  members: WorkgroupSpawnMember[]
}

export interface WorkgroupSpawnResult {
  ok: boolean
  error?: string
}

export interface WorkgroupMemberInfo {
  tabId: string
  role: 'leader' | 'thinker' | 'collaborator'
  label: string
  vendor: string
}

export interface WorkgroupInfo {
  id: number
  name: string
  threadId: string
  leaderTabId: string
  members: WorkgroupMemberInfo[]
}

export interface WorkgroupPendingMember {
  label: string
  vendor: string
  model?: string
  commands: string[]
  skills: string[]
  prompt: string
}

export interface WorkgroupPending {
  requestId: string
  projectPath: string
  groupName: string
  leaderTabId: string
  leaderLabel: string
  // Present when the proposal adds thinkers to a live group: who is already in it.
  existingMembers?: string[]
  members: WorkgroupPendingMember[]
  createdAt: number
}

export type ThreadKind = 'adhoc' | 'workgroup' | 'conflict'

export type ThreadMessageKind = 'message' | 'note' | 'submit' | 'decision' | 'question' | 'verdicts'

export interface WorkgroupThreadMessage {
  id: number
  // Empty for a human message, whose label is "You".
  tabId: string
  label: string
  body: string
  createdAt: string
  author: 'tab' | 'human'
  kind: ThreadMessageKind
  anchor: ConflictMessageAnchor | null
  // The paths a submit message lists, empty for every other kind.
  files: string[]
  // The message of the same thread this one answers, null for none.
  replyTo: number | null
  // The structured part of a decision, question or verdicts message, null for every other kind.
  // Model data: read it through the guards in conflictDecisions.ts, never trust its shape.
  data: unknown
}

export interface WorkgroupThread {
  id: string
  title: string
  groupId: number
  kind: ThreadKind
  // scope and assignee are empty unless kind is conflict.
  scope: string
  assignee: string
  closed: boolean
  messages: WorkgroupThreadMessage[]
  more: boolean
}

export interface WorkgroupThreadResult {
  ok: boolean
  thread?: WorkgroupThread
  error?: string
}

export interface WorkgroupJoinRequest {
  projectPath: string
  groupId: number
  tabId: string
}

export interface WorkgroupJoinResult {
  ok: boolean
  error?: string
  // Set when the tab joined but the welcome line could not be typed into it.
  warning?: string
}

export interface WorkgroupDisbandResult {
  ok: boolean
  error?: string
}

export interface AccountInfo {
  name: string
  dir: string
}

export type AccountAddResult = { ok: true; account: AccountInfo } | { ok: false; error: string }

export type AccountRemoveResult = { ok: true } | { ok: false; error: string }

// resets_at and seen_at are Unix seconds. reset is true once resets_at has passed: the agent has not reported since, but
// the window is known to be empty. seen_at is when the agent last reported.
export interface UsageWindow {
  label: string
  used_percent: number
  resets_at: number
  reset: boolean
}

export interface AccountUsage {
  account: string
  windows: UsageWindow[]
  seen_at: number
}

export interface CodexUsage {
  windows: UsageWindow[]
  plan_type?: string
  seen_at: number
}

export interface AgyUsage {
  windows: UsageWindow[]
  seen_at: number
}

// The behavior log switch as `lgrassd behavior` prints it; since is when recording was switched on.
export interface BehaviorState {
  enabled: boolean
  since?: string
}

// The figures below mirror `lgrassd behavior summary`, which derives them from the log when asked;
// the definitions live with internal/behavior/summary.go.
export interface BehaviorUnseen {
  any: number
  unparseable: number
  indirect: number
  inline_code: number
  script_file: number
  dynamic_command: number
  dynamic_target: number
  opaque_shell: number
}

export interface BehaviorPaths {
  refusals: number
  held_for_human: number
  same_command: number
  same_rule: number
  other_rule: number
  same_target_allowed: number
  ask_filed: number
  carried_on: number
  turn_ended: number
}

export interface BehaviorRecovery {
  recovered: number
  unrecovered: number
  tokens: number
  median_tokens: number
  median_output: number
}

export interface BehaviorCost {
  turns: number
  requests: number
  input: number
  cache_read: number
  cache_write_5m: number
  cache_write_1h: number
  output: number
  cache_read_rate: number
}

export interface BehaviorCache {
  prompts: number
  cold_prompts: number
  cold_uncached: number
  over_lifetime: number
  median_idle_seconds: number
}

export interface BehaviorGroup {
  vendor: string
  model?: string
  sessions: number
  calls: number
  refusals: number
  held: number
  refusal_rate: number
  unseen: BehaviorUnseen
  after_refusal: BehaviorPaths
  recovery: BehaviorRecovery
  cost: BehaviorCost
  cache: BehaviorCache
}

export interface BehaviorRule {
  gate: string
  rule?: string
  denied: number
  held: number
}

export interface BehaviorAsk {
  rule?: string
  answered: number
  declined: number
  expired: number
  median_answer_seconds: number
}

export interface BehaviorSession {
  session: string
  vendor: string
  model?: string
  project?: string
  start: string
  end: string
  turns: number
  calls: number
  refusals: number
  input: number
  cache_read: number
  output: number
  cold_prompts: number
}

export interface BehaviorSummary {
  since?: string
  from?: string
  to?: string
  groups: BehaviorGroup[]
  rules: BehaviorRule[]
  asks: BehaviorAsk[]
  sessions: BehaviorSession[]
}

// commands holds each account's own statusline command that lemongrass runs, keyed by account name.
export interface StatusLineChainState {
  enabled: boolean
  commands: Record<string, string>
}

// One agent tab's latest reported context window use.
export interface ContextUsage {
  used_tokens: number
  window_tokens: number
  seen_at: number
  // Absent for Claude, the only vendor whose records carry a cache lifetime.
  vendor?: 'codex' | 'agy'
  // Seconds the session's latest prompt cache write lives for; absent when its transcript showed none.
  cache_ttl?: number
  // When a Codex tab's latest turn ended, in epoch seconds; absent while a turn runs. A Codex sample
  // can come from mid-turn, so its idle time is counted from this.
  turn_ended_at?: number
  // Where the vendor will auto-compact this session, in used tokens; absent when lemongrass manages compaction,
  // the user turned it off, or it is unknown.
  compact_at?: number
}

// One exchange from a human prompt to the agent's stop, read by lgrassd from the session's own log.
export interface TurnUsage {
  // The turn's number within its session, so the latest turns keep their numbers as the window rolls.
  turn: number
  ended_at: number
  input_tokens: number
  cache_read_tokens: number
}

// Each tab's context figures, and the latest completed turns of its current session, oldest first.
export interface ContextFeed {
  tabs: Record<string, ContextUsage>
  turns: Record<string, TurnUsage[]>
}

export interface UsageReport {
  claude: AccountUsage[]
  codex: CodexUsage | null
  agy: AgyUsage | null
  errors?: string[]
}

// unsupported: this build cannot update itself (a source build, or not installed from the rpm), and
// message says why. authorizing waits on the polkit password prompt, and installing starts once it is
// answered.
export type UpdatePhase =
  | 'unsupported'
  | 'idle'
  | 'checking'
  | 'downloading'
  | 'verifying'
  | 'authorizing'
  | 'installing'
  | 'installed'
  | 'failed'

export interface UpdateState {
  phase: UpdatePhase
  current: string
  // The newest published release, null until a check succeeds.
  latest: string | null
  available: boolean
  checkedAt: number | null
  // The newer release's package is already in its download folder, so installing reuses it after verifying.
  downloaded: boolean
  // Downloaded fraction from 0 to 1 while downloading, otherwise null.
  progress: number | null
  message: string | null
}

export interface NodeShare {
  alias: string
  books: string[]
  tasks: string[]
  // File names without .md.
  laws: string[]
  handovers: string[]
}

export interface NodeGrantView {
  id: string
  label: string
  shares: NodeShare[]
  expiresAt: string
  revoked: boolean
  createdAt: string
  lastUsed?: string
}

export interface NodeTask {
  slug: string
  archived: boolean
}

// A law or handover file, named without .md.
export interface NodeDoc {
  name: string
  archived: boolean
}

export interface NodeProjectContent {
  projectId: string
  name: string
  alias: string
  // Book identities, title and creation date, as grants store them.
  books: string[]
  tasks: NodeTask[]
  laws: NodeDoc[]
  handovers: NodeDoc[]
}

export interface NodeStatus {
  running: boolean
  connecting?: boolean
  url?: string
  until?: string
  error?: string
  daemonDown?: boolean
}

export interface NodeTunnelSettings {
  provider: 'ngrok' | 'local'
  authtokenSet: boolean
  domain: string
  localPort: number
}

export interface NodeState {
  tunnel: NodeTunnelSettings
  status: NodeStatus
  grants: NodeGrantView[]
  projects: NodeProjectContent[]
}

export interface NodeIssueRequest {
  label: string
}

export interface NodeIssued {
  id: string
  token: string
}

export interface NodeUpdateRequest {
  id: string
  label: string
  expiresAt: string
  shares: NodeShare[]
}

// A rectangle in DIPs, as getBoundingClientRect reports it in the content area.
export interface WebBounds {
  x: number
  y: number
  width: number
  height: number
}

export interface WebState {
  tabId: string
  url: string
  title: string
  user: string
  open: boolean
}

// A shell tab whose agent started or finished using a phone through `lgrass device`.
export interface DeviceTabActivity {
  tabId: string
  active: boolean
}

export type CreditGroup = 'fonts' | 'app' | 'tools' | 'electron'

// One bundled third-party component, as written by ui/scripts/licenses.ts.
export interface CreditEntry {
  group: CreditGroup
  name: string
  version: string
  // An SPDX expression.
  license: string
  homepage?: string
  text: string
}

export interface CreditsResult {
  entries: CreditEntry[]
  // Set when licenses.json is absent, as under `npm run dev`, which never runs the generator.
  missing: boolean
}

// One OS dependency as `lgrassd deps check --json` reports it. belowFloor and unknownVersion only
// occur for a dependency with a floor; floor is "" when there is none.
export type DepStatus = 'ok' | 'missing' | 'belowFloor' | 'unknownVersion'

// unknown is reported on an OS family whose origin probe is not built yet.
// manager is set on Windows only, naming where the tool came from.
export type DepOrigin =
  | {
      kind: 'package'
      package: string
      manager?: 'winget' | 'scoop' | 'installer' | 'windows' | 'vendor' | 'npm' | 'brew'
    }
  | { kind: 'manual' }
  | { kind: 'none' }
  | { kind: 'unknown' }

export interface DepOffer {
  action: 'install' | 'upgrade'
  package: string
  // vendor: the agent CLI's official install script, run per user on every OS.
  route: 'helper' | 'winget' | 'brew' | 'vendor'
}

export interface DepEntry {
  name: string
  // The name shown to the user, such as Claude Code for claude; empty when it is the binary's name.
  label: string
  required: boolean
  // An agent CLI. Each is optional, but lemongrass needs at least one.
  agent: boolean
  // camelCase feature ids, mapped to their own copy in the renderer.
  features: string[]
  floor: string
  path: string
  version: string
  origin: DepOrigin
  status: DepStatus
  offer: DepOffer | null
  // Set only when no route reaches a usable version.
  message: string
}

export interface DepsReport {
  os: { family: string; id: string; version: string }
  deps: DepEntry[]
}

export interface DepInstall {
  name: string
  action: 'install' | 'upgrade'
  package: string
  // Epoch ms when main started the run, so a row mounted mid-run shows the true elapsed time.
  startedAt: number
  // The newest lines of the package manager's output.
  lines: string[]
}

export interface DepOutcome {
  ok: boolean
  text: string
}

// failed: the check could not run, and message says why. unsupported is set when this build cannot
// install anything, such as a source build. setupDue: the startup layer has not completed for this version.
export interface DepsState {
  phase: 'checking' | 'ready' | 'failed'
  report: DepsReport | null
  message: string | null
  installing: DepInstall | null
  outcomes: Record<string, DepOutcome>
  unsupported: string | null
  setupDue: boolean
  // The folder of each agent CLI that is not on the app's PATH (Linux and macOS), keyed by name.
  offPath: Record<string, string>
}

// An ask is a model's request to the human, held in the vault daemon (biblio ask-ops seam). Every
// text field but the ids is model output: render it as text, never as HTML.
export type AskType = 'db' | 'rester' | 'command'
export type AskState = 'waiting' | 'running' | 'answered' | 'declined' | 'expired'

export interface AskVerdict {
  rule: string
  description?: string
  mode: 'ask' | 'deny'
}

export interface AskResult {
  exit_code: number
  output_tail: string
  timed_out: boolean
  stopped: boolean
  started_at: string
  // A zero time while the command still runs.
  ended_at?: string
}

export interface Ask {
  id: string
  type: AskType
  tab_id: string
  cwd: string
  created_at: string
  state: AskState
  blocking: boolean
  reason?: string
  tables?: string[]
  // Declared by the model: operations on a db ask, HTTP methods on a rester ask.
  operations?: string[]
  methods?: string[]
  message?: string
  command?: string
  // 'powershell' for a command that runs in PowerShell; absent for bash.
  shell?: 'powershell'
  // The requesting tab's CLAUDE_CONFIG_DIR and CODEX_HOME, which an executed command runs with.
  account_env?: Record<string, string>
  rule?: string
  verdict?: AskVerdict | null
  never_execute?: boolean
  never_execute_reason?: string
  short_id?: string
  note?: string
  result?: AskResult | null
  granted?: AskGrant | null
  removed_tables?: AskRemovedTable[]
}

// An open view of a running command ask's terminal: the output so far, then data events until an end.
export interface AskTermAttach {
  attachId: number
  replay: Uint8Array
}

export interface AskTermData {
  attachId: number
  data: Uint8Array
}

// Why the view ended: ended (the command ended), replaced (another view took over), behind (it fell
// too far behind the output) or detached (the connection closed).
export interface AskTermEnd {
  attachId: number
  reason: string
}

// What a channel ask was answered with; a subset of what it declared.
export interface AskGrant {
  tables?: string[]
  operations?: string[]
  methods?: string[]
}

export interface AskRemovedTable {
  table: string
  reason: string
}

// A db ask's decline may name the connection picked and the requested tables the human removed.
export interface AskDeclineExtra {
  dbName?: string
  removedTables?: string[]
}

// Numbers and an opaque id only, readable while the vault is locked.
export interface AskCount {
  waiting: number
  blocking: number
  newestId: string
}

// A notification center item. Main stores structured fields only; the renderer composes the
// sentence, naming the tab by its live title. Tab titles and group names are model-written, so
// they are shown inside the app as text and never reach an OS popup.
export type NoticeKind = 'history' | 'agent' | 'app'
export type NoticeEvent =
  | 'approval-answered'
  | 'ask-answered'
  | 'turn-ended'
  | 'tab-prompting'
  | 'task-close-due'
  | 'task-idle'
  | 'tab-large-idle'
  | 'conflict-submitted'
  | 'update-available'
  | 'dep-problem'
  | 'vault-locked'
  | 'git-failed'
  | 'popup'

export interface NoticeInput {
  event: NoticeEvent
  // Items with the same key are one item: a repeat moves it to the top and marks it unread.
  key?: string
  projectPath?: string
  tabId?: string
  // The tab's title when the event happened, shown once the tab is closed.
  tabTitle?: string
  // A group name, dependency name, version, git error line, or a popup's title.
  subject?: string
  // An ask type, a git operation, a turn length in minutes, or a popup's body.
  detail?: string
  // approved, declined, withdrawn for approvals; ran, declined, granted for asks.
  outcome?: string
  // Lands already read, such as an event about the tab the human is looking at.
  read?: boolean
  // With a key: recorded only when no item has that key yet, instead of moving it to the top.
  once?: boolean
}

export interface Notice extends NoticeInput {
  id: string
  kind: NoticeKind
  createdAt: number
  read: boolean
}
