import { useEffect, useState, type ReactNode } from "react";
import Dashboard from "./screens/Dashboard";
import Repos from "./screens/Repos";
import RepoDetail from "./screens/RepoDetail";
import FileView from "./screens/FileView";
import DiffScreen from "./screens/DiffScreen";
import PullRequests from "./screens/PullRequests";
import Sync from "./screens/Sync";
import Updates from "./screens/Updates";
import Tasks from "./screens/Tasks";
import Settings from "./screens/Settings";

export interface Route {
  name: string;
  params: string[];
}

export function parseHash(): Route {
  const h = window.location.hash.replace(/^#\/?/, "");
  const [path, query] = h.split("?");
  const params = path.split("/").filter(Boolean).map(decodeURIComponent);
  const q = new URLSearchParams(query || "");
  const name = params[0] || "dashboard";
  return { name, params: params.slice(1), ...Object.fromEntries(q) && { query: q } } as Route & { query: URLSearchParams };
}

export function navigate(hash: string) {
  window.location.hash = hash;
}

const NAV = [
  { id: "dashboard", label: "Dashboard", icon: "▤" },
  { id: "repos", label: "Repositories", icon: "▦" },
  { id: "updates", label: "Updates", icon: "↓" },
  { id: "prs", label: "Pull requests", icon: "⑂" },
  { id: "sync", label: "Fork sync", icon: "⇄" },
  { id: "tasks", label: "Tasks", icon: "⚙" },
  { id: "settings", label: "Settings", icon: "⚒" },
];

export default function App() {
  const [route, setRoute] = useState<Route>(parseHash());
  useEffect(() => {
    const on = () => setRoute(parseHash());
    window.addEventListener("hashchange", on);
    return () => window.removeEventListener("hashchange", on);
  }, []);

  const active = route.name;

  let screen: ReactNode;
  switch (route.name) {
    case "repos":
      screen = <Repos />;
      break;
    case "repo":
      screen = <RepoDetail id={Number(route.params[0])} tab={route.params[1] || "overview"} />;
      break;
    case "file":
      screen = <FileView id={Number(route.params[0])} path={(route as any).query?.get("path") || ""} />;
      break;
    case "diff":
      screen = <DiffScreen id={Number(route.params[0])} />;
      break;
    case "prs":
      screen = <PullRequests id={route.params[0] ? Number(route.params[0]) : 0} />;
      break;
    case "sync":
      screen = <Sync id={route.params[0] ? Number(route.params[0]) : 0} />;
      break;
    case "updates":
      screen = <Updates />;
      break;
    case "tasks":
      screen = <Tasks id={route.params[0] ? Number(route.params[0]) : 0} />;
      break;
    case "settings":
      screen = <Settings />;
      break;
    default:
      screen = <Dashboard />;
  }

  return (
    <div className="flex h-full">
      <nav className="flex w-52 shrink-0 flex-col border-r border-zinc-800 bg-zinc-950 p-3">
        <div className="mb-4 px-2 text-lg font-bold tracking-tight text-zinc-100">
          Repo<span className="text-sky-500">Hub</span>
        </div>
        {NAV.map((item) => {
          const isActive =
            active === item.id ||
            (item.id === "repos" && (active === "repo" || active === "file" || active === "diff")) ||
            (item.id === "prs" && active === "prs") ||
            (item.id === "sync" && active === "sync");
          return (
            <button
              key={item.id}
              onClick={() => navigate(`#/${item.id}`)}
              className={`mb-1 flex items-center gap-2 rounded px-3 py-2 text-left text-sm ${
                isActive ? "bg-zinc-800 text-zinc-100" : "text-zinc-400 hover:bg-zinc-900 hover:text-zinc-200"
              }`}
            >
              <span className="w-4 text-center">{item.icon}</span>
              {item.label}
            </button>
          );
        })}
        <div className="mt-auto px-2 text-[10px] text-zinc-600">local-first · offline kit</div>
      </nav>
      <main className="flex-1 overflow-auto p-6">{screen}</main>
    </div>
  );
}
