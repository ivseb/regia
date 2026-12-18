import { test, expect } from "@playwright/test";
import { expectNoHorizontalScroll, login, networkStalled } from "../fixtures";

test.use({ viewport: { width: 375, height: 812 } });

test("il comando di creazione resta nella testata senza coprire le righe", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/todo");
  const create = page.locator("header").getByRole("button", { name: "+ Crea", exact: true });
  await expect(create).toBeInViewport();
  await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
  await expect(create).toBeInViewport();
  await create.click();
  await expect(page.getByRole("dialog").first()).toBeVisible();
  await expectNoHorizontalScroll(page);
});

test("in Continuità la scheda è visibile, i filtri si combinano e si azzerano", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/architecture/continuity?kind=dependency_slower");
  const nav = page.getByTestId("area-schede");
  await expect(nav.locator("[aria-selected=true]")).toBeInViewport({ ratio: 1 });
  await page.getByRole("button", { name: "Mostra le schede precedenti" }).click();
  const high = page.getByRole("checkbox", { name: "Solo gravità alta" });
  await high.check();
  await expect(page).toHaveURL(/kind=dependency_slower/);
  await page.getByRole("button", { name: "Togli i filtri" }).click();
  await expect(high).not.toBeChecked();
  await expect(page).toHaveURL(/\/architecture\/continuity$/);
  await expectNoHorizontalScroll(page);
});

test("il filtro dei cicli evidenzia i problemi senza perdere l'elenco", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/test/cycles");
  const all = page.getByRole("button", { name: /^Tutti i risultati/ });
  const errors = page.getByRole("button", { name: /^Con esiti falliti o bloccati/ });
  await expect(all).toHaveAttribute("aria-pressed", "true");
  const count = await all.innerText();
  await errors.click();
  await expect(errors).toHaveAttribute("aria-pressed", "true");
  await all.click();
  await expect(errors).toHaveAttribute("aria-pressed", "false");
  await expect(all).toHaveText(count);
  await expectNoHorizontalScroll(page);
});

test("tra telefono e desktop lo scorrimento resta dentro le tabelle e le schede", async ({ page }) => {
  await login(page, "admin");
  for (const path of ["/requests", "/compliance", "/budget", "/finance"]) {
    await page.setViewportSize({ width: 768, height: 900 });
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
    await networkStalled(page);
    await expectNoHorizontalScroll(page);
    if (path === "/compliance") {
      const rail = page.locator("main .ux-rail").first();
      await rail.getByRole("button", { name: "Mostra le schede successive" }).click();
      await expect(rail.getByRole("button", { name: "Mostra le schede precedenti" })).toBeEnabled();
    }
    await page.setViewportSize({ width: 1024, height: 900 });
    await expectNoHorizontalScroll(page);
    await page.setViewportSize({ width: 320, height: 760 });
    await expectNoHorizontalScroll(page);
  }
});
