/* global console, document */
import { spawnSync } from "node:child_process";
import { writeFileSync, mkdirSync } from "node:fs";
import { resolve } from "node:path";
import { chromium } from "@playwright/test";
const origin = "http://127.0.0.1:5173",
  repo = resolve("..");
mkdirSync(resolve(".runtime"), { recursive: true });
let issued;
if (process.argv.includes("--bootstrap")) {
  const r = spawnSync(
    "docker",
    ["compose", "run", "--rm", "--no-deps", "bootstrap", "Docker tenant"],
    { cwd: repo, encoding: "utf8", windowsHide: true, timeout: 30000 },
  );
  if (r.status !== 0)
    throw new Error(
      "Bootstrap did not confirm success; credential output withheld. Inspect outcome before retry.",
    );
  issued = JSON.parse(r.stdout);
}
const browser = await chromium.launch({ headless: false });
try {
  const page = await browser.newPage({ viewport: null });
  await page.goto(origin);
  await page.getByLabel("API key").waitFor({ state: "visible" });
  if (issued) {
    await page.evaluate((k) => {
      document.querySelector("input[name=key]").value = k;
    }, issued.secret);
    await page.getByRole("button", { name: "Kết nối", exact: true }).click();
    await page
      .getByRole("button", { name: "Ngắt kết nối" })
      .waitFor({ state: "visible", timeout: 15000 });
  }
  writeFileSync(
    resolve(".runtime/docker-session.json"),
    JSON.stringify(
      {
        url: origin,
        pid: process.pid,
        connected: !!issued,
        tenant_id: issued?.tenant_id,
        compose_project: "hybrid-ai-gateway-prod",
        credentials_persisted: false,
      },
      null,
      2,
    ),
  );
  console.log(
    "Docker console opened. Closing this browser does not stop Docker services.",
  );
} catch {
  await browser.close();
  throw new Error("Console could not be opened; Docker services left running.");
}
browser.on("disconnected", () => process.exit(0));
