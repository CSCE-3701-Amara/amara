import { expect, test, type Page } from "@playwright/test";

// Auth navigation now opens connected workspaces; keep these tests isolated.
test.beforeEach(async ({ page }) => {
  await page.route("**/v1/jobs**", (route) =>
    route.fulfill({ json: { items: [] } }),
  );
});

async function credentials(page: Page) {
  await page.getByLabel("Email", { exact: true }).fill("candidate@example.com");
  await page
    .getByLabel("Password", { exact: true })
    .fill("correct-horse-battery");
}

test("native validation prevents empty or invalid sign-in requests", async ({
  page,
}) => {
  let calls = 0;
  await page.route("**/v1/auth/sessions", (route) => {
    calls++;
    return route.fulfill({ status: 500, json: {} });
  });
  await page.goto("/login");
  await page.getByRole("button", { name: "Log in to amara" }).click();
  await expect(page.getByLabel("Email", { exact: true })).toBeFocused();
  await page.getByLabel("Email", { exact: true }).fill("invalid-email");
  await page.getByRole("button", { name: "Log in to amara" }).click();
  expect(calls).toBe(0);
});

test("self-serve password reset requests a generic email and redeems the code", async ({
  page,
}) => {
  const code = "b".repeat(64);
  let requestCount = 0;
  await page.route("**/v1/auth/password-reset-requests", async (route) => {
    requestCount++;
    expect(route.request().postDataJSON()).toEqual({
      email: "candidate@example.com",
    });
    await route.fulfill({
      status: 202,
      json: {
        message:
          "If an account exists for that email, password reset instructions will be sent.",
      },
    });
  });
  await page.route("**/v1/auth/credential-verifications", async (route) => {
    expect(route.request().postDataJSON()).toEqual({
      code,
      newPassword: "new-correct-horse",
    });
    await route.fulfill({ status: 204 });
  });

  await page.goto("/login");
  await page.getByLabel("Email", { exact: true }).fill("candidate@example.com");
  await page.getByRole("button", { name: "Forgot password?" }).click();
  await page.getByRole("button", { name: "Send reset instructions" }).click();
  await expect(page.getByRole("heading", { name: "Check your email" })).toBeVisible();
  await expect(
    page.getByText(
      "If an account exists for that email, password reset instructions will be sent.",
    ),
  ).toBeVisible();
  expect(requestCount).toBe(1);

  await expect(page.getByLabel("Password reset code")).toBeVisible();
  await expect(page.getByLabel("New password", { exact: true })).toBeVisible();
  await page.getByLabel("Password reset code").fill(code);
  await page.getByLabel("New password", { exact: true }).fill("new-correct-horse");
  await page.getByRole("button", { name: "Update password" }).click();
  await expect(page.getByRole("heading", { name: "Password updated" })).toBeVisible();
  await page.getByRole("button", { name: "Continue to sign-in" }).click();
  await expect(page).toHaveURL(/\/login$/);
  await expect(page.getByRole("button", { name: "Log in to amara" })).toBeVisible();
});

for (const accountQuery of ["", "?account=company", "?account=interviewer"]) {
  test(`password reset returns to sign-in on the same URL ${accountQuery}`, async ({ page }) => {
    await page.route("**/v1/auth/password-reset-requests", (route) =>
      route.fulfill({ status: 202, json: {} }),
    );
    await page.goto(`/login${accountQuery}`);
    await page.getByLabel("Email", { exact: true }).fill("candidate@example.com");
    await page.getByRole("button", { name: "Forgot password?" }).click();
    await page.getByRole("button", { name: "Back to sign-in" }).click();
    await expect(page.getByRole("button", { name: "Log in to amara" })).toBeVisible();

    await page.getByRole("button", { name: "Forgot password?" }).click();
    await page.getByRole("button", { name: "Send reset instructions" }).click();
    await expect(page.getByLabel("Password reset code")).toBeVisible();
    await page.getByRole("button", { name: "Update password" }).click();
    await page.getByRole("link", { name: "Back to sign-in" }).click();
    await expect(page).toHaveURL(`/login${accountQuery}`);
    await expect(page.getByRole("button", { name: "Log in to amara" })).toBeVisible();
    await expect(page.getByRole("main").getByRole("alert")).toHaveCount(0);
  });
}

test("direct password reset returns to the sign-in route", async ({ page }) => {
  await page.goto("/reset-password");
  await page.getByRole("link", { name: "Back to sign-in" }).click();
  await expect(page).toHaveURL("/login");
  await expect(page.getByRole("button", { name: "Log in to amara" })).toBeVisible();
});

