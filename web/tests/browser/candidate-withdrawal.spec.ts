import { expect, test } from "@playwright/test";
import { ids, productFixtures } from "./support/product-fixtures";

test("withdrawal keeps failures recoverable and persists the confirmed withdrawn state", async ({ page }) => {
  await productFixtures(page);
  let withdrawn = false;
  let calls = 0;
  let reason = "";
  await page.route(`**/v1/applications/${ids.application}`, (route) => route.fulfill({ json: {
    id: ids.application, referenceNumber: 12, jobTitle: "Engineer", companyName: "Company",
    status: withdrawn ? "withdrawn" : "in_progress", closed: withdrawn, screenedOut: false,
  } }));
  await page.route(`**/v1/applications/${ids.application}/withdrawal`, (route) => {
    calls++;
    reason = route.request().postDataJSON().reason;
    if (calls === 1) return route.fulfill({ status: 500, json: {
      code: "application_withdrawal_unavailable", detail: "The application could not be withdrawn.",
    } });
    withdrawn = true;
    return route.fulfill({ json: { id: ids.application, status: "withdrawn", closed: true } });
  });
  await page.goto(`/candidate/applications/${ids.application}`);
  await page.getByRole("button", { name: "Withdraw application", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Decision reason").fill("  Accepted another role.  ");
  await dialog.getByRole("button", { name: "Withdraw application", exact: true }).click();
  await expect(dialog.getByText("The application could not be withdrawn.", { exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Application withdrawn", exact: true })).toHaveCount(0);
  await expect(dialog.getByLabel("Decision reason")).toHaveValue("  Accepted another role.  ");
  await dialog.getByRole("button", { name: "Withdraw application", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Application withdrawn", exact: true })).toBeVisible();
  expect(reason).toBe("Accepted another role.");
  expect(calls).toBe(2);
  await page.reload();
  await expect(page.getByRole("heading", { name: "Application withdrawn", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Withdraw application", exact: true })).toHaveCount(0);
});
