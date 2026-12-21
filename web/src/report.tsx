import { Hidden, HideControls, useHiddenPaths } from "./hide";
import { useState } from "react";
import { Files, FolderTree } from "lucide-react";
import { bytes } from "./common";
import {
  Findings,
  FileEvidence,
  labels,
  percent,
  Review,
  useReview,
  type Amount,
  type Coverage,
} from "./findings";
import type { Snapshot } from "./compare";

export type Completed = {
  source: Snapshot[];
  target: Snapshot[];
  mode: string;
  extra: Amount;
  summary: Coverage &
    Record<
      | "missing"
      | "missing_files"
      | "modified"
      | "unverified"
      | "unhashed"
      | "missing_path_unknown"
      | "checksum"
      | "probable"
      | "copy_short"
      | "copy_unknown"
      | "exact_short"
      | "exact_unknown",
      Amount
    >;
};
function CoverageSummary({ job }: { job: Completed }) {
  const s = job.summary;
  const errors = [...job.source, ...job.target].reduce(
    (n, s) => n + (s.selected_totals ?? s.totals).errors,
    0,
  );
  return (
    <section className="coverage">
      <div className="split">
        <div>
          <p>Verified contents</p>
          <strong>
            {s.verified.count.toLocaleString()} of{" "}
            {s.contents.count.toLocaleString()} · {percent(s.count_percent)}
          </strong>
        </div>
        <div>
          <p>Verified bytes</p>
          <strong>
            {bytes(s.verified.bytes)} of {bytes(s.contents.bytes)} ·{" "}
            {percent(s.byte_percent)}
          </strong>
        </div>
      </div>
      <p>
        Each distinct BLAKE3 content counts once. {s.missing.count} confirmed
        missing · {bytes(s.missing.bytes)}.
      </p>
      {!s.contents.count && <p>No hashed contents to compare.</p>}
      {s.unhashed.count > 0 && (
        <p>
          Unhashed source files {s.unhashed.count} · {bytes(s.unhashed.bytes)}{" "}
          outside coverage.
        </p>
      )}
      {(errors > 0 || s.unverified.count > 0) && (
        <p className="uncertainty">
          Scan errors {errors} · Unverified paths {s.unverified.count} ·{" "}
          {s.checksum.count} checksum only · {s.probable.count} probable
        </p>
      )}
      {job.mode !== "content" && (
        <p>
          Strict requirements include absent content. A path can appear in more
          than one list.
        </p>
      )}
    </section>
  );
}
export function Report({
  job,
  base,
  reverse,
}: {
  job: Completed;
  base: string;
  reverse: boolean;
}) {
  const { mode, summary: s } = job;
  const [folders, view] = useState(false);
  const [sort, order] = useState("path");
  const [finding, filter] = useState("losses");
  const [library, pick] = useState("");
  const [extension, apply] = useState("");
  const [probable, show] = useState(true);
  const review = useReview();
  const snapshots = [...job.source, ...job.target];
  const hidden = useHiddenPaths(snapshots.map((s) => s.library));
  const query: Record<string, string> = {
    ...(hidden.raw ? { hide: hidden.raw } : {}),
    mode,
    reverse: String(reverse),
    library_id: library,
    extension,
    probable: String(probable),
  };
  const strict =
    mode === "copy"
      ? ["copy_short", "copy_unknown"]
      : mode === "exact"
        ? ["exact_short", "exact_unknown"]
        : [];
  const options = Object.keys(labels)
    .filter(
      (n) =>
        (!n.startsWith("copy_") && !n.startsWith("exact_")) ||
        strict.includes(n),
    )
    .filter((n) => probable || !["probable", "ambiguous"].includes(n));
  const selected = options.includes(finding) ? finding : "losses";
  const sections =
    selected === "losses"
      ? ["missing", "missing_path_unknown", ...strict]
      : [selected];
  const folderScope =
    selected === "extra"
      ? job.target
      : ["error", "excluded"].includes(selected)
        ? snapshots
        : job.source;
  const scopedSort =
    folders && ["directory", "extension"].includes(sort) ? "path" : sort;
  return (
    <Hidden.Provider value={hidden}>
      <Review.Provider
        value={{
          ...review,
          base,
          snapshots,
          folderScope,
          mode,
          query,
          sort: scopedSort,
        }}
      >
        <CoverageSummary job={job} />
        <HideControls />
        {hidden.count > 0 && (
          <p>
            Coverage and tab totals include hidden paths. Lists and folder
            summaries show visible paths only.
          </p>
        )}
        <div className="bar">
          <div className="row">
            {(
              [
                ["losses", "Missing", s.missing_files.count],
                ["modified", "Modified", s.modified.count],
                ["extra", "Extra", job.extra.count],
              ] as const
            ).map(([id, label, total]) => (
              <button
                key={id}
                aria-pressed={selected === id}
                onClick={() => filter(id)}
              >
                {label} · {total}
              </button>
            ))}
          </div>
          <div className="row">
            <button aria-pressed={!folders} onClick={() => view(false)}>
              <Files />
              Files
            </button>
            <button aria-pressed={folders} onClick={() => view(true)}>
              <FolderTree />
              Folders
            </button>
          </div>
        </div>
        <form
          className="reportFilters"
          onSubmit={(e) => {
            e.preventDefault();
            apply(String(new FormData(e.currentTarget).get("extension") || ""));
          }}
        >
          <label>
            Finding
            <select value={selected} onChange={(e) => filter(e.target.value)}>
              <option value="losses">Missing review</option>
              {options.map((id) => (
                <option key={id} value={id}>
                  {labels[id]}
                </option>
              ))}
            </select>
          </label>
          <label>
            Library
            <select value={library} onChange={(e) => pick(e.target.value)}>
              <option value="">All libraries</option>
              {[
                ...new Map(
                  snapshots.map((s) => [s.library.id, s.library]),
                ).values(),
              ].map((l) => (
                <option key={l.id} value={l.id}>
                  {l.name}
                </option>
              ))}
            </select>
          </label>
          <label>
            Sort or group
            <select value={scopedSort} onChange={(e) => order(e.target.value)}>
              <option value="path">Path</option>
              <option value="size">Largest first</option>
              <option value="library">By library</option>
              {!folders && (
                <>
                  <option value="directory">By directory</option>
                  <option value="extension">By extension</option>
                </>
              )}
            </select>
          </label>
          <label>
            Extension
            <input name="extension" placeholder=".jpg" />
          </label>
          <button>Apply</button>
        </form>
        <div className="row reviewActions">
          <label>
            <input
              type="checkbox"
              checked={probable}
              onChange={(e) => {
                show(e.target.checked);
                if (["probable", "ambiguous"].includes(selected))
                  filter("losses");
              }}
            />{" "}
            Show probable matches
          </label>
          <label>
            <input
              type="checkbox"
              checked={review.hide}
              onChange={(e) => review.setHide(e.target.checked)}
            />{" "}
            Hide acknowledged
          </label>
          {review.marks.length > 0 && (
            <button className="flat" onClick={() => review.set([])}>
              Undo all ({review.marks.length})
            </button>
          )}
        </div>
        {sections.map((name) => (
          <Findings
            key={name}
            finding={name}
            folders={folders}
            targets={job.target}
          />
        ))}
        <FileEvidence />
      </Review.Provider>
    </Hidden.Provider>
  );
}
