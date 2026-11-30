import { expect, test } from "@playwright/test";
import { ids, productFixtures } from "./support/product-fixtures";

test("changing finalist pages clears the rejection selection", async ({ page }) => {
  await productFixtures(page);
  await page.route("**/v1/jobs/*/finalists?*", (route) => {
    const offset = Number(new URL(route.request().url()).searchParams.get("offset"));
    const name = offset ? "Second finalist" : "First finalist";
    return route.fulfill({
      json: {
        data: [{ applicationId: offset ? "second" : "first", identity: { name }, stages: [] }],
        pagination: { limit: 20, offset, total: 21 },
      },
    });
  });
  await page.goto(`/employer/jobs/${ids.job}/finalists`);
  await page.getByRole("checkbox", { name: "Select First finalist" }).check();
  await page.getByRole("button", { name: "Next page" }).click();
  const next = page.getByRole("checkbox", { name: "Select Second finalist" });
  await expect(next).toBeVisible();
  await expect(page.getByRole("button", { name: "Review rejection" })).toBeDisabled();
  await next.check();
  await page.getByRole("button", { name: "Review rejection" }).click();
  const confirmation = page.getByRole("dialog");
  await expect(confirmation).toContainText("Second finalist");
  await expect(confirmation).not.toContainText("First finalist");
});

test("rejection feedback release sends the reviewed revision and requires a saved draft", async ({ page }) => {
  await productFixtures(page);
  const root = `**/v1/pipeline-executions/${ids.application}/rejection-feedback`;
  const revision = "a".repeat(32);
  const feedback = { feedback: "Reviewed draft", feedbackIsAiGenerated: false, revision };
  await page.route(root, (route) => route.fulfill({ json: feedback }));
  await page.route(`${root}/release`, (route) => {
    expect(route.request().postDataJSON()).toEqual({ expectedRevision: revision });
    return route.fulfill({ json: { ...feedback, releasedAt: "2026-11-30T00:00:00Z" } });
  });
  await page.goto(`/employer/feedback/${ids.application}?state=rejection`);
  const field = page.getByRole("textbox", { name: "Candidate feedback" });
  const release = page.getByRole("button", { name: "Approve and release" });
  await expect(field).toHaveValue("Reviewed draft");
  await field.fill("Unsaved changes");
  await expect(release).toBeDisabled();
  await field.fill("Reviewed draft");
  await release.click();
  const confirm = page.getByRole("dialog").getByRole("button", { name: "Approve and release" });
  const response = page.waitForResponse((r) => r.url().endsWith("/rejection-feedback/release"));
  await confirm.click();
  expect((await response).ok()).toBe(true);
});
