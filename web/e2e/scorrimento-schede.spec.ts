// Cambiare scheda non riporta la pagina in cima (router.tsx, scorrimentoDaGestire): chi ha scorso fino
// alla barra delle schede deve vedere la scheda appena aperta, senza dover scorrere di nuovo.
import { test, expect, type Locator, type Page } from "@playwright/test";
import { login } from "./fixtures";

async function barraVisibileDopoIlClic(page: Page, tablist: Locator, tab: Locator, url: RegExp) {
  await expect(tablist).toBeVisible();
  // Pagina abbastanza lunga da scorrere anche con una scheda corta.
  await page.evaluate(() => {
    document.body.style.minHeight = `${window.innerHeight * 3}px`;
  });
  // Porta la barra delle schede in alto nello schermo, come chi ha già scorso la pagina.
  await tablist.evaluate((el) => window.scrollTo(0, el.getBoundingClientRect().top + window.scrollY - 40));
  expect(await page.evaluate(() => window.scrollY), "la pagina deve essere scorsa prima del clic").toBeGreaterThan(0);
  await tab.click();
  await expect(page).toHaveURL(url);
  await expect(tab).toHaveAttribute("aria-selected", "true");
  // La barra resta nello schermo: la pagina non è tornata in cima.
  const top = await tablist.evaluate((el) => el.getBoundingClientRect().top);
  expect(top, "la barra delle schede deve restare visibile").toBeGreaterThanOrEqual(-5);
  expect(top).toBeLessThan(await page.evaluate(() => window.innerHeight));
  expect(await page.evaluate(() => window.scrollY), "la pagina non deve tornare in cima").toBeGreaterThan(0);
}

test.use({ viewport: { width: 1280, height: 560 } });

test("scheda di una richiesta: cambiare scheda non riporta in cima", async ({ page }) => {
  await login(page, "dm");
  await page.goto("/e/DEM-3");
  const tablist = page.getByRole("tablist", { name: "Schede" });
  await barraVisibileDopoIlClic(page, tablist, tablist.getByRole("tab", { name: /^Attività/ }), /scheda=attivita/);
});

test("finanza: cambiare scheda non riporta in cima", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/finanza");
  const tablist = page.getByRole("tablist", { name: "Sezione" });
  await barraVisibileDopoIlClic(page, tablist, tablist.getByRole("tab").nth(1), /tab=/);
});
