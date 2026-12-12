// Hand-written bindings for the Hub service (cmd/repohub-gui/hub.go).
// IDs are registered via application.RegisterBindingMethodID, so they are
// stable. When convenient, regenerate real bindings with:
//   wails3 generate bindings -d frontend/wailsjs
// The Go binary serves the wails runtime at /wails/runtime.js. Vite must
// not try to bundle it (it does not exist at build time), so we load it
// lazily with @vite-ignore; in dev, vite.config proxies /wails to the
// wails dev server.
async function loadCall(): Promise<{ ByID(id: number, ...args: unknown[]): Promise<unknown> }> {
  // @ts-ignore - vite leaves this dynamic import untouched
  const mod = await import(/* @vite-ignore */ "/wails/runtime.js");
  return (mod as any).Call;
}

let callP: Promise<{ ByID(id: number, ...args: unknown[]): Promise<unknown> }> | null = null;
function byId(id: number, ...args: unknown[]): Promise<unknown> {
  if (!callP) callP = loadCall();
  return callP.then((Call) => Call.ByID(id, ...args));
}

export interface Repo {
  id: number;
  path: string;
  name: string;
  kind: string;
  tags: string[];
  upstream: string;
  remoteUrl: string;
  addedAt: string;
  lastScanAt: string;
  archived: boolean;
}

export const Hub = {
  Dashboard: () => byId(1000) as Promise<DashboardData>,
  ListRepos: () => byId(1001) as Promise<Repo[]>,
  AddRepo: (path: string) => byId(1002, path) as Promise<Repo>,
  RemoveRepo: (id: number) => byId(1003, id) as Promise<void>,
  ScanFolders: () => byId(1004) as Promise<ScanResult>,
  ScanPath: (path: string) => byId(1035, path) as Promise<ScanResult>,
  RepoDetail: (id: number) => byId(1005, id) as Promise<Detail>,
  Tree: (id: number, dir: string) => byId(1006, id, dir) as Promise<TreeEntry[]>,
  FileContent: (id: number, path: string) => byId(1007, id, path) as Promise<FileData>,
  Commits: (id: number, ref: string, limit: number) => byId(1008, id, ref, limit) as Promise<CommitRow[]>,
  WorkingDiff: (id: number) => byId(1009, id) as Promise<DiffResult>,
  Diff: (id: number, from: string, to: string) => byId(1010, id, from, to) as Promise<DiffResult>,
  Deps: (id: number) => byId(1011, id) as Promise<Manifest[]>,
  PRList: (id: number, status: string) => byId(1012, id, status) as Promise<PR[]>,
  CreatePR: (id: number, base: string, head: string, title: string, description: string) =>
    byId(1013, id, base, head, title, description) as Promise<PR>,
  PRView: (prId: number) => byId(1014, prId) as Promise<PRView>,
  MergePR: (prId: number) => byId(1015, prId) as Promise<PRView>,
  ForkStatus: (id: number) => byId(1016, id) as Promise<ForkStatus>,
  FetchRepo: (id: number) => byId(1017, id) as Promise<ForkStatus>,
  Incoming: (id: number) => byId(1018, id) as Promise<IncomingView>,
  SyncState: (id: number) => byId(1019, id) as Promise<SyncState>,
  RunSync: (id: number) => byId(1020, id) as Promise<SyncState>,
  SyncConflicts: (id: number) => byId(1021, id) as Promise<string[]>,
  AbortSync: (id: number) => byId(1022, id) as Promise<void>,
  MergeSync: (id: number) => byId(1023, id) as Promise<void>,
  TaskDefs: (id: number) => byId(1024, id) as Promise<TaskDef[]>,
  RunTask: (id: number, name: string) => byId(1025, id, name) as Promise<Run>,
  TaskRuns: () => byId(1026) as Promise<Run[]>,
  TaskLog: (runId: string) => byId(1027, runId) as Promise<string>,
  StopTask: (runId: string) => byId(1028, runId) as Promise<void>,
  GetSettings: () => byId(1029) as Promise<SettingsView>,
  SaveSettings: (s: SettingsView) => byId(1030, s) as Promise<void>,
  NetStatus: () => byId(1031) as Promise<NetStatus>,
  ServerInfo: () => byId(1032) as Promise<ServerView>,
  StartServer: () => byId(1033) as Promise<ServerView>,
  StopServer: () => byId(1034) as Promise<void>,
};

