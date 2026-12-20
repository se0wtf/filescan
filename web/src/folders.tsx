import { useState } from "react";
import { ChevronRight, Folder, FolderOpen } from "lucide-react";
import { Modal } from "./common";
import { usePage } from "./pages";
import { param, type Location } from "./detail";

export function folderLabel(loc: Location) {
  return loc.path_bytes ? loc.path + " [" + loc.path_bytes + "]" : loc.path;
}
export function folderSummary(
  side: { library: { name: string }; folders?: (string | Location)[] }[],
) {
  if (!side.some((s) => s.folders)) return "";
  return side
    .map(
      (s) =>
        s.library.name +
        " / " +
        (s.folders
          ?.map((f) => (typeof f === "string" ? f : folderLabel(f)))
          .join(" · ") ?? "Whole library"),
    )
    .join("  |  ");
}
function key(loc: Location) {
  return loc.path_bytes
    ? atob(loc.path_bytes)
    : Array.from(new TextEncoder().encode(loc.path), (n) =>
        String.fromCharCode(n),
      ).join("");
}
type Props = {
  label: string;
  snapshot: string;
  folders: Location[];
  change: (folders: Location[]) => void;
};
function Picker({
  label,
  snapshot,
  folders,
  change,
  close,
}: Props & { close: () => void }) {
  const [selected, set] = useState(folders);
  const selectedKeys = selected.map(key);
  const [dir, go] = useState<Location>({ path: "" });
  const page = usePage<
    Location & { name: string; files: number },
    { breadcrumbs: (Location & { name: string })[] }
  >(
    "snapshots/" +
      snapshot +
      "/entries?folders=true&" +
      new URLSearchParams(param(dir, "directory")),
  );
  const crumbs = page.data?.breadcrumbs.slice(1) ?? [];
  return (
    <Modal title={"Folders for " + label} close={close}>
      <div className="folder-picker">
        <p>
          Include each selected folder and its subfolders. Paths are compared
          relative to each selection.
        </p>
        <div className="row crumbs">
          <button className="flat" onClick={() => go({ path: "" })}>
            Root
          </button>
          {crumbs.map((crumb, i) => (
            <button className="flat" key={i} onClick={() => go(crumb)}>
              <ChevronRight />
              {crumb.name}
            </button>
          ))}
        </div>
        <div className="folder-options">
          {page.items.map((child) => {
            const path = key(child);
            const parent = selectedKeys.some((f) => path.startsWith(f + "/"));
            const checked = selectedKeys.includes(path);
            const count =
              child.files.toLocaleString() +
              (child.files === 1 ? " file" : " files");
            return (
              <div key={path} className="folder-option">
                <label>
                  <input
                    type="checkbox"
                    aria-label={child.name}
                    disabled={!!parent}
                    checked={checked || !!parent}
                    onChange={() =>
                      set(
                        checked
                          ? selected.filter((f) => key(f) !== path)
                          : [
                              ...selected.filter(
                                (f) => !key(f).startsWith(path + "/"),
                              ),
                              {
                                path: child.path,
                                path_bytes: child.path_bytes,
                              },
                            ],
                      )
                    }
                  />
                  <Folder />
                  <bdi>{child.name}</bdi>
                </label>
                <button
                  className="flat"
                  aria-label={"Open " + child.name + ", " + count}
                  onClick={() => go(child)}
                >
                  {count} <ChevronRight />
                </button>
                {child.path_bytes && (
                  <small>Path bytes · {child.path_bytes}</small>
                )}
              </div>
            );
          })}
          {page.data && !page.items.length && <p>No subfolders here.</p>}
          {page.controls}
        </div>
        <div className="row selected-folders">
          {selected.map((f) => (
            <button
              key={key(f)}
              aria-label={"Remove " + folderLabel(f)}
              onClick={() => set(selected.filter((x) => x !== f))}
            >
              <bdi>{folderLabel(f)}</bdi> <span aria-hidden="true">×</span>
            </button>
          ))}
          {!selected.length && <strong>Whole library</strong>}
        </div>
        <div className="bar">
          <button disabled={!selected.length} onClick={() => set([])}>
            Whole library
          </button>
          <button
            className="primary"
            onClick={() => {
              change(selected);
              close();
            }}
          >
            Apply folders
          </button>
        </div>
      </div>
    </Modal>
  );
}

export function Folders(props: Props) {
  const [open, show] = useState(false);
  return (
    <div className="folder-choice">
      <button
        aria-label={"Choose folders for " + props.label}
        onClick={() => show(true)}
      >
        <FolderOpen />
        Choose folders
      </button>
      <small>
        {props.folders.map(folderLabel).join(" · ") || "Whole library"}
      </small>
      {open && <Picker {...props} close={() => show(false)} />}
    </div>
  );
}
