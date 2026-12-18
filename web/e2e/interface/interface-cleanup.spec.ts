// Pagine di lavoro più pulite: meno righe sopra il lavoro e meno clic per cambiare un campo.
// Il filtro propone appena ci si clicca, una scelta singola si salva col clic sull'opzione, «Solo i miei»
// sta nella barra del filtro e, nei tipi di lavoro, chi ci lavora sta in cima alla colonna laterale.
import { expect, test } from "@playwright/test";
import { call, expectNoHorizontalScroll, login, uniq } from "../fixtures";

const COLONNA = { name: "Fase, campi e persone" };

test("board: il filtro propone al clic senza impegnare, e «Solo i miei» sta nella barra", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/delivery/board?space=WEB");
  const filtro = page.getByRole("combobox", { name: /^filtro$/i });
  const elenco = page.getByRole("listbox", { name: "Suggerimenti" });

  // Al clic il campo dice cosa si può scrivere; nessuna voce è già scelta.
  await filtro.click();
  await expect(elenco.getByRole("option").first()).toBeVisible();
  await expect(elenco.locator('[aria-selected="true"]')).toHaveCount(0);

  // Invio, così com'è, cerca: non infila la prima proposta nel filtro.
  await filtro.press("Enter");
  await expect(filtro).toHaveValue("");
  await expect(elenco).toHaveCount(0);

  // Con le frecce si entra nell'elenco e Invio accetta la voce.
  await filtro.press("ArrowDown");
  await expect(elenco.locator('[aria-selected="true"]')).toHaveCount(1);
  await filtro.press("Enter");
  await expect(filtro).not.toHaveValue("");
  await filtro.press("Escape");
  await filtro.fill("");

  // «Solo i miei» è dentro la barra del filtro e funziona come prima.
  const mine = page.locator("form").filter({ has: filtro }).getByRole("button", { name: "Solo i miei" });
  await mine.click();
  await expect(page).toHaveURL(/q=assegnatario/);
  await expect(mine).toHaveAttribute("aria-pressed", "true");
  await mine.click();
  await expect(page).not.toHaveURL(/q=assegnatario/);

  await page.setViewportSize({ width: 375, height: 800 });
  await expect(page.getByRole("button", { name: "Solo i miei" })).toBeVisible();
  await filtro.click();
  await expect(elenco).toBeVisible();
  const options = elenco.getByRole("option");
  await expect(options.first()).toBeVisible();
  const misure = await options.evaluateAll((rows) =>
    rows.map((r) => ({ width: r.clientWidth, height: (r as HTMLElement).offsetHeight })),
  );
  expect(misure.every((r) => r.width > 280 && r.height >= 44 && r.height < 130)).toBe(true);
  await expectNoHorizontalScroll(page);
  await options.first().click();
  await expect(filtro).not.toHaveValue("");
});

test("scheda di una story: la priorità si salva col clic, e «Lavoro» sta in cima alla colonna", async ({ page }) => {
  await login(page, "admin");
  const story = await call<{ key: string }>(page.request, "POST", "/api/v1/work/spaces/WEB/items", {
    type: "story",
    title: uniq("Storia da ordinare"),
  });
  await page.goto(`/e/${story.key}`);
  const column = page.getByRole("complementary", COLONNA);
  const apri = column.getByRole("button", { name: /^Modifica Priorità/ });
  const choices = column.getByRole("group", { name: "Priorità" });

  // Chi ci lavora e in quale sprint: la prima sezione, sopra i campi.
  await expect(column.locator("summary").first()).toContainText("Lavoro");

  // Un clic sull'opzione salva e chiude: niente «Salva».
  await apri.click();
  await expect(choices).toBeVisible();
  await expect(column.getByRole("button", { name: "Salva", exact: true })).toHaveCount(0);
  await choices.getByRole("button", { name: "Alta", exact: true }).click();
  await expect(choices).toHaveCount(0);
  await expect(apri).toContainText("Alta");

  // È salvato, non solo mostrato.
  await page.reload();
  await expect(apri).toContainText("Alta");

  // Il clic sull'opzione già scelta chiude senza toglierla.
  await apri.click();
  await choices.getByRole("button", { name: "Alta", exact: true }).click();
  await expect(choices).toHaveCount(0);
  await expect(apri).toContainText("Alta");

  // Per toglierla c'è «Svuota».
  await apri.click();
  await column.getByRole("button", { name: "Svuota", exact: true }).click();
  await expect(choices).toHaveCount(0);
  await expect(apri).not.toContainText("Alta");

  // Esc chiude senza cambiare.
  await apri.click();
  await page.keyboard.press("Escape");
  await expect(choices).toHaveCount(0);

  // Il commento parte su una riga, si allarga quando ci si scrive e torna basso dopo l'invio.
  const commento = page.getByLabel("Nuovo commento");
  const alto = async () => (await commento.boundingBox())!.height;
  expect(await alto()).toBeLessThan(50);
  await commento.fill("Ordinata: la priorità è da rivedere con il team");
  expect(await alto()).toBeGreaterThan(90);
  await page.getByRole("button", { name: "Commenta", exact: true }).click();
  await expect(page.getByText("Ordinata: la priorità è da rivedere con il team")).toBeVisible();
  await expect(commento).toHaveValue("");
  await expect.poll(alto).toBeLessThan(50);

  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
});
