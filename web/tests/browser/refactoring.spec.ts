import { expect, test } from "@playwright/test";
import { ids, productFixtures } from "./support/product-fixtures";

test("pipeline designer loads graph data without the legacy stage endpoint", async ({
  page,
}) => {
  await productFixtures(page);
  const reads = new Map<string, number>();
  page.on("requestfinished", (request) => {
    if (request.method() !== "GET") return;
    const path = new URL(request.url()).pathname;
    reads.set(path, (reads.get(path) || 0) + 1);
  });
  await page.goto(`/employer/pipelines/${ids.job}`);
  await expect(
    page.getByRole("button", { name: /^English check, 0 incoming/ }),
  ).toBeVisible();
  await expect
    .poll(() => ({
      pipeline: reads.get(`/v1/jobs/${ids.job}/pipeline`) || 0,
      graph: reads.get(`/v1/pipeline-versions/${ids.version}/graph`) || 0,
      stages: reads.get(`/v1/pipeline-versions/${ids.version}/stages`) || 0,
      modules: reads.get("/v1/modules") || 0,
    }))
    .toEqual({ pipeline: 1, graph: 1, stages: 0, modules: 1 });
  await expect(
    page.getByText("Legacy stage editor", { exact: true }),
  ).toHaveCount(0);
});

test("a malformed API error still provides readable recovery", async ({
  page,
}) => {
  await productFixtures(page);
  await page.route("**/v1/jobs", (route) =>
    route.fulfill({
      status: 500,
      json: {
        detail: { private: "unexpected object" },
        code: ["invalid"],
        error: { message: 42 },
      },
    }),
  );
  await page.goto("/employer/jobs");
  const alert = page.locator("main").getByRole("alert");
  await expect(alert).toContainText(
    "We couldn’t complete your request. Please try again.",
  );
  await expect(alert).not.toContainText("[object Object]");
  await expect(
    alert.getByRole("button", { name: "Try again", exact: true }),
  ).toBeVisible();
});

test("blank decision reasons are described and focused", async ({ page }) => {
  await productFixtures(page);
  await page.goto(`/employer/pipelines/${ids.job}/candidates`);
  await page.getByRole("checkbox").first().check();
  await page.getByRole("button", { name: "Pass", exact: true }).click();
  const dialog = page.getByRole("dialog");
  const reason = dialog.getByRole("textbox", {
    name: "Decision reason",
    exact: true,
  });
  await reason.fill("   ");
  await dialog
    .getByRole("button", { name: "Confirm decision", exact: true })
    .click();
  await expect(reason).toBeFocused();
  await expect(reason).toHaveAttribute("aria-invalid", "true");
  await expect(reason).toHaveAccessibleDescription(
    "Enter a reason to continue.",
  );
});

test("late camera permission is released after leaving the video question", async ({
  page,
}) => {
  await productFixtures(page);
  await page.route(`**/v1/assessment-attempts/${ids.application}`, (route) =>
    route.fulfill({
      json: {
        id: ids.application,
        instanceId: ids.application,
        stageExecutionId: ids.application,
        status: "in_progress",
        deadline: "2027-01-01T00:00:00Z",
        autoSubmitted: false,
        questions: [
          {
            id: ids.module,
            prompt: "Describe your approach",
            responseFormat: "video",
            position: 0,
          },
          {
            id: ids.job,
            prompt: "Second prompt",
            responseFormat: "video",
            position: 1,
          },
        ],
      },
    }),
  );
  await page.addInitScript(() => {
    let resolvePermission: ((stream: MediaStream) => void) | undefined;
    let requests = 0,
      stops = 0;
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: () => {
          requests += 1;
          return new Promise<MediaStream>((resolve) => {
            resolvePermission = resolve;
          });
        },
      },
    });
    // The stream is never attached: it must be stopped when the stale request resolves.
    const stream = {
      getTracks: () => [
        {
          stop: () => {
            stops += 1;
          },
        },
      ],
    } as unknown as MediaStream;
    Object.defineProperty(window, "cameraProbe", {
      value: {
        resolve: () => resolvePermission?.(stream),
        requests: () => requests,
        stops: () => stops,
      },
    });
  });
  await page.goto(`/candidate/assessments/${ids.application}/video`);
  const record = page.getByRole("button", { name: "Record", exact: true });
  await record.click();
  await expect(record).toBeDisabled();
  await page.getByRole("button", { name: "Next question", exact: true }).click();
  await page.evaluate(() => {
    const probe = Reflect.get(window, "cameraProbe") as { resolve: () => void };
    probe.resolve();
  });
  await expect
    .poll(() =>
      page.evaluate(() => {
        const probe = Reflect.get(window, "cameraProbe") as {
          requests: () => number;
          stops: () => number;
        };
        return { requests: probe.requests(), stops: probe.stops() };
      }),
    )
    .toEqual({ requests: 1, stops: 1 });
  await expect(
    page.getByRole("button", { name: "Record", exact: true }),
  ).toBeEnabled();
});
