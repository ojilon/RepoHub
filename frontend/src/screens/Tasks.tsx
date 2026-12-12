import { useEffect, useRef, useState } from "react";
import { Hub, Repo, Run, TaskDef } from "../wails/hub";
import { Badge, Btn, Card, ErrorMsg, Loading, fmtTime } from "../components";

export default function Tasks({ id }: { id: number }) {
  const [repos, setRepos] = useState<Repo[]>([]);
  const [repoId, setRepoId] = useState(id || 0);
  const [defs, setDefs] = useState<TaskDef[]>([]);
  const [runs, setRuns] = useState<Run[]>([]);
  const [selected, setSelected] = useState<Run | null>(null);
  const [log, setLog] = useState("");
  const [err, setErr] = useState<string | null>(null);
  const timer = useRef<number | null>(null);

  useEffect(() => {
    Hub.ListRepos().then((rs) => {
      setRepos(rs);
      if (!repoId && rs.length) setRepoId(rs[0].id);
    });
  }, []);

  const load = async () => {
    try {
      const [d, r] = await Promise.all([
        repoId ? Hub.TaskDefs(repoId) : Promise.resolve([]),
        Hub.TaskRuns(),
      ]);
      setDefs(d);
      setRuns(r);
      setErr(null);
    } catch (e) {
      setErr(String(e));
    }
  };
  useEffect(() => {
    load();
    timer.current = window.setInterval(load, 2500);
    return () => { if (timer.current) window.clearInterval(timer.current); };
  }, [repoId]);

  const openLog = async (run: Run) => {
    setSelected(run);
    try {
      setLog(await Hub.TaskLog(run.id));
    } catch (e) {
      setErr(String(e));
    }
  };

  const run = async (def: TaskDef) => {
    try {
      const started = await Hub.RunTask(repoId, def.name);
      await load();
      openLog(started);
    } catch (e) {
      setErr(String(e));
    }
  };

  const stop = async (runId: string) => {
    try {
      await Hub.StopTask(runId);
      load();
    } catch (e) {
      setErr(String(e));
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="text-xl font-bold">Tasks</h1>
        <select value={repoId} onChange={(e) => setRepoId(Number(e.target.value))}
          className="rounded border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm">
          {repos.map((r) => <option key={r.id} value={r.id}>{r.name}</option>)}
        </select>
        <Btn onClick={load}>Refresh</Btn>
        <span className="text-xs text-zinc-500">defined in repohub.toml · polled every 2.5s</span>
      </div>
      <ErrorMsg err={err} />

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <Card title="Defined tasks">
          <table className="w-full text-sm">
            <tbody>
              {defs.map((d) => (
                <tr key={d.name} className="border-b border-zinc-900">
                  <td className="py-2">
                    <div className="font-medium">{d.name}</div>
                    <code className="text-xs text-zinc-500">{d.command}</code>
                  </td>
                  <td className="text-right">
                    <Btn kind="primary" onClick={() => run(d)}>Run</Btn>
                  </td>
                </tr>
              ))}
              {defs.length === 0 && (
                <tr>
                  <td className="py-4 text-zinc-500">
                    No repohub.toml in this repository. Example:
                    <pre className="mt-2 rounded bg-zinc-950 p-2 text-xs">{`[[task]]
name = "build"
command = "gradle assembleDebug"
artifacts = ["app/build/outputs/apk/*.apk"]`}</pre>
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </Card>

        <Card title="Runs">
          <table className="w-full text-sm">
            <tbody>
              {runs.map((r) => (
                <tr key={r.id} className="cursor-pointer border-b border-zinc-900 hover:bg-zinc-900/60"
                  onClick={() => openLog(r)}>
                  <td className="py-1.5">
                    <div className="font-medium">{r.taskName}</div>
                    <div className="text-xs text-zinc-500">{fmtTime(r.startedAt)}</div>
                  </td>
                  <td><StateBadge state={r.state} /></td>
                  <td className="text-right">
                    {r.state === "running" && (
                      <span onClick={(e) => e.stopPropagation()}>
                        <Btn kind="danger" onClick={() => stop(r.id)}>Stop</Btn>
                      </span>
                    )}
                  </td>
                </tr>
              ))}
              {runs.length === 0 && (
                <tr><td className="py-4 text-zinc-500">No runs yet.</td></tr>
              )}
            </tbody>
          </table>
        </Card>
      </div>

      {selected && (
        <Card title={`Log · ${selected.taskName} · ${selected.id}`}
          right={<span className="flex items-center gap-2"><StateBadge state={selected.state} />
            {selected.artifacts.length > 0 && <Badge kind="ok">{selected.artifacts.length} artifacts</Badge>}</span>}>
          <pre className="scroll rounded border border-zinc-800 bg-zinc-950 p-3 text-xs leading-5 font-mono" style={{ maxHeight: "40vh" }}>
            {log || "(empty)"}
          </pre>
          {selected.artifacts.length > 0 && (
            <div className="mt-2 text-xs text-zinc-500">
              {selected.artifacts.map((a) => <div key={a.path}>{a.path} ({a.size} B)</div>)}
            </div>
          )}
        </Card>
      )}
    </div>
  );
}

function StateBadge({ state }: { state: string }) {
  const kind = state === "success" ? "ok" : state === "failed" ? "warn" : state === "running" ? "running" : undefined;
  return <Badge kind={kind}>{state}</Badge>;
}
