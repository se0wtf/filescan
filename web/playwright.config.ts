import { defineConfig } from "@playwright/test";
const browser = process.env.FILESCAN_BROWSER ?? "chromium";
if (!["firefox", "chromium", "webkit", "chrome"].includes(browser))
  throw new Error("Unsupported FILESCAN_BROWSER");
export default defineConfig({
  testDir: "./e2e",
  testIgnore: process.env.FILESCAN_SMOKE_URL ? [] : ["**/docker.spec.ts"],
  workers: 1,
  timeout: 60000,
  use: {
    browserName:
      browser === "firefox" || browser === "webkit" ? browser : "chromium",
    channel:
      browser === "chrome" && !process.env.FILESCAN_BROWSER_PATH
        ? "chrome"
        : undefined,
    launchOptions: { executablePath: process.env.FILESCAN_BROWSER_PATH },
    actionTimeout: 10000,
    trace: "retain-on-failure",
  },
  projects: [
    { name: "desktop", use: { viewport: { width: 1280, height: 820 } } },
    {
      name: "mobile",
      use: {
        viewport: { width: 375, height: 812 },
        hasTouch: true,
        isMobile: browser !== "firefox",
      },
    },
  ],
});
