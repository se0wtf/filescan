import { createContext, useContext, useState } from "react";
import type { Library } from "./api";
import type { Location } from "./detail";

type Rule = { pattern: string } | { folder: string };
type Lists = Record<string, Rule[]>;
const key = (id: string) => "filescan.hide." + id;
const size = (s: string) => new TextEncoder().encode(s).length;
function valid(s: string) {
  return (
    typeof s === "string" &&
    size(s) <= 1024 &&
    !s.includes("\0") &&
    s.split("/").every((p) => p && p !== "." && p !== "..")
  );
}
function read(id: string): Rule[] {
  const list = JSON.parse(localStorage.getItem(key(id)) || "[]");
  return Array.isArray(list) &&
    list.length <= 64 &&
    list.every(
      (r) =>
        r &&
        typeof r === "object" &&
        Object.keys(r).length === 1 &&
        valid(r.pattern ?? r.folder),
    )
    ? list
    : [];
}
export function useHiddenPaths(input: Library[]) {
  const libraries = [...new Map(input.map((l) => [l.id, l])).values()];
  const [initial] = useState(() => {
    const lists: Lists = {};
    let temporary = false;
    for (const { id } of libraries) {
      try {
        const rules = read(id);
        if (rules.length) lists[id] = rules;
      } catch {
        temporary = true;
      }
    }
    return { lists, temporary };
  });
  const [lists, set] = useState(initial.lists);
  const [temporary, warn] = useState(initial.temporary);
  const [error, fail] = useState("");
  const [undo, last] = useState<{ id: string; rule: Rule }>();
  function save(id: string, rules: Rule[], added?: Rule) {
    const next = { ...lists, [id]: rules };
    if (!rules.length) delete next[id];
    if (added && (rules.length > 64 || size(JSON.stringify(next)) > 32768)) {
      fail("Too many rules. Remove a rule before adding another.");
      return false;
    }
    set(next);
    last(added ? { id, rule: added } : undefined);
    fail("");
    try {
      if (rules.length) localStorage.setItem(key(id), JSON.stringify(rules));
      else localStorage.removeItem(key(id));
    } catch {
      warn(true);
    }
    return true;
  }
  function add(id: string, rule: Rule) {
    const rules = lists[id] ?? [];
    if (!valid("pattern" in rule ? rule.pattern : rule.folder)) {
      fail(
        "Enter a relative path up to 1024 bytes without empty, . or .. segments.",
      );
      return false;
    }
    if (rules.some((r) => JSON.stringify(r) === JSON.stringify(rule))) {
      fail("This rule already exists.");
      return false;
    }
    return save(id, [...rules, rule], rule);
  }
  const remove = (id: string, r: Rule) =>
    save(
      id,
      lists[id].filter((x) => x !== r),
    );
  const count = Object.values(lists).flat().length;
  const encoded = count ? JSON.stringify(lists) : "";
  const oversized = size(encoded) > 32768;
  const raw = oversized ? "" : encoded;
  return {
    libraries,
    lists,
    temporary,
    error: oversized
      ? "Combined rules exceed 32 KiB. No paths are hidden. Remove rules to resume filtering."
      : error,
    undo,
    add,
    remove,
    clear: (id: string) => save(id, []),
    count: oversized ? 0 : count,
    raw,
  };
}
export const Hidden = createContext<ReturnType<typeof useHiddenPaths> | null>(
  null,
);
export function HideControls() {
  const {
    libraries,
    lists,
    count,
    add,
    remove,
    clear,
    error,
    temporary,
    undo,
  } = useContext(Hidden)!;
  if (!libraries.length) return null;
  return (
    <div className="hidePaths">
      <details>
        <summary>Hide paths{count ? " · " + count + " active" : ""}</summary>
        <p>
          One case-sensitive pattern at a time. Documents/* hides a whole tree,
          **/Documents/* matches at any depth and *.tmp matches filenames
          anywhere. Shared between Duplicates and Compare in this browser.
        </p>
        {libraries.map(({ id, name }) => (
          <form
            key={id}
            onSubmit={(e) => {
              e.preventDefault();
              const form = e.currentTarget;
              if (
                add(id, { pattern: String(new FormData(form).get("pattern")) })
              )
                form.reset();
            }}
          >
            <div className="row">
              <label>
                {name}
                <input
                  name="pattern"
                  aria-label={"Hide pattern for " + name}
                  required
                  placeholder="Documents/*"
                />
              </label>
              <button>Add rule</button>
              {lists[id] && (
                <button type="button" onClick={() => clear(id)}>
                  Clear all
                </button>
              )}
            </div>
            <div className="row">
              {lists[id]?.map((r) => {
                const label =
                  "pattern" in r ? r.pattern : "Folder · " + r.folder;
                return (
                  <button
                    key={JSON.stringify(r)}
                    type="button"
                    aria-label={"Remove " + label}
                    onClick={() => remove(id, r)}
                  >
                    {label} ×
                  </button>
                );
              })}
            </div>
          </form>
        ))}
      </details>
      {undo && (
        <div className="row" role="status">
          Hidden ·{" "}
          {"pattern" in undo.rule ? undo.rule.pattern : undo.rule.folder}
          <button onClick={() => remove(undo.id, undo.rule)}>Undo</button>
        </div>
      )}
      {temporary && (
        <small>
          Browser storage unavailable. Changes may be lost when leaving this
          view.
        </small>
      )}
      {error && <p role="alert">{error}</p>}
    </div>
  );
}
export function HideFolder({
  item,
  library,
  folder = false,
}: {
  item: Location;
  library?: string;
  folder?: boolean;
}) {
  const { add } = useContext(Hidden)!;
  const path = folder
    ? item.path
    : item.path.substring(0, item.path.lastIndexOf("/"));
  if (!library || !path || item.path_bytes) return null;
  return (
    <button
      type="button"
      className="flat hideFolder"
      title={path}
      onClick={() => add(library, { folder: path })}
    >
      Hide this folder
    </button>
  );
}
