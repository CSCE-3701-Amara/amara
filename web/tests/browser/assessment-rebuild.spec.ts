import { expect, test } from "@playwright/test";
import { ids, productFixtures } from "./support/product-fixtures";

test("question bank creates, revises, and publishes an immutable behavioral prompt", async ({ page }) => {
  await productFixtures(page);
  let stored: {
    id: string;
    company_id: string;
    title: string;
    type: string;
    tags: string[];
    revision: number;
    published: boolean;
    current: boolean;
    shared: boolean;
    question: { prompt: string; format: string; competency?: string };
  } | undefined;
  let updatedRevision = 0;
  let publishedRevision = 0;
  await page.route("**/v1/modules/bank/questions**", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    if (url.pathname === "/v1/modules/bank/questions" && request.method() === "GET")
      return route.fulfill({ json: stored ? [stored] : [] });
    if (url.pathname === "/v1/modules/bank/questions" && request.method() === "POST") {
      const body = request.postDataJSON();
      stored = {
        id: ids.module,
        company_id: ids.job,
        title: body.title,
        type: body.type,
        tags: body.tags,
        revision: 1,
        published: false,
        current: true,
        shared: false,
        question: body.question,
      };
      return route.fulfill({ status: 201, json: stored });
    }
    if (url.pathname.endsWith("/publish")) {
      publishedRevision = Number(url.searchParams.get("revision"));
      if (stored) stored = { ...stored, published: true };
      return route.fulfill({ json: { id: ids.module, revision: publishedRevision, published: true } });
    }
    if (request.method() === "PUT" && stored) {
      const body = request.postDataJSON();
      updatedRevision = body.revision + 1;
      stored = { ...stored, title: body.title, type: body.type, tags: body.tags, revision: updatedRevision, published: false, current: true, question: body.question };
      return route.fulfill({ json: stored });
    }
    return route.fulfill({ status: 404, json: { detail: "Question route not found" } });
  });

  await page.goto("/employer/modules/questions");
  await page.getByRole("button", { name: "Create question", exact: true }).click();
  let form = page.locator("form").last();
  await form.locator("input").first().fill("Teamwork reflection");
  await form.locator("textarea").first().fill("Describe a time you helped a teammate succeed.");
  await form.locator("input").nth(2).fill("Collaboration");
  await page.getByRole("button", { name: "Create draft", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Teamwork reflection" })).toBeVisible();
  expect(stored?.question.competency).toBe("Collaboration");

  await page.getByRole("button", { name: "Edit draft", exact: true }).click();
  form = page.locator("form").last();
  await form.locator("textarea").first().fill("Tell us about a time you helped a teammate succeed.");
  await page.getByRole("button", { name: "Save new revision", exact: true }).click();
  await expect(page.getByText(/Revision 2 · Draft/)).toBeVisible();
  await page.getByRole("button", { name: "Publish revision", exact: true }).click();
  await expect(page.getByText(/Revision 2 · Published/)).toBeVisible();
  expect(updatedRevision).toBe(2);
  expect(publishedRevision).toBe(2);
  await page.getByRole("button", { name: "Create new draft revision", exact: true }).click();
  form = page.locator("form").last();
  await form.locator("textarea").first().fill("Describe how you helped a teammate recover from a setback.");
  await page.getByRole("button", { name: "Save new revision", exact: true }).click();
  await expect(page.getByText(/Revision 3 · Draft/)).toBeVisible();
  await page.getByRole("button", { name: "Publish revision", exact: true }).click();
  await expect(page.getByText(/Revision 3 · Published/)).toBeVisible();
  expect(updatedRevision).toBe(3);
  expect(publishedRevision).toBe(3);
});

test("module can be built from a published bank question without a blank starter", async ({ page }) => {
  await productFixtures(page);
  await page.route("**/v1/modules/bank/questions*", (route) => route.fulfill({ json: [{
    id: ids.module,
    company_id: ids.job,
    title: "Ownership example",
    type: "behavioral",
    tags: ["Ownership"],
    revision: 1,
    published: true,
    current: true,
    shared: false,
    question: { prompt: "Describe a time you took ownership.", format: "long_text", competency: "Ownership" },
  }] }));
  let saved: Record<string, unknown> | undefined;
  await page.route("**/v1/modules", async (route) => {
    if (route.request().method() === "POST") {
      saved = route.request().postDataJSON();
      return route.fulfill({ status: 201, json: { ...saved, id: ids.version, company_id: ids.job, published: false } });
    }
    return route.continue();
  });
  await page.goto("/employer/modules/new?type=behavioral");
  await page.getByRole("checkbox", { name: /Ownership example/ }).check();
  await page.getByRole("button", { name: "Assessment settings", exact: true }).click();
  await page.getByLabel("Module name (required)").fill("Ownership review");
  await page.getByRole("button", { name: "Save draft", exact: true }).click();
  await expect.poll(() => saved).toMatchObject({
    name: "Ownership review",
    type: "behavioral",
    questions: [],
    question_versions: [{ id: ids.module, revision: 1 }],
  });
});

test("coding question bank stores a public sample and private weighted test cases", async ({ page }) => {
  await productFixtures(page);
  let body: Record<string, unknown> | undefined;
  await page.route("**/v1/modules/bank/questions**", async (route) => {
    if (route.request().method() === "POST") {
      body = route.request().postDataJSON();
      return route.fulfill({ status: 201, json: { ...body, id: ids.module, company_id: ids.job, revision: 1, published: false, current: true, shared: false } });
    }
    if (route.request().method() === "GET") return route.fulfill({ json: [] });
    return route.fulfill({ status: 404, json: { detail: "Question route not found" } });
  });
  await page.goto("/employer/modules/questions");
  await page.getByRole("button", { name: "Create question", exact: true }).click();
  const form = page.locator("form").last();
  await form.locator("input").first().fill("Pair sum");
  await form.locator("select").first().selectOption("coding");
  await form.locator("textarea").first().fill("Read an array and target; print the indices as JSON.");
  await form.locator("select").nth(2).selectOption("easy");
  await form.locator("input").nth(2).fill("Problem Solving");
  await form.getByLabel("Sample input", { exact: true }).fill("[1,4,8];12");
  await form.getByLabel("Sample output", { exact: true }).fill("[1,2]");
  await page.getByRole("button", { name: "Add test case", exact: true }).click();
  const testCase = form.getByRole("group", { name: "Test 1", exact: true });
  await testCase.getByLabel("Input", { exact: true }).fill("[2,7,11,15];9");
  await testCase.getByLabel("Expected output", { exact: true }).fill("[0,1]");
  await testCase.getByLabel("Weight", { exact: true }).fill("3");
  await page.getByRole("button", { name: "Create draft", exact: true }).click();
  await expect.poll(() => body).toMatchObject({
    type: "coding",
    question: {
      format: "code",
      difficulty: "easy",
      sample_input: "[1,4,8];12",
      sample_output: "[1,2]",
      test_cases: [{ input: "[2,7,11,15];9", expected_output: "[0,1]", weight: 3 }],
    },
  });
});

test("candidate response length limit is applied by the editor", async ({ page }) => {
  await productFixtures(page);
  await page.route(`**/v1/assessment-attempts/${ids.application}`, (route) =>
    route.fulfill({
      json: {
        id: ids.application,
        instanceId: ids.application,
        stageExecutionId: ids.application,
        status: "in_progress",
        deadline: new Date(Date.now() + 20 * 60000).toISOString(),
        autoSubmitted: false,
        questions: [{
          id: ids.module,
          prompt: "Answer briefly.",
          responseFormat: "short_text",
          maxResponseLength: 8,
          position: 0,
        }],
      },
    }),
  );
  await page.goto(`/candidate/assessments/${ids.application}?attempt=${ids.application}`);
  const answer = page.getByRole("textbox", { name: "Your answer", exact: true });
  await answer.fill("123456789");
  await expect(answer).toHaveValue("12345678");
  await expect(page.getByText("8 / 8 characters")).toBeVisible();
});

test("employer assigns and completes a qualitative review without adding a numeric score", async ({ page }) => {
  await productFixtures(page);
  const reviewerId = ids.job;
  let assignment: unknown;
  let evaluation: unknown;
  await page.route("**/v1/grading/submissions**", (route) =>
    route.fulfill({
      json: {
        data: [{
          id: `${ids.application}:${ids.module}`,
          attemptId: ids.application,
          questionId: ids.module,
          anonymousIdentifier: "04200000-0000-4000-8000-000000000000",
          prompt: "Describe a time you helped a teammate.",
          competency: "Collaboration",
          reviewerGuidance: "Listen for a specific action and outcome.",
          evaluationCriteria: ["Specific context and role", "Outcome supported by evidence"],
          rubric: [{ description: "Explains their contribution", amara: "Collaboration" }],
          stageGraders: [{ id: reviewerId, name: "Reviewer" }],
          qualitative: true,
          response: "I paired with a new teammate and helped them ship their first change.",
          maxPoints: 100,
          gradingStatus: "pending",
        }],
        pagination: { limit: 20, offset: 0, total: 1 },
      },
    }),
  );
  await page.route(`**/v1/assessment-attempts/${ids.application}/questions/${ids.module}/reviewer-assignment`, (route) => {
    assignment = route.request().postDataJSON();
    return route.fulfill({ status: 204 });
  });
  await page.route(`**/v1/assessment-attempts/${ids.application}/evaluation`, (route) => {
    evaluation = route.request().postDataJSON();
    return route.fulfill({ status: 204 });
  });
  await page.goto("/employer/grading");
  await expect(page.getByText("Listen for a specific action and outcome.")).toBeVisible();
  await expect(page.getByText("Outcome supported by evidence")).toBeVisible();
  await page.getByLabel("Grader for this answer").selectOption(reviewerId);
  await page.getByRole("button", { name: "Assign answer", exact: true }).click();
  await expect.poll(() => assignment).toEqual({ reviewerId });
  const finalize = page.getByRole("button", { name: "Finalize review", exact: true });
  await expect(finalize).toBeDisabled();
  await page.getByRole("textbox", { name: "Reviewer observations (required)", exact: true }).fill("The response gives a concrete example of peer support.");
  await expect(finalize).toBeEnabled();
  await finalize.click();
  await expect.poll(() => evaluation).toEqual({
    evidence: [{ questionId: ids.module, notes: "The response gives a concrete example of peer support." }],
  });
});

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
