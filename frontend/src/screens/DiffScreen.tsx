import { useEffect, useState } from "react";
import { Hub, DiffResult, Repo } from "../wails/hub";
import { Badge, Btn, Card, DiffView, ErrorMsg, Loading } from "../components";
import { navigate } from "../App";

export default function DiffScreen({ id }: { id: number }) {
  const [repos, setRepos] = useState<Repo[]>([]);
  const [repoId, setRepoId] = useState(id || 0);
  const [mode, setMode] = useState<"working" | "range">("working");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [diff, setDiff] = useState<DiffResult | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    Hub.ListRepos().then((rs) => {
      setRepos(rs);
      if (!repoId && rs.length) setRepoId(rs[0].id);
    });
    const q = new URLSearchParams(window.location.hash.split("?")[1] || "");
    if (q.get("from") !== null) { setMode("range"); setFrom(q.get("from") || ""); setTo(q.get("to") || ""); }
  }, []);

  const load = async () => {
    if (!repoId) return;
    setBusy(true);
    try {
      const d = mode === "working" ? await Hub.WorkingDiff(repoId) : await Hub.Diff(repoId, from, to);
      setDiff(d);
      setErr(null);
    } catch (e) {
      setErr(String(e));
    } finally {
      setBusy(false);
    }
  };
  useEffect(() => { if (repoId && mode === "working") load(); }, [repoId, mode]);

  const repoName = repos.find((r) => r.id === repoId)?.name || "?";
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <Btn onClick={() => navigate(`#/repo/${repoId}`)}>← {repoName}</Btn>
        <h1 className="text-xl font-bold">Diffs</h1>
        <select
          value={repoId}
          onChange={(e) => { setRepoId(Number(e.target.value)); navigate(`#/diff/${e.target.value}`); }}
          className="rounded border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm"
        >
          {repos.map((r) => (
            <option key={r.id} value={r.id}>{r.name}</option>
          ))}
        </select>
        <div className="flex rounded border border-zinc-700 overflow-hidden text-sm">
          <button
            className={`px-3 py-1.5 ${mode === "working" ? "bg-sky-700 text-white" : "bg-zinc-900 text-zinc-400"}`}
            onClick={() => setMode("working")}
          >
            Working tree
          </button>
          <button
            className={`px-3 py-1.5 ${mode === "range" ? "bg-sky-700 text-white" : "bg-zinc-900 text-zinc-400"}`}
            onClick={() => setMode("range")}
          >
            Branch / commit range
          </button>
        </div>
        <Btn kind="primary" onClick={load} disabled={busy || (mode === "range" && (!from || !to))}>
          {busy ? "…" : "Compute"}
        </Btn>
      </div>

      {mode === "range" && (
        <Card title="Range (three-dot: merge-base … target)">
          <div className="flex gap-2">
            <input value={from} onChange={(e) => setFrom(e.target.value)} placeholder="from (branch or commit)"
              className="flex-1 rounded border border-zinc-700 bg-zinc-950 px-3 py-1.5 font-mono text-sm outline-none focus:border-sky-600" />
            <input value={to} onChange={(e) => setTo(e.target.value)} placeholder="to (branch or commit)"
              className="flex-1 rounded border border-zinc-700 bg-zinc-950 px-3 py-1.5 font-mono text-sm outline-none focus:border-sky-600" />
          </div>
        </Card>
      )}

      <ErrorMsg err={err} />
      {diff && (
        <div className="space-y-2">
          <div className="flex items-center gap-2 text-sm text-zinc-400">
            <Badge kind="info">{diff.mode}</Badge>
            <pre className="whitespace-pre-wrap text-xs text-zinc-500">{diff.stat || "no stat"}</pre>
          </div>
          <DiffView text={diff.text} maxHeight="65vh" />
        </div>
      )}
      {!diff && !err && <div className="text-sm text-zinc-500">Pick a mode and press Compute.</div>}
    </div>
  );
}
