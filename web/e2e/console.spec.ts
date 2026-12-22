import { test, expect, type Page } from "@playwright/test";
import { resolve } from "node:path";
const managementOrigin =
  process.env.HGW_MANAGEMENT_ORIGIN ?? "http://127.0.0.1:8081";
const publicOrigin = process.env.HGW_PUBLIC_ORIGIN ?? "http://127.0.0.1:8080";
const operatorPolicyID = process.env.HGW_OPERATOR_POLICY_ID ?? "browser-local";
test.afterEach(async ({ page }) => {
  // Remove credential-bearing DOM before Playwright's automatic error context.
  await page
    .evaluate(() => {
      document
        .querySelectorAll("output.secret,input[type=password]")
        .forEach((el) => el.remove());
    })
    .catch(() => {});
});
async function connect(page: Page, key = process.env.E2E_ROOT_KEY!) {
  // Secret arguments are never placed in locator actions, screenshots or traces.
  await page.evaluate((k) => {
    (document.querySelector("input[name=key]") as HTMLInputElement).value = k;
  }, key);
  await page.getByRole("button", { name: "Kết nối", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Ngắt kết nối" }),
  ).toBeVisible();
}
async function create(page: Page, resource: string, fill: () => Promise<void>) {
  await page.getByRole("link", { name: "Catalog", exact: true }).click();
  const names: Record<string, string> = {
    providers: "Provider",
    "provider-credentials": "Credential reference",
    models: "Model",
    "model-versions": "Model version",
    endpoints: "Endpoint",
    "model-pricing": "Pricing",
  };
  await page
    .getByRole("button", { name: names[resource], exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Tạo " + names[resource], exact: true }),
  ).toBeVisible();
  await fill();
  const form = page
    .locator("section")
    .filter({ has: page.getByRole("heading", { name: /^Tạo / }) })
    .locator("form");
  expect(
    await form.evaluate((f) =>
      Array.from((f as HTMLFormElement).elements)
        .filter((el) => el instanceof HTMLInputElement && !el.validity.valid)
        .map((el) => (el as HTMLInputElement).name),
    ),
  ).toEqual([]);
  const response = page.waitForResponse(
    (r) =>
      r.request().method() === "POST" &&
      r.url().includes("/gateway-admin/" + resource),
    { timeout: 15000 },
  );
  await form.getByRole("button", { name: "Lưu", exact: true }).click();
  const r = await response;
  expect(r.status()).toBe(201);
  const body = await r.json();
  await expect(
    form.getByRole("button", { name: "Lưu", exact: true }),
  ).toBeEnabled();
  await expect(page.getByRole("alert")).toHaveCount(0);
  console.log("Persisted catalog resource: " + resource);
  return body;
}
test("real PostgreSQL: identity → catalog → publication → reload/readback → revoke", async ({
  page,
  request,
}) => {
  await page.goto("/");
  await connect(page);
  await page.getByRole("link", { name: "Project", exact: true }).click();
  await page.getByLabel("Tên project").fill("Browser project");
  const projectResponse = page.waitForResponse(
    (r) =>
      r.request().method() === "POST" &&
      r.url().endsWith("/gateway-admin/projects"),
  );
  await page.getByRole("button", { name: "Lưu", exact: true }).click();
  const project = await (await projectResponse).json();
  await expect(
    page.getByText("Browser project", { exact: true }),
  ).toBeVisible();
  await page.getByRole("link", { name: "API key", exact: true }).click();
  await page.getByLabel("Project", { exact: true }).selectOption(project.id);
  await page.getByRole("button", { name: "Lưu", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog).toBeVisible();
  let childSecret = await dialog.locator("output").textContent();
  expect(Boolean(childSecret)).toBe(true);
  let childKeyID = await page
    .locator("tbody tr")
    .filter({ hasText: project.id })
    .locator("code")
    .textContent();
  await page.keyboard.press("Tab");
  await expect(page.getByRole("dialog")).toBeVisible();
  expect(await dialog.evaluate((d) => d.contains(document.activeElement))).toBe(
    true,
  );
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  expect(await page.locator("output").count()).toBe(0);
  const originalSecret = childSecret;
  await page
    .locator("tbody tr")
    .filter({ hasText: childKeyID! })
    .getByRole("button", { name: "Rotate" })
    .click();
  await page.getByRole("button", { name: "Xác nhận", exact: true }).click();
  await expect(dialog).toBeVisible();
  childSecret = await dialog.locator("output").textContent();
  await page.getByRole("button", { name: "Đóng", exact: true }).click();
  const originalRejected = await request.get(publicOrigin + "/v1/models", {
    headers: { Authorization: "Bearer " + originalSecret },
  });
  expect(originalRejected.status()).toBe(401);
  childKeyID = await page
    .locator("tbody tr")
    .filter({ hasText: project.id })
    .filter({ hasNotText: "Đã thu hồi" })
    .locator("code")
    .textContent();
  const provider = await create(page, "providers", async () => {
    await page.getByLabel("Tên", { exact: true }).fill("Browser provider");
  });
  const tenant = await (
    await request.get(managementOrigin + "/admin/v1/tenant", {
      headers: { Authorization: "Bearer " + process.env.E2E_ROOT_KEY },
    })
  ).json();
  const credential = await create(page, "provider-credentials", async () => {
    await page.getByLabel("Provider ID", { exact: true }).fill(provider.id);
    await page
      .getByLabel("Credential reference", { exact: true })
      .fill(`secret://${tenant.id}/${provider.id}/version1`);
  });
  expect(Object.hasOwn(credential, "reference")).toBe(false);
  await expect(
    page.getByLabel("Credential reference", { exact: true }),
  ).toHaveValue("");
  const model = await create(page, "models", async () => {
    await page.getByLabel("Tên", { exact: true }).fill("Browser model");
    await page.getByLabel("Provider ID", { exact: true }).fill(provider.id);
  });
  const version = await create(page, "model-versions", async () => {
    const section = page.locator("section").filter({
      has: page.getByRole("heading", { name: "Tạo Model version" }),
    });
    await section.getByLabel("Model ID", { exact: true }).fill(model.id);
    await section.getByLabel("Version", { exact: true }).fill("v1");
    await section.getByLabel("Upstream model").fill("browser-model");
  });
  const endpoint = await create(page, "endpoints", async () => {
    await page.getByLabel("Model version ID", { exact: true }).fill(version.id);
    await page
      .getByLabel("Base URL theo allowlist")
      .fill("http://127.0.0.1:8000/v1");
    await page.getByLabel("Operator policy ID").fill(operatorPolicyID);
    await page.getByLabel("Capacity domain").fill("browser");
  });
  // Advance the persisted revision behind the browser, then use the stale UI.
  expect(
    (
      await request.patch(
        `${managementOrigin}/admin/v1/endpoints/${endpoint.id}/state`,
        {
          headers: { Authorization: "Bearer " + process.env.E2E_ROOT_KEY },
          data: { revision: endpoint.revision, active: true },
        },
      )
    ).status(),
  ).toBe(200);
  const endpointRow = page.locator("tbody tr").filter({ hasText: endpoint.id });
  await endpointRow.getByRole("button", { name: "Tắt", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("Revision đã thay đổi");
  await expect(endpointRow).toContainText("Revision 2");
  await expect(endpointRow).toContainText("Hoạt động");
  await page
    .getByLabel("Base URL theo allowlist")
    .fill("http://169.254.169.254/latest/meta-data");
  const denied = page.waitForResponse(
    (r) =>
      r.request().method() === "POST" &&
      r.url().endsWith("/gateway-admin/endpoints"),
  );
  await page
    .locator("section")
    .filter({
      has: page.getByRole("heading", { name: "Tạo Endpoint", exact: true }),
    })
    .getByRole("button", { name: "Lưu", exact: true })
    .click();
  expect((await denied).status()).toBe(403);
  await expect(page.getByRole("alert")).toContainText("endpoint_denied");
  const price = await create(page, "model-pricing", async () => {
    await page.getByLabel("Model version ID", { exact: true }).fill(version.id);
    await page
      .getByLabel("input micros (số nguyên chính xác)", { exact: true })
      .fill("9007199254740993");
  });
  // Response JSON numbers above JS safe range are checked via raw HTTP below.
  const rawPricing = await request.get(
    managementOrigin + "/admin/v1/model-pricing/" + price.id,
    { headers: { Authorization: "Bearer " + process.env.E2E_ROOT_KEY } },
  );
  expect((await rawPricing.text()).includes("9007199254740993")).toBe(true);
  await page.getByRole("link", { name: "Policy", exact: true }).click();
  await page.getByLabel("Tên policy").fill("Browser policy");
  const policyResponse = page.waitForResponse(
    (r) =>
      r.request().method() === "POST" &&
      r.url().endsWith("/gateway-admin/policies"),
  );
  await page
    .locator("section")
    .filter({
      has: page.getByRole("heading", { name: "Tạo policy", exact: true }),
    })
    .getByRole("button", { name: "Lưu", exact: true })
    .click();
  const policy = await (await policyResponse).json();
  await page.getByLabel("Endpoint", { exact: true }).selectOption(endpoint.id);
  await page.getByLabel("Pricing", { exact: true }).selectOption(price.id);
  await page
    .getByLabel("Endpoint", { exact: true })
    .locator("..")
    .locator("..")
    .getByRole("button", { name: "Lưu", exact: true })
    .click();
  await page
    .getByLabel("Alias (cách nhau bằng dấu phẩy)")
    .fill("browser-alias");
  await page
    .getByLabel("Alias (cách nhau bằng dấu phẩy)")
    .locator("..")
    .locator("..")
    .getByRole("button", { name: "Lưu", exact: true })
    .click();
  await page
    .getByRole("button", { name: "Tạo immutable version", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "Publish version đang xem" }),
  ).toBeVisible();
  const savedURL = page.url();
  await page.getByRole("button", { name: "Publish version đang xem" }).click();
  await expect(
    page.getByRole("button", { name: "Revoke publication" }),
  ).toBeEnabled();
  await page.getByRole("link", { name: "Tổng quan", exact: true }).click();
  await expect(
    page.getByRole("cell", { name: "browser-alias", exact: true }),
  ).toBeVisible();
  await page.getByRole("link", { name: "Audit", exact: true }).click();
  await expect(
    page.getByRole("cell", { name: "policy.publish", exact: true }),
  ).toBeVisible();
  await page.goto(savedURL);
  await page.reload();
  await expect(page.getByLabel("API key")).toBeVisible();
  await connect(page);
  await expect(
    page.getByRole("heading", { name: "Browser policy" }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Publish version đang xem" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Revoke publication" }).click();
  await expect(
    page.getByRole("button", { name: "Revoke publication" }),
  ).toBeDisabled();
  await page.getByRole("link", { name: "Tổng quan", exact: true }).click();
  await expect(
    page.getByText("Chưa có dữ liệu.", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("cell", { name: "browser-alias", exact: true }),
  ).toHaveCount(0);
  await page.goto("/catalog?resource=endpoints&history_id=" + endpoint.id);
  await connect(page);
  await expect(
    page.getByRole("heading", { name: "Đọc dữ liệu lịch sử theo ID" }),
  ).toBeVisible();
  await expect(
    page.locator("pre").filter({ hasText: endpoint.id }),
  ).toBeVisible();
  await page.getByRole("link", { name: "API key", exact: true }).click();
  const keyRow = page.locator("tbody tr").filter({ hasText: childKeyID! });
  await keyRow.getByRole("button", { name: "Revoke" }).click();
  await page.getByRole("button", { name: "Xác nhận", exact: true }).click();
  await expect(keyRow).toContainText("Đã thu hồi");
  const rejected = await request.get(publicOrigin + "/v1/models", {
    headers: { Authorization: "Bearer " + childSecret },
  });
  expect(rejected.status()).toBe(401);
  expect(
    (
      await request.get(publicOrigin + "/admin/v1/tenant", {
        headers: { Authorization: "Bearer " + process.env.E2E_ROOT_KEY },
      })
    ).status(),
  ).toBe(404);
  expect(
    (
      await request.post(publicOrigin + "/v1/chat/completions", {
        headers: { Authorization: "Bearer " + process.env.E2E_ROOT_KEY },
        data: {
          model: "browser-alias",
          messages: [{ role: "user", content: "local gate check" }],
        },
      })
    ).status(),
  ).toBe(503);
  for (const width of [390, 768, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    ).toBe(true);
    if (process.env.HGW_EVIDENCE_DIR)
      await page.screenshot({
        path: resolve(process.env.HGW_EVIDENCE_DIR, `console-${width}.png`),
        fullPage: true,
      });
  }
  await page.getByRole("button", { name: "Ngắt kết nối" }).click();
  await connect(page, process.env.E2E_OTHER_KEY!);
  await page.getByRole("link", { name: "Project", exact: true }).click();
  await expect(
    page.getByText("Chưa có dữ liệu.", { exact: true }),
  ).toBeVisible();
  await expect(page.getByText("Browser project", { exact: true })).toHaveCount(
    0,
  );
  expect(
    await page.evaluate(() => localStorage.length + sessionStorage.length),
  ).toBe(0);
  console.log(
    "Verified real identity/catalog/policy, exact money, durable reload, aliases/audit, revoke, tenant isolation and responsive widths; policy ID " +
      policy.id,
  );
});
