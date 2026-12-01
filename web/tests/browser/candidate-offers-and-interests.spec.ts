import { expect, test } from "@playwright/test";
import { ids, offer, posting, productFixtures } from "./support/product-fixtures";

test("candidate confirms offer acceptance and sees the accepted status", async ({ page }) => {
  await productFixtures(page);
  const offerPath = `/v1/offers/${offer.id}`;
  const offerView = `/candidate/offers/${offer.id}`;
  let current = { ...offer, responseDeadline: "2099-01-01T00:00:00Z" };
  const submitted: unknown[] = [];
  await page.route(`**${offerPath}`, (route) => route.fulfill({ json: current }));
  await page.route(`**${offerPath}/response`, async (route) => {
    submitted.push({ method: route.request().method(), body: route.request().postDataJSON() });
    current = { ...current, status: "accepted" };
    await route.fulfill({ json: { ...current, response: "accepted" } });
  });

  await page.goto(offerView);
  await expect(page.getByText("Pending", { exact: true })).toBeVisible();
  const acceptButton = page.getByRole("button", {
    name: "Accept offer",
    exact: true,
  });
  await acceptButton.click();
  const confirmation = page.getByRole("dialog", {
    name: "Accept this offer?",
  });
  await expect(confirmation).toBeVisible();
  expect(submitted).toEqual([]);
  await confirmation.getByRole("button", { name: "Accept offer", exact: true }).click();
  await expect(confirmation).toHaveCount(0);
  await expect(page.getByText("Accepted", { exact: true })).toBeVisible();
  expect(submitted).toEqual([{ method: "POST", body: { response: "accepted" } }]);
  await expect(acceptButton).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "Decline offer", exact: true }),
  ).toHaveCount(0);
});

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
