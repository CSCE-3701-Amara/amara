import { expect, test } from "@playwright/test";
import { mockAdminSession } from "./support/product-fixtures";

test.beforeEach(async ({ page }) => {
  await mockAdminSession(page);
});

const companyId = "00000000-0000-4000-8000-000000000010";

test("administrator lists and creates a company draft posting", async ({ page }) => {
  let created = false;
  let updated = false;
  await page.route("**/v1/admin/accounts?**", (route) => route.fulfill({
    json: { data: [{ id: companyId, accountType: "company", name: "Acme Retail", email: "admin@acme.example" }], pagination: { limit: 100, offset: 0, total: 1 } },
  }));
  await page.route(`**/v1/admin/companies/${companyId}/jobs`, async (route) => {
    if (route.request().method() === "POST") {
      created = true;
      return route.fulfill({ status: 201, json: { id: "posting-1", title: "Designer", status: "draft" } });
    }
    return route.fulfill({ json: { items: [{ id: "posting-1", title: "Engineer", status: "draft" }] } });
  });
  await page.route(`**/v1/admin/companies/${companyId}/jobs/posting-1`, async (route) => {
    if (route.request().method() === "PUT") {
      updated = true;
      return route.fulfill({ json: { id: "posting-1", title: "Designer", status: "draft" } });
    }
    return route.fulfill({ json: { id: "posting-1", title: "Engineer", status: "draft", seniority_level: "Mid-level", employment_type: "on-site full-time", work_mode: "onsite", open_positions: 1, amarat: [{ title: "Communication" }], requirements: [] } });
  });
  await page.goto("/admin/entities");

  await expect(page.getByText("Engineer", { exact: true })).toBeVisible();
  await page.getByLabel("Job title").fill("Designer");
  await page.getByLabel("Seniority level").fill("Mid-level");
  await page.getByLabel("Required skills, one per line").fill("Communication");
  await page.getByRole("combobox", { name: "Work mode", exact: true }).selectOption("hybrid");
  await page.getByLabel("Open positions", { exact: true }).fill("1");
  await page.getByLabel("Application start date").fill("2030-12-02T09:00");
  await page.getByRole("button", { name: "Create draft" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Create draft" }).click();
  await expect(page.getByText("Draft posting created.")).toBeVisible();
  expect(created).toBe(true);
  await page.getByRole("button", { name: "Edit" }).click();
  await page.getByLabel("Job title").last().fill("Designer");
  await page.getByRole("button", { name: "Save changes" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Posting updated.")).toBeVisible();
  expect(updated).toBe(true);
});

test("administrator sees entity service failures", async ({ page }) => {
  await page.route("**/v1/admin/accounts?**", (route) => route.fulfill({
    json: { data: [{ id: companyId, accountType: "company", name: "Acme Retail", email: "admin@acme.example" }], pagination: { limit: 100, offset: 0, total: 1 } },
  }));
  await page.route(`**/v1/admin/companies/${companyId}/jobs`, (route) =>
    route.fulfill({ status: 503, json: { detail: "Entity service is unavailable." } }),
  );
  await page.goto("/admin/entities");
  await expect(page.getByText("Entity service is unavailable.")).toBeVisible();
});

test("administrator confirms deletion and sees conflicts", async ({ page }) => {
  await page.route("**/v1/admin/accounts?**", (route) => route.fulfill({
    json: { data: [{ id: companyId, accountType: "company", name: "Acme Retail", email: "admin@acme.example" }], pagination: { limit: 100, offset: 0, total: 1 } },
  }));
  await page.route(`**/v1/admin/companies/${companyId}/jobs`, (route) =>
    route.fulfill({ json: { items: [{ id: "posting-1", title: "Engineer", status: "published" }] } }),
  );
  await page.route(`**/v1/admin/companies/${companyId}/jobs/posting-1`, (route) =>
    route.fulfill({ status: 409, json: { detail: "The posting cannot be deleted." } }),
  );
  await page.goto("/admin/entities");
  await page.getByRole("button", { name: "Delete" }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog).toBeVisible();
  await dialog.getByRole("button", { name: "Delete" }).click();
  await expect(dialog.getByText("The posting cannot be deleted.")).toBeVisible();
});

test("administrator edits a candidate profile and sees validation failures", async ({ page }) => {
  let failPatch = false;
  await page.route("**/v1/admin/accounts?**", (route) => route.fulfill({
    json: { data: [{ id: "candidate-1", accountType: "candidate", name: "Candidate One", email: "candidate@example.com" }], pagination: { limit: 100, offset: 0, total: 1 } },
  }));
  await page.route("**/v1/admin/candidates/candidate-1", async (route) => {
    if (route.request().method() === "PATCH") {
      if (failPatch) return route.fulfill({ status: 422, json: { detail: "The profile fields are invalid." } });
      return route.fulfill({ json: { id: "candidate-1", name: "Candidate Updated", email: "candidate@example.com", createdAt: "2026-01-01T00:00:00Z" } });
    }
    return route.fulfill({ json: { id: "candidate-1", name: "Candidate One", email: "candidate@example.com", yearsOfExperience: 2, available: true, createdAt: "2026-01-01T00:00:00Z" } });
  });
  await page.goto("/admin/entities");
  await page.getByLabel("Entity type").selectOption("candidate");
  await page.getByLabel("Name", { exact: true }).fill("Candidate Updated");
  await page.getByRole("button", { name: "Save profile" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Save profile" }).click();
  await expect(page.getByText("Profile updated.")).toBeVisible();

  failPatch = true;
  await page.getByLabel("Name", { exact: true }).fill("Invalid");
  await page.getByRole("button", { name: "Save profile" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "Save profile" }).click();
  await expect(dialog.getByText("The profile fields are invalid.")).toBeVisible();
});

test("administrator creates and updates a company assessment module", async ({ page }) => {
  let created = false;
  let updatedBody: Record<string, unknown> | undefined;
  await page.route("**/v1/admin/accounts?**", (route) => route.fulfill({
    json: { data: [{ id: companyId, accountType: "company", name: "Acme Retail", email: "admin@acme.example" }], pagination: { limit: 100, offset: 0, total: 1 } },
  }));
  await page.route(`**/v1/admin/companies/${companyId}/modules`, async (route) => {
    if (route.request().method() === "POST") {
      created = true;
      return route.fulfill({ status: 201, json: { id: "module-1", name: "Interview", type: "behavioral", published: false } });
    }
    return route.fulfill({ json: created ? [{ id: "module-1", name: "Interview", type: "behavioral", published: false }] : [] });
  });
  await page.route(`**/v1/admin/companies/${companyId}/modules/module-1`, async (route) => {
    if (route.request().method() === "PUT") {
      updatedBody = route.request().postDataJSON() as Record<string, unknown>;
      return route.fulfill({ json: { id: "module-1", name: "Interview Updated", type: "behavioral", published: false } });
    }
    return route.fulfill({ json: { id: "module-1", company_id: companyId, name: "Interview", type: "behavioral", description: "Original", published: false, behavioral: true, rubric: [{ description: "Assess clarity", amara: "Communication" }], amarat: [{ name: "Communication", crest: "C", domain: "Interview", description: "Clear communication" }], questions: [{ prompt: "Tell me about a challenge", format: "long_text" }] } });
  });
  await page.goto("/admin/entities");
  await page.getByLabel("Entity type").selectOption("modules");
  await page.getByLabel("Module name").fill("Interview");
  await page.getByLabel("Module type").selectOption("behavioral");
  await page.getByRole("button", { name: "Create module" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Create module" }).click();
  await expect(page.getByText("Draft assessment module created.")).toBeVisible();
  await page.getByRole("button", { name: "Edit" }).click();
  await page.getByLabel("Module name", { exact: true }).last().fill("Interview Updated");
  await page.getByRole("button", { name: "Save changes" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Module updated.")).toBeVisible();
  expect(created).toBe(true);
  expect(updatedBody?.rubric).toEqual([{ description: "Assess clarity", amara: "Communication" }]);
  expect(updatedBody?.amarat).toEqual([{ name: "Communication", crest: "C", domain: "Interview", description: "Clear communication" }]);
  expect(updatedBody?.questions).toEqual([{ prompt: "Tell me about a challenge", format: "long_text" }]);
});
