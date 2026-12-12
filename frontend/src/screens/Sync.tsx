import { useEffect, useState } from "react";
import { Hub, ForkStatus, IncomingView, Repo, SyncState } from "../wails/hub";
import { Badge, Btn, Card, ErrorMsg, Loading, fmtTime } from "../components";
import { navigate } from "../App";

export default function Sync({ id }: { id: number }) {
  const [repos, setRepos] = useState<Repo[]>([]);
  const [repoId, setRepoId] = useState(id || 0);
  const [fork, setFork] = useState<ForkStatus | null>(null);
  const [sync, setSync] = useState<SyncState | null>(null);
  const [incoming, setIncoming] = useState<IncomingView | null>(null);
  const [conflicts, setConflicts] = useState<string[] | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [msg, setMsg] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    Hub.ListRepos().then((rs) => {
      setRepos(rs);
      if (!repoId && rs.length) setRepoId(rs[0].id);
    });
  }, []);

  const load = async () => {
    if (!repoId) return;
    setBusy(true);
    try {
      const [f, s] = await Promise.all([Hub.ForkStatus(repoId), Hub.SyncState(repoId)]);
      setFork(f);
      setSync(s);
      try { setIncoming(await Hub.Incoming(repoId)); } catch { setIncoming(null); }
      setErr(null);
    } catch (e) {
      setErr(String(e));
    } finally {
      setBusy(false);
    }
  };
  useEffect(() => { load(); }, [repoId]);

  const doFetch = async () => {
    setBusy(true);
    try {
      await Hub.FetchRepo(repoId);
      await load();
      setMsg("fetched");
    } catch (e) {
      setErr(String(e));
    } finally {
      setBusy(false);
    }
  };

  const doSync = async () => {
    setBusy(true);
    try {
      await Hub.RunSync(repoId);
      await load();
      setMsg("sync branch updated from upstream");
    } catch (e) {
      setErr(String(e));
    } finally {
      setBusy(false);
    }
  };

  const doMerge = async () => {
    try {
      await Hub.MergeSync(repoId);
      setConflicts(null);
      await load();
      setMsg("sync branch merged into your branch");
    } catch (e) {
      setErr(String(e));
      try { setConflicts(await Hub.SyncConflicts(repoId)); } catch { /* not conflicted */ }
    }
  };

  const doAbort = async () => {
    try {
      await Hub.AbortSync(repoId);
      setConflicts(null);
      await load();
      setMsg("merge aborted");
    } catch (e) {
      setErr(String(e));
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="text-xl font-bold">Fork sync</h1>
        <select value={repoId} onChange={(e) => { setRepoId(Number(e.target.value)); navigate(`#/sync/${e.target.value}`); }}
          className="rounded border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm">
          {repos.map((r) => <option key={r.id} value={r.id}>{r.name}</option>)}
        </select>
        <Btn onClick={doFetch} disabled={busy}>Fetch upstream</Btn>
        <Btn kind="primary" onClick={doSync} disabled={busy}>Fetch + update sync branch</Btn>
        <Btn onClick={load} disabled={busy}>Refresh</Btn>
      </div>
      <ErrorMsg err={err} />
      {msg && <div className="rounded border border-emerald-900 bg-emerald-950/60 px-3 py-2 text-sm text-emerald-400">{msg}</div>}
      {busy && !fork && <Loading what="sync status" />}

      {sync && fork && (
        <div className="grid grid-cols-2 gap-4 md:grid-cols-4">
          <Box label="Upstream" value={fork.upstreamUrl ? fork.upstreamRef || "(never fetched)" : "no upstream configured"} />
          <Box label="Ahead / behind" value={`${sync.ahead} ↑ / ${sync.behind} ↓`} warn={sync.behind > 0} />
          <Box label="Sync branch" value={sync.syncExists ? sync.syncBranch : "not created yet"} />
          <Box label="Last fetch" value={sync.lastFetch || "never"} />
        </div>
      )}

      {sync && !sync.canSync && sync.blockReason && (
        <Card><div className="text-sm text-amber-400">Sync blocked: {sync.blockReason}</div></Card>
      )}

      {conflicts && conflicts.length > 0 && (
        <Card title="Merge conflicts — resolve in the repo, then merge again">
          <ul className="list-inside list-disc text-sm text-red-400">
            {conflicts.map((f) => <li key={f}>{f}</li>)}
          </ul>
          <div className="mt-3 flex gap-2">
            <Btn kind="danger" onClick={doAbort}>Abort merge</Btn>
            <Btn kind="primary" onClick={doMerge}>Try merge again</Btn>
          </div>
        </Card>
      )}

      {sync && sync.canSync && (
        <Card title="Ready to merge sync branch into your branch">
          <div className="flex items-center gap-3 text-sm text-zinc-400">
            <span>
              <Badge kind="ok">can merge</Badge> {sync.syncBranch} → {sync.localBranch || "HEAD"}
              {!sync.clean && <span className="ml-2 text-amber-400">({sync.dirtyFiles} local edits — commit or stash first)</span>}
            </span>
            <Btn kind="primary" onClick={doMerge} disabled={!sync.clean}>Merge now</Btn>
          </div>
        </Card>
      )}

      {incoming && incoming.commits.length > 0 && (
        <Card title={`${incoming.commits.length} incoming commits`}>
          <div className="mb-2 font-mono text-xs text-zinc-500">{incoming.stat}</div>
          <table className="w-full text-sm">
            <tbody>
              {incoming.commits.map((c) => (
                <tr key={c.hash} className="border-b border-zinc-900">
                  <td className="py-1 font-mono text-xs text-sky-400">{c.shortHash}</td>
                  <td>{c.subject}</td>
                  <td className="text-right text-zinc-500">{c.authorName} · {fmtTime(c.when)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </Card>
      )}
      {incoming && incoming.commits.length === 0 && (
        <Card><div className="text-sm text-zinc-500">Nothing incoming — your branch is up to date with upstream.</div></Card>
      )}
      {!fork && !err && <Loading what="fork status" />}
      {fork && !fork.upstreamUrl && (
        <Card><div className="text-sm text-zinc-500">
          This repository has no <code className="text-zinc-300">upstream</code> remote. Add one with{" "}
          <code className="text-zinc-300">git remote add upstream &lt;url&gt;</code>.
        </div></Card>
      )}
    </div>
  );
}

function Box({ label, value, warn }: { label: string; value: string; warn?: boolean }) {
  return (
    <div className="rounded-lg border border-zinc-800 bg-zinc-900/60 p-4">
      <div className="text-xs uppercase text-zinc-500">{label}</div>
      <div className={`mt-1 truncate text-sm font-semibold ${warn ? "text-amber-400" : "text-zinc-100"}`} title={value}>{value}</div>
    </div>
  );
}
