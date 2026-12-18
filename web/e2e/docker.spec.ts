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
  if (process.env.FILESCAN_STAGE !== "restored") {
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
  }
  await inspect(page, info, "three-libraries");
  await page.getByRole("link", { name: "a", exact: true }).click();
  await click("docs");
  await click("toto.txt");
  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText("b · copy/toto.txt");
  await expect(dialog).toContainText("nas · docs/toto.txt");
  await dialog.getByRole("button", { name: "Copy path" }).click();
  await expect(dialog.getByLabel("Path to copy")).toHaveValue("docs/toto.txt");
  await page.keyboard.press("Escape");
  await page.getByRole("link", { name: "Search", exact: true }).click();
  await page.getByLabel("Filename", { exact: true }).fill("toto.txt");
  await click("Search files");
  await expect(page.getByRole("article")).toHaveCount(3);
  await page.getByRole("link", { name: "Compare", exact: true }).click();
  for (const label of ["Source a", "Source b", "Target nas"])
    await page.getByLabel(label, { exact: true }).check();
  await click("Run comparison");
  const missing = page.getByRole("region", {
    name: "Missing files",
    exact: true,
  });
  await expect(missing).toContainText("2 paths · 8 KiB");
  await expect(missing).toContainText("docs/gone.txt");
  await expect(missing).toContainText("docs/edit.txt");
  await expect(missing).toContainText("Modified");
  await expect(missing).not.toContainText("save.txt");
  await expect(page.getByText("3 of 5 · 60%")).toBeVisible();
  await expect(page.getByText("12 KiB of 20 KiB · 60%")).toBeVisible();
  await inspect(page, info, "drive-coverage");
  await click("Modified · 2");
  const modified = page.getByRole("region", { name: "Modified", exact: true });
  await expect(modified).toContainText("docs/edit.txt");
  await modified.getByText("docs/save.txt").click();
  await expect(dialog).toContainText("old/save.txt");
  await expect(dialog).toContainText("Verified · BLAKE3 and size");
  await expect(dialog).toContainText("Modified at expected path");
  await inspect(page, info, "saved-original");
  await page.keyboard.press("Escape");
  await page
    .getByRole("combobox", { name: "Finding", exact: true })
    .selectOption("all");
  const files = page.getByRole("region", { name: "All source files" });
  await expect(files).toContainText("Exact match");
  await expect(files).toContainText("Duplicate");
  await files.getByText("photos/original.jpg").click();
  await expect(dialog).toContainText("albums/renamed.jpg");
  await page.keyboard.press("Escape");
  await click("Missing · 2");
  const mode = page.getByLabel("Comparison mode");
  await mode.selectOption("copy");
  const copies = page.getByRole("region", { name: "Missing copies" });
  await expect(copies).toContainText("3 paths · 12 KiB");
  await expect(copies).toContainText("copy/toto.txt");
  await mode.selectOption("exact");
  await expect(
    page.getByRole("region", { name: "Missing at expected path" }),
  ).toContainText("5 paths · 20 KiB");
  await mode.selectOption("content");
  await expect(
    page.getByRole("region", { name: "Missing at expected path" }),
  ).toHaveCount(0);
  await click("Reverse");
  await expect(missing).toContainText("docs/save.txt");
  await expect(missing).toContainText("docs/edit.txt");
  await expect(missing).toContainText("2 paths · 8 KiB");
  await expect(missing).not.toContainText("gone.txt");
  expect(issues).toEqual([]);
});
