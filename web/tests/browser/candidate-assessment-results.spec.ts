import { expect, test } from "@playwright/test";
import { ids, productFixtures } from "./support/product-fixtures";

for (const released of [false, true]) {
  test(`candidate opens the ${released ? "released" : "unreleased"} assessment result from an application`, async ({
    page,
  }) => {
    await productFixtures(page);
    const instance = "64bd8f30-9d79-4f65-9979-f4dc1ff00110";
    await page.route(
      `**/v1/applications/${ids.application}/assessment-instances`,
      (route) => route.fulfill({ json: [{ id: instance, status: "scored" }] }),
    );
    await page.route(
      `**/v1/applications/${ids.application}/assessments/results`,
      (route) =>
        route.fulfill({
          json: {
            items: [
              { assessment_id: "another-assessment", status: "pending" },
              {
                assessment_id: instance,
                status: "evaluated",
                ...(released
                  ? {
                      score: 62,
                      outcome: { passed: false },
                      feedback: {
                        text: "Explain the tradeoffs in your solution.",
                        strengths: [],
                        areas_for_improvement: [],
                        ai_generated: true,
                      },
                    }
                  : {}),
              },
            ],
          },
        }),
    );

    const resultPath = `/candidate/assessments/${instance}?state=result&application=${ids.application}`;
    await page.goto(`/candidate/applications/${ids.application}`);
    if (released) {
      await expect(page.getByText("Failed · 62/100", { exact: true })).toBeVisible();
    } else {
      await expect(
        page.getByText("Evaluation complete · result not released", { exact: true }),
      ).toBeVisible();
      await expect(page.getByText("62/100", { exact: true })).toHaveCount(0);
    }
    await page
      .getByRole("link", { name: "View assessment result" })
      .and(page.locator(`a[href="${resultPath}"]`))
      .click();
    await expect(page).toHaveURL(resultPath);
    if (released) {
      await expect(page.getByText("Failed", { exact: true })).toBeVisible();
      await expect(page.getByText("Score: 62/100", { exact: true })).toBeVisible();
      await expect(page.getByRole("heading", { name: "AI-generated feedback" })).toBeVisible();
      await expect(page.getByText("Explain the tradeoffs in your solution.")).toBeVisible();
    } else {
      await expect(page.getByRole("heading", { name: "Your result hasn’t been released" })).toBeVisible();
      await expect(page.getByText("Failed", { exact: true })).toHaveCount(0);
      await expect(page.getByRole("heading", { name: "AI-generated feedback" })).toHaveCount(0);
    }
  });
}
