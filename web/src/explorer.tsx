import { FileSearch } from "./search";
import { useState } from "react";
import {
  ChevronRight,
  ChevronDown,
  FileText,
  Folder,
  FolderOpen,
  ArrowDown,
  ArrowUp,
} from "lucide-react";
import {
  getCoreRowModel,
  useReactTable,
  flexRender,
  type ColumnDef,
} from "@tanstack/react-table";
import { bytes, date } from "./common";
import { usePage } from "./pages";
import {
  param,
  Details,
  CopyPath,
  type Location,
  type Selection,
} from "./detail";

type Child = Location & {
  name: string;
  type: "directory" | "entry";
  size: number;
  files: number;
  mtime: string;
};
type Context = {
  snapshot: string;
  go: (d: Location) => void;
  select: (s: Selection) => void;
};
function url(snapshot: string, dir: Location) {
  return (
    "snapshots/" +
    snapshot +
    "/entries?" +
    new URLSearchParams(param(dir, "directory"))
  );
}
function Name({ row, ctx }: { row: Child; ctx: Context }) {
  const [expanded, toggle] = useState(false);
  const folder = row.type === "directory";
  return (
    <>
      <div className="node">
        {folder && (
          <button
            className="icon"
            aria-expanded={expanded}
            aria-label={(expanded ? "Collapse " : "Expand ") + row.name}
            onClick={() => toggle(!expanded)}
          >
            {expanded ? <ChevronDown /> : <ChevronRight />}
          </button>
        )}
        <button
          className="flat file"
          onClick={() =>
            folder
              ? ctx.go(row)
              : ctx.select({ ...row, snapshot_id: ctx.snapshot })
          }
        >
          {folder ? expanded ? <FolderOpen /> : <Folder /> : <FileText />}
          <bdi>{row.name}</bdi>
        </button>
      </div>
      {expanded && <Branch parent={row} ctx={ctx} />}
    </>
  );
}
function Branch({ parent, ctx }: { parent: Child; ctx: Context }) {
  const page = usePage<Child>(url(ctx.snapshot, parent));
  return (
    <ul className="branch">
      {page.items.map((row) => (
        <li key={row.type + (row.path_bytes ?? row.path)}>
          <Name row={row} ctx={ctx} />
          <small>
            {row.files} {row.files === 1 ? "file" : "files"} · {bytes(row.size)}
          </small>
        </li>
      ))}
      <li>{page.controls}</li>
    </ul>
  );
}
const columns: ColumnDef<Child>[] = [
  { accessorKey: "name", header: "Name" },
  { accessorKey: "files", header: "Files" },
  {
    accessorKey: "size",
    header: "Size",
    cell: (c) => bytes(c.row.original.size),
  },
  {
    accessorKey: "mtime",
    header: "Modified",
    cell: (c) => date(c.row.original.mtime),
  },
];
export function Explorer({ snapshot }: { snapshot: string }) {
  const [dir, go] = useState<Location>({ path: "" });
  const [selection, select] = useState<Selection>();
  const [sort, setSort] = useState({ id: "name", desc: false });
  const page = usePage<Child, { breadcrumbs: (Location & { name: string })[] }>(
    url(snapshot, dir) +
      "&sort=" +
      sort.id +
      "&order=" +
      (sort.desc ? "desc" : "asc"),
  );
  const table = useReactTable({
    columns,
    data: page.items,
    manualPagination: true,
    manualSorting: true,
    state: { sorting: [sort] },
    getCoreRowModel: getCoreRowModel(),
    getRowId: (r) => r.type + (r.path_bytes ?? r.path),
  });
  const ctx = { go, select, snapshot };
  return (
    <>
      <div className="bar folderbar">
        <nav className="row crumbs" aria-label="Folder path">
          {page.data?.breadcrumbs.map((item, i) => (
            <button
              className="flat"
              key={item.path_bytes ?? item.path}
              onClick={() => go(item)}
            >
              {i === 0 ? <Folder /> : <ChevronRight />}
              {i === 0 ? "Root" : item.name}
            </button>
          ))}
        </nav>
        {dir.path && <CopyPath key={dir.path_bytes ?? dir.path} item={dir} />}
      </div>
      <FileSearch key={dir.path_bytes ?? dir.path} scope={{ snapshot, dir }}>
        <table aria-label="Snapshot entries">
          <thead>
            {table.getHeaderGroups().map((group) => (
              <tr key={group.id}>
                {group.headers.map((h) => {
                  const active = h.id === sort.id;
                  return (
                    <th
                      scope="col"
                      key={h.id}
                      aria-sort={
                        active
                          ? sort.desc
                            ? "descending"
                            : "ascending"
                          : "none"
                      }
                    >
                      <button
                        className="flat"
                        onClick={() =>
                          setSort({ id: h.id, desc: active && !sort.desc })
                        }
                      >
                        {flexRender(h.column.columnDef.header, h.getContext())}
                        {active && (sort.desc ? <ArrowDown /> : <ArrowUp />)}
                      </button>
                    </th>
                  );
                })}
              </tr>
            ))}
          </thead>
          <tbody>
            {table.getRowModel().rows.map((row) => (
              <tr key={row.id}>
                {row.getVisibleCells().map((cell) => (
                  <td key={cell.id}>
                    {cell.column.id === "name" ? (
                      <Name row={row.original} ctx={ctx} />
                    ) : (
                      flexRender(cell.column.columnDef.cell, cell.getContext())
                    )}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
        {page.data && !page.items.length && (
          <p className="padded">No indexed files in this snapshot.</p>
        )}
        {page.controls}
      </FileSearch>
      {selection && (
        <Details selection={selection} close={() => select(undefined)} />
      )}
    </>
  );
}
