// Ordinamenti e filtri degli elenchi con la barra dei filtri: ogni intestazione che si preme ordina, ogni errore
// ha una via d'uscita, il link copiato riapre lo stesso elenco.
import { expect, test, type Page } from "@playwright/test";
import { call, login } from "../fixtures";

const table = (page: Page) => page.locator("main table").first();
type DemandList = {
  items: { id: string; key: string }[];
  demand: Record<string, { regulatory_deadline?: string }>;
};
const keys = (page: Page) => page.locator("main tbody tr td a[href*='/e/']").allInnerTexts();

for (const path of [
  "/requests",
  ...["impacts", "applications", "assets", "risks", "incidents", "controls", "documents", "questions"].map(
    (l) => `/lists/${l}`,
  ),
])
  test(`${path}: ogni intestazione che si preme ordina nei due versi`, async ({ page }) => {
    // Un clic per verso su ogni colonna: gli elenchi con più campi ne hanno oltre trenta.
    test.setTimeout(150_000);
    await login(page, "admin");
    const first = page.waitForResponse((r) => r.url().includes("/api/v1/elements?q=") && !r.url().includes("limit=1"));
    await page.goto(path);
    const items = ((await (await first).json()) as { items: unknown[] }).items;
    test.skip(items.length === 0, "l'elenco non ha righe nei dati di prova");
    await expect(table(page)).toBeVisible();
    // Tutte le colonne, campi dell'organizzazione compresi.
    await page.getByRole("button", { name: /^Colonne/ }).click();
    const off = page.locator("main input[type=checkbox]:not(:checked):not([aria-label])");
    for (let n = await off.count(); n > 0; n--) await off.first().check();
    await page.keyboard.press("Escape");
    const headers = table(page)
      .locator("thead th")
      .filter({ has: page.getByRole("button") });
    const count = await headers.count();
    expect(count).toBeGreaterThan(0);
    for (let c = 0; c < count; c++) {
      const header = headers.nth(c);
      const name = (await header.innerText()).replace(/[↑↓]/g, "").trim();
      const seen = [await header.getAttribute("aria-sort")];
      for (let i = 0; i < 2; i++) {
        await header.getByRole("button").click();
        // La colonna cambia verso e le altre non risultano ordinate (fase e percorso sono lo stesso campo).
        await expect(header).not.toHaveAttribute("aria-sort", seen[seen.length - 1] ?? "none");
        await expect(header).toHaveAttribute("aria-sort", /^(a|de)scending$/);
        expect(await page.locator("main th[aria-sort]").count(), name).toBeLessThanOrEqual(2);
        await expect(page.getByText("Così l'elenco non si può mostrare")).toHaveCount(0);
        seen.push(await header.getAttribute("aria-sort"));
      }
      expect(seen[1], `${path}: «${name}» deve cambiare verso`).not.toBe(seen[2]);
      await expect(table(page).locator("tbody tr").first()).toBeVisible();
    }
  });

test("«Scadenza» ordina le richieste, chi non ce l'ha resta in fondo", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/requests");
  const header = table(page).getByRole("columnheader", { name: /^Scadenza/ });
  for (const dir of ["ascending", "descending"]) {
    await header.getByRole("button").click();
    await expect(header).toHaveAttribute("aria-sort", dir);
    const q = encodeURIComponent(new URL(page.url()).searchParams.get("q")!);
    const list = await call<DemandList>(page.request, "GET", `/api/v1/elements?demand=1&q=${q}`);
    const dates = list.items.map((i) => list.demand[i.id]?.regulatory_deadline);
    const filled = dates.filter((d) => !!d) as string[];
    expect(filled.length).toBeGreaterThan(1);
    expect(dates.slice(0, filled.length)).toEqual(
      dir === "ascending" ? [...filled].sort() : [...filled].sort().reverse(),
    );
    await expect.poll(async () => (await keys(page)).slice(0, 5)).toEqual(list.items.slice(0, 5).map((i) => i.key));
  }
});

test("un ordinamento impossibile si spiega in poche parole e si toglie con un clic", async ({ page }) => {
  await login(page, "admin");
  await page.goto(
    `/requests?q=${encodeURIComponent("tipo: business_request stato: aperta ordina per: assegnatario asc")}`,
  );
  const error = page.getByText("Non si può ordinare per");
  await expect(error).toBeVisible();
  await expect(page.locator("main")).not.toContainText("posizione");
  await page.getByRole("button", { name: "Togli l'ordinamento" }).click();
  await expect(error).toBeHidden();
  await expect(table(page)).toBeVisible();
  await expect(page).not.toHaveURL(/ordina/);

  await page.goto(`/requests?q=${encodeURIComponent("tipo: business_request fase: Inesistente")}`);
  await page.getByRole("button", { name: "Togli il filtro Fase", exact: true }).last().click();
  await expect(table(page)).toBeVisible();
});

test("i chip: valori scritti a mano, scelte che hanno senso, due etichette insieme", async ({ page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await login(page, "admin");
  await page.goto("/requests");
  const add = async (field: string) => {
    await page.getByRole("button", { name: "+ Filtro" }).click();
    await page.getByPlaceholder(/campo/i).fill(field);
    await page
      .getByRole("button", { name: new RegExp(`^${field}`) })
      .last()
      .click();
  };
  await add("Aggiornata");
  const panel = page.getByRole("dialog");
  await expect(panel.getByRole("button", { name: "Ultimi 7 giorni" })).toBeVisible();
  await expect(panel.getByRole("button", { name: "Vuota" })).toHaveCount(0);
  const text = panel.getByRole("textbox").last();
  await text.fill("il mese scorso");
  await text.press("Enter");
  await expect(panel.getByRole("alert")).toContainText("Scrivi una data");
  await text.fill("> 1/1/2020");
  await text.press("Enter");
  await expect(page).toHaveURL(/2020-01-01/);
  await panel.getByRole("button", { name: "Fatto" }).click();
  await expect(table(page)).toBeVisible();

  await expect.poll(async () => (await keys(page)).length).toBeGreaterThan(0);
  const before = await keys(page);
  await page.getByRole("button", { name: "Copia il link" }).click();
  const link = await page.evaluate(() => navigator.clipboard.readText());
  expect(link).toContain("2020-01-01");
  await page.goto("/home");
  await page.goto(link);
  await expect.poll(() => keys(page)).toEqual(before);

  const both = "tipo: business_request etichetta: uno etichetta: due";
  await page.goto(`/requests?q=${encodeURIComponent(both)}`);
  await page.getByRole("button", { name: "Togli il filtro Tipo", exact: true }).first().click();
  await expect.poll(() => new URL(page.url()).searchParams.get("q")).toBe("etichetta: uno etichetta: due");
});
