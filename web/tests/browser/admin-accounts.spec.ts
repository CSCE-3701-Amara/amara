import { expect, test } from "@playwright/test";
import { mockAdminSession, productFixtures } from "./support/product-fixtures";

const account = {
  id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
  accountType: "company",
  name: "Amina Foods",
  email: "amina@example.com",
  accountStatus: "active",
  approved: true,
  banned: false,
  companyBanAvailable: true,
};

test("admin can search, inspect, and ban an account with an audited reason", async ({
  page,
}) => {
  await productFixtures(page);
  await mockAdminSession(page);
  let listSearch = "";
  let actionBody: Record<string, string> | undefined;
  let saved: typeof account & { banReason?: string } = { ...account };
  await page.route(
    (url) => new URL(url).pathname.startsWith("/v1/admin/accounts"),
    async (route) => {
      const request = route.request();
      const url = new URL(request.url());
      if (request.method() === "GET" && url.pathname === "/v1/admin/accounts") {
        listSearch = url.searchParams.get("search") || "";
        return route.fulfill({
          json: {
            data: listSearch
              ? [saved]
              : [],
            pagination: { limit: 20, offset: 0, total: listSearch ? 1 : 0 },
          },
        });
      }
      if (request.method() === "GET" && url.pathname.endsWith(`/${account.id}`))
        return route.fulfill({ json: saved });
      if (request.method() === "POST" && url.pathname.endsWith("/actions")) {
        const body = request.postDataJSON() as Record<string, string>;
        actionBody = body;
        saved = { ...saved, banned: true, banReason: body.reason };
        return route.fulfill({ json: saved });
      }
      return route.fulfill({ status: 404, json: { detail: "Not found" } });
    },
  );

  await page.goto("/admin/accounts");
  await page.getByLabel("Search by name or email").fill("amina");
  await expect.poll(() => listSearch).toBe("amina");
  await page.getByRole("button", { name: "Amina Foods" }).click();
  await expect(page.getByText("amina@example.com").last()).toBeVisible();
  await expect(page.getByText("Company approval")).toBeVisible();
  await expect(
    page.getByText("Company ID").locator("..").getByText(account.id, { exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Ban account" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Decision reason").fill("Verified fraudulent listing");
  await dialog.getByRole("button", { name: "Ban account", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  expect(actionBody).toEqual({ action: "ban", reason: "Verified fraudulent listing" });
  await expect(page.getByText("Amina Foods was banned.", { exact: true })).toBeVisible();
  await expect(page.getByText("Banned", { exact: true }).last()).toBeVisible();
});

test("account action failure stays visible and leaves the confirmation open", async ({
  page,
}) => {
  await productFixtures(page);
  await mockAdminSession(page);
  await page.route(
    (url) => new URL(url).pathname.startsWith("/v1/admin/accounts"),
    async (route) => {
      const request = route.request();
      const url = new URL(request.url());
      if (request.method() === "GET" && url.pathname === "/v1/admin/accounts")
        return route.fulfill({
          json: {
            data: [account],
            pagination: { limit: 20, offset: 0, total: 1 },
          },
        });
      if (request.method() === "GET" && url.pathname.endsWith(`/${account.id}`))
        return route.fulfill({ json: account });
      if (request.method() === "POST" && url.pathname.endsWith("/actions"))
        return route.fulfill({
          status: 503,
          json: { detail: "Posting lifecycle service is temporarily unavailable." },
        });
      return route.fulfill({ status: 404, json: { detail: "Not found" } });
    },
  );
  await page.goto("/admin/accounts");
  await page.getByRole("button", { name: "Amina Foods" }).click();
  await page.getByRole("button", { name: "Ban account" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Decision reason").fill("Verified fraudulent listing");
  await dialog.getByRole("button", { name: "Ban account", exact: true }).click();
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole("alert")).toContainText(
    "Posting lifecycle service is temporarily unavailable.",
  );
});

test("company ban actions stay hidden while the lifecycle capability is unavailable", async ({
  page,
}) => {
  await productFixtures(page);
  await mockAdminSession(page);
  const unavailableCompany = { ...account, companyBanAvailable: false };
  await page.route(
    (url) => new URL(url).pathname.startsWith("/v1/admin/accounts"),
    async (route) => {
      const request = route.request();
      const url = new URL(request.url());
      if (request.method() === "GET" && url.pathname === "/v1/admin/accounts")
        return route.fulfill({
          json: {
            data: [unavailableCompany],
            pagination: { limit: 20, offset: 0, total: 1 },
          },
        });
      if (request.method() === "GET" && url.pathname.endsWith(`/${account.id}`))
        return route.fulfill({ json: unavailableCompany });
      return route.fulfill({ status: 404, json: { detail: "Not found" } });
    },
  );
  await page.goto("/admin/accounts");
  await page.getByLabel("Account type").selectOption("company");
  await page.getByRole("button", { name: "Amina Foods" }).click();
  await expect(page.getByText(
    "Company ban and reinstatement are currently unavailable.",
    { exact: true },
  )).toBeVisible();
  await expect(page.getByRole("button", { name: "Ban account" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Reinstate account" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Deactivate account" })).toBeVisible();
});

test("candidate ban actions remain available without the company lifecycle capability", async ({
  page,
}) => {
  await productFixtures(page);
  await mockAdminSession(page);
  const candidate = { ...account, accountType: "candidate", companyBanAvailable: false };
  await page.route(
    (url) => new URL(url).pathname.startsWith("/v1/admin/accounts"),
    async (route) => {
      const request = route.request();
      const url = new URL(request.url());
      if (request.method() === "GET" && url.pathname === "/v1/admin/accounts")
        return route.fulfill({
          json: {
            data: [candidate],
            pagination: { limit: 20, offset: 0, total: 1 },
          },
        });
      if (request.method() === "GET" && url.pathname.endsWith(`/${account.id}`))
        return route.fulfill({ json: candidate });
      return route.fulfill({ status: 404, json: { detail: "Not found" } });
    },
  );
  await page.goto("/admin/accounts");
  await page.getByRole("button", { name: "Amina Foods" }).click();
  await expect(page.getByRole("button", { name: "Ban account" })).toBeVisible();
  await expect(
    page.getByText("Company ban and reinstatement are currently unavailable."),
  ).toHaveCount(0);
});

test("interviewer creation requires and submits an approved company association", async ({
  page,
}) => {
  await productFixtures(page);
  await mockAdminSession(page);
  let createdBody: Record<string, string> | undefined;
  let createdAccount: Record<string, unknown> | undefined;
  await page.route(
    (url) => new URL(url).pathname.startsWith("/v1/admin/accounts"),
    async (route) => {
      const url = new URL(route.request().url());
      if (route.request().method() === "POST" && url.pathname === "/v1/admin/accounts") {
        const body = route.request().postDataJSON() as Record<string, string>;
        createdBody = body;
        createdAccount = {
          id: account.id,
          accountType: "interviewer",
          name: body.name,
          email: body.email,
          companyId: body.companyId,
          accountStatus: "pending_activation",
        };
        return route.fulfill({
          status: 201,
          json: createdAccount,
        });
      }
      if (url.pathname.endsWith(`/${account.id}`) && createdAccount)
        return route.fulfill({ json: createdAccount });
      return route.fulfill({
        json: {
          data: [],
          pagination: { limit: 20, offset: 0, total: 0 },
        },
      });
    },
  );
  await page.goto("/admin/accounts");
  await page.getByLabel("Account type").selectOption("interviewer");
  await page.getByRole("button", { name: "Create account" }).click();
  const form = page.getByRole("form", { name: "Create account" });
  await form.getByLabel("Name").fill("Mina Youssef");
  await form.getByLabel("Email").fill("mina@example.com");
  await form.getByLabel("Approved company ID").fill(account.id);
  await form.getByRole("button", { name: "Review account creation" }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText("Mina Youssef");
  await dialog.getByRole("button", { name: "Create and send activation code" }).click();
  await expect.poll(() => createdBody?.accountType).toBe("interviewer");
  expect(createdBody).toEqual({
    accountType: "interviewer",
    name: "Mina Youssef",
    email: "mina@example.com",
    companyId: account.id,
  });
  await expect(page.getByText(/Account created for mina@example.com/)).toContainText(
    "An activation code was sent by email.",
  );
  await expect(page.getByText("pending activation")).toBeVisible();
});
