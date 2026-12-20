import { Duplicates } from "./duplicates";
import { Compare } from "./compare";
import { FileSearch } from "./search";
import { LibraryView } from "./library";
import { useState, useEffect } from "react";
import { createRoot } from "react-dom/client";
import {
  QueryClient,
  QueryClientProvider,
  useQueryClient,
} from "@tanstack/react-query";
import { Dashboard } from "./dashboard";
import {
  Activity,
  ArrowLeftRight,
  Database,
  LayoutGrid,
  LibraryBig,
  Monitor,
  Moon,
  RefreshCw,
  ScanLine,
  Search,
  Settings2,
  Sun,
} from "lucide-react";
import { Retention } from "./retention";
import { type Settings, useCatalog, useRead } from "./api";
import { Problem } from "./common";
import "@fontsource-variable/inter/index.css";
import "./style.css";
function Theme() {
  const [choice, choose] = useState(localStorage.getItem("theme") || "system");
  useEffect(() => {
    document.documentElement.dataset.theme = choice;
    localStorage.setItem("theme", choice);
  }, [choice]);
  return (
    <div className="themes" role="group" aria-label="Appearance">
      {(
        [
          ["light", Sun],
          ["system", Monitor],
          ["dark", Moon],
        ] as const
      ).map(([name, Icon]) => (
        <button
          key={name}
          title={name + " theme"}
          aria-label={name + " theme"}
          aria-pressed={name === choice}
          onClick={() => choose(name)}
        >
          <Icon size={17} />
        </button>
      ))}
    </div>
  );
}
const links = [
  ["dashboard", "Dashboard", LayoutGrid],
  ["libraries", "Libraries", LibraryBig],
  ["compare", "Compare", ArrowLeftRight],
  ["search", "Search", Search],
  ["activity", "Activity", Activity],
  ["settings", "Settings", Settings2],
] as const;
const current = () => location.hash.slice(1) || "dashboard";
function App() {
  const [page, setPage] = useState(current);
  const [revision, setRevision] = useState(0);
  const client = useQueryClient();
  const catalog = useCatalog();
  const settings = useRead<Settings>("settings");
  const route = links.find((l) => l[0] === page.split("/")[0]) ?? links[0];
  const duplicateRoute =
    /^libraries\/([a-f0-9-]+)\/duplicates\/([a-f0-9-]+)$/.exec(page);
  const error = catalog.error || settings.error;
  useEffect(() => {
    const navigate = () => {
      setPage(current());
      window.scrollTo(0, 0);
    };
    const key = (e: KeyboardEvent) => {
      if (
        (e.ctrlKey || e.metaKey) &&
        e.key.toLowerCase() === "k" &&
        !document.querySelector("dialog[open]")
      ) {
        e.preventDefault();
        location.hash = "search";
        document.getElementById("filename")?.focus();
      }
    };
    window.addEventListener("hashchange", navigate);
    window.addEventListener("keydown", key);
    return () => {
      window.removeEventListener("hashchange", navigate);
      window.removeEventListener("keydown", key);
    };
  }, []);
  useEffect(() => {
    document.title = route[1] + " · FileScan";
    if (page === "search") document.getElementById("filename")?.focus();
    else document.querySelector("h1")?.focus({ preventScroll: true });
  }, [page, route]);
  return (
    <>
      <a
        className="skip"
        href="#content"
        onClick={(e) => {
          e.preventDefault();
          document.querySelector("main")?.focus();
        }}
      >
        Skip to content
      </a>
      <aside>
        <a href="#dashboard" className="brand">
          <span>
            <ScanLine size={23} />
          </span>
          FileScan
        </a>
        <nav aria-label="Main">
          {links.map(([href, name, Icon]) => (
            <a
              key={href}
              href={"#" + href}
              aria-current={route[0] === href ? "page" : undefined}
            >
              <Icon />
              {name}
              {href === "search" && <kbd aria-hidden="true">Ctrl K</kbd>}
            </a>
          ))}
        </nav>
        <div className="system">
          <div className="online">
            <i className={error ? "offline" : ""} />
            {error
              ? "Server unavailable"
              : catalog.data
                ? "Server online"
                : "Connecting…"}
          </div>
          <Theme />
        </div>
      </aside>
      <main id="content" tabIndex={-1}>
        <div className="bar title">
          <h1 tabIndex={-1}>{route[1]}</h1>
          <button
            className="icon"
            aria-label="Refresh"
            title="Refresh"
            onClick={async () => {
              await client.invalidateQueries();
              setRevision((n) => n + 1);
            }}
          >
            <RefreshCw size={17} />
          </button>
        </div>
        <Problem error={error} />
        {!catalog.data && !error && <p role="status">Loading libraries…</p>}
        {route[0] === "settings" ? (
          settings.data && (
            <div className="settings">
              <section>
                <h2>
                  <Database />
                  Server
                </h2>
                <dl>
                  {[
                    ["Address", settings.data.listen],
                    ["Database", settings.data.database],
                    ["Engine", "SQLite · WAL"],
                    ["Ingest token", "Configured"],
                  ].map(([label, v]) => (
                    <div key={label}>
                      <dt>{label}</dt>
                      <dd>{v}</dd>
                    </div>
                  ))}
                </dl>
              </section>
              <Retention
                key={revision}
                setting={settings.data.retention}
                saved={(retention) =>
                  client.setQueryData(["settings"], {
                    ...settings.data,
                    retention,
                  })
                }
              />
            </div>
          )
        ) : catalog.data && page === "compare" ? (
          <Compare libraries={catalog.data.items} />
        ) : catalog.data && page === "search" ? (
          <FileSearch libraries={catalog.data.items} />
        ) : catalog.data && duplicateRoute ? (
          <Duplicates
            key={page}
            library={catalog.data.items.find((l) => l.id === duplicateRoute[1])}
            snapshot={duplicateRoute[2]}
          />
        ) : catalog.data && page.startsWith("libraries/") ? (
          <LibraryView
            key={page}
            catalog={catalog.data}
            id={page.split("/")[1]}
          />
        ) : (
          catalog.data && (
            <Dashboard key={page} catalog={catalog.data} view={route[0]} />
          )
        )}
      </main>
    </>
  );
}
const client = new QueryClient({
  defaultOptions: {
    queries: { gcTime: 0, retry: false, refetchOnWindowFocus: false },
  },
});
createRoot(document.getElementById("root")!).render(
  <QueryClientProvider client={client}>
    <App />
  </QueryClientProvider>,
);
