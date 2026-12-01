import { expect, test } from "@playwright/test";
import { ids, productFixtures } from "./support/product-fixtures";

test("hiring manager sees the review gate and downloads the PDF", async ({ page }) => {
  await productFixtures(page);
  const endpoint = `**/v1/applications/${ids.application}/evaluation-report`;
  await page.route(`${endpoint}/notification`, (route) =>
    route.fulfill({ json: { failedAt: null } }),
  );
  let reviewed = false;
  await page.route(`${endpoint}?format=pdf`, (route) => {
    expect(route.request().method()).toBe("POST");
    if (!reviewed) {
      return route.fulfill({
        status: 409,
        json: { error: { code: "integrity_review_required" } },
      });
    }
    return route.fulfill({
      contentType: "application/pdf",
      body: "%PDF-1.7\n%%EOF",
    });
  });
  await page.goto(`/employer/applications/${ids.application}/scorecard`);
  const button = page.getByRole("button", { name: "Download evaluation PDF" });
  await button.click();
  await expect(page.getByText("Complete the assessment integrity review before export.")).toBeVisible();
  reviewed = true;
  const download = page.waitForEvent("download");
  await button.click();
  expect((await download).suggestedFilename()).toBe("candidate-evaluation.pdf");
});
