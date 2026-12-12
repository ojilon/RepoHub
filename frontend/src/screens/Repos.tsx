import { useEffect, useState } from "react";
import { Hub, Repo } from "../wails/hub";
import { Badge, Btn, Card, ErrorMsg, Loading, fmtTime } from "../components";
import { navigate } from "../App";

export default function Repos() {
  const [repos, setRepos] = useState<Repo[] | null>(null);
  const [path, setPath] = useState("");
  const [scanPath, setScanPath] = useState("");
  const [msg, setMsg] = useState<string | null>(null);
  const [err, setErr] = useState<string | null>(null);

  const load = () =>
    Hub.ListRepos()
      .then(setRepos)
      .catch((e) => setErr(String(e)));
  useEffect(() => { load(); }, []);

  const add = async () => {
    if (!path.trim()) return;
    try {
      const r = await Hub.AddRepo(path.trim());
      setMsg(`added ${r.name}`);
      setPath("");
      setErr(null);
      load();
    } catch (e) {
      setErr(String(e));
      setMsg(null);
    }
  };

  const scan = async () => {
    try {
      const res = await Hub.ScanFolders();
      setMsg(`scan: ${res.added.length} added, ${res.skipped} already registered`);
      setErr(null);
      load();
    } catch (e) {
      setErr(String(e));
    }
  };

  const scanParent = async () => {
    if (!scanPath.trim()) return;
    try {
      const res = await Hub.ScanPath(scanPath.trim());
      setMsg(`scan: ${res.added.length} added, ${res.skipped} already registered`);
      setErr(null);
      load();
    } catch (e) {
      setErr(String(e));
      setMsg(null);
    }
  };

  const remove = async (r: Repo) => {
    if (!confirm(`Remove ${r.name} from RepoHub? (the folder on disk is not deleted)`)) return;
    try {
      await Hub.RemoveRepo(r.id);
      load();
    } catch (e) {
      setErr(String(e));
    }
  };

  if (!repos && !err) return <Loading what="repositories" />;

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-xl font-bold">Repositories</h1>
        <Btn onClick={scan}>Rescan saved folders</Btn>
      </div>
      <ErrorMsg err={err} />
      {msg && <div className="rounded border border-emerald-900 bg-emerald-950/60 px-3 py-2 text-sm text-emerald-400">{msg}</div>}

      <Card title="Scan parent folder">
        <div className="flex gap-2">
          <input
            value={scanPath}
            onChange={(e) => setScanPath(e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && scanParent()}
            placeholder="D:\\repos"
            className="flex-1 rounded border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-sm outline-none focus:border-sky-600"
          />
          <Btn kind="primary" onClick={scanParent}>Scan</Btn>
        </div>
      </Card>

      <Card title="Add existing repository">
        <div className="flex gap-2">
          <input
            value={path}
            onChange={(e) => setPath(e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && add()}
            placeholder="C:\code\my-project  (absolute path)"
            className="flex-1 rounded border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-sm outline-none focus:border-sky-600"
          />
          <Btn kind="primary" onClick={add}>Add</Btn>
        </div>
      </Card>

      <Card title={`${repos?.length ?? 0} registered`}>
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-zinc-800 text-left text-xs uppercase text-zinc-500">
              <th className="py-1">Name</th>
              <th>Kind</th>
              <th>Path</th>
              <th>Added</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {(repos || []).map((r) => (
              <tr key={r.id} className="border-b border-zinc-900 hover:bg-zinc-900/60">
                <td
                  className="cursor-pointer py-2 font-medium text-zinc-100 hover:text-sky-400"
                  onClick={() => navigate(`#/repo/${r.id}`)}
                >
                  {r.name}
                </td>
                <td>
                  <Badge>{r.kind}</Badge>
                </td>
                <td className="max-w-md truncate text-zinc-500" title={r.path}>{r.path}</td>
                <td className="text-zinc-500">{fmtTime(r.addedAt)}</td>
                <td className="text-right">
                  <Btn kind="danger" onClick={() => remove(r)}>Remove</Btn>
                </td>
              </tr>
            ))}
            {repos?.length === 0 && (
              <tr>
                <td colSpan={5} className="py-4 text-zinc-500">
                  Nothing registered. Add a path above or configure scan folders in Settings.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </Card>
    </div>
  );
}
