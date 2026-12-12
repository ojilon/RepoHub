import React from "react";

export function Card({ title, children, right }: { title?: string; children: React.ReactNode; right?: React.ReactNode }) {
  return (
    <div className="rounded-lg border border-zinc-800 bg-zinc-900/60 p-4">
      {(title || right) && (
        <div className="mb-3 flex items-center justify-between">
          {title && <h3 className="text-sm font-semibold uppercase tracking-wide text-zinc-400">{title}</h3>}
          {right}
        </div>
      )}
      {children}
    </div>
  );
}

export function Badge({ kind, children }: { kind?: string; children: React.ReactNode }) {
  const color =
    kind === "ok" || kind === "success" || kind === "merged" || kind === "clean"
      ? "bg-emerald-950 text-emerald-400 border-emerald-800"
      : kind === "warn" || kind === "conflict" || kind === "failed"
        ? "bg-red-950 text-red-400 border-red-800"
        : kind === "info" || kind === "open" || kind === "running"
          ? "bg-sky-950 text-sky-400 border-sky-800"
          : "bg-zinc-800 text-zinc-400 border-zinc-700";
  return (
    <span className={`inline-block rounded border px-1.5 py-0.5 text-xs ${color}`}>{children}</span>
  );
}

export function Btn({
  onClick,
  children,
  kind = "default",
  disabled,
  title,
}: {
  onClick?: () => void;
  children: React.ReactNode;
  kind?: "default" | "primary" | "danger";
  disabled?: boolean;
  title?: string;
}) {
  const cls =
    kind === "primary"
      ? "bg-sky-700 hover:bg-sky-600 border-sky-600"
      : kind === "danger"
        ? "bg-red-900 hover:bg-red-800 border-red-800"
        : "bg-zinc-800 hover:bg-zinc-700 border-zinc-700";
  return (
    <button
      title={title}
      disabled={disabled}
      onClick={onClick}
      className={`rounded border px-3 py-1.5 text-sm text-zinc-100 disabled:opacity-40 ${cls}`}
    >
      {children}
    </button>
  );
}

export function ErrorMsg({ err }: { err: string | null }) {
  if (!err) return null;
  return <div className="rounded border border-red-900 bg-red-950/60 px-3 py-2 text-sm text-red-400">{err}</div>;
}

export function Loading({ what }: { what: string }) {
  return <div className="p-6 text-sm text-zinc-500 animate-pulse">Loading {what}…</div>;
}

export function fmtBytes(n: number): string {
  if (!n && n !== 0) return "-";
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  let v = n;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(v < 10 && i > 0 ? 1 : 0)} ${units[i]}`;
}

export function fmtTime(s: string): string {
  if (!s) return "-";
  try {
    const d = new Date(s);
    if (isNaN(d.getTime())) return s;
    return d.toLocaleString();
  } catch {
    return s;
  }
}

/** Unified diff renderer with per-line coloring. */
export function DiffView({ text, maxHeight = "28rem" }: { text: string; maxHeight?: string }) {
  if (!text.trim()) return <div className="text-sm text-zinc-500">No changes.</div>;
  const lines = text.split("\n");
  return (
    <pre
      className="scroll rounded border border-zinc-800 bg-zinc-950 p-3 text-xs leading-5 font-mono"
      style={{ maxHeight }}
    >
      {lines.map((l, i) => {
        let cls = "";
        if (l.startsWith("+++") || l.startsWith("---")) cls = "diff-meta";
        else if (l.startsWith("@@")) cls = "diff-hunk";
        else if (l.startsWith("+")) cls = "diff-add";
        else if (l.startsWith("-")) cls = "diff-del";
        else if (l.startsWith("diff ") || l.startsWith("index ")) cls = "diff-meta";
        return (
          <div key={i} className={cls}>
            {l || " "}
          </div>
        );
      })}
    </pre>
  );
}