test("password reset remains available directly and allows retrying a rejected code", async ({
  page,
}) => {
  const code = "c".repeat(64);
  let attempts = 0;
  await page.route("**/v1/auth/credential-verifications", async (route) => {
    attempts++;
    expect(route.request().postDataJSON()).toEqual({
      code: attempts === 1 ? "b".repeat(64) : code,
      newPassword: "new-correct-horse",
    });
    await route.fulfill(
      attempts === 1
        ? {
            status: 400,
            json: {
              code: "invalid_credential_code",
              detail: "This reset code is invalid or expired.",
            },
          }
        : { status: 204 },
    );
  });

  await page.goto("/reset-password");
  await page.getByRole("button", { name: "Update password" }).click();
  await expect(page.getByLabel("Password reset code")).toBeFocused();
  expect(attempts).toBe(0);

  await page.getByLabel("Password reset code").fill("b".repeat(64));
  await page.getByLabel("New password", { exact: true }).fill("new-correct-horse");
  await page.getByRole("button", { name: "Update password" }).click();
  await expect(page.getByText("This reset code is invalid or expired.")).toBeVisible();
  await expect(page.getByLabel("Password reset code")).toBeFocused();
  await page.getByLabel("Password reset code").fill(code);
  await page.getByRole("button", { name: "Update password" }).click();
  await expect(page.getByRole("heading", { name: "Password updated" })).toBeVisible();
  expect(attempts).toBe(2);
});

for (const [role, destination] of [
  ["candidate", "/candidate/dashboard"],
  ["company_representative", "/employer/jobs"],
]) {
  test(`successful ${role} login follows the server role`, async ({ page }) => {
    await page.route("**/v1/auth/sessions", async (route) => {
      expect(route.request().postDataJSON()).toEqual({
        email: "candidate@example.com",
        password: "correct-horse-battery",
      });
      await route.fulfill({
        json: {
          user: { id: "123", email: "candidate@example.com", role },
          session: { expiresAt: "2027-01-01T00:00:00Z" },
        },
      });
    });
    await page.goto("/login");
    await credentials(page);
    await page.getByRole("button", { name: "Log in to amara" }).click();
    await expect(page).toHaveURL(new RegExp(`${destination}$`));
    expect(await page.evaluate(() => ({ ...localStorage }))).toEqual({});
  });
}

test("MFA retains credentials in memory, retries a rejected code, and then navigates", async ({
  page,
}) => {
  const requests: Record<string, string>[] = [];
  await page.route("**/v1/auth/sessions", async (route) => {
    const body = route.request().postDataJSON();
    requests.push(body);
    if (!body.mfaCode)
      return route.fulfill({ status: 403, json: { code: "mfa_required" } });
    if (body.mfaCode === "000000")
      return route.fulfill({ status: 401, json: { code: "invalid_mfa_code" } });
    return route.fulfill({
      json: {
        user: { role: "candidate" },
        session: { expiresAt: "2027-01-01T00:00:00Z" },
      },
    });
  });
  await page.goto("/login");
  await credentials(page);
  await page.getByRole("button", { name: "Log in to amara" }).click();
  await expect(
    page.getByRole("heading", { name: "Verify your sign-in" }),
  ).toBeVisible();
  await page.getByLabel("Multi-factor code").fill("000000");
  await page.getByRole("button", { name: "Verify and sign in" }).click();
  await expect(
    page.getByRole("heading", { name: "Try your code again" }),
  ).toBeVisible();
  await page.getByLabel("Multi-factor code").fill("123456");
  await page.getByRole("button", { name: "Verify and sign in" }).click();
  await expect(page).toHaveURL(/candidate\/dashboard$/);
  expect(requests).toHaveLength(3);
  expect(requests[2]).toEqual({
    email: "candidate@example.com",
    password: "correct-horse-battery",
    mfaCode: "123456",
  });
});

for (const [code, status, title] of [
  ["invalid_credentials", 401, "Check your sign-in details"],
  ["login_rate_limited", 429, "Too many sign-in attempts"],
] as const) {
  test(`renders the ${code} frame from the server response`, async ({
    page,
  }) => {
    await page.route("**/v1/auth/sessions", (route) =>
      route.fulfill({
        status,
        json: { code },
        headers: { "Retry-After": "60" },
      }),
    );
    await page.goto("/login");
    await credentials(page);
    await page.getByRole("button", { name: "Log in to amara" }).click();
    await expect(page.getByRole("heading", { name: title })).toBeVisible();
    await page.getByRole("button", { name: "Back to sign-in" }).click();
    await expect(page.getByLabel("Email", { exact: true })).toHaveValue(
      "candidate@example.com",
    );
  });
}

