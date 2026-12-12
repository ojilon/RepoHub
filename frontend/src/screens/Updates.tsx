import { useEffect, useState } from "react";
import { Hub, DashboardData } from "../wails/hub";
import { Badge, Btn, Card, ErrorMsg, Loading, fmtTime } from "../components";
import { navigate } from "../App";

/** Updates inbox: everything that arrived or is waiting across repos. */
export default function Updates() {
  const [data, setData] = useState<DashboardData | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [fetched, setFetched] = useState(false);

  const load = () =>
    Hub.Dashboard()
      .then((d) => { setData(d); setErr(null); })
      .catch((e) => setErr(String(e)));
  useEffect(() => { load(); }, []);

  const fetchAll = async () => {
    if (!data) return;
    setErr(null);
    const behind = data.rows.filter((r) => r.hasRemote);
    for (const row of behind) {
      try {
        await Hub.FetchRepo(row.repo.id);
      } catch (e) {
        setErr(String(e));
        break;
      }
    }
    setFetched(true);
    load();
  };

  if (!data && !err) return <Loading what="updates" />;
  const behindRows = data?.rows.filter((r) => r.behind > 0) || [];
  const aheadRows = data?.rows.filter((r) => r.ahead > 0) || [];
  const dirtyRows = data?.rows.filter((r) => r.snapshot && !r.snapshot.clean) || [];

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h1 className="text-xl font-bold">Updates inbox</h1>
        <div className="flex gap-2">
          <Btn onClick={load}>Refresh</Btn>
          <Btn kind="primary" onClick={fetchAll} disabled={!data?.rows.some((r) => r.hasRemote)}>
            Fetch all remotes
          </Btn>
        </div>
      </div>
      <ErrorMsg err={err} />
      {fetched && !err && (
        <div className="rounded border border-emerald-900 bg-emerald-950/60 px-3 py-2 text-sm text-emerald-400">
          Fetch pass finished. Behind counts above are now current.
        </div>
      )}
      {data && !data.net.online && (
        <Card>
          <div className="text-sm text-amber-400">
            Offline ({data.net.kind}) — showing last known state from {fmtTime(data.net.checkedAt)}. Fetching is paused.
          </div>
        </Card>
      )}

      <Card title={`Behind upstream (${behindRows.length})`}>
        {behindRows.length === 0 && <div className="text-sm text-zinc-500">Nothing behind — all remotes up to date.</div>}
        <table className="w-full text-sm">
          <tbody>
            {behindRows.map((r) => (
              <tr key={r.repo.id} className="cursor-pointer border-b border-zinc-900 hover:bg-zinc-900/60"
                onClick={() => navigate(`#/sync/${r.repo.id}`)}>
                <td className="py-2 font-medium">{r.repo.name}</td>
                <td><Badge kind="info">{r.behind} new commits</Badge></td>
                <td className="text-zinc-500">{r.hasRemote ? "upstream" : "origin"}</td>
                <td className="text-right text-xs text-zinc-500">open sync →</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>

      <Card title={`Ahead of upstream (${aheadRows.length})`}>
        {aheadRows.length === 0 && <div className="text-sm text-zinc-500">No unpushed local commits.</div>}
        <table className="w-full text-sm">
          <tbody>
            {aheadRows.map((r) => (
              <tr key={r.repo.id} className="cursor-pointer border-b border-zinc-900 hover:bg-zinc-900/60"
                onClick={() => navigate(`#/repo/${r.repo.id}/commits`)}>
                <td className="py-2 font-medium">{r.repo.name}</td>
                <td><Badge>{r.ahead} local commits</Badge></td>
                <td className="text-right text-xs text-zinc-500">open commits →</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>

      <Card title={`Dirty working trees (${dirtyRows.length})`}>
        {dirtyRows.length === 0 && <div className="text-sm text-zinc-500">All clean.</div>}
        <table className="w-full text-sm">
          <tbody>
            {dirtyRows.map((r) => (
              <tr key={r.repo.id} className="cursor-pointer border-b border-zinc-900 hover:bg-zinc-900/60"
                onClick={() => navigate(`#/diff/${r.repo.id}`)}>
                <td className="py-2 font-medium">{r.repo.name}</td>
                <td>
                  <Badge kind="warn">
                    {r.snapshot!.stagedFiles} staged · {r.snapshot!.dirtyFiles} modified · {r.snapshot!.untracked} untracked
                  </Badge>
                </td>
                <td className="text-right text-xs text-zinc-500">open diff →</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>
    </div>
  );
}
