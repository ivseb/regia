// Nelle pagine a schede una sola scheda alla volta è quella aperta, per gli occhi e per i lettori di schermo.
import { test, expect } from "@playwright/test";
import { login } from "../fixtures";

for (const path of ["/compliance", "/privacy", "/risks", "/settings/vulnerabilities"]) {
  test(`${path}: aprendo un'altra scheda la prima non resta evidenziata`, async ({ page }) => {
    await login(page, "admin");
    await page.goto(path);
    const tabs = page.getByRole("tablist").filter({ has: page.locator(`a[role="tab"][href*="${path}?tab="]`) });
    const first = tabs.getByRole("tab").first();
    await expect(first).toHaveAttribute("aria-current", "page");
    await tabs.getByRole("tab").nth(1).click();
    await expect(tabs.getByRole("tab").nth(1)).toHaveAttribute("aria-selected", "true");
    await expect(tabs.locator('[aria-current="page"]')).toHaveCount(1);
    await expect(first).not.toHaveAttribute("aria-current", "page");
  });
}

// La Finanza ha le schede su due indirizzi: anche lì una sola è quella aperta.
test("finanza: aprendo un'altra scheda la prima non resta evidenziata", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/finance");
  const tabs = page.getByRole("navigation", { name: "Finanza" });
  for (const name of ["Panoramica", "Aree", "Costi", "Impostazioni"]) {
    await tabs.getByRole("link", { name }).click();
    await expect(tabs.getByRole("link", { name })).toHaveAttribute("aria-current", "page");
    await expect(tabs.locator('[aria-current="page"]')).toHaveCount(1);
  }
});
