import { defineConfig } from "@playwright/test";
export default defineConfig({
  testDir: "./e2e",
  globalSetup: "./e2e/runtime.ts",
  workers: 1,
  retries: 0,
  timeout: 90000,
  reporter: [["list"]],
  use: {
    baseURL: "http://127.0.0.1:5173",
    trace: "off",
    video: "off",
    screenshot: "off",
    actionTimeout: 15000,
  },
  webServer: {
    command: "npm run dev",
    url: "http://127.0.0.1:5173",
    reuseExistingServer: false,
    timeout: 30000,
  },
  // Playwright failure context contains DOM, including a one-time secret. Disable it.
  preserveOutput: "never",
});
