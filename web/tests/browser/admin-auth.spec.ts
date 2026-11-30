import { expect, test } from "@playwright/test";
import { productFixtures } from "./support/product-fixtures";

test("administrator signs in with email MFA, resumes the session, and signs out", async ({ page, context, baseURL }) => {
  await productFixtures(page);
  const identity = {
    user: { id: "admin-id", email: "admin@example.com", role: "system_admin" },
    session: { expiresAt: new Date(Date.now() + 3600_000).toISOString() },
  };
  await page.route("**/v1/auth/sessions", async (route) => {
    const input = route.request().postDataJSON();
    expect(input.email).toBe(identity.user.email);
    expect(input.password).toBe("test-password");
    if (!input.mfaCode)
      return route.fulfill({ status: 403, json: { code: "email_mfa_required" } });
    expect(input.mfaCode).toBe("123456");
    await route.fulfill({
      json: identity,
      headers: { "Set-Cookie": "amara_session=admin-session; Path=/; HttpOnly; SameSite=Lax" },
    });
  });
  await page.route("**/v1/auth/sessions/current", async (route) => {
    if (route.request().method() === "DELETE") {
      return route.fulfill({
        status: 204,
        headers: { "Set-Cookie": "amara_session=; Path=/; Max-Age=0; HttpOnly" },
      });
    }
    if (!(await route.request().allHeaders()).cookie?.includes("amara_session=admin-session"))
      return route.fulfill({ status: 401, json: {} });
    await route.fulfill({ json: identity });
  });

  await page.goto("/login");
  await page.getByLabel("Email", { exact: true }).fill(identity.user.email);
  await page.getByLabel("Password", { exact: true }).fill("test-password");
  await page.getByRole("button", { name: "Log in to amara", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Verify your sign-in" })).toBeVisible();
  expect(await context.cookies(baseURL)).toEqual([]);
  await page.getByLabel("Multi-factor code", { exact: true }).fill("123456");
  await page.getByRole("button", { name: "Verify and sign in", exact: true }).click();
  await expect(page).toHaveURL("/admin/dashboard");
  await expect(page.getByRole("heading", { name: "Company registration review" })).toBeVisible();

  await page.goto("/login");
  await expect(page).toHaveURL("/admin/dashboard");
  await page.getByRole("button", { name: "Log out", exact: true }).click();
  await expect(page).toHaveURL("/login");
  expect(await context.cookies(baseURL)).toEqual([]);
  await page.goto("/admin/accounts");
  await expect(page).toHaveURL("/login");
});

for (const [identity, destination] of [
  ["signed-out", "/login"],
  ["expired-admin", "/login"],
  ["candidate", "/candidate/dashboard"],
] as const) {
  test(`direct admin navigation redirects the ${identity} visitor before loading admin data`, async ({ page, context, baseURL }) => {
    await productFixtures(page);
    let adminRequests = 0;
    await page.route("**/v1/admin/**", (route) => {
      adminRequests++;
      return route.fulfill({ status: 403, json: {} });
    });
    if (identity !== "signed-out") {
      await context.addCookies([{ name: "amara_session", value: "test-session", url: baseURL!, httpOnly: true }]);
    }
    await page.route("**/v1/auth/sessions/current", (route) => {
      if (identity === "signed-out") return route.fulfill({ status: 401, json: {} });
      return route.fulfill({
        json: {
          user: { id: "test-id", role: identity === "candidate" ? "candidate" : "system_admin" },
          session: { expiresAt: new Date(Date.now() + (identity === "candidate" ? 3600_000 : -3600_000)).toISOString() },
        },
      });
    });

    await page.goto("/admin/accounts");
    await expect(page).toHaveURL(destination);
    await expect(page.getByRole("link", { name: "Company registrations" })).toHaveCount(0);
    expect(adminRequests).toBe(0);
  });
}
