import { useEffect, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { Modal, Problem } from "./common";

const chunk = 1024 * 1024;
const idPattern = "[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}";
type Receipt = {
  scan_id: string;
  size: number;
  sha256: string;
  offset: number;
  accepted_at?: string;
};

// Read twice in bounded chunks. The server requires the digest before the
// first PATCH and can resume an interrupted transfer at the reported offset.
async function upload(
  file: File,
  id: string,
  token: string,
  signal: AbortSignal,
  progress: (value: string) => void,
) {
  if (file.size < 4096 || file.size > 256 * 1024 ** 3)
    throw Error("Choose a FileScan inventory between 4 KiB and 256 GiB.");
  const { sha256 } = await import("@noble/hashes/sha2.js");
  const hash = sha256.create();
  for (let n = 0; n < file.size; n += chunk) {
    signal.throwIfAborted();
    progress("Checking file · " + Math.floor((n * 100) / file.size) + "%");
    hash.update(new Uint8Array(await file.slice(n, n + chunk).arrayBuffer()));
  }
  const digest = Array.from(hash.digest(), (n) =>
    n.toString(16).padStart(2, "0"),
  ).join("");
  const description = { scan_id: id, sha256: digest, size: file.size };
  async function send(path: string, body?: string | Blob, start?: number) {
    const r = await fetch("/api/v1/uploads" + path, {
      signal,
      redirect: "error",
      method: start === undefined ? "POST" : "PATCH",
      body,
      headers: {
        Authorization: "Bearer " + token,
        ...(start === undefined
          ? { "Content-Type": "application/json" }
          : { "Upload-Offset": String(start) }),
      },
    });
    if (!r.ok)
      throw Error(
        (
          {
            400: "Invalid inventory. Check the file and scan ID.",
            401: "Check your ingest token.",
            409: "Conflicting inventory or offset. Check the scan ID and retry.",
            503: "Server busy. Try again.",
          } as Record<number, string>
        )[r.status] || "Upload failed. Retry with the same inventory.",
      );
    const receipt: Receipt = await r.json();
    if (
      receipt.scan_id !== id ||
      receipt.size !== file.size ||
      receipt.sha256 !== digest ||
      !Number.isSafeInteger(receipt.offset) ||
      receipt.offset < 0 ||
      receipt.offset > file.size ||
      (receipt.accepted_at && receipt.offset !== file.size)
    )
      throw Error("Unexpected upload receipt.");
    return receipt;
  }
  let state = await send("", JSON.stringify(description));
  while (state.offset < file.size) {
    progress(
      "Uploading · " + Math.floor((state.offset * 100) / file.size) + "%",
    );
    const end = Math.min(state.offset + chunk, file.size);
    state = await send("/" + id, file.slice(state.offset, end), state.offset);
    if (state.offset !== end && !state.accepted_at)
      throw Error("Upload offset changed. Retry with the same inventory.");
  }
  progress("Validating inventory…");
  if (!state.accepted_at) state = await send("/" + id + "/complete");
  if (!state.accepted_at)
    throw Error("Receipt missing. Retry with the same inventory.");
}
export function ImportInventory({
  close,
  done,
}: {
  close: () => void;
  done: () => void;
}) {
  const client = useQueryClient();
  const [id, setId] = useState("");
  const [progress, setProgress] = useState("");
  const [error, setError] = useState<Error | null>(null);
  const pending = useRef<AbortController | null>(null);
  useEffect(() => () => pending.current?.abort(), []);
  return (
    <Modal title="Import inventory" close={close}>
      <form
        autoComplete="off"
        onSubmit={async (e) => {
          e.preventDefault();
          const form = new FormData(e.currentTarget);
          const token = String(form.get("token")).trim();
          const file = form.get("inventory") as File;
          e.currentTarget.querySelector<HTMLInputElement>(
            "input[type=password]",
          )!.value = "";
          const controller = new AbortController();
          pending.current = controller;
          setError(null);
          setProgress("Checking file…");
          try {
            await upload(file, id, token, controller.signal, setProgress);
            await client.invalidateQueries();
            done();
          } catch (err) {
            if (!controller.signal.aborted) {
              setError(err as Error);
              setProgress("");
            }
          }
        }}
      >
        <p>
          Choose the .filescan file created on your laptop. Only inventory data
          is uploaded.
        </p>
        <fieldset disabled={!!progress}>
          <label>
            Inventory file
            <input
              name="inventory"
              type="file"
              accept=".filescan"
              required
              onChange={(e) =>
                setId(
                  e.target.files?.[0]?.name.match(
                    new RegExp("^" + idPattern),
                  )?.[0] ?? "",
                )
              }
            />
          </label>
          <label>
            Scan ID
            <input
              required
              pattern={idPattern}
              value={id}
              onChange={(e) => setId(e.target.value)}
              placeholder="From the filename or CLI output"
            />
          </label>
          <label>
            Ingest token
            <input type="password" autoComplete="off" name="token" required />
          </label>
        </fieldset>
        <Problem error={error} />
        {progress ? (
          <div className="bar">
            <span role="status">{progress}</span>
            <button type="button" onClick={close}>
              Stop upload
            </button>
          </div>
        ) : (
          <button className="primary">Upload inventory</button>
        )}
      </form>
    </Modal>
  );
}
