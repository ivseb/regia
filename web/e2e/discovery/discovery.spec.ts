import { decideDiscovery } from "../discoveryProcess";
import { test, expect } from "@playwright/test";
import { call, createTenant, login } from "../fixtures";
import { misuraLeggibilita } from "../readability";
import { randomUUID } from "node:crypto";

const evidence = process.env.DISCOVERY_EVIDENCE;
test.use({ video: evidence ? "on" : "off" });
test("Discovery · consenso, Vision e due Demand distinti @readability", async ({ page }) => {
  const api = page.request,
    slug = "discovery-" + randomUUID().slice(0, 8);
  const desk = page.getByTestId("discovery");
  const button = (name: string | RegExp) => desk.getByRole("button", { name, exact: typeof name === "string" });
  const shot = async (name: string, width = 1440) => {
    await page.setViewportSize({ width, height: 960 });
    await page.evaluate(() => document.fonts.ready);
    await page.evaluate(() => window.scrollTo(0, 0));
    if (evidence) await page.waitForTimeout(900);
    await page.screenshot({
      path: evidence ? evidence + "/" + name + ".png" : test.info().outputPath(name + ".png"),
      animations: "disabled",
      fullPage: true,
    });
    if (name !== "01-prima") {
      expect(await desk.evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThan(2);
      expect(await page.evaluate(misuraLeggibilita)).toEqual([]);
    }
  };
  await login(page, "admin");
  await createTenant(api, "Assicurazioni · Laboratorio", slug);
  const me = (await login(page, "admin", slug)).active_tenant!;
  const tenant = me.tenant_id;
  page.setDefaultTimeout(7500);
  await page.goto("/settings/modules");
  await expect(page.getByText("Discovery", { exact: true }).first()).toBeVisible();
  await shot("01-prima");
  await call(api, "PUT", "/api/v1/tenant/modules", { modules: { discovery: true } });
  const provider = await call(api, "POST", "/api/v1/ai/providers", { kind: "fake", name: "Redazione di prova" });
  await call(api, "PUT", "/api/v1/ai/settings", {
    enabled: true,
    fast: { provider_id: provider.id, model: "fake-fast" },
    deep: { provider_id: provider.id, model: "fake-deep" },
  });
  await call(api, "POST", "/api/v1/discovery", { action: "settings", tenant, repositories: [] });
  await page.goto("/discovery");
  await button(/Nuova Discovery/).click();
  await desk.getByLabel("Titolo", { exact: true }).fill("Regia · Pilota aziendale");
  await desk
    .getByLabel("Quale problema")
    .fill("Ridurre i tempi di verifica delle vulnerabilità e migliorare la qualità delle richieste.");
  await button("Crea spazio privato").click();
  await button(/Aggiungi fonte/)
    .first()
    .click();
  await button("Carica un esempio sintetico").click();
  await desk.getByLabel(/Condividi con tutti/).check();
  await button("Salva · Con il gruppo").click();
  await expect(desk.getByText(/Trascrizione · Regia/).first()).toBeVisible();
  await button("Vision").click();
  const aside = desk.locator(".ds-assistant");
  await aside.getByLabel(/Analisi personale con contesto automatico/).uncheck();
  await aside.getByLabel(/Trascrizione · Regia/).check();
  await expect(button("Analizza")).toBeDisabled();
  await aside.getByLabel(/invio al modello/).check();
  await button("Analizza").click();
  await expect(desk).toContainText("Governare le vulnerabilità");
  await shot("02-vision-ai");
  await button("Rivedi come bozza").click();
  const save = async () => {
    await desk.getByLabel(/Ho verificato il contenuto/).check();
    await button("Salva · Confermato").click();
    await expect(button("Salva · Confermato")).toHaveCount(0);
  };
  await save();
  for (const name of ["PDF", "DOCX"]) {
    const download = page.waitForEvent("download", { timeout: 8000 });
    await button(name).click();
    const file = await download;
    expect(await file.failure()).toBeNull();
    expect(file.suggestedFilename().toLowerCase()).toMatch(new RegExp("[.]" + name.toLowerCase() + "$"));
  }
  await button(/^Iniziative ·/).click();
  for (const [title, body] of [
    ["Vulnerabilità per ambiente", "Riconciliare le segnalazioni e le versioni distribuite."],
    ["BR guidati", "Guidare il business nella raccolta dei requisiti."],
  ]) {
    await button(/Nuova iniziativa/).click();
    await desk.getByLabel("Titolo", { exact: true }).fill(title);
    await desk.getByLabel("BR", { exact: true }).fill(body);
    await button(/Aggiungi work package/).click();
    await desk.getByLabel("Work package 1", { exact: true }).fill("Verifica con gli utenti");
    await desk.getByLabel("Inizio", { exact: true }).fill("2027-01-11");
    await desk.getByLabel("Fine", { exact: true }).fill("2027-01-15");
    await save();
  }
  for (const input of await desk.getByLabel(/Seleziona per il Demand/).all()) await input.check();
  await button(/Prepara i Demand/).click();
  await expect(button("Salva in Demand")).toBeDisabled();
  await desk.getByLabel(/Autorizzo la pubblicazione/).check();
  await button("Salva in Demand").click();
  await expect(desk.locator('.ds-status a[href^="/requests/"]')).toHaveCount(2);
  await shot("03-iniziative");
  const requestKey = async (title: string) =>
    (await desk.locator(".ds-branch").filter({ hasText: title }).locator(".ds-status a").first().innerText()).split(
      " ",
    )[0];
  await decideDiscovery(
    api,
    me.member_id,
    await requestKey("Vulnerabilità per ambiente"),
    await requestKey("BR guidati"),
  );
  await page.reload();
  await button(/^Iniziative ·/).click();
  await expect(desk).toContainText("Sospeso");
  await expect(button("Consolida nel progetto")).toHaveCount(1);
  await shot("07-esiti");
  await shot("04-tablet", 768);
  await shot("05-mobile", 360);
  await page.setViewportSize({ width: 1440, height: 960 });
  await button("Consolida nel progetto").click();
  const match = desk.locator(".ds-branch").filter({ hasText: "Vulnerabilità per ambiente" });
  await match.getByRole("combobox").click();
  await page.getByRole("option", { name: "Crea nuova voce" }).click();
  await match.getByLabel(/Confermo i materiali/).check();
  await button("Consolida nel progetto").click();
  await expect(desk).toContainText("Materiali trasferiti");
  await shot("08-progetto");
  await button("Panoramica").click();
  await shot("06-panoramica");
  // L'AI di Discovery segue l'impostazione dell'organizzazione.
  await call(api, "PUT", "/api/v1/ai/settings", { enabled: false });
  await page.reload();
  await expect(desk).toContainText("L’AI è disattivata per l’organizzazione");
  await expect(button("Analizza")).toHaveCount(0);
});

test("Discovery · consenso, memoria personale e analisi incrementale @readability", async ({ page }) => {
  const api = page.request,
    slug = "ds-input-" + randomUUID().slice(0, 8);
  await login(page, "admin");
  await createTenant(api, "Laboratorio fonti", slug);
  const tenant = (await login(page, "admin", slug)).active_tenant!.tenant_id;
  await call(api, "PUT", "/api/v1/tenant/modules", { modules: { discovery: true } });
  const provider = await call(api, "POST", "/api/v1/ai/providers", { kind: "fake", name: "Redazione di prova" });
  await call(api, "PUT", "/api/v1/ai/settings", {
    enabled: true,
    deep: { provider_id: provider.id, model: "fake-deep" },
  });
  const path = "/api/v1/discovery";
  const { id } = await call(api, "POST", path, {
    action: "create",
    tenant,
    title: "Segnalazioni",
    text: "Individuare chi verifica le versioni distribuite.",
  });
  const target = path + "/" + id;
  const source = await call(api, "POST", target, {
    action: "source",
    rev: 1,
    tenant,
    kind: "interview",
    title: "Trascrizione riservata",
    text: Array.from({ length: 1100 }, (_, i) => "Riga " + i + " delle note del gruppo.").join("\n"),
    private: true,
  });
  const data = { action: "analysis", tenant, rev: 1, selected: [source.id + ":1"], consent: true, private: true };
  const reject = async (obj: object) => {
    const result = await api.post(target + "/assist", { data: obj });
    expect([403, 404]).toContain(result.status());
  };
  expect((await call(api, "GET", target)).ai).toBe(true);
  await call(api, "PUT", "/api/v1/ai/settings", { enabled: false });
  expect((await call(api, "GET", target)).ai_reason).toBe("organisation");
  expect((await api.post(target + "/assist", { data })).status()).toBe(409);
  await call(api, "PUT", "/api/v1/ai/settings", {
    enabled: true,
    deep: { provider_id: provider.id, model: "fake-deep" },
  });
  await reject({ ...data, consent: false });
  await reject({ ...data, private: false });
  const assist = () => call(api, "POST", target + "/assist", data);
  let result = await assist();
  expect(result.partial).toBe(true);
  for (let i = 0; i < 6 && result.partial; i++) result = await assist();
  expect(result.personal).toBe(true);
  expect(result.result.citations).toContain(1);
  const repeat = await assist();
  expect(repeat.partial).toBeFalsy();
  expect(repeat.result.summary).toEqual(result.result.summary);
  await call(api, "POST", target, {
    action: "source",
    kind: "interview",
    id: source.id,
    version: 1,
    private: true,
    title: "Intervista aggiornata",
    text: "L'interlocutore ha rettificato le priorità.",
    rev: 1,
    tenant,
  });
  await reject(data);
  await call(api, "PUT", "/api/v1/tenant/modules", { modules: { discovery: false } });
  await reject(data);
});

test("Discovery · dalla fonte alla Vision, confronto personale e controllo delle versioni @readability", async ({
  page,
}) => {
  const api = page.request,
    slug = "discovery-auto-" + randomUUID().slice(0, 8);
  await login(page, "admin");
  await createTenant(api, "Portale acquisti", slug);
  const tenant = (await login(page, "admin", slug)).active_tenant!.tenant_id;
  const post = (path: string, data: object) => call(api, "POST", "/api/v1/" + path, data);
  await call(api, "PUT", "/api/v1/tenant/modules", {
    modules: { discovery: true, knowledge: true, architecture: true, devsecops: true },
  });
  await post("architecture/applications", { code: "FORN", name: "Portale acquisti" });
  await post("kb/spaces", { key: "ACQ", name: "Acquisti" });
  await post("kb/spaces/ACQ/pages", {
    title: "Limiti di acquisto",
    body: "Gli acquisti sopra la soglia devono essere confermati.",
  });
  const provider = await post("ai/providers", { kind: "fake", name: "Assistente di collaudo" });
  await call(api, "PUT", "/api/v1/ai/settings", {
    enabled: true,
    deep: { provider_id: provider.id, model: "fake-deep" },
  });
  const { id } = await post("discovery", {
    action: "create",
    tenant,
    title: "Portale acquisti",
    text: "Semplificare gli acquisti e le approvazioni dei fornitori.",
  });
  const target = "discovery/" + id;
  const other = await post("discovery", {
    action: "create",
    tenant,
    title: "Portale acquisti · storico",
    text: "Revisioni dei criteri per gli acquisti.",
  });
  await post("discovery/" + other.id, {
    action: "source",
    tenant,
    rev: 1,
    kind: "note",
    private: true,
    title: "Riservato",
    text: "Nota segreta sui fornitori 8901.",
  });
  await page.goto("/discovery?id=" + id);
  const desk = page.getByTestId("discovery");
  const preview = desk.getByTestId("company-evidence");
  await expect(preview).toContainText("Portale acquisti · storico");
  await expect(preview).not.toContainText("8901");
  if (evidence) {
    await preview.getByText(/Mostra le fonti e gli estratti/).click();
    await page.evaluate(() => document.fonts.ready);
    await page.screenshot({ path: evidence + "/dopo.png", fullPage: true });
  }
  await desk
    .getByRole("button", { name: /Aggiungi fonte/ })
    .first()
    .click();
  await desk.getByLabel("Titolo", { exact: true }).fill("Intervista al magazzino");
  await desk
    .locator("form textarea")
    .fill("Gli acquisti da FORN richiedono approvazione. Sugli acquisti urgenti il responsabile chiede un’eccezione.");
  await desk.getByLabel(/Condividi con tutti/).check();
  await desk.getByLabel(/Al salvataggio autorizzo/).check();
  await desk.getByRole("button", { name: "Salva · Con il gruppo" }).click();
  await expect(desk.getByRole("button", { name: /Prepara con le sole fonti condivise/ })).toBeVisible();
  const panel = desk.getByTestId("company-evidence");
  await panel.getByText(/Mostra le fonti e gli estratti/).click();
  await expect(panel).toContainText("FORN");
  await expect(panel).toContainText("Limiti di acquisto");
  await expect(desk.getByLabel(/Analisi personale con contesto automatico/)).toBeChecked();
  await desk.getByLabel(/Domanda, interlocutore/).fill("Quali controlli dobbiamo aggiungere sulle eccezioni?");
  await desk.getByLabel(/Autorizzo l’invio al modello/).check();
  await desk.getByRole("button", { name: "Analizza", exact: true }).click();
  await expect(desk.getByRole("button", { name: /Prepara con le sole fonti condivise/ })).toBeVisible();
  await expect(desk.getByRole("button", { name: "Rivedi come bozza" })).toHaveCount(0);
  const guide = desk.getByTestId("discovery-guide");
  await guide.click();
  const chat = page.getByTestId("discovery-chat");
  await chat.getByRole("textbox").fill("Apri la Vision");
  await chat.getByRole("button", { name: "Apri Vision", exact: true }).click();
  await expect(chat).toHaveCount(0);
  await expect(desk.getByRole("button", { name: "Vision", exact: true })).toHaveAttribute("aria-pressed", "true");
  await guide.click();
  await chat.getByRole("textbox").fill("Quali scadenze si applicano alle vulnerabilità?");
  await chat.locator("summary").filter({ hasText: "Contesto aziendale" }).click();
  const settings = chat.getByTestId("effective-settings");
  await expect(settings).toContainText("Valori predefiniti di Regia");
  await settings.getByText("Scadenze CVE in uso").click();
  await expect(settings).toContainText("DORA 50%");
  await chat.getByRole("textbox").fill("Puoi preparare la Vision per le eccezioni?");
  await expect(settings).toHaveCount(0);
  await chat.locator("summary").filter({ hasText: "Contesto aziendale" }).click();
  await expect(chat.getByRole("button", { name: "Invia", exact: true })).toBeDisabled();
  await chat.getByLabel(/Autorizzo per questa chat/).check();
  await page.route("**/api/v1/" + target + "/assist", async (route) => {
    const req = route.request().postDataJSON();
    if (req.action === "explore" || !req.private) return route.continue();
    const response = await route.fetch();
    const json = await response.json();
    if (json.result)
      json.result.summary +=
        "\n\n**Valori osservati**\n- `30 giorni` [1]\n- [Esempio](https://example.test/) e **PRJ-42**\n- <img src=x>";
    return route.fulfill({ response, json });
  });
  await chat.getByRole("button", { name: "Invia", exact: true }).click();
  await expect(chat).toContainText("Identificare le applicazioni");
  const reply = chat.getByRole("log").getByTestId("discovery-text").first();
  await expect(reply.locator("strong").first()).toHaveText("Valori osservati");
  await expect(reply.locator("li code")).toHaveText("30 giorni");
  await expect(reply.locator("a,img")).toHaveCount(0);
  if (evidence) await page.screenshot({ path: evidence + "/chat.png" });
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(chat.getByRole("button", { name: /Prepara bozza del gruppo/ })).toBeVisible();
  expect(await chat.evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThan(2);
  if (evidence) await page.screenshot({ path: evidence + "/mobile.png" });
  await chat.getByRole("button", { name: /Prepara bozza del gruppo/ }).click();
  await expect(desk.getByLabel("Titolo", { exact: true })).toHaveValue("Governare le vulnerabilità in produzione");
  await desk.getByRole("button", { name: "Annulla", exact: true }).first().click();
  await page.setViewportSize({ width: 1400, height: 900 });
  await guide.click();
  await expect(chat.getByRole("log")).not.toContainText("Identificare le applicazioni");
  await chat.getByRole("textbox").fill("Verificare il limite con il magazzino");
  await chat.getByRole("button", { name: /Usa il mio messaggio/ }).click();
  await expect(desk.locator("form textarea")).toHaveValue("Verificare il limite con il magazzino");
  await expect(desk.getByLabel(/Condividi con tutti/)).not.toBeChecked();
  await desk.getByRole("button", { name: "Annulla", exact: true }).first().click();
  const state = await call(api, "GET", "/api/v1/" + target);
  const data = { tenant, rev: state.space.rev, kind: "auto", private: true, selected: [state.sources[0].id + ":1"] };
  const { snapshot } = await post(target + "/assist", { ...data, action: "explore" });
  const run = { ...data, action: "synthesis", consent: true, mapping: { snapshot } };
  const status = async (body: object) => (await api.post("/api/v1/" + target + "/assist", { data: body })).status();
  expect(await status({ ...run, private: false })).toBe(403);
  expect(await status({ ...run, mapping: { repo: "not/allowed" } })).toBe(403);
  await call(api, "PUT", "/api/v1/tenant/modules", { modules: { knowledge: false } });
  expect(await status(run)).toBe(409);
  expect((await post(target + "/assist", { ...data, action: "explore" })).evidence.documents).toBeFalsy();
  expect(state.records).toHaveLength(0);

  const deep = { provider_id: provider.id, model: "fake-deep" };
  await call(api, "PUT", "/api/v1/ai/settings", { enabled: true, deep, routes: { drafts: { disabled: true } } });
  await page.reload();
  await expect(desk).toContainText("La funzione AI Bozze è disattivata");
  await expect(desk.getByRole("button", { name: "Analizza", exact: true })).toHaveCount(0);
  expect(await status(run)).toBe(409);
  await call(api, "PUT", "/api/v1/ai/settings", { enabled: true, deep });
  expect((await call(api, "GET", "/api/v1/" + target)).ai).toBe(true);
  await call(api, "PUT", "/api/v1/ai/settings", { enabled: false });
  expect((await call(api, "GET", "/api/v1/" + target)).ai_reason).toBe("organisation");
  expect(await status(run)).toBe(409);
});
