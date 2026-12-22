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
    page.getByText("Chưa có dữ liệu.", { exact: true }),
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
    page.getByText("Chưa có dữ liệu.", { exact: true }),
  ).toBeVisible();
  await page.getByLabel("Tên project").fill("Uncertain");
  await page.getByRole("button", { name: "Lưu", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("Chưa xác định kết quả");
  await expect(page.getByRole("alert")).toContainText("operation-fixture");
  expect(writes).toBe(1);
});
