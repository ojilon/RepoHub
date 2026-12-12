import { useEffect, useState } from "react";
import { Hub, DashboardData, RepoRow } from "../wails/hub";
import { Badge, Btn, Card, ErrorMsg, Loading, fmtBytes, fmtTime } from "../components";
import { navigate } from "../App";

export default function Dashboard() {
  const [data, setData] = useState<DashboardData | null>(null);
  const [err, setErr] = useState<string | null>(null);

  const load = () => {
    Hub.Dashboard()
      .then((d) => { setData(d); setErr(null); })
      .catch((e) => setErr(String(e)));
  };
  useEffect(load, []);

  if (!data && !err) return <Loading what="dashboard" />;

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-xl font-bold">Dashboard</h1>
        <div className="flex items-center gap-2 text-sm">
          {data && (
            <>
              <Badge kind={data.net.online ? "ok" : "warn"}>
                {data.net.online ? `online · ${data.net.kind}` : "offline"}
              </Badge>
              <span className="text-zinc-500">checked {fmtTime(data.net.checkedAt)}</span>
            </>
          )}
          <Btn onClick={load}>Refresh</Btn>
        </div>
      </div>
      <ErrorMsg err={err} />
      {data && (
        <>
          <div className="grid grid-cols-2 gap-4 md:grid-cols-5">
            <Metric label="Repositories" value={String(data.repoCount)} />
            <Metric label="Disk used" value={fmtBytes(data.diskBytes)} />
            <Metric label="Dirty trees" value={String(data.dirtyRepos)} warn={data.dirtyRepos > 0} />
            <Metric label="Behind upstream" value={String(data.behindRepos)} warn={data.behindRepos > 0} />
            <Metric label="Open PRs / running tasks" value={`${data.openPrs} / ${data.runningTasks}`} />
          </div>

          <Card title="Repositories" right={<Btn onClick={() => navigate("#/repos")}>Manage</Btn>}>
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-zinc-800 text-left text-xs uppercase text-zinc-500">
                  <th className="py-1">Name</th>
                  <th>Languages</th>
                  <th>Branch</th>
                  <th>State</th>
                  <th className="text-right">Size</th>
                </tr>
              </thead>
              <tbody>
                {data.rows.map((row) => (
                  <tr
                    key={row.repo.id}
                    className="cursor-pointer border-b border-zinc-900 hover:bg-zinc-900/60"
                    onClick={() => navigate(`#/repo/${row.repo.id}`)}
                  >
                    <td className="py-2 font-medium">{row.repo.name}</td>
                    <td className="text-zinc-400">{langs(row)}</td>
                    <td className="text-zinc-400">{row.snapshot ? `${row.snapshot.branchCount} branches` : "-"}</td>
                    <td>
                      <StateBadges row={row} />
                    </td>
                    <td className="text-right text-zinc-400">
                      {row.snapshot ? fmtBytes(row.snapshot.sizeBytes + row.snapshot.gitDirBytes) : "-"}
                    </td>
                  </tr>
                ))}
                {data.rows.length === 0 && (
                  <tr>
                    <td colSpan={5} className="py-4 text-zinc-500">
                      No repositories yet — add one in Repositories.
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </Card>
        </>
      )}
    </div>
  );
}

function langs(row: RepoRow): string {
  if (!row.snapshot) return "-";
  return row.snapshot.languages.slice(0, 3).map((l) => `${l.name} ${Math.round(l.percent)}%`).join(", ");
}

function StateBadges({ row }: { row: RepoRow }) {
  const out = [];
  if (row.snapshot && !row.snapshot.clean) out.push(<Badge key="d" kind="warn">dirty</Badge>);
  if (row.behind > 0) out.push(<Badge key="b" kind="info">{row.behind} behind</Badge>);
  if (row.ahead > 0) out.push(<Badge key="a">{row.ahead} ahead</Badge>);
  if (out.length === 0) out.push(<Badge key="c" kind="clean">clean</Badge>);
  return <span className="flex gap-1">{out}</span>;
}

function Metric({ label, value, warn }: { label: string; value: string; warn?: boolean }) {
  return (
    <div className="rounded-lg border border-zinc-800 bg-zinc-900/60 p-4">
      <div className="text-xs uppercase tracking-wide text-zinc-500">{label}</div>
      <div className={`mt-1 text-2xl font-bold ${warn ? "text-amber-400" : "text-zinc-100"}`}>{value}</div>
    </div>
  );
}
