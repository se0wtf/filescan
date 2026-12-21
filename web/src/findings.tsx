import { HideFolder } from "./hide";
import { folderSummary } from "./folders";
import { createContext, Fragment, useContext, useState } from "react";
import {
  ChevronRight,
  CircleCheck,
  CircleHelp,
  CircleMinus,
  FileDiff,
  Folder,
  Undo2,
} from "lucide-react";
import { bytes, date, Modal } from "./common";
import { CopyPath, param, type Location, type Hit } from "./detail";
import type { Snapshot } from "./compare";
import { usePage } from "./pages";

export type Amount = { count: number; bytes: number };
export type Coverage = {
  contents: Amount;
  verified: Amount;
  count_percent: number | null;
  byte_percent: number | null;
};
export function percent(n: number | null) {
  if (n === null) return "Unavailable";
  if (n > 0 && n < 0.01) return "<0.01%";
  if (n > 99.99 && n < 100) return ">99.99%";
  return Number(n.toFixed(2)) + "%";
}
export const labels: Record<string, string> = {
  missing: "Missing",
  missing_path_unknown: "Missing path, content unknown",
  modified: "Modified",
  exact: "Exact match",
  relocated: "Different path or filename",
  duplicate: "Duplicate",
  extra: "Extra on target",
  checksum: "Checksum match",
  probable: "Probable match",
  ambiguous: "Ambiguous",
  unverified: "Unverified",
  error: "Scan errors",
  excluded: "Excluded",
  all: "All source files",
  copy_short: "Missing copies",
  copy_unknown: "Unresolved copies",
  exact_short: "Missing at expected path",
  exact_unknown: "Unresolved structure",
};
const evidence: Record<string, string> = {
  blake3: "Verified · BLAKE3 and size",
  md5_size: "Checksum only · MD5 and size",
  filename_size: "Probable · Filename and size",
  path_size: "Probable · Relative path and size",
  modified: "Modified at expected path",
};
type Place = Location & { library_id: string };
type Entry = Place & {
  id: number;
  snapshot_id: string;
  file?: Hit["file"] & {
    extension: string;
    reused?: boolean;
    checkpoint?: boolean;
  };
  error?: string;
  reason?: string;
  findings?: string[];
  evidence?: string;
};
type Branch = Place &
  Coverage & {
    direct: boolean;
    total: Amount;
    missing: Amount;
    missing_path_unknown: Amount;
  };
