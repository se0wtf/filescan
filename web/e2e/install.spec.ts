import { test, expect } from "@playwright/test";
import { audit, inspect } from "./service";
import { spawn } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { once } from "node:events";

test("packaged service, appearance and retention", async ({ page }, info) => {
  const home = mkdtempSync(join(tmpdir(), "filescan-"));
  const child = spawn(
    resolve("../bin/filescan"),
    ["serve", "--listen", "127.0.0.1:0"],
    { env: { HOME: home, PATH: "/nonexistent" } },
  );
  const issues = audit(page);
  try {
    const line = await Promise.race([
      once(child.stdout, "data").then(([s]) => String(s)),
      once(child, "exit").then(() => {
        throw Error("server exited at startup");
      }),
    ]);
    await page.goto(line.trim().split(" ").at(-1)!);
    await expect(page.getByText("Server online")).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "Dashboard" }),
    ).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "Add your first library" }),
    ).toBeVisible();
    await page.getByRole("link", { name: "Settings" }).click();
    const count = page.getByRole("spinbutton");
    await expect(count).toHaveValue("10");
    for (const theme of ["light", "dark"]) {
      await page.getByRole("button", { name: theme + " theme" }).click();
      await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
      // Interpolating between light and dark palettes can erase contrast
      // even when both endpoints pass the accessibility audit.
      const fades = await page
        .locator("aside nav a[aria-current]")
        .evaluate((link) =>
          link
            .getAnimations()
            .filter((a) => a instanceof CSSTransition)
            .map((a) => a.transitionProperty),
        );
      expect(fades).not.toContain("color");
      expect(fades).not.toContain("background-color");
      await inspect(page, info, theme);
    }
    await count.fill("31");
    await page.getByRole("button", { name: "Refresh" }).click();
    await expect(count).toHaveValue("10");
    await count.fill("24");
    await count.press("Enter");
    await expect(page.getByText("Changes saved")).toBeVisible();
    await page.reload();
    await expect(count).toHaveValue("24");
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
    await page.getByLabel("Keep all").check();
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(page.getByText("Changes saved")).toBeVisible();
    await page.reload();
    await expect(count).toBeDisabled();
    expect(issues).toEqual([]);
  } finally {
    if (child.exitCode === null) {
      const exited = once(child, "exit");
      child.kill("SIGTERM");
      await exited;
    }
    rmSync(home, { recursive: true });
  }
});
