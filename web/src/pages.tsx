import { useState } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { useRead, type Page } from "./api";
import { Problem } from "./common";
const empty: never[] = [];
export function usePage<T, Fields = {}>(route: string) {
  const [state, set] = useState({ route, cursors: [""] });
  const cursors = route === state.route ? state.cursors : [""];
  const cursor = cursors.at(-1)!;
  const query = useRead<Page<T> & Fields>(
    route +
      (route.includes("?") ? "&" : "?") +
      "limit=50&cursor=" +
      encodeURIComponent(cursor),
  );
  const next = query.data?.next_cursor ?? query.data?.next;
  const controls = (
    <>
      <Problem error={query.error} />
      {query.isLoading && <p role="status">Loading…</p>}
      {(cursor || next) && (
        <div className="row pager">
          <button
            disabled={!cursor}
            onClick={() => set({ route, cursors: cursors.slice(0, -1) })}
          >
            <ChevronLeft />
            Previous
          </button>
          <span>Page {cursors.length}</span>
          <button
            disabled={!next}
            onClick={() => next && set({ route, cursors: [...cursors, next] })}
          >
            Next
            <ChevronRight />
          </button>
        </div>
      )}
    </>
  );
  return {
    error: query.error,
    data: query.data,
    items: query.data?.items ?? empty,
    controls,
  };
}