// ---- payload types (mirror the Go structs) ----

export interface Snapshot {
  languages: { name: string; bytes: number; percent: number }[];
  totalBytes: number;
  gitDirBytes: number;
  sizeBytes: number;
  fileCount: number;
  lineCount: number;
  branchCount: number;
  commitCount: number;
  largestFiles: { path: string; size: number }[];
  clean: boolean;
  stagedFiles: number;
  dirtyFiles: number;
  untracked: number;
  aheadBehind: { ahead: number; behind: number } | null;
}

export interface RepoRow {
  repo: Repo;
  snapshot: Snapshot | null;
  ahead: number;
  behind: number;
  hasRemote: boolean;
}

export interface DashboardData {
  repoCount: number;
  diskBytes: number;
  dirtyRepos: number;
  behindRepos: number;
  openPrs: number;
  runningTasks: number;
  net: NetStatus;
  rows: RepoRow[];
}

export interface NetStatus {
  online: boolean;
  kind: string;
  checkedAt: string;
  interfaceName?: string;
}

export interface ScanResult {
  added: Repo[];
  skipped: number;
}

export interface Detail {
  repo: Repo;
  snapshot: Snapshot | null;
  branches: { name: string; hash: string; isHead: boolean; updated: string }[];
  branch: string;
  upstream: string;
  ahead: number;
  behind: number;
  hasRemote: boolean;
  isFork: boolean;
  openPrs: number;
  dirty: number;
}

export interface TreeEntry {
  name: string;
  path: string;
  isDir: boolean;
  size: number;
}

export interface FileData {
  path: string;
  content: string;
  language: string;
}

export interface CommitRow {
  hash: string;
  short: string;
  subject: string;
  author: string;
  when: string;
  isMerge: boolean;
  parents: string[];
}

export interface DiffResult {
  mode: string;
  text: string;
  stat: string;
}

export interface Dependency {
  name: string;
  version: string;
  scope: string;
}

export interface Manifest {
  type: string;
  path: string;
  projectName: string;
  dependencies: Dependency[];
  error?: string;
}

export interface PR {
  id: number;
  repoId: number;
  base: string;
  compare: string;
  title: string;
  notes: string;
  status: string;
  mergeCommit: string;
  createdAt: string;
  updatedAt: string;
  comments: { id: number; body: string; createdAt: string }[];
}

export interface PRView {
  pr: PR;
  mergeability: string;
  conflictFiles: string[];
  diffText: string;
  repoPath: string;
}

export interface ForkStatus {
  repoPath: string;
  upstreamUrl: string;
  upstreamRef: string;
  fetched: boolean;
  lastFetch: string;
  localBranch: string;
  syncBranch: string;
  syncExists: boolean;
  ahead: number;
  behind: number;
  diverged: boolean;
  localEdits: boolean;
  dirtyFiles: string[];
  canSync: boolean;
  blockReason?: string;
  offlineStale: boolean;
}

export interface IncomingView {
  commits: { hash: string; shortHash: string; subject: string; authorName: string; when: string }[];
  stat: string;
}

export interface SyncState {
  syncBranch: string;
  syncExists: boolean;
  upstream: string;
  localBranch: string;
  ahead: number;
  behind: number;
  diverged: boolean;
  canSync: boolean;
  clean: boolean;
  dirtyFiles: number;
  blockReason?: string;
  lastFetch?: string;
  offlineStale: boolean;
}

export interface TaskDef {
  name: string;
  command: string;
  cwd?: string;
  env?: Record<string, string>;
  artifacts?: string[];
}

export interface Run {
  id: string;
  taskName: string;
  repoPath: string;
  command: string;
  state: string;
  exitCode: number;
  err?: string;
  startedAt: string;
  finishedAt?: string;
  logPath: string;
  artifacts: { path: string; size: number }[];
}

export interface SettingsView {
  scanFolders: string[];
  gitPath: string;
  ghPath: string;
  gradlePath: string;
  wifiDepth: number;
  cellularDepth: number;
  serverBind: string;
  autoSync: boolean;
}

export interface ServerView {
  running: boolean;
  bind: string;
  lanUrl: string;
  code: string;
}
