import { test, expect } from "@playwright/test";
import { call, createTenant, login } from "../fixtures";
import { randomUUID } from "node:crypto";

const evidence = process.env.DISCOVERY_EVIDENCE;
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

test("Discovery · chat con i riscontri aziendali, note personali e controllo delle versioni @readability", async ({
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
  // I segnalibri della forma precedente portano al documento.
  await page.goto("/discovery?view=vision&id=" + id);
  const desk = page.getByTestId("discovery");
  await expect(desk.getByRole("button", { name: "Documento", exact: true })).toHaveAttribute("aria-pressed", "true");
  await post(target, {
    action: "source",
    tenant,
    rev: 1,
    kind: "interview",
    consent: true,
    title: "Intervista al magazzino",
    text: "Gli acquisti da FORN richiedono approvazione. Sugli acquisti urgenti il responsabile chiede un’eccezione.",
  });
  await page.reload();
  const guide = desk.getByTestId("discovery-guide");
  await guide.click();
  const chat = page.getByTestId("discovery-chat");
  await chat.locator("summary").filter({ hasText: "Contesto aziendale" }).click();
  const panel = chat.getByTestId("company-evidence");
  await expect(panel).toContainText("Portale acquisti · storico");
  await expect(panel).not.toContainText("8901");
  await panel.getByText(/Mostra le fonti e gli estratti/).click();
  await expect(panel).toContainText("FORN");
  await expect(panel).toContainText("Limiti di acquisto");
  await chat.getByRole("textbox").fill("Quali scadenze si applicano alle vulnerabilità?");
  const settings = chat.getByTestId("effective-settings");
  await expect(settings).toContainText("Valori predefiniti di Regia");
  await settings.getByText("Scadenze CVE in uso").click();
  await expect(settings).toContainText("DORA 50%");
  await chat.getByRole("textbox").fill("Puoi preparare la Vision per le eccezioni?");
  await expect(settings).toHaveCount(0);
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
  expect(await chat.evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThan(2);
  if (evidence) await page.screenshot({ path: evidence + "/mobile.png" });
  await page.setViewportSize({ width: 1400, height: 900 });
  await chat.getByRole("textbox").fill("Verificare il limite con il magazzino");
  await chat
    .getByRole("button", { name: /Usa il mio messaggio/ })
    .last()
    .click();
  const note = desk.getByLabel("Testo della nota");
  await expect(note).toHaveValue("Verificare il limite con il magazzino");
  await expect(desk.getByLabel("La vedo solo io")).toBeChecked();
  await note.fill("");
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
  await expect(desk.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(guide).toHaveCount(0);
  expect(await status(run)).toBe(409);
  await call(api, "PUT", "/api/v1/ai/settings", { enabled: true, deep });
  expect((await call(api, "GET", "/api/v1/" + target)).ai).toBe(true);
  await call(api, "PUT", "/api/v1/ai/settings", { enabled: false });
  expect((await call(api, "GET", "/api/v1/" + target)).ai_reason).toBe("organisation");
  expect(await status(run)).toBe(409);
});
