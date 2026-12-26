import { test, expect } from "@playwright/test";
test("controlled HTTP fixture: pagination follows cursor to an empty final page", async ({
  page,
}) => {
  await page.goto("/");
  await page.evaluate((k) => {
    (document.querySelector("input[name=key]") as HTMLInputElement).value = k;
  }, process.env.E2E_ROOT_KEY!);
  await page.getByRole("button", { name: "Kết nối", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Ngắt kết nối" }),
  ).toBeVisible();
  const cursor = "11111111-1111-4111-8111-111111111111";
  let finalPage = false;
  await page.route("**/gateway-admin/providers?**", (r) => {
    finalPage = new URL(r.request().url()).searchParams.get("after") === cursor;
    return r.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(
        finalPage
          ? { data: [], limit: 100 }
          : {
              data: [
                {
                  id: cursor,
                  name: "Page one",
                  kind: "vllm",
                  active: true,
                  revision: 1,
                  created_at: "2026-12-20T00:00:00Z",
                },
              ],
              limit: 100,
              next_after: cursor,
            },
      ),
    });
  });
  await page
    .getByRole("navigation", { name: "Điều hướng chính" })
    .getByRole("link", { name: "Catalog", exact: true })
    .click();
  await expect(page.getByText("Page one", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Trang tiếp", exact: true }).click();
  await expect(
    page.getByText("Đã hết danh sách. Chọn Về trang đầu để xem lại.", {
      exact: true,
    }),
  ).toBeVisible();
  expect(finalPage).toBe(true);
  await expect(
    page.getByRole("button", { name: "Trang tiếp", exact: true }),
  ).toBeDisabled();
});
test.afterEach(async ({ page }) => {
  await page
    .evaluate(() => {
      document
        .querySelectorAll("output.secret,input[type=password]")
        .forEach((el) => el.remove());
    })
    .catch(() => {});
});
test("controlled HTTP fixture: overview distinguishes forbidden and unavailable catalog from empty data", async ({
  page,
}) => {
  await page.route("**/gateway-admin/providers?**", (r) =>
    r.fulfill({
      status: 403,
      contentType: "application/json",
      body: '{"error":{"code":"forbidden","message":"forbidden"}}',
    }),
  );
  await page.route("**/gateway-admin/endpoints?**", (r) =>
    r.fulfill({
      status: 503,
      contentType: "application/json",
      body: '{"error":{"code":"unavailable","message":"unavailable"}}',
    }),
  );
  await page.goto("/");
  await page.evaluate((k) => {
    (document.querySelector("input[name=key]") as HTMLInputElement).value = k;
  }, process.env.E2E_ROOT_KEY!);
  await page.getByRole("button", { name: "Kết nối", exact: true }).click();
  const section = page
    .locator("section")
    .filter({
      has: page.getByRole("heading", {
        name: "Tình trạng thiết lập",
        exact: true,
      }),
    });
  const provider = section
    .locator("li")
    .filter({ has: page.getByText("Provider", { exact: true }) });
  const endpoint = section
    .locator("li")
    .filter({ has: page.getByText("Endpoint", { exact: true }) });
  await expect(provider.getByRole("alert")).toContainText("forbidden");
  await expect(endpoint.getByRole("alert")).toContainText("unavailable");
  await expect(provider).not.toContainText("Trang đầu chưa có mục");
  await expect(endpoint).not.toContainText("Trang đầu chưa có mục");
  await expect(section).toContainText("Chưa đánh giá được đầy đủ");
});

test("controlled HTTP fixture: project filtering preserves next cursor through a page without matching models", async ({
  page,
}) => {
  const projectID = "11111111-1111-4111-8111-111111111111";
  const cursor = "22222222-2222-4222-8222-222222222222";
  await page.route("**/gateway-admin/projects", (r) =>
    r.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        data: [
          {
            id: projectID,
            tenant_id: "tenant",
            name: "Filtered project",
            active: true,
            created_at: "2026-12-22T00:00:00Z",
          },
        ],
        limit: 100,
      }),
    }),
  );
  const caps = {
    chat: true,
    embeddings: false,
    streaming: false,
    images: false,
    audio: false,
    tools: false,
    structured_output: false,
    sampling: false,
    stop: false,
    embedding_dimensions: false,
    context_tokens: 4096,
    max_output_tokens: 512,
  };
  let followed = false;
  await page.route("**/gateway-admin/models?**", (r) => {
    followed = new URL(r.request().url()).searchParams.get("after") === cursor;
    return r.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        data: [
          {
            id: cursor,
            provider_id: projectID,
            project_id: followed ? projectID : "other-project",
            name: followed ? "Matching model" : "Other project model",
            active: true,
            visible: true,
            revision: 1,
            capabilities: caps,
            created_at: "2026-12-22T00:00:00Z",
          },
        ],
        limit: 100,
        ...(followed ? {} : { next_after: cursor }),
      }),
    });
  });
  await page.goto("/projects?id=" + projectID);
  await page.evaluate((k) => {
    (document.querySelector("input[name=key]") as HTMLInputElement).value = k;
  }, process.env.E2E_ROOT_KEY!);
  await page.getByRole("button", { name: "Kết nối", exact: true }).click();
  const section = page
    .locator("section")
    .filter({
      has: page.getByRole("heading", {
        name: "Mô hình của project",
        exact: true,
      }),
    });
  await expect(section).toContainText(
    "Trang này chưa có mô hình thuộc project",
  );
  await expect(
    section.getByText("Other project model", { exact: true }),
  ).toHaveCount(0);
  await expect(
    section.getByRole("button", { name: "Trang tiếp", exact: true }),
  ).toBeEnabled();
  await section
    .getByRole("button", { name: "Trang tiếp", exact: true })
    .click();
  await expect(
    section.getByRole("link", { name: "Matching model", exact: true }),
  ).toBeVisible();
  expect(followed).toBe(true);
  await expect(
    section.getByRole("button", { name: "Trang tiếp", exact: true }),
  ).toBeDisabled();
});
for (const status of [401, 403, 404, 503])
  test(`controlled HTTP fixture: connection ${status}`, async ({ page }) => {
    await page.route("**/gateway-admin/tenant", (r) =>
      r.fulfill({
        status,
        contentType: "application/json",
        body: JSON.stringify({
          error: { code: "controlled_error", message: "controlled_error" },
        }),
      }),
    );
    await page.goto("/");
    await page.getByLabel("API key").fill("fixture-no-real-secret");
    await page.getByRole("button", { name: "Kết nối", exact: true }).click();
    await expect(page.getByRole("alert")).toBeVisible();
    await expect(page.getByLabel("API key")).toBeFocused();
    await expect(page.getByLabel("API key")).toHaveValue("");
    await expect(page.getByRole("link")).toHaveCount(0);
    await expect(
      page.getByRole("button", { name: "Ngắt kết nối" }),
    ).toHaveCount(0);
  });
