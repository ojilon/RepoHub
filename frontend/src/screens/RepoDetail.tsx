import { useEffect, useState } from "react";
import { Hub, Detail, CommitRow, TreeEntry, Manifest } from "../wails/hub";
import { Badge, Btn, Card, ErrorMsg, Loading, fmtBytes, fmtTime } from "../components";
import { navigate } from "../App";

const TABS = ["overview", "branches", "commits", "tree", "deps"];

export default function RepoDetail({ id, tab }: { id: number; tab: string }) {
  const [detail, setDetail] = useState<Detail | null>(null);
  const [err, setErr] = useState<string | null>(null);

  const load = () =>
    Hub.RepoDetail(id)
      .then((d) => { setDetail(d); setErr(null); })
      .catch((e) => setErr(String(e)));
  useEffect(() => { load(); }, [id]);

  if (!detail && !err) return <Loading what="repository" />;
  if (err && !detail) return <ErrorMsg err={err} />;

  const d = detail!;
  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="text-xl font-bold">{d.repo.name}</h1>
        <Badge>{d.repo.kind}</Badge>
        {d.isFork && <Badge kind="info">fork</Badge>}
        {d.dirty > 0 && <Badge kind="warn">{d.dirty} dirty</Badge>}
        {d.openPrs > 0 && <Badge kind="open">{d.openPrs} open PRs</Badge>}
        {d.hasRemote && d.behind > 0 && <Badge kind="info">{d.behind} behind {d.upstream}</Badge>}
        <div className="ml-auto flex gap-2">
          <Btn onClick={() => navigate(`#/diff/${id}`)}>Diffs</Btn>
          <Btn onClick={() => navigate(`#/sync/${id}`)}>Sync</Btn>
          <Btn onClick={() => navigate(`#/prs/${id}`)}>PRs</Btn>
          <Btn onClick={() => navigate(`#/tasks/${id}`)}>Tasks</Btn>
          <Btn onClick={load}>Refresh</Btn>
        </div>
      </div>
      <div className="text-xs text-zinc-500">{d.repo.path} · branch <span className="text-zinc-300">{d.branch || "?"}</span></div>
      <ErrorMsg err={err} />

      <div className="flex gap-1 border-b border-zinc-800">
        {TABS.map((t) => (
          <button
            key={t}
            onClick={() => navigate(`#/repo/${id}/${t}`)}
            className={`px-4 py-2 text-sm capitalize ${
              tab === t ? "border-b-2 border-sky-500 text-zinc-100" : "text-zinc-500 hover:text-zinc-300"
            }`}
          >
            {t}
          </button>
        ))}
      </div>

      {tab === "overview" && <Overview d={d} />}
      {tab === "branches" && <Branches d={d} />}
      {tab === "commits" && <Commits id={id} d={d} />}
      {tab === "tree" && <Tree id={id} />}
      {tab === "deps" && <Deps id={id} />}
    </div>
  );
}

function Overview({ d }: { d: Detail }) {
  const s = d.snapshot;
  return (
    <div className="grid grid-cols-2 gap-4 md:grid-cols-4">
      <Stat label="Disk" value={s ? fmtBytes(s.sizeBytes + s.gitDirBytes) : "-"} />
      <Stat label="Files / lines" value={s ? `${s.fileCount} / ${s.lineCount.toLocaleString()}` : "-"} />
      <Stat label="Commits" value={s ? String(s.commitCount) : "-"} />
      <Stat label="Branches" value={String(d.branches.length)} />
      <div className="col-span-2 md:col-span-4">
        <Card title="Languages">
          <div className="space-y-1">
            {(s?.languages || []).map((l) => (
              <div key={l.name} className="flex items-center gap-3 text-sm">
                <span className="w-24 text-zinc-400">{l.name}</span>
                <div className="h-3 flex-1 overflow-hidden rounded bg-zinc-800">
                  <div className="h-full bg-sky-600" style={{ width: `${Math.max(2, l.percent)}%` }} />
                </div>
                <span className="w-24 text-right text-zinc-500">{fmtBytes(l.bytes)} · {Math.round(l.percent)}%</span>
              </div>
            ))}
            {!s?.languages?.length && <div className="text-sm text-zinc-500">No language data yet.</div>}
          </div>
        </Card>
      </div>
      {s && !s.clean && (
        <div className="col-span-2 md:col-span-4">
          <Card title="Working tree">
            <div className="text-sm text-zinc-400">
              {s.stagedFiles} staged · {s.dirtyFiles} modified · {s.untracked} untracked —{" "}
              <button className="text-sky-400 hover:underline" onClick={() => navigate(`#/diff/${d.repo.id}`)}>
                view diff
              </button>
            </div>
          </Card>
        </div>
      )}
    </div>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-lg border border-zinc-800 bg-zinc-900/60 p-4">
      <div className="text-xs uppercase text-zinc-500">{label}</div>
      <div className="mt-1 text-lg font-bold">{value}</div>
    </div>
  );
}

