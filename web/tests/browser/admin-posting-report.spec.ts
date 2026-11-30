import { expect, test } from "@playwright/test";
import { mockAdminSession } from "./support/product-fixtures";

test.beforeEach(async ({ page }) => {
  await mockAdminSession(page);
});

test("administrator sees posting counts including required zero statuses", async ({ page }) => {
  await page.route("**/v1/admin/reports/job-postings", (route) =>
    route.fulfill({ json: { countsByStatus: { draft: 4, published: 2, archived: 0, paused: 3 } } }),
  );
  await page.goto("/admin/reports");

  await expect(page.getByRole("heading", { name: "Job posting report" })).toBeVisible();
  await expect(page.getByText("Draft", { exact: true })).toBeVisible();
  await expect(page.getByText("4", { exact: true })).toBeVisible();
  await expect(page.getByText("Archived", { exact: true })).toBeVisible();
  await expect(page.getByText("Paused")).toBeVisible();
  await expect(page.getByText("3", { exact: true })).toBeVisible();
});

test("administrator can retry a failed posting report", async ({ page }) => {
  let recovered = false;
  let attempts = 0;
  await page.route("**/v1/admin/reports/job-postings", (route) => {
    attempts += 1;
    return !recovered
      ? route.fulfill({ status: 503, json: { detail: "Report service is temporarily unavailable." } })
      : route.fulfill({ json: { countsByStatus: { draft: 0, published: 0, archived: 0 } } });
  });
  await page.goto("/admin/reports");

  await expect(page.getByText("Report service is temporarily unavailable.")).toBeVisible();
  const failedAttempts = attempts;
  recovered = true;
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByRole("heading", { name: "Postings by status" })).toBeVisible();
  expect(attempts).toBeGreaterThan(failedAttempts);
});