test("controlled HTTP fixture: unknown create is never retried; null page is empty", async ({
  page,
}) => {
  await page.goto("/");
  await page.evaluate((k) => {
    (document.querySelector("input[name=key]") as HTMLInputElement).value = k;
  }, process.env.E2E_ROOT_KEY!);
  await page.getByRole("button", { name: "Kết nối", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Ngắt kết nối" }),
  ).toBeVisible();
  let writes = 0;
  await page.route("**/gateway-admin/projects", (r) => {
    if (r.request().method() === "POST") {
      writes++;
      return r.fulfill({
        status: 503,
        contentType: "application/json",
        body: '{"error":{"code":"outcome_unknown","operation_id":"operation-fixture","resource_id":"resource-fixture"}}',
      });
    }
    return r.fulfill({
      status: 200,
      contentType: "application/json",
      body: '{"data":null,"limit":100}',
    });
  });
  await page.getByRole("link", { name: "Project", exact: true }).click();
  await expect(
    page.getByText(
      "Chưa có project. Nhập tên bên dưới để tạo project đầu tiên.",
      { exact: true },
    ),
  ).toBeVisible();
  await page.getByLabel("Tên project").fill("Uncertain");
  await page.getByRole("button", { name: "Tạo project", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("Chưa xác định kết quả");
  await expect(page.getByRole("alert")).toContainText("operation-fixture");
  await expect(page.getByRole("alert")).toContainText("resource-fixture");
  const audit = page.getByRole("alert").getByRole("link");
  await audit.focus();
  await page.keyboard.press("Enter");
  await expect(
    page.getByRole("heading", { name: "Nhật ký Audit" }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Ngắt kết nối" }),
  ).toBeVisible();
  expect(writes).toBe(1);
});
