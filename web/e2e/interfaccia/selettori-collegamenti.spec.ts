// Collegamenti per nome invece che per codice (verifica di usabilità, G30 e G22): requisiti coperti e
// raccolte di un controllo, evidenza con l'allegato nello stesso modulo e il perimetro scelto, esposti al
// rischio, change collegato a una richiesta dalla certificazione da chi lavora sulla richiesta, avviso sul
// numero di change sconosciuto di un ciclo di test.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, login, memberId, newRequest, scegli, uniq } from "../fixtures";

/** Il pulsante «Modifica» accanto al titolo di una sezione. */
const editOf = (page: Page, title: string) =>
  page
    .locator("div")
    .filter({ has: page.getByRole("heading", { name: title, exact: true }) })
    .last()
    .getByRole("button", { name: "Modifica" });

test("controllo: requisiti per normativa con «parziale», raccolte con le caselle, evidenza con allegato e perimetro", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "conformita");
  const c = await call<{ key: string }>(req, "POST", "/api/v1/grc/controls", {
    title: uniq("Selettori"),
    text: "Controllo dei test end-to-end sui selettori.",
  });
  await login(page, "conformita");
  await page.goto(`/e/${c.key}`);

  // Requisiti: normativa → requisito, niente «dora:Art. 9» da scrivere.
  await editOf(page, "Requisiti coperti").click();
  const form = page.getByTestId("requisiti-controllo");
  await scegli(form.getByTestId("scegli-normativa"), /DORA|Resilienza operativa digitale/i);
  await form.getByTestId("scegli-requisiti").click();
  await page.getByRole("combobox", { name: /^Cerca/ }).fill("Art. 9");
  await page
    .getByRole("option")
    .filter({ hasText: /^Art\. 9 · / })
    .first()
    .click();
  await page.keyboard.press("Escape");
  await form.getByRole("checkbox", { name: "parziale" }).last().check();
  await form.getByRole("button", { name: "Aggiungi", exact: true }).click();
  await expect(form.getByRole("listitem").filter({ hasText: "Art. 9" })).toBeVisible();
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(page.getByRole("link", { name: "Art. 9", exact: true })).toBeVisible();
  const ctl = await call<{ requirements: { ref: string; coverage: string }[]; collectors: string[] }>(
    req,
    "GET",
    `/api/v1/grc/controls/${c.key}`,
  );
  expect(ctl.requirements).toEqual([expect.objectContaining({ ref: "dora:Art. 9", coverage: "partial" })]);

  // Raccolte automatiche: caselle con il nome, la chiave resta piccola accanto.
  await editOf(page, "Controllo").click();
  await page
    .getByTestId("raccolte-controllo")
    .getByRole("checkbox", { name: /Certificazioni dei rilasci/ })
    .check();
  await page.getByRole("button", { name: "Salva", exact: true }).click();
  await expect(page.getByTestId("raccolte-controllo")).toHaveCount(0);
  await expect(page.getByText("devsecops.certification")).toBeVisible();
  const ctl2 = await call<{ collectors: string[] }>(req, "GET", `/api/v1/grc/controls/${c.key}`);
  expect(ctl2.collectors).toEqual(["devsecops.certification"]);

  // Evidenza: il file si carica nello stesso modulo, l'entità legale si sceglie per nome.
  await page.getByRole("button", { name: "Aggiungi evidenza" }).click();
  const ev = page.getByTestId("nuova-evidenza");
  const title = uniq("Verbale firmato");
  await ev.getByLabel("Titolo").fill(title);
  await ev
    .getByTestId("file-evidenza")
    .setInputFiles({ name: "verbale.txt", mimeType: "text/plain", buffer: Buffer.from("Verbale della prova.") });
  await scegli(ev.getByRole("combobox", { name: "Vale per" }), "un'entità legale");
  await scegli(ev.getByTestId("perimetro-evidenza"), /Demo S\.p\.A\./);
  await ev.getByRole("button", { name: "Salva in bozza" }).click();
  await expect(ev).toHaveCount(0);
  const after = await call<{ evidence: { key: string; title: string }[] }>(req, "GET", `/api/v1/grc/controls/${c.key}`);
  const made = after.evidence.find((e) => e.title === title);
  expect(made).toBeTruthy();
  const detail = await call<{ attachments: number; scope: { kind: string; name: string } }>(
    req,
    "GET",
    `/api/v1/grc/evidence/${made!.key}`,
  );
  expect(detail.attachments).toBe(1);
  expect(detail.scope).toEqual(expect.objectContaining({ kind: "legal_entity", name: "Demo S.p.A." }));
});