function Branches({ d }: { d: Detail }) {
  return (
    <Card title={`${d.branches.length} branches`}>
      <table className="w-full text-sm">
        <thead>
          <tr className="border-b border-zinc-800 text-left text-xs uppercase text-zinc-500">
            <th className="py-1">Branch</th>
            <th>Commit</th>
            <th>Updated</th>
          </tr>
        </thead>
        <tbody>
          {d.branches.map((b) => (
            <tr key={b.name} className="border-b border-zinc-900">
              <td className="py-1.5">
                {b.name} {b.isHead && <Badge kind="ok">HEAD</Badge>}
              </td>
              <td className="font-mono text-xs text-zinc-400">{b.hash.slice(0, 10)}</td>
              <td className="text-zinc-500">{fmtTime(b.updated)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Card>
  );
}

function Commits({ id, d }: { id: number; d: Detail }) {
  const [commits, setCommits] = useState<CommitRow[] | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [ref, setRef] = useState("");
  useEffect(() => {
    Hub.Commits(id, ref || "HEAD", 200)
      .then(setCommits)
      .catch((e) => setErr(String(e)));
  }, [id, ref]);
  return (
    <div className="space-y-3">
      <ErrorMsg err={err} />
      <div className="flex gap-2">
        <input
          value={ref}
          onChange={(e) => setRef(e.target.value)}
          placeholder="branch or ref (default HEAD)"
          className="rounded border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-sm outline-none focus:border-sky-600"
        />
        <Btn onClick={() => setRef(ref)}>Load</Btn>
      </div>
      <Card>
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-zinc-800 text-left text-xs uppercase text-zinc-500">
              <th className="py-1">Hash</th>
              <th>Subject</th>
              <th>Author</th>
              <th>When</th>
            </tr>
          </thead>
          <tbody>
            {(commits || []).map((c) => (
              <tr key={c.hash} className="cursor-pointer border-b border-zinc-900 hover:bg-zinc-900/60" onClick={() => navigate(`#/diff/${id}?from=${c.parents[0] || ""}&to=${c.hash}`)}>
                <td className="py-1.5 font-mono text-xs text-sky-400">{c.short}</td>
                <td className="max-w-md truncate">
                  {c.isMerge && <Badge>merge</Badge>} {c.subject}
                </td>
                <td className="text-zinc-400">{c.author}</td>
                <td className="text-zinc-500">{fmtTime(c.when)}</td>
              </tr>
            ))}
            {commits?.length === 0 && (
              <tr><td colSpan={4} className="py-4 text-zinc-500">No commits for this ref.</td></tr>
            )}
          </tbody>
        </table>
      </Card>
    </div>
  );
}

function Tree({ id }: { id: number }) {
  const [dir, setDir] = useState("");
  const [entries, setEntries] = useState<TreeEntry[] | null>(null);
  const [err, setErr] = useState<string | null>(null);
  useEffect(() => {
    Hub.Tree(id, dir)
      .then(setEntries)
      .catch((e) => setErr(String(e)));
  }, [id, dir]);
  const parts = dir ? dir.split("/").filter(Boolean) : [];
  return (
    <div className="space-y-3">
      <ErrorMsg err={err} />
      <div className="flex items-center gap-1 text-sm">
        <button className="text-sky-400 hover:underline" onClick={() => setDir("")}>root</button>
        {parts.map((p, i) => (
          <span key={i}>
            / <button className="text-sky-400 hover:underline" onClick={() => setDir(parts.slice(0, i + 1).join("/"))}>{p}</button>
          </span>
        ))}
      </div>
      <Card>
        <table className="w-full text-sm">
          <tbody>
            {parts.length > 0 && (
              <tr className="cursor-pointer border-b border-zinc-900 hover:bg-zinc-900/60" onClick={() => setDir(parts.slice(0, -1).join("/"))}>
                <td className="py-1.5 text-zinc-400">..</td>
              </tr>
            )}
            {(entries || []).map((e) => (
              <tr
                key={e.path}
                className="cursor-pointer border-b border-zinc-900 hover:bg-zinc-900/60"
                onClick={() => (e.isDir ? setDir(e.path) : navigate(`#/file/${id}?path=${encodeURIComponent(e.path)}`))}
              >
                <td className="py-1.5">
                  <span className={e.isDir ? "text-amber-400" : "text-zinc-300"}>
                    {e.isDir ? "▣ " : "▤ "}
                  </span>
                  {e.name}
                </td>
                <td className="text-right text-xs text-zinc-500">{e.isDir ? "" : fmtBytes(e.size)}</td>
              </tr>
            ))}
            {entries?.length === 0 && (
              <tr><td className="py-4 text-zinc-500">Empty directory.</td></tr>
            )}
          </tbody>
        </table>
      </Card>
    </div>
  );
}

function Deps({ id }: { id: number }) {
  const [manifests, setManifests] = useState<Manifest[] | null>(null);
  const [err, setErr] = useState<string | null>(null);
  useEffect(() => {
    Hub.Deps(id)
      .then(setManifests)
      .catch((e) => setErr(String(e)));
  }, [id]);
  if (!manifests && !err) return <Loading what="dependencies" />;
  return (
    <div className="space-y-4">
      <ErrorMsg err={err} />
      {(manifests || []).map((m) => (
        <Card key={m.path} title={`${m.type} · ${m.path}`}>
          {m.projectName && <div className="mb-2 text-sm text-zinc-400">project: {m.projectName}</div>}
          {m.error && <ErrorMsg err={m.error} />}
          <table className="w-full text-sm">
            <tbody>
              {m.dependencies.map((dep) => (
                <tr key={dep.name + dep.scope} className="border-b border-zinc-900">
                  <td className="py-1">{dep.name}</td>
                  <td className="font-mono text-xs text-sky-400">{dep.version || "—"}</td>
                  <td className="text-right"><Badge>{dep.scope}</Badge></td>
                </tr>
              ))}
              {m.dependencies.length === 0 && (
                <tr><td className="py-2 text-zinc-500">No dependencies parsed.</td></tr>
              )}
            </tbody>
          </table>
        </Card>
      ))}
      {manifests?.length === 0 && (
        <Card><div className="text-sm text-zinc-500">No manifests found (go.mod, package.json, build.gradle, Cargo.toml, requirements.txt).</div></Card>
      )}
    </div>
  );
}
