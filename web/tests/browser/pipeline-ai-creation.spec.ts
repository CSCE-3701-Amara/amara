import { expect, test } from "@playwright/test";
import { ids, productFixtures } from "./support/product-fixtures";
import type { PipelineGraph } from "../../src/features/invw/components/dag-graph";

const starter = {
  id: ids.module, name: "Pair sum", description: "Starter coding assessment",
  type: "coding", published: true, shared: true,
};

for (const existingPipeline of [true, false]) {
test(`one click creates and saves a graph without setup (existing pipeline: ${existingPipeline})`, async ({ page }) => {
  await productFixtures(page);
  await page.route("**/v1/modules/bank/assistance-capabilities", (route) => route.fulfill({ json: { pipelineGraphDrafting: true } }));
  await page.route("**/v1/modules", (route) => route.fulfill({ json: [starter] }));
  await page.route("**/v1/modules/library", (route) => route.fulfill({ json: [starter] }));
  await page.route("**/v1/companies/me/interviewers?*", (route) => route.fulfill({ json: { data: [] } }));
  let graph: PipelineGraph = { stages: [], links: [], revision: 0 };
  let pipelineExists = existingPipeline;
  await page.route(`**/v1/jobs/${ids.job}/pipeline`, (route) => {
    if (route.request().method() === "POST") pipelineExists = true;
    return pipelineExists
      ? route.fulfill({ json: { id: ids.job, postingId: ids.job, versionId: ids.version, versionNumber: 1, published: false } })
      : route.fulfill({ status: 404, json: { detail: "No pipeline yet" } });
  });
  let saves = 0;
  let generations = 0;
  await page.route(`**/v1/pipeline-versions/${ids.version}/graph`, (route) => {
    if (route.request().method() === "PUT") {
      expect(route.request().postDataJSON().revision).toBe(graph.revision);
      graph = { ...route.request().postDataJSON(), revision: (graph.revision ?? 0) + 1 };
      saves++;
    }
    return route.fulfill({ json: graph });
  });
  await page.route(`**/v1/jobs/${ids.job}/pipeline/ai-draft`, (route) => {
    generations++;
    expect(route.request().postDataJSON()).toEqual({
      seniorityLevels: [], interviewerIds: [], instructions: "", confirmThirdPartyUse: true,
    });
    return route.fulfill({ json: {
      summary: "A practical assessment pipeline.",
      graph: {
        stages: ["Initial screen", "Practical exercise"].map((name, index) => ({
          id: `ai-stage-${index}`, name, type: "assessment", moduleIds: [ids.module],
          advancementRule: "manual", belowThresholdAction: "hold", x: 80 + index * 260, y: 120,
          scheduledStartAt: "2027-01-01T10:00:00Z", scheduledEndAt: "2027-01-08T10:00:00Z",
        })),
        links: [{ fromStageId: "ai-stage-0", toStageId: "ai-stage-1" }],
      },
    } });
  });

  await page.goto(`/employer/pipelines/${ids.job}`);
  await expect(page.getByLabel("Seniority levels", { exact: true })).toBeHidden();
  await page.getByRole("button", { name: "Create pipeline with AI" }).click();
  await expect(page.getByRole("button", { name: /^Initial screen, / })).toBeVisible();
  expect(generations).toBe(1);
  expect(saves).toBe(1);
  await page.reload();
  await expect(page.getByRole("button", { name: /^Initial screen, / })).toBeVisible();
  await expect(page.getByRole("button", { name: /^Practical exercise, / })).toBeVisible();
});
}

test("starter modules and coding problems load from their database-backed catalog endpoints", async ({ page }) => {
  await productFixtures(page);
  await page.route("**/v1/modules", (route) => route.fulfill({ json: [starter] }));
  await page.route("**/v1/modules/library/problems", (route) => route.fulfill({ json: [{
    module_id: ids.module, position: 0, prompt: "Find two indices whose values sum to the target.", difficulty: "easy",
  }] }));
  await page.goto("/employer/modules");
  await expect(page.getByRole("button", { name: "Pair sum · Starter" })).toBeVisible();
  await page.getByRole("link", { name: "Coding problem library", exact: true }).click();
  await expect(page.getByText("Find two indices whose values sum to the target.", { exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "Open problem" })).toHaveAttribute("href", `/employer/modules/${ids.module}/questions`);
});
