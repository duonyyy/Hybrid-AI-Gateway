import { defineConfig } from "@playwright/test";
export default defineConfig({
  testDir: "./e2e",
  testMatch: "console.spec.ts",
  workers: 1,
  retries: 0,
  timeout: 90000,
  reporter: [["list"]],
  preserveOutput: "never",
  use: {
    baseURL: process.env.HGW_DOCKER_ORIGIN ?? "http://127.0.0.1:5173",
    trace: "off",
    video: "off",
    screenshot: "off",
    actionTimeout: 15000,
  },
});
