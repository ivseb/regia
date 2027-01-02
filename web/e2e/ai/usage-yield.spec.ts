// Consumo dell'AI: la resa delle proposte ha un periodo suo e si legge anche in un mese senza chiamate.
import { expect, test } from "@playwright/test";
import { login } from "../fixtures";

test("the yield of the proposals stays when the month has no calls", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/settings/ai/usage");
  await page.getByLabel("Mese").fill("2020-01");
  await expect(page.getByText("Nessuna chiamata nel mese.")).toBeVisible();
  await expect(page.getByTestId("resa-proposte")).toBeVisible();
});
