import { test, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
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
  const issues: string[] = [];
  page.on("pageerror", (e) => issues.push(e.message));
  page.on("console", (m) => {
    if (m.type() === "error") issues.push(m.text());
  });
  page.on("response", (r) => {
    if (r.status() >= 400) issues.push(String(r.status()));
  });
  page.on("requestfailed", (r) =>
    issues.push(r.failure()?.errorText ?? "failed"),
  );
  try {
    const line = await Promise.race([
      once(child.stdout, "data").then(([s]) => String(s)),
      once(child, "exit").then(() => {
        throw Error("server exited at startup");
      }),
    ]);
    await page.goto(line.trim().split(" ").at(-1)!);
    await expect(page.getByText("Server online")).toBeVisible();
    const count = page.getByRole("spinbutton");
    await expect(count).toHaveValue("10");
    for (const theme of ["light", "dark"]) {
      await page.getByRole("button", { name: theme + " theme" }).click();
      await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      ).toBeTruthy();
      await page.screenshot({
        path: info.outputPath(theme + ".png"),
        fullPage: true,
      });
      const { violations } = await new AxeBuilder({ page }).analyze();
      expect(
        violations
          .filter((v) => ["critical", "serious"].includes(v.impact ?? ""))
          .map((v) => [v.id, v.nodes.map((n) => n.target)]),
      ).toEqual([]);
    }
    await count.fill("31");
    await page.getByRole("button", { name: "Refresh" }).click();
    await expect(count).toHaveValue("10");
    await count.fill("24");
    await count.press("Enter");
    await expect(page.getByText("Changes saved")).toBeVisible();
    await page.reload();
    await expect(count).toHaveValue("24");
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
