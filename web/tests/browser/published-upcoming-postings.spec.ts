import { expect, test } from "@playwright/test";
import { ids, productFixtures } from "./support/product-fixtures";

test("published upcoming opportunities are visible and become applicable at their opening time", async ({ page }) => {
  await page.clock.install({ time: new Date("2026-12-02T08:00:00Z") });
  await productFixtures(page);
  const job = {
    id: ids.job, company_id: ids.job, company_name: "Hiring company", title: "Upcoming backend role",
    description: "Build reliable services.", status: "published", location: "Cairo",
    salary_visible: false, salary_min: null, salary_max: null, employment_type: "remote full-time",
    application_opening: "2026-12-02T08:01:00Z", application_deadline: "2027-01-01T00:00:00Z",
  };
  await page.route("**/v1/jobs/feed*", (route) => route.fulfill({ json: { items: [job] } }));
  let submissions = 0;
  await page.route(`**/v1/jobs/${ids.job}/apply`, (route) => {
    submissions++;
    return route.fulfill({ status: 201, json: { id: ids.application, reference_number: "UPCOMING-1", status: "submitted" } });
  });
  await page.goto("/candidate/dashboard");
  await expect(page.getByRole("heading", { name: job.title, exact: true })).toBeVisible();
  await expect(page.getByText("Applications open:", { exact: false })).toBeVisible();
  await page.getByRole("link", { name: "View opportunity", exact: true }).click();
  await expect(page.getByRole("heading", { name: job.title, exact: true })).toBeVisible();
  await expect(page.getByText("Applications open soon", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Applications not open yet", exact: true })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Apply now", exact: true })).toHaveCount(0);
  expect(submissions).toBe(0);
  await page.clock.fastForward(61_000);
  await expect(page.getByRole("button", { name: "Apply now", exact: true })).toBeEnabled();
  await page.getByRole("button", { name: "Apply now", exact: true }).click();
  await expect(page.getByText("Application submitted", { exact: true })).toBeVisible();
  expect(submissions).toBe(1);
});
