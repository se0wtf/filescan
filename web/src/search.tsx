import { useState, type ReactNode } from "react";
import { FileText, Search, SlidersHorizontal } from "lucide-react";
import type { Library } from "./api";
import { date, bytes } from "./common";
import { Details, param, type Location, type Hit } from "./detail";
import { usePage } from "./pages";

function Results({ query }: { query: string }) {
  const page = usePage<Hit>("search?" + query);
  const [selection, select] = useState<Hit>();
  return (
    <div className="results">
      {page.data && !page.items.length && (
        <p className="padded" role="status">
          No matches
        </p>
      )}
      {page.items.map((hit) => (
        <article key={hit.snapshot_id + ":" + (hit.path_bytes ?? hit.path)}>
          <button className="file flat" onClick={() => select(hit)}>
            <FileText />
            <bdi>{hit.path}</bdi>
          </button>
          <div className="bar">
            <span>
              <a href={"#libraries/" + hit.library_id}>{hit.library_name}</a> ·{" "}
              {bytes(hit.file.size)} · {hit.current ? "Current" : "Historical"}
            </span>
            <small>Last seen · {date(hit.last_seen)}</small>
          </div>
        </article>
      ))}
      {page.controls}
      {selection && (
        <Details selection={selection} close={() => select(undefined)} />
      )}
    </div>
  );
}
type Props =
  | { libraries: Library[]; scope?: never; children?: never }
  | {
      libraries?: never;
      scope: { snapshot: string; dir: Location };
      children: ReactNode;
    };
export function FileSearch({ libraries, scope, children }: Props) {
  const [query, apply] = useState<string>();
  const [more, setMore] = useState(false);
  const [issue, warn] = useState("");
  const [run, setRun] = useState(0);
  const [filterCount, count] = useState(0);
  return (
    <>
      <form
        className={"find " + (scope ? "scoped" : "panel")}
        role="search"
        onSubmit={(e) => {
          e.preventDefault();
          const values = new FormData(e.currentTarget);
          const args = new URLSearchParams();
          for (const [key, value] of values)
            if (value) args.set(key, String(value));
          count(
            Array.from(args.keys()).filter((k) => k !== "q" && k !== "presence")
              .length,
          );
          if (scope) {
            args.set("snapshot_id", scope.snapshot);
            for (const [k, v] of Object.entries(param(scope.dir, "directory")))
              args.set(k, v);
          }
          if (
            args.has("min_size") &&
            args.has("max_size") &&
            Number(args.get("min_size")) > Number(args.get("max_size"))
          )
            return warn("Minimum bytes must be at most maximum bytes.");
          if (
            args.has("from") &&
            args.has("until") &&
            args.get("from")! >= args.get("until")!
          )
            return warn("Choose an end date after the start date.");
          warn("");
          apply(args.toString());
          setMore(false);
          setRun((n) => n + 1);
        }}
        onInvalid={() => setMore(true)}
        onReset={() => {
          warn("");
          apply(undefined);
          setMore(false);
        }}
      >
        <div className="row">
          <label className="grow">
            {scope ? "Search this folder and subfolders" : "Filename"}
            <input
              type="search"
              id={scope ? "scoped" : "filename"}
              name="q"
              maxLength={1024}
              pattern="[^\/]*"
              placeholder="Filename or pattern, e.g. *.jpg"
            />
          </label>
          {!scope && (
            <label>
              Presence
              <select name="presence">
                <option value="current">Current</option>
                <option value="history">Include history</option>
              </select>
            </label>
          )}
          <button
            type="button"
            aria-expanded={more}
            onClick={() => setMore(!more)}
          >
            <SlidersHorizontal />
            Filters
          </button>
          <button className="primary" type="submit">
            <Search />
            Search files
          </button>
        </div>
        <div className="filters" hidden={!more}>
          {libraries && (
            <label>
              Library
              <select name="library_id">
                <option value="">All libraries</option>
                {libraries.map((lib) => (
                  <option key={lib.id} value={lib.id}>
                    {lib.name}
                  </option>
                ))}
              </select>
            </label>
          )}
          <label>
            Path contains
            <input name="path" placeholder="Photos/2025" />
          </label>
          <label>
            Extension
            <input name="extension" placeholder=".jpg" />
          </label>
          <label>
            Minimum bytes
            <input type="number" min={0} name="min_size" />
          </label>
          <label>
            Maximum bytes
            <input type="number" min={0} name="max_size" />
          </label>
          <label>
            Modified from (UTC)
            <input type="date" name="from" />
          </label>
          <label>
            Modified before (UTC)
            <input type="date" name="until" />
          </label>
          <label>
            BLAKE3 or MD5
            <input
              name="hash"
              pattern="[0-9a-fA-F]{32}([0-9a-fA-F]{32})?"
              placeholder="Full hexadecimal digest"
            />
          </label>
        </div>
        {!!issue && <p role="alert">{issue}</p>}
        <div className="bar">
          <small>
            {query !== undefined && !more && filterCount > 0
              ? filterCount +
                (filterCount === 1
                  ? " additional filter applied"
                  : " additional filters applied")
              : "Use * for any number of characters and ? for one."}
          </small>
          {(more || query !== undefined) && (
            <button type="reset" className="flat">
              {scope ? "Back to folder" : "Clear search"}
            </button>
          )}
        </div>
      </form>
      {query !== undefined ? (
        <div className={scope ? "" : "panel"}>
          <Results key={run} query={query} />
        </div>
      ) : (
        children
      )}
    </>
  );
}
