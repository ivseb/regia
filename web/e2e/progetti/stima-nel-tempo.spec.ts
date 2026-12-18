// Stima di massima nel tempo della richiesta: da quale a quale trimestre ci si aspetta il lavoro. Si scrive tra
// i dati della richiesta, si rilegge lì, in «Cosa si chiede» e nella sintesi (internal/modules/demand/periodo.go).
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, login, newRequest, scegli, uniq, valoreScelto } from "../fixtures";

test("richiesta: il periodo previsto si sceglie per trimestre, si rilegge nei dati e nella sintesi, e si toglie", async ({
  page,
  playwright,
  baseURL,
}) => {
  const dm = await apiAs(playwright, baseURL!, "dm");
  const { id, key } = await newRequest(dm.req, uniq("Portale dei periti"));
  await advance(dm.req, id, "Triage", "Valutazione");
  const periodo = async () => {
    const d = (await call(dm.req, "GET", `/api/v1/elements/${id}`)).demand as {
      period_from: string | null;
      period_to: string | null;
    };
    return [d.period_from, d.period_to];
  };
  const anno = new Date().getFullYear() + 1;

  await login(page, "dm");
  await page.goto(`/e/${key}?scheda=dettagli`);
  const sezione = page.locator('[data-rimedio="estimate"]');
  const form = page.getByRole("form", { name: "Modifica i dati" });
  await expect(sezione.locator("dl")).toContainText("Periodo previsto—");
  await sezione.getByRole("button", { name: "Modifica", exact: true }).click();
  const tempo = form.getByTestId("stima-nel-tempo");
  await expect(tempo).toContainText("Stima di massima nel tempo");
  // Scelto l'inizio, la fine non resta vuota né prima: parte dallo stesso trimestre.
  await scegli(tempo.getByLabel("Dal trimestre"), { value: `${anno}-Q2` });
  expect(await valoreScelto(tempo.getByLabel(/^Al trimestre/))).toBe(`${anno}-Q2`);
  await scegli(tempo.getByLabel(/^Al trimestre/), { value: `${anno}-Q4` });
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(sezione.getByTestId("dati-salvati")).toContainText("Salvato");
  expect(await periodo()).toEqual([`${anno}-Q2`, `${anno}-Q4`]);
  await expect(sezione.locator("dl")).toContainText(`Periodo previstoT2 – T4 ${anno}`);

  // Nella sintesi, accanto alla scadenza.
  await page.goto(`/e/${key}?scheda=sintesi`);
  await expect(page.getByTestId("sintesi-periodo")).toHaveText(`previsto T2 – T4 ${anno}`);

  // Si toglie svuotando l'inizio: la fine lo segue.
  await page.goto(`/e/${key}?scheda=dettagli`);
  await sezione.getByRole("button", { name: "Modifica", exact: true }).click();
  await scegli(tempo.getByLabel("Dal trimestre"), { index: 0 });
  expect(await valoreScelto(tempo.getByLabel(/^Al trimestre/))).toBe("");
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(sezione.getByTestId("dati-salvati")).toContainText("Salvato");
  expect(await periodo()).toEqual([null, null]);
  await dm.req.dispose();
});
