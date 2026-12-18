// Azioni pronte (docs/azioni-pronte.md): poche domande, anteprima in frasi, conferma. Si arriva dalle
// Impostazioni («Cosa vuoi fare?») e dalla pagina dell'oggetto, con l'oggetto già scelto, anche a 375 px.
import { test, expect } from "@playwright/test";
import { call, expectNoHorizontalScroll, login, scegli, uniq, valoreScelto } from "../fixtures";

async function nuovoProcesso(page: import("@playwright/test").Page) {
  const name = uniq("Processo azioni");
  const key = name.toLowerCase().replaceAll(/[^a-z0-9]+/g, "_");
  await call(page.request, "POST", "/api/v1/processes", {
    key,
    name,
    type: "business_request",
    priority: 908,
    copy_from: "demand_standard",
  });
  await call(page.request, "POST", `/api/v1/processes/${key}/publish`, { notes: "di partenza" });
  return { key, name };
}

test("dalle Impostazioni: un passaggio per tornare indietro, con anteprima e conferma", async ({ page }) => {
  await login(page, "admin");
  const { key, name } = await nuovoProcesso(page);
  const before = await call(page.request, "GET", `/api/v1/processes/${key}`);

  await page.goto("/configurazione");
  const cosa = page.getByRole("region", { name: "Cosa vuoi fare?" });
  await cosa.getByRole("button", { name: /^Altre \d+ domande$/ }).click();
  await cosa.getByRole("link", { name: /Aggiungere un passaggio per tornare indietro/ }).click();
  await expect(page).toHaveURL(/\/configurazione\/azioni\/indietro/);

  await scegli(page.getByLabel("Quale processo"), name);
  await scegli(page.getByLabel("Da quale fase si torna indietro"), "Valutazione");
  await scegli(page.getByLabel("In quale fase si torna"), "Triage");
  await page.getByRole("button", { name: "Avanti" }).click();

  // Anteprima in frasi; niente è stato scritto.
  const frasi = page.getByTestId("azione-frasi");
  await expect(frasi).toContainText("Si aggiunge il passaggio per tornare da «Valutazione» a «Triage»");
  await expect(frasi).toContainText(`Nasce la versione ${before.versions.length + 1} del processo «${name}»`);
  expect((await call(page.request, "GET", `/api/v1/processes/${key}`)).versions.length).toBe(before.versions.length);

  // Conferma: la nuova versione c'è e ha il passaggio.
  await page.getByRole("button", { name: "Conferma e applica" }).click();
  await expect(page.getByRole("heading", { name: "Fatto" })).toBeVisible();
  const dopo = await call(page.request, "GET", `/api/v1/processes/${key}`);
  expect(dopo.versions.length).toBe(before.versions.length + 1);
  const t = (dopo.current.transitions as { from: string[]; to: string }[]).find(
    (x) => x.from.includes("Valutazione") && x.to === "Triage",
  );
  expect(t).toBeTruthy();
  await page.getByRole("link", { name: "Apri il processo" }).click();
  await expect(page).toHaveURL(new RegExp(`/processi/${key}`));
});

test("dalla pagina del processo, dal telefono: rendi obbligatorio un campo con il processo già scelto", async ({
  page,
}) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "admin");
  const { key } = await nuovoProcesso(page);
  const fname = uniq("Codice di budget");
  const fkey = fname.toLowerCase().replaceAll(/[^a-z0-9]+/g, "_");
  await call(page.request, "POST", "/api/v1/fields", { key: fkey, name: fname, data_type: "string" });
  await call(page.request, "PUT", `/api/v1/fields/${fkey}/types/business_request`, {});
  // Il campo nuovo vale per tutte le richieste della demo condivisa: alla fine si toglie, anche se il test
  // fallisce, altrimenti cambia i moduli del portale degli altri test che girano in parallelo.
  try {
    await page.goto(`/processi/${key}`);
    await page.getByTestId("azione-campo").click();
    await expect(page).toHaveURL(/\/configurazione\/azioni\/campo\?oggetto=/);
    // L'oggetto è già scelto; la pagina sta in colonna.
    await expect.poll(async () => valoreScelto(page.getByLabel("Quale processo"))).toBe(key);
    await expectNoHorizontalScroll(page);
    await expect(page.getByRole("button", { name: "Avanti" })).toBeDisabled();

    await scegli(page.getByLabel("Per entrare in quale fase"), "Triage");
    await scegli(page.getByLabel("Quale campo"), fname);
    await page.getByRole("button", { name: "Avanti" }).click();
    await expect(page.getByTestId("azione-frasi")).toContainText(`bisognerà compilare il campo «${fname}»`);
    await expectNoHorizontalScroll(page);

    await page.getByRole("button", { name: "Conferma e applica" }).click();
    await expect(page.getByRole("heading", { name: "Fatto" })).toBeVisible();
    const dopo = await call(page.request, "GET", `/api/v1/processes/${key}`);
    const gate = (dopo.current.gates as { key: string; condition: string }[]).find((g) =>
      g.key.startsWith("richiesto_"),
    );
    expect(gate?.condition).toBe(`${fkey}: presente`);
    await expectNoHorizontalScroll(page);
  } finally {
    await page.request.delete(`/api/v1/fields/${fkey}/types/business_request`);
    await page.request.patch(`/api/v1/processes/${key}`, { data: { archived: true } });
  }
});

test("le azioni non compaiono a chi non può farle", async ({ page }) => {
  await login(page, "sponsor");
  await page.goto("/configurazione");
  // Chi non configura niente non ha nemmeno «Cosa vuoi fare?».
  await expect(page.getByLabel("Cerca una impostazione")).toBeVisible();
  for (const id of ["azDomanda", "azCampo", "azIndietro", "azSla", "azNorma"])
    await expect(page.getByTestId(`domanda-${id}`)).toHaveCount(0);
  // Una pagina di azione aperta a mano non scrive: il server dice di no.
  const r = await page.request.post("/api/v1/azioni-pronte/sla", { data: { severity: "high", days: 5 } });
  expect(r.status()).toBe(403);
});
