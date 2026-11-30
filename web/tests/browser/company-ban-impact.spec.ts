import { expect, test } from "@playwright/test";
import { ids, mockAdminSession, productFixtures } from "./support/product-fixtures";

const suspendedApplication = {
  id: ids.application,
  referenceNumber: 1042,
  postingId: ids.job,
  jobTitle: "Frontend Engineer",
  companyName: "Acme Corp",
  createdAt: "2026-11-03T09:00:00Z",
  updatedAt: "2026-11-04T09:00:00Z",
  submittedAt: "2026-11-03T09:00:00Z",
  withdrawnAt: null,
  screenedOut: false,
  screeningCompletedAt: null,
  status: "suspended",
  closed: false,
  identityHidden: false,
};

test("candidate sees that a company ban paused their application and assessment time", async ({
  page,
}) => {
  await productFixtures(page);
  await page.route(
    (url) => {
      const pathname = new URL(url).pathname;
      return (
        pathname === "/v1/candidates/me/applications" ||
        pathname === `/v1/applications/${ids.application}`
      );
    },
    async (route) => {
      const pathname = new URL(route.request().url()).pathname;
      if (pathname === "/v1/candidates/me/applications")
        return route.fulfill({
          json: {
            data: [suspendedApplication],
            pagination: { limit: 20, offset: 0, total: 1 },
          },
        });
      return route.fulfill({ json: suspendedApplication });
    },
  );
  await page.goto("/candidate/applications");
  await expect(page.getByText("suspended", { exact: true })).toBeVisible();
  await expect(
    page.getByText("A company ban paused this application. Your assessment time is preserved."),
  ).toBeVisible();
  await page.getByRole("link", { name: "View status" }).click();
  await expect(
    page.getByRole("status").filter({ hasText: "A company ban paused this application" }),
  ).toBeVisible();
  await expect(page.getByRole("heading", { name: "Application paused" })).toBeVisible();
});

test("company account detail explains ban and reinstatement effects", async ({ page }) => {
  await productFixtures(page);
  const bannedCompany = {
    id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
    accountType: "company",
    name: "Acme Corp",
    email: "company@example.com",
    accountStatus: "active",
    approved: true,
    banned: true,
    banReason: "Confirmed fraudulent registration",
    companyBanAvailable: true,
  };
  let actionBody: Record<string, string> | undefined;
  await page.route(
    (url) => new URL(url).pathname.startsWith("/v1/admin/accounts"),
    async (route) => {
      const request = route.request();
      const url = new URL(request.url());
      if (request.method() === "GET" && url.pathname === "/v1/admin/accounts")
        return route.fulfill({
          json: {
            data: url.searchParams.get("accountType") === "company" ? [bannedCompany] : [],
            pagination: { limit: 20, offset: 0, total: 1 },
          },
        });
      if (request.method() === "GET" && url.pathname.endsWith(`/${bannedCompany.id}`))
        return route.fulfill({ json: bannedCompany });
      if (request.method() === "POST" && url.pathname.endsWith("/actions")) {
        actionBody = request.postDataJSON();
        return route.fulfill({ json: { ...bannedCompany, banned: false, banReason: null } });
      }
      return route.fulfill({ status: 404, json: { detail: "Not found" } });
    },
  );
  await mockAdminSession(page);
  await page.goto("/admin/accounts");
  await page.getByLabel("Account type").selectOption("company");
  await page.getByRole("button", { name: "Acme Corp" }).click();
  await expect(page.getByText(/pauses their active applications, and pauses assessment clocks/)).toBeVisible();
  await expect(page.getByText("Confirmed fraudulent registration")).toBeVisible();
  await page.getByRole("button", { name: "Reinstate account" }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText("resumes applications with remaining assessment time");
  await dialog.getByLabel("Decision reason").fill("Ban review completed");
  await dialog.getByRole("button", { name: "Reinstate account", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  expect(actionBody).toEqual({ action: "unban", reason: "Ban review completed" });
});

test("employer sees reinstatement effects for an archived posting", async ({ page }) => {
  await productFixtures(page);
  await page.route("**/v1/jobs", async (route) => {
    if (route.request().method() !== "GET") return route.fallback();
    return route.fulfill({
      json: {
        items: [
          {
            id: ids.job,
            company_id: ids.job,
            title: "Frontend Engineer",
            seniority_level: "Senior",
            employment_type: "remote full-time",
            status: "archived",
            created_at: "2026-11-01T09:00:00Z",
            requirements: [],
            amarat: [],
          },
        ],
      },
    });
  });
  await page.goto("/employer/jobs");
  await expect(page.getByText("Archived postings are closed to new applications.")).toBeVisible();
  await expect(
    page.getByText(/reinstating the company restores this posting and resumes its applications and assessment time/),
  ).toBeVisible();
});
