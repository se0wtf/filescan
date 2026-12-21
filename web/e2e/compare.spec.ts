import { expect, type Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { mkdirSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { binary, inspect, test } from "./service";

function scan(
  home: string,
  name: string,
  files: Record<string, number>,
  ...options: string[]
) {
  const root = join(home, name);
  for (const [file, size] of Object.entries(files)) {
    const path = join(root, file);
    mkdirSync(dirname(path), { recursive: true });
    writeFileSync(path, Buffer.alloc(size, 7));
  }
  execFileSync(
    binary,
    [
      "scan",
      root,
      "--database",
      join(home, "server.db"),
      "--offline",
      "--quiet",
      ...options,
    ],
    { env: { HOME: home } },
  );
}
const button = (page: Page, name: string) =>
  page.getByRole("button", { name, exact: true });
test("choose one snapshot per library and compare dates", async ({
  app: page,
  home,
}, info) => {
  scan(home, "Drive", { "a.txt": 5 });
  scan(home, "Drive", { "b.txt": 9 });
  await page.reload();
  await page.getByRole("link", { name: "Compare" }).click();
  const source = page.getByLabel("Source Drive", { exact: true });
  await expect(source).toHaveCount(1);
  await source.press("Space");
  await page.getByLabel("Target Drive", { exact: true }).check();
  const run = button(page, "Run comparison");
  await expect(run).toBeDisabled();
  await expect(page.getByRole("alert")).toContainText("same snapshot");
  const snapshots = page.getByLabel("Source snapshot for Drive");
  await expect(snapshots.locator("option")).toHaveCount(3);
  await snapshots.selectOption({ index: 1 });
  await expect(run).toBeDisabled();
  await snapshots.selectOption({ index: 2 });
  await inspect(page, info, "selection");
  await run.click();
  await expect(page.getByText("Verified", { exact: true })).toBeVisible();
  await button(page, "Reverse").click();
  await expect(page.getByText("b.txt", { exact: true })).toBeVisible();
  await expect(page.getByText("Incomplete", { exact: true })).toBeVisible();
});
test("separate losses from unresolved paths, expand and review folders", async ({
  app: page,
  home,
}, info) => {
  scan(home, "Local", {
    "pics/old.jpg": 4096,
    "docs/x.txt": 8192,
    "docs/nested/y.jpg": 9000,
  });
  scan(
    home,
    "Remote",
    { "a/old.jpg": 4096, "b/old.jpg": 4096 },
    "--type",
    "network",
  );
  await page.reload();
  await page.getByRole("link", { name: "Compare" }).click();
  await page.getByLabel("Source Local", { exact: true }).check();
  await page.getByLabel("Target Remote", { exact: true }).check();
  await button(page, "Run comparison").click();
  const missing = page.getByRole("region", {
    name: "Missing files",
    exact: true,
  });
  const unknown = page.getByRole("region", {
    name: "Missing path, content unknown",
  });
  await expect(missing).toContainText("docs/x.txt");
  await expect(missing).not.toContainText("old.jpg");
  await expect(unknown).toContainText("1 path · 4 KiB");
  await expect(unknown).toContainText("Ambiguous");
  await page.getByText("pics/old.jpg", { exact: true }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText("a/old.jpg");
  await expect(dialog).toContainText("b/old.jpg");
  await expect(dialog).toContainText("Filename and size");
  await page.keyboard.press("Escape");
  await page.getByLabel("Show probable matches").uncheck();
  await expect(unknown).not.toContainText("Ambiguous");
  await expect(unknown).toContainText("pics/old.jpg");
  await inspect(page, info, "missing");
  await page.getByLabel("Extension", { exact: true }).fill(".txt");
  await button(page, "Apply").click();
  await button(page, "Folders").click();
  await expect(missing).toContainText("1 path · 8 KiB");
  await expect(unknown).toContainText("0 paths");
  await button(page, "Expand docs").click();
  await button(page, "Expand files in docs").click();
  await expect(missing).toContainText("docs/x.txt");
  await expect(missing).not.toContainText("nested");
  await button(page, "Acknowledge docs/x.txt").click();
  await page.getByLabel("Hide acknowledged").check();
  await expect(missing).not.toContainText("x.txt");
  await page.getByLabel("Hide acknowledged").uncheck();
  await button(page, "Undo docs/x.txt").click();
  await button(page, "Acknowledge docs").click();
  await page.getByLabel("Hide acknowledged").check();
  await expect(missing).not.toContainText("docs");
  await button(page, "Files").click();
  await expect(missing).not.toContainText("x.txt");
  await page.getByLabel("Hide acknowledged").uncheck();
  await button(page, "Undo docs").click();
  await button(page, "Acknowledge docs/x.txt").click();
  await button(page, "New comparison").click();
  await button(page, "Run comparison").click();
  await expect(button(page, "Acknowledge docs/x.txt")).toBeVisible();
  await button(page, "dark theme").click();
  await button(page, "Folders").click();
  await button(page, "Expand docs").click();
  await expect(missing).toContainText("nested");
  await expect(unknown).toContainText("1 path · 4 KiB");
  await inspect(page, info, "tree");
});
test("page grouped results and keep the original snapshots through refresh", async ({
  app: page,
  home,
}, info) => {
  const long = "trips/" + "q".repeat(220) + ".jpg";
  const data = Object.fromEntries(
    Array.from({ length: 51 }, (_, i) => [
      "photos/" + String(i).padStart(2, "0") + ".png",
      i + 100,
    ]),
  );
  scan(home, "Camera", { ...data, [long]: 1 });
  scan(home, "Backup", { elsewhere: 11 });
  await page.reload();
  await page.getByRole("link", { name: "Compare" }).click();
  await page.getByLabel("Source Camera", { exact: true }).check();
  await page.getByLabel("Target Backup", { exact: true }).check();
  await button(page, "Run comparison").click();
  const missing = page.getByRole("region", {
    name: "Missing files",
    exact: true,
  });
  await expect(missing).toContainText("52 paths");
  await page.getByLabel("Sort or group").selectOption("extension");
  await expect(missing.getByRole("heading", { name: ".jpg" })).toBeVisible();
  await expect(missing.getByText(long, { exact: true })).toBeVisible();
  await inspect(page, info, "grouped");
  await button(page, "Next").click();
  await expect(missing).toContainText("photos/50.png");
  await expect(missing).not.toContainText(long);
  await button(page, "Previous").click();
  await page.getByLabel("Sort or group").selectOption("directory");
  await expect(missing.getByRole("heading", { name: "photos" })).toBeVisible();
  scan(home, "Backup", data);
  const refreshed = page.waitForResponse(
    (r) => r.url().includes("/results?") && r.url().includes("sort=directory"),
  );
  await button(page, "Refresh").click();
  await refreshed;
  await expect(missing).toContainText("52 paths");
  await button(page, "New comparison").click();
  await button(page, "Run comparison").click();
  await expect(missing).toContainText("1 path · 1 B");
});
test("a folder review only hides the selected snapshot", async ({
  app: page,
  home,
}) => {
  scan(home, "Drive", { "docs/report.txt": 5 });
  scan(home, "Drive", { "docs/report.txt": 9 });
  await page.reload();
  await page.getByRole("link", { name: "Compare" }).click();
  await page.getByLabel("Source Drive", { exact: true }).check();
  await page.getByLabel("Target Drive", { exact: true }).check();
  const choices = page.getByLabel("Source snapshot for Drive");
  await expect(choices.locator("option")).toHaveCount(3);
  await choices.selectOption({ index: 2 });
  await button(page, "Run comparison").click();
  await button(page, "Folders").click();
  await button(page, "Acknowledge docs").click();
  await page.getByLabel("Hide acknowledged").check();
  await button(page, "Reverse").click();
  await expect(button(page, "Expand docs")).toBeVisible();
  await button(page, "Files").click();
  await expect(
    page.getByText("docs/report.txt", { exact: true }),
  ).toBeVisible();
});
test("an unhashed renamed photo never adds to confirmed missing bytes", async ({
  app: page,
  home,
}) => {
  scan(home, "Original", { "pics/photo.jpg": 4096, "docs/notes.txt": 8192 });
  scan(home, "Share", { "renamed.jpg": 4096 }, "--type", "network");
  await page.reload();
  await page.getByRole("link", { name: "Compare" }).click();
  await page.getByLabel("Source Original", { exact: true }).check();
  await page.getByLabel("Target Share", { exact: true }).check();
  await button(page, "Run comparison").click();
  const confirmed = page.getByRole("region", {
    name: "Missing files",
    exact: true,
  });
  const unresolved = page.getByRole("region", {
    name: "Missing path, content unknown",
  });
  await expect(confirmed).toContainText("1 path · 8 KiB");
  await expect(confirmed).toContainText("docs/notes.txt");
  await expect(unresolved).toContainText("1 path · 4 KiB");
  await expect(unresolved).toContainText("pics/photo.jpg");
  await expect(page.getByText(/1 confirmed missing · 8 KiB/)).toBeVisible();
  await button(page, "Folders").click();
  await expect(confirmed).toContainText("1 missing · 8 KiB");
  await expect(unresolved).toContainText("1 unknown · 4 KiB");
  await expect(unresolved).not.toContainText("1 missing");
  await button(page, "Reverse").click();
  await expect(page.getByText("Inconclusive", { exact: true })).toBeVisible();
  await expect(page.getByText("0 of 0 · Unavailable")).toBeVisible();
  await expect(page.getByText(/Unhashed source files 1 · 4 KiB/)).toBeVisible();
});
test("deep folders keep the file and review controls readable", async ({
  app: page,
  home,
}, info) => {
  const parts = Array.from({ length: 10 }, (_, i) => "folder-" + i);
  const path = parts.join("/") + "/photo.jpg";
  scan(home, "Source1", { [path]: 8 });
  scan(home, "Target1", { "other.txt": 1 });
  await page.reload();
  await page.getByRole("link", { name: "Compare" }).click();
  await page.getByLabel("Source Source1", { exact: true }).check();
  await page.getByLabel("Target Target1", { exact: true }).check();
  await button(page, "Run comparison").click();
  await button(page, "Folders").click();
  for (let i = 1; i <= parts.length; i++) {
    await button(page, "Expand " + parts.slice(0, i).join("/")).click();
  }
  await button(page, "Expand files in " + parts.join("/")).click();
  const file = page.getByText(path, { exact: true });
  await expect(file).toBeVisible();
  expect((await file.boundingBox())!.width).toBeGreaterThan(160);
  await inspect(page, info, "deep-folders");
});

test("inspect duplicate paths and compare selected folders", async ({
  app: page,
  home,
}, info) => {
  scan(home, "Envy", {
    "Photos/2025/a.jpg": 11,
    "Copy/a.jpg": 11,
    "Archive/a.jpg": 11,
    "Video/b.mov": 17,
    "Other/c.txt": 23,
    "Copy/c.txt": 23,
  });
  scan(home, "Backup", { "Saved/2025/a.jpg": 11, "Elsewhere/b.mov": 17 });
  await page.reload();
  await page.getByRole("link", { name: "Duplicates 3 on Envy" }).click();
  await page.getByRole("button", { name: /3 paths/ }).click();
  for (const path of ["Photos/2025/a.jpg", "Copy/a.jpg", "Archive/a.jpg"])
    await expect(button(page, path)).toBeVisible();
  await expect(button(page, "Copy path")).toHaveCount(3);
  if (info.project.use.browserName === "chromium") {
    await page
      .context()
      .grantPermissions(["clipboard-write", "clipboard-read"]);
    await button(page, "Copy path").first().click();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(
      "Archive/a.jpg",
    );
  }
  await button(page, "dark theme").click();
  await inspect(page, info, "duplicates");
  await button(page, "Archive/a.jpg").click();
  await expect(page.getByRole("dialog")).toContainText("Archive/a.jpg");
  await page.keyboard.press("Escape");
  await page.getByRole("link", { name: "Compare" }).click();
  for (const [name, dirs] of [
    ["Source Envy", ["Photos", "Video"]],
    ["Target Backup", ["Saved"]],
  ] as const) {
    await page.getByLabel(name, { exact: true }).check();
    await button(page, "Choose folders for " + name).click();
    const dialog = page.getByRole("dialog");
    for (const dir of dirs)
      await dialog.getByRole("checkbox", { name: dir, exact: true }).check();
    if (name === "Source Envy") await inspect(page, info, "folder-picker");
    await button(page, "Apply folders").click();
  }
  await page.getByLabel("Comparison mode").selectOption("exact");
  await button(page, "Run comparison").click();
  await expect(
    page.getByRole("heading", { name: "Missing files (on Backup)" }),
  ).toBeVisible();
  await expect(
    page.getByText("Video/b.mov", { exact: true }).first(),
  ).toBeVisible();
  await expect(page.getByText("Other/c.txt")).toHaveCount(0);
  await inspect(page, info, "selected-results");
  await button(page, "Reverse").click();
  await expect(
    page.getByRole("heading", { name: "Missing files (on Envy)" }),
  ).toBeVisible();
});

test("choose nested roots, reset and name combined targets", async ({
  app: page,
  home,
}) => {
  scan(home, "Drive", { "Photos/Trips/a.jpg": 10, "Photos/Else/b.jpg": 20 });
  scan(home, "NAS", { one: 1 });
  scan(home, "Next", { two: 2 });
  await page.reload();
  await page.getByRole("link", { name: "Compare" }).click();
  for (const name of ["Source Drive", "Target NAS", "Target Next"])
    await page.getByLabel(name, { exact: true }).check();
  await button(page, "Choose folders for Source Drive").click();
  await button(page, "Open Photos, 2 files").click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("checkbox", { name: "Trips" }).press("Space");
  await button(page, "Root").click();
  await dialog.getByRole("checkbox", { name: "Photos" }).check();
  await expect(button(page, "Remove Photos/Trips")).toHaveCount(0);
  await button(page, "Whole library").click();
  await button(page, "Open Photos, 2 files").click();
  await dialog.getByRole("checkbox", { name: "Trips" }).check();
  await button(page, "Apply folders").click();
  await button(page, "Run comparison").click();
  const heading = page.getByRole("heading", {
    name: "Missing files (on NAS and Next)",
  });
  await expect(heading).toBeVisible();
  await expect(
    page.getByText("Photos/Trips/a.jpg", { exact: true }),
  ).toBeVisible();
  await expect(page.getByText("Photos/Else/b.jpg")).toHaveCount(0);
  await button(page, "Folders").click();
  await expect(heading).toBeVisible();
});

test("hide paths across duplicates and compare without changing coverage", async ({
  app: page,
  home,
}, info) => {
  scan(home, "Drive", {
    "Documents/a": 11,
    "Copy/a": 11,
    "Photos/a": 11,
    "Documents/lost": 7,
  });
  scan(home, "Backup", { "Saved/a": 11 });
  await page.reload();
  await page.getByRole("link", { name: "Duplicates 2 on Drive" }).click();
  await page.getByRole("button", { name: /3 paths/ }).click();
  await button(page, "Hide this folder").first().click();
  await expect(page.getByRole("button", { name: /2 paths/ })).toBeVisible();
  await button(page, "Undo").click();
  await expect(page.getByRole("button", { name: /3 paths/ })).toBeVisible();
  await page.locator(".hidePaths summary").press("Enter");
  const pattern = page.getByLabel("Hide pattern for Drive");
  await pattern.fill("Documents/*");
  await pattern.press("Enter");
  await expect(page.getByRole("button", { name: /2 paths/ })).toBeVisible();
  await inspect(page, info, "hidden-duplicates");
  await page.reload();
  await expect(page.getByRole("button", { name: /2 paths/ })).toBeVisible();
  await page.getByRole("link", { name: "Compare" }).click();
  for (const label of ["Source Drive", "Target Backup"])
    await page.getByLabel(label, { exact: true }).check();
  await button(page, "Run comparison").click();
  await expect(page.locator(".report.missing")).toContainText(
    "No visible results",
  );
  await expect(button(page, "Missing · 1")).toBeVisible();
  await page.locator(".hidePaths summary").click();
  const target = page.getByLabel("Hide pattern for Backup");
  await target.fill("Saved/*");
  await target.press("Enter");
  await page.getByRole("combobox", { name: "Finding" }).selectOption("all");
  await expect(page.getByText("Documents/lost", { exact: true })).toHaveCount(
    0,
  );
  await page.getByText("Photos/a", { exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("Hidden evidence");
  await page.keyboard.press("Escape");
  await inspect(page, info, "hidden-compare");
  await button(page, "Clear all").first().click();
  await expect(page.getByText("Documents/lost", { exact: true })).toBeVisible();
  await button(page, "Folders").click();
  await page
    .locator(".findingRow")
    .filter({ hasText: "Documents" })
    .getByText("Hide this folder")
    .click();
  await expect(button(page, "Expand Documents")).toHaveCount(0);
  await button(page, "Undo").click();
  await expect(button(page, "Expand Documents")).toBeVisible();
});

test("hide rules follow snapshots in one browser and leave search and browse intact", async ({
  app: page,
  home,
  browser,
}) => {
  scan(home, "Drive", { "Documents/toto.txt": 11, "Copy/a": 11 });
  await page.reload();
  const duplicates = page.getByRole("link", { name: "Duplicates 1 on Drive" });
  await duplicates.click();
  const first = page.url();
  await page.locator(".hidePaths summary").click();
  const input = page.getByLabel("Hide pattern for Drive");
  await input.fill("../*");
  await input.press("Enter");
  await expect(page.getByRole("alert")).toContainText("relative path");
  await input.fill("Documents/*");
  await input.press("Enter");
  await expect(page.getByText(/No duplicate groups visible/)).toBeVisible();
  const fresh = await browser.newPage();
  try {
    await fresh.goto(first);
    await expect(fresh.getByRole("button", { name: /2 paths/ })).toBeVisible();
  } finally {
    await fresh.close();
  }
  scan(home, "Drive", { "other.txt": 17 });
  await page.getByRole("link", { name: "Back to dashboard" }).click();
  await page.reload();
  await duplicates.click();
  await expect(page).not.toHaveURL(first);
  await expect(page.getByText(/No duplicate groups visible/)).toBeVisible();
  await page.getByRole("link", { name: "Back to dashboard" }).click();
  await page.getByRole("link", { name: "Browse" }).click();
  await button(page, "Documents").click();
  await expect(button(page, "toto.txt")).toBeVisible();
  await page.getByRole("link", { name: "Search", exact: true }).click();
  await page.getByRole("searchbox", { name: "Filename" }).fill("toto.txt");
  await button(page, "Search files").click();
  await expect(button(page, "Documents/toto.txt").first()).toBeVisible();
});
