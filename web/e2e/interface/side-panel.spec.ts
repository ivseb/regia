// La colonna laterale della scheda: una sezione compare solo se dice qualcosa o se ci si può fare qualcosa.
// Nata dal caso di test, dove «Campi» e «Persone e ruoli» dicevano solo «nessuno» e non si modificava niente.
import { expect, test, type Locator } from "@playwright/test";
import { call, expectNoHorizontalScroll, login, networkStalled, scegli, uniq } from "../fixtures";

const COLONNA = { name: "Fase, campi e persone" };

/** I titoli delle sezioni della colonna senza un dato né un comando. */
const emptySections = (column: Locator) =>
  column
    .locator(":scope > details")
    .evaluateAll((ds) =>
      ds
        .filter(
          (d) =>
            !d.querySelector(
              ":scope > div button, :scope > div a, :scope > div input, :scope > div select, :scope > div [role=combobox], :scope > div dd, :scope > div li",
            ),
        )
        .map((d) => d.querySelector("summary")?.textContent ?? ""),
    );

test("caso di test: i dati si cambiano dalla colonna laterale", async ({ page }) => {
  await login(page, "admin");
  const c = await call<{ key: string }>(page.request, "POST", "/api/v1/testing/cases", {
    space: "WEB",
    title: uniq("Caso da sistemare"),
  });
  await page.goto(`/e/${c.key}`);
  const dati = page.getByRole("complementary", COLONNA).getByTestId("dati-del-caso");
  await expect(dati).toContainText("Responsabile");

  await dati.getByRole("button", { name: "Modifica: Tipo" }).click();
  await scegli(dati.getByRole("combobox", { name: "Tipo" }), { value: "automated" });
  await expect(dati.getByRole("button", { name: "Modifica: Tipo" })).toBeVisible();

  await dati.getByRole("button", { name: "Modifica: Responsabile" }).click();
  await scegli(dati.getByRole("combobox", { name: "Responsabile" }), /Sara Villa/, { cerca: "Sara" });
  await expect(dati).toContainText("Sara Villa");

  // Resta dopo il ricaricamento: è salvato, non solo mostrato.
  await page.reload();
  await expect(dati).toContainText("Sara Villa");
  expect((await call<{ kind: string }>(page.request, "GET", `/api/v1/testing/cases/${c.key}`)).kind).toBe("automated");

  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
});

test("ogni tipo di elemento: nessuna sezione vuota nella colonna laterale", async ({ page }) => {
  test.setTimeout(240_000);
  await login(page, "admin");
  await call(page.request, "POST", "/api/v1/testing/cases", { space: "WEB", title: uniq("Caso nuovo") });
  // Un elemento per tipo, aperto se ce n'è uno.
  const chosenOnes = new Map<string, { key: string; chiuso: boolean }>();
  let cursor = "";
  for (let i = 0; i < 30; i++) {
    const l = await call<{ items: { key: string; type: string; state_category: string }[]; next?: string }>(
      page.request,
      "GET",
      `/api/v1/elements?q=&limit=200${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ""}`,
    );
    for (const e of l.items) {
      const chiuso = ["done", "cancelled"].includes(e.state_category);
      if (e.key && (!chosenOnes.has(e.type) || (chosenOnes.get(e.type)!.chiuso && !chiuso)))
        chosenOnes.set(e.type, { key: e.key, chiuso });
    }
    if (!l.next) break;
    cursor = l.next;
  }
  expect(chosenOnes.size).toBeGreaterThan(10);
  const emptyF: string[] = [];
  for (const [tipo, { key }] of chosenOnes) {
    await page.goto(`/e/${key}`);
    const column = page.getByRole("complementary", COLONNA);
    // I documenti aprono la propria pagina. Sulle altre schede l'assenza della colonna è un errore.
    if (tipo === "page") {
      await expect(page).toHaveURL(new RegExp("/documents/" + key));
      continue;
    }
    await expect(column).toBeVisible();
    await networkStalled(page, 3000);
    // Una sezione che sta ancora caricando non è vuota: si dà il tempo di riempirsi prima di segnarla.
    let empty: string[] = [];
    await expect(async () => {
      empty = await emptySections(column);
      expect(empty).toEqual([]);
    })
      .toPass({ timeout: 10_000 })
      .catch(() => emptyF.push(...empty.map((name) => `${tipo}: ${name}`)));
  }
  expect(emptyF).toEqual([]);
});
