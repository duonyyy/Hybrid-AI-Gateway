import { test, expect } from "@playwright/test";
import { spawnSync } from "node:child_process";
import { resolve, dirname } from "node:path";
test.afterEach(async ({ page }) => {
  await page
    .evaluate(() =>
      document
        .querySelectorAll("input[type=password],output.secret")
        .forEach((el) => el.remove()),
    )
    .catch(() => {});
});
test("real PostgreSQL outage: console unavailable, recovery reads persisted tenant", async ({
  page,
  request,
}) => {
  const data = process.env.E2E_PG_DATA!,
    port = process.env.E2E_PG_PORT!;
  if (
    !data ||
    (!resolve(data).startsWith(resolve(".runtime") + "\\") &&
      !resolve(data).startsWith(resolve(".runtime") + "/"))
  )
    throw new Error("Only this run cluster is allowed");
  const command = (args: string[]) =>
    spawnSync(process.platform === "win32" ? "pg_ctl.exe" : "pg_ctl", args, {
      windowsHide: true,
      stdio: "ignore",
      timeout: 20000,
    }).status;
  await page.goto("/");
  try {
    expect(command(["-D", data, "-m", "fast", "-w", "stop"])).toBe(0);
    expect((await request.get("http://127.0.0.1:8081/readyz")).status()).toBe(
      503,
    );
    await page.evaluate((k) => {
      (document.querySelector("input[name=key]") as HTMLInputElement).value = k;
    }, process.env.E2E_ROOT_KEY!);
    await page.getByRole("button", { name: "Kết nối", exact: true }).click();
    await expect(page.getByRole("alert")).toContainText(
      "Dịch vụ chưa sẵn sàng",
    );
    await expect(
      page.getByRole("button", { name: "Ngắt kết nối" }),
    ).toHaveCount(0);
  } finally {
    expect(
      command([
        "-D",
        data,
        "-l",
        resolve(dirname(data), "postgres.log"),
        "-o",
        `-h 127.0.0.1 -p ${port} -c log_statement=none -c log_min_error_statement=panic -c log_parameter_max_length=0 -c log_parameter_max_length_on_error=0`,
        "-w",
        "start",
      ]),
    ).toBe(0);
  }
  await expect
    .poll(async () =>
      (await request.get("http://127.0.0.1:8081/readyz")).status(),
    )
    .toBe(200);
  await page.evaluate((k) => {
    (document.querySelector("input[name=key]") as HTMLInputElement).value = k;
  }, process.env.E2E_ROOT_KEY!);
  await page.getByRole("button", { name: "Kết nối", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Ngắt kết nối" }),
  ).toBeVisible();
  await expect(page.locator("header")).toContainText("Browser tenant");
});
