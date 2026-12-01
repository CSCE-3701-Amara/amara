import { expect, test } from "@playwright/test";
import { mockAdminSession } from "./support/product-fixtures";

const reportFixture = {
  countsByStatus: { draft: 4, published: 2, archived: 0, paused: 3 },
  applicationCountsByStatus: { admitted: 3, screened_out: 1 },
  companyRegistrationCountsByStatus: { pending_review: 2, approved: 1, rejected: 0 },
  accountCounts: { companies: 2, candidates: 5, interviewers: 3 },
};

test.beforeEach(async ({ page }) => {
  await mockAdminSession(page);
});

test("administrator sees platform metrics including required zero statuses", async ({ page }) => {
  await page.route("**/v1/admin/reports/job-postings", (route) =>
    route.fulfill({ json: reportFixture }),
  );
  await page.goto("/admin/reports");

  await expect(page.getByRole("heading", { name: "Admin report" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Postings by status" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Applications by status" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Company registrations by status" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Accounts" })).toBeVisible();
  await expect(page.getByText("Draft", { exact: true })).toBeVisible();
  await expect(page.getByText("4", { exact: true })).toBeVisible();
  const postings = page.getByRole("region", { name: "Postings by status" });
  await expect(postings.getByText("Archived", { exact: true })).toBeVisible();
  await expect(postings.getByText("Paused")).toBeVisible();
  await expect(postings.getByText("3", { exact: true })).toBeVisible();
});

test("administrator can retry a failed posting report", async ({ page }) => {
  let recovered = false;
  let attempts = 0;
  await page.route("**/v1/admin/reports/job-postings", (route) => {
    attempts += 1;
    return !recovered
      ? route.fulfill({ status: 503, json: { detail: "Report service is temporarily unavailable." } })
      : route.fulfill({
          json: {
            countsByStatus: { draft: 0, published: 0, archived: 0 },
            applicationCountsByStatus: { admitted: 0, screened_out: 0 },
            companyRegistrationCountsByStatus: { pending_review: 0, approved: 0, rejected: 0 },
            accountCounts: { companies: 0, candidates: 0, interviewers: 0 },
          },
        });
  });
  await page.goto("/admin/reports");

  await expect(page.getByText("Report service is temporarily unavailable.")).toBeVisible();
  const failedAttempts = attempts;
  recovered = true;
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByRole("heading", { name: "Admin report" })).toBeVisible();
  expect(attempts).toBeGreaterThan(failedAttempts);
});
