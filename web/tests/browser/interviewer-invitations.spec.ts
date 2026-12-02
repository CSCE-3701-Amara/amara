import { expect, test } from "@playwright/test";
import { productFixtures } from "./support/product-fixtures";

test("a company creates and copies an invitation code used for interviewer signup", async ({ page, context }, testInfo) => {
  await productFixtures(page);
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  const code = `AMARA-${"A".repeat(32)}`;
  let generated = 0;
  await page.route("**/v1/companies/me/interviewer-code", (route) => {
    expect(route.request().method()).toBe("POST");
    generated++;
    return route.fulfill({ status: 201, json: { code } });
  });
  await page.route("**/v1/auth/registrations", (route) => {
    expect(route.request().postDataJSON()).toEqual({
      accountType: "interviewer", email: "new-interviewer@example.test",
      password: "safe-interviewer-password", firstName: "Mona", lastName: "Ali", companySecret: code,
    });
    return route.fulfill({ status: 201, json: {
      id: "new-interviewer", accountType: "interviewer", email: "new-interviewer@example.test",
      status: "pending_verification", createdAt: "2026-12-02T00:00:00Z",
    } });
  });
  await page.goto("/employer/interviewers");
  await page.getByRole("button", { name: "Create invitation code", exact: true }).click();
  const field = page.getByLabel("Company invitation code", { exact: true });
  await expect(field).toHaveValue(code);
  await expect(field).toHaveAttribute("readonly", "");
  await page.getByRole("button", { name: "Copy invitation code", exact: true }).click();
  await expect(page.getByRole("status")).toHaveText("Invitation code copied.");
  await page.screenshot({ path: testInfo.outputPath("interviewer-invitation.png"), fullPage: true });
  expect(generated).toBe(1);
  await page.getByRole("link", { name: "Interviewer sign-up", exact: true }).click();
  await expect(page).toHaveURL(/\/register\?account=interviewer$/);
  await expect(page.getByRole("heading", { name: "Create an interviewer account" })).toBeVisible();
  await page.getByLabel("Email", { exact: true }).fill("new-interviewer@example.test");
  await page.getByLabel("Password", { exact: true }).fill("safe-interviewer-password");
  await page.getByLabel("First name", { exact: true }).fill("Mona");
  await page.getByLabel("Last name", { exact: true }).fill("Ali");
  await page.getByRole("textbox", { name: "Company invitation code", exact: true }).fill(code);
  await page.getByRole("button", { name: "Create account", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Verification pending", exact: true })).toBeVisible();
});

test("invitation creation errors keep the displayed code and allow retry", async ({ page }) => {
  await productFixtures(page);
  let calls = 0;
  await page.route("**/v1/companies/me/interviewer-code", (route) => {
    calls++;
    if (calls === 2) return route.fulfill({ status: 503, json: { detail: "Could not create a code. Try again." } });
    return route.fulfill({ status: 201, json: { code: calls === 1 ? "first-code" : "replacement-code" } });
  });
  await page.goto("/employer/interviewers");
  const invitation = page.getByRole("region", { name: "Invite interviewers" });
  const button = page.getByRole("button", { name: "Create invitation code", exact: true });
  await button.click();
  await expect(page.getByLabel("Company invitation code", { exact: true })).toHaveValue("first-code");
  await button.click();
  await expect(invitation.getByRole("alert")).toContainText("Could not create a code.");
  await expect(page.getByLabel("Company invitation code", { exact: true })).toHaveValue("first-code");
  await button.click();
  await expect(page.getByLabel("Company invitation code", { exact: true })).toHaveValue("replacement-code");
  await expect(invitation.getByRole("alert")).toHaveCount(0);
});
