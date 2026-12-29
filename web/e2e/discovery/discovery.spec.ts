import { test, expect } from "@playwright/test";
import { randomUUID } from "node:crypto";
import { call, createTenant, login } from "../fixtures";

const deepModel = (id: string) => ({ provider_id: id, model: "fake-deep" });

test("Discovery · consenso, note personali e funzioni AI spente @readability", async ({ page }) => {
  const api = page.request;
  const slug = "ds-input-" + randomUUID().slice(0, 8);
  await login(page, "admin");
  await createTenant(api, "Laboratorio fonti", slug);
  const tenant = (await login(page, "admin", slug)).active_tenant!.tenant_id;
  await call(api, "PUT", "/api/v1/tenant/modules", { modules: { discovery: true } });
  const provider = await call(api, "POST", "/api/v1/ai/providers", { kind: "fake", name: "Redazione di prova" });
  const deep = deepModel(provider.id);
  await call(api, "PUT", "/api/v1/ai/settings", { enabled: true, deep });
  const path = "/api/v1/discovery";
  const text = "Individuare chi verifica le versioni distribuite.";
  const { id } = await call(api, "POST", path, { action: "create", tenant, title: "Segnalazioni", text });
  const target = path + "/" + id;
  const status = async (url: string, data: object) => (await api.post(url, { data: { tenant, ...data } })).status();
  const own = await call(api, "POST", target, {
    ...{ action: "source", rev: 1, tenant, kind: "note", title: "Riservata", private: true },
    text: "Il controllo delle versioni lo fa Sergio, ma non lo dice a nessuno.",
  });
  const view = () => call(api, "GET", target);
  // Una nota personale non si fa leggere all'AI per tutti; senza consenso non parte niente.
  expect(await status(target, { action: "read", id: own.id, consent: true, rev: 1 })).toBe(422);
  const question = { action: "ask", text: "Chi controlla le versioni?", consent: true };
  expect(await status(target + "/assist", { ...question, consent: false })).toBe(403);
  // Con sole note personali, se non le si aggiunge non c’è niente da leggere.
  expect(await status(target + "/assist", question)).toBe(422);
  // La risposta arriva dopo, nella conversazione.
  const answer = async (data: object) => {
    const { chat } = await call(api, "POST", target + "/assist", { tenant, ...question, ...data });
    const read = async () => (await call(api, "GET", target + "/chats/" + chat.id)).exchanges[0].answer;
    await expect.poll(async () => (await read()).state).toBeUndefined();
    return JSON.stringify(await read());
  };
  expect(await answer({ own_notes: true })).toContain("Sergio");

  // Spegnere una funzione toglie i comandi che la usano, e il server la rifiuta.
  const shared = await call(api, "POST", target, {
    ...{ action: "source", rev: 1, tenant, kind: "document", title: "Regole", consent: true },
    text: "Le versioni si controllano ogni venerdì, prima della pubblicazione.",
  });
  expect(await answer({})).not.toContain("Sergio");
  const routes = (...off: string[]) => Object.fromEntries(off.map((k) => [k, { disabled: true }]));
  await call(api, "PUT", "/api/v1/ai/settings", { enabled: true, deep, routes: routes("discovery_read") });
  expect(await view()).toMatchObject({ ai: true, assistant: { can_read: false } });
  const desk = page.getByTestId("discovery");
  await page.goto("/discovery?view=sources&id=" + id + "&item=" + shared.id);
  await expect(desk).toContainText("Le versioni si controllano ogni venerdì");
  await expect(desk.getByRole("button", { name: /Leggi e dimmi/ })).toHaveCount(0);
  await expect(desk.getByTestId("discovery-guide")).toBeVisible();
  await call(api, "PUT", "/api/v1/ai/settings", { enabled: true, deep, routes: routes("discovery") });
  expect(await view()).toMatchObject({ ai: false, ai_reason: "drafts" });
  await page.reload();
  await expect(desk).toContainText("Le versioni si controllano ogni venerdì");
  await expect(desk.getByTestId("discovery-guide")).toHaveCount(0);
  expect(await status(target + "/assist", question)).toBe(409);
  await call(api, "PUT", "/api/v1/ai/settings", { enabled: false });
  expect((await view()).ai_reason).toBe("organisation");
  expect(await status(target + "/assist", question)).toBe(409);
  await page.goto("/discovery?view=sources&id=" + id);
  await expect(desk.getByTestId("discovery-ai")).toContainText("Apri le impostazioni");
  await call(api, "PUT", "/api/v1/tenant/modules", { modules: { discovery: false } });
  expect([403, 404]).toContain(await status(target + "/assist", question));
});

test("Discovery · la chat usa anche ciò che Regia sa dell’azienda @readability", async ({ page }) => {
  const api = page.request;
  const slug = "discovery-auto-" + randomUUID().slice(0, 8);
  await login(page, "admin");
  await createTenant(api, "Portale acquisti", slug);
  const tenant = (await login(page, "admin", slug)).active_tenant!.tenant_id;
  const post = (path: string, data: object) => call(api, "POST", "/api/v1/" + path, data);
  await call(api, "PUT", "/api/v1/tenant/modules", {
    modules: { discovery: true, knowledge: true, architecture: true },
  });
  await post("architecture/applications", { code: "FORN", name: "Portale acquisti" });
  await post("kb/spaces", { key: "ACQ", name: "Acquisti" });
  await post("kb/spaces/ACQ/pages", {
    title: "Limiti di acquisto",
    body: "Gli acquisti sopra la soglia devono essere confermati dal direttore.",
  });
  const provider = await post("ai/providers", { kind: "fake", name: "Assistente di collaudo" });
  await call(api, "PUT", "/api/v1/ai/settings", { enabled: true, deep: deepModel(provider.id) });
  const title = "Portale acquisti";
  const { id } = await post("discovery", { action: "create", tenant, title, text: "Semplificare gli acquisti." });
  // I segnalibri della forma precedente portano al documento.
  await page.goto("/discovery?view=vision&id=" + id);
  const desk = page.getByTestId("discovery");
  await expect(desk.getByRole("button", { name: "Documento", exact: true })).toHaveAttribute("aria-pressed", "true");
  await desk.getByTestId("discovery-guide").click();
  const chat = page.getByTestId("discovery-chat");
  const question = chat.getByLabel("La tua domanda");
  await question.fill("Chi conferma i limiti di acquisto sopra la soglia?");
  await chat.getByLabel(/possono andare al servizio AI/).check();
  const ask = chat.getByRole("button", { name: "Invia", exact: true });
  await ask.click();
  await expect(chat).toContainText("Non c’è ancora niente da leggere");
  await chat.getByLabel(/Usa anche quello che Regia sa/).check();
  await question.fill("Chi conferma i limiti di acquisto sopra la soglia?");
  await page.route("**/api/v1/discovery/" + id + "/chats/*", async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    json.exchanges.at(-1).answer.text +=
      "\n\n**In breve**\n- `30 giorni`\n- [Esempio](https://example.test/)\n- <img src=x>";
    return route.fulfill({ response, json });
  });
  await ask.click();
  await expect(chat).toContainText("Limiti di acquisto");
  await expect(chat).toContainText("confermati dal direttore");
  // La risposta è testo: niente collegamenti o immagini scelti dal modello.
  const reply = chat.getByTestId("discovery-text").last();
  await expect(reply.locator("strong")).toHaveText("In breve");
  await expect(reply.locator("a,img")).toHaveCount(0);
  await page.setViewportSize({ width: 390, height: 844 });
  expect(await chat.evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThan(2);
});
