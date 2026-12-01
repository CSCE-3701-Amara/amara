import { expect, test } from "@playwright/test";

test.skip(
  process.env.AMARA_REAL_PIPELINE !== "1",
  "Run from the isolated PostgreSQL integration harness",
);

const job = "00000000-0000-0000-0000-000000000003";
const application = "00000000-0000-0000-0000-000000000004";

test("a published graph admits a candidate who saves and submits an assessment", async ({
  page,
  context,
  baseURL,
}) => {
  test.setTimeout(120_000);
  page.setDefaultTimeout(12_000);
  await context.addCookies([
    { name: "amara_session", value: "browser-company", url: baseURL! },
  ]);
  await page.goto(`/employer/pipelines/${job}`);
  await page.getByRole("button", { name: "Create graph pipeline" }).click();
  await page.getByRole("button", { name: "Add stage", exact: true }).click();
  await page.getByLabel("Name", { exact: true }).fill("First assessment");
  await page.getByRole("button", { name: "Save graph draft" }).click();
  await expect(page.getByText("Graph saved.")).toBeVisible();
  await page.reload();
  await page.getByRole("button", { name: /^First assessment,/ }).click();
  await expect(page.getByLabel("Name", { exact: true })).toHaveValue(
    "First assessment",
  );
  await expect(
    page.getByRole("button", { name: "Publish graph" }),
  ).toBeDisabled();
  await expect(
    page.getByRole("region", { name: "Pipeline validation" }),
  ).toContainText("opening time");
  await expect(
    page.getByRole("region", { name: "Pipeline validation" }),
  ).toContainText("assessment modules");

  const localDateTime = (offset: number) => {
    const d = new Date(Date.now() + offset);
    return new Date(d.getTime() - d.getTimezoneOffset() * 60_000)
      .toISOString()
      .slice(0, 16);
  };
  await page.getByLabel("Opens at").fill(localDateTime(-60 * 60_000));
  await page.getByLabel("Deadline").fill(localDateTime(24 * 60 * 60_000));
  await page.getByLabel("Browser assessment · Behavioral").check();
  await page.getByLabel("Browser grader", { exact: true }).check();
  for (const name of ["Second assessment", "Third assessment"]) {
    await page.getByRole("button", { name: "Add stage", exact: true }).click();
    await page.getByLabel("Name", { exact: true }).fill(name);
    await page.getByLabel("Opens at").fill(localDateTime(-60 * 60_000));
    await page.getByLabel("Deadline").fill(localDateTime(24 * 60 * 60_000));
    await page.getByLabel("Browser assessment · Behavioral").check();
    await page.getByLabel("Browser grader", { exact: true }).check();
  }
  await page.getByRole("button", { name: /^First assessment,/ }).click();
  for (const name of ["Second assessment", "Third assessment"]) {
    await page.getByLabel("Connect to stage").selectOption({ label: name });
    await page.getByRole("button", { name: "Add connection" }).click();
  }
  await page.getByRole("button", { name: "Save graph draft" }).click();
  await expect(page.getByText("Graph saved.")).toBeVisible();
  await page.reload();
  await page.getByRole("button", { name: /^First assessment,/ }).click();
  await expect(
    page.getByRole("button", {
      name: "Remove connection to Second assessment",
    }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Remove connection to Third assessment" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Publish graph" }).click();
  await page
    .getByRole("button", { name: "Publish pipeline", exact: true })
    .click();
  await expect(page.getByText("Pipeline published.")).toBeVisible();

  await context.addCookies([
    { name: "amara_session", value: "browser-candidate", url: baseURL! },
  ]);
  let instance = "";
  await expect
    .poll(
      async () => {
        const result = await page.request.get(
          `/v1/applications/${application}/assessment-instances`,
        );
        if (!result.ok()) return "";
        const rows = await result.json();
        instance = rows[0]?.id ?? "";
        return instance;
      },
      { timeout: 15_000 },
    )
    .not.toBe("");
  await page.goto(
    `/candidate/assessments/${instance}?state=availability&application=${application}`,
  );
  await page
    .getByRole("button", { name: "Start assessment", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Describe your approach" }),
  ).toBeVisible();
  await page
    .getByLabel("Your answer", { exact: true })
    .fill("A careful approach");
  await expect(page.getByText("All changes saved")).toBeVisible({
    timeout: 10_000,
  });
  await page.reload();
  await expect(page.getByLabel("Your answer", { exact: true })).toHaveValue(
    "A careful approach",
  );
  await page
    .getByRole("button", { name: "Submit assessment", exact: true })
    .click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Submit assessment", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Your answers are saved and locked" }),
  ).toBeVisible();

  await context.addCookies([
    { name: "amara_session", value: "browser-company", url: baseURL! },
  ]);
  await page.goto(`/employer/pipelines/${job}`);
  await page.getByRole("button", { name: "Create editable copy" }).click();
  await page.getByRole("button", { name: "Publish graph" }).click();
  await page
    .getByRole("button", { name: "Publish pipeline", exact: true })
    .click();
  await expect(page.getByText("Pipeline published.")).toBeVisible();
});
