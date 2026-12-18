import { test, expect } from "@playwright/test";
import { login } from "../fixtures";

test("Conformità da un link senza accesso non carica dati né propone azioni", async ({ page }) => {
  await login(page, "rischi");
  const calls: string[] = [];
  page.on("request", (r) => {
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

test("Evidenze e controlli distinguono una risposta in arrivo da un elenco vuoto", async ({ page }) => {
  await login(page, "revisore");
  for (const [tab, path, title] of [
    ["evidenze", "evidence", "Evidenza"],
    ["controlli", "controls", "Controllo"],
  ]) {
    const pattern = new RegExp("/api/v1/grc/" + path + "(?:\\?|$)");
    let resume!: () => void;
    const pending = new Promise<void>((resolve) => {
      resume = resolve;
    });
    await page.route(pattern, async (route) => {
      await pending;
      await route.continue();
    });
    const requested = page.waitForRequest(pattern);
    await page.goto("/conformita?tab=" + tab);
    await requested;
    const header = page.getByRole("columnheader", { name: title, exact: true });
    try {
      await expect(
        page.locator("main section").getByRole("status").filter({ hasText: "Caricamento" }).first(),
      ).toBeVisible();
      await expect(header).toBeHidden();
    } finally {
      resume();
    }
    await expect(header).toBeVisible();
  }
});
