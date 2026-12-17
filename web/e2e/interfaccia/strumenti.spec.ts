import { test, expect } from "@playwright/test";
import { expectNoHorizontalScroll, login } from "../fixtures";

test("i collegamenti personali si possono salvare, annullare e riportare ai suggerimenti", async ({ page }) => {
  await login(page, "admin");
  await page.setViewportSize({ width: 375, height: 812 });
  const calls: string[] = [];
  page.on("request", (req) => {
    const path = new URL(req.url()).pathname;
    if (path.startsWith("/api/v1/todo")) calls.push(path);
  });
  await page.goto("/da-fare");
  const box = page.getByTestId("strumenti");
  const links = box.getByRole("link");
  await expect(links.first()).toBeVisible();
  const original = await links.evaluateAll((xs) => xs.map((a) => a.getAttribute("href")));
  expect(original.length).toBeLessThanOrEqual(3);
  const edit = box.getByRole("button", { name: "Personalizza" });
  await edit.click();
  const checked = box.getByRole("checkbox", { checked: true });
  const count = await checked.count();
  for (let i = 0; i < count; i++) await checked.first().uncheck();
  await expect(box.getByRole("button", { name: /Salva scelta/ })).toBeDisabled();
  await box.getByRole("checkbox", { name: "Progetti", exact: true }).check();
  await box.getByRole("button", { name: /Salva scelta/ }).click();
  await expect(links).toHaveCount(1);
  await expect(links).toHaveAttribute("href", "/progetti");
  await expectNoHorizontalScroll(page);
  await page.reload();
  await expect(links).toHaveCount(1);
  await edit.click();
  await checked.first().uncheck();
  await page.keyboard.press("Escape");
  await expect(edit).toBeFocused();
  await expect(links).toHaveAttribute("href", "/progetti");
  await edit.click();
  await box.getByRole("button", { name: "Usa i suggerimenti per ruolo" }).click();
  await expect(links).toHaveCount(original.length);
  expect(await links.evaluateAll((xs) => xs.map((a) => a.getAttribute("href")))).toEqual(original);
  expect(calls).toContain("/api/v1/todo");
  expect(calls).not.toContain("/api/v1/todo/count");
});

test("nelle impostazioni si può saltare a un gruppo e annullare la ricerca da telefono", async ({ page }) => {
  await login(page, "admin");
  await page.setViewportSize({ width: 375, height: 812 });
  await page.goto("/configurazione");
  await page.getByRole("combobox", { name: "Vai alla sezione" }).click();
  await page.getByRole("option", { name: /Persone e accessi/ }).click();
  const button = page.getByTestId("obiettivo-people").getByRole("heading").getByRole("button");
  await expect(button).toHaveAttribute("aria-expanded", "true");
  await expect(button).toBeFocused();
  const search = page.locator(".ux-finder").getByRole("searchbox");
  await search.fill("persone");
  await page.getByRole("button", { name: "Cancella ricerca" }).click();
  await expect(search).toHaveValue("");
  await expect(search).toBeFocused();
  await expectNoHorizontalScroll(page);
});
