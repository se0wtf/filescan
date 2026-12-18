import { defineConfig } from "@playwright/test";
export default defineConfig({
  testDir: "./e2e",
  testIgnore: process.env.FILESCAN_SMOKE_URL ? [] : ["**/docker.spec.ts"],
  workers: 1,
  use: { actionTimeout: 7000, trace: "retain-on-failure" },
  projects: [
    { name: "desktop", use: { viewport: { width: 1280, height: 820 } } },
    {
      name: "mobile",
      use: {
        viewport: { width: 375, height: 812 },
        hasTouch: true,
        isMobile: true,
      },
    },
  ],
});
