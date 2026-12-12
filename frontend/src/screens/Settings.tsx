import { useEffect, useState } from "react";
import { Hub, NetStatus, ServerView, SettingsView } from "../wails/hub";
import { Badge, Btn, Card, ErrorMsg, Loading, fmtTime } from "../components";

export default function Settings() {
  const [settings, setSettings] = useState<SettingsView | null>(null);
  const [net, setNet] = useState<NetStatus | null>(null);
  const [server, setServer] = useState<ServerView | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [msg, setMsg] = useState<string | null>(null);
  const [foldersText, setFoldersText] = useState("");

  const load = async () => {
    try {
      const [s, n, srv] = await Promise.all([Hub.GetSettings(), Hub.NetStatus(), Hub.ServerInfo()]);
      setSettings(s);
      setNet(n);
      setServer(srv);
      setFoldersText(s.scanFolders.join("\n"));
      setErr(null);
    } catch (e) {
      setErr(String(e));
    }
  };
  useEffect(() => { load(); }, []);

  const save = async () => {
    if (!settings) return;
    try {
      const updated: SettingsView = {
        ...settings,
        scanFolders: foldersText.split("\n").map((l) => l.trim()).filter(Boolean),
      };
      await Hub.SaveSettings(updated);
      setSettings(updated);
      setMsg("settings saved");
      setErr(null);
    } catch (e) {
      setErr(String(e));
    }
  };

  const toggleServer = async () => {
    try {
      if (server?.running) {
        await Hub.StopServer();
      } else {
        await Hub.StartServer();
      }
      setServer(await Hub.ServerInfo());
      setErr(null);
    } catch (e) {
      setErr(String(e));
    }
  };

  if (!settings) return err ? <div className="space-y-3"><ErrorMsg err={err} /></div> : <Loading what="settings" />;
  const set = <K extends keyof SettingsView>(k: K, v: SettingsView[K]) =>
    setSettings((s) => (s ? { ...s, [k]: v } : s));

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h1 className="text-xl font-bold">Settings</h1>
        <Btn kind="primary" onClick={save}>Save</Btn>
      </div>
      <ErrorMsg err={err} />
      {msg && <div className="rounded border border-emerald-900 bg-emerald-950/60 px-3 py-2 text-sm text-emerald-400">{msg}</div>}

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <Card title="Scan folders (one per line)">
          <textarea value={foldersText} onChange={(e) => setFoldersText(e.target.value)} rows={5}
            placeholder={"C:\\code\nD:\\projects"}
            className="w-full rounded border border-zinc-700 bg-zinc-950 px-3 py-2 text-sm font-mono" />
          <div className="mt-2 text-xs text-zinc-500">Used by “Scan folders” on the Repositories screen. Scans are lazy and skip already-registered repos.</div>
        </Card>

        <Card title="Tools">
          <Field label="git path (empty = discover on PATH)" value={settings.gitPath} onChange={(v) => set("gitPath", v)} />
          <Field label="gh path (optional, passthrough)" value={settings.ghPath} onChange={(v) => set("ghPath", v)} />
          <Field label="gradle path (optional)" value={settings.gradlePath} onChange={(v) => set("gradlePath", v)} />
        </Card>

        <Card title="Clone depth policy (per connection)">
          <label className="text-sm text-zinc-400">
            Wi-Fi depth (0 = full clone)
            <input type="number" min={0} max={10} value={settings.wifiDepth}
              onChange={(e) => set("wifiDepth", Number(e.target.value))}
              className="mt-1 w-full rounded border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-sm" />
          </label>
          <label className="mt-3 block text-sm text-zinc-400">
            Cellular depth (0 = full clone)
            <input type="number" min={0} max={10} value={settings.cellularDepth}
              onChange={(e) => set("cellularDepth", Number(e.target.value))}
              className="mt-1 w-full rounded border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-sm" />
          </label>
          <label className="mt-3 flex items-center gap-2 text-sm text-zinc-400">
            <input type="checkbox" checked={settings.autoSync} onChange={(e) => set("autoSync", e.target.checked)} />
            Auto-fetch when the app opens and the connection is online
          </label>
        </Card>

        <Card title="Phone server (LAN)">
          <label className="text-sm text-zinc-400">
            Bind address
            <input value={settings.serverBind} onChange={(e) => set("serverBind", e.target.value)}
              className="mt-1 w-full rounded border border-zinc-700 bg-zinc-950 px-3 py-1.5 font-mono text-sm" />
          </label>
          <div className="mt-3 flex items-center gap-3">
            <Btn kind={server?.running ? "danger" : "primary"} onClick={toggleServer}>
              {server?.running ? "Stop server" : "Start server"}
            </Btn>
            {server && <Badge kind={server.running ? "ok" : undefined}>{server.running ? "running" : "stopped"}</Badge>}
          </div>
          {server?.running && (
            <div className="mt-3 rounded border border-zinc-800 bg-zinc-950 p-3 text-sm">
              <div>LAN URL: <code className="text-sky-400">{server.lanUrl}</code></div>
              <div>Pairing code: <code className="text-amber-400">{server.code}</code></div>
              <div className="mt-2 text-xs text-zinc-500">
                From the phone: <code>{`curl -s -X POST ${server.lanUrl}/api/pair -d '{"code":"${server.code}"}'`}</code>
                — full docs in docs/api.md.
              </div>
            </div>
          )}
        </Card>

        <Card title="Connection">
          {net && (
            <div className="flex items-center gap-3 text-sm">
              <Badge kind={net.online ? "ok" : "warn"}>{net.online ? `online · ${net.kind}` : "offline"}</Badge>
              <span className="text-zinc-500">
                {net.interfaceName || "?"} · last check {fmtTime(net.checkedAt)}
              </span>
              <Btn onClick={async () => setNet(await Hub.NetStatus())}>Re-check</Btn>
            </div>
          )}
        </Card>
      </div>
    </div>
  );
}

function Field({ label, value, onChange }: { label: string; value: string; onChange: (v: string) => void }) {
  return (
    <label className="mb-3 block text-sm text-zinc-400">
      {label}
      <input value={value} onChange={(e) => onChange(e.target.value)}
        className="mt-1 w-full rounded border border-zinc-700 bg-zinc-950 px-3 py-1.5 font-mono text-sm" />
    </label>
  );
}
