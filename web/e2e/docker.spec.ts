import { test, expect } from "@playwright/test";
import { audit, inspect } from "./service";

// The Docker suite supplies a unique private bridge address only after both
// laptop containers have exited. Only the NAS is mounted on the server.
test("scan a read-only container mount and locate disconnected copies", async ({
  page,
}, info) => {
  const issues = audit(page);
  await page.goto(process.env.FILESCAN_SMOKE_URL!);
  const click = (name: string) =>
    page.getByRole("button", { name, exact: true }).click();
  await expect(page.getByText("Complete", { exact: true })).toHaveCount(3);
  await click("Scan");
  await page.getByLabel("Scan mode").selectOption("full");
  const started = page.waitForResponse(
    (r) => r.url().endsWith("/api/v1/scans") && r.status() === 202,
  );
  await click("Start scan");
  const id = (await (await started).json()).scan_id;
  await expect
    .poll(
      async () =>
        (
          await (
            await page.request.get(
              process.env.FILESCAN_SMOKE_URL + "/api/v1/scans/" + id,
            )
          ).json()
        ).status,
    )
    .toBe("complete");
  await expect(page.getByText("Complete", { exact: true })).toHaveCount(3);
  await inspect(page, info, "three-libraries");
  await page.getByRole("link", { name: "a", exact: true }).click();
  await click("docs");
  await click("toto.txt");
  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText("b · copy/toto.txt");
  await expect(dialog).toContainText("nas · docs/toto.txt");
  await dialog.getByRole("button", { name: "Copy path" }).click();
  await expect(dialog.getByLabel("Path to copy")).toHaveValue("docs/toto.txt");
  expect(issues).toEqual([]);
});
