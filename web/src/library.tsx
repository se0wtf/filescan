import { useState } from "react";
import { Pin, PinOff, Settings2 } from "lucide-react";
import { useAction, type Library, type Catalog, type Totals } from "./api";
import {
  bytes,
  date,
  Device,
  kinds,
  source,
  Modal,
  Problem,
  State,
} from "./common";
import { ScanControls, Register } from "./controls";
import { Explorer } from "./explorer";
import { usePage } from "./pages";

function Manage({
  lib,
  catalog,
  close,
}: {
  lib: Library;
  catalog: Catalog;
  close: () => void;
}) {
  const [step, set] = useState("policy");
  const [keep, change] = useState(
    lib.retention === null ? "inherit" : lib.retention === -1 ? "all" : "count",
  );
  const action = useAction(() => {
    close();
    if (step === "remove") location.hash = "libraries";
  });
  const send = (op: string, body: unknown) =>
    action.mutate({ route: "libraries/" + lib.id + "/" + op, body });
  if (step === "mount")
    return <Register lib={lib} catalog={catalog} close={close} />;
  return (
    <Modal title={"Manage " + lib.name} close={close}>
      {step === "remove" ? (
        <div className="stack">
          <p>
            This permanently removes all snapshots and pins for {lib.name} from
            FileScan. Source files will remain untouched.
          </p>
          <button
            className="danger"
            disabled={action.isPending}
            onClick={() => send("remove", { confirmed: true })}
          >
            Remove history
          </button>
        </div>
      ) : (
        <>
          <p>{source(lib)}</p>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              const n = new FormData(e.currentTarget).get("count");
              send(
                "retention",
                keep === "inherit"
                  ? { inherit: true }
                  : { retention: keep === "all" ? -1 : Number(n) },
              );
            }}
          >
            <label>
              Snapshot retention
              <select value={keep} onChange={(e) => change(e.target.value)}>
                <option value="inherit">Use server default</option>
                <option value="all">Keep all snapshots</option>
                <option value="count">Keep a fixed number</option>
              </select>
            </label>
            {keep === "count" && (
              <label>
                Snapshots to keep
                <input
                  type="number"
                  name="count"
                  min="1"
                  defaultValue={
                    lib.retention && lib.retention > 0 ? lib.retention : 10
                  }
                  required
                />
              </label>
            )}
            <p>
              Saving can immediately prune older snapshots. Pins protect
              individual snapshots.
            </p>
            <button disabled={action.isPending} className="primary">
              Save retention
            </button>
          </form>
          <div className="stack">
            {lib.scan_id && (
              <p>Finish or cancel the scan before making changes.</p>
            )}
            {!lib.imported && !lib.s3 && !lib.disabled && (
              <button
                disabled={!!lib.scan_id || action.isPending}
                onClick={() => set("mount")}
              >
                Confirm remount
              </button>
            )}
            <button
              disabled={!!lib.scan_id || action.isPending}
              onClick={() => send("disable", { disabled: !lib.disabled })}
            >
              {lib.disabled ? "Enable" : "Disable"} library
            </button>
            <button
              className="danger"
              disabled={!!lib.scan_id || action.isPending}
              onClick={() => set("remove")}
            >
              Remove library
            </button>
          </div>
        </>
      )}
      <Problem error={action.error} />
    </Modal>
  );
}
function Errors({ id }: { id: string }) {
  const page = usePage<{ path: string; error: string; retryable: boolean }>(
    "scans/" + id + "/errors",
  );
  return (
    <div className="padded">
      {page.items.map((row, i) => (
        <p key={i}>
          {row.path} · {row.error}
          {row.retryable ? " · Retryable" : ""}
        </p>
      ))}
      {page.controls}
    </div>
  );
}
type Snapshot = {
  scan_id: string;
  captured_at: string;
  mode: string;
  pinned: boolean;
  totals: Totals;
  include_hidden: boolean;
  global_exclude?: string[];
  library: Library;
};
function Snapshots({ lib }: { lib: Library }) {
  const page = usePage<Snapshot>("libraries/" + lib.id + "/snapshots");
  const [id, choose] = useState("");
  const selected = page.items.find((s) => s.scan_id === id) ?? page.items[0];
  const action = useAction();
  return (
    <div className="panel">
      {selected && (
        <>
          <div className="padded">
            <div className="row">
              <label className="grow">
                Choose snapshot
                <select
                  value={selected.scan_id}
                  onChange={(e) => choose(e.target.value)}
                >
                  {page.items.map((s) => (
                    <option key={s.scan_id} value={s.scan_id}>
                      {s.scan_id === lib.snapshot_id ? "Latest · " : ""}
                      {date(s.captured_at)} · {s.scan_id.slice(0, 8)}
                      {s.pinned ? " · Pinned" : ""}
                    </option>
                  ))}
                </select>
              </label>
              <button
                className="pin"
                disabled={action.isPending}
                onClick={() => {
                  if (
                    !selected.pinned ||
                    confirm(
                      "Unpin this snapshot? It may be pruned immediately.",
                    )
                  )
                    action.mutate({
                      route: "snapshots/" + selected.scan_id + "/pin",
                      body: { pinned: !selected.pinned },
                    });
                }}
              >
                {selected.pinned ? <PinOff /> : <Pin />}
                {selected.pinned ? "Unpin snapshot" : "Pin snapshot"}
              </button>
            </div>
            <Problem error={action.error} />
            <details>
              <summary>
                {selected.totals.files.toLocaleString("en")} files ·{" "}
                {bytes(selected.totals.bytes)} · {selected.mode} scan ·{" "}
                {selected.totals.errors} errors
              </summary>
              <p>
                Hidden files {selected.include_hidden ? "included" : "excluded"}{" "}
                · {selected.totals.excluded} excluded
              </p>
              <p>
                Exclusions ·{" "}
                {[
                  ...(selected.global_exclude ?? []),
                  ...(selected.library.exclude ?? []),
                ].join(", ") || "None"}
              </p>
              <p>Snapshot ID · {selected.scan_id}</p>
              {selected.totals.errors > 0 && <Errors id={selected.scan_id} />}
            </details>
          </div>
        </>
      )}
      {page.controls}
      {selected && (
        <Explorer key={selected.scan_id} snapshot={selected.scan_id} />
      )}
    </div>
  );
}
export function LibraryView({ catalog, id }: { catalog: Catalog; id: string }) {
  const [manage, show] = useState(false);
  const lib = catalog.items.find((l) => l.id === id);
  if (!lib)
    return (
      <p>
        Library unavailable. <a href="#libraries">All libraries</a>
      </p>
    );
  return (
    <>
      <section className="intro">
        <div className="bar">
          <div className="identity">
            <Device lib={lib} />
            <div>
              <h2>{lib.name}</h2>
              <p>
                {kinds[lib.type]} · {source(lib)}
              </p>
            </div>
          </div>
          <State value={lib.status} />
        </div>
        <div className="row tools">
          <ScanControls lib={lib} />
          <button onClick={() => show(true)}>
            <Settings2 />
            Manage library
          </button>
        </div>
      </section>
      {lib.snapshot_id ? (
        <Snapshots key={lib.snapshot_id} lib={lib} />
      ) : (
        <p>No snapshot yet.</p>
      )}
      {manage && (
        <Manage lib={lib} catalog={catalog} close={() => show(false)} />
      )}
    </>
  );
}
