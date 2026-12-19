import { useQuery, useQueryClient, useMutation } from "@tanstack/react-query";
import type { Setting } from "./retention";

export type Totals = {
  files: number;
  bytes: number;
  errors: number;
  excluded: number;
  bytes_read: number;
  checksum_only?: number;
};
export type Library = Totals & {
  id: string;
  name: string;
  type: "local" | "external" | "network" | "s3";
  root: { path: string };
  exclude?: string[];
  s3?: { connection: string; bucket: string; prefix: string };
  imported: boolean;
  disabled: boolean;
  retention: number | null;
  status: string;
  last_scan: string | null;
  delivered_at?: string;
  snapshot_id?: string;
  scan_id?: string;
  unique_verified_bytes: number;
  duplicates: number;
  unhashed: number;
};
export type Page<T> = { items: T[]; next?: string; next_cursor?: string };
export type Catalog = Page<Library> & {
  roots: string[] | null;
  s3_connections: string[] | null;
};
export type Settings = { listen: string; database: string; retention: Setting };
export async function request<T>(route: string, body?: unknown): Promise<T> {
  const response = await fetch(
    "/api/v1/" + route,
    body === undefined
      ? {}
      : {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        },
  );
  if (!response.ok) {
    const problem = await response.json().catch(() => null);
    throw new Error(
      problem?.error || "Request failed. Check the connection and try again.",
    );
  }
  return response.json();
}
export function useRead<T>(route: string, interval?: number) {
  return useQuery({
    queryKey: [route],
    queryFn: () => request<T>(route),
    refetchInterval: interval,
  });
}
export function useAction(done?: () => void) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ route, body = {} }: { route: string; body?: unknown }) =>
      request(route, body),
    onSuccess: async (_, action) => {
      // Policy changes can remove the open snapshot. Refresh its selector before
      // rendering any new file requests, never refetch a pruned directory.
      await client.invalidateQueries({
        predicate: ({ queryKey }) => {
          const key = String(queryKey[0]);
          return (
            key === "overview" ||
            key.startsWith("scans/") ||
            (!action.route.endsWith("/remove") &&
              key.startsWith("libraries/") &&
              key.includes("/snapshots?"))
          );
        },
      });
      done?.();
    },
  });
}
export function useCatalog() {
  return useQuery({
    queryKey: ["overview"],
    queryFn: async () => {
      const data = await request<Catalog>("overview?limit=200");
      // The dashboard sums libraries only. Inventory entries always stay paged.
      while (data.next_cursor) {
        const page = await request<Page<Library>>(
          "overview?limit=200&cursor=" + data.next_cursor,
        );
        data.items.push(...page.items);
        data.next_cursor = page.next_cursor;
      }
      data.items.sort((a, b) => a.name.localeCompare(b.name));
      return data;
    },
    refetchInterval: (q) =>
      q.state.data?.items.some((l) => l.scan_id) ? 1000 : 15000,
  });
}
