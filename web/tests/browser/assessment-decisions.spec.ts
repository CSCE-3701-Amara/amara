import { expect, test } from "@playwright/test";
import { ids, productFixtures } from "./support/product-fixtures";

for (const decision of ["pass", "reject"] as const) {
  test(`employer can review evidence and ${decision} an assessment after releasing its result`, async ({ page }) => {
    await productFixtures(page);
    await page.route("**/v1/grading/submissions**", (route) => route.fulfill({ json: {
      data: [], pagination: { total: 0, limit: 20, offset: 0 },
    } }));
    await page.route("**/v1/grading/assessment-results/pending-release**", (route) => route.fulfill({ json: { data: [] } }));
    let submitted: unknown;
    await page.route("**/v1/grading/assessment-results/pending-decision**", (route) => route.fulfill({ json: {
      data: submitted ? [] : [{
        attemptId: ids.application, stageExecutionId: ids.interview,
        stageId: ids.module, postingId: ids.job, postingTitle: "Frontend Engineer",
        stageName: "Technical assessment", anonymousIdentifier: "candidate-042",
        status: "held", score: 80, resultReleased: true,
      }],
    } }));
    await page.route(`**/v1/assessment-attempts/${ids.application}/evaluation`, (route) => route.fulfill({ json: {
      questions: [{ id: ids.module, prompt: "Explain the tradeoff.", response: "I compared both options." }],
      evidence: [{ questionId: ids.module, score: 80, notes: "Clear reasoning." }],
    } }));
    await page.route(`**/v1/stage-executions/${ids.interview}/decisions`, (route) => {
      submitted = route.request().postDataJSON();
      return route.fulfill({ json: { status: decision === "pass" ? "passed" : "rejected" } });
    });
    await page.goto("/employer/grading");
    const section = page.getByRole("region", { name: "Assessment decisions", exact: true });
    await expect(section.getByText(/Score: 80 \/ 100 · Result released/)).toBeVisible();
    await section.getByRole("button", { name: "Review graded evidence" }).click();
    await expect(section.getByText("Reviewer observations: Clear reasoning.")).toBeVisible();
    await expect(section.getByText("I compared both options.")).toBeVisible();
    const action = decision === "pass" ? "Pass candidate" : "Reject candidate";
    await section.getByRole("button", { name: action, exact: true }).click();
    expect(submitted).toBeUndefined();
    await page.getByLabel("Decision reason").fill("Reviewed the scored evidence.");
    await page.getByRole("dialog").getByRole("button", { name: action, exact: true }).click();
    await expect.poll(() => submitted).toEqual({
      decision, decisionType: "manual", expectedStatus: "held", reason: "Reviewed the scored evidence.",
    });
    await expect(section.getByText("No assessment decisions are waiting on this page.")).toBeVisible();
  });
}
