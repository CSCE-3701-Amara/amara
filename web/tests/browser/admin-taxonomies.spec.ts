import { expect, test } from "@playwright/test";
import { mockAdminSession } from "./support/product-fixtures";

test.beforeEach(async ({ page }) => {
  await mockAdminSession(page);
});

test("keeps a conflicting taxonomy change open and refreshes after add, rename and retirement", async ({ page }) => {
  const value = { id: "11111111-1111-4111-8111-111111111111", code: "lead", label: "Lead" };
  let current: typeof value & { retiredAt?: string } | undefined;
  let rejectCreate = true;
  await page.route("**/v1/admin/taxonomies/job-grades", async (route) => {
    if (route.request().method() === "GET") {
      await route.fulfill({ json: { values: current ? [current] : [] } });
      return;
    }
    expect(route.request().postDataJSON()).toEqual({ code: "lead", label: "Lead" });
    if (rejectCreate) {
      rejectCreate = false;
      await route.fulfill({ status: 409, json: { detail: "This code is already in use." } });
      return;
    }
    current = value;
    await route.fulfill({ status: 201, json: current });
  });
  await page.route(`**/v1/admin/taxonomies/job-grades/${value.id}`, async (route) => {
    if (route.request().method() === "PATCH") {
      expect(route.request().postDataJSON()).toEqual({ label: "Team lead" });
      current = { ...value, label: "Team lead" };
      await route.fulfill({ json: current });
      return;
    }
    expect(route.request().method()).toBe("DELETE");
    current = { ...value, label: "Team lead", retiredAt: "2026-11-30T12:00:00Z" };
    await route.fulfill({ status: 204 });
  });

  await page.goto("/admin/taxonomies");
  await page.getByLabel("Code", { exact: true }).fill("lead");
  await page.getByLabel("Label", { exact: true }).fill("Lead");
  await page.getByRole("button", { name: "Add value", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "Confirm", exact: true }).click();
  await expect(dialog.getByRole("alert")).toContainText("This code is already in use.");
  await dialog.getByRole("button", { name: "Confirm", exact: true }).click();
  await expect(page.getByRole("cell", { name: "Lead", exact: true }).first()).toBeVisible();
  await page.getByRole("button", { name: "Rename Lead" }).click();
  await page.getByLabel("Label", { exact: true }).fill("Team lead");
  await page.getByRole("button", { name: "Save label" }).click();
  await dialog.getByRole("button", { name: "Confirm", exact: true }).click();
  await page.getByRole("button", { name: "Retire Team lead" }).click();
  await dialog.getByRole("button", { name: "Retire value" }).click();
  await expect(page.getByRole("row", { name: /Team lead/ })).toContainText("Retired");
});

test("posting creation waits for taxonomy choices and can retry a failed lookup", async ({ page }) => {
  let fail = true;
  await page.route("**/v1/job-posting-taxonomies/job-grades", async (route) => {
    if (fail) {
      await route.fulfill({ status: 500, json: { detail: "Grades could not be loaded." } });
      return;
    }
    await route.fulfill({ json: { values: [{ id: "grade", code: "lead", label: "Team lead" }] } });
  });
  await page.route("**/v1/job-posting-taxonomies/job-types", (route) =>
    route.fulfill({ json: { values: [{ id: "type", code: "hybrid", label: "Hybrid" }] } }),
  );
  await page.goto("/employer/jobs/new");
  await expect(page.getByText("Grades could not be loaded.", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Create draft" })).toBeDisabled();
  fail = false;
  await page.getByRole("button", { name: "Try again" }).click();
  await page.getByLabel("Seniority level").selectOption({ label: "Team lead" });
  await page.getByLabel("Employment type").selectOption({ label: "Part-time" });
  await expect(page.getByRole("button", { name: "Create draft" })).toBeEnabled();
});
