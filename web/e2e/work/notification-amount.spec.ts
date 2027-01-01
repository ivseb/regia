import { expect, test } from "@playwright/test";
import { login } from "../fixtures";

test("the installment notice names its project in the message", async ({ page }) => {
  await login(page, "dev2");
  await page.route(/\/api\/v1\/notifications\?/, (route) =>
    route.fulfill({
      json: {
        items: [
          {
            id: "n",
            kind: "budget",
            payload: { event: "installment_released", amount_cents: 50000, year: "2026" },
            element_id: "item",
            element_key: "PRJ-42",
            title: "Nuovo servizio",
            type: "project",
            actor_name: "",
            read_at: null,
            created_at: new Date().toISOString(),
          },
        ],
      },
    }),
  );
  await page.goto("/notifications");
  await expect(page.getByText(/^PRJ-42 può usare altri/)).toBeVisible();
});
