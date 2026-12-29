// Cambiare scheda non riporta la pagina in cima (scroll.ts, scorrimentoDaGestire): chi ha scorso fino
// alla barra delle schede deve vedere la scheda appena aperta, senza dover scorrere di nuovo.
import { test, expect, type Locator, type Page } from "@playwright/test";
import { login } from "../fixtures";
import { networkStalled } from "../fixtures";

async function barVisibleAfterClick(
  page: Page,
  tablist: Locator,
  tab: Locator,
  url: RegExp,
  open: [string, string] = ["aria-selected", "true"],
) {
  await expect(tablist).toBeVisible();
  // Prima che la pagina abbia finito di caricare, i pannelli sopra le schede possono ancora crescere:
  // si scorre solo a caricamento finito.
  await networkStalled(page);
  // Porta la barra delle schede in alto nello schermo, come chi ha già scorso la pagina.
  await tablist.evaluate((el) => window.scrollTo(0, el.getBoundingClientRect().top + window.scrollY - 40));
  expect(await page.evaluate(() => window.scrollY), "la pagina deve essere scorsa prima del clic").toBeGreaterThan(0);
  await tab.click();
  await expect(page).toHaveURL(url);
  await expect(tab).toHaveAttribute(...open);
  await page.waitForTimeout(3500); // il contenuto lento è arrivato
  // La barra resta nello schermo: la pagina non è tornata in cima.
  const top = await tablist.evaluate((el) => el.getBoundingClientRect().top);
  expect(top, "la barra delle schede deve restare visibile").toBeGreaterThanOrEqual(-5);
  expect(top).toBeLessThan(await page.evaluate(() => window.innerHeight));
  expect(await page.evaluate(() => window.scrollY), "la pagina non deve tornare in cima").toBeGreaterThan(0);
}

async function lento(page: Page) {
  await page.route("**/*", async (route) => {
    await new Promise((r) => setTimeout(r, 1500));
    await route.continue();
  });
}

test.use({ viewport: { width: 1280, height: 560 } });

test("scheda di una richiesta: cambiare scheda non riporta in cima, anche se la scheda carica lenta", async ({
  page,
}) => {
  await login(page, "dm");
  // Come su una macchina o una connessione lente: dopo il primo caricamento ogni richiesta (dati e pezzi
  // di programma della scheda nuova) arriva dopo un secondo e mezzo.
  await page.goto("/e/DEM-3");
  await networkStalled(page);
  await lento(page);
  const tablist = page.getByRole("navigation", { name: "Sezioni della scheda" });
  await barVisibleAfterClick(page, tablist, page.locator('[data-gruppo="seguito"]'), /tab=activity/, [
    "aria-current",
    "true",
  ]);
});

test("finanza: cambiare scheda non riporta in cima", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/finance");
  await networkStalled(page);
  // La pagina di Finanza è corta: la si allunga perché ci sia da scorrere.
  await page.evaluate(() => {
    document.body.style.minHeight = `${window.innerHeight * 3}px`;
  });
  await lento(page);
  const bar = page.getByRole("navigation", { name: "Finanza" });
  await barVisibleAfterClick(page, bar, bar.getByRole("link", { name: "Costi" }), /tab=costs/, [
    "aria-current",
    "page",
  ]);
});
