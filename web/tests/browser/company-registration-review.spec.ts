import { expect, test } from "@playwright/test";
import { mockAdminSession, productFixtures, ids } from "./support/product-fixtures";

const request = {
  id: ids.job,
  companyName: "Acme Retail",
  registrationNumber: "1042",
  requesterName: "Nadia Khoury",
  email: "owner@acme.example",
  status: "pending_review",
  createdAt: "2026-11-01T09:00:00Z",
};

test("administrator reviews request details and can retry a failed approval", async ({ page }) => {
  await productFixtures(page);
  await mockAdminSession(page);
  let approvals = 0;
  await page.route(`**/v1/admin/company-registration-requests/${ids.job}`, (route) =>
    route.fulfill({ json: request }),
  );
  await page.route(`**/v1/admin/company-registration-requests/${ids.job}/review`, async (route) => {
    expect(route.request().postDataJSON()).toMatchObject({
      decision: "approve",
      reason: "Registry verified",
    });
    approvals += 1;
    if (approvals === 1)
      return route.fulfill({ status: 503, json: { detail: "Review service unavailable" } });
    return route.fulfill({ json: { ...request, status: "approved", reviewReason: "Registry verified" } });
  });

  await page.goto("/admin/dashboard");
  await page.getByRole("button", { name: ids.job }).click();
  await expect(page.getByText("owner@acme.example")).toBeVisible();
  await expect(page.getByText("1042", { exact: true })).toBeVisible();
  await expect(page.getByText("Nadia Khoury", { exact: true })).toBeVisible();
  await expect(page.getByText("Submitted", { exact: true })).toBeVisible();
  await page.getByLabel("Registry or reliable source").fill("Official registry");
  await page.getByLabel("Source URL or registry reference").fill("registry-1042");
  await page.getByLabel("Requester identity verification method").fill("Callback to published number");
  await page.getByLabel("I verified the requester’s identity").check();
  await page.getByRole("button", { name: "Approve request" }).click();
  const dialog = page.getByRole("dialog");
  const reasonField = dialog.getByLabel("Decision reason");
  await expect(reasonField).toHaveAttribute("maxlength", "2000");
  await reasonField.fill("Registry verified");
  await dialog.getByRole("button", { name: "Approve", exact: true }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Review service unavailable");
  await dialog.getByRole("button", { name: "Approve", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await expect(page.locator('[aria-live="polite"]')).toContainText("approval email has been queued");
  expect(approvals).toBe(2);
});

test("a missing registration request returns the administrator to the queue", async ({ page }) => {
  await productFixtures(page);
  await mockAdminSession(page);
  await page.route(`**/v1/admin/company-registration-requests/${ids.job}`, (route) =>
    route.fulfill({ status: 404, json: { detail: "Registration request not found" } }),
  );
  await page.goto("/admin/dashboard");
  await page.getByRole("button", { name: ids.job }).click();
  await expect(page.getByText("This registration request was not found.")).toBeVisible();
  await page.getByRole("button", { name: "Return to queue" }).click();
  await expect(page.getByText("Select a record to review its details.")).toBeVisible();
});

test("administrator can request more information while keeping the request pending", async ({ page }) => {
  await productFixtures(page);
  await mockAdminSession(page);
  await page.route(`**/v1/admin/company-registration-requests/${ids.job}`, (route) =>
    route.fulfill({ json: request }),
  );
  await page.route(`**/v1/admin/company-registration-requests/${ids.job}/review`, async (route) => {
    expect(route.request().postDataJSON()).toMatchObject({
      decision: "request_more_info",
      reason: "Please attach your registration certificate",
    });
    return route.fulfill({ json: { ...request, reviewReason: "Please attach your registration certificate" } });
  });

  await page.goto("/admin/dashboard");
  await page.getByRole("button", { name: ids.job }).click();
  await page.getByRole("button", { name: "Request more information request" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Decision reason").fill("Please attach your registration certificate");
  await dialog.getByRole("button", { name: "Request more information", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await expect(page.locator('[aria-live="polite"]')).toContainText("request remains pending");
});
