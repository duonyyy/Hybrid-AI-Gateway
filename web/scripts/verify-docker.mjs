// Verifies an already running Docker stack; no native/Vite fallback.
/* global fetch, console, setTimeout, AbortSignal */
import { spawnSync } from "node:child_process";
import { writeFileSync, mkdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { chromium } from "@playwright/test";
const repo = resolve("..");
const origin = process.env.HGW_DOCKER_ORIGIN ?? "http://127.0.0.1:15173";
const management =
  process.env.HGW_MANAGEMENT_ORIGIN ?? "http://127.0.0.1:18081";
const project = "hybrid-ai-gateway-prod";
const run = resolve(
  repo,
  "evidence/docker",
  new Date()
    .toISOString()
    .replace(/[-:]/g, "")
    .replace(/\.\d+Z/, "Z"),
);
mkdirSync(run, { recursive: true });
const commands = [];
function docker(args, { secret = false, input } = {}) {
  const r = spawnSync("docker", args, {
    cwd: repo,
    input,
    encoding: "utf8",
    windowsHide: true,
    timeout: 120000,
    maxBuffer: 8 * 1024 * 1024,
  });
  commands.push({
    command: ["docker", ...args].join(" "),
    exit_code: r.status,
    output: secret
      ? "credential output intentionally excluded"
      : r.stdout + r.stderr,
  });
  writeFileSync(
    resolve(run, "commands.json"),
    JSON.stringify(commands, null, 2),
  );
  if (r.status !== 0)
    throw new Error("Docker command failed; credentials omitted");
  return r.stdout;
}
const compose = (...args) =>
  docker(["compose", "-p", project, "-f", "compose.prod.yaml", ...args]);
const bootstrap = (name) =>
  JSON.parse(
    docker(
      [
        "compose",
        "-p",
        project,
        "-f",
        "compose.prod.yaml",
        "run",
        "--rm",
        "--no-deps",
        "bootstrap",
        name,
      ],
      { secret: true },
    ),
  );
const issued = bootstrap("Docker verification"),
  other = bootstrap("Docker isolation");
const ruleID = "verify-" + issued.tenant_id;
const policyPath = resolve(repo, "deploy/docker/.local/catalog-policy.json");
// An explicit registration-only target for this verification tenant. No model service is claimed.
const existing = JSON.parse(readFileSync(policyPath, "utf8"));
existing.rules.push({
  id: ruleID,
  tenant_id: issued.tenant_id,
  kind: "vllm",
  base_url: "http://127.0.0.1:8000/v1",
  local: true,
  private_networks: ["127.0.0.1/32"],
  allow_loopback: true,
});
existing.egress_cidrs = [
  ...new Set([...existing.egress_cidrs, "127.0.0.1/32"]),
];
writeFileSync(policyPath, JSON.stringify(existing));
compose("restart", "gateway");
async function ready(url) {
  for (let i = 0; i < 100; i++) {
    try {
      if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return;
    } catch {
      /* startup */
    }
    await new Promise((r) => setTimeout(r, 200));
  }
  throw new Error("Docker readiness timeout");
}
await ready(origin + "/gateway-ready");
const env = {
  ...process.env,
  E2E_ROOT_KEY: issued.secret,
  E2E_OTHER_KEY: other.secret,
  HGW_DOCKER_ORIGIN: origin,
  HGW_EVIDENCE_DIR: run,
  HGW_OPERATOR_POLICY_ID: ruleID,
};
const result = spawnSync(
  process.execPath,
  [
    "node_modules/@playwright/test/cli.js",
    "test",
    "-c",
    "playwright.docker.config.ts",
  ],
  {
    cwd: resolve(repo, "web"),
    env,
    encoding: "utf8",
    windowsHide: true,
    timeout: 120000,
    maxBuffer: 8 * 1024 * 1024,
  },
);
writeFileSync(resolve(run, "browser.log"), result.stdout + result.stderr);
commands.push({
  command:
    "playwright test -c playwright.docker.config.ts (real Docker Nginx/gateway/PostgreSQL)",
  exit_code: result.status,
});
writeFileSync(resolve(run, "commands.json"), JSON.stringify(commands, null, 2));
if (result.status !== 0) {
  console.log(result.stdout + result.stderr);
  throw new Error("Docker browser E2E failed");
}
console.log(result.stdout);
// Force container recreation against the retained volume; then read the committed resource.
const options = {
  headers: { Authorization: "Bearer " + issued.secret },
  signal: AbortSignal.timeout(5000),
};
const before = await (
  await fetch(management + "/admin/v1/projects", options)
).json();
const saved = before.data.find((p) => p.name === "Browser project");
if (!saved) throw new Error("Missing committed project");
compose("up", "-d", "--no-deps", "--force-recreate", "postgres");
await ready(origin + "/gateway-ready");
const after = await (
  await fetch(management + "/admin/v1/projects", {
    ...options,
    signal: AbortSignal.timeout(5000),
  })
).json();
if (!after.data.some((p) => p.id === saved.id))
  throw new Error("Docker volume persistence failed");
const browser = await chromium.launch({ headless: true });
try {
  const page = await browser.newPage();
  await page.goto(origin + "/policies?id=00000000-0000-4000-8000-000000000001");
  if ((await page.getByLabel("API key").count()) !== 1)
    throw new Error("SPA deep-link failed");
  const response = await page.request.get(origin + "/");
  if (!response.headers()["content-security-policy"])
    throw new Error("Missing CSP");
} finally {
  await browser.close();
}
const ps = compose("ps", "-a", "--format", "json");
writeFileSync(resolve(run, "containers.json"), ps);
writeFileSync(
  resolve(run, "result.json"),
  JSON.stringify(
    {
      passed: true,
      real_docker: true,
      origin,
      nginx_static_build: true,
      volume_persistence: true,
      api_key_saved: false,
      source_inference: "disabled",
      project_id: saved.id,
    },
    null,
    2,
  ),
);
console.log(
  "Docker browser, real database readback after container recreation, SPA and security headers PASS. Evidence: " +
    run,
);
