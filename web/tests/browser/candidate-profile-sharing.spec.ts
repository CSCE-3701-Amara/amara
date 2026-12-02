import { expect, test } from "@playwright/test";
import { productFixtures } from "./support/product-fixtures";

const token = "935b4c5d-7322-4f22-8110-6ee22b3f4d45";
const sharedPath = `/shared/candidates/${token}`;
const profile = {
  name: "Mona",
  biography: "Builds web apps",
  yearsOfExperience: 1,
  githubProfile: "https://github.com/mona",
};

test("candidate retries sharing, copies the link, displays its QR code, and stops sharing", async ({
  page,
  context,
  baseURL,
}) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await productFixtures(page);
  await page.route("**/v1/candidates/me", (route) =>
    route.fulfill({ json: { ...profile, email: "private@example.test" } }),
  );
  let attempts = 0;
  await page.route("**/v1/candidates/me/share", (route) => {
    if (route.request().method() === "DELETE") {
      return route.fulfill({ status: 204 });
    }
    expect(route.request().method()).toBe("POST");
    attempts++;
    if (attempts === 1) {
      return route.fulfill({
        status: 500,
        json: { detail: "Sharing is temporarily unavailable." },
      });
    }
    if (attempts === 4) {
      return route.fulfill({
        status: 401,
        json: {
          error: { code: "authentication_required", message: "Authentication is required." },
        },
      });
    }
    return route.fulfill({ json: { token } });
  });

  await page.goto("/candidate/profile");
  const shareProfile = page.getByText("Share profile", { exact: true });
  const sharing = page.locator("details").filter({ has: shareProfile });
  await shareProfile.click();
  await sharing.getByRole("button", { name: "Create link" }).click();
  await expect(sharing.getByRole("alert")).toContainText(
    "Sharing is temporarily unavailable.",
  );
  const shareLink = sharing.getByRole("textbox", { name: "Shareable link" });
  await expect(shareLink).toHaveCount(0);

  await sharing.getByRole("button", { name: "Try again" }).click();
  const url = new URL(sharedPath, baseURL).href;
  await expect(shareLink).toHaveValue(url);
  await sharing.getByRole("button", { name: "Copy link" }).click();
  await expect(page.getByText("Link copied.", { exact: true })).toBeVisible();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(url);

  await sharing.getByRole("button", { name: "Create QR code" }).click();
  await expect(sharing.getByRole("img", { name: "Shared profile QR code" })).toBeVisible();
  await expect(shareLink).toHaveValue(url);

  await sharing.getByRole("button", { name: "Stop sharing" }).click();
  await expect(sharing.getByRole("status")).toContainText("Sharing stopped.");
  await expect(shareLink).toHaveCount(0);
  await expect(sharing.getByRole("img", { name: "Shared profile QR code" })).toHaveCount(0);

  await sharing.getByRole("button", { name: "Create link" }).click();
  await expect(sharing.getByRole("alert")).toContainText("Authentication is required.");
  await expect(sharing.getByRole("link", { name: "Sign in again" })).toHaveAttribute("href", "/login");
  await expect(shareLink).toHaveCount(0);
});

test("a guest can open an active share and sees a message when it becomes unavailable", async ({
  page,
}) => {
  let active = true;
  await page.route(`**/v1/candidates/shared/${token}/documents`, (route) => route.fulfill({ json: { data: [] } }));
  await page.route(`**/v1/candidates/shared/${token}`, (route) =>
    active ? route.fulfill({ json: profile }) : route.fulfill({ status: 404 }),
  );

  await page.goto(sharedPath);
  await expect(page.getByRole("heading", { name: "Mona" })).toBeVisible();
  await expect(page.getByText("Builds web apps")).toBeVisible();
  await expect(page.getByText("1 year of experience")).toBeVisible();
  await expect(page.getByRole("link", { name: "GitHub" })).toHaveAttribute(
    "href",
    profile.githubProfile,
  );
  await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", "noindex, nofollow");

  active = false;
  await page.reload();
  await expect(page.getByRole("heading", { name: "This shared profile is unavailable" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Mona" })).toHaveCount(0);
});

test("candidate uploads are public without privacy controls and visible to profile guests", async ({ page }) => {
  await productFixtures(page);
  await page.route("**/v1/candidates/me", (route) => route.fulfill({ json: { ...profile, id: "10000000-0000-0000-0000-000000000002", email: "candidate@example.test" } }));
  const documentId = "10000000-0000-0000-0000-000000000010";
  const documents = { data: [{ id: documentId, filename: "resume.pdf", mediaType: "application/pdf", sizeBytes: 100, uploadedAt: "2026-12-01T00:00:00Z", visibility: "public" }] };
  await page.route("**/v1/auth/documents", (route) => route.fulfill({ json: documents }));
  await page.goto("/candidate/profile");
  await expect(page.getByText("Your uploaded documents are public and anyone can download them.", { exact: false })).toBeVisible();
  const panel = page.getByRole("region", { name: "Supporting documents", exact: true });
  await expect(panel.getByRole("combobox")).toHaveCount(0);
  await expect(panel.getByRole("link", { name: "Download", exact: true })).toBeVisible();
  await page.route(`**/v1/candidates/shared/${token}`, (route) => route.fulfill({ json: profile }));
  await page.route(`**/v1/candidates/shared/${token}/documents`, (route) => route.fulfill({ json: documents }));
  await page.goto(sharedPath);
  await expect(page.getByRole("link", { name: "resume.pdf", exact: true })).toHaveAttribute("href", `/v1/candidates/shared/${token}/documents/${documentId}`);
  await expect(page.getByRole("button", { name: "Delete", exact: true })).toHaveCount(0);
});
