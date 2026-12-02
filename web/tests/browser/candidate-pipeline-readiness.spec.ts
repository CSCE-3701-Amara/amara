import { expect, test } from "@playwright/test";
import { ids, productFixtures } from "./support/product-fixtures";

test("candidate journey recovers automatically after pipeline assignment", async ({ page }) => {
  await page.clock.install();
  await productFixtures(page);
  await page.route(`**/v1/applications/${ids.application}`, (route) => route.fulfill({ json: {
    id: ids.application, status: "admitted", jobTitle: "Engineer", companyName: "Company",
  } }));
  let ready = false;
  await page.route(`**/v1/applications/${ids.application}/pipeline-progress`, (route) => ready
    ? route.fulfill({ json: { stages: [{ id: ids.module, name: "First assessment", status: "active" }], links: [] } })
    : route.fulfill({ status: 404, json: { error: { code: "pipeline_progress_not_found", message: "Pipeline assignment pending." } } }));
  await page.goto(`/candidate/applications/${ids.application}/progress`);
  await expect(page.getByRole("button", { name: "Check pipeline availability" })).toBeVisible();
  ready = true;
  await page.clock.fastForward(15_001);
  await expect(page.getByRole("region", { name: "Hiring journey graph" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "First assessment" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Check pipeline availability" })).toHaveCount(0);
});