type Mark = { id?: number; scans: string[]; path: string; label: string };
export function useReview() {
  const [marks, set] = useState<Mark[]>([]);
  const [hide, setHide] = useState(false);
  const [selected, open] = useState<Entry>();
  return { marks, set, hide, setHide, selected, open };
}
type Context = ReturnType<typeof useReview> & {
  snapshots: Snapshot[];
  folderScope: Snapshot[];
  mode: string;
  base: string;
  query: Record<string, string>;
  sort: string;
};
export const Review = createContext<Context | null>(null);
function pathKey(item: Location) {
  // Compare bytes even for a non-UTF8 file under a UTF-8 parent.
  return item.path_bytes
    ? atob(item.path_bytes)
    : Array.from(new TextEncoder().encode(item.path), (b) =>
        String.fromCharCode(b),
      ).join("");
}
// A folder can occur on both sides when comparing two dates of one drive.
// Only errors and exclusions aggregate both sides of that comparison.
function reviewItem(item: Entry | Branch, context: Context) {
  const { marks, folderScope } = context;
  const id = "id" in item ? item.id : undefined;
  const scans =
    "snapshot_id" in item
      ? [item.snapshot_id]
      : folderScope
          .filter((s) => s.library.id === item.library_id)
          .map((s) => s.scan_id);
  const path = pathKey(item);
  const owner = marks.find((m) =>
    m.id !== undefined
      ? m.id === id
      : scans.every((scan) => m.scans.includes(scan)) &&
        (path === m.path || path.startsWith(m.path + "/")),
  );
  return { id, scans, path, owner };
}
function MarkButton({ item, label }: { item: Entry | Branch; label: string }) {
  const context = useContext(Review)!;
  const { marks, set } = context;
  const { owner, id, scans, path } = reviewItem(item, context);
  const action = owner ? "Undo " + owner.label : "Acknowledge " + label;
  return (
    <button
      className="flat"
      aria-label={action}
      title={action}
      onClick={() =>
        set(
          owner
            ? marks.filter((m) => m !== owner)
            : [...marks, { id, scans, path, label }],
        )
      }
    >
      {owner ? (
        <>
          <Undo2 />
          Undo
        </>
      ) : (
        <>
          <CircleCheck />
          Acknowledge
        </>
      )}
    </button>
  );
}
function Badge({ name }: { name: string }) {
  const Icon =
    name === "missing"
      ? CircleMinus
      : name === "modified"
        ? FileDiff
        : name === "missing_path_unknown"
          ? CircleHelp
          : undefined;
  return (
    <span className={"finding " + name}>
      {Icon && <Icon size={16} />}
      {labels[name]}
    </span>
  );
}
function Evidence({ entry }: { entry: Entry }) {
  const { snapshots } = useContext(Review)!;
  const snapshot = snapshots.find((s) => s.scan_id === entry.snapshot_id)!;
  const f = entry.file;
  return (
    <div className="evidence">
      {entry.evidence && (
        <strong className={entry.evidence}>{evidence[entry.evidence]}</strong>
      )}
      <h3>{entry.path || "/"}</h3>
      <p>
        {snapshot.library.name} · {date(snapshot.captured_at)}
      </p>
      <CopyPath item={entry} />
      {entry.error || entry.reason}
      {f && (
        <>
          <p>
            {bytes(f.size)} · Modified {date(f.mtime)}
          </p>
          {f.verified_at && (
            <p>
              Verified {date(f.verified_at)} {f.reused && "· Reused"}{" "}
              {f.checkpoint && "· Checkpoint"}
            </p>
          )}
          {f.blake3 && (
            <p>
              BLAKE3 <code>{f.blake3}</code>
            </p>
          )}
          {f.md5 && (
            <p>
              MD5 <code>{f.md5}</code>
            </p>
          )}
          {f.object && (
            <p>
              {f.object.key} · {f.object.checksum_source}
            </p>
          )}
          {!f.blake3 && !f.md5 && <p>Metadata only</p>}
        </>
      )}
    </div>
  );
}
function Candidates({ entry }: { entry: Entry }) {
  const { base, query } = useContext(Review)!;
  const page = usePage<Entry, { hidden?: number }>(
    base +
      "/candidates?entry=" +
      entry.id +
      "&probable=" +
      query.probable +
      (query.hide ? "&hide=" + encodeURIComponent(query.hide) : ""),
  );
  return (
    <div>
      <h3>Evidence on the other side</h3>
      {page.data?.hidden && (
        <p>
          Hidden evidence · {page.data.hidden} matching{" "}
          {page.data.hidden === 1 ? "path" : "paths"} hidden by rules.
        </p>
      )}
      {page.data && !page.items.length && !page.data.hidden && (
        <p>No matching evidence in this view.</p>
      )}
      {page.items.map((row) => (
        <Evidence key={row.id} entry={row} />
      ))}
      {page.controls}
    </div>
  );
}
export function FileEvidence() {
  const { selected, open } = useContext(Review)!;
  return selected ? (
    <Modal title="File evidence" close={() => open(undefined)}>
      <div className="split">
        <div>
          <h3>Selected path</h3>
          <Evidence entry={selected} />
        </div>
        {selected.file && <Candidates entry={selected} />}
      </div>
    </Modal>
  ) : null;
}
function FileLine({ entry }: { entry: Entry }) {
  const { snapshots, open, mode } = useContext(Review)!;

  const name = snapshots.find((s) => s.scan_id === entry.snapshot_id)?.library
    .name;
  return (
    <div className="findingRow">
      <button className="flat inspect" onClick={() => open(entry)}>
        <strong>{entry.path || "/"}</strong>
        <small>
          {name} ·{" "}
          {entry.file ? bytes(entry.file.size) : entry.error || entry.reason}
        </small>
      </button>
      <div className="row">
        <HideFolder item={entry} library={entry.library_id} />
        {entry.findings
          ?.filter(
            (n) =>
              (!n.includes("_short") && !n.endsWith("_unknown")) ||
              n === "missing_path_unknown" ||
              n.startsWith(mode + "_"),
          )
          .map((n) => (
            <Badge key={n} name={n} />
          ))}
      </div>
      <MarkButton item={entry} label={entry.path} />
    </div>
  );
}
function FolderLine({
  folder,
  params,
}: {
  folder: Branch;
  params: Record<string, string>;
}) {
  const [expanded, toggle] = useState(false);
  const { snapshots } = useContext(Review)!;
  const label = folder.direct
    ? "files in " + (folder.path || "/")
    : folder.path;

  const { direct, library_id } = folder;
  const child: Record<string, string> = {
    ...params,
    library_id,
    ...param(folder, "folder"),
    view: direct ? "files" : "folders",
    direct: String(direct),
  };
  // A child may need raw bytes even if its parent was representable as text.
  delete child[folder.path_bytes ? "folder" : "folder_bytes"];
  return (
    <div>
      <div className="findingRow">
        <div className="branchLabel">
          <button
            className="flat inspect"
            aria-label={(expanded ? "Collapse " : "Expand ") + label}
            aria-expanded={expanded}
            onClick={() => toggle(!expanded)}
          >
            <strong>
              <ChevronRight />
              <Folder />
              {label}
            </strong>
          </button>
          <small>
            {snapshots.find((s) => s.library.id === library_id)?.library.name} ·{" "}
            {paths(folder.total)}
          </small>
        </div>
        <div>
          {!direct && <HideFolder item={folder} library={library_id} folder />}
          {folder.missing.count > 0 && (
            <div className="missing">
              {folder.missing.count} missing · {bytes(folder.missing.bytes)}
            </div>
          )}
          {folder.missing_path_unknown.count > 0 && (
            <div className="missing_path_unknown">
              {folder.missing_path_unknown.count} unknown ·{" "}
              {bytes(folder.missing_path_unknown.bytes)}
            </div>
          )}
          <small>
            Verified by count {percent(folder.count_percent)} · by bytes{" "}
            {percent(folder.byte_percent)}
          </small>
        </div>
        {!direct && <MarkButton item={folder} label={label} />}
      </div>
      {expanded && (
        <div className="children">
          <Results params={child} />
        </div>
      )}
    </div>
  );
}
function paths(a: Amount) {
  return (
    a.count.toLocaleString() +
    (a.count === 1 ? " path" : " paths") +
    " · " +
    bytes(a.bytes)
  );
}
function groupBy(item: Entry | Branch, sort: string, snapshots: Snapshot[]) {
  if (sort === "library")
    return snapshots.find((s) => s.library.id === item.library_id)?.library
      .name;
  if (sort === "extension")
    return ("file" in item && item.file?.extension) || "No extension";
  if (sort === "directory")
    return item.path.substring(0, item.path.lastIndexOf("/")) || "/";
}
function Results({
  subtitle,
  params,
  title,
}: {
  params: Record<string, string>;
  title?: string;
  subtitle?: string;
}) {
  const context = useContext(Review)!;
  const { base, snapshots, hide } = context;
  const page = usePage<Entry | Branch, { total: Amount }>(
    base + "/results?" + new URLSearchParams(params),
  );
  const visible = hide
    ? page.items.filter((item) => !reviewItem(item, context).owner)
    : page.items;
  const groups = visible.map((item) => groupBy(item, params.sort, snapshots));
  return (
    <>
      {title && (
        <div className="bar">
          <h2>{title}</h2>
          {page.data && <p>{paths(page.data.total)}</p>}
        </div>
      )}
      {subtitle && <p>Target folders · {subtitle}</p>}
      {page.data && !page.data.total.count && (
        <p>
          {params.hide
            ? "No visible results. Path rules are active."
            : "No results in this view."}
        </p>
      )}
      <div className="findingList">
        {visible.map((row, i) => (
          <Fragment
            key={
              "id" in row
                ? row.id
                : JSON.stringify([
                    row.library_id,
                    row.path_bytes,
                    row.path,
                    row.direct,
                  ])
            }
          >
            {groups[i] && groups[i] !== groups[i - 1] && <h3>{groups[i]}</h3>}
            {"id" in row ? (
              <FileLine entry={row} />
            ) : (
              <FolderLine folder={row} params={params} />
            )}
          </Fragment>
        ))}
      </div>
      {hide && page.items.length > 0 && (
        <small>
          Showing unacknowledged results on this page. Totals include all paths.
        </small>
      )}
      {page.controls}
    </>
  );
}
export function Findings({
  targets,
  finding,
  folders,
}: {
  targets: Snapshot[];
  finding: string;
  folders: boolean;
}) {
  const { query, sort } = useContext(Review)!;
  const target = new Intl.ListFormat("en").format(
    targets.map((s) => s.library.name),
  );
  const title = finding === "missing" ? "Missing files" : labels[finding];
  const params = {
    ...query,
    sort,
    view: folders ? "folders" : "files",
    finding,
  };
  return (
    <section className={"report " + finding} aria-label={title}>
      <Results
        key={JSON.stringify(params)}
        params={params}
        subtitle={finding === "missing" ? folderSummary(targets) : undefined}
        title={finding === "missing" ? title + " (on " + target + ")" : title}
      />
    </section>
  );
}
