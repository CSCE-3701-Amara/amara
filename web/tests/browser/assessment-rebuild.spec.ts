import { expect, test } from "@playwright/test";
import { ids, productFixtures } from "./support/product-fixtures";

test("builder switches between editing and candidate preview", async ({
  page,
}) => {
  await productFixtures(page);
  await page.goto(`/employer/modules/${ids.module}/questions`);
  await page
    .getByLabel("Prompt (required)")
    .fill("Describe your approach to debugging.");
  await page
    .getByRole("button", { name: "Candidate preview", exact: true })
    .click();
  await expect(
    page.getByRole("region", { name: "Candidate preview" }),
  ).toContainText("Describe your approach to debugging.");
  await page.screenshot({
    path: "/tmp/amara-assessment-builder.png",
    fullPage: true,
  });
  await page.getByRole("button", { name: "Questions", exact: true }).click();
  await expect(page.getByLabel("Prompt (required)")).toHaveValue(
    "Describe your approach to debugging.",
  );
});

test("candidate autosaves then moves between question formats", async ({
  page,
}) => {
  await productFixtures(page);
  let response: unknown;
  await page.route("**/v1/assessment-attempts/*/submissions/*", (route) => {
    response = route.request().postDataJSON().response;
    return route.fulfill({
      json: {
        questionId: ids.module,
        attemptId: ids.application,
        response,
        savedAt: new Date().toISOString(),
      },
    });
  });
  await page.goto(
    `/candidate/assessments/${ids.application}?attempt=${ids.application}`,
  );
  await page
    .getByLabel("Your answer", { exact: true })
    .first()
    .fill("A send blocks when the buffer is full.");
  await expect
    .poll(() => response)
    .toBe("A send blocks when the buffer is full.");
  await page
    .getByRole("button", { name: "Next question", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Choose a synchronization primitive." }),
  ).toBeVisible();
  await page.getByLabel("Mutex").check();
  await page.screenshot({
    path: "/tmp/amara-assessment-taking.png",
    fullPage: true,
  });
});

test("edits made during autosave are saved in a subsequent request", async ({ page }) => {
  await productFixtures(page);
  const received: string[] = [];
  let release!: () => void;
  const held = new Promise<void>((resolve) => { release = resolve; });
  await page.route("**/v1/assessment-attempts/*/submissions/*", async (route) => {
    const value = route.request().postDataJSON().response as string;
    received.push(value);
    if (received.length === 1) await held;
    await route.fulfill({ json: {
      questionId: ids.module,
      attemptId: ids.application,
      response: value,
      savedAt: new Date().toISOString(),
    } });
  });
  await page.goto(`/candidate/assessments/${ids.application}?attempt=${ids.application}`);
  const answer = page.getByLabel("Your answer", { exact: true }).first();
  await answer.fill("First answer");
  await expect.poll(() => received.length).toBe(1);
  await expect(answer).toBeEnabled();
  await answer.fill("Updated answer");
  release();
  await expect.poll(() => received).toEqual(["First answer", "Updated answer"]);
  await expect(page.getByText("All changes saved")).toBeVisible();
});
