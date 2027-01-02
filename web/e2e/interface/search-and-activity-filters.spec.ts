// Ricerca globale, palette, notifiche e registro di audit: il filtro scelto vale, sta nell'indirizzo e si può togliere.
import { expect, test } from "@playwright/test";
import { login, scegli } from "../fixtures";

test("the place to search in is kept, and can be taken away", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/search?q=demo");
  const scope = page.getByText("Cerca in", { exact: true }).locator("..").getByRole("combobox");
  await scegli(scope, { value: "people" });
  await expect(page).toHaveURL(/kind=people/);
  await expect(scope).toHaveAttribute("data-value", "people");
  await page.reload();
  await expect(scope).toHaveAttribute("data-value", "people");
  await page.getByRole("button", { name: "Tutti gli ambiti" }).click();
  await expect(page).not.toHaveURL(/kind=/);
});

test("«Nuovo change» from the palette opens the form in the calendar", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/requests");
  await expect(page.getByRole("heading", { name: "Richieste", level: 1 })).toBeVisible();
  await page.keyboard.press("ControlOrMeta+k");
  const palette = page.getByRole("dialog", { name: "Palette dei comandi" });
  await palette.getByRole("combobox", { name: "Cerca elementi, pagine e azioni" }).fill("nuovo change");
  await palette.getByRole("option", { name: /^Nuovo change/ }).click();
  await expect(page).toHaveURL(/\/change\/calendar/);
  await expect(page.getByRole("region", { name: "Nuovo change" })).toBeVisible();
});

test("unread notifications and audit filters survive a reload", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/notifications");
  await page.getByRole("tab", { name: /^Da leggere/ }).click();
  await expect(page).toHaveURL(/unread=true/);
  await page.reload();
  await expect(page.getByRole("tab", { name: /^Da leggere/ })).toHaveAttribute("aria-selected", "true");

  await page.goto("/settings/audit");
  const action = page.getByText("Azione", { exact: true }).locator("..").getByRole("combobox");
  await scegli(action, "Webhook");
  // Scelto e non ancora applicato: l'indirizzo non cambia.
  await expect(page).not.toHaveURL(/action=/);
  await page.getByRole("button", { name: "Filtra", exact: true }).click();
  await expect(page).toHaveURL(/action=webhook/);
  await expect(page.getByTestId("esporta-audit")).toHaveAttribute("href", /action=webhook/);
  await page.reload();
  await expect(action).toHaveAttribute("data-value", "webhook");
  await page.getByRole("button", { name: "Azzera" }).click();
  await expect(page).not.toHaveURL(/action=/);
  await expect(action).toHaveAttribute("data-value", "");
});
