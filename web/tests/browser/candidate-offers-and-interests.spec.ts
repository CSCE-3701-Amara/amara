import { expect, test } from "@playwright/test";
import { ids, posting, productFixtures } from "./support/product-fixtures";

test("candidate saves a posting, opens its details, and follows its company", async ({ page }) => {
  await productFixtures(page);
  const company = { id: posting.company_id, name: "Acme Corp" };
  const savedDescription = "Own accessibility improvements across the hiring product.";
  const publicPosting = { ...posting, company_name: company.name, status: "published" };
  let saved = false;
  let followed = false;
  await page.route("**/v1/candidate/job-interests", (route) =>
    route.fulfill({
      json: {
        saved_posting_ids: saved ? [ids.job] : [],
        followed_company_ids: followed ? [company.id] : [],
        followed_companies: followed ? [company] : [],
      },
    }),
  );
  await page.route(`**/v1/candidate/saved-postings/${ids.job}`, (route) => {
    expect(route.request().method()).toBe("PUT");
    saved = true;
    return route.fulfill({ status: 204 });
  });
  await page.route("**/v1/jobs/saved?*", (route) =>
    route.fulfill({
      json: {
        items: saved ? [{ ...publicPosting, description: savedDescription }] : [],
        next_cursor: "",
      },
    }),
  );
  await page.route(`**/v1/companies/${company.id}`, (route) =>
    route.fulfill({
      json: { id: company.id, displayName: company.name, description: "Builds hiring software." },
    }),
  );
  await page.route(`**/v1/candidate/followed-companies/${company.id}`, (route) => {
    expect(route.request().method()).toBe("PUT");
    followed = true;
    return route.fulfill({ status: 204 });
  });
  await page.route("**/v1/jobs/following?*", (route) =>
    route.fulfill({ json: { items: followed ? [publicPosting] : [], next_cursor: "" } }),
  );

  await page.goto(`/candidate/jobs/${ids.job}`);
  await page.getByRole("button", { name: "Save job", exact: true }).click();
  await expect(page.getByText("Job saved.", { exact: true })).toBeVisible();

  await page.goto("/candidate/jobs/saved");
  const savedJob = page.getByRole("article").filter({ hasText: posting.title });
  await savedJob.getByRole("link", { name: "View opportunity" }).click();
  await expect(page.getByRole("heading", { level: 1, name: posting.title })).toBeVisible();
  await expect(page.getByText(savedDescription, { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Unsave job", exact: true })).toBeVisible();

  await page.getByRole("link", { name: "Company profile" }).click();
  await expect(page.getByRole("heading", { level: 1, name: company.name })).toBeVisible();
  await expect(page.getByText("Builds hiring software.", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Follow company", exact: true }).click();
  await expect(page.getByText("Company followed.", { exact: true })).toBeVisible();

  await page.goto("/candidate/jobs/following");
  await expect(page.getByRole("link", { name: company.name, exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: posting.title })).toBeVisible();
});
