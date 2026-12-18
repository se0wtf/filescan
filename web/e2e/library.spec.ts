import { test, inspect } from "./service";
import { expect } from "@playwright/test";
import { join } from "node:path";
import { writeFileSync, rmSync, mkdirSync, utimesSync } from "node:fs";
test("manage a read-only NAS scan", async ({ app: page, home }, info) => {
  const file = join(home, "NAS", "big.txt");
  writeFileSync(file, Buffer.alloc(1024 * 1024));
  const click = (name: string) =>
    page.getByRole("button", { name, exact: true }).click({ timeout: 4000 });
  await expect(page.getByText("Server online")).toBeVisible();
  await inspect(page, info, "empty");
  await click("Add library");
  await page.getByLabel("Library name").fill("Main NAS");
  await click("Create library");
  await expect(
    page.getByText("Never scanned", { exact: true }).first(),
  ).toBeVisible();
  await click("Scan");
  await page.getByLabel("Read limit").fill("32768");
  await click("Start scan");
  await page.getByRole("link", { name: "Activity" }).click();
  await expect(page.getByText(/KiB read/)).toBeVisible();
  await click("Pause");
  await click("Resume");
  await click("Cancel scan");
  await expect(
    page.getByText("Never scanned", { exact: true }).first(),
  ).toBeVisible();
  await page.getByRole("link", { name: "Dashboard" }).click();
  await click("Scan");
  await click("Start scan");
  await expect(page.getByText("Complete", { exact: true })).toBeVisible();
  await inspect(page, info, "dashboard");
  rmSync(file);
  await click("Scan");
  await click("Start scan");
  await expect(page.getByText(/Library appears empty/)).toBeVisible();
  await click("Cancel scan");
  await expect(page.getByText("Complete", { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Settings" }).click();
  await expect(page.getByText("Locked by environment")).toBeVisible();
  await expect(page.getByRole("spinbutton")).toBeDisabled();
});
test("register an S3 prefix with a server-side connection", async ({
  app: page,
}) => {
  const click = (name: string) =>
    page.getByRole("button", { name, exact: true }).click();
  await click("Add library");
  await page.getByLabel("Library name").fill("Backups");
  await page.getByLabel("Storage type").selectOption("s3");
  await expect(page.getByLabel("Connection")).toHaveValue("photos");
  await page.getByRole("textbox", { name: "Bucket" }).fill("backup");
  await page.getByLabel("Prefix").fill("Photos");
  await click("Create library");
  await expect(page.getByText(/s3:\/\/backup\/Photos\//)).toBeVisible();
  await click("Scan");
  await expect(page.getByRole("dialog")).toContainText("Metadata only");
  await click("Start scan");
  await expect(page.getByText("S3 credentials unavailable")).toBeVisible();
  await click("Cancel scan");
  await expect(page.getByText("Never scanned")).toBeVisible();
});
test("sort, page and filter a long path in one folder", async ({
  app: page,
  home,
}, info) => {
  const name = "report-" + "x".repeat(160) + ".txt";
  const dir = join(home, "NAS", "Reports");
  mkdirSync(dir);
  for (let i = 0; i < 53; i++)
    writeFileSync(join(dir, "a" + i + ".txt"), "small");
  writeFileSync(join(dir, name), "abc");
  writeFileSync(join(home, "NAS", name), "abc");
  utimesSync(join(dir, name), new Date("2024-02-01"), new Date("2024-02-01"));
  const button = (name: string) =>
    page.getByRole("button", { name, exact: true });
  await button("Add library").click();
  await page.getByLabel("Library name").fill("Work");
  await button("Create library").click();
  await button("Scan").click();
  await button("Start scan").click();
  await page.getByRole("link", { name: "Browse" }).click();
  await button("Reports").click();
  await expect(page.getByRole("row")).toHaveCount(51);
  await button("Next").click();
  await expect(button(name)).toBeVisible();
  await button("Size").click();
  await expect(page.getByRole("row").nth(1)).toContainText(name);
  await inspect(page, info, "long-path");
  const search = page.getByRole("searchbox");
  await search.fill("report*");
  await button("Filters").click();
  await page.getByLabel("Modified from").fill("2024-01-01");
  await page.getByLabel("Modified before").fill("2024-02-02");
  await page
    .getByLabel("BLAKE3 or MD5")
    .fill("900150983cd24fb0d6963f7d28e17f72");
  await button("Search files").click();
  await expect(button("Reports/" + name)).toBeVisible();
  await expect(button(name)).toHaveCount(0);
  await button("Back to folder").click();
  await expect(page.getByRole("row")).toHaveCount(51);
});
