import { useState } from "react";
import { Copy, FileText } from "lucide-react";
import { useRead } from "./api";
import { bytes, date, Modal, Problem } from "./common";
import { usePage } from "./pages";

export type Location = { path: string; path_bytes?: string };
export type Selection = Location & { snapshot_id: string };
export type Hit = Selection & {
  library_name: string;
  library_id: string;
  first_seen: string;
  last_seen: string;
  current: boolean;
  captured_at: string;
  file: {
    name: string;
    size: number;
    mtime: string;
    blake3?: string;
    md5?: string;
    verified_at?: string;
    object?: {
      key: string;
      checksum_source: string;
      etag?: string;
      storage_class?: string;
    };
  };
  error?: string;
  copies?: string;
  history: string;
};
export function param(item: Location, name = "path") {
  return item.path_bytes
    ? { [name + "_bytes"]: item.path_bytes }
    : { [name]: item.path };
}
export function CopyPath({ item }: { item: Location }) {
  const [message, set] = useState("");
  const path = item.path_bytes ?? item.path;
  return (
    <div className="row">
      <button
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(path);
            set("Copied");
          } catch {
            set("Copy the selected path manually.");
          }
        }}
      >
        <Copy />
        {item.path_bytes ? "Copy path bytes (Base64)" : "Copy path"}
      </button>
      {message && <small role="status">{message}</small>}
      {(item.path_bytes || message.startsWith("Copy ")) && (
        <input
          aria-label="Path to copy"
          autoFocus
          readOnly
          value={path}
          onFocus={(e) => e.target.select()}
        />
      )}
    </div>
  );
}
function History({ route }: { route: string }) {
  const page = usePage<{
    snapshot_id: string;
    captured_at: string;
    change: string;
    from?: Location;
    to?: Location;
  }>(route);
  return (
    <>
      <h3>Path history</h3>
      {page.items.map((row) => (
        <div key={row.snapshot_id} className="history">
          <b>{row.change[0].toUpperCase() + row.change.slice(1)}</b> ·{" "}
          {date(row.captured_at)}
          {row.from && <p>From {row.from.path}</p>}
          {row.to && <p>To {row.to.path}</p>}
        </div>
      ))}
      {page.controls}
    </>
  );
}
function Copies({ item, open }: { item: Hit; open: (x: Hit) => void }) {
  const page = usePage<Hit>(item.copies!);
  return (
    <>
      <h3>Current BLAKE3 matches</h3>
      {page.data && !page.items.length && <p>No current matches.</p>}
      {page.items.map((hit) => (
        <div key={hit.snapshot_id + ":" + (hit.path_bytes ?? hit.path)}>
          <button
            className="flat file"
            disabled={
              item.snapshot_id === hit.snapshot_id &&
              item.path === hit.path &&
              item.path_bytes === hit.path_bytes
            }
            onClick={() => open(hit)}
          >
            <FileText />
            {hit.library_name} · {hit.path}
          </button>
        </div>
      ))}
      {page.controls}
    </>
  );
}
export function Details({
  selection,
  close,
}: {
  selection: Selection;
  close: () => void;
}) {
  const [trail, set] = useState([selection]);
  const item = trail.at(-1)!;
  const query = useRead<Hit>(
    "snapshots/" +
      item.snapshot_id +
      "/entry?" +
      new URLSearchParams(param(item)),
  );
  const hit = query.data;
  return (
    <Modal title="File details" close={close}>
      {trail.length > 1 && (
        <button onClick={() => set(trail.slice(0, -1))}>
          Back to previous file
        </button>
      )}
      <Problem error={query.error} />
      {hit ? (
        <div
          className="detail"
          key={item.snapshot_id + ":" + (item.path_bytes ?? item.path)}
        >
          <h3>{hit.path}</h3>
          <CopyPath item={hit} />
          <dl>
            {Object.entries({
              Library: hit.library_name,
              Snapshot: date(hit.captured_at),
              Size: bytes(hit.file.size) + " (" + hit.file.size + " bytes)",
              Modified: date(hit.file.mtime),
              "First seen": date(hit.first_seen),
              "Last seen": date(hit.last_seen),
              BLAKE3: hit.file.blake3 ?? "Unverified",
              MD5: hit.file.md5,
              "Verified at": hit.file.verified_at && date(hit.file.verified_at),
              "Object key": hit.file.object?.key,
              "Checksum source": hit.file.object?.checksum_source,
              ETag: hit.file.object?.etag,
              "Storage class": hit.file.object?.storage_class,
            }).map(
              ([label, v]) =>
                v && (
                  <div key={label}>
                    <dt>{label}</dt>
                    <dd>{v}</dd>
                  </div>
                ),
            )}
          </dl>
          {hit.error && <p role="alert">{hit.error}</p>}
          {hit.copies ? (
            <Copies item={hit} open={(other) => set([...trail, other])} />
          ) : (
            <p>No BLAKE3 fingerprint for this observation.</p>
          )}
          <History route={hit.history} />
        </div>
      ) : (
        !query.error && <p>Loading file…</p>
      )}
    </Modal>
  );
}
