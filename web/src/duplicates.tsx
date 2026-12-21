import { Hidden, HideControls, HideFolder, useHiddenPaths } from "./hide";
import { useContext, useState } from "react";
import { ChevronRight, Files } from "lucide-react";
import type { Library } from "./api";
import { bytes } from "./common";
import { CopyPath, Details, type Location } from "./detail";
import { usePage } from "./pages";

type Group = { hash: string; size: number; paths: number; example: string };
type Member = Location & { inode?: string; shared_inode?: boolean };
function membersURL(snapshot: string) {
  return "snapshots/" + snapshot + "/duplicates";
}

function Paths({ group, snapshot }: { group: Group; snapshot: string }) {
  const { raw, libraries } = useContext(Hidden)!;
  const page = usePage<Member>(
    membersURL(snapshot) +
      "?hash=" +
      group.hash +
      "&size=" +
      group.size +
      (raw ? "&hide=" + encodeURIComponent(raw) : ""),
  );
  const [selected, select] = useState<Member>();
  return (
    <div className="members">
      <small>BLAKE3 · {group.hash}</small>
      {page.items.map((m) => (
        <div
          className="bar member"
          key={JSON.stringify([m.path, m.path_bytes])}
        >
          <div>
            <button className="flat" onClick={() => select(m)}>
              <bdi>{m.path}</bdi>
            </button>
            {m.shared_inode && <small>Hard link · inode {m.inode}</small>}
          </div>
          <HideFolder item={m} library={libraries[0]?.id} />
          <CopyPath item={m} />
        </div>
      ))}
      {page.controls}
      {selected && (
        <Details
          selection={{ ...selected, snapshot_id: snapshot }}
          close={() => select(undefined)}
        />
      )}
    </div>
  );
}

function DuplicateSet({ group, snapshot }: { group: Group; snapshot: string }) {
  const [expanded, toggle] = useState(false);
  return (
    <div className="duplicate-set">
      <button
        className="flat"
        aria-expanded={expanded}
        onClick={() => toggle(!expanded)}
      >
        <ChevronRight />
        <bdi>{group.example}</bdi>
        <small>{bytes(group.size)} each</small>
        <span>
          {group.paths} paths · {group.paths - 1}{" "}
          {group.paths === 2 ? "duplicate" : "duplicates"}
        </span>
      </button>
      {expanded && <Paths group={group} snapshot={snapshot} />}
    </div>
  );
}

export function Duplicates({
  library,
  snapshot,
}: {
  library?: Library;
  snapshot: string;
}) {
  const hidden = useHiddenPaths(library ? [library] : []);
  return (
    <Hidden.Provider value={hidden}>
      <section className="duplicates">
        <div className="bar">
          <h2>
            <Files />
            Duplicates on {library?.name ?? "this snapshot"}
          </h2>
          <a href="#dashboard">Back to dashboard</a>
        </div>
        <p>
          Snapshot {snapshot.slice(0, 8)} · Groups share the same size and
          BLAKE3 hash. Each path after the first counts as a duplicate,
          including hard links.
        </p>
        {library?.snapshot_id && library.snapshot_id !== snapshot && (
          <p>
            This is an earlier scan.{" "}
            <a
              href={
                "#libraries/" +
                library.id +
                "/duplicates/" +
                library.snapshot_id
              }
            >
              View latest scan
            </a>
          </p>
        )}
        <HideControls />
        {hidden.count > 0 && (
          <p>
            Counts include visible paths only. Dashboard totals are unchanged.
          </p>
        )}
        <Groups key={hidden.raw} snapshot={snapshot} />
      </section>
    </Hidden.Provider>
  );
}

function Groups({ snapshot }: { snapshot: string }) {
  const hidden = useContext(Hidden)!;
  const page = usePage<Group>(
    membersURL(snapshot) +
      (hidden.raw ? "?hide=" + encodeURIComponent(hidden.raw) : ""),
  );
  return (
    <>
      {page.data && !page.items.length && hidden.count > 0 && (
        <p>No duplicate groups visible. Clear rules to check all paths.</p>
      )}
      {page.data && !page.items.length && !hidden.count && (
        <p>
          No verified duplicates. Quick scans and checksum-only files have no
          BLAKE3 evidence.
        </p>
      )}
      {page.items.map((g) => (
        <DuplicateSet
          key={g.hash + ":" + g.size}
          group={g}
          snapshot={snapshot}
        />
      ))}
      {page.controls}
      {page.error && (
        <small>
          If this snapshot has expired, choose a current scan from the
          dashboard.
        </small>
      )}
    </>
  );
}
