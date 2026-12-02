import { expect, test } from "@playwright/test";
import { productFixtures } from "./support/product-fixtures";

test("interviewers use the emailed sign-in code without mandatory authenticator setup", async ({ page, context }) => {
  await productFixtures(page);
  const identity = { user: { id: "interviewer-id", email: "interviewer@example.test", role: "interviewer" }, session: { expiresAt: "2027-01-01T00:00:00Z" } };
  await page.route("**/v1/auth/sessions/current", (route) => route.fulfill({ json: identity }));
  let requests = 0;
  await page.route("**/v1/auth/sessions", (route) => {
    requests++;
    const input = route.request().postDataJSON();
    expect(input.email).toBe("interviewer@example.test");
    expect(input.password).toBe("interviewer-password");
    if (!input.mfaCode) return route.fulfill({ status: 403, json: { code: "email_mfa_required" } });
    if (input.mfaCode !== "123456") return route.fulfill({ status: 401, json: { code: "invalid_mfa_code" } });
    return route.fulfill({ json: identity, headers: { "Set-Cookie": "amara_session=interviewer-email-mfa; Path=/; HttpOnly; SameSite=Lax" } });
  });
  await page.goto("/login?account=interviewer");
  await page.getByLabel("Email", { exact: true }).fill("interviewer@example.test");
  await page.getByLabel("Password", { exact: true }).fill("interviewer-password");
  await page.getByRole("button", { name: "Log in to amara", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Verify your sign-in", exact: true })).toBeVisible();
  await expect(page.getByText("Enter the six-digit code sent to your email.", { exact: false })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Set up an authenticator", exact: true })).toHaveCount(0);
  expect((await context.cookies()).some((cookie) => cookie.name === "amara_session")).toBe(false);
  await page.getByLabel("Multi-factor code", { exact: true }).fill("000000");
  await page.getByRole("button", { name: "Verify and sign in", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Try your code again", exact: true })).toBeVisible();
  await page.getByLabel("Multi-factor code", { exact: true }).fill("123456");
  await page.getByRole("button", { name: "Verify and sign in", exact: true }).click();
  await expect(page).toHaveURL(/\/interviewer\/interviews$/);
  expect(requests).toBe(3);
});
