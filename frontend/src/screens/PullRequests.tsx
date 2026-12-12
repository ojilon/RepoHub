import { useEffect, useState } from "react";
import { Hub, PR, PRView, Repo, Detail } from "../wails/hub";
import { Badge, Btn, Card, DiffView, ErrorMsg, Loading, fmtTime } from "../components";
import { navigate } from "../App";

export default function PullRequests({ id }: { id: number }) {
  const [repos, setRepos] = useState<Repo[]>([]);
  const [repoId, setRepoId] = useState(id || 0);
  const [detail, setDetail] = useState<Detail | null>(null);
  const [prs, setPrs] = useState<PR[] | null>(null);
  const [filter, setFilter] = useState("open");
  const [selected, setSelected] = useState<PRView | null>(null);
  const [creating, setCreating] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [msg, setMsg] = useState<string | null>(null);

  // form
  const [base, setBase] = useState("");
  const [head, setHead] = useState("");
  const [title, setTitle] = useState("");
  const [desc, setDesc] = useState("");

  useEffect(() => {
    Hub.ListRepos().then((rs) => {
      setRepos(rs);
      if (!repoId && rs.length) setRepoId(rs[0].id);
    });
  }, []);

  const load = async () => {
    if (!repoId) return;
    try {
      const [d, list] = await Promise.all([Hub.RepoDetail(repoId), Hub.PRList(repoId, filter)]);
      setDetail(d);
      setPrs(list);
      setSelected(null);
      setErr(null);
    } catch (e) {
      setErr(String(e));
    }
  };
  useEffect(() => { load(); }, [repoId, filter]);

  const create = async () => {
    try {
      const pr = await Hub.CreatePR(repoId, base, head, title, desc);
      setMsg(`PR #${pr.id} created`);
      setCreating(false);
      setTitle(""); setDesc("");
      load();
    } catch (e) {
      setErr(String(e));
    }
  };

  const openView = async (prId: number) => {
    try {
      setSelected(await Hub.PRView(prId));
      setErr(null);
    } catch (e) {
      setErr(String(e));
    }
  };

  const merge = async (prId: number) => {
    try {
      setSelected(await Hub.MergePR(prId));
      setMsg(`PR #${prId} merged`);
      load();
    } catch (e) {
      setErr(String(e));
    }
  };

  const branches = detail?.branches.map((b) => b.name) || [];
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="text-xl font-bold">Pull requests</h1>
        <select value={repoId} onChange={(e) => { setRepoId(Number(e.target.value)); navigate(`#/prs/${e.target.value}`); }}
          className="rounded border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm">
          {repos.map((r) => <option key={r.id} value={r.id}>{r.name}</option>)}
        </select>
        <select value={filter} onChange={(e) => setFilter(e.target.value)}
          className="rounded border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm">
          {["open", "closed", "merged", "all"].map((f) => <option key={f}>{f}</option>)}
        </select>
        <Btn kind="primary" onClick={() => setCreating(!creating)}>New PR</Btn>
        <Btn onClick={load}>Refresh</Btn>
      </div>
      <ErrorMsg err={err} />
      {msg && <div className="rounded border border-emerald-900 bg-emerald-950/60 px-3 py-2 text-sm text-emerald-400">{msg}</div>}

      {creating && (
        <Card title="Create local PR">
          <div className="grid grid-cols-2 gap-3">
            <label className="text-sm text-zinc-400">Base branch
              <select value={base} onChange={(e) => setBase(e.target.value)}
                className="mt-1 w-full rounded border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm">
                <option value="">select…</option>
                {branches.map((b) => <option key={b}>{b}</option>)}
              </select>
            </label>
            <label className="text-sm text-zinc-400">Compare branch
              <select value={head} onChange={(e) => setHead(e.target.value)}
                className="mt-1 w-full rounded border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm">
                <option value="">select…</option>
                {branches.map((b) => <option key={b}>{b}</option>)}
              </select>
            </label>
            <label className="col-span-2 text-sm text-zinc-400">Title
              <input value={title} onChange={(e) => setTitle(e.target.value)}
                className="mt-1 w-full rounded border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-sm" />
            </label>
            <label className="col-span-2 text-sm text-zinc-400">Description (markdown)
              <textarea value={desc} onChange={(e) => setDesc(e.target.value)} rows={3}
                className="mt-1 w-full rounded border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-sm" />
            </label>
          </div>
          <div className="mt-3 flex gap-2">
            <Btn kind="primary" onClick={create} disabled={!base || !head || !title}>Create</Btn>
            <Btn onClick={() => setCreating(false)}>Cancel</Btn>
          </div>
        </Card>
      )}

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <Card title={`${prs?.length ?? 0} PRs`}>
          <table className="w-full text-sm">
            <tbody>
              {(prs || []).map((pr) => (
                <tr key={pr.id} className={`cursor-pointer border-b border-zinc-900 hover:bg-zinc-900/60 ${selected?.pr.id === pr.id ? "bg-zinc-900" : ""}`}
                  onClick={() => openView(pr.id)}>
                  <td className="py-2">
                    <div className="font-medium">#{pr.id} {pr.title}</div>
                    <div className="text-xs text-zinc-500">
                      {pr.base} ← {pr.compare} · updated {fmtTime(pr.updatedAt)}
                    </div>
                  </td>
                  <td className="text-right">
                    <Badge kind={pr.status}>{pr.status}</Badge>
                  </td>
                </tr>
              ))}
              {prs?.length === 0 && (
                <tr><td className="py-4 text-zinc-500">No PRs with this filter.</td></tr>
              )}
            </tbody>
          </table>
        </Card>

        <div className="space-y-3">
          {!selected && <Card><div className="text-sm text-zinc-500">Select a PR to preview its diff and mergeability.</div></Card>}
          {selected && (
            <>
              <Card title={`#${selected.pr.id} ${selected.pr.title}`}
                right={
                  <div className="flex gap-2">
                    <Badge kind={selected.mergeability === "clean" ? "ok" : selected.mergeability === "conflict" ? "warn" : "info"}>
                      {selected.mergeability || "unknown"}
                    </Badge>
                    {selected.pr.status === "open" && (
                      <Btn kind="primary" disabled={selected.mergeability !== "clean"}
                        title={selected.mergeability !== "clean" ? "Resolve conflicts first" : ""}
                        onClick={() => merge(selected.pr.id)}>Merge</Btn>
                    )}
                  </div>
                }>
                <div className="text-sm text-zinc-400">
                  {selected.conflictFiles.length > 0 && (
                    <div className="mb-2 text-red-400">Conflicts: {selected.conflictFiles.join(", ")}</div>
                  )}
                  {selected.pr.notes && <pre className="whitespace-pre-wrap text-zinc-300">{selected.pr.notes}</pre>}
                </div>
              </Card>
              <DiffView text={selected.diffText} maxHeight="40vh" />
            </>
          )}
        </div>
      </div>
    </div>
  );
}