test("rischio: l'applicazione esposta si sceglie per nome", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "rischi");
  const risk = await call<{ key: string }>(req, "POST", "/api/v1/risks", {
    title: uniq("Rischio dei selettori"),
    category: "Sicurezza",
    inherent_likelihood: 2,
    inherent_impact: 3,
  });
  await login(page, "rischi");
  await page.goto(`/e/${risk.key}?scheda=dettagli`);
  await scegli(page.getByTestId("collega-esposto"), /Frontend area riservata/, { cerca: "Frontend area" });
  await page.getByRole("button", { name: "Collega", exact: true }).click();
  const region = page.getByRole("region", { name: "Collegamenti del rischio" });
  await expect(region.getByRole("listitem").filter({ hasText: "Frontend area riservata" })).toBeVisible();
  const r = await call<{ targets: { title: string }[] }>(req, "GET", `/api/v1/risks/${risk.key}`);
  expect(r.targets.map((x) => x.title)).toContain("Frontend area riservata");
});

test("change: il demand manager lo collega alla richiesta dalla certificazione", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const title = uniq("Richiesta del change");
  const r = await newRequest(admin.req, title);
  await call(admin.req, "PUT", `/api/v1/elements/${r.key}/stakeholders/demand_manager`, {
    reason: "prova",
    member_id: await memberId(admin.req, "Sara Villa"),
  });
  const tok = (
    await call<{ token: string }>(admin.req, "POST", "/api/v1/me/tokens", {
      name: uniq("CI"),
      scopes: ["devsecops.write"],
    })
  ).token;
  const number = `CHG${Date.now()}`;
  const push = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${tok}` } });
  const res = await push.post("/api/v1/devsecops/releases", {
    data: {
      format: "regia.devsecops/v1",
      service: { name: `svc-${Date.now()}` },
      environment: "collaudo",
      version: "1.0.0",
      at: new Date().toISOString(),
      change_number: number,
    },
  });
  expect(res.status()).toBe(202);
  await push.dispose();

  await login(page, "dm");
  await page.goto(`/change/${number}/certificazione`);
  // La pagina ha anche la copia per la stampa (#print-root): si guarda il contenuto.
  const main = page.locator("#contenuto");
  await expect(main.getByText("Nessuna richiesta collegata al change.")).toBeVisible();
  await page.getByTestId("apri-collega-change").click();
  const form = page.getByTestId("collega-change");
  await scegli(form.getByRole("combobox", { name: "Richiesta" }), new RegExp(r.key), { cerca: title });
  await form.getByRole("button", { name: "Collega", exact: true }).click();
  await expect(main.getByRole("link", { name: r.key, exact: true }).first()).toBeVisible();
  await expect(page.getByTestId("apri-collega-change")).toHaveText("Cambia richiesta");
  const cert = await call<{ change: { request: { key: string } | null } }>(
    admin.req,
    "GET",
    `/api/v1/devsecops/changes/${number}/certification`,
  );
  expect(cert.change.request?.key).toBe(r.key);
});

test("ciclo di test: un numero di change sconosciuto si segnala prima di chiudere", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/test/cicli");
  await page.getByRole("button", { name: "Nuovo ciclo" }).click();
  await page.getByLabel("Nome", { exact: true }).fill(uniq("Ciclo con refuso"));
  const number = `CHG-REFUSO-${Date.now()}`;
  await page.getByLabel("Numero di change").fill(number);
  await page.getByRole("button", { name: "Crea il ciclo" }).click();
  const warn = page.getByTestId("change-sconosciuto");
  await expect(warn).toContainText(number);
  await warn.getByRole("button", { name: "Il numero è giusto" }).click();
  await expect(page).toHaveURL(/\/test\/cicli\/[0-9a-f-]{36}/);
});
