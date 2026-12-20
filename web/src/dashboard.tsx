import { useState } from "react";
import {
  Files,
  HardDrive,
  Layers3,
  Plus,
  ShieldCheck,
  Upload,
} from "lucide-react";
import type { Catalog, Library } from "./api";
import { bytes, date, Device, State, kinds, source } from "./common";
import { Register, ScanControls } from "./controls";
import { ImportInventory } from "./inventory";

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
            <path fill="#88c0d0" d="M0 0l70-35 77 38v14l-70 35L0 14z" />
            <path fill="#e5e9f0" d="M0 0l70-35 77 38-70 35z" />
            <path fill="#5e81ac" d="M77 38l70-35v14L77 52z" />
            <path d="M11 12l18 9m26 13 3 1.5m6 3 3 1.5M90 39l43-22" />
          </g>
        ))}
        <path d="M135 40l19-10 20 10-19 10zM135 46l20 10 19-10" />
      </g>
    </svg>
  );
}
function Summary({ lib, activity }: { lib: Library; activity: boolean }) {
  return (
    <article>
      <div className="bar">
        <div className="identity">
          <Device lib={lib} />
          <div>
            <h3>
              <a href={"#libraries/" + lib.id}>{lib.name}</a>
            </h3>
            <small>
              {kinds[lib.type]}
              {lib.imported ? " · Imported" : ""} · {source(lib)}
            </small>
          </div>
        </div>
        <State value={lib.status} />
      </div>
      {!activity && lib.snapshot_id && (
        <div className="stats">
          {Object.entries({
            Files: lib.files.toLocaleString("en"),
            Indexed: bytes(lib.bytes),
            "Unique verified": bytes(lib.unique_verified_bytes),
            Duplicates: lib.duplicates,
            Unhashed: lib.unhashed,
            ...(lib.s3 ? { "Checksum only": lib.checksum_only ?? 0 } : {}),
            Errors: lib.errors,
          }).map(([label, n]) => (
            <span key={label}>
              {label === "Duplicates" ? (
                <a
                  aria-label={"Duplicates " + n + " on " + lib.name}
                  href={
                    "#libraries/" + lib.id + "/duplicates/" + lib.snapshot_id
                  }
                >
                  Duplicates <b>{n}</b>
                </a>
              ) : (
                <>
                  {label} <b>{n}</b>
                </>
              )}
            </span>
          ))}
        </div>
      )}
      <div className="bar summary">
        <div>
          {lib.last_scan ? (
            <p>Last scan · {date(lib.last_scan)}</p>
          ) : (
            <p>No snapshot yet</p>
          )}
          {lib.delivered_at && (
            <small>Uploaded · {date(lib.delivered_at)}</small>
          )}
          {lib.snapshot_id && !lib.files && <p>Library appears empty</p>}
        </div>
        <div className="row">
          <ScanControls lib={lib} />
          {!lib.scan_id && (
            <a className="btn" href={"#libraries/" + lib.id}>
              {lib.snapshot_id ? "Browse" : "Manage"}
            </a>
          )}
        </div>
      </div>
    </article>
  );
}
export function Dashboard({
  catalog,
  view,
}: {
  catalog: Catalog;
  view: string;
}) {
  const libs = catalog.items;
  const [add, setAdd] = useState(false);
  const [upload, setUpload] = useState(false),
    [accepted, setAccepted] = useState(false);
  const actions = (
    <div className="row actions">
      <button className="primary" onClick={() => setAdd(true)}>
        <Plus />
        Add library
      </button>
      <button
        onClick={() => {
          setAccepted(false);
          setUpload(true);
        }}
      >
        <Upload />
        Import inventory
      </button>
    </div>
  );
  const sum = (field: "files" | "bytes" | "unhashed" | "checksum_only") =>
    libs.reduce((n, l) => n + (l[field] ?? 0), 0);
  const verified = sum("files") - sum("unhashed") - sum("checksum_only");
  const activity = view === "activity";
  const items = activity
    ? [...libs].sort(
        (a, b) =>
          Number(!!b.scan_id) - Number(!!a.scan_id) ||
          String(b.last_scan ?? "").localeCompare(a.last_scan ?? ""),
      )
    : libs;
  return (
    <>
      {view === "dashboard" && (
        <section className="metrics" aria-label="Inventory totals">
          {(
            [
              ["Libraries", libs.length, Layers3],
              ["Files", sum("files").toLocaleString("en"), Files],
              ["Indexed size", bytes(sum("bytes")), HardDrive],
              ["Verified files", verified.toLocaleString("en"), ShieldCheck],
            ] as const
          ).map(([label, value, Icon]) => (
            <div key={label}>
              <span>
                <Icon />
                {label}
              </span>
              <strong>{value}</strong>
            </div>
          ))}
        </section>
      )}
      {activity && (
        <p className="intro">
          Active server scans and the last snapshot of each library. Laptop
          scans appear after upload.
        </p>
      )}
      {accepted && (
        <p className="intro" role="status">
          Inventory accepted
        </p>
      )}
      {!libs.length ? (
        <section className="empty">
          <ServerArt />
          <h2>Add your first library</h2>
          <p>
            Index a folder on this server or an S3 bucket. For a drive connected
            to your laptop, import its FileScan inventory.
          </p>
          {actions}
        </section>
      ) : (
        <>
          {!activity && (
            <div className="bar group">
              <h2>
                {view === "libraries" ? "All libraries" : "Libraries"}{" "}
                <small>{libs.length}</small>
              </h2>
              {actions}
            </div>
          )}
          <div className="panel">
            {items.map((lib) => (
              <Summary key={lib.id} lib={lib} activity={activity} />
            ))}
          </div>
        </>
      )}

      {upload && (
        <ImportInventory
          close={() => setUpload(false)}
          done={() => {
            setUpload(false);
            setAccepted(true);
          }}
        />
      )}
      {add && <Register catalog={catalog} close={() => setAdd(false)} />}
    </>
  );
}
