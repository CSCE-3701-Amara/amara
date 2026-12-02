import { expect, test } from "@playwright/test";
import { ids, posting, productFixtures } from "./support/product-fixtures";

test("feed links align across optional dates and wrapping tags", async ({ page }) => {
  await productFixtures(page);
  await page.route("**/v1/jobs/feed?*", (route) => route.fulfill({ json: {
    items: [
      { ...posting, id: ids.job, company_name: "Acme", application_opening: null, tags: [] },
      { ...posting, id: ids.module, title: "Another opportunity", company_name: "Acme", tags: Array.from({ length: 12 }, (_, i) => `Specialization ${i}`) },
    ], next_cursor: "",
  } }));
  await page.goto("/candidate/dashboard");
  const links = page.getByRole("link", { name: "View opportunity", exact: true });
  await expect(links).toHaveCount(2);
  const first = await links.nth(0).boundingBox();
  const second = await links.nth(1).boundingBox();
  expect(first).not.toBeNull();
  expect(second).not.toBeNull();
  expect(Math.abs(first!.x - second!.x)).toBeLessThan(1);
  await page.setViewportSize({ width: 390, height: 844 });
  for (const link of await links.all()) {
    await expect(link).toBeVisible();
    const box = await link.boundingBox();
    expect(box!.x + box!.width).toBeLessThanOrEqual(390);
  }
});

test("employer uploads with selected privacy and changes existing document privacy", async ({ page }) => {
  await productFixtures(page);
  let visibility = "company_only";
  let uploaded = "";
  await page.route("**/v1/auth/documents", async (route) => {
    if (route.request().method() === "POST") {
      uploaded = route.request().postDataBuffer()?.toString() || "";
      return route.fulfill({ status: 201, json: { id: ids.job } });
    }
    return route.fulfill({ json: { data: [{ id: ids.job, filename: "company.pdf", mediaType: "application/pdf", sizeBytes: 100, uploadedAt: "2026-12-01T00:00:00Z", visibility }] } });
  });
  await page.route(`**/v1/auth/documents/${ids.job}`, async (route) => {
    visibility = route.request().postDataJSON().visibility;
    return route.fulfill({ json: { id: ids.job, visibility } });
  });
  await page.goto("/employer/profile");
  await expect(page.getByText("Only you can access your documents.")).toHaveCount(0);
  const privacy = page.getByLabel("Privacy for company.pdf");
  await expect(privacy).toHaveValue("company_only");
  await privacy.selectOption("company_and_interviewers");
  await expect(privacy).toHaveValue("company_and_interviewers");
  await privacy.selectOption("public");
  await expect(privacy).toHaveValue("public");
  await page.getByLabel("PDF or DOCX file", { exact: true }).setInputFiles({ name: "new.pdf", mimeType: "application/pdf", buffer: Buffer.from("%PDF-test\n%%EOF") });
  await page.getByRole("combobox", { name: "Document privacy", exact: true }).selectOption("company_and_interviewers");
  await page.getByRole("button", { name: "Upload document", exact: true }).click();
  await expect(page.getByText("Document uploaded.", { exact: true })).toBeVisible();
  expect(uploaded).toContain('name="visibility"');
  expect(uploaded).toContain("company_and_interviewers");
});

test("confirmed interviews expose Google Meet to candidates and employers", async ({ page }) => {
  await productFixtures(page);
  const interview = { id: ids.interview, status: "confirmed", joinUrl: "https://meet.google.com/abc-defg-hij", provider: "google_meet", calendarReady: true, scheduledStartAt: "2030-12-03T10:00:00Z", scheduledEndAt: "2030-12-03T10:30:00Z", rescheduleCount: 0 };
  await page.route(`**/v1/interviews/${ids.interview}`, (route) => route.fulfill({ json: interview }));
  await page.route("**/v1/interviews?*", (route) => route.fulfill({ json: { data: [interview], pagination: { total: 1, limit: 20, offset: 0 } } }));
  await page.route("**/v1/google-calendar/status", (route) => route.fulfill({ json: { configured: true, connected: true, email: "host@example.test" } }));
  await page.goto(`/candidate/interviews/${ids.interview}`);
  await expect(page.getByRole("link", { name: "Join interview", exact: true })).toHaveAttribute("href", interview.joinUrl);
  await page.goto("/employer/interviews");
  await expect(page.getByRole("link", { name: "Join meeting", exact: true })).toHaveAttribute("href", interview.joinUrl);
  await page.getByRole("button", { name: `Interview ${ids.interview.slice(0, 8)}`, exact: true }).click();
  await expect(page.getByRole("link", { name: "Join Google Meet", exact: true })).toHaveAttribute("href", interview.joinUrl);
});
