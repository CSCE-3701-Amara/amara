import { expect, test } from "@playwright/test";
import { ids, productFixtures } from "./support/product-fixtures";

test("Send offer reports missing open positions with a link to the posting", async ({ page }) => {
  await productFixtures(page);
  let requests = 0;
  await page.route(`**/v1/applications/${ids.application}/offers`, (route) => {
    requests++;
    return route.fulfill({ status: 503, json: {
      code: "offer_capacity_unavailable",
      detail: "Set the number of open positions on the job posting before sending an offer.",
      postingId: ids.job,
    } });
  });
  await page.goto(`/employer/offers/new?application=${ids.application}`);
  await expect(page.getByRole("button", { name: "Review offer", exact: true })).toHaveCount(0);
  await page.getByLabel("Compensation summary (required)").fill("EGP 30,000 per month");
  await page.getByLabel("Proposed start date (required)").fill("2030-12-10");
  await page.getByLabel("Response deadline (required)").fill("2030-12-05T12:00");
  await page.getByRole("button", { name: "Send offer", exact: true }).click();
  expect(requests).toBe(0);
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "Send offer", exact: true }).click();
  await expect(dialog.getByText("Set the number of open positions on the job posting before sending an offer.")).toBeVisible();
  await expect(dialog.getByRole("link", { name: "Set open positions on the posting" })).toHaveAttribute("href", `/employer/jobs/${ids.job}`);
  expect(requests).toBe(1);
});
