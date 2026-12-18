import { useState } from "react";
import { History, LockKeyhole } from "lucide-react";
export type Setting = { source: string; value: number; locked: boolean };
export function Retention({
  setting,
  saved,
}: {
  setting: Setting;
  saved: (setting: Setting) => void;
}) {
  const [count, setCount] = useState(
    String(setting.value === -1 ? 10 : setting.value),
  );
  const [unlimited, setUnlimited] = useState(setting.value === -1);
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const value = unlimited ? -1 : Number(count);
  return (
    <section>
      <h2>
        <History />
        Snapshot retention
      </h2>
      <p>
        Choose how many recent snapshots to keep per library. Pinned snapshots
        are always kept. Lowering the limit may immediately remove older
        snapshots.
      </p>
      <form
        onChange={() => setMessage("")}
        onSubmit={async (e) => {
          e.preventDefault();
          setBusy(true);
          try {
            const r = await fetch("/api/v1/settings", {
              method: "PUT",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ retention: value }),
            });
            if (!r.ok) throw Error();
            saved((await r.json()).retention);
            setMessage("Changes saved");
          } catch {
            setMessage("Could not save. Refresh and retry.");
          } finally {
            setBusy(false);
          }
        }}
      >
        <fieldset disabled={setting.locked || busy}>
          <label htmlFor="count">Snapshots per library</label>
          <div className="choice">
            <input
              type="number"
              id="count"
              required
              min="1"
              step="1"
              disabled={unlimited}
              value={unlimited ? "" : count}
              onChange={(e) => setCount(e.target.value)}
            />
            <label>
              <input
                type="checkbox"
                checked={unlimited}
                onChange={(e) => setUnlimited(e.target.checked)}
              />{" "}
              Keep all
            </label>
          </div>
        </fieldset>
        <div className="action">
          {setting.locked ? (
            <span>
              <LockKeyhole size={15} /> Locked by {setting.source}
            </span>
          ) : (
            <button type="submit" disabled={busy || value === setting.value}>
              {busy ? "Saving…" : "Save changes"}
            </button>
          )}
          <span role="status">{message}</span>
        </div>
      </form>
    </section>
  );
}
