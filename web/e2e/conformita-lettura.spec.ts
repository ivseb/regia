import { test, expect } from "@playwright/test";
import { login } from "./fixtures";

test("Conformità da un link senza accesso non carica dati né propone azioni", async ({ page }) => {
  await login(page, "rischi");
  const calls: string[] = [];
  page.on("request", r => {
    if (r.url().includes("/api/v1/grc/")) calls.push(r.url());
  });
  await page.goto("/conformita?tab=evidenze");
  await expect(page.getByRole("heading", { name: "Accesso a Conformità riservato" })).toBeVisible();
  await expect(page.getByText("Report stampabile")).toHaveCount(0);
  await expect(page.getByText(/operazione non consentita/i)).toHaveCount(0);
  await page.getByRole("link", { name: "Torna a Da fare" }).click();
  await expect(page).toHaveURL(/\/da-fare/);
  expect(calls).toEqual([]);
});

for (const who of ["revisore", "admin"]) {
  test("Evidenze e controlli per " + who, async ({ page }) => {
    await login(page, who);
    await page.goto("/conformita?tab=evidenze");
    await expect(page.getByRole("columnheader", { name: "Evidenza", exact: true })).toBeVisible();
    await expect(page.getByText(/Puoi consultare le evidenze/)).toHaveCount(who === "admin" ? 0 : 1);
    await expect(page.getByText(/operazione non consentita/i)).toHaveCount(0);
    await page.goto("/conformita?tab=controlli");
    await expect(page.getByRole("button", { name: /Nuovo controllo/i })).toHaveCount(who === "admin" ? 1 : 0);
  });
}
