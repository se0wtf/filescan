import type { Location } from "./detail";
import { Folders, folderSummary } from "./folders";
import { useEffect, useState, useRef } from "react";
import { Report, type Completed } from "./report";
import { useMutation, useQuery, keepPreviousData } from "@tanstack/react-query";
import { ArrowLeftRight, ArrowRight } from "lucide-react";
import { request, type Library, type Totals } from "./api";
import { date, Device, Problem, source, State } from "./common";
import { usePage } from "./pages";
import "./compare.css";

export type Snapshot = {
  library: Library;
  scan_id: string;
  captured_at: string;
  delivered_at?: string;
  mode: string;
  include_hidden: boolean;
  global_exclude?: string[];
  totals: Totals;
  folders?: (string | Location)[];
  selected_totals?: Totals;
};
type Choices = Record<string, { id: string; folders: Location[] }>;
function choices(side: Choices) {
  return Object.entries(side).map(
    ([library_id, { id: snapshot_id, folders }]) => ({
      library_id,
      snapshot_id,
      folders: folders.length
        ? folders.map((f) =>
            f.path_bytes ? { path_bytes: f.path_bytes } : f.path,
          )
        : undefined,
    }),
  );
}
function History({
  label,
  library,
  value,
  change,
}: {
  label: string;
  library: Library;
  value: string;
  change: (id: string) => void;
}) {
  const page = usePage<Snapshot>("libraries/" + library.id + "/snapshots");
  return (
    <div>
      <select
        aria-label={label + " snapshot for " + library.name}
        value={value}
        onChange={(e) => change(e.target.value)}
      >
        <option value="latest">Latest · {date(library.last_scan)}</option>
        {value !== "latest" && !page.items.some((s) => s.scan_id === value) && (
          <option value={value}>Selected · {value}</option>
        )}
        {page.items.map((s) => (
          <option key={s.scan_id} value={s.scan_id}>
            {date(s.captured_at)} · {s.scan_id.slice(0, 8)}
          </option>
        ))}
      </select>
      {page.controls}
    </div>
  );
}
function Side({
  label,
  libraries,
  selected,
  change,
}: {
  label: string;
  libraries: Library[];
  selected: Choices;
  change: (c: Choices) => void;
}) {
  return (
    <section>
      <h2>
        {label} <small>{Object.keys(selected).length} selected</small>
      </h2>
      {libraries.map((lib) => {
        const pick = (id?: string, folders: Location[] = []) => {
          const next = { ...selected };
          if (id) next[lib.id] = { id, folders };
          else delete next[lib.id];
          change(next);
        };
        return (
          <div key={lib.id} className="pick">
            <label>
              <input
                type="checkbox"
                aria-label={label + " " + lib.name}
                disabled={!lib.snapshot_id}
                checked={!!selected[lib.id]}
                onChange={(e) => pick(e.target.checked ? "latest" : undefined)}
              />
              <Device lib={lib} />
              <span>
                {lib.name}
                <small>
                  {source(lib)} ·{" "}
                  {lib.snapshot_id
                    ? lib.files.toLocaleString() + " files"
                    : "No snapshot"}
                </small>
              </span>
            </label>
            {selected[lib.id] && (
              <>
                <History
                  label={label}
                  library={lib}
                  value={selected[lib.id].id}
                  change={(id) => pick(id, selected[lib.id].folders)}
                />
                <Folders
                  key={selected[lib.id].id}
                  label={label + " " + lib.name}
                  snapshot={
                    selected[lib.id].id === "latest"
                      ? lib.snapshot_id!
                      : selected[lib.id].id
                  }
                  folders={selected[lib.id].folders}
                  change={(folders) => pick(selected[lib.id].id, folders)}
                />
              </>
            )}
          </div>
        );
      })}
    </section>
  );
}
const modes = {
  content: "Content coverage",
  copy: "Copy count",
  exact: "Exact structure",
};
function Mode({ mode, set }: { mode: string; set: (value: string) => void }) {
  return (
    <label>
      Comparison mode
      <select value={mode} onChange={(e) => set(e.target.value)}>
        {Object.entries(modes).map(([id, title]) => (
          <option key={id} value={id}>
            {title}
          </option>
        ))}
      </select>
    </label>
  );
}
export function Compare({ libraries }: { libraries: Library[] }) {
  const [left, setLeft] = useState<Choices>({});
  const [right, setRight] = useState<Choices>({});
  const [mode, setMode] = useState("content");
  const submit = useMutation({
    mutationFn: () =>
      request<{ id: string }>("comparisons", {
        source: choices(left),
        target: choices(right),
        mode,
      }),
  });
  if (submit.data)
    return <Session id={submit.data.id} initial={mode} reset={submit.reset} />;
  const conflict = libraries.find((l) => {
    const resolve = (v: string) => (v === "latest" ? l.snapshot_id : v);
    return (
      left[l.id] &&
      right[l.id] &&
      resolve(left[l.id].id) === resolve(right[l.id].id)
    );
  });
  const ready = (side: Choices) =>
    Object.keys(side).length > 0 &&
    Object.keys(side).every((id) =>
      libraries.some((l) => l.id === id && l.snapshot_id),
    );
  return (
    <div className="comparison">
      <p>
        Choose the files you expect on the source side and where to look for
        them on the target side. Each side can combine several libraries.
      </p>
      {!libraries.length && (
        <p>Scan a library to create your first snapshot.</p>
      )}
      <div className="split">
        <Side
          label="Source"
          libraries={libraries}
          selected={left}
          change={setLeft}
        />
        <Side
          label="Target"
          libraries={libraries}
          selected={right}
          change={setRight}
        />
      </div>
      {conflict && (
        <p role="alert">
          {conflict.name} uses the same snapshot on both sides (
          {left[conflict.id].id === "latest"
            ? conflict.snapshot_id
            : left[conflict.id].id}
          ). Choose a different date or remove one selection.
        </p>
      )}
      <Problem error={submit.error} />
      <div className="bar run">
        <Mode mode={mode} set={setMode} />
        <p>
          {mode === "content"
            ? "One verified copy anywhere covers each distinct file."
            : mode === "copy"
              ? "Match the number of independent copies across all targets."
              : "Match copies at the same relative paths and filenames."}
        </p>
        <button
          className="primary"
          disabled={
            !ready(left) || !ready(right) || !!conflict || submit.isPending
          }
          onClick={() => submit.mutate()}
        >
          Run comparison <ArrowRight />
        </button>
      </div>
    </div>
  );
}
function Scope({ items }: { items: Snapshot[] }) {
  return (
    <div>
      {items.map((s) => (
        <div key={s.scan_id} className="scope">
          <strong>{s.library.name}</strong> · {source(s.library)}
          <p>
            Captured {date(s.captured_at)}
            {s.delivered_at && " · Delivered " + date(s.delivered_at)}
          </p>
          <p>
            {s.mode} · {(s.selected_totals ?? s.totals).files} files ·{" "}
            {(s.selected_totals ?? s.totals).errors} errors ·{" "}
            {(s.selected_totals ?? s.totals).excluded} excluded
          </p>
          <p>
            Hidden files {s.include_hidden ? "included" : "excluded"} ·
            Exclusions{" "}
            {[...(s.global_exclude ?? []), ...(s.library.exclude ?? [])].join(
              ", ",
            ) || "none"}
          </p>
          <small>{s.scan_id}</small>
        </div>
      ))}
    </div>
  );
}
type Job = (
  | ({ state: "complete" } & Completed)
  | { state: "pending"; source: Snapshot[]; target: Snapshot[] }
) & { reverse: boolean; outcome: string; phase: string; processed: number };
function Session({
  id,
  initial,
  reset,
}: {
  id: string;
  initial: string;
  reset: () => void;
}) {
  const [mode, setMode] = useState(initial);
  const [reverse, flip] = useState(false);
  const route = "comparisons/" + id + "?mode=" + mode + "&reverse=" + reverse;
  const { data: job, error } = useQuery({
    queryKey: [route],
    queryFn: async () => ({ ...(await request<Job>(route)), reverse }),
    placeholderData: keepPreviousData,
    refetchInterval: (q) => (q.state.data?.state === "pending" ? 600 : false),
  });
  const complete = job?.state === "complete";
  const finished = useRef(false);
  useEffect(() => {
    if (complete) finished.current = true;
  }, [complete]);
  useEffect(() => {
    return () => {
      if (finished.current)
        void fetch("/api/v1/comparisons/" + id, {
          method: "DELETE",
          keepalive: true,
        }).catch(() => {});
    };
  }, [id]);
  const names = (list: Snapshot[]) =>
    list
      .map((s) => {
        const historical =
          job?.source.some((a) => a.library.id === s.library.id) &&
          job.target.some((b) => b.library.id === s.library.id);
        return historical
          ? s.library.name +
              " · " +
              date(s.captured_at) +
              " · " +
              s.scan_id.slice(0, 8)
          : s.library.name;
      })
      .join(", ");
  return (
    <div className="comparison">
      <div className="bar">
        <Mode mode={mode} set={setMode} />
        <div className="row">
          <button disabled={!complete} onClick={() => flip(!reverse)}>
            <ArrowLeftRight />
            Reverse
          </button>
          <button onClick={reset}>New comparison</button>
        </div>
      </div>
      <Problem error={error} />
      {job && (
        <>
          <div className="bar">
            <h2>
              {names(job.source)} <ArrowRight aria-label="to" />{" "}
              {names(job.target)}
            </h2>
            <State value={job.outcome} />
          </div>
          {[job.source, job.target].map(
            (side, i) =>
              side.some((s) => s.folders) && (
                <p key={i} className="chosen-scope">
                  <strong>{i ? "Target" : "Source"} folders</strong>{" "}
                  {folderSummary(side)}
                </p>
              ),
          )}
          <details>
            <summary>Snapshot dates and scope</summary>
            <div className="split">
              <Scope items={job.source} />
              <Scope items={job.target} />
            </div>
          </details>
          {job.state === "complete" ? (
            <Report
              key={id}
              job={job}
              base={"comparisons/" + id}
              reverse={job.reverse}
            />
          ) : (
            <p role="status">
              Comparing · {job.phase} · {job.processed.toLocaleString()} entries
            </p>
          )}
        </>
      )}
    </div>
  );
}
