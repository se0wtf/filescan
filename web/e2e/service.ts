import {
  test as base,
  expect,
  type Page,
  type TestInfo,
} from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

export const binary = resolve("../bin/filescan");
export const test = base.extend<{ home: string; app: Page }>({
  home: async ({}, use) => {
    const home = mkdtempSync(join(tmpdir(), "filescan-"));
    try {
      mkdirSync(join(home, "NAS"));
      mkdirSync(join(home, ".config/filescan"), { recursive: true });
      writeFileSync(
        join(home, ".config/filescan/config.toml"),
        '[s3.photos]\nendpoint="http://127.0.0.1:1"\nregion="test"\naccess_key_env="TEST_ACCESS"\nsecret_key_env="TEST_SECRET"\n',
      );
      await use(home);
    } finally {
      rmSync(home, { recursive: true });
    }
  },
  app: async ({ home, page }, use) => {
    const child = spawn(
      binary,
      [
        "serve",
        "--listen",
        "127.0.0.1:0",
        "--database",
        join(home, "server.db"),
        "--roots",
        join(home, "NAS"),
      ],
      { env: { HOME: home, FILESCAN_RETENTION: "8" } },
    );
    try {
      const line = await Promise.race([
        once(child.stdout, "data").then(([s]) => String(s)),
        once(child, "exit").then(() => {
          throw Error("Startup failed");
        }),
      ]);
      const issues = audit(page);
      await page.goto(line.trim().split(" ").at(-1)!);
      await use(page);
      expect(issues).toEqual([]);
    } finally {
      if (child.exitCode === null) {
        const exited = once(child, "exit");
        child.kill();
        await exited;
      }
    }
  },
});
export function audit(page: Page) {
  const issues: string[] = [];
  page.on("pageerror", (e) => issues.push(e.message));
  page.on("console", (m) => {
    if (m.type() === "error") issues.push(m.text());
  });
  page.on("response", (r) => {
    if (r.status() >= 400)
      issues.push(String(r.status()) + " " + new URL(r.url()).pathname);
  });
  page.on("requestfailed", (r) =>
    issues.push(r.failure()?.errorText ?? "failed"),
  );
  return issues;
}
export async function inspect(page: Page, info: TestInfo, name: string) {
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: info.outputPath(name + ".png"),
    fullPage: true,
  });
  const { violations } = await new AxeBuilder({ page }).analyze();
  expect(
    violations
      .filter((v) => ["critical", "serious"].includes(v.impact ?? ""))
      .map((v) => [v.id, v.nodes.map((n) => [n.target, n.failureSummary])]),
  ).toEqual([]);
}