for (const company of [false, true]) {
  test(`${company ? "company" : "candidate"} registration only shows pending after server success`, async ({
    page,
  }) => {
    let calls = 0;
    await page.route(
      `**/v1/auth/${company ? "company-registrations" : "registrations"}`,
      (route) => {
        const body = route.request().postDataJSON();
        if (company)
          expect(body).toMatchObject({
            companyName: "Acme",
            registrationNumber: "123456",
            requesterName: "Nadia Khoury",
          });
        else
          expect(body).toMatchObject({
            firstName: "Aya",
            lastName: "Ali",
            accountType: "candidate",
          });
        calls++;
        return calls === 1
          ? route.fulfill({
              status: 503,
              json: {
                code: "registration_unavailable",
                detail: "Account registration is temporarily unavailable.",
              },
            })
          : route.fulfill({
              status: 201,
              json: {
                status: company ? "pending_review" : "pending_verification",
              },
            });
      },
    );
    await page.goto(company ? "/register?account=company" : "/register");
    await credentials(page);
    await page
      .getByLabel(company ? "Company name" : "First name", { exact: true })
      .fill(company ? "Acme" : "Aya");
    await page
      .getByLabel(company ? "Tax registration number" : "Last name", {
        exact: true,
      })
      .fill(company ? "123456" : "Ali");
    if (company)
      await page
        .getByLabel("Requester name (optional)", { exact: true })
        .fill("Nadia Khoury");
    await page
      .getByRole("button", { name: "Create account", exact: true })
      .click();
    await expect(page.locator("main").getByRole("alert")).toHaveText(
      "Account registration is temporarily unavailable.",
    );
    await page
      .getByRole("button", { name: "Create account", exact: true })
      .click();
    await expect(
      page.getByRole("heading", {
        name: company ? "Registration under review" : "Verification pending",
      }),
    ).toBeVisible();
    if (company) {
      await expect(
        page.getByText(
          "Your company registration was received. Sign-in is available after approval.",
        ),
      ).toBeVisible();
      await page.getByRole("button", { name: "Back to company sign-in" }).click();
      await expect(page).toHaveURL(/\/login\?account=company$/);
    }
  });
}

test("candidate registration verifies by emailed code, preserves input on failure, and opens sign-in", async ({
  page,
}) => {
  const code = "a".repeat(64);
  await page.route("**/v1/auth/registrations", (route) =>
    route.fulfill({
      status: 201,
      json: {
        id: "candidate-1",
        accountType: "candidate",
        email: "candidate@example.com",
        status: "pending_verification",
        createdAt: "2026-11-07T00:00:00Z",
      },
    }),
  );
  let requests = 0;
  await page.route("**/v1/auth/verifications", (route) => {
    requests++;
    expect(route.request().postDataJSON()).toEqual({
      email: "candidate@example.com",
      code,
    });
    return requests === 1
      ? route.fulfill({
          status: 422,
          json: {
            code: "invalid_verification_code",
            detail: "Invalid or expired code.",
          },
        })
      : route.fulfill({
          json: {
            id: "candidate-1",
            accountType: "candidate",
            email: "candidate@example.com",
            status: "active",
            createdAt: "2026-11-07T00:00:00Z",
          },
        });
  });
  await page.goto("/register");
  await credentials(page);
  await page.getByLabel("First name").fill("Aya");
  await page.getByLabel("Last name").fill("Ali");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(
    page.getByRole("heading", { name: "Verification pending" }),
  ).toBeVisible();
  await expect(page.getByLabel("Email", { exact: true })).toHaveValue(
    "candidate@example.com",
  );
  await page.getByLabel("Verification code").fill(` ${code} `);
  await page.getByRole("button", { name: "Verify account" }).click();
  await expect(page.locator("main").getByRole("alert")).toHaveText(
    "Invalid or expired code.",
  );
  await expect(page.getByLabel("Verification code")).toHaveValue(` ${code} `);
  await page.getByRole("button", { name: "Verify account" }).click();
  await expect(
    page.getByRole("heading", { name: "Account verified" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Continue to sign-in" }).click();
  await expect(page).toHaveURL(/\/login$/);
  expect(requests).toBe(2);
});

test("direct verification state accepts a candidate email and rejects malformed codes locally", async ({
  page,
}) => {
  let requests = 0;
  await page.route("**/v1/auth/verifications", (route) => {
    requests++;
    return route.fulfill({ status: 500, json: {} });
  });
  await page.goto("/register?state=verification-pending");
  await page.getByLabel("Email", { exact: true }).fill("candidate@example.com");
  await page.getByRole("button", { name: "Verify account" }).click();
  await expect(page.locator("main").getByRole("alert")).toHaveText(
    "Paste the code from your AMARA verification email.",
  );
  await page.getByLabel("Verification code").fill("short");
  await page.getByRole("button", { name: "Verify account" }).click();
  await expect(page.locator("main").getByRole("alert")).toHaveText(
    "Enter the full 64-character code from your verification email.",
  );
  expect(requests).toBe(0);
});

test("account selector and registration navigation preserve the workspace", async ({
  page,
}) => {
  await page.goto("/login");
  await page.getByRole("link", { name: "Hiring team", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Log in to your company" }),
  ).toBeVisible();
  await page
    .getByRole("link", { name: "Create an account", exact: true })
    .click();
  await expect(page).toHaveURL(/register\?account=company$/);
  await page.getByRole("link", { name: "Candidate", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Create a candidate account" }),
  ).toBeVisible();
});
