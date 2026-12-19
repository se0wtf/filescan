import { test, binary, inspect } from "./service";
import { expect, type Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { join } from "node:path";
import {
  writeFileSync,
  mkdirSync,
  rmSync,
  readFileSync,
  readdirSync,
} from "node:fs";
// This journey enters a generated credential. Never record the input or headers.
test.use({ trace: "off", reducedMotion: "reduce" });
async function offline(page: Page, home: string) {
  const root = join(home, "Elements"),
    dir = join(home, "pending");
  mkdirSync(join(root, "docs"), { recursive: true });
  writeFileSync(join(root, "docs", "toto.txt"), "paper");
  writeFileSync(join(root, "copy.txt"), "paper");
  const inventory = () => {
    const id = JSON.parse(
      execFileSync(
        binary,
        ["scan", root, "--type", "external", "--offline", "--scan-dir", dir],
        { env: { HOME: join(home, "client") }, encoding: "utf8" },
      ).split("\n")[0],
    ).scan_id;
    return join(
      dir,
      readdirSync(dir).find((n) => n.startsWith(id))!,
    );
  };
  const first = inventory();
  rmSync(join(root, "docs"), { recursive: true });
  const last = inventory();
  rmSync(root, { recursive: true });
  const token = readFileSync(join(home, "server.db.token"), "utf8").trim();
  for (const path of [last, first]) {
    await page
      .getByRole("button", { name: "Import inventory" })
      .click({ timeout: 4000 });
    await page.getByLabel("Inventory file").setInputFiles(path);
    await page.getByLabel("Ingest token").fill(token);
    await page.getByRole("button", { name: "Upload inventory" }).click();
    await expect(page.getByText("Inventory accepted")).toBeVisible();
    await expect(page.getByRole("dialog")).toHaveCount(0);
  }
  expect(
    await page
      .evaluate(() =>
        JSON.stringify([
          localStorage,
          sessionStorage,
          location.href,
          document.body.innerText,
        ]),
      )
      .then((text) => text.includes(token)),
  ).toBe(false);
  await expect(page.getByText(/Uploaded ·/)).toBeVisible();
  await expect(page.getByText("Elements", { exact: true })).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Scan", exact: true }),
  ).toHaveCount(0);
}
test("import disconnected inventories in reverse order", async ({
  app,
  home,
}) => offline(app, home));
test("browse a retained snapshot, pin and inspect its contents", async ({
  app: page,
  home,
  browserName,
}, info) => {
  await offline(page, home);
  await page.getByRole("link", { name: "Browse" }).click();
  const button = (name: string) =>
    page.getByRole("button", { name, exact: true });
  await expect(button("copy.txt")).toBeVisible();
  await expect(button("toto.txt")).toHaveCount(0);
  await page.getByLabel("Choose snapshot").selectOption({ index: 1 });
  await button("Pin snapshot").click();
  await expect(button("Unpin snapshot")).toBeVisible();
  await button("Expand docs").click();
  await expect(page.getByText("toto.txt", { exact: true })).toBeVisible();
  await button("Collapse docs").click();
  await button("docs").click();
  await expect(
    page.getByRole("navigation", { name: "Folder path" }),
  ).toContainText("docs");
  await expect(page.getByRole("cell", { name: "5 B" })).toBeVisible();
  expect((await button("Filters").boundingBox())!.height).toBeLessThan(56);
  await inspect(page, info, "folder");
  await button("toto.txt").click();
  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText("docs/toto.txt");
  await expect(dialog).toContainText("Removed");
  await expect(dialog).toContainText("copy.txt");
  await dialog.getByRole("button", { name: "Elements · copy.txt" }).click();
  await expect(dialog.getByRole("heading", { name: "copy.txt" })).toBeVisible();
  await button("Back to previous file").click();
  await expect(
    dialog.getByRole("heading", { name: "docs/toto.txt" }),
  ).toBeVisible();
  await page.bringToFront();
  if (browserName === "chromium")
    await page
      .context()
      .grantPermissions(["clipboard-write", "clipboard-read"]);
  await dialog.getByRole("button", { name: "Copy path" }).click();
  if (browserName === "chromium") {
    await expect(dialog).toContainText("Copied");
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(
      "docs/toto.txt",
    );
  } else {
    await expect(dialog.getByRole("status")).toHaveText(
      /Copied|Copy the selected path manually/,
    );
    if (await dialog.getByLabel("Path to copy").count())
      await expect(dialog.getByLabel("Path to copy")).toHaveValue(
        "docs/toto.txt",
      );
  }
  await inspect(page, info, "details");
  await page.keyboard.press("Escape");
  await expect(button("toto.txt")).toBeFocused();
  await button("Manage library").click();
  await page.getByLabel("Snapshot retention").selectOption("count");
  await page.getByLabel("Snapshots to keep").fill("1");
  await button("Save retention").click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(
    page.getByLabel("Choose snapshot").locator("option"),
  ).toHaveCount(2);
  await button("Manage library").click();
  await button("Disable library").click();
  await expect(page.getByText("Disabled", { exact: true })).toBeVisible();
  await button("Manage library").click();
  await button("Enable library").click();
  await button("Manage library").click();
  await button("Remove library").click();
  await button("Remove history").click();
  await expect(page.getByText("Add your first library")).toBeVisible();
});
test("find a lost file through historical search", async ({
  app: page,
  home,
}, info) => {
  await offline(page, home);
  await page.keyboard.press("Control+k");
  const field = page.getByRole("searchbox", { name: "Filename" });
  await expect(field).toBeFocused();
  await field.fill("to?o.*");
  await field.press("Enter");
  await expect(page.getByText("No matches")).toBeVisible();
  await page.getByLabel("Presence").selectOption("history");
  await page.getByRole("button", { name: "Filters" }).click();
  await page.getByLabel("Extension").fill("txt");
  await page.getByLabel("Minimum bytes").fill("5");
  await page.getByLabel("Maximum bytes").fill("5");
  await page.getByLabel("Path contains").fill("docs/");
  await page
    .getByRole("combobox", { name: "Library", exact: true })
    .selectOption({ label: "Elements" });
  await page.getByRole("button", { name: "Search files" }).click();
  await expect(page.getByText("docs/toto.txt", { exact: true })).toBeVisible();
  await expect(page.getByText(/Last seen/)).toBeVisible();
  await page.getByRole("button", { name: "dark theme" }).click();
  await inspect(page, info, "history");
  await page.getByRole("button", { name: "docs/toto.txt" }).click();
  await expect(page.getByRole("dialog")).toContainText("copy.txt");
});
test("resume an inventory after the first chunk and replay its receipt", async ({
  app: page,
  home,
}) => {
  const root = join(home, "Large"),
    dir = join(home, "pending");
  mkdirSync(root);
  for (let i = 0; i < 3000; i++)
    writeFileSync(join(root, "image-" + i + ".jpg"), "abc");
  const id = JSON.parse(
    execFileSync(
      binary,
      [
        "scan",
        root,
        "--type",
        "external",
        "--offline",
        "--scan-dir",
        dir,
        "--quiet",
      ],
      { env: { HOME: join(home, "client") }, encoding: "utf8" },
    ).split("\n")[0],
  ).scan_id;
  const file = join(
    dir,
    readdirSync(dir).find((n) => n.startsWith(id))!,
  );
  const data = readFileSync(file);
  rmSync(root, { recursive: true });
  const token = readFileSync(join(home, "server.db.token"), "utf8").trim();
  const headers = { Authorization: "Bearer " + token };
  const size = 1024 * 1024;
  expect(data.length).toBeGreaterThan(size);
  const url = new URL("/api/v1/uploads", page.url()).href;
  const { createHash } = await import("node:crypto");
  const begin = await page.request.post(url, {
    headers,
    data: {
      scan_id: id,
      size: data.length,
      sha256: createHash("sha256").update(data).digest("hex"),
    },
  });
  expect(begin.status()).toBe(200);
  const partial = await page.request.patch(url + "/" + id, {
    headers: { ...headers, "Upload-Offset": "0" },
    data: data.subarray(0, size),
  });
  expect(partial.status()).toBe(200);
  const offsets: number[] = [];
  page.on("request", (r) => {
    if (r.method() === "PATCH")
      offsets.push(Number(r.headers()["upload-offset"]));
  });
  for (let i = 0; i < 2; i++) {
    await page.getByRole("button", { name: "Import inventory" }).click();
    await page.getByLabel("Inventory file").setInputFiles(file);
    await page.getByLabel("Ingest token").fill(token);
    await page.getByRole("button", { name: "Upload inventory" }).click();
    await expect(page.getByText("Inventory accepted")).toBeVisible();
  }
  expect(offsets[0]).toBe(size);
  expect(offsets).toHaveLength(Math.ceil(data.length / size) - 1);
  await page.getByRole("link", { name: "Browse" }).click();
  await expect(
    page.getByLabel("Choose snapshot").locator("option"),
  ).toHaveCount(1);
});
