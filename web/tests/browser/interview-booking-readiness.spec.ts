import { expect, test } from "@playwright/test";
import { ids, productFixtures } from "./support/product-fixtures";

test("selected time stays selected while the candidate checks the organizer calendar connection", async ({ page }) => {
  await productFixtures(page);
  let connected = false;
  let booking: unknown;
  const slot = { startAt: "2030-12-03T10:00:00Z", endAt: "2030-12-03T10:30:00Z" };
  await page.route("**/v1/google-calendar/status", (route) => route.fulfill({ json: { configured: true, connected: false } }));
  await page.route(`**/v1/interviews/${ids.interview}`, (route) => route.fulfill({ json: {
    id: ids.interview, status: "pending_confirmation", calendarReady: connected,
    scheduledStartAt: slot.startAt, scheduledEndAt: slot.endAt, rescheduleCount: 0,
  } }));
  await page.route(`**/v1/interviews/${ids.interview}/availability`, (route) => route.fulfill({ json: [slot] }));
  await page.route(`**/v1/interviews/${ids.interview}/confirmation`, (route) => {
    booking = route.request().postDataJSON();
    return route.fulfill({ status: 202, json: { bookingStatus: "pending" } });
  });
  await page.goto(`/candidate/interviews/${ids.interview}`);
  const confirm = page.getByRole("button", { name: "Confirm interview time", exact: true });
  await expect(confirm).toBeDisabled();
  await page.getByRole("button", { name: /30 minutes/ }).click();
  await expect(confirm).toBeDisabled();
  await expect(page.getByText(/Your time is selected. Booking opens/)).toBeVisible();
  expect(booking).toBeUndefined();
  connected = true;
  await page.getByRole("button", { name: "Check booking readiness" }).click();
  await expect(confirm).toBeEnabled();
  await expect(page.getByRole("button", { name: /30 minutes/ })).toHaveAttribute("aria-pressed", "true");
  await confirm.click();
  expect(booking).toBeUndefined();
  await page.getByRole("dialog").getByRole("button", { name: "Confirm time", exact: true }).click();
  await expect.poll(() => booking).toEqual({ slot });
});
