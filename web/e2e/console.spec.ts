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
async function captureLayout(page: Page, name: string) {
  await page.waitForLoadState("networkidle");
  await expect(page.locator("output.secret")).toHaveCount(0);
  const original = page.viewportSize() ?? { width: 1280, height: 900 };
  for (const width of [390, 768, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    ).toBe(true);
    if (process.env.HGW_EVIDENCE_DIR)
      await page.screenshot({
        path: resolve(process.env.HGW_EVIDENCE_DIR, `${name}-${width}.png`),
        fullPage: true,
      });
  }
  await page.setViewportSize(original);
}
async function create(page: Page, resource: string, fill: () => Promise<void>) {
  await page.getByRole("link", { name: "Catalog", exact: true }).click();
  const names: Record<string, string> = {
    providers: "Provider",
    "provider-credentials": "Tham chiếu xác thực",
    models: "Mô hình",
    "model-versions": "Phiên bản mô hình",
    endpoints: "Endpoint",
    "model-pricing": "Bảng giá",
  };
  await page
    .getByRole("button", { name: names[resource], exact: true })
    .click();
  await expect(
    page.getByRole("heading", {
      name: "Tạo " + names[resource].toLowerCase(),
      exact: true,
    }),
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
  await form
    .getByRole("button", {
      name: "Tạo " + names[resource].toLowerCase(),
      exact: true,
    })
    .click();
  const r = await response;
  expect(r.status()).toBe(201);
  const body = await r.json();
  await expect(
    form.getByRole("button", {
      name: "Tạo " + names[resource].toLowerCase(),
      exact: true,
    }),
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
  await page.getByRole("button", { name: "Tạo project", exact: true }).click();
  const project = await (await projectResponse).json();
  await expect(
    page.getByText("Browser project", { exact: true }),
  ).toBeVisible();
  await page.getByRole("link", { name: "API key", exact: true }).click();
  await page.getByLabel("Project", { exact: true }).selectOption(project.id);
  await page.locator('input[name=scopes][value="catalog:read"]').check();
  await page.getByLabel("Ngày hết hạn", { exact: true }).fill("2030-01-02");
  await page.getByLabel("Giờ hết hạn", { exact: true }).fill("03:30");
  await page.getByLabel("Múi giờ (độ lệch UTC)").selectOption("420");
  const issuance = page.waitForRequest(
    (r) => r.method() === "POST" && r.url().endsWith("/gateway-admin/api-keys"),
  );
  await page.getByRole("button", { name: "Cấp API key", exact: true }).click();
  const issuedPayload = (await issuance).postDataJSON();
  expect(issuedPayload.scopes).toEqual(["inference:invoke", "catalog:read"]);
  expect(issuedPayload.expires_at).toBe("2030-01-01T20:30:00.000Z");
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
    .getByRole("button", { name: "Thay API key" })
    .click();
  await expect(dialog).toContainText(childKeyID!);
  await dialog
    .getByRole("button", { name: "Thay API key", exact: true })
    .click();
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
    await page
      .getByLabel("Provider", { exact: true })
      .selectOption(provider.id);
    await page
      .getByLabel("Đường dẫn tham chiếu", { exact: true })
      .fill(`secret://${tenant.id}/${provider.id}/version1`);
  });
  expect(Object.hasOwn(credential, "reference")).toBe(false);
  await expect(
    page.getByLabel("Đường dẫn tham chiếu", { exact: true }),
  ).toHaveValue("");
  const model = await create(page, "models", async () => {
    await page.getByLabel("Tên", { exact: true }).fill("Browser model");
    await page
      .getByLabel("Project (tùy chọn)", { exact: true })
      .selectOption(project.id);
    await page
      .getByLabel("Provider", { exact: true })
      .selectOption(provider.id);
  });
  const version = await create(page, "model-versions", async () => {
    const section = page.locator("section").filter({
      has: page.getByRole("heading", { name: "Tạo phiên bản mô hình" }),
    });
    await section.getByLabel("Mô hình", { exact: true }).selectOption(model.id);
    await section.getByLabel("Tên phiên bản", { exact: true }).fill("v1");
    await section.getByLabel("Tên mô hình tại provider").fill("browser-model");
  });
  const endpoint = await create(page, "endpoints", async () => {
    await page
      .getByLabel("Mô hình (tùy chọn)", { exact: true })
      .selectOption(model.id);
    await page
      .getByLabel("Phiên bản mô hình", { exact: true })
      .selectOption(version.id);
    await page.getByLabel("URL gốc được phép").fill("http://127.0.0.1:8000/v1");
    await page
      .getByLabel("ID quy tắc cho phép endpoint")
      .fill(operatorPolicyID);
    await page.getByLabel("Nhóm dùng chung công suất").fill("browser");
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
  await expect(page.getByRole("alert")).toContainText("catalog_conflict");
  await expect(endpointRow).toContainText("Revision 2");
  await expect(endpointRow).toContainText("Hoạt động");
  await page
    .getByLabel("URL gốc được phép")
    .fill("http://169.254.169.254/latest/meta-data");
  const denied = page.waitForResponse(
    (r) =>
      r.request().method() === "POST" &&
      r.url().endsWith("/gateway-admin/endpoints"),
  );
  await page
    .locator("section")
    .filter({
      has: page.getByRole("heading", { name: "Tạo endpoint", exact: true }),
    })
    .getByRole("button", { name: "Tạo endpoint", exact: true })
    .click();
  expect((await denied).status()).toBe(403);
  await expect(page.getByRole("alert")).toContainText("endpoint_denied");
  const price = await create(page, "model-pricing", async () => {
    await page
      .getByLabel("Mô hình (tùy chọn)", { exact: true })
      .selectOption(model.id);
    await page
      .getByLabel("Phiên bản mô hình", { exact: true })
      .selectOption(version.id);
    await page
      .getByLabel("Đầu vào (micro)", { exact: true })
      .fill("9007199254740993");
  });
  // Response JSON numbers above JS safe range are checked via raw HTTP below.
  const rawPricing = await request.get(
    managementOrigin + "/admin/v1/model-pricing/" + price.id,
    { headers: { Authorization: "Bearer " + process.env.E2E_ROOT_KEY } },
  );
  expect((await rawPricing.text()).includes("9007199254740993")).toBe(true);
  await page.getByRole("link", { name: "Project", exact: true }).click();
  await page
    .getByRole("link", { name: "Browser project", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Browser project", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByText("API hiện chưa hỗ trợ liệt kê policy theo project.", {
      exact: false,
    }),
  ).toBeVisible();
  const projectKeys = page.locator("section").filter({
    has: page.getByRole("heading", {
      name: "API key của project",
      exact: true,
    }),
  });
  await expect(projectKeys).toContainText(childKeyID!);
  await page
    .getByRole("link", { name: "Quản lý API key của project", exact: true })
    .click();
  await expect(page.getByLabel("Project", { exact: true })).toHaveValue(
    project.id,
  );
  await page.getByRole("link", { name: "Project", exact: true }).click();
  await page
    .getByRole("link", { name: "Browser project", exact: true })
    .click();
  await page.getByRole("link", { name: "Browser model", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Browser model", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "v1", exact: true }).click();
  await page.getByRole("button", { name: "Xem endpoint", exact: true }).click();
  await expect(
    page.getByText("Browser model · v1 · local", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByText("Bảng giá 1 · USD · Hoạt động", { exact: true }),
  ).toBeVisible();
  await captureLayout(page, "model-workspace");
  await page.reload();
  await connect(page);
  await expect(
    page.getByRole("heading", { name: "Phiên bản đang xem · v1", exact: true }),
  ).toBeVisible();
  await page
    .getByRole("link", { name: "Project của mô hình", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Browser project", exact: true }),
  ).toBeVisible();
  await captureLayout(page, "project-details");
  await page.getByRole("link", { name: "Policy", exact: true }).click();
  await page.getByLabel("Tên policy").fill("Browser policy");
  await page
    .getByLabel("Project (tùy chọn)", { exact: true })
    .selectOption(project.id);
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
    .getByRole("button", { name: "Tạo policy", exact: true })
    .click();
  const policy = await (await policyResponse).json();
  await expect(
    page.getByRole("button", { name: "Tiếp tục soạn cấu hình", exact: true }),
  ).toBeDisabled();
  await expect(page.getByLabel("Bảng giá", { exact: true })).toBeDisabled();
  await page.getByLabel("Endpoint", { exact: true }).selectOption(endpoint.id);
  await page.getByLabel("Bảng giá", { exact: true }).selectOption(price.id);
  await page
    .getByLabel("Endpoint", { exact: true })
    .locator("..")
    .locator("..")
    .getByRole("button", { name: "Thêm endpoint", exact: true })
    .click();
  await page
    .getByRole("button", { name: "Tiếp tục soạn cấu hình", exact: true })
    .click();
  await page
    .getByLabel("Alias (cách nhau bằng dấu phẩy)")
    .fill("browser-alias");
  await page
    .getByLabel(
      "Cho phép chuyển sang endpoint khác trong danh sách đã chọn khi gặp lỗi",
    )
    .check();
  await page.getByText("Hạn mức chi tiêu (tùy chọn)", { exact: true }).click();
  await page.getByLabel("Mã tiền tệ", { exact: true }).fill("USD");
  await page
    .getByLabel("Hạn mức mỗi yêu cầu (micro)", { exact: true })
    .fill("9007199254740993");
  await page
    .getByLabel("Hạn mức mỗi kỳ (micro)", { exact: true })
    .fill("9007199254740994");
  await page
    .getByLabel("Thời gian mỗi kỳ (giây)", { exact: true })
    .fill("3600");
  await page
    .getByLabel("Alias (cách nhau bằng dấu phẩy)")
    .locator("..")
    .locator("..")
    .getByRole("button", { name: "Xem trước", exact: true })
    .click();
  const createVersion = page.getByRole("button", {
    name: "Tạo phiên bản",
    exact: true,
  });
  await expect(createVersion).toBeEnabled();
  const summary = page.locator(".policy-readable:visible");
  await expect(summary).toContainText("9007199254.740993 USD");
  await expect(summary).toContainText("9007199254740993 micro");
  await expect(summary).toContainText("3600 giây");
  await expect(summary).toContainText("Trò chuyện");
  await expect(summary).toContainText(endpoint.id);
  for (const width of [390, 768, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    ).toBe(true);
    if (process.env.HGW_EVIDENCE_DIR)
      await page.screenshot({
        path: resolve(
          process.env.HGW_EVIDENCE_DIR,
          `policy-preview-${width}.png`,
        ),
        fullPage: true,
      });
  }
  await page.setViewportSize({ width: 1280, height: 900 });
  await page
    .getByRole("button", { name: "Quay lại soạn cấu hình", exact: true })
    .click();
  const aliases = page.getByLabel("Alias (cách nhau bằng dấu phẩy)");
  await expect(aliases).toHaveValue("browser-alias");
  await page
    .getByRole("button", { name: "Quay lại chọn endpoint", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "Bỏ endpoint", exact: true }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Tiếp tục soạn cấu hình", exact: true })
    .click();
  await expect(aliases).toHaveValue("browser-alias");
  await aliases.fill("changed-after-preview");
  await expect(createVersion).toHaveCount(0);
  await aliases.fill("browser-alias");
  await page.getByRole("button", { name: "Xem trước", exact: true }).click();
  await createVersion.click();
  await expect(
    page.getByRole("button", { name: "Xuất bản phiên bản này" }),
  ).toBeVisible();
  await expect(page.locator(".policy-readable:visible")).toContainText(
    "9007199254.740993 USD",
  );
  const savedURL = page.url();
  await page.getByRole("button", { name: "Xuất bản phiên bản này" }).click();
  await expect(
    page.getByRole("button", { name: "Gỡ bản đang xuất bản" }),
  ).toBeEnabled();
  await page.getByRole("link", { name: "Tổng quan", exact: true }).click();
  await expect(
    page.getByRole("cell", { name: "browser-alias", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Tình trạng thiết lập", exact: true }),
  ).toBeVisible();
  await expect(
    page
      .getByText("Đã đọc 1 mục trong trang đầu, 1 mục đang hoạt động.", {
        exact: true,
      })
      .first(),
  ).toBeVisible();
  await captureLayout(page, "overview-setup");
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
    page.getByRole("button", { name: "Xuất bản phiên bản này" }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Xuất bản phiên bản này" }),
  ).toBeDisabled();
  await page.getByRole("button", { name: "Gỡ bản đang xuất bản" }).click();
  await expect(
    page.getByRole("button", { name: "Gỡ bản đang xuất bản" }),
  ).toBeDisabled();
  await page.getByRole("link", { name: "Tổng quan", exact: true }).click();
  await expect(
    page.getByText("Chưa có alias công khai cho API key này.", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("cell", { name: "browser-alias", exact: true }),
  ).toHaveCount(0);
  await page.goto("/catalog?resource=endpoints&history_id=" + endpoint.id);
  await connect(page);
  await expect(
    page.getByRole("heading", { name: "Tra cứu lịch sử" }),
  ).toBeVisible();
  await expect(
    page.getByText("Browser model · v1 · local", { exact: true }).first(),
  ).toBeVisible();
  await expect(
    page.getByText("Bảng giá 1 · USD · Hoạt động", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "Xem phiên bản mô hình", exact: true }),
  ).toBeVisible();
  await page.getByRole("link", { name: "API key", exact: true }).click();
  const keyRow = page.locator("tbody tr").filter({ hasText: childKeyID! });
  await keyRow.getByRole("button", { name: "Thu hồi" }).click();
  await expect(dialog).toContainText(childKeyID!);
  await dialog
    .getByRole("button", { name: "Thu hồi API key", exact: true })
    .click();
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
    page.getByText(
      "Chưa có project. Nhập tên bên dưới để tạo project đầu tiên.",
      { exact: true },
    ),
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
