import { useLayoutEffect, useRef, type ReactNode } from "react";
import { X, HardDrive, Cloud, Network, Server } from "lucide-react";
import type { Library } from "./api";
export function bytes(n: number) {
  const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"];
  let i = 0;
  while (n >= 1024 && i < units.length - 1) {
    i++;
    n /= 1024;
  }
  return n.toLocaleString("en", { maximumFractionDigits: 2 }) + " " + units[i];
}
const dates = new Intl.DateTimeFormat("en-GB", {
  day: "numeric",
  month: "short",
  year: "numeric",
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
});
export function date(t?: string | null) {
  return t ? dates.format(new Date(t)) : "Never scanned";
}
export const kinds = {
  local: "Local storage",
  external: "External drive",
  network: "Network drive",
  s3: "S3 bucket",
};
export function source(l: Library) {
  return l.s3 ? "s3://" + l.s3.bucket + "/" + l.s3.prefix : l.root.path;
}
export function Device({ lib }: { lib: Library }) {
  const Icon = {
    local: Server,
    external: HardDrive,
    network: Network,
    s3: Cloud,
  }[lib.type];
  return (
    <span className={"device " + lib.type}>
      <Icon size={21} />
    </span>
  );
}
export function State({ value }: { value: string }) {
  return (
    <span className={"state " + value}>
      {value[0].toUpperCase() + value.slice(1).replaceAll("_", " ")}
    </span>
  );
}
export function Problem({ error }: { error: Error | null }) {
  if (!error) return null;
  return <p role="alert">{error.message}</p>;
}
export function Modal({
  title,
  close,
  children,
}: {
  title: string;
  close: () => void;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useLayoutEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  return (
    <dialog
      ref={ref}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault();
        close();
      }}
    >
      <div className="bar">
        <h2>{title}</h2>
        <button className="icon" aria-label="Close" onClick={close}>
          <X />
        </button>
      </div>
      {children}
    </dialog>
  );
}
