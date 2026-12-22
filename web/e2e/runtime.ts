import { spawn, spawnSync, type ChildProcess } from "node:child_process";
import {
  mkdirSync,
  writeFileSync,
  openSync,
  closeSync,
  existsSync,
  appendFileSync,
} from "node:fs";
import { resolve } from "node:path";
import { createServer } from "node:net";
import { randomUUID } from "node:crypto";

export default async function setup() {
  const repo = resolve(".."),
    root = resolve(".runtime", randomUUID()),
    data = resolve(root, "data");
  mkdirSync(root, { recursive: true });
  const exe = (name: string) =>
    process.platform === "win32" ? name + ".exe" : name;
  let gateway: ChildProcess | undefined,
    initialized = false;
  const cmd = (
    name: string,
    args: string[],
    env = process.env,
    quiet = false,
  ) => {
    const result = spawnSync(name, args, {
      cwd: repo,
      env,
      encoding: "utf8",
      timeout: name === "go" ? 300000 : 30000,
      windowsHide: true,
    });
    if (result.status !== 0)
      throw new Error(
        `${name}: exit ${result.status} ${result.error?.message ?? ""} ${quiet ? "(output redacted)" : result.stderr}`,
      );
    return result.stdout;
  };
  const freePort = () =>
    new Promise<number>((ok, fail) => {
      const s = createServer();
      s.once("error", fail);
      s.listen(0, "127.0.0.1", () => {
        const p = (s.address() as { port: number }).port;
        s.close(() => ok(p));
      });
    });
  // Console targets are deliberately fixed. Refuse to reuse any existing listener.
  const assertFree = (port: number) =>
    new Promise<void>((ok, fail) => {
      const s = createServer();
      s.once("error", () =>
        fail(
          new Error(`Port ${port} already in use; no existing service touched`),
        ),
      );
      s.listen(port, "127.0.0.1", () => s.close(() => ok()));
    });
  const cleanup = async () => {
    if (gateway && !gateway.killed) {
      gateway.kill();
      await new Promise<void>((r) => {
        if (gateway!.exitCode !== null) r();
        else gateway!.once("exit", () => r());
      });
    }
    let stopped = !initialized;
    if (initialized) {
      const stop = spawnSync(
        exe("pg_ctl"),
        ["-D", data, "-m", "fast", "-w", "stop"],
        { windowsHide: true, encoding: "utf8", timeout: 20000 },
      );
      const status = spawnSync(exe("pg_ctl"), ["-D", data, "status"], {
        windowsHide: true,
        encoding: "utf8",
        timeout: 10000,
      });
      appendFileSync(
        resolve(root, "lifecycle.log"),
        `${stop.stdout}\n${stop.stderr}\n${status.stdout}\n${status.stderr}`,
      );
      stopped =
        status.status === 3 && !existsSync(resolve(data, "postmaster.pid"));
    }
    const result = JSON.stringify(
      {
        postgres_stopped: stopped,
        gateway_stopped:
          !gateway || gateway.exitCode !== null || gateway.signalCode !== null,
        cluster: root,
        isolated: true,
        mode: "disabled",
        credentials_persisted: false,
      },
      null,
      2,
    );
    writeFileSync(resolve(root, "result.json"), result);
    if (process.env.HGW_EVIDENCE_DIR)
      writeFileSync(
        resolve(process.env.HGW_EVIDENCE_DIR, "runtime.json"),
        result,
      );
    delete process.env.E2E_ROOT_KEY;
    delete process.env.E2E_OTHER_KEY;
    delete process.env.E2E_PG_DATA;
    delete process.env.E2E_PG_PORT;
    if (!stopped)
      throw new Error(
        "Isolated cluster shutdown not verified; retained for inspection",
      );
  };
  try {
    await assertFree(8080);
    await assertFree(8081);
    cmd(exe("initdb"), [
      "-D",
      data,
      "-U",
      "postgres",
      "--auth=trust",
      "--no-locale",
      "--encoding=UTF8",
    ]);
    initialized = true;
    const port = await freePort();
    process.env.E2E_PG_DATA = data;
    process.env.E2E_PG_PORT = String(port);
    const log = openSync(resolve(root, "lifecycle.log"), "a");
    const start = spawnSync(
      exe("pg_ctl"),
      [
        "-D",
        data,
        "-l",
        resolve(root, "postgres.log"),
        "-o",
        `-h 127.0.0.1 -p ${port} -c log_statement=none -c log_min_error_statement=panic -c log_parameter_max_length=0 -c log_parameter_max_length_on_error=0`,
        "-w",
        "start",
      ],
      { stdio: ["ignore", log, log], windowsHide: true, timeout: 20000 },
    );
    closeSync(log);
    if (start.status !== 0)
      throw new Error("Isolated PostgreSQL failed to start");
    const dsn = `postgres://postgres@127.0.0.1:${port}/postgres?sslmode=disable`;
    for (const name of ["migrate", "identity-bootstrap", "gateway"])
      cmd("go", [
        "build",
        "-buildvcs=false",
        "-o",
        resolve(root, exe(name)),
        "./cmd/" + name,
      ]);
    cmd(resolve(root, exe("migrate")), ["up"], {
      ...process.env,
      GATEWAY_MIGRATION_DATABASE_URL: dsn,
    });
    cmd(exe("psql"), [
      dsn,
      "-v",
      "ON_ERROR_STOP=1",
      "-c",
      "CREATE ROLE web_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE; GRANT hgw_app TO web_app; CREATE ROLE web_bootstrap LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE; GRANT hgw_identity_bootstrap TO web_bootstrap;",
    ]);
    const bootstrap = () =>
      JSON.parse(
        cmd(
          resolve(root, exe("identity-bootstrap")),
          ["Browser tenant"],
          {
            ...process.env,
            GATEWAY_BOOTSTRAP_DATABASE_URL: dsn.replace(
              "postgres@",
              "web_bootstrap@",
            ),
          },
          true,
        ),
      );
    const issued = bootstrap(),
      other = bootstrap();
    process.env.E2E_ROOT_KEY = issued.secret;
    process.env.E2E_OTHER_KEY = other.secret;
    writeFileSync(
      resolve(root, "policy.json"),
      JSON.stringify({
        rules: [
          {
            id: "browser-local",
            tenant_id: issued.tenant_id,
            kind: "vllm",
            base_url: "http://127.0.0.1:8000/v1",
            local: true,
            private_networks: ["127.0.0.1/32"],
            allow_loopback: true,
          },
        ],
        egress_cidrs: ["127.0.0.1/32"],
      }),
    );
    gateway = spawn(resolve(root, exe("gateway")), [], {
      cwd: repo,
      windowsHide: true,
      stdio: "ignore",
      env: {
        ...process.env,
        GATEWAY_MODE: "disabled",
        GATEWAY_ADDR: "127.0.0.1:8080",
        GATEWAY_MANAGEMENT_ADDR: "127.0.0.1:8081",
        GATEWAY_IDENTITY_DATABASE_URL: dsn.replace("postgres@", "web_app@"),
        GATEWAY_CATALOG_POLICY_FILE: resolve(root, "policy.json"),
        GATEWAY_VALKEY_URL: "",
        GATEWAY_REDIS_URL: "",
        GATEWAY_IDENTITY_LOCAL_ADMIN: "false",
      },
    });
    let ready = false;
    for (let i = 0; i < 100; i++) {
      try {
        if (
          (
            await fetch("http://127.0.0.1:8081/readyz", {
              signal: AbortSignal.timeout(1000),
            })
          ).ok
        ) {
          ready = true;
          break;
        }
      } catch {
        /* startup */
      }
      await new Promise((r) => setTimeout(r, 100));
    }
    if (!ready) throw new Error("Gateway process not ready");
    console.log(
      "Native PostgreSQL isolated cluster + real gateway (inference disabled) ready. No credentials in artifacts.",
    );
    return cleanup;
  } catch (e) {
    await cleanup();
    throw e;
  }
}
