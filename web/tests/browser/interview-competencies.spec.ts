import { expect, test } from "@playwright/test";
import { ids, productFixtures } from "./support/product-fixtures";
import type { PipelineGraph } from "../../src/features/invw/components/dag-graph";

test("interview criteria support technical and behavioral competencies after saving and reload", async ({ page }) => {
  await productFixtures(page);
  let graph: PipelineGraph = {
    revision: 0,
    stages: [{
      id: "technical-interview", name: "Technical interview", type: "live_interview", x: 40, y: 40,
      scheduledStartAt: "2027-01-01T10:00:00Z", scheduledEndAt: "2027-01-08T10:00:00Z",
      advancementRule: "manual", interview: {
        durationMinutes: 45, interviewerIds: [], threshold: null,
        rubric: [{ description: "Explain reasoning", amara: "Communication" }],
        amarat: [{ name: "Communication", crest: "speech", domain: "Communication", description: "Clear reasoning" }],
      },
    }],
    links: [],
  };
  await page.route(`**/v1/pipeline-versions/${ids.version}/graph`, (route) => {
    if (route.request().method() === "PUT") graph = { ...route.request().postDataJSON(), revision: (graph.revision ?? 0) + 1 };
    return route.fulfill({ json: graph });
  });
  await page.goto(`/employer/pipelines/${ids.job}`);
  await page.getByRole("button", { name: /^Technical interview, / }).click();
  await page.getByLabel("Competency for criterion 1").selectOption("System design");
  await expect(page.getByLabel("Rubric criterion 1", { exact: true })).toHaveValue(/scalability/);
  await page.getByRole("button", { name: "Add rubric criterion", exact: true }).click();
  await page.getByLabel("Competency for criterion 2").selectOption("Debugging");
  await page.getByLabel("Rubric criterion 2", { exact: true }).fill("Diagnoses a production incident using logs and metrics.");
  await page.getByRole("button", { name: "Add rubric criterion", exact: true }).click();
  await page.getByLabel("Competency for criterion 3").selectOption("Collaboration");
  await page.getByRole("button", { name: "Save graph draft", exact: true }).click();
  await expect(page.getByText("Graph saved.", { exact: true })).toBeVisible();
  const interview = graph.stages[0].interview!;
  expect(interview.amarat.map((item) => item.name)).toEqual(["System design", "Debugging", "Collaboration"]);
  expect(interview.rubric.map((item) => item.amara)).toEqual(["System design", "Debugging", "Collaboration"]);
  await page.reload();
  await page.getByRole("button", { name: /^Technical interview, / }).click();
  await expect(page.getByLabel("Competency for criterion 2")).toHaveValue("Debugging");
  await expect(page.getByLabel("Rubric criterion 2", { exact: true })).toHaveValue("Diagnoses a production incident using logs and metrics.");
  await page.getByLabel("Competency for criterion 2").selectOption("Testing and quality");
  await expect(page.getByLabel("Rubric criterion 2", { exact: true })).toHaveValue("Diagnoses a production incident using logs and metrics.");
  await page.getByRole("button", { name: "Add competency and rubric criterion", exact: true }).click();
  await page.getByLabel("Competency 4 name", { exact: true }).fill("Database modeling");
  await expect(page.getByLabel("Competency for criterion 4")).toHaveValue("Database modeling");
});
