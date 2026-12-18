import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToStaticMarkup } from "react-dom/server";
import { expect, test } from "vitest";
import { Dashboard } from "./dashboard";

test("the dashboard dates an offline scan by capture and labels later delivery separately", () => {
  const html = renderToStaticMarkup(
    <QueryClientProvider client={new QueryClient()}>
      <Dashboard
        view="dashboard"
        catalog={{
          roots: null,
          s3_connections: null,
          items: [
            {
              id: "drive",
              type: "external",
              name: "Photos",
              root: { path: "/fixtures/photos" },
              imported: true,
              disabled: false,
              retention: null,
              status: "complete",
              snapshot_id: "observed",
              last_scan: "2025-01-08T12:00:00Z",
              delivered_at: "2025-02-14T12:00:00Z",
              files: 3,
              bytes: 15,
              bytes_read: 5,
              excluded: 0,
              errors: 0,
              duplicates: 1,
              unique_verified_bytes: 5,
              unhashed: 1,
            },
          ],
        }}
      />
    </QueryClientProvider>,
  );
  expect(html).toMatch(/Last scan · [^<]*Jan 2025/);
  expect(html).toMatch(/Uploaded · [^<]*Feb 2025/);
  expect(html.replace(/<[^>]+>/g, " ")).toMatch(/Verified files\s+2\b/);
});
