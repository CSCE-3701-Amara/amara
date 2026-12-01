import { expect, test } from "@playwright/test";
import { ids, productFixtures } from "./support/product-fixtures";

type Event = { id: string; kind: string; occurredAt: string; pasteSize?: number };

for (const variant of ["", "/coding"]) {
  test(`assessment telemetry is consented and retries safely ${variant || "mixed"}`, async ({
    context,
    page,
  }) => {
    await productFixtures(page);
    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    const path = `**/v1/assessment-attempts/${ids.application}`;
    await page.route(path, (route) =>
      route.fulfill({
        json: {
          id: ids.application,
          instanceId: ids.application,
          status: "in_progress",
          deadline: new Date(Date.now() + 60_000).toISOString(),
          savedResponses: {},
          questions: [
            { id: ids.module, prompt: "Print input", responseFormat: "code" },
          ],
        },
      }),
    );
    let consent = false;
    await page.route(`${path}/ide-telemetry/consent`, (route) => {
      if (route.request().method() === "GET") {
        return route.fulfill({ json: { enabled: consent, noticeVersion: 2 } });
      }
      consent = route.request().postDataJSON().enabled;
      return route.fulfill({ status: 204 });
    });
    const deliveries: Event[][] = [];
    await page.route(`${path}/ide-telemetry/events`, (route) => {
      deliveries.push(route.request().postDataJSON().events);
      if (deliveries.length === 1) return route.abort("internetdisconnected");
      return route.fulfill({ status: 204 });
    });

    await page.goto(`/candidate/assessments/${ids.application}${variant}`);
    const editor = page.getByRole("textbox", { name: "Your answer", exact: true });
    await editor.press("a");
    const allow = page.getByRole("button", { name: "Allow telemetry" });
    await expect(allow).toBeVisible();
    expect(deliveries).toEqual([]);
    await allow.click();
    await expect(page.getByRole("button", { name: "Turn off and delete telemetry" })).toBeVisible();

    await editor.press("b");
    await expect.poll(() => deliveries.length).toBeGreaterThanOrEqual(2);
    expect(deliveries[0][0]).toEqual(deliveries[1][0]);
    expect(deliveries[0][0]).toEqual({
      id: expect.any(String),
      kind: "keystroke",
      occurredAt: expect.any(String),
    });

    await page.evaluate(() => navigator.clipboard.writeText("clipboard text"));
    await editor.press("ControlOrMeta+v");
    await expect.poll(() => deliveries.flat().find((event) => event.kind === "paste")).toEqual({
      id: expect.any(String),
      kind: "paste",
      occurredAt: expect.any(String),
      pasteSize: 14,
    });

    await page.evaluate(() => {
      let focused = document.hasFocus();
      Object.defineProperty(document, "hasFocus", { value: () => focused });
      focused = false;
      window.dispatchEvent(new Event("blur"));
      document.dispatchEvent(new Event("visibilitychange"));
      focused = true;
      window.dispatchEvent(new Event("focus"));
      document.dispatchEvent(new Event("visibilitychange"));
    });
    await expect.poll(() => deliveries.flat().filter((event) => event.kind.startsWith("focus_")).map((event) => event.kind)).toEqual([
      "focus_loss",
      "focus_return",
    ]);

    await page.getByRole("button", { name: "Turn off and delete telemetry" }).click();
    await expect(allow).toBeVisible();
    expect(consent).toBe(false);
  });
}

test("company reviewer can inspect evidence and mark it reviewed", async ({ page }) => {
  await productFixtures(page);
  let reviewedAt: string | null = null;
  let reviewed = "";
  await page.route("**/v1/assessment-integrity-reviews", (route) =>
    route.fulfill({
      json: [{
        attemptId: ids.application,
        score: 80,
        reviewedAt,
        evidence: [
          { kind: "paste", occurredAt: "2026-12-01T01:00:09Z", pasteSize: 1500 },
          { kind: "focus_loss", occurredAt: "2026-12-01T01:00:00Z" },
        ],
      }],
    }),
  );
  await page.route("**/v1/assessment-integrity-reviews/*/review", (route) => {
    reviewed = new URL(route.request().url()).pathname.split("/").at(-2) || "";
    reviewedAt = "2026-12-01T01:05:00Z";
    return route.fulfill({ status: 204 });
  });
  await page.goto("/employer/assessments");
  await page.getByText("80/100 · Review required").click();
  await expect(page.getByText("Paste size: 1500 UTF-16 code units")).toBeVisible();
  await expect(page.getByText("Assessment lost focus")).toBeVisible();
  await page.getByRole("button", { name: "Mark reviewed" }).click();
  await expect(page.getByText("80/100 · Reviewed")).toBeVisible();
  expect(reviewed).toBe(ids.application);
});
