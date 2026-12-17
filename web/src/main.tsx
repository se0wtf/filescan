import { useState, useEffect } from "react";
import { createRoot } from "react-dom/client";
import {
  Database,
  ScanLine,
  Sun,
  Moon,
  Monitor,
  RefreshCw,
} from "lucide-react";
import { Retention, type Setting } from "./retention";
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
function ServerArt() {
  return (
    <svg
      className="art"
      viewBox="0 0 310 160"
      aria-hidden="true"
      fill="none"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <g stroke="currentColor" opacity=".32" strokeDasharray="3 5">
        <path d="M0 56l175 100L302 83M50 0l256 146M30 150L295 0M0 105L182 0M84 160L309 30" />
      </g>
      <g stroke="currentColor" strokeWidth="1.5">
        <path
          fill="currentColor"
          opacity=".16"
          d="M87 112l76-40 74 40-76 40z"
        />
        {[86, 62, 38].map((y) => (
          <g key={y} transform={"translate(86 " + y + ")"}>
            <path fill="#8ad8bf" d="M0 0l70-35 77 38v14l-70 35L0 14z" />
            <path fill="#eafff6" d="M0 0l70-35 77 38-70 35z" />
            <path fill="#46b79c" d="M77 38l70-35v14L77 52z" />
            <path d="M11 12l18 9m26 13 3 1.5m6 3 3 1.5M90 39l43-22" />
          </g>
        ))}
        <path d="M135 40l19-10 20 10-19 10zM135 46l20 10 19-10" />
      </g>
    </svg>
  );
}
type Info = { database: string; listen: string; retention: Setting };
function App() {
  const [info, update] = useState<Info>();
  const [error, setError] = useState(false);
  const [busy, setBusy] = useState(true);
  const [revision, setRevision] = useState(0);
  async function refresh() {
    setBusy(true);
    try {
      const r = await fetch("/api/v1/settings");
      if (!r.ok) throw Error();
      update(await r.json());
      setRevision((n) => n + 1);
      setError(false);
    } catch {
      setError(true);
    } finally {
      setBusy(false);
    }
  }
  useEffect(() => {
    void refresh();
  }, []);
  return (
    <>
      <header>
        <div className="wrap">
          <strong>
            <ScanLine size={25} />
            FileScan
          </strong>
          <Theme />
        </div>
      </header>
      <main className="wrap">
        <div className="heading">
          <h1>Server overview</h1>
          <button className="refresh" disabled={busy} onClick={refresh}>
            <RefreshCw size={15} />
            {busy ? "Checking…" : "Refresh"}
          </button>
        </div>
        <div className="banner">
          <div>
            <div className="eyebrow">FileScan service</div>
            <div className="status" role="status">
              <i className={error ? "failed" : ""} />
              {error
                ? "Server unreachable"
                : busy
                  ? "Checking server"
                  : "Server online"}
            </div>
            <code>
              {error ? "Check your connection and retry." : info?.listen}
            </code>
          </div>
          <ServerArt />
        </div>
        {info && !error && (
          <div className="grid">
            <section>
              <h2>
                <Database />
                Catalog
              </h2>
              <dl>
                {[
                  ["Database", info.database],
                  ["Engine", "SQLite"],
                  ["Journal mode", "WAL"],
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
              setting={info.retention}
              saved={(retention) => update({ ...info, retention })}
            />
          </div>
        )}
      </main>
    </>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
