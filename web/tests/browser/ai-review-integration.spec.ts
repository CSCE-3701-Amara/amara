import { expect, test } from "@playwright/test";
import { ids, productFixtures } from "./support/product-fixtures";

test("AI observations stay separate from human grading and result release requires confirmation", async ({ page }) => {
  await productFixtures(page);
  await page.route("**/v1/assessment-assistance-capabilities", (route) =>
    route.fulfill({ json: { responseReview: true } }),
  );
  await page.route("**/v1/grading/submissions**", (route) => route.fulfill({ json: {
    data: [{
      id: `${ids.application}:${ids.module}`, attemptId: ids.application, questionId: ids.module,
      anonymousIdentifier: "candidate-042", prompt: "Explain the tradeoff.",
      stageGraders: [], qualitative: true, response: "I compared both options.",
      maxPoints: 100, gradingStatus: "pending",
    }], pagination: { limit: 20, offset: 0, total: 1 },
  } }));
  let queued = false;
  let disclosed: unknown;
  const draft = {
    attemptId: ids.application,
    anonymousIdentifier: "candidate-042",
    draft: "Explain the alternatives.",
    feedbackMode: "ai_with_approval",
    aiGenerated: true,
    canRelease: true,
  };
  await page.route(`**/v1/assessment-attempts/${ids.application}/ai-reviews`, (route) => route.fulfill({ json: {
    data: queued ? [{ id: ids.module, questionId: ids.module, status: "completed",
      observations: [{ criterion: "Clarity", evidence: "Both options are mentioned.", suggested_feedback: "Explain the alternatives." }],
      candidateFeedbackDraft: draft.draft,
    }] : [],
  } }));
  await page.route(`**/v1/assessment-attempts/${ids.application}/questions/${ids.module}/ai-review`, (route) => {
    expect(route.request().method()).toBe("POST");
    queued = true;
    return route.fulfill({ status: 202, json: { status: "queued" } });
  });
  await page.route(`**/v1/assessment-attempts/${ids.application}/ai-feedback-draft`, (route) => route.fulfill({ json: draft }));
  await page.route("**/v1/grading/assessment-results/pending-release**", (route) => route.fulfill({ json: { data: [draft] } }));
  await page.route(`**/v1/assessment-attempts/${ids.application}/result-disclosure`, (route) => {
    disclosed = route.request().postDataJSON();
    return route.fulfill({ status: 204 });
  });
  await page.goto("/employer/grading");
  const finalize = page.getByRole("button", { name: "Finalize review", exact: true });
  await expect(finalize).toBeDisabled();
  await page.getByRole("button", { name: "Review response with AI", exact: true }).click();
  await expect(page.getByText("Both options are mentioned.", { exact: true })).toBeVisible();
  await expect(finalize).toBeDisabled();
  await expect(page.getByLabel("Reviewer observations (required)")).toHaveValue("");
  expect(disclosed).toBeUndefined();
  await page.getByRole("button", { name: "Review result release", exact: true }).click();
  await page.getByLabel("Candidate-facing feedback (optional)").fill("Human approved explanation.");
  expect(disclosed).toBeUndefined();
  await page.getByRole("dialog").getByRole("button", { name: "Release result", exact: true }).click();
  await expect.poll(() => disclosed).toEqual({ feedback: "Human approved explanation.", aiGenerated: true });
});

test("company can release a scored result without a feedback draft", async ({ page }) => {
  await productFixtures(page);
  await page.route("**/v1/assessment-assistance-capabilities", (route) =>
    route.fulfill({ json: { responseReview: false } }),
  );
  await page.route("**/v1/grading/submissions**", (route) =>
    route.fulfill({
      json: { data: [], pagination: { limit: 20, offset: 0, total: 0 } },
    }),
  );
  await page.route("**/v1/grading/assessment-results/pending-release**", (route) =>
    route.fulfill({
      json: {
        data: [{
          attemptId: ids.application,
          anonymousIdentifier: "candidate-042",
          draft: "",
          feedbackMode: "human",
          aiGenerated: false,
          canRelease: true,
        }],
      },
    }),
  );
  let disclosed: unknown;
  await page.route(`**/v1/assessment-attempts/${ids.application}/result-disclosure`, (route) => {
    disclosed = route.request().postDataJSON();
    return route.fulfill({ status: 204 });
  });

  await page.goto("/employer/grading");
  await expect(page.getByText("No feedback draft is available. You can release the result without feedback.")).toBeVisible();
  await page.getByRole("button", { name: "Review result release", exact: true }).click();
  expect(disclosed).toBeUndefined();
  await page.getByRole("dialog").getByRole("button", { name: "Release result", exact: true }).click();
  await expect.poll(() => disclosed).toEqual({ feedback: "", aiGenerated: false });
});
