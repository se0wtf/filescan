import { useState } from "react";
import { Pause, Play, ScanLine, Square } from "lucide-react";
import { useAction, useRead, type Library, type Catalog } from "./api";
import { bytes, Modal, Problem, kinds, source } from "./common";
export function Register({
  catalog,
  close,
  lib,
}: {
  catalog: Catalog;
  close: () => void;
  lib?: Library;
}) {
  const roots = (catalog.roots ?? []).filter(
    (root) =>
      !catalog.items.some(
        (l) => !l.imported && l.id !== lib?.id && l.root.path === root,
      ),
  );
  const connections = catalog.s3_connections ?? [];
  const [kind, setKind] = useState<string>(
    lib?.type || (!roots.length && connections.length ? "s3" : "local"),
  );
  const cloud = kind === "s3";
  const available = cloud ? connections.length : roots.length;
  const action = useAction(close);
  return (
    <Modal title={lib ? "Confirm remount" : "Add library"} close={close}>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          const values = Object.fromEntries(new FormData(e.currentTarget));
          action.mutate({
            route: "libraries",
            body: {
              ...values,
              type: kind,
              library_id: lib?.id,
              exclude:
                lib?.exclude ??
                String(values.exclude ?? "")
                  .split("\n")
                  .map((s) => s.trim())
                  .filter(Boolean),
            },
          });
        }}
      >
        {lib ? (
          <p>
            Choose the new mount for {lib.name}. FileScan will check its
            identity before updating the catalog.
          </p>
        ) : (
          <>
            <label>
              Library name
              <input
                name="name"
                required
                maxLength={200}
                placeholder="e.g. Photo archive"
              />
            </label>
            <label>
              Storage type
              <select value={kind} onChange={(e) => setKind(e.target.value)}>
                {Object.entries(kinds).map(([v, n]) => (
                  <option key={v} value={v}>
                    {n}
                  </option>
                ))}
              </select>
            </label>
          </>
        )}
        {!available ? (
          <p>
            {cloud
              ? "Configure a named S3 connection in the server TOML file, then restart FileScan."
              : "No unused server folders. Start FileScan with --roots /path/to/folder or import a laptop inventory."}
          </p>
        ) : (
          <>
            {cloud ? (
              <>
                <label>
                  Connection
                  <select name="connection">
                    {connections.map((c) => (
                      <option key={c}>{c}</option>
                    ))}
                  </select>
                </label>
                <label>
                  Bucket
                  <input name="bucket" required />
                </label>
                <label>
                  Prefix (optional)
                  <input name="prefix" placeholder="Photos/" />
                </label>
              </>
            ) : (
              <label>
                Server folder
                <select name="root">
                  {roots.map((r) => (
                    <option key={r}>{r}</option>
                  ))}
                </select>
              </label>
            )}
            {!lib && (
              <label>
                Exclude patterns (one per line)
                <textarea name="exclude" rows={2} placeholder="*.tmp" />
              </label>
            )}
            <p>
              Scans are read-only. Hidden files and folders are excluded by
              default.
            </p>
          </>
        )}
        <Problem error={action.error} />
        <button className="primary" disabled={!available || action.isPending}>
          {lib ? "Confirm remount" : "Create library"}
        </button>
      </form>
    </Modal>
  );
}
function Start({ lib, close }: { lib: Library; close: () => void }) {
  const action = useAction(close);
  const cloud = !!lib.s3;
  const [mode, setMode] = useState(
    cloud ? "metadata" : lib.type === "network" ? "quick" : "incremental",
  );
  return (
    <Modal title={"Scan " + lib.name} close={close}>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          const values = new FormData(e.currentTarget);
          action.mutate({
            route: "scans",
            body: {
              library_id: lib.id,
              mode,
              workers: Number(values.get("workers")),
              bytes_per_second: Number(values.get("rate")),
              include_hidden: values.has("hidden"),
            },
          });
        }}
      >
        <p>{source(lib)}</p>
        {cloud ? (
          <p>
            Metadata only. Lists objects and requests headers without
            downloading content.
          </p>
        ) : (
          <label>
            Scan mode
            <select value={mode} onChange={(e) => setMode(e.target.value)}>
              <option value="incremental">
                Incremental · reuse unchanged hashes
              </option>
              <option value="full">Full · hash every file</option>
              <option value="quick">Quick · metadata only</option>
            </select>
          </label>
        )}
        <label>
          Workers
          <input
            type="number"
            min={1}
            max={64}
            defaultValue={1}
            name="workers"
            required
          />
        </label>
        {!cloud && mode !== "quick" && (
          <label>
            Read limit in bytes/s (0 for unlimited)
            <input type="number" min={0} defaultValue={0} name="rate" />
          </label>
        )}
        <label className="row">
          <input type="checkbox" name="hidden" />
          Include hidden files and folders
        </label>
        <Problem error={action.error} />
        <button className="primary" disabled={action.isPending}>
          Start scan
        </button>
      </form>
    </Modal>
  );
}
type Scan = {
  files: number;
  errors: number;
  bytes_read: number;
  status: string;
  warning?: string;
};
function Progress({ id }: { id: string }) {
  const scan = useRead<Scan>("scans/" + id, 1000);
  const action = useAction();
  const send = (name: string, body = {}) =>
    action.mutate({ route: "scans/" + id + "/" + name, body });
  const s = scan.data;
  if (!s) return <Problem error={scan.error} />;
  const confirm = s.status === "confirmation_required";
  return (
    <div className="progress">
      <p>
        {s.files.toLocaleString("en")} files · {bytes(s.bytes_read)} read ·{" "}
        {s.errors} errors
      </p>
      {s.warning && <p role="alert">{s.warning}</p>}
      <div className="row">
        {s.status === "running" && (
          <button disabled={action.isPending} onClick={() => send("pause")}>
            <Pause />
            Pause
          </button>
        )}
        {(s.status === "paused" || s.status === "failed" || confirm) && (
          <button
            disabled={action.isPending}
            onClick={() => send("resume", { confirm_empty: confirm })}
          >
            <Play />
            {confirm ? "Accept empty snapshot" : "Resume"}
          </button>
        )}
        {["running", "paused", "failed", "confirmation_required"].includes(
          s.status,
        ) && (
          <button disabled={action.isPending} onClick={() => send("cancel")}>
            <Square />
            Cancel scan
          </button>
        )}
      </div>
      <Problem error={action.error || scan.error} />
    </div>
  );
}
export function ScanControls({ lib }: { lib: Library }) {
  const [start, open] = useState(false);
  const retry = useAction();
  if (lib.scan_id) return <Progress id={lib.scan_id} />;
  if (lib.imported || lib.disabled) return null;
  return (
    <>
      <button onClick={() => open(true)}>
        <ScanLine />
        Scan
      </button>
      {lib.errors > 0 && (
        <button
          disabled={retry.isPending}
          onClick={() =>
            retry.mutate({ route: "scans/" + lib.snapshot_id + "/retry" })
          }
        >
          Retry errors
        </button>
      )}
      <Problem error={retry.error} />
      {start && <Start lib={lib} close={() => open(false)} />}
    </>
  );
}
